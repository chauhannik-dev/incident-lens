package evidence

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Evidence struct {
	SnapshotID      bson.ObjectID     `bson:"snapshot_id,omitempty" json:"snapshot_id,omitempty"`
	ID              bson.ObjectID     `bson:"_id,omitempty" json:"id"`
	OwnerSub        string            `bson:"auth0_sub" json:"-"`
	IncidentID      bson.ObjectID     `bson:"incident_id" json:"incident_id"`
	SourceType      string            `bson:"source_type" json:"source_type"`
	SourceName      string            `bson:"source_name" json:"source_name"`
	Timestamp       time.Time         `bson:"timestamp" json:"timestamp"`
	Excerpt         string            `bson:"excerpt" json:"excerpt"`
	SourceReference string            `bson:"source_reference,omitempty" json:"source_reference,omitempty"`
	Labels          map[string]string `bson:"labels,omitempty" json:"labels,omitempty"`
	RetrievedAt     time.Time         `bson:"retrieved_at" json:"retrieved_at"`
}
