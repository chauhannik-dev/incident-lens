package feedback

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type Repository struct{ collection *mongo.Collection }

func NewRepository(database *mongo.Database) *Repository {
	return &Repository{collection: database.Collection("feedback")}
}

func (r *Repository) Create(ctx context.Context, owner string, item Feedback) (Feedback, error) {
	if strings.TrimSpace(owner) == "" {
		return Feedback{}, errors.New("owner must not be empty")
	}
	item.ID = bson.NewObjectID()
	item.OwnerSub = owner
	item.CreatedAt = time.Now().UTC()
	if _, err := r.collection.InsertOne(ctx, item); err != nil {
		return Feedback{}, fmt.Errorf("save feedback: %w", err)
	}
	return item, nil
}

func (r *Repository) DeleteByIncident(ctx context.Context, owner string, incidentID bson.ObjectID) error {
	if strings.TrimSpace(owner) == "" {
		return errors.New("owner must not be empty")
	}
	_, err := r.collection.DeleteMany(ctx, bson.M{"auth0_sub": owner, "incident_id": incidentID})
	if err != nil {
		return fmt.Errorf("delete incident feedback: %w", err)
	}
	return nil
}
