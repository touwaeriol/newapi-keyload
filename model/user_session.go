package model

import (
	"errors"
	"time"

	"gorm.io/gorm"
)

// UserSession is one browser login. The browser keeps a refresh cookie (sid + secret); only the
// HMAC of the secret is stored. Short-lived access tokens reference the session by sid.
type UserSession struct {
	SID             string `json:"sid" gorm:"column:sid;primaryKey;type:varchar(36)"`
	UserId          int    `json:"user_id" gorm:"index;not null"`
	UserAuthVersion int64  `json:"-" gorm:"type:bigint;not null"`
	RefreshHash     string `json:"-" gorm:"type:varchar(128);not null"`
	LoginMethod     string `json:"login_method" gorm:"type:varchar(32)"`
	IP              string `json:"ip" gorm:"column:ip;type:varchar(64)"`
	UserAgent       string `json:"user_agent" gorm:"type:varchar(512)"`
	CreatedAt       int64  `json:"created_at"`
	LastActiveAt    int64  `json:"last_active_at"`
	ExpiresAt       int64  `json:"expires_at" gorm:"index"`
	RevokedAt       int64  `json:"-" gorm:"index;not null;default:0"`
}

var ErrUserSessionNotFound = errors.New("login session not found")

func CreateUserSession(session *UserSession) error {
	return DB.Create(session).Error
}

func GetUserSession(sid string) (*UserSession, error) {
	var session UserSession
	if err := DB.Where("sid = ?", sid).First(&session).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrUserSessionNotFound
		}
		return nil, err
	}
	return &session, nil
}

// IsActive reports whether the session can still authenticate requests.
func (s *UserSession) IsActive(now int64) bool {
	return s.RevokedAt == 0 && s.ExpiresAt > now
}

func TouchUserSession(sid string, ip string, userAgent string) error {
	return DB.Model(&UserSession{}).Where("sid = ?", sid).Updates(map[string]any{
		"last_active_at": time.Now().Unix(),
		"ip":             ip,
		"user_agent":     userAgent,
	}).Error
}

func RevokeUserSession(sid string) error {
	return DB.Model(&UserSession{}).Where("sid = ? AND revoked_at = 0", sid).Update("revoked_at", time.Now().Unix()).Error
}

// RevokeUserSessions revokes every session of the user except keepSid (pass "" to revoke all).
func RevokeUserSessions(tx *gorm.DB, userId int, keepSid string) error {
	query := tx.Model(&UserSession{}).Where("user_id = ? AND revoked_at = 0", userId)
	if keepSid != "" {
		query = query.Where("sid <> ?", keepSid)
	}
	return query.Update("revoked_at", time.Now().Unix()).Error
}

// DeleteStaleUserSessions removes the user's sessions that expired or were revoked before cutoff.
func DeleteStaleUserSessions(userId int, cutoff int64) error {
	return DB.Where("user_id = ? AND (expires_at < ? OR (revoked_at > 0 AND revoked_at < ?))", userId, cutoff, cutoff).
		Delete(&UserSession{}).Error
}
