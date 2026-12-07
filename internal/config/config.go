package config

import (
	"fmt"
	"os"
	"strings"
)

type Config struct {
	HTTPAddr      string
	Environment   string
	MongoURI      string
	MongoDB       string
	Auth0Domain   string
	Auth0ClientID string
	Auth0Audience string
	GeminiAPIKey  string
	GeminiModel   string
	LokiURL       string
	LokiPublicURL string
	LokiUser      string
	LokiAPIKey    string
}

func Load() (Config, error) {
	port := valueOr("PORT", "8080")
	cfg := Config{
		HTTPAddr:      valueOr("HTTP_ADDR", ":"+port),
		Environment:   valueOr("APP_ENV", "development"),
		MongoURI:      strings.TrimSpace(os.Getenv("MONGODB_URI")),
		MongoDB:       valueOr("MONGODB_DATABASE", "incident_lens"),
		Auth0Domain:   strings.TrimSpace(os.Getenv("AUTH0_DOMAIN")),
		Auth0ClientID: strings.TrimSpace(os.Getenv("AUTH0_CLIENT_ID")),
		Auth0Audience: strings.TrimSpace(os.Getenv("AUTH0_AUDIENCE")),
		GeminiAPIKey:  strings.TrimSpace(os.Getenv("GEMINI_API_KEY")),
		GeminiModel:   strings.TrimSpace(os.Getenv("GEMINI_MODEL")),
		LokiURL:       strings.TrimRight(strings.TrimSpace(os.Getenv("LOKI_URL")), "/"),
		LokiPublicURL: strings.TrimRight(strings.TrimSpace(os.Getenv("LOKI_PUBLIC_URL")), "/"),
		LokiUser:      strings.TrimSpace(os.Getenv("LOKI_USER")),
		LokiAPIKey:    strings.TrimSpace(os.Getenv("LOKI_API_KEY")),
	}
	if !strings.HasPrefix(cfg.HTTPAddr, ":") && !strings.Contains(cfg.HTTPAddr, ":") {
		return Config{}, fmt.Errorf("HTTP_ADDR must be a host:port or :port, got %q", cfg.HTTPAddr)
	}
	if strings.TrimSpace(cfg.Environment) == "" {
		return Config{}, fmt.Errorf("APP_ENV must not be empty")
	}
	if cfg.MongoURI == "" {
		return Config{}, fmt.Errorf("MONGODB_URI must not be empty")
	}
	if cfg.Auth0Domain == "" || cfg.Auth0ClientID == "" || cfg.Auth0Audience == "" {
		return Config{}, fmt.Errorf("AUTH0_DOMAIN, AUTH0_CLIENT_ID, and AUTH0_AUDIENCE must not be empty")
	}
	if cfg.GeminiAPIKey != "" && cfg.GeminiModel == "" {
		return Config{}, fmt.Errorf("GEMINI_MODEL must not be empty when GEMINI_API_KEY is configured")
	}
	if (cfg.LokiUser == "") != (cfg.LokiAPIKey == "") {
		return Config{}, fmt.Errorf("LOKI_USER and LOKI_API_KEY must either both be set or both be empty")
	}
	return cfg, nil
}

func valueOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
