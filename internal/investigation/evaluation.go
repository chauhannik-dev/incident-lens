package investigation

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"incident-lens/fixtures"
	"incident-lens/internal/analysis"
	"incident-lens/internal/incidents"
)

type Evaluation struct {
	Scenario          string `json:"scenario"`
	TopOne            bool   `json:"top_one"`
	TopThree          bool   `json:"top_three"`
	ValidCitations    int    `json:"valid_citations"`
	ExpectedCitations int    `json:"expected_citations"`
	TotalCitations    int    `json:"total_citations"`
	LatencyMS         int64  `json:"latency_ms"`
	InputTokens       int64  `json:"input_tokens"`
	OutputTokens      int64  `json:"output_tokens"`
	Error             string `json:"error,omitempty"`
}

// EvaluateFixtures runs the actual analyzer on synthetic inputs only.
func EvaluateFixtures(ctx context.Context, model analysis.Analyzer) ([]Evaluation, error) {
	scenarios, err := fixtures.Load()
	if err != nil {
		return nil, err
	}
	rows := make([]Evaluation, 0, len(scenarios))
	expectedTerms := map[string][]string{
		"deployment-latency":           {"connection pool"},
		"queue-backlog":                {"publish", "worker"},
		"catalog-index-lag":            {"index lag", "indexing delay", "indexer lag"},
		"fulfillment-stale-stock":      {"warehouse sync", "stale stock", "stale inventory"},
		"routing-risk-timeout":         {"risk engine", "risk-engine", "risk check"},
		"ledger-lock-contention":       {"row lock", "lock contention", "blocking lock"},
		"webhook-recipient-throttle":   {"rate limit", "throttl", "429"},
		"public-api-key-scope":         {"key scope", "missing scope", "insufficient scope", "scope mismatch"},
		"transactional-email-smtp-key": {"smtp credential", "smtp authentication", "revoked smtp key", "stale smtp key"},
		"auth-ddos-saturation":         {"ddos", "distributed traffic surge", "authentication capacity", "auth saturation"},
	}
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, scenario := range scenarios {
		row := Evaluation{Scenario: scenario.Title}
		incident := incidents.Incident{Title: scenario.Title, Description: scenario.Description, Service: scenario.Service,
			Severity: scenario.Severity, StartsAt: start, EndsAt: start.Add(scenario.Duration())}
		records := fixtureEvidence(incident, scenario)
		valid, expected := map[bson.ObjectID]bool{}, map[bson.ObjectID]bool{}
		expectedRefs := make(map[string]bool, len(scenario.SupportingLogs))
		for _, index := range scenario.SupportingLogs {
			expectedRefs[fixtureReference(scenario.Key, index)] = true
		}
		for i := range records {
			records[i].ID = bson.NewObjectID()
			valid[records[i].ID] = true
			expected[records[i].ID] = expectedRefs[records[i].SourceReference]
		}
		var result analysis.Result
		started := time.Now()
		if model == nil {
			result, err = sampleResult(scenario, records)
		} else {
			result, row.InputTokens, row.OutputTokens, err = model.Analyze(ctx, incident, records)
		}
		row.LatencyMS = time.Since(started).Milliseconds()
		if err != nil {
			row.Error = fmt.Sprint(err)
			rows = append(rows, row)
			continue
		}
		for i, h := range result.Hypotheses {
			content := strings.ToLower(h.Title + " " + h.Explanation)
			hit := slices.ContainsFunc(expectedTerms[scenario.Key], func(term string) bool { return strings.Contains(content, term) })
			if i == 0 {
				row.TopOne = hit
			}
			if i < 3 && hit {
				row.TopThree = true
			}
			for _, id := range h.EvidenceIDs {
				row.TotalCitations++
				if valid[id] {
					row.ValidCitations++
				}
				if expected[id] {
					row.ExpectedCitations++
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, nil
}
