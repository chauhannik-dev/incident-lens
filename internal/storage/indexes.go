package storage

import (
	"context"
	"fmt"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (m *Mongo) EnsureIndexes(ctx context.Context) error {
	indexes := []struct {
		collection string
		name       string
		keys       bson.D
	}{
		{
			collection: "evidence_snapshots",
			name:       "owner_incident_snapshot_time",
			keys:       bson.D{{Key: "auth0_sub", Value: 1}, {Key: "incident_id", Value: 1}, {Key: "created_at", Value: -1}, {Key: "_id", Value: -1}},
		},
		{
			collection: "evidence",
			name:       "owner_incident_timestamp",
			keys: bson.D{
				{Key: "auth0_sub", Value: 1},
				{Key: "incident_id", Value: 1},
				{Key: "timestamp", Value: 1},
			},
		},
		{
			collection: "analyses",
			name:       "owner_incident_created_at",
			keys: bson.D{
				{Key: "auth0_sub", Value: 1},
				{Key: "incident_id", Value: 1},
				{Key: "created_at", Value: -1},
			},
		},
		{
			collection: "feedback",
			name:       "owner_analysis_created_at",
			keys: bson.D{
				{Key: "auth0_sub", Value: 1},
				{Key: "analysis_id", Value: 1},
				{Key: "created_at", Value: -1},
			},
		},
		{
			collection: "ai_usage",
			name:       "owner_day_unique",
			keys:       bson.D{{Key: "auth0_sub", Value: 1}, {Key: "day", Value: 1}},
		},
		{
			collection: "feedback",
			name:       "owner_incident_created_at",
			keys: bson.D{
				{Key: "auth0_sub", Value: 1},
				{Key: "incident_id", Value: 1},
				{Key: "created_at", Value: -1},
			},
		},
	}

	for _, index := range indexes {
		model := mongo.IndexModel{
			Keys:    index.keys,
			Options: options.Index().SetName(index.name),
		}
		if _, err := m.Database.Collection(index.collection).Indexes().CreateOne(ctx, model); err != nil {
			return fmt.Errorf("create %s index: %w", index.collection, err)
		}
	}
	return nil
}
