package main

import (
	"context"
	"embed"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/touwaeriol/newapi-keyload/common"
	"github.com/touwaeriol/newapi-keyload/middleware"
	"github.com/touwaeriol/newapi-keyload/model"
	"github.com/touwaeriol/newapi-keyload/router"
	"github.com/touwaeriol/newapi-keyload/service"
	"github.com/touwaeriol/newapi-keyload/service/authz"
	"github.com/touwaeriol/newapi-keyload/service/push"
)

// web/dist always contains .gitkeep, so the binary builds even before the frontend is built.
//
//go:embed all:web/dist
var buildFS embed.FS

func main() {
	cfg := common.LoadConfig()
	if cfg.CryptoSecret == "" {
		common.FatalLog("CRYPTO_SECRET is required (encrypts site credentials)")
	}
	if cfg.SessionSecret == "" {
		common.FatalLog("SESSION_SECRET is required")
	}

	if err := model.InitDB(cfg.SQLDSN); err != nil {
		common.FatalLog("failed to init database: " + err.Error())
	}
	defer func() {
		if err := model.CloseDB(); err != nil {
			common.SysError("failed to close database: " + err.Error())
		}
	}()
	if err := common.InitRedis(cfg.RedisConnString); err != nil {
		common.FatalLog("failed to init Redis: " + err.Error())
	}
	if !common.RedisEnabled {
		common.SysLog("login failure limiting uses in-process counters (Redis disabled); do not run several instances")
	}
	if err := service.InitOptionMap(); err != nil {
		common.FatalLog("failed to load options: " + err.Error())
	}
	if _, err := authz.Enforcer(); err != nil {
		common.FatalLog("failed to load authorization policies: " + err.Error())
	}
	if err := service.EnsureInitialAdmin(cfg.InitialAdminUsername, cfg.InitialAdminPassword); err != nil {
		common.FatalLog("failed to create initial admin: " + err.Error())
	}

	// push engine: worker pool + re-queue records left pending by a restart
	push.Default.Start()
	if err := push.Default.Recover(); err != nil {
		common.SysError("failed to re-queue pending pushes: " + err.Error())
	}
	if cfg.SyncEnabled {
		scheduler, err := push.Default.StartScheduler()
		if err != nil {
			common.FatalLog("failed to start sync scheduler: " + err.Error())
		}
		defer func() { _ = scheduler.Shutdown() }()
	}

	gin.SetMode(cfg.GinMode)
	engine := gin.New()
	engine.Use(middleware.Recover(), middleware.RequestId())
	if cfg.Debug {
		engine.Use(gin.Logger())
	}
	router.SetRouter(engine, router.WebAssets{BuildFS: buildFS})

	srv := &http.Server{Addr: ":" + strconv.Itoa(cfg.Port), Handler: engine}
	go func() {
		common.SysLogf("KeyDispatch %s listening on :%d", common.Version, cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			common.FatalLog("server error: " + err.Error())
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		common.SysError("shutdown error: " + err.Error())
	}
}
