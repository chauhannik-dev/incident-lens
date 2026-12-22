package investigation

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"incident-lens/internal/analysis"
	"incident-lens/internal/auth"
	"incident-lens/internal/evidence"
	"incident-lens/internal/incidents"
)

func RegisterRoutes(router *gin.Engine, service *Service, authenticate gin.HandlerFunc) {
	routes := router.Group("/api", authenticate)
	routes.GET("/evaluation/sample", func(c *gin.Context) {
		report, err := EvaluateFixtures(c.Request.Context(), nil)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, report)
	})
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
		items, err := service.CollectEvidence(c.Request.Context(), auth.OwnerSub(c), id, c.Query("refresh") == "true")
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"evidence": items, "count": len(items)})
	}))
	routes.POST("/incidents/:id/telemetry", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		var observations []TelemetryObservation
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 64<<10)
		if c.ShouldBindJSON(&observations) != nil {
			writeInvestigationError(c, ErrInvalidTelemetry)
			return
		}
		items, err := service.ImportTelemetry(c.Request.Context(), auth.OwnerSub(c), id, observations)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusCreated, gin.H{"evidence": items})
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
		var body struct {
			Mode string `json:"mode"`
		}
		body.Mode = "sample"
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<10)
		if err := json.NewDecoder(c.Request.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid analysis request"})
			return
		}
		if body.Mode == "" {
			body.Mode = "sample"
		}
		item, err := service.Analyze(c.Request.Context(), auth.OwnerSub(c), id, body.Mode)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusCreated, item)
	}))

	routes.GET("/incidents/:id/similar", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		ctx, owner := c.Request.Context(), auth.OwnerSub(c)
		current, err := service.incidents.GetByID(ctx, owner, id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		candidates, err := service.incidents.ListByOwner(ctx, owner)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, matchIncidents(current, candidates))
	}))
	routes.GET("/incidents/:id/analyses", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		owner := auth.OwnerSub(c)
		if _, err := service.incidents.GetByID(c.Request.Context(), owner, id); err != nil {
			writeInvestigationError(c, err)
			return
		}
		items, err := service.analyses.ListByIncident(c.Request.Context(), owner, id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, items)
	}))
	routes.GET("/incidents/:id/analyses/:analysisID/evidence", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		analysisID, err := bson.ObjectIDFromHex(c.Param("analysisID"))
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid analysis ID"})
			return
		}
		ctx, owner := c.Request.Context(), auth.OwnerSub(c)
		item, err := service.analyses.GetByID(ctx, owner, analysisID)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		if item.IncidentID != id {
			writeInvestigationError(c, ErrNotFound)
			return
		}
		var records []evidence.Evidence
		if item.SnapshotID.IsZero() {
			records, err = service.evidence.Legacy(ctx, owner, id)
		} else {
			records, err = service.evidence.Snapshot(ctx, owner, id, item.SnapshotID)
		}
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"evidence": records})
	}))
	routes.GET("/incidents/:id/analyses/latest", withIncidentID(func(c *gin.Context, id bson.ObjectID) {
		item, err := service.LatestAnalysis(c.Request.Context(), auth.OwnerSub(c), id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, item)
	}))
	routes.PUT("/analyses/:analysisID/hypotheses/:index/review", func(c *gin.Context) {
		id, idErr := bson.ObjectIDFromHex(c.Param("analysisID"))
		index, indexErr := strconv.Atoi(c.Param("index"))
		var review analysis.Review
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
		if idErr != nil || indexErr != nil || index < 0 || c.ShouldBindJSON(&review) != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid hypothesis review"})
			return
		}
		review.Note = strings.TrimSpace(review.Note)
		if !slices.Contains([]string{"investigating", "supported", "rejected", "confirmed", "inconclusive"}, review.Status) ||
			len(review.Note) > 4000 || (review.Status == "confirmed" && review.Note == "") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "choose a review status and explain confirmed findings"})
			return
		}
		ctx, owner := c.Request.Context(), auth.OwnerSub(c)
		item, err := service.analyses.GetByID(ctx, owner, id)
		if err != nil {
			writeInvestigationError(c, err)
			return
		}
		if index >= len(item.Result.Hypotheses) {
			writeInvestigationError(c, ErrNotFound)
			return
		}
		if !review.CounterEvidenceID.IsZero() && !slices.Contains(item.EvidenceIDs, review.CounterEvidenceID) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "choose evidence from this analysis run"})
			return
		}
		if err := service.analyses.SaveReview(ctx, owner, id, index, review); err != nil {
			writeInvestigationError(c, err)
			return
		}
		c.JSON(http.StatusOK, review)
	})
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
	case errors.Is(err, ErrInvalidTelemetry), errors.Is(err, ErrInvalidFeedback), errors.Is(err, ErrUnsupportedSource), errors.Is(err, ErrEvidenceUnavailable), errors.Is(err, ErrInvalidAnalysisMode), errors.Is(err, ErrSampleUnavailable):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	case errors.Is(err, ErrLokiNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": "LOKI_NOT_CONFIGURED", "message": "Live Loki collection is not configured. Choose Fixture mode or configure Loki on the server."})
	case errors.Is(err, ErrLokiQueryFailed):
		c.JSON(http.StatusBadGateway, gin.H{"code": "LOKI_QUERY_FAILED", "message": err.Error()})
	case errors.Is(err, ErrAIDailyLimit):
		c.JSON(http.StatusTooManyRequests, gin.H{"code": "AI_DAILY_LIMIT_REACHED", "message": err.Error()})
	case errors.Is(err, ErrAIActive):
		c.JSON(http.StatusConflict, gin.H{"code": "AI_ANALYSIS_ACTIVE", "message": err.Error()})
	case errors.Is(err, ErrAIBusy):
		c.JSON(http.StatusTooManyRequests, gin.H{"code": "AI_SERVICE_BUSY", "message": err.Error()})
	case errors.Is(err, analysis.ErrModelQuota):
		c.JSON(http.StatusTooManyRequests, gin.H{"code": analysis.ErrModelQuota.Error(), "message": "The AI service quota or rate limit was reached. Your evidence is saved; Sample analysis remains available."})
	case errors.Is(err, analysis.ErrModelBilling):
		c.JSON(http.StatusPaymentRequired, gin.H{"code": analysis.ErrModelBilling.Error(), "message": "The AI service billing or prepaid balance needs attention. Your evidence is saved; Sample analysis remains available."})
	case errors.Is(err, analysis.ErrModelInvalidKey):
		c.JSON(http.StatusBadGateway, gin.H{"code": analysis.ErrModelInvalidKey.Error(), "message": "The AI service rejected its configured credentials. Your evidence is saved; Sample analysis remains available."})
	case errors.Is(err, analysis.ErrModelTimeout):
		c.JSON(http.StatusGatewayTimeout, gin.H{"code": analysis.ErrModelTimeout.Error(), "message": "The AI service timed out. Your evidence is saved; Sample analysis remains available."})
	case errors.Is(err, analysis.ErrModelUnavailable):
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": analysis.ErrModelUnavailable.Error(), "message": "The AI service is temporarily unavailable. Your evidence is saved; Sample analysis remains available."})
	case errors.Is(err, analysis.ErrModelRefused):
		c.JSON(http.StatusUnprocessableEntity, gin.H{"code": analysis.ErrModelRefused.Error(), "message": "The AI service did not provide an analysis for this evidence."})
	case errors.Is(err, analysis.ErrModelNotConfigured):
		c.JSON(http.StatusServiceUnavailable, gin.H{"code": analysis.ErrModelNotConfigured.Error(), "message": "AI analysis is not configured. Sample analysis remains available."})
	case errors.Is(err, analysis.ErrModelMalformed), errors.Is(err, analysis.ErrModelBadCitation), errors.Is(err, analysis.ErrModelRejected):
		c.JSON(http.StatusBadGateway, gin.H{"code": "MODEL_RESPONSE_INVALID", "message": "The AI service returned an unusable response. Your evidence is saved; Sample analysis remains available."})
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": "investigation operation failed"})
	}
}
