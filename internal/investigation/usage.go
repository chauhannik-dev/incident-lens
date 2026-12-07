package investigation

import (
	"context"
	"fmt"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

const aiReservationTTL = 2 * time.Minute

type mongoAIUsageStore struct{ collection *mongo.Collection }

func NewAIUsageStore(database *mongo.Database) AIUsageStore {
	return &mongoAIUsageStore{collection: database.Collection("ai_usage")}
}

func (s *mongoAIUsageStore) Reserve(ctx context.Context, owner string, now time.Time) (string, error) {
	day := now.UTC().Format("2006-01-02")
	token := bson.NewObjectID().Hex()
	filter := bson.M{"auth0_sub": owner, "day": day, "$and": bson.A{
		bson.M{"attempts": bson.M{"$lt": 3}},
		bson.M{"$or": bson.A{bson.M{"active_until": bson.M{"$lte": now}}, bson.M{"active_until": bson.M{"$exists": false}}}},
	}}
	update := bson.M{"$set": bson.M{"active_until": now.Add(aiReservationTTL), "reservation": token}, "$inc": bson.M{"attempts": 1}, "$setOnInsert": bson.M{"auth0_sub": owner, "day": day}}
	result, err := s.collection.UpdateOne(ctx, filter, update, nil)
	if err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return "", classifyUsageError(ctx, s.collection, owner, day, now)
		}
		return "", fmt.Errorf("reserve AI usage: %w", err)
	}
	if result.ModifiedCount == 1 || result.UpsertedCount == 1 {
		return token, nil
	}
	return "", classifyUsageError(ctx, s.collection, owner, day, now)
}

func (s *mongoAIUsageStore) Release(ctx context.Context, owner string, now time.Time, token string) error {
	_, err := s.collection.UpdateOne(ctx, bson.M{"auth0_sub": owner, "reservation": token}, bson.M{"$unset": bson.M{"active_until": "", "reservation": ""}}, nil)
	return err
}

func classifyUsageError(ctx context.Context, collection *mongo.Collection, owner, day string, now time.Time) error {
	var item struct {
		Attempts    int       `bson:"attempts"`
		ActiveUntil time.Time `bson:"active_until"`
	}
	if err := collection.FindOne(ctx, bson.M{"auth0_sub": owner, "day": day}).Decode(&item); err != nil {
		return err
	}
	if item.ActiveUntil.After(now) {
		return ErrAIActive
	}
	return ErrAIDailyLimit
}
