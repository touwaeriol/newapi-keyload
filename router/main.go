package router

import (
	"github.com/gin-gonic/gin"
)

// SetRouter registers API routes and the embedded SPA.
func SetRouter(engine *gin.Engine, assets WebAssets) {
	SetApiRouter(engine)
	SetWebRouter(engine, assets)
}
