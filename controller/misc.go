package controller

import (
	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/service"
)

const headerNavModulesOff = `{"home":false,"console":false,"pricing":{"enabled":false},"rankings":false,"docs":false,"about":false}`

// GetStatus returns public system status consumed by the frontend on boot.
// Keys follow new-api's /api/status so the reused frontend can read them. Login is username +
// password only and self sign-up is closed, so every other sign-in / sign-up switch is false.
func GetStatus(c *gin.Context) {
	options := service.AllOptionValues()
	common.ApiSuccess(c, gin.H{
		"system_name": options[service.OptionSystemName],
		"logo":        options[service.OptionLogo],
		// No public pages (home, pricing, rankings, docs, about): keep every header link off, and
		// no admin sidebar module filtering (the KeyDispatch sidebar is fixed per role).
		"HeaderNavModules":                  headerNavModulesOff,
		"SidebarModulesAdmin":               "",
		"default_collapse_sidebar":          service.GetOptionBool(service.OptionDefaultCollapseSidebar),
		"version":                           common.Version,
		"start_time":                        common.StartTime,
		"setup":                             true,
		"quota_per_unit":                    500000,
		"display_in_currency":               false,
		"quota_display_type":                "TOKENS",
		"docs_link":                         "",
		"chats":                             []any{},
		"password_login_enabled":            true,
		"register_enabled":                  false,
		"password_register_enabled":         false,
		"email_verification":                false,
		"self_use_mode_enabled":             true,
		"password_login_encryption_enabled": false,
		"turnstile_check":                   false,
		"passkey_login":                     false,
		"github_oauth":                      false,
		"discord_oauth":                     false,
		"linuxdo_oauth":                     false,
		"telegram_oauth":                    false,
		"wechat_login":                      false,
		"oidc_enabled":                      false,
		"user_agreement_enabled":            false,
		"privacy_policy_enabled":            false,
		"checkin_enabled":                   false,
		"enable_task":                       false,
		"enable_drawing":                    false,
		"demo_site_enabled":                 false,
	})
}

// GetSetup handles GET /api/setup (public). The reused frontend redirects to its setup wizard
// when status is false; the platform is initialised from environment variables instead
// (INITIAL_ADMIN_USERNAME / INITIAL_ADMIN_PASSWORD), so setup is always reported as done.
func GetSetup(c *gin.Context) {
	common.ApiSuccess(c, gin.H{"status": true, "root_init": true, "database_type": "postgres"})
}

// ApiNotFound answers unknown /api routes with JSON instead of the SPA page.
func ApiNotFound(c *gin.Context) {
	c.JSON(404, gin.H{"success": false, "message": "API not found: " + c.Request.Method + " " + c.Request.URL.Path})
}
