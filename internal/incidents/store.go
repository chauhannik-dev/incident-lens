package incidents

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type Store interface {
	SavePostmortem(context.Context, string, bson.ObjectID, string) error
	AddChange(context.Context, string, bson.ObjectID, Change) error
	Create(ctx context.Context, ownerSub string, incident Incident) (Incident, error)
	GetByID(ctx context.Context, ownerSub string, id bson.ObjectID) (Incident, error)
	ListByOwner(ctx context.Context, ownerSub string) ([]Incident, error)
	Update(ctx context.Context, ownerSub string, incident Incident) (Incident, error)
	Delete(ctx context.Context, ownerSub string, id bson.ObjectID) error
}

var _ Store = (*Repository)(nil)
