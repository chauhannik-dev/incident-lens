package investigation

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"incident-lens/internal/auth"
	"incident-lens/internal/incidents"
)

func RegisterRoutes(router *gin.Engine, service *Service, authenticate gin.HandlerFunc) {
	routes := router.Group("/api", authenticate)
	routes.POST("/demo/seed", func(c *gin.Context) {
		items, err := service.Seed(c.Request.Context(), auth.OwnerSub(c))
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"incidents": items})
	})
	routes.POST("/demo/reset", func(c *gin.Context) {
		items, err := service.Reset(c.Request.Context(), auth.OwnerSub(c))
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"incidents": items})
	})
	routes.POST("/incidents/:id/evidence", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		items, err := service.CollectEvidence(c.Request.Context(), auth.OwnerSub(c), id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"evidence": items, "count": len(items), "source": "fixture"})
	}))
	routes.GET("/incidents/:id/evidence", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		items, err := service.ListEvidence(c.Request.Context(), auth.OwnerSub(c), id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"evidence": items, "count": len(items)})
	}))
	routes.POST("/incidents/:id/analyze", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		item, err := service.Analyze(c.Request.Context(), auth.OwnerSub(c), id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}))
	routes.GET("/incidents/:id/analyses/latest", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		item, err := service.LatestAnalysis(c.Request.Context(), auth.OwnerSub(c), id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}))
	routes.POST("/analyses/:analysisID/feedback", func(c *gin.Context) {
		id, err := bson.ObjectIDFromHex(c.Param("analysisID"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid analysis ID"})
			return
		}
		var body struct {
			Rating string `json:"rating"`
			Note   string `json:"note"`
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
		if err := c.ShouldBindJSON(&body); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid feedback JSON"})
			return
		}
		item, err := service.SaveFeedback(c.Request.Context(), auth.OwnerSub(c), id, body.Rating, body.Note)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	})
}

func withIncidentID(handler func(*gin.Context, bson.ObjectID)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := bson.ObjectIDFromHex(c.Param("id"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid incident ID"})
			return
		}
		handler(c, id)
	}
}

func writeInvestigationError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, incidents.ErrNotFound), errors.Is(err, mongo.ErrNoDocuments):
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
	case errors.Is(err, ErrInvalidFeedback), errors.Is(err, ErrUnsupportedSource), errors.Is(err, ErrEvidenceUnavailable):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "investigation operation failed"})
	}
}
