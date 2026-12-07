package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"incident-lens/internal/incidents"
	"incident-lens/internal/storage"
)

func main() {
	if err := check(); err != nil {
		fmt.Fprintln(os.Stderr, "Phase 2 checkpoint failed:", err)
		os.Exit(1)
	}
	fmt.Println("Phase 2 checkpoint passed: create, read, list, update, delete, and owner isolation")
}

func check() error {
	uri := os.Getenv("MONGODB_URI")
	if uri == "" {
		return errors.New("MONGODB_URI is not exported")
	}
	databaseName := os.Getenv("MONGODB_DATABASE")
	if databaseName == "" {
		databaseName = "incident_lens"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := storage.Connect(ctx, uri, databaseName)
	if err != nil {
		return errors.New("could not connect to MongoDB")
	}
	defer func() {
		closeCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = db.Close(closeCtx)
	}()
	repo := incidents.NewRepository(db.Database)
	if err := repo.EnsureIndexes(ctx); err != nil {
		return errors.New("could not prepare incident index")
	}
	owner := "phase2-check-" + bson.NewObjectID().Hex()
	now := time.Now().UTC()
	incident, err := repo.Create(ctx, owner, incidents.Incident{
		Title: "Phase 2 checkpoint", Description: "Temporary incident for data layer verification",
		Service: "check", Severity: "low", StartsAt: now.Add(-time.Hour), EndsAt: now,
	})
	if err != nil {
		return errors.New("create failed")
	}
	defer func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = repo.Delete(cleanupCtx, owner, incident.ID)
	}()
	if _, err := repo.GetByID(ctx, owner, incident.ID); err != nil {
		return errors.New("read failed")
	}
	list, err := repo.ListByOwner(ctx, owner)
	if err != nil || len(list) != 1 {
		return errors.New("list did not return the created incident")
	}
	incident.Title = "Updated checkpoint"
	updated, err := repo.Update(ctx, owner, incident)
	if err != nil || updated.Title != incident.Title {
		return errors.New("update did not persist")
	}
	if _, err := repo.GetByID(ctx, owner+"-other", incident.ID); !errors.Is(err, incidents.ErrNotFound) {
		return errors.New("another owner could access the incident")
	}
	if err := repo.Delete(ctx, owner, incident.ID); err != nil {
		return errors.New("delete failed")
	}
	if _, err := repo.GetByID(ctx, owner, incident.ID); !errors.Is(err, incidents.ErrNotFound) {
		return errors.New("deleted incident is still readable")
	}
	return nil
}
