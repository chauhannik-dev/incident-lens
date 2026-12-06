package incidents

import (
	"errors"
	"strings"
)

var ErrInvalidIncident = errors.New("invalid incident")

func (i Incident) Validate() error {
	if err := validateOwner(i.OwnerSub); err != nil {
		return err
	}
	if strings.TrimSpace(i.Title) == "" {
		return errors.Join(ErrInvalidIncident, errors.New("title must not be empty"))
	}
	if strings.TrimSpace(i.Description) == "" {
		return errors.Join(ErrInvalidIncident, errors.New("description must not be empty"))
	}
	if strings.TrimSpace(i.Service) == "" {
		return errors.Join(ErrInvalidIncident, errors.New("service must not be empty"))
	}
	if i.StartsAt.IsZero() || i.EndsAt.IsZero() || !i.EndsAt.After(i.StartsAt) {
		return errors.Join(ErrInvalidIncident, errors.New("end time must be after start time"))
	}
	return nil
}

func validateOwner(ownerSub string) error {
	if strings.TrimSpace(ownerSub) == "" {
		return errors.Join(ErrInvalidIncident, errors.New("owner must not be empty"))
	}
	return nil
}
