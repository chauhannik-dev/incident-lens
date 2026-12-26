package incidents

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"incident-lens/internal/auth"
)

type incidentResponse struct {
	Incident
	DemoGuide string `json:"demo_guide,omitempty"`
}

func RegisterRoutes(router *gin.Engine, store Store, authenticate gin.HandlerFunc, allowedLokiURL string, demoGuides map[string]string) {
	describe := func(incident Incident) incidentResponse {
		return incidentResponse{Incident: incident, DemoGuide: demoGuides[incident.FixtureKey]}
	}
	routes := router.Group("/api/incidents", authenticate)
	routes.GET("", func(c *gin.Context) {
		items, err := store.ListByOwner(c.Request.Context(), auth.OwnerSub(c))
		if err != nil {
			writeError(c, err)
			return
		}
		response := make([]incidentResponse, len(items))
		for i, item := range items {
			response[i] = describe(item)
		}
		c.JSON(http.StatusOK, response)
	})
	routes.POST("", func(c *gin.Context) {
		var incident Incident
		if !bindIncident(c, &incident) {
			return
		}
		if incident.SourceMode == "loki" && incident.LokiURL != "" && strings.TrimRight(incident.LokiURL, "/") != allowedLokiURL {
			c.JSON(http.StatusBadRequest, gin.H{"error": "choose the configured Loki endpoint"})
			return
		}
		incident.Changes = nil
		incident.Postmortem = ""
		saved, err := store.Create(c.Request.Context(), auth.OwnerSub(c), incident)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, describe(saved))
	})
	routes.GET("/:id", func(c *gin.Context) {
		id, ok := incidentID(c)
		if !ok {
			return
		}
		incident, err := store.GetByID(c.Request.Context(), auth.OwnerSub(c), id)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, describe(incident))
	})
	routes.GET("/:id/github-deployments", func(c *gin.Context) {
		id, ok := incidentID(c)
		if !ok {
			return
		}
		ctx := c.Request.Context()
		incident, err := store.GetByID(ctx, auth.OwnerSub(c), id)
		if err != nil {
			writeError(c, err)
			return
		}
		items, err := githubDeployments(ctx, c.Query("repository"), incident)
		if errors.Is(err, errInvalidGitHubRepo) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if err != nil {
			c.JSON(http.StatusBadGateway, gin.H{"error": "GitHub deployment lookup failed. Check repository visibility or retry later."})
			return
		}
		c.JSON(http.StatusOK, items)
	})
	routes.POST("/:id/changes", func(c *gin.Context) {
		id, err := bson.ObjectIDFromHex(c.Param("id"))
		var change Change
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
		if err != nil || c.ShouldBindJSON(&change) != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid deployment"})
			return
		}
		change.Title = strings.TrimSpace(change.Title)
		link, err := url.Parse(change.URL)
		if change.Title == "" || len(change.Title) > 160 || change.At.IsZero() || change.At.After(time.Now().Add(time.Minute)) ||
			len(change.URL) > 500 || (change.URL != "" && (err != nil || link.Scheme != "https" || link.Host == "" || link.User != nil)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "provide a title, a past deployment time, and an optional HTTPS link"})
			return
		}
		if err := store.AddChange(c.Request.Context(), auth.OwnerSub(c), id, change); err != nil {
			if errors.Is(err, ErrNotFound) {
				c.JSON(http.StatusNotFound, gin.H{"error": "incident not found"})
				return
			}
			c.JSON(http.StatusInternalServerError, gin.H{"error": "could not save deployment"})
			return
		}
		c.JSON(http.StatusCreated, change)
	})
	routes.PUT("/:id/postmortem", func(c *gin.Context) {
		id, ok := incidentID(c)
		if !ok {
			return
		}
		var body struct {
			Markdown string `json:"markdown"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 128<<10)
		if c.ShouldBindJSON(&body) != nil || strings.TrimSpace(body.Markdown) == "" || len(body.Markdown) > 20_000 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "provide a reviewed postmortem of up to 20,000 bytes"})
			return
		}
		if err := store.SavePostmortem(c.Request.Context(), auth.OwnerSub(c), id, body.Markdown); err != nil {
			writeError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})
	routes.PUT("/:id", func(c *gin.Context) {
		id, ok := incidentID(c)
		if !ok {
			return
		}
		var incident Incident
		if !bindIncident(c, &incident) {
			return
		}
		incident.ID = id
		saved, err := store.Update(c.Request.Context(), auth.OwnerSub(c), incident)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, describe(saved))
	})
	routes.DELETE("/:id", func(c *gin.Context) {
		id, ok := incidentID(c)
		if !ok {
			return
		}
		if err := store.Delete(c.Request.Context(), auth.OwnerSub(c), id); err != nil {
			writeError(c, err)
			return
		}
		c.Status(http.StatusNoContent)
	})
}

func bindIncident(c *gin.Context, incident *Incident) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
	if err := c.ShouldBindJSON(incident); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid incident JSON"})
		return false
	}
	return true
}

func incidentID(c *gin.Context) (bson.ObjectID, bool) {
	id, err := bson.ObjectIDFromHex(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid incident ID"})
		return bson.ObjectID{}, false
	}
	return id, true
}

func writeError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		c.JSON(http.StatusNotFound, gin.H{"error": "incident not found"})
	case errors.Is(err, ErrInvalidIncident):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "incident operation failed"})
	}
}
