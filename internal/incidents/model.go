package incidents

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Change struct {
	At    time.Time `bson:"at" json:"at"`
	Title string    `bson:"title" json:"title"`
	URL   string    `bson:"url,omitempty" json:"url,omitempty"`
}

type Incident struct {
	Postmortem  string        `bson:"postmortem,omitempty" json:"postmortem,omitempty"`
	Changes     []Change      `bson:"changes,omitempty" json:"changes,omitempty"`
	ID          bson.ObjectID `bson:"_id,omitempty" json:"id"`
	OwnerSub    string        `bson:"auth0_sub" json:"-"`
	Title       string        `bson:"title" json:"title"`
	Description string        `bson:"description" json:"description"`
	Service     string        `bson:"service" json:"service"`
	FixtureKey  string        `bson:"fixture_key,omitempty" json:"-"`
	Severity    string        `bson:"severity" json:"severity"`
	Region      string        `bson:"region,omitempty" json:"region,omitempty"`
	StartsAt    time.Time     `bson:"starts_at" json:"starts_at"`
	EndsAt      time.Time     `bson:"ends_at" json:"ends_at"`
	Status      string        `bson:"status" json:"status"`
	SourceMode  string        `bson:"source_mode" json:"source_mode"`
	LokiURL     string        `bson:"-" json:"loki_url,omitempty"`
	CreatedAt   time.Time     `bson:"created_at" json:"created_at"`
	UpdatedAt   time.Time     `bson:"updated_at" json:"updated_at"`
}
