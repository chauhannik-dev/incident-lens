package analysis

import (
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"
	"incident-lens/fixtures"
	"incident-lens/internal/evidence"
)

func TestBundledFixturesFitModelEvidenceBudget(t *testing.T) {
	scenarios, err := fixtures.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, scenario := range scenarios {
		t.Run(scenario.Key, func(t *testing.T) {
			records := make([]evidence.Evidence, len(scenario.Logs))
			for i, excerpt := range scenario.Logs {
				records[i] = evidence.Evidence{ID: bson.NewObjectID(), SourceType: "fixture", Excerpt: excerpt}
			}
			input, allowed := compactEvidence(records)
			if len(input) != len(records) || len(allowed) != len(records) {
				t.Fatalf("AI receives %d of %d evidence records", len(input), len(records))
			}
			for i, item := range input {
				if item.Excerpt != redact(records[i].Excerpt) {
					t.Errorf("AI input clipped event %d", i)
				}
			}
		})
	}
}
