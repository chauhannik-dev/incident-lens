package incidents

import (
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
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
	for _, field := range []struct {
		name  string
		value string
		max   int
	}{
		{"title", i.Title, 200},
		{"description", i.Description, 4000},
		{"service", i.Service, 100},
		{"region", i.Region, 100},
	} {
		if utf8.RuneCountInString(field.value) > field.max {
			return fmt.Errorf("%w: %s is too long", ErrInvalidIncident, field.name)
		}
	}
	if !oneOf(i.Severity, "low", "medium", "high", "critical") {
		return fmt.Errorf("%w: severity must be low, medium, high, or critical", ErrInvalidIncident)
	}
	if !oneOf(i.Status, "queued", "collecting", "analyzing", "completed", "failed") {
		return fmt.Errorf("%w: invalid status", ErrInvalidIncident)
	}
	if !oneOf(i.SourceMode, "fixture", "loki") {
		return fmt.Errorf("%w: source mode must be fixture or loki", ErrInvalidIncident)
	}
	if i.StartsAt.IsZero() || i.EndsAt.IsZero() || !i.EndsAt.After(i.StartsAt) {
		return errors.Join(ErrInvalidIncident, errors.New("end time must be after start time"))
	}
	if i.EndsAt.Sub(i.StartsAt) > 7*24*time.Hour {
		return fmt.Errorf("%w: time window must be at most seven days", ErrInvalidIncident)
	}
	return nil
}

func oneOf(value string, choices ...string) bool {
	for _, choice := range choices {
		if value == choice {
			return true
		}
	}
	return false
}

func validateOwner(ownerSub string) error {
	if strings.TrimSpace(ownerSub) == "" {
		return errors.Join(ErrInvalidIncident, errors.New("owner must not be empty"))
	}
	return nil
}
