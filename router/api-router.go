package router

import (
	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/controller"
)

// SetApiRouter registers /api routes. Later tasks add groups here:
// /api/user (accounts), /api/option (settings), /api/site (sites, templates),
// /api/channel (channels, push), /api/push_log, /api/kd (overview).
func SetApiRouter(engine *gin.Engine) {
	api := engine.Group("/api")
	api.GET("/status", controller.GetStatus)
}
