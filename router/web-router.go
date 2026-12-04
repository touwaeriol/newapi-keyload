package router

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"

	"github.com/gin-contrib/gzip"
	"github.com/gin-contrib/static"
	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/controller"
)

// WebAssets holds the embedded frontend build (web/dist).
type WebAssets struct {
	BuildFS embed.FS
}

const fallbackIndexPage = `<!doctype html><html><head><meta charset="utf-8"><title>KeyDispatch</title></head>` +
	`<body><p>Frontend not built. Run <code>make web</code> (bun run build in web/) and rebuild the binary.</p></body></html>`

// SetWebRouter serves the SPA: static files from web/dist, index.html for all other non-API paths.
func SetWebRouter(engine *gin.Engine, assets WebAssets) {
	indexPage, err := fs.ReadFile(assets.BuildFS, "web/dist/index.html")
	if err != nil {
		common.SysError("web/dist/index.html not embedded; serving placeholder page")
		indexPage = []byte(fallbackIndexPage)
	}
	frontendFS := common.EmbedFolder(assets.BuildFS, "web/dist")

	engine.NoRoute(
		gzip.Gzip(gzip.DefaultCompression),
		static.Serve("/", frontendFS),
		func(c *gin.Context) {
			if strings.HasPrefix(c.Request.URL.Path, "/api/") || c.Request.URL.Path == "/api" {
				controller.ApiNotFound(c)
				return
			}
			c.Header("Cache-Control", "no-cache")
			c.Data(http.StatusOK, "text/html; charset=utf-8", indexPage)
		},
	)
}
