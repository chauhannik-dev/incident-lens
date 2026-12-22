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

func (r *Repository) EnsureIndexes(ctx context.Context) error {
	model := mongo.IndexModel{
		Keys: bson.D{
			{Key: "auth0_sub", Value: 1},
			{Key: "created_at", Value: -1},
		},
		Options: options.Index().SetName("owner_created_at"),
	}
	if _, err := r.collection.Indexes().CreateOne(ctx, model); err != nil {
		return fmt.Errorf("create incident indexes: %w", err)
	}
	fixtureModel := mongo.IndexModel{
		Keys:    bson.D{{Key: "auth0_sub", Value: 1}, {Key: "fixture_key", Value: 1}},
		Options: options.Index().SetName("owner_fixture_key").SetUnique(true).SetPartialFilterExpression(bson.M{"fixture_key": bson.M{"$exists": true}}),
	}
	if _, err := r.collection.Indexes().CreateOne(ctx, fixtureModel); err != nil {
		return fmt.Errorf("create fixture ownership index: %w", err)
	}
	return nil
}

func (r *Repository) Create(ctx context.Context, ownerSub string, incident Incident) (Incident, error) {
	incident.OwnerSub = ownerSub
	if incident.Status == "" {
		incident.Status = "queued"
	}
	if incident.SourceMode == "" {
		incident.SourceMode = "fixture"
	}
	if err := incident.Validate(); err != nil {
		return Incident{}, err
	}

	now := time.Now().UTC()
	incident.ID = bson.NewObjectID()
	incident.CreatedAt = now
	incident.UpdatedAt = now

	if _, err := r.collection.InsertOne(ctx, incident); err != nil {
		return Incident{}, fmt.Errorf("insert incident: %w", err)
	}
	return incident, nil
}

func (r *Repository) GetByID(ctx context.Context, ownerSub string, id bson.ObjectID) (Incident, error) {
	if err := validateOwner(ownerSub); err != nil {
		return Incident{}, err
	}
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
	if err := validateOwner(ownerSub); err != nil {
		return nil, err
	}
	filter := bson.M{"auth0_sub": ownerSub}
	options := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}}).SetLimit(100)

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

func (r *Repository) ListFixturesByOwner(ctx context.Context, ownerSub string) ([]Incident, error) {
	if err := validateOwner(ownerSub); err != nil {
		return nil, err
	}
	filter := bson.M{"auth0_sub": ownerSub, "fixture_key": bson.M{"$exists": true, "$ne": ""}}
	findOptions := options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}})
	cursor, err := r.collection.Find(ctx, filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list fixture incidents: %w", err)
	}
	defer cursor.Close(ctx)
	items := make([]Incident, 0)
	if err := cursor.All(ctx, &items); err != nil {
		return nil, fmt.Errorf("decode fixture incidents: %w", err)
	}
	return items, nil
}

func (r *Repository) Update(ctx context.Context, ownerSub string, incident Incident) (Incident, error) {
	if err := validateOwner(ownerSub); err != nil {
		return Incident{}, err
	}
	incident.OwnerSub = ownerSub
	if incident.ID.IsZero() {
		return Incident{}, errors.Join(ErrInvalidIncident, errors.New("id must not be empty"))
	}
	if err := incident.Validate(); err != nil {
		return Incident{}, err
	}
	incident.UpdatedAt = time.Now().UTC()

	filter := bson.M{
		"_id":       incident.ID,
		"auth0_sub": ownerSub,
	}
	updates := bson.M{"$set": bson.M{
		"title":       incident.Title,
		"description": incident.Description,
		"service":     incident.Service,
		"severity":    incident.Severity,
		"region":      incident.Region,
		"starts_at":   incident.StartsAt,
		"ends_at":     incident.EndsAt,
		"status":      incident.Status,
		"source_mode": incident.SourceMode,
		"updated_at":  incident.UpdatedAt,
	}}

	result, err := r.collection.UpdateOne(ctx, filter, updates)
	if err != nil {
		return Incident{}, fmt.Errorf("update incident: %w", err)
	}
	if result.MatchedCount == 0 {
		return Incident{}, ErrNotFound
	}
	return r.GetByID(ctx, ownerSub, incident.ID)
}

func (r *Repository) Delete(ctx context.Context, ownerSub string, id bson.ObjectID) error {
	if err := validateOwner(ownerSub); err != nil {
		return err
	}
	filter := bson.M{
		"_id":       id,
		"auth0_sub": ownerSub,
	}

	result, err := r.collection.DeleteOne(ctx, filter)
	if err != nil {
		return fmt.Errorf("delete incident: %w", err)
	}
	if result.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) AddChange(ctx context.Context, owner string, id bson.ObjectID, change Change) error {
	if err := validateOwner(owner); err != nil {
		return err
	}
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "auth0_sub": owner},
		bson.M{"$push": bson.M{"changes": bson.M{"$each": []Change{change}, "$slice": -100}}})
	if err == nil && result.MatchedCount == 0 {
		return ErrNotFound
	}
	return err
}

func (r *Repository) SavePostmortem(ctx context.Context, owner string, id bson.ObjectID, markdown string) error {
	if err := validateOwner(owner); err != nil {
		return err
	}
	result, err := r.collection.UpdateOne(ctx, bson.M{"_id": id, "auth0_sub": owner},
		bson.M{"$set": bson.M{"postmortem": markdown, "status": "completed", "updated_at": time.Now().UTC()}})
	if err == nil && result.MatchedCount == 0 {
		return ErrNotFound
	}
	return err
}
