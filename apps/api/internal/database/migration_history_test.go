package database

import "testing"

func TestMigrationHistory(t *testing.T) {
	full := []migrationEvent{{0, true}}
	for version := int64(1); version <= 18; version++ {
		full = append(full, migrationEvent{version, true})
	}
	rolledBack := append([]migrationEvent{}, full...)
	for version := int64(18); version > 0; version-- {
		rolledBack = append(rolledBack, migrationEvent{version, false})
	}
	cases := []struct {
		name    string
		events  []migrationEvent
		version int64
		invalid bool
	}{
		{name: "fresh"},
		{name: "baseline", events: []migrationEvent{{0, true}}},
		{name: "full", events: full, version: 18},
		{name: "rolled back", events: rolledBack},
		{name: "reapply", events: append(append([]migrationEvent{}, rolledBack...), full[1:]...), version: 18},
		{name: "old monolith", events: []migrationEvent{{0, true}, {1, true}}, invalid: true},
		{name: "partial domain set", events: full[:3], invalid: true},
		{name: "previous four-domain set", events: full[:5], invalid: true},
		{name: "previous six-domain set", events: full[:7], invalid: true},
		{name: "gap at max four", events: []migrationEvent{{0, true}, {1, true}, {3, true}, {4, true}}, invalid: true},
		{name: "out of order at max four", events: []migrationEvent{{0, true}, {2, true}, {1, true}, {3, true}, {4, true}}, invalid: true},
		{name: "unknown", events: append(append([]migrationEvent{}, full...), migrationEvent{19, true}), invalid: true},
		{name: "duplicate", events: append(append([]migrationEvent{}, full...), migrationEvent{18, true}), invalid: true},
		{name: "eligible initial-settings predecessor", events: full[:8], version: 7},
		{name: "eligible images predecessor", events: full[:9], version: 8},
		{name: "eligible homepage predecessor", events: full[:10], version: 9},
		{name: "eligible homepage preview predecessor", events: full[:11], version: 10},
		{name: "eligible homepage order predecessor", events: full[:12], version: 11},
		{name: "eligible manual homepage predecessor", events: full[:13], version: 12},
		{name: "eligible homepage catalog predecessor", events: full[:14], version: 13},
		{name: "rolled back to manual homepage predecessor", events: append(append([]migrationEvent{}, full...), migrationEvent{18, false}, migrationEvent{17, false}, migrationEvent{16, false}, migrationEvent{15, false}, migrationEvent{14, false}, migrationEvent{13, false}), version: 12},
		{name: "out of order down", events: append(append([]migrationEvent{}, full...), migrationEvent{3, false}), invalid: true},
		{name: "repeated baseline", events: []migrationEvent{{0, true}, {0, true}}, invalid: true},
		{name: "negative", events: []migrationEvent{{-1, true}}, invalid: true},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			version, err := migrationVersion(test.events)
			if (err != nil) != test.invalid {
				t.Fatalf("invalid=%v, error=%v", test.invalid, err)
			}
			if err == nil && version != test.version {
				t.Fatalf("version=%d, want %d", version, test.version)
			}
		})
	}
}
