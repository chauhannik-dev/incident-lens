package investigation

import (
	"context"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"incident-lens/internal/evidence"
	"incident-lens/internal/incidents"
)

func TestCollectUpgradesShortFixtureSnapshot(t *testing.T) {
	start := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	incident := incidents.Incident{
		ID: bson.NewObjectID(), FixtureKey: "deployment-latency", Service: "checkout",
		SourceMode: "fixture", StartsAt: start, EndsAt: start.Add(time.Hour),
	}
	telemetry := evidence.Evidence{ID: bson.NewObjectID(), SourceType: "metric", Excerpt: "imported observation"}
	store := &fixtureEvidenceStore{records: []evidence.Evidence{
		{ID: bson.NewObjectID(), SourceType: "fixture", SourceReference: "fixture:deployment-latency:0"},
		{ID: bson.NewObjectID(), SourceType: "fixture", SourceReference: "fixture:deployment-latency:1"},
		{ID: bson.NewObjectID(), SourceType: "fixture", SourceReference: "fixture:deployment-latency:2"},
		{ID: bson.NewObjectID(), SourceType: "fixture", SourceReference: "fixture:deployment-latency:3"},
		telemetry,
	}}
	service, err := New(fixtureIncidentStore{incident: incident}, store, nil, nil, nil, "", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	scenario, _ := service.scenarioFor(incident)
	if _, err := sampleResult(scenario, store.records); err != nil {
		t.Fatalf("previously collected sample citations must still resolve: %v", err)
	}

	records, err := service.CollectEvidence(context.Background(), "demo-owner", incident.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != len(scenario.Logs)+1 || store.saves != 1 {
		t.Fatalf("got %d records across %d saves", len(records), store.saves)
	}
	logs := records[:len(scenario.Logs)]
	if !logs[0].Timestamp.Equal(start) || !logs[len(logs)-1].Timestamp.Equal(incident.EndsAt) {
		t.Fatal("fixture timeline must fit the existing incident window")
	}
	for i := 1; i < len(logs); i++ {
		if logs[i].Timestamp.Before(logs[i-1].Timestamp) {
			t.Fatal("fixture logs must be in chronological order")
		}
	}
	if records[len(logs)].Excerpt != telemetry.Excerpt {
		t.Fatal("expected to preserve imported telemetry")
	}
	if _, err := service.CollectEvidence(context.Background(), "demo-owner", incident.ID, false); err != nil {
		t.Fatal(err)
	}
	if store.saves != 1 {
		t.Fatal("collecting a current fixture should reuse its snapshot")
	}
}

type fixtureIncidentStore struct {
	IncidentStore
	incident incidents.Incident
}

func (s fixtureIncidentStore) GetByID(context.Context, string, bson.ObjectID) (incidents.Incident, error) {
	return s.incident, nil
}

type fixtureEvidenceStore struct {
	EvidenceStore
	records []evidence.Evidence
	saves   int
}

func (s *fixtureEvidenceStore) ListByIncident(context.Context, string, bson.ObjectID) ([]evidence.Evidence, error) {
	return s.records, nil
}

func (s *fixtureEvidenceStore) SaveSnapshot(_ context.Context, _ string, _ bson.ObjectID, records []evidence.Evidence) ([]evidence.Evidence, error) {
	s.saves++
	s.records = records
	return records, nil
}
