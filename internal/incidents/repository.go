package incidents

import (
	"context"
	"errors"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

var ErrNotFound = errors.New("incident not found")

type Repository struct {
	collection *mongo.Collection
}

func NewRepository(database *mongo.Database) *Repository {
	return &Repository{collection: database.Collection("incidents")}
}

func (r *Repository) Create(ctx context.Context, ownerSub string, incident Incident) (Incident, error) {
	now := time.Now().UTC()
	incident.ID = bson.NewObjectID()
	incident.OwnerSub = ownerSub
	incident.CreatedAt = now
	incident.UpdatedAt = now

	if _, err := r.collection.InsertOne(ctx, incident); err != nil {
		return Incident{}, fmt.Errorf("insert incident: %w", err)
	}
	return incident, nil
}

func (r *Repository) GetByID(ctx context.Context, ownerSub string, id bson.ObjectID) (Incident, error) {
	filter := bson.M{
		"_id":       id,
		"auth0_sub": ownerSub,
	}

	var incident Incident
	if err := r.collection.FindOne(ctx, filter).Decode(&incident); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return Incident{}, ErrNotFound
		}
		return Incident{}, fmt.Errorf("find incident: %w", err)
	}
	return incident, nil
}

func (r *Repository) ListByOwner(ctx context.Context, ownerSub string) ([]Incident, error) {
	filter := bson.M{"auth0_sub": ownerSub}
	options := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})

	cursor, err := r.collection.Find(ctx, filter, options)
	if err != nil {
		return nil, fmt.Errorf("list incidents: %w", err)
	}
	defer cursor.Close(ctx)

	incidents := make([]Incident, 0)
	if err := cursor.All(ctx, &incidents); err != nil {
		return nil, fmt.Errorf("decode incidents: %w", err)
	}
	return incidents, nil
}
