package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"incident-lens/internal/config"
	"incident-lens/internal/incidents"
	"incident-lens/internal/investigation"
)

type demoGuideStore struct {
	incidents.Store
}

func (demoGuideStore) ListByOwner(context.Context, string) ([]incidents.Incident, error) {
	return []incidents.Incident{
		{FixtureKey: "deployment-latency", Service: "checkout", SourceMode: "fixture"},
		{Service: "checkout", SourceMode: "fixture"},
	}, nil
}

func TestOnlySeededIncidentsIncludeDemoGuide(t *testing.T) {
	router := newRouter(config.Config{}, demoGuideStore{}, func(c *gin.Context) {}, &investigation.Service{})
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest("GET", "/api/incidents", nil))
	var items []map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &items); err != nil || response.Code != 200 || len(items) != 2 {
		t.Fatalf("expected two incidents, got status %d and body %s", response.Code, response.Body)
	}
	if guide, ok := items[0]["demo_guide"].(string); !ok || !strings.Contains(guide, "checkout slowdown") {
		t.Errorf("expected the checkout demo walkthrough, got %v", items[0]["demo_guide"])
	}
	if _, ok := items[1]["demo_guide"]; ok {
		t.Error("a manually created incident should not include the seeded demo guide")
	}
}

func TestWebRoutes(t *testing.T) {
	router := newRouter(config.Config{}, nil, func(c *gin.Context) { c.AbortWithStatus(401) }, &investigation.Service{})
	for _, test := range []struct {
		path, text string
		status     int
	}{
		{"/", "/workspace.js", 200},
		{"/workspace.js", "renderRoute", 200},
		{"/workspace.css", ".incident-nav", 200},
		{"/playground/", "Incident playground", 200},
		{"/playground/playground.js", "loadScenarios", 200},
		{"/playground/scenarios", "Checkout latency after deployment", 200},
		{"/api/evaluation/sample", "", 401},
		{"/api/incidents/507f1f77bcf86cd799439011/analyses/latest", "", 401},
	} {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest("GET", test.path, nil))
		if response.Code != test.status || !strings.Contains(response.Body.String(), test.text) {
			t.Errorf("%s: got status %d, want %d with %q", test.path, response.Code, test.status, test.text)
		}
	}
}
