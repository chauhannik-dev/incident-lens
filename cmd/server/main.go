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
	"incident-lens/fixtures"
	"incident-lens/internal/analysis"
	"incident-lens/internal/auth"
	"incident-lens/internal/config"
	"incident-lens/internal/evidence"
	"incident-lens/internal/feedback"
	"incident-lens/internal/incidents"
	"incident-lens/internal/investigation"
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
	lokiSource, err := investigation.NewLokiSource(cfg.LokiURL, cfg.LokiUser, cfg.LokiAPIKey)
	if err != nil {
		return fmt.Errorf("invalid Loki configuration: %w", err)
	}
	investigationService, err := investigation.New(
		incidentRepository,
		evidence.NewRepository(db.Database),
		analysis.NewRepository(db.Database),
		feedback.NewRepository(db.Database),
		geminiAnalyzer(cfg),
		cfg.AIModel,
		lokiSource,
		investigation.NewAIUsageStore(db.Database),
	)
	if err != nil {
		return fmt.Errorf("load bundled investigation fixtures: %w", err)
	}

	router := newRouter(cfg, incidentRepository, authenticate, investigationService)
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

func newRouter(cfg config.Config, incidentStore incidents.Store, authenticate gin.HandlerFunc, investigationService *investigation.Service) *gin.Engine {
	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery())
	router.GET("/api/auth/config", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"domain":        cfg.Auth0Domain,
			"clientId":      cfg.Auth0ClientID,
			"audience":      cfg.Auth0Audience,
			"aiEnabled":     cfg.AIAPIKey != "" && cfg.AIModel != "",
			"lokiEnabled":   cfg.LokiURL != "",
			"lokiPublicUrl": cfg.LokiPublicURL,
		})
	})

	router.GET("/api/health", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":      "ok",
			"environment": cfg.Environment,
			"mode":        map[bool]string{true: "fixture-and-loki", false: "fixture-only"}[cfg.LokiURL != ""],
		})
	})
	scenarios, scenarioErr := fixtures.Load()
	demoGuides := make(map[string]string, len(scenarios))
	for _, scenario := range scenarios {
		demoGuides[scenario.Key] = scenario.Guide
	}
	incidents.RegisterRoutes(router, incidentStore, authenticate, cfg.LokiPublicURL, demoGuides)
	investigation.RegisterRoutes(router, investigationService, authenticate)
	router.GET("/api/auth/me", authenticate, func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"sub": auth.OwnerSub(c)})
	})

	staticFS, err := fs.Sub(webFiles, "web")
	if err != nil {
		panic(err)
	}
	router.GET("/playground/scenarios", func(c *gin.Context) {
		if scenarioErr != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load scenarios"})
			return
		}
		c.JSON(http.StatusOK, scenarios)
	})
	staticServer := http.FileServer(http.FS(staticFS))
	router.NoRoute(func(c *gin.Context) {
		staticServer.ServeHTTP(c.Writer, c.Request)
	})
	return router
}

func geminiAnalyzer(cfg config.Config) analysis.Analyzer {
	if cfg.AIAPIKey == "" || cfg.AIModel == "" {
		return nil
	}
	return analysis.NewGemini(cfg.AIAPIKey, cfg.AIModel)
}
