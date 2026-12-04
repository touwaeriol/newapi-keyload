package router

import (
	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/controller"
	"github.com/touwaeriol/newapi-keyload/middleware"
)

// SetApiRouter registers /api routes. Routes behind `auth` require login (401) and must be
// allowed for the user's role in service/authz/policy.csv (403 otherwise). Later tasks add
// /api/site (sites, templates), /api/channel (channels, push), /api/push_log, /api/kd (overview)
// to the auth group together with their policy lines.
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
		auth.GET("/group/", controller.GetGroups)
	}
}
