package investigation

import (
	"context"
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"incident-lens/fixtures"
	"incident-lens/internal/analysis"
	"incident-lens/internal/evidence"
	"incident-lens/internal/feedback"
	"incident-lens/internal/incidents"
)

var (
	ErrNotFound            = errors.New("resource not found")
	ErrInvalidFeedback     = errors.New("invalid feedback")
	ErrUnsupportedSource   = errors.New("fixture evidence is unavailable for this source mode")
	ErrEvidenceUnavailable = errors.New("collect evidence before requesting an analysis")
	ErrInvalidAnalysisMode = errors.New("analysis mode must be sample or ai")
	ErrSampleUnavailable   = errors.New("sample analysis is available only for fixture incidents")
	ErrAIDailyLimit        = errors.New("AI analysis is limited to three attempts per user per UTC day")
	ErrAIActive            = errors.New("an AI analysis is already active for this user")
	ErrAIBusy              = errors.New("AI analysis is currently busy; try again shortly")
)

type IncidentStore interface {
	Create(context.Context, string, incidents.Incident) (incidents.Incident, error)
	GetByID(context.Context, string, bson.ObjectID) (incidents.Incident, error)
	ListByOwner(context.Context, string) ([]incidents.Incident, error)
	ListFixturesByOwner(context.Context, string) ([]incidents.Incident, error)
	Delete(context.Context, string, bson.ObjectID) error
}

type EvidenceStore interface {
	SaveSnapshot(context.Context, string, bson.ObjectID, []evidence.Evidence) ([]evidence.Evidence, error)
	ListByIncident(context.Context, string, bson.ObjectID) ([]evidence.Evidence, error)
	Snapshot(context.Context, string, bson.ObjectID, bson.ObjectID) ([]evidence.Evidence, error)
	Legacy(context.Context, string, bson.ObjectID) ([]evidence.Evidence, error)
	DeleteByIncident(context.Context, string, bson.ObjectID) error
}

type AnalysisStore interface {
	SaveReview(context.Context, string, bson.ObjectID, int, analysis.Review) error
	ListByIncident(context.Context, string, bson.ObjectID) ([]analysis.Analysis, error)
	Create(context.Context, string, analysis.Analysis) (analysis.Analysis, error)
	LatestByIncident(context.Context, string, bson.ObjectID) (analysis.Analysis, error)
	GetByID(context.Context, string, bson.ObjectID) (analysis.Analysis, error)
	DeleteByIncident(context.Context, string, bson.ObjectID) error
}

type FeedbackStore interface {
	Create(context.Context, string, feedback.Feedback) (feedback.Feedback, error)
	DeleteByIncident(context.Context, string, bson.ObjectID) error
}

type AIUsageStore interface {
	Reserve(context.Context, string, time.Time) (string, error)
	Release(context.Context, string, time.Time, string) error
}

type Service struct {
	evidenceLocks [64]sync.Mutex
	incidents     IncidentStore
	evidence      EvidenceStore
	analyses      AnalysisStore
	feedback      FeedbackStore
	scenarios     []fixtures.Scenario
	model         analysis.Analyzer
	modelName     string
	loki          *LokiSource
	aiSlots       chan struct{}
	usage         AIUsageStore
}

func New(incidentStore IncidentStore, evidenceStore EvidenceStore, analysisStore AnalysisStore, feedbackStore FeedbackStore, model analysis.Analyzer, modelName string, loki *LokiSource, usage AIUsageStore) (*Service, error) {
	scenarios, err := fixtures.Load()
	if err != nil {
		return nil, err
	}
	return &Service{incidents: incidentStore, evidence: evidenceStore, analyses: analysisStore, feedback: feedbackStore, scenarios: scenarios, model: model, modelName: modelName, loki: loki, usage: usage, aiSlots: make(chan struct{}, 2)}, nil
}

func (s *Service) Seed(ctx context.Context, owner string) ([]incidents.Incident, error) {
	items, err := s.incidents.ListFixturesByOwner(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("list incidents for fixture seeding: %w", err)
	}
	existing := make(map[string]bool, len(items))
	for _, item := range items {
		existing[item.FixtureKey] = true
	}
	now := time.Now().UTC()
	for _, scenario := range s.scenarios {
		if existing[scenario.Key] {
			continue
		}
		_, err := s.incidents.Create(ctx, owner, incidents.Incident{
			Title: scenario.Title, Description: scenario.Description, Service: scenario.Service,
			Severity: scenario.Severity, FixtureKey: scenario.Key,
			StartsAt: now.Add(-scenario.Duration()), EndsAt: now,
		})
		if err != nil {
			return nil, fmt.Errorf("seed fixture incident %q: %w", scenario.Key, err)
		}
		existing[scenario.Key] = true
	}
	return s.incidents.ListByOwner(ctx, owner)
}

// Lock collection and import per owner so read-modify-write snapshots cannot
// overwrite another request on the same service instance.
func (s *Service) lockEvidence(owner string) func() {
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(owner))
	lock := &s.evidenceLocks[hash.Sum32()%uint32(len(s.evidenceLocks))]
	lock.Lock()
	return lock.Unlock
}

func (s *Service) Reset(ctx context.Context, owner string) ([]incidents.Incident, error) {
	defer s.lockEvidence(owner)()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := s.incidents.ListFixturesByOwner(ctx, owner)
	if err != nil {
		return nil, fmt.Errorf("list incidents for demo reset: %w", err)
	}
	for _, item := range items {
		if item.FixtureKey == "" {
			continue
		}
		if err := s.feedback.DeleteByIncident(ctx, owner, item.ID); err != nil {
			return nil, err
		}
		if err := s.analyses.DeleteByIncident(ctx, owner, item.ID); err != nil {
			return nil, err
		}
		if err := s.evidence.DeleteByIncident(ctx, owner, item.ID); err != nil {
			return nil, err
		}
		if err := s.incidents.Delete(ctx, owner, item.ID); err != nil {
			return nil, err
		}
	}
	return s.Seed(ctx, owner)
}

func (s *Service) CollectEvidence(ctx context.Context, owner string, incidentID bson.ObjectID, refresh bool) ([]evidence.Evidence, error) {
	defer s.lockEvidence(owner)()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	incident, err := s.incidents.GetByID(ctx, owner, incidentID)
	if errors.Is(err, incidents.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("load incident for evidence: %w", err)
	}
	current, err := s.evidence.ListByIncident(ctx, owner, incidentID)
	if err != nil {
		return nil, fmt.Errorf("check stored incident evidence: %w", err)
	}
	telemetry := make([]evidence.Evidence, 0, len(current))
	for _, record := range current {
		if record.SourceType == "metric" || record.SourceType == "trace" {
			telemetry = append(telemetry, record)
		}
	}
	if incident.SourceMode == "loki" {
		if len(current) > len(telemetry) && !refresh {
			return current, nil
		}
		records, err := s.loki.Collect(ctx, incident)
		if err != nil {
			return nil, err
		}
		return s.evidence.SaveSnapshot(ctx, owner, incidentID, append(records, telemetry...))
	}
	scenario, ok := s.scenarioFor(incident)
	if !ok {
		if len(current) > len(telemetry) && !refresh {
			return current, nil
		}
		return nil, ErrNotFound
	}
	if !refresh && len(current)-len(telemetry) == len(scenario.Logs) {
		return current, nil
	}
	records := fixtureEvidence(incident, scenario)
	return s.evidence.SaveSnapshot(ctx, owner, incidentID, append(records, telemetry...))
}

func fixtureEvidence(incident incidents.Incident, scenario fixtures.Scenario) []evidence.Evidence {
	span := incident.EndsAt.Sub(incident.StartsAt)
	durationMinutes := int(scenario.Duration() / time.Minute)
	records := make([]evidence.Evidence, len(scenario.Logs))
	for i, excerpt := range scenario.Logs {
		at := incident.StartsAt.Add(span * time.Duration(scenario.LogMinutes[i]) / time.Duration(durationMinutes))
		records[i] = evidence.Evidence{
			SourceType: "fixture", SourceName: scenario.Key, Timestamp: at,
			Excerpt: truncateRunes(excerpt, 1000), SourceReference: fixtureReference(scenario.Key, i),
			Labels: map[string]string{"service": incident.Service, "scenario": scenario.Key},
		}
	}
	// Log indices remain stable for saved sample citations, even when events are added earlier in the timeline.
	slices.SortStableFunc(records, func(a, b evidence.Evidence) int { return a.Timestamp.Compare(b.Timestamp) })
	return records
}

func fixtureReference(key string, index int) string {
	return fmt.Sprintf("fixture:%s:%d", key, index)
}

func (s *Service) Analyze(ctx context.Context, owner string, incidentID bson.ObjectID, mode string) (analysis.Analysis, error) {
	incident, err := s.incidents.GetByID(ctx, owner, incidentID)
	if errors.Is(err, incidents.ErrNotFound) {
		return analysis.Analysis{}, ErrNotFound
	}
	if err != nil {
		return analysis.Analysis{}, fmt.Errorf("load incident for analysis: %w", err)
	}
	items, err := s.evidence.ListByIncident(ctx, owner, incidentID)
	if err != nil {
		return analysis.Analysis{}, fmt.Errorf("load incident evidence: %w", err)
	}
	if len(items) == 0 {
		return analysis.Analysis{}, ErrEvidenceUnavailable
	}
	evidenceIDs := make([]bson.ObjectID, len(items))
	for i := range items {
		evidenceIDs[i] = items[i].ID
	}
	if mode == "ai" {
		if s.model == nil {
			return analysis.Analysis{}, analysis.ErrModelNotConfigured
		}
		select {
		case s.aiSlots <- struct{}{}:
			defer func() { <-s.aiSlots }()
		default:
			return analysis.Analysis{}, ErrAIBusy
		}
		reservation := ""
		if s.usage != nil {
			reservation, err = s.usage.Reserve(ctx, owner, time.Now().UTC())
			if err != nil {
				return analysis.Analysis{}, err
			}
			defer func() { _ = s.usage.Release(context.Background(), owner, time.Now().UTC(), reservation) }()
		}
		started := time.Now()
		result, inputTokens, outputTokens, err := s.model.Analyze(ctx, incident, items)
		if err != nil {
			return analysis.Analysis{}, err
		}
		return s.analyses.Create(ctx, owner, analysis.Analysis{
			IncidentID: incidentID, SnapshotID: items[0].SnapshotID, Provider: "ai",
			Result: result, EvidenceIDs: evidenceIDs, Status: "completed",
			LatencyMillis: time.Since(started).Milliseconds(), InputTokens: inputTokens, OutputTokens: outputTokens,
		})
	}
	if mode != "sample" {
		return analysis.Analysis{}, ErrInvalidAnalysisMode
	}
	if incident.SourceMode != "fixture" {
		return analysis.Analysis{}, ErrSampleUnavailable
	}
	scenario, ok := s.scenarioFor(incident)
	if !ok {
		return analysis.Analysis{}, ErrNotFound
	}
	result, err := sampleResult(scenario, items)
	if err != nil {
		return analysis.Analysis{}, err
	}
	return s.analyses.Create(ctx, owner, analysis.Analysis{
		IncidentID: incidentID, SnapshotID: items[0].SnapshotID, Provider: "fixture", Model: "deterministic-sample",
		Result: result, EvidenceIDs: evidenceIDs, Status: "completed",
	})
}

func sampleResult(scenario fixtures.Scenario, items []evidence.Evidence) (analysis.Result, error) {
	hypothesisEvidence := make([]bson.ObjectID, 0, len(scenario.SupportingLogs))
	for _, index := range scenario.SupportingLogs {
		reference := fixtureReference(scenario.Key, index)
		match := bson.NilObjectID
		for _, item := range items {
			if item.SourceReference == reference {
				match = item.ID
				break
			}
		}
		if match.IsZero() {
			return analysis.Result{}, ErrEvidenceUnavailable
		}
		hypothesisEvidence = append(hypothesisEvidence, match)
	}
	result := analysis.Result{
		Summary: scenario.Summary,
		Hypotheses: []analysis.Hypothesis{{
			Title: scenario.Hypothesis, Explanation: scenario.Summary, Confidence: scenario.Confidence,
			EvidenceIDs: hypothesisEvidence, CounterEvidence: scenario.CounterEvidence,
		}},
		Unknowns: []string{scenario.Unknown}, NextChecks: []string{scenario.NextCheck},
	}
	return result, nil
}

func (s *Service) ListEvidence(ctx context.Context, owner string, incidentID bson.ObjectID) ([]evidence.Evidence, error) {
	if _, err := s.incidents.GetByID(ctx, owner, incidentID); errors.Is(err, incidents.ErrNotFound) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, fmt.Errorf("load incident for evidence list: %w", err)
	}
	items, err := s.evidence.ListByIncident(ctx, owner, incidentID)
	if err != nil {
		return nil, err
	}
	return items, nil
}

func (s *Service) LatestAnalysis(ctx context.Context, owner string, incidentID bson.ObjectID) (analysis.Analysis, error) {
	item, err := s.analyses.LatestByIncident(ctx, owner, incidentID)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return analysis.Analysis{}, ErrNotFound
	}
	return item, err
}

func (s *Service) SaveFeedback(ctx context.Context, owner string, analysisID bson.ObjectID, rating, note string) (feedback.Feedback, error) {
	if rating != "helpful" && rating != "needs_correction" {
		return feedback.Feedback{}, ErrInvalidFeedback
	}
	if utf8.RuneCountInString(note) > 1000 {
		return feedback.Feedback{}, ErrInvalidFeedback
	}
	analysisItem, err := s.analyses.GetByID(ctx, owner, analysisID)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return feedback.Feedback{}, ErrNotFound
	} else if err != nil {
		return feedback.Feedback{}, err
	}
	return s.feedback.Create(ctx, owner, feedback.Feedback{IncidentID: analysisItem.IncidentID, AnalysisID: analysisID, Rating: rating, Note: strings.TrimSpace(note)})
}

func (s *Service) scenarioFor(incident incidents.Incident) (fixtures.Scenario, bool) {
	for _, scenario := range s.scenarios {
		if (incident.FixtureKey != "" && scenario.Key == incident.FixtureKey) || (incident.FixtureKey == "" && scenario.Service == incident.Service) {
			return scenario, true
		}
	}
	return fixtures.Scenario{}, false
}

func truncateRunes(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	runes := []rune(value)
	return string(runes[:max])
}
