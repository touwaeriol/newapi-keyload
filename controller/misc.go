package controller

import (
	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
)

// GetStatus returns public system status consumed by the frontend on boot.
// Keys follow new-api's /api/status so the reused frontend can read them.
func GetStatus(c *gin.Context) {
	common.ApiSuccess(c, gin.H{
		"system_name":                       common.SystemName,
		"version":                           common.Version,
		"start_time":                        common.StartTime,
		"setup":                             true,
		"quota_per_unit":                    500000,
		"display_in_currency":               false,
		"quota_display_type":                "TOKENS",
		"register_enabled":                  false,
		"self_use_mode_enabled":             true,
		"password_login_encryption_enabled": false,
		"passkey_login":                     false,
		"github_oauth":                      false,
		"wechat_login":                      false,
		"enable_task":                       false,
		"enable_drawing":                    false,
		"demo_site_enabled":                 false,
	})
}

// ApiNotFound answers unknown /api routes with JSON instead of the SPA page.
func ApiNotFound(c *gin.Context) {
	c.JSON(404, gin.H{"success": false, "message": "API not found: " + c.Request.Method + " " + c.Request.URL.Path})
}
