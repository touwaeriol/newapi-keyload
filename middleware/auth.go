package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/service"
	"github.com/touwaeriol/newapi-keyload/service/authz"
	"gorm.io/gorm"
)

const (
	ctxUserId    = "id"
	ctxUserRole  = "role"
	ctxUsername  = "username"
	ctxSessionId = "session_id"
	ctxIdentity  = "auth_identity"
)

// UserAuth requires a valid dashboard access token ("Authorization: Bearer ..."); otherwise 401.
// Role and status come from the database on every request, so disabling a user or changing its
// role takes effect immediately.
func UserAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := BearerToken(c.GetHeader("Authorization"))
		if !ok {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"success": false, "code": "AUTH_UNAUTHORIZED", "message": "未登录或登录已过期"})
			return
		}
		user, identity, err := service.AuthenticateAccessToken(raw)
		if err != nil {
			status, code := service.AuthErrorStatus(err)
			if status == http.StatusInternalServerError {
				common.SysError("auth: " + err.Error())
			}
			c.AbortWithStatusJSON(status, gin.H{"success": false, "code": code, "message": "未登录或登录已过期"})
			return
		}
		c.Set(ctxUserId, user.Id)
		c.Set(ctxUserRole, user.Role)
		c.Set(ctxUsername, user.Username)
		c.Set(ctxSessionId, identity.SessionId)
		c.Set(ctxIdentity, identity)
		c.Next()
	}
}

// Authorize checks the logged-in user's role against the Casbin policies (service/authz/policy.csv)
// for the request path and method; otherwise 403. Use after UserAuth.
func Authorize() gin.HandlerFunc {
	return func(c *gin.Context) {
		allowed, err := authz.Allowed(c.GetInt(ctxUserRole), c.Request.URL.Path, c.Request.Method)
		if err != nil {
			common.SysError("authz: " + err.Error())
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"success": false, "message": "权限校验失败"})
			return
		}
		if !allowed {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"success": false, "code": "AUTH_INSUFFICIENT_PRIVILEGE", "message": "无权访问"})
			return
		}
		c.Next()
	}
}

// BearerToken extracts the token from an "Authorization: Bearer <token>" header.
func BearerToken(header string) (string, bool) {
	parts := strings.Fields(header)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || parts[1] == "" {
		return "", false
	}
	return parts[1], true
}

// GetUserId returns the logged-in user's id (0 when the route is not behind UserAuth).
func GetUserId(c *gin.Context) int {
	return c.GetInt(ctxUserId)
}

// GetUserRole returns the logged-in user's numeric role (constant.Role*).
func GetUserRole(c *gin.Context) int {
	return c.GetInt(ctxUserRole)
}

// IsAdmin reports whether the logged-in user is an admin (sees all data, not only its own).
func IsAdmin(c *gin.Context) bool {
	return model.IsAdminRole(GetUserRole(c))
}

// GetAuthIdentity returns the validated session identity of the request.
func GetAuthIdentity(c *gin.Context) (service.AuthIdentity, bool) {
	value, ok := c.Get(ctxIdentity)
	if !ok {
		return service.AuthIdentity{}, false
	}
	identity, ok := value.(service.AuthIdentity)
	return identity, ok
}

// OwnerScope limits a query to the logged-in user's rows unless the user is an admin.
// Usage: model.DB.Scopes(middleware.OwnerScope(c)).Find(&channels)
func OwnerScope(c *gin.Context) func(db *gorm.DB) *gorm.DB {
	return model.ScopeOwnedBy(GetUserId(c), IsAdmin(c))
}
