package feedback

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Feedback struct {
	ID         bson.ObjectID `bson:"_id,omitempty" json:"id"`
	OwnerSub   string        `bson:"auth0_sub" json:"-"`
	IncidentID bson.ObjectID `bson:"incident_id" json:"incident_id"`
	AnalysisID bson.ObjectID `bson:"analysis_id" json:"analysis_id"`
	Rating     string        `bson:"rating" json:"rating"`
	Note       string        `bson:"note,omitempty" json:"note,omitempty"`
	CreatedAt  time.Time     `bson:"created_at" json:"created_at"`
}
