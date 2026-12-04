package controller

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/dto"
	"github.com/touwaeriol/newapi-keyload/middleware"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service"
)

// Login handles POST /api/user/login (username + password only).
func Login(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var req dto.LoginRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	ctx := c.Request.Context()
	ip := c.ClientIP()
	if service.LoginLocked(ctx, req.Username, ip) {
		common.ApiError(c, service.ErrLoginLocked)
		return
	}
	user, err := service.AuthenticatePassword(req.Username, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrLoginFailed) {
			service.RecordLoginFailure(ctx, req.Username, ip)
			common.ApiError(c, err)
			return
		}
		if errors.Is(err, service.ErrUserDisabled) {
			common.ApiError(c, err)
			return
		}
		common.SysError("login: " + err.Error())
		common.ApiErrorMsg(c, "登录失败，请稍后再试")
		return
	}
	service.ClearLoginFailures(ctx, req.Username)
	bundle, err := service.CreateLoginSession(user, ip, c.Request.UserAgent())
	if err != nil {
		common.SysError("create login session: " + err.Error())
		common.ApiErrorMsg(c, "登录失败，请稍后再试")
		return
	}
	service.WriteRefreshCookie(c, bundle.RefreshToken, bundle.Session.ExpiresAt)
	common.ApiSuccess(c, authBundleData(bundle, user))
}

// RefreshAuth handles POST /api/user/auth/refresh: refresh cookie → new access token.
func RefreshAuth(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	rawRefreshToken, err := c.Cookie(service.RefreshCookieName)
	if err != nil || rawRefreshToken == "" {
		service.ClearRefreshCookie(c)
		writeAuthError(c, service.ErrRefreshTokenInvalid)
		return
	}
	bundle, user, err := service.RefreshLoginSession(rawRefreshToken, c.GetHeader("X-Auth-Session"), c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		if errors.Is(err, service.ErrRefreshTokenInvalid) || errors.Is(err, service.ErrLoginSessionRevoked) {
			service.ClearRefreshCookie(c)
		}
		writeAuthError(c, err)
		return
	}
	common.ApiSuccess(c, authBundleData(bundle, user))
}

// AuthLogout handles POST /api/user/auth/logout: revokes the current session and clears cookies.
func AuthLogout(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	rawAccessToken, _ := middleware.BearerToken(c.GetHeader("Authorization"))
	rawRefreshToken, _ := c.Cookie(service.RefreshCookieName)
	if err := service.LogoutSession(rawAccessToken, rawRefreshToken, c.GetHeader("X-Auth-Session")); err != nil {
		writeAuthError(c, err)
		return
	}
	service.ClearRefreshCookie(c)
	common.ApiSuccess(c, nil)
}

// GetSelf handles GET /api/user/self.
func GetSelf(c *gin.Context) {
	user, err := model.GetUserById(middleware.GetUserId(c))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, service.ToSelfView(user))
}

// UpdateSelf handles PUT /api/user/self: display name and/or password change. A password change
// signs out every other session and returns the rotated access token for the current one.
func UpdateSelf(c *gin.Context) {
	var req dto.UpdateSelfRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	userId := middleware.GetUserId(c)
	if req.DisplayName != nil {
		if err := service.UpdateOwnProfile(userId, *req.DisplayName); err != nil {
			common.ApiError(c, err)
			return
		}
	}
	if req.Password == "" {
		common.ApiSuccess(c, nil)
		return
	}
	identity, ok := middleware.GetAuthIdentity(c)
	if !ok {
		writeAuthError(c, service.ErrLoginSessionRevoked)
		return
	}
	bundle, err := service.ChangeOwnPassword(identity, req.OriginalPassword, req.Password)
	if err != nil {
		if errors.Is(err, service.ErrLoginSessionRevoked) {
			writeAuthError(c, err)
			return
		}
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, gin.H{
		"access_token":      bundle.AccessToken,
		"token_type":        bundle.TokenType,
		"access_expires_at": bundle.AccessExpiresAt,
		"session":           bundle.Session,
	})
}

// GetAllUsers handles GET /api/user/ and GET /api/user/search (admin).
func GetAllUsers(c *gin.Context) {
	page, pageSize := pageParams(c)
	role, _ := strconv.Atoi(c.Query("role"))
	status, _ := strconv.Atoi(c.Query("status"))
	data, err := service.ListUsers(service.UserListQuery{
		Keyword:   c.Query("keyword"),
		Role:      role,
		Status:    status,
		SortBy:    c.Query("sort_by"),
		SortOrder: c.Query("sort_order"),
		Page:      page,
		PageSize:  pageSize,
	})
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, data)
}

// GetUser handles GET /api/user/:id (admin).
func GetUser(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, model.ErrUserNotFound)
		return
	}
	user, err := model.GetUserById(id)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, service.ToUserView(user))
}

// CreateUser handles POST /api/user/ (admin). Self sign-up does not exist.
func CreateUser(c *gin.Context) {
	var req dto.UserRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	user, err := service.CreateUserByAdmin(req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, service.ToUserView(user))
}

// UpdateUser handles PUT /api/user/ (admin).
func UpdateUser(c *gin.Context) {
	var req dto.UserRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil || req.Id <= 0 {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	user, err := service.UpdateUserByAdmin(middleware.GetUserId(c), req)
	if err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, service.ToUserView(user))
}

// DeleteUser handles DELETE /api/user/:id (admin).
func DeleteUser(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		common.ApiError(c, model.ErrUserNotFound)
		return
	}
	if err := service.DeleteUserByAdmin(middleware.GetUserId(c), id); err != nil {
		common.ApiError(c, err)
		return
	}
	common.ApiSuccess(c, nil)
}

// ManageUser handles POST /api/user/manage (admin): enable / disable / promote / demote / delete.
func ManageUser(c *gin.Context) {
	var req dto.ManageUserRequest
	if err := common.DecodeJson(c.Request.Body, &req); err != nil || req.Id <= 0 {
		common.ApiErrorMsg(c, "无效的参数")
		return
	}
	user, err := service.ManageUser(middleware.GetUserId(c), req.Id, strings.TrimSpace(req.Action))
	if err != nil {
		common.ApiError(c, err)
		return
	}
	if user == nil {
		common.ApiSuccess(c, nil)
		return
	}
	common.ApiSuccess(c, service.ToUserView(user))
}

// GetGroups handles GET /api/group/ (admin). The platform has no user groups; the user management
// page's group filter only gets the single "default" group every user reports.
func GetGroups(c *gin.Context) {
	common.ApiSuccess(c, []string{"default"})
}

// GetPermissionCatalog handles GET /api/authz/catalog. The platform has no per-admin permission
// matrix (two fixed roles), so the catalog is empty and the frontend hides the editor.
func GetPermissionCatalog(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"resources": []any{}, "roles": []any{}})
}

func authBundleData(bundle *service.AuthBundle, user *model.User) gin.H {
	return gin.H{
		"access_token":      bundle.AccessToken,
		"token_type":        bundle.TokenType,
		"access_expires_at": bundle.AccessExpiresAt,
		"user":              service.ToSelfView(user),
		"session":           bundle.Session,
	}
}

func writeAuthError(c *gin.Context, err error) {
	status, code := service.AuthErrorStatus(err)
	if status == http.StatusInternalServerError {
		common.SysError("auth: " + err.Error())
	}
	c.JSON(status, gin.H{"success": false, "code": code, "message": http.StatusText(status)})
}

// pageParams reads new-api's paging query (p / page, page_size / size), page_size capped at 100.
func pageParams(c *gin.Context) (int, int) {
	page, _ := strconv.Atoi(c.DefaultQuery("p", c.Query("page")))
	if page < 1 {
		page = 1
	}
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", c.Query("size")))
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 100 {
		pageSize = 100
	}
	return page, pageSize
}
