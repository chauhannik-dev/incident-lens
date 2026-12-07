package main

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"incident-lens/internal/auth"
	"incident-lens/internal/config"
	"incident-lens/internal/incidents"
	"incident-lens/internal/storage"
)

//go:embed web
var webFiles embed.FS

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}

	if cfg.Environment == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	authenticate, err := auth.NewMiddleware(cfg.Auth0Domain, cfg.Auth0Audience)
	if err != nil {
		return fmt.Errorf("invalid Auth0 configuration: %w", err)
	}
	startupCtx, cancelStartup := context.WithTimeout(context.Background(), 10*time.Second)
	db, err := storage.Connect(startupCtx, cfg.MongoURI, cfg.MongoDB)
	cancelStartup()
	if err != nil {
		return errors.New("database startup failed; check MongoDB configuration and connectivity")
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := db.Close(closeCtx); err != nil {
			logger.Error("database shutdown failed")
		}
	}()
	incidentRepository := incidents.NewRepository(db.Database)
	indexCtx, cancelIndexes := context.WithTimeout(context.Background(), 10*time.Second)
	err = incidentRepository.EnsureIndexes(indexCtx)
	if err != nil {
		cancelIndexes()
		return errors.New("database setup failed; unable to prepare incident indexes")
	}
	err = db.EnsureIndexes(indexCtx)
	cancelIndexes()
	if err != nil {
		return errors.New("database setup failed; unable to prepare data indexes")
	}

	router := newRouter(cfg, incidentRepository, authenticate)
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("server shutdown failed", "error", err)
		}
	}()

	logger.Info("server starting", "addr", cfg.HTTPAddr, "environment", cfg.Environment)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("server stopped unexpectedly: %w", err)
	}
	logger.Info("server stopped")
	return nil
}

func newRouter(cfg config.Config, incidentStore incidents.Store, authenticate gin.HandlerFunc) *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())

	router.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":      "ok",
			"environment": cfg.Environment,
			"mode":        "fixture-only",
		})
	})
	incidents.RegisterRoutes(router, incidentStore, authenticate)
	router.GET("/api/auth/me", authenticate, func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"sub": auth.OwnerSub(c)})
	})

	staticFS, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	staticServer := http.FileServer(http.FS(staticFS))
	router.NoRoute(func(c *gin.Context) {
		staticServer.ServeHTTP(c.Writer, c.Request)
	})
	return router
}
