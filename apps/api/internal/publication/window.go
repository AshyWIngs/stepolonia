// Package publication defines the time window shared by the two content lists.
package publication

import (
	"errors"
	"regexp"
	"time"
)

var timestampPattern = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T(?:[01][0-9]|2[0-3]):[0-5][0-9]:[0-5][0-9](?:\.[0-9]{1,9})?(?:Z|[+-](?:[01][0-9]|2[0-3]):[0-5][0-9])$`)

const (
	Newest      = "newest"
	Oldest      = "oldest"
	FromQuery   = "published_from"
	BeforeQuery = "published_before"
	SortQuery   = "publication_order"
)

// Window bounds the timestamp of the visible publication. The upper bound is exclusive.
type Window struct {
	From, Before *time.Time
	Sort         string
}

func (w Window) Valid() bool {
	return (w.Sort == "" || w.Sort == Newest || w.Sort == Oldest) &&
		(w.From == nil || w.Before == nil || w.From.Before(*w.Before))
}

// SQLBounds preserves both comparisons against PostgreSQL microsecond timestamps.
// Rounding either inclusive lower bound or exclusive upper bound down changes membership.
func (w Window) SQLBounds() (from, before *time.Time) {
	return ceilMicrosecond(w.From), ceilMicrosecond(w.Before)
}

func ceilMicrosecond(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	rounded := value.Truncate(time.Microsecond)
	if rounded.Before(*value) {
		rounded = rounded.Add(time.Microsecond)
	}
	return &rounded
}

func ParseWindow(from, before, order string) (Window, error) {
	result := Window{Sort: order}
	for _, bound := range []struct {
		raw   string
		value **time.Time
	}{{from, &result.From}, {before, &result.Before}} {
		if bound.raw == "" {
			continue
		}
		if !timestampPattern.MatchString(bound.raw) {
			return Window{}, errors.New("invalid publication timestamp")
		}
		parsed, err := time.Parse(time.RFC3339, bound.raw)
		if err != nil {
			return Window{}, err
		}
		utc := parsed.UTC()
		*bound.value = &utc
	}
	if !result.Valid() {
		return Window{}, errors.New("invalid publication window")
	}
	return result, nil
}
