package incidents

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"incident-lens/internal/auth"
)

func RegisterRoutes(router *gin.Engine, store Store, authenticate gin.HandlerFunc, allowedLokiURL string) {
	routes := router.Group("/api/incidents", authenticate)
	routes.GET("", func(c *gin.Context) {
		items, err := store.ListByOwner(c.Request.Context(), auth.OwnerSub(c))
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusOK, items)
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
		saved, err := store.Create(c.Request.Context(), auth.OwnerSub(c), incident)
		if err != nil {
			writeError(c, err)
			return
		}
		c.JSON(http.StatusCreated, saved)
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
		c.JSON(http.StatusOK, incident)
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
		c.JSON(http.StatusOK, saved)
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
