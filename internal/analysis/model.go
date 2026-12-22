package analysis

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Analysis struct {
	SnapshotID    bson.ObjectID   `bson:"snapshot_id,omitempty" json:"snapshot_id,omitempty"`
	ID            bson.ObjectID   `bson:"_id,omitempty" json:"id"`
	OwnerSub      string          `bson:"auth0_sub" json:"-"`
	IncidentID    bson.ObjectID   `bson:"incident_id" json:"incident_id"`
	Provider      string          `bson:"provider" json:"provider"`
	Model         string          `bson:"model,omitempty" json:"model,omitempty"`
	Result        Result          `bson:"result" json:"result"`
	EvidenceIDs   []bson.ObjectID `bson:"evidence_ids" json:"evidence_ids"`
	Status        string          `bson:"status" json:"status"`
	LatencyMillis int64           `bson:"latency_ms,omitempty" json:"latency_ms,omitempty"`
	InputTokens   int64           `bson:"input_tokens,omitempty" json:"input_tokens,omitempty"`
	OutputTokens  int64           `bson:"output_tokens,omitempty" json:"output_tokens,omitempty"`
	CreatedAt     time.Time       `bson:"created_at" json:"created_at"`
}

type Result struct {
	Summary    string       `bson:"summary" json:"summary"`
	Hypotheses []Hypothesis `bson:"hypotheses" json:"hypotheses"`
	Unknowns   []string     `bson:"unknowns" json:"unknowns"`
	NextChecks []string     `bson:"next_checks" json:"next_checks"`
}

type Review struct {
	Status            string        `bson:"status" json:"status"`
	Note              string        `bson:"note" json:"note"`
	CounterEvidenceID bson.ObjectID `bson:"counter_evidence_id,omitempty" json:"counter_evidence_id,omitempty"`
}

type Hypothesis struct {
	Review          *Review         `bson:"review,omitempty" json:"review,omitempty"`
	Title           string          `bson:"title" json:"title"`
	Explanation     string          `bson:"explanation" json:"explanation"`
	Confidence      string          `bson:"confidence" json:"confidence"`
	EvidenceIDs     []bson.ObjectID `bson:"evidence_ids" json:"evidence_ids"`
	CounterEvidence []string        `bson:"counter_evidence" json:"counter_evidence"`
}
