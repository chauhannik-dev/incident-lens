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

type Repository struct{ collection, snapshots *mongo.Collection }

func NewRepository(database *mongo.Database) *Repository {
	return &Repository{collection: database.Collection("evidence"), snapshots: database.Collection("evidence_snapshots")}
}

// SaveSnapshot publishes a complete collection in a single insert.
func (r *Repository) SaveSnapshot(ctx context.Context, owner string, incidentID bson.ObjectID, records []Evidence) ([]Evidence, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	id, now := bson.NewObjectID(), time.Now().UTC()
	for i := range records {
		records[i].ID = bson.NewObjectID()
		records[i].OwnerSub = owner
		records[i].IncidentID = incidentID
		records[i].RetrievedAt = now
		records[i].SnapshotID = id
	}
	_, err := r.snapshots.InsertOne(ctx, bson.M{
		"_id": id, "auth0_sub": owner, "incident_id": incidentID, "records": records, "created_at": now,
	})
	return records, err
}

func (r *Repository) Snapshot(ctx context.Context, owner string, incidentID, id bson.ObjectID) ([]Evidence, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	filter := bson.M{"auth0_sub": owner, "incident_id": incidentID}
	if !id.IsZero() {
		filter["_id"] = id
	}
	var snapshot struct{ Records []Evidence }
	err := r.snapshots.FindOne(ctx, filter, options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}})).Decode(&snapshot)
	return snapshot.Records, err
}

func (r *Repository) ListByIncident(ctx context.Context, owner string, incidentID bson.ObjectID) ([]Evidence, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	if records, err := r.Snapshot(ctx, owner, incidentID, bson.NilObjectID); !errors.Is(err, mongo.ErrNoDocuments) {
		return records, err
	}
	return r.Legacy(ctx, owner, incidentID)
}

func (r *Repository) Legacy(ctx context.Context, owner string, incidentID bson.ObjectID) ([]Evidence, error) {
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
	if _, err := r.snapshots.DeleteMany(ctx, bson.M{"auth0_sub": owner, "incident_id": incidentID}); err != nil {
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
