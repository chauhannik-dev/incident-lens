package evidence

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type Repository struct{ collection *mongo.Collection }

func NewRepository(database *mongo.Database) *Repository {
	return &Repository{collection: database.Collection("evidence")}
}

func (r *Repository) ReplaceForIncident(ctx context.Context, owner string, incidentID bson.ObjectID, records []Evidence) ([]Evidence, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	filter := bson.M{"auth0_sub": owner, "incident_id": incidentID}
	if _, err := r.collection.DeleteMany(ctx, filter); err != nil {
		return nil, fmt.Errorf("replace incident evidence: %w", err)
	}
	if len(records) == 0 {
		return []Evidence{}, nil
	}
	now := time.Now().UTC()
	documents := make([]any, len(records))
	for i := range records {
		records[i].ID = bson.NewObjectID()
		records[i].OwnerSub = owner
		records[i].IncidentID = incidentID
		records[i].RetrievedAt = now
		documents[i] = records[i]
	}
	if _, err := r.collection.InsertMany(ctx, documents); err != nil {
		return nil, fmt.Errorf("save incident evidence: %w", err)
	}
	return records, nil
}

func (r *Repository) ListByIncident(ctx context.Context, owner string, incidentID bson.ObjectID) ([]Evidence, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	filter := bson.M{"auth0_sub": owner, "incident_id": incidentID}
	options := options.Find().SetSort(bson.D{{Key: "timestamp", Value: 1}}).SetLimit(50)
	cursor, err := r.collection.Find(ctx, filter, options)
	if err != nil {
		return nil, fmt.Errorf("list incident evidence: %w", err)
	}
	defer cursor.Close(ctx)
	items := make([]Evidence, 0)
	if err := cursor.All(ctx, &items); err != nil {
		return nil, fmt.Errorf("decode incident evidence: %w", err)
	}
	return items, nil
}

func (r *Repository) DeleteByIncident(ctx context.Context, owner string, incidentID bson.ObjectID) error {
	if err := validateOwner(owner); err != nil {
		return err
	}
	_, err := r.collection.DeleteMany(ctx, bson.M{"auth0_sub": owner, "incident_id": incidentID})
	if err != nil {
		return fmt.Errorf("delete incident evidence: %w", err)
	}
	return nil
}

func validateOwner(owner string) error {
	if strings.TrimSpace(owner) == "" {
		return errors.New("owner must not be empty")
	}
	return nil
}
