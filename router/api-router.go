package router

import (
	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/controller"
	"github.com/touwaeriol/newapi-keyload/middleware"
)

// SetApiRouter registers /api routes. Routes behind `auth` require login (401) and must be
// allowed for the user's role in service/authz/policy.csv (403 otherwise).
func SetApiRouter(engine *gin.Engine) {
	api := engine.Group("/api")
	api.GET("/status", controller.GetStatus)
	api.GET("/setup", controller.GetSetup)
	api.GET("/notice", controller.GetNotice)
	api.GET("/about", controller.GetEmptyContent)
	api.GET("/home_page_content", controller.GetEmptyContent)

	// Public auth endpoints. There is no sign-up endpoint: accounts are created by admins.
	api.POST("/user/login", controller.Login)
	api.POST("/user/auth/refresh", controller.RefreshAuth)
	api.POST("/user/auth/logout", controller.AuthLogout)

	auth := api.Group("", middleware.UserAuth(), middleware.Authorize())
	{
		auth.GET("/user/self", controller.GetSelf)
		auth.PUT("/user/self", controller.UpdateSelf)

		auth.GET("/user/", controller.GetAllUsers)
		auth.GET("/user/search", controller.GetAllUsers)
		auth.GET("/user/:id", controller.GetUser)
		auth.POST("/user/", controller.CreateUser)
		auth.PUT("/user/", controller.UpdateUser)
		auth.DELETE("/user/:id", controller.DeleteUser)
		auth.DELETE("/user/:id/", controller.DeleteUser) // new-api frontend calls it with a trailing slash
		auth.POST("/user/manage", controller.ManageUser)

		auth.GET("/option/", controller.GetOptions)
		auth.PUT("/option/", controller.UpdateOption)

		auth.GET("/authz/catalog", controller.GetPermissionCatalog)
		auth.GET("/user/2fa/status", controller.Get2FAStatus)
		auth.GET("/user/passkey", controller.GetPasskeyStatus)
		auth.GET("/channel/models", controller.GetChannelModels)
		auth.GET("/channel/ops", controller.GetChannelOps)
		auth.GET("/group/", controller.GetGroups)
		auth.GET("/prefill_group", controller.GetPrefillGroups)

		// channels (suppliers see / change only their own; new-api contract, with and without trailing slash)
		for _, path := range []string{"/channel", "/channel/"} {
			auth.GET(path, controller.GetAllChannels)
			auth.POST(path, controller.AddChannel)
			auth.PUT(path, controller.UpdateChannel)
		}
		auth.GET("/channel/search", controller.GetAllChannels)
		auth.GET("/channel/kd_meta", controller.GetChannelsKdMeta)
		auth.GET("/channel/push_preview", controller.GetPushPreview)
		auth.POST("/channel/status/batch", controller.BatchUpdateChannelStatus)
		auth.POST("/channel/batch", controller.DeleteChannelBatch)
		auth.POST("/channel/batch/tag", controller.BatchSetChannelTag)
		auth.GET("/channel/:id", controller.GetChannel)
		auth.DELETE("/channel/:id", controller.DeleteChannel)
		auth.POST("/channel/:id/status", controller.UpdateChannelStatus)
		auth.POST("/channel/:id/push", controller.PushChannel)
		auth.DELETE("/channel/:id/push/:siteId", controller.WithdrawChannelPush) // admin
		auth.POST("/channel/:id/kd_delete/:step", controller.ChannelDeleteStep)

		auth.GET("/push_log/", controller.GetPushLogs)
		auth.GET("/kd/overview", controller.GetOverview)
		auth.GET("/kd/site_names", controller.GetSiteNames)

		// sites and templates (admin)
		auth.GET("/site/", controller.GetSites)
		auth.POST("/site/", controller.CreateSite)
		auth.PUT("/site/", controller.UpdateSite)
		auth.GET("/site/templates", controller.GetAllTemplates)
		auth.POST("/site/test", controller.TestSite)
		auth.GET("/site/:id", controller.GetSite)
		auth.DELETE("/site/:id", controller.DeleteSite)
		auth.POST("/site/:id/test", controller.TestSite)
		auth.POST("/site/:id/sync", controller.SyncSite)
		auth.GET("/site/:id/sync_logs", controller.GetSyncLogs)
		auth.POST("/site/:id/template", controller.SaveTemplate)
		auth.PUT("/site/:id/template", controller.SaveTemplate)
		auth.DELETE("/site/:id/template/:tid", controller.DeleteTemplate)
	}
}
