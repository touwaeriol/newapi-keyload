package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/constant"
	"github.com/touwaeriol/newapi-keyload/model"
	"gorm.io/gorm"
)

// Dashboard authentication follows new-api's contract so the reused frontend works unchanged:
//   - POST /api/user/login creates a server-side login session and returns an auth bundle
//     (short-lived access token + session view); the browser gets an HttpOnly refresh cookie
//     scoped to /api/user/auth plus the script-readable hint cookie new_api_has_session.
//   - Requests carry "Authorization: Bearer <access token>". The token only references the
//     session; role and status are always read from the database.
//   - POST /api/user/auth/refresh exchanges the refresh cookie for a new access token.
//   - Bumping User.AuthVersion (password change, disable, admin reset) invalidates all sessions.

const (
	AccessTokenTTL    = 15 * time.Minute
	LoginSessionTTL   = 7 * 24 * time.Hour
	RefreshCookieName = "keydispatch_refresh"
	// SessionHintCookieName must match web/src/lib/session-hint.ts.
	SessionHintCookieName = "new_api_has_session"
	refreshCookiePath     = "/api/user/auth"
	authTokenIssuer       = "keydispatch"
	authTokenAudience     = "keydispatch-dashboard"
	LoginMethodPassword   = "password"
)

var (
	ErrAuthTokenInvalid     = errors.New("authentication token is invalid")
	ErrAuthTokenExpired     = errors.New("authentication token has expired")
	ErrLoginSessionRevoked  = errors.New("login session is revoked")
	ErrLoginSessionMismatch = errors.New("login session does not match the expected session")
	ErrRefreshTokenInvalid  = errors.New("refresh token is invalid")
	ErrUserDisabled         = errors.New("用户已被禁用")
	ErrWrongPassword        = errors.New("原密码错误")
)

// AuthIdentity is what an access token proves: a user, one of its sessions, and the user's
// AuthVersion at issue time.
type AuthIdentity struct {
	UserId      int
	SessionId   string
	AuthVersion int64
}

type LoginSessionView struct {
	SID          string `json:"sid"`
	Current      bool   `json:"current"`
	LoginMethod  string `json:"login_method"`
	IP           string `json:"ip"`
	UserAgent    string `json:"user_agent"`
	CreatedAt    int64  `json:"created_at"`
	LastActiveAt int64  `json:"last_active_at"`
	ExpiresAt    int64  `json:"expires_at"`
}

type AuthBundle struct {
	AccessToken     string           `json:"access_token"`
	TokenType       string           `json:"token_type"`
	AccessExpiresAt int64            `json:"access_expires_at"`
	Session         LoginSessionView `json:"session"`
	RefreshToken    string           `json:"-"` // set only when a new refresh cookie must be written
}

type authClaims struct {
	SessionId   string `json:"sid"`
	AuthVersion int64  `json:"uv"`
	jwt.RegisteredClaims
}

func authSigningKey(purpose string) []byte {
	mac := hmac.New(sha256.New, []byte(common.AppConfig.SessionSecret))
	_, _ = mac.Write([]byte("keydispatch/auth/" + purpose + "/v1"))
	return mac.Sum(nil)
}

func hashRefreshSecret(secret string) string {
	mac := hmac.New(sha256.New, authSigningKey("refresh"))
	_, _ = mac.Write([]byte(secret))
	return hex.EncodeToString(mac.Sum(nil))
}

func IssueAccessToken(identity AuthIdentity) (string, int64, error) {
	if identity.UserId <= 0 || identity.SessionId == "" || identity.AuthVersion <= 0 {
		return "", 0, ErrAuthTokenInvalid
	}
	now := time.Now()
	expiresAt := now.Add(AccessTokenTTL)
	claims := authClaims{
		SessionId:   identity.SessionId,
		AuthVersion: identity.AuthVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    authTokenIssuer,
			Subject:   strconv.Itoa(identity.UserId),
			Audience:  jwt.ClaimStrings{authTokenAudience},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			NotBefore: jwt.NewNumericDate(now.Add(-5 * time.Second)),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        uuid.NewString(),
		},
	}
	signed, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(authSigningKey("access"))
	return signed, expiresAt.Unix(), err
}

func ParseAccessToken(raw string) (AuthIdentity, error) {
	claims := &authClaims{}
	_, err := jwt.ParseWithClaims(strings.TrimSpace(raw), claims, func(token *jwt.Token) (any, error) {
		return authSigningKey("access"), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(authTokenIssuer),
		jwt.WithAudience(authTokenAudience), jwt.WithExpirationRequired(), jwt.WithLeeway(5*time.Second))
	if err != nil {
		if errors.Is(err, jwt.ErrTokenExpired) {
			return AuthIdentity{}, ErrAuthTokenExpired
		}
		return AuthIdentity{}, ErrAuthTokenInvalid
	}
	userId, err := strconv.Atoi(claims.Subject)
	if err != nil || userId <= 0 || claims.SessionId == "" || claims.AuthVersion <= 0 {
		return AuthIdentity{}, ErrAuthTokenInvalid
	}
	return AuthIdentity{UserId: userId, SessionId: claims.SessionId, AuthVersion: claims.AuthVersion}, nil
}

// AuthenticateAccessToken validates the token against the live session and user rows.
func AuthenticateAccessToken(raw string) (*model.User, AuthIdentity, error) {
	identity, err := ParseAccessToken(raw)
	if err != nil {
		return nil, AuthIdentity{}, err
	}
	session, err := model.GetUserSession(identity.SessionId)
	if err != nil {
		if errors.Is(err, model.ErrUserSessionNotFound) {
			return nil, AuthIdentity{}, ErrLoginSessionRevoked
		}
		return nil, AuthIdentity{}, err
	}
	if session.UserId != identity.UserId || !session.IsActive(time.Now().Unix()) || session.UserAuthVersion != identity.AuthVersion {
		return nil, AuthIdentity{}, ErrLoginSessionRevoked
	}
	user, err := sessionUser(identity.UserId, identity.AuthVersion)
	if err != nil {
		return nil, AuthIdentity{}, err
	}
	return user, identity, nil
}

// sessionUser loads the session's user and checks it is still enabled at the same AuthVersion.
func sessionUser(userId int, authVersion int64) (*model.User, error) {
	user, err := model.GetUserById(userId)
	if err != nil {
		if errors.Is(err, model.ErrUserNotFound) {
			return nil, ErrLoginSessionRevoked
		}
		return nil, err
	}
	if user.Status != constant.StatusEnabled {
		return nil, ErrUserDisabled
	}
	if user.AuthVersion != authVersion {
		return nil, ErrLoginSessionRevoked
	}
	return user, nil
}

// CreateLoginSession starts a new browser session for an authenticated user.
func CreateLoginSession(user *model.User, ip string, userAgent string) (*AuthBundle, error) {
	if user.Status != constant.StatusEnabled {
		return nil, ErrUserDisabled
	}
	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		return nil, err
	}
	secret := hex.EncodeToString(secretBytes)
	now := time.Now()
	if err := model.DeleteStaleUserSessions(user.Id, now.Unix()); err != nil {
		common.SysError("failed to clean stale sessions: " + err.Error())
	}
	session := &model.UserSession{
		SID:             uuid.NewString(),
		UserId:          user.Id,
		UserAuthVersion: user.AuthVersion,
		RefreshHash:     hashRefreshSecret(secret),
		LoginMethod:     LoginMethodPassword,
		IP:              truncate(ip, 64),
		UserAgent:       truncate(userAgent, 512),
		CreatedAt:       now.Unix(),
		LastActiveAt:    now.Unix(),
		ExpiresAt:       now.Add(LoginSessionTTL).Unix(),
	}
	if err := model.CreateUserSession(session); err != nil {
		return nil, err
	}
	bundle, err := issueAuthBundle(session)
	if err != nil {
		_ = model.RevokeUserSession(session.SID)
		return nil, err
	}
	bundle.RefreshToken = session.SID + "." + secret
	return bundle, nil
}

// RefreshLoginSession exchanges a refresh cookie for a new access token. expectedSid is the
// X-Auth-Session header the frontend sends to detect a cookie from another login.
func RefreshLoginSession(rawRefreshToken string, expectedSid string, ip string, userAgent string) (*AuthBundle, *model.User, error) {
	session, err := sessionFromRefreshToken(rawRefreshToken, expectedSid)
	if err != nil {
		return nil, nil, err
	}
	if !session.IsActive(time.Now().Unix()) {
		return nil, nil, ErrLoginSessionRevoked
	}
	user, err := sessionUser(session.UserId, session.UserAuthVersion)
	if err != nil {
		if errors.Is(err, ErrLoginSessionRevoked) || errors.Is(err, ErrUserDisabled) {
			_ = model.RevokeUserSession(session.SID)
			return nil, nil, ErrLoginSessionRevoked
		}
		return nil, nil, err
	}
	session.IP = truncate(ip, 64)
	session.UserAgent = truncate(userAgent, 512)
	session.LastActiveAt = time.Now().Unix()
	if err := model.TouchUserSession(session.SID, session.IP, session.UserAgent); err != nil {
		return nil, nil, err
	}
	bundle, err := issueAuthBundle(session)
	if err != nil {
		return nil, nil, err
	}
	return bundle, user, nil
}

// LogoutSession revokes the session named by the access token, or else by the refresh cookie.
func LogoutSession(rawAccessToken string, rawRefreshToken string, expectedSid string) error {
	if identity, err := ParseAccessToken(rawAccessToken); err == nil {
		if expectedSid != "" && expectedSid != identity.SessionId {
			return ErrLoginSessionMismatch
		}
		return model.RevokeUserSession(identity.SessionId)
	}
	session, err := sessionFromRefreshToken(rawRefreshToken, expectedSid)
	if err != nil {
		if errors.Is(err, ErrLoginSessionMismatch) {
			return err
		}
		return nil // nothing valid to revoke: the browser is already signed out
	}
	return model.RevokeUserSession(session.SID)
}

func sessionFromRefreshToken(raw string, expectedSid string) (*model.UserSession, error) {
	sid, secret, ok := strings.Cut(strings.TrimSpace(raw), ".")
	if !ok || secret == "" || uuid.Validate(sid) != nil {
		return nil, ErrRefreshTokenInvalid
	}
	if expectedSid = strings.TrimSpace(expectedSid); expectedSid != "" && expectedSid != sid {
		return nil, ErrLoginSessionMismatch
	}
	session, err := model.GetUserSession(sid)
	if err != nil {
		if errors.Is(err, model.ErrUserSessionNotFound) {
			return nil, ErrRefreshTokenInvalid
		}
		return nil, err
	}
	if !hmac.Equal([]byte(session.RefreshHash), []byte(hashRefreshSecret(secret))) {
		return nil, ErrRefreshTokenInvalid
	}
	return session, nil
}

// ChangeOwnPassword verifies the current password, stores the new one and invalidates every other
// session. The current session survives and gets a fresh access token at the new AuthVersion.
func ChangeOwnPassword(identity AuthIdentity, originalPassword string, newPassword string) (*AuthBundle, error) {
	if err := common.ValidatePassword(newPassword); err != nil {
		return nil, err
	}
	hashed, err := common.Password2Hash(newPassword)
	if err != nil {
		return nil, err
	}
	var session model.UserSession
	err = model.DB.Transaction(func(tx *gorm.DB) error {
		var user model.User
		if err := tx.First(&user, identity.UserId).Error; err != nil {
			return err
		}
		if !common.ValidatePasswordAndHash(originalPassword, user.Password) {
			return ErrWrongPassword
		}
		if user.AuthVersion != identity.AuthVersion {
			return ErrLoginSessionRevoked
		}
		nextVersion := user.AuthVersion + 1
		if err := tx.Model(&user).Updates(map[string]any{"password": hashed, "auth_version": nextVersion}).Error; err != nil {
			return err
		}
		if err := model.RevokeUserSessions(tx, user.Id, identity.SessionId); err != nil {
			return err
		}
		if err := tx.Model(&model.UserSession{}).Where("sid = ?", identity.SessionId).Update("user_auth_version", nextVersion).Error; err != nil {
			return err
		}
		return tx.Where("sid = ?", identity.SessionId).First(&session).Error
	})
	if err != nil {
		return nil, err
	}
	return issueAuthBundle(&session)
}

func issueAuthBundle(session *model.UserSession) (*AuthBundle, error) {
	accessToken, expiresAt, err := IssueAccessToken(AuthIdentity{
		UserId:      session.UserId,
		SessionId:   session.SID,
		AuthVersion: session.UserAuthVersion,
	})
	if err != nil {
		return nil, err
	}
	return &AuthBundle{
		AccessToken:     accessToken,
		TokenType:       "Bearer",
		AccessExpiresAt: expiresAt,
		Session: LoginSessionView{
			SID:          session.SID,
			Current:      true,
			LoginMethod:  session.LoginMethod,
			IP:           session.IP,
			UserAgent:    session.UserAgent,
			CreatedAt:    session.CreatedAt,
			LastActiveAt: session.LastActiveAt,
			ExpiresAt:    session.ExpiresAt,
		},
	}, nil
}

// WriteRefreshCookie sets the HttpOnly refresh cookie and the hint cookie with the same expiry.
func WriteRefreshCookie(c *gin.Context, rawToken string, expiresAt int64) {
	expires := time.Unix(expiresAt, 0)
	maxAge := max(int(time.Until(expires)/time.Second), 1)
	http.SetCookie(c.Writer, &http.Cookie{
		Name: RefreshCookieName, Value: rawToken, Path: refreshCookiePath, MaxAge: maxAge, Expires: expires,
		HttpOnly: true, Secure: common.AppConfig.SessionCookieSecure, SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name: SessionHintCookieName, Value: "1", Path: "/", MaxAge: maxAge, Expires: expires,
		Secure: common.AppConfig.SessionCookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

func ClearRefreshCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: RefreshCookieName, Path: refreshCookiePath, MaxAge: -1, Expires: time.Unix(1, 0),
		HttpOnly: true, Secure: common.AppConfig.SessionCookieSecure, SameSite: http.SameSiteStrictMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name: SessionHintCookieName, Path: "/", MaxAge: -1, Expires: time.Unix(1, 0),
		Secure: common.AppConfig.SessionCookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

// AuthErrorStatus maps auth errors to the HTTP status and code the frontend reacts to
// (401 → refresh / sign in again, 409 AUTH_SESSION_MISMATCH → retry with the current cookie).
func AuthErrorStatus(err error) (int, string) {
	switch {
	case errors.Is(err, ErrLoginSessionMismatch):
		return http.StatusConflict, "AUTH_SESSION_MISMATCH"
	case errors.Is(err, ErrAuthTokenExpired):
		return http.StatusUnauthorized, "AUTH_TOKEN_EXPIRED"
	case errors.Is(err, ErrLoginSessionRevoked):
		return http.StatusUnauthorized, "AUTH_SESSION_REVOKED"
	case errors.Is(err, ErrUserDisabled):
		return http.StatusUnauthorized, "AUTH_USER_DISABLED"
	case errors.Is(err, ErrAuthTokenInvalid), errors.Is(err, ErrRefreshTokenInvalid):
		return http.StatusUnauthorized, "AUTH_UNAUTHORIZED"
	default:
		return http.StatusInternalServerError, "AUTH_INTERNAL_ERROR"
	}
}

func truncate(value string, limit int) string {
	value = strings.TrimSpace(value)
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
