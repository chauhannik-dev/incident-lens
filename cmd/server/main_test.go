package main

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"incident-lens/internal/config"
	"incident-lens/internal/investigation"
)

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
