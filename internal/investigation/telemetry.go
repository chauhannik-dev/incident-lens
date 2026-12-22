package investigation

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"incident-lens/internal/evidence"
)

var ErrInvalidTelemetry = errors.New("use 1–20 metric or trace observations with timestamps inside the incident window")

type TelemetryObservation struct {
	Kind        string    `json:"kind"`
	At          time.Time `json:"at"`
	Observation string    `json:"observation"`
	From        string    `json:"from,omitempty"`
	To          string    `json:"to,omitempty"`
	Outcome     string    `json:"outcome,omitempty"`
}

func (s *Service) ImportTelemetry(ctx context.Context, owner string, id bson.ObjectID, observations []TelemetryObservation) ([]evidence.Evidence, error) {
	defer s.lockEvidence(owner)()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	incident, err := s.incidents.GetByID(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	if len(observations) == 0 || len(observations) > 20 {
		return nil, ErrInvalidTelemetry
	}
	records, err := s.evidence.ListByIncident(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	// Preserve logs and replace the previous telemetry import as one snapshot.
	logs := records[:0]
	for _, record := range records {
		if record.SourceType != "metric" && record.SourceType != "trace" {
			logs = append(logs, record)
		}
	}
	for _, item := range observations {
		item.Observation = strings.TrimSpace(item.Observation)
		if item.At.Before(incident.StartsAt) || item.At.After(incident.EndsAt) ||
			item.Observation == "" || len(item.Observation) > 1000 {
			return nil, ErrInvalidTelemetry
		}
		record := evidence.Evidence{Timestamp: item.At, Excerpt: item.Observation, SourceName: "Manual telemetry import", SourceType: item.Kind}
		switch item.Kind {
		case "metric":
		case "trace":
			if !validLogQLLabelValue(item.From) || !validLogQLLabelValue(item.To) ||
				(item.Outcome != "ok" && item.Outcome != "error") {
				return nil, ErrInvalidTelemetry
			}
			record.Labels = map[string]string{"from": item.From, "to": item.To, "outcome": item.Outcome}
			record.Excerpt = fmt.Sprintf("%s → %s (%s): %s", item.From, item.To, item.Outcome, item.Observation)
		default:
			return nil, ErrInvalidTelemetry
		}
		logs = append(logs, record)
	}
	return s.evidence.SaveSnapshot(ctx, owner, id, logs)
}
