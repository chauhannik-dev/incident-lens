package analysis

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
	return &Repository{collection: database.Collection("analyses")}
}

func (r *Repository) Create(ctx context.Context, owner string, item Analysis) (Analysis, error) {
	if err := validateOwner(owner); err != nil {
		return Analysis{}, err
	}
	item.ID = bson.NewObjectID()
	item.OwnerSub = owner
	item.CreatedAt = time.Now().UTC()
	if _, err := r.collection.InsertOne(ctx, item); err != nil {
		return Analysis{}, fmt.Errorf("save analysis: %w", err)
	}
	return item, nil
}

func (r *Repository) LatestByIncident(ctx context.Context, owner string, incidentID bson.ObjectID) (Analysis, error) {
	if err := validateOwner(owner); err != nil {
		return Analysis{}, err
	}
	filter := bson.M{"auth0_sub": owner, "incident_id": incidentID}
	opts := options.FindOne().SetSort(bson.D{{Key: "created_at", Value: -1}})
	var item Analysis
	if err := r.collection.FindOne(ctx, filter, opts).Decode(&item); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return Analysis{}, mongo.ErrNoDocuments
		}
		return Analysis{}, fmt.Errorf("find latest analysis: %w", err)
	}
	return item, nil
}

func (r *Repository) GetByID(ctx context.Context, owner string, id bson.ObjectID) (Analysis, error) {
	if err := validateOwner(owner); err != nil {
		return Analysis{}, err
	}
	filter := bson.M{"_id": id, "auth0_sub": owner}
	var item Analysis
	if err := r.collection.FindOne(ctx, filter).Decode(&item); err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return Analysis{}, mongo.ErrNoDocuments
		}
		return Analysis{}, fmt.Errorf("find analysis: %w", err)
	}
	return item, nil
}

func (r *Repository) DeleteByIncident(ctx context.Context, owner string, incidentID bson.ObjectID) error {
	if err := validateOwner(owner); err != nil {
		return err
	}
	_, err := r.collection.DeleteMany(ctx, bson.M{"auth0_sub": owner, "incident_id": incidentID})
	if err != nil {
		return fmt.Errorf("delete incident analyses: %w", err)
	}
	return nil
}

func validateOwner(owner string) error {
	if strings.TrimSpace(owner) == "" {
		return errors.New("owner must not be empty")
	}
	return nil
}

func (r *Repository) ListByIncident(ctx context.Context, owner string, id bson.ObjectID) ([]Analysis, error) {
	if err := validateOwner(owner); err != nil {
		return nil, err
	}
	cursor, err := r.collection.Find(ctx, bson.M{"auth0_sub": owner, "incident_id": id},
		options.Find().SetLimit(20).SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: -1}}))
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)
	items := []Analysis{}
	err = cursor.All(ctx, &items)
	return items, err
}

func (r *Repository) SaveReview(ctx context.Context, owner string, id bson.ObjectID, index int, review Review) error {
	if err := validateOwner(owner); err != nil {
		return err
	}
	path := fmt.Sprintf("result.hypotheses.%d", index)
	result, err := r.collection.UpdateOne(ctx, bson.M{"auth0_sub": owner, "_id": id, path: bson.M{"$exists": true}},
		bson.M{"$set": bson.M{path + ".review": review}})
	if err == nil && result.MatchedCount == 0 {
		return mongo.ErrNoDocuments
	}
	return err
}
