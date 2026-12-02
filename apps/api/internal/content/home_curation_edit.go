package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"stepolonia/apps/api/internal/identity"
)

const homeCurationInvalidCode = "invalid_home_selection"

type homeCurationWriteAccess struct {
	field  func(string) bool
	target relationAccess
}

func checkHomeCurationPatch(ctx context.Context, tx *sql.Tx, state DraftState, schema TypeSchema, patch DraftPatch, access homeCurationWriteAccess) error {
	groups, bound, err := boundHomeCuration(ctx, tx, state.ItemID, schema)
	if err != nil || !bound {
		return err
	}
	if patch.ReplaceRelations || len(patch.Relations) > 0 || touchesUnconfiguredCuration(schema, patch, groups) {
		return problem(Validation, homeCurationInvalidCode)
	}
	for _, group := range groups {
		if err := checkHomeCurationGroupPatch(ctx, tx, state.Relations, patch, group, access); err != nil {
			return err
		}
	}
	return nil
}

func touchesUnconfiguredCuration(schema TypeSchema, patch DraftPatch, groups []homeCurationFields) bool {
	keys := patchKeys(schema, patch)
	for _, edit := range patch.RelationChanges {
		if index := slices.IndexFunc(schema.Fields, func(field Definition) bool { return field.ID == edit.FieldID }); index >= 0 {
			keys = append(keys, schema.Fields[index].Key)
		}
	}
	return slices.ContainsFunc(keys, func(key string) bool {
		return isHomeCurationKey(key) && !slices.ContainsFunc(groups, func(group homeCurationFields) bool {
			return group.Mode.Key == key || slices.ContainsFunc(group.Slots[:], func(slot Definition) bool { return slot.Key == key })
		})
	})
}

func checkHomeCurationGroupPatch(ctx context.Context, tx *sql.Tx, old []Relation, patch DraftPatch, group homeCurationFields, access homeCurationWriteAccess) error {
	changes := groupChanges(patch, group)
	if len(changes) != 0 && (!group.allowsFields(access.field) || access.target == nil) {
		return identity.ErrPermissionDenied
	}
	for locale, edits := range changes {
		if err := checkExistingHomeSelection(old, group, locale, access.target); err != nil {
			return err
		}
		if err := checkHomeCurationSelection(ctx, tx, locale, patch.Locales[locale], group, edits, access.target); err != nil {
			return err
		}
	}
	return nil
}

func checkExistingHomeSelection(relations []Relation, group homeCurationFields, locale string, readable relationAccess) error {
	for _, relation := range relations {
		if relation.Locale != locale || !group.containsSlot(relation.FieldID) {
			continue
		}
		allowed, err := readable(relation)
		if err != nil {
			return err
		}
		if !allowed {
			return identity.ErrPermissionDenied
		}
	}
	return nil
}

func groupChanges(patch DraftPatch, group homeCurationFields) map[string][]RelationChange {
	changes := make(map[string][]RelationChange)
	for locale, values := range patch.Locales {
		if _, present := values.Values[group.Mode.Key]; present || slices.Contains(values.Unset, group.Mode.Key) {
			changes[locale] = nil
		}
	}
	for _, change := range patch.RelationChanges {
		if group.containsSlot(change.FieldID) {
			changes[change.Locale] = append(changes[change.Locale], change)
		}
	}
	return changes
}

func checkHomeCurationSelection(ctx context.Context, tx *sql.Tx, locale string, patch ValuePatch, group homeCurationFields, edits []RelationChange, readable relationAccess) error {
	mode := patch.Values[group.Mode.Key]
	if mode.Kind != kindEnum || slices.Contains(patch.Unset, group.Mode.Key) || len(edits) != homeCurationLimit {
		return problem(Validation, homeCurationInvalidCode)
	}
	ordered, err := orderedHomeCurationPatch(locale, group, edits)
	if err != nil {
		return err
	}
	if err := validateHomeCurationOrder(mode.Value, ordered); err != nil {
		return err
	}
	if _, err := languageGeneration(ctx, tx, locale); err != nil {
		return err
	}
	for _, relation := range ordered {
		if relation.TargetItemID == "" {
			break
		}
		allowed, err := readable(relation)
		if err != nil {
			return err
		}
		if !allowed {
			return problem(Forbidden, relationEditDeniedCode)
		}
		if err := checkPublishedRelation(ctx, tx, relation, locale); err != nil {
			return err
		}
	}
	return nil
}

func orderedHomeCurationPatch(locale string, group homeCurationFields, edits []RelationChange) ([]Relation, error) {
	ordered := make([]Relation, 0, homeCurationLimit)
	for _, slot := range group.Slots {
		index := slices.IndexFunc(edits, func(edit RelationChange) bool { return edit.FieldID == slot.ID })
		if index < 0 {
			return nil, problem(Validation, homeCurationInvalidCode)
		}
		ordered = append(ordered, Relation{FieldID: slot.ID, Locale: locale, TargetTypeID: slot.TargetTypeID, TargetItemID: edits[index].TargetItemID})
	}
	return ordered, nil
}

func validateHomeCurationOrder(rawMode json.RawMessage, ordered []Relation) error {
	var mode string
	if len(rawMode) == 0 {
		mode = homeCurationLatest
	} else if json.Unmarshal(rawMode, &mode) != nil || (mode != homeCurationLatest && mode != homeCurationManual) {
		return problem(Validation, homeCurationInvalidCode)
	}
	seen := make(map[string]bool, homeCurationLimit)
	empty := false
	for _, slot := range ordered {
		if slot.TargetItemID == "" {
			empty = true
			continue
		}
		id := strings.ToLower(slot.TargetItemID)
		if mode != homeCurationManual || empty || seen[id] {
			return problem(Validation, homeCurationInvalidCode)
		}
		seen[id] = true
	}
	return nil
}

// The picker searches and displays the published title. A caller that bypasses
// the picker must have the same item and field read authority to select a card.
func canReadHomeCurationTarget(ctx context.Context, tx *sql.Tx, session identity.Session, relation Relation) (bool, error) {
	access, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, relation.TargetItemID)
	if errors.Is(err, identity.ErrNotFound) {
		return false, nil
	}
	if err != nil || access.TypeID != relation.TargetTypeID {
		return false, err
	}
	var titleID string
	err = tx.QueryRowContext(ctx, `SELECT field_id::text FROM public.content_fields WHERE type_id=$1 AND key=$2`, access.TypeID, titleFieldKey).Scan(&titleID)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil && access.AllowsField(titleID), err
}
