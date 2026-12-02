package content

import (
	"context"
	"database/sql"
	"slices"

	"stepolonia/apps/api/internal/identity"
)

func readHomeAwareRelations(ctx context.Context, tx *sql.Tx, session identity.Session, itemID string, schema TypeSchema) (relationAccess, error) {
	groups, _, err := boundHomeCuration(ctx, tx, itemID, schema)
	if err != nil {
		return nil, err
	}
	return func(relation Relation) (bool, error) {
		if homeCurationRelation(groups, relation) {
			return canReadHomeCurationTarget(ctx, tx, session, relation)
		}
		return canReadRelation(ctx, tx, session, relation)
	}, nil
}

func loadHomeCurationLocks(ctx context.Context, tx *sql.Tx, session identity.Session, access identity.ContentItemAccess, metadata *DraftMetadata) error {
	if access.TypeKey != portalHomeTypeKey || !slices.ContainsFunc(metadata.Fields, func(field DraftFieldMetadata) bool { return isHomeCurationKey(field.Key) }) {
		return nil
	}
	schema, err := loadSchema(ctx, tx, access.TypeID, metadata.SchemaNo)
	if err != nil {
		return err
	}
	groups, _, err := boundHomeCuration(ctx, tx, metadata.ItemID, schema)
	if err != nil || len(groups) == 0 {
		return err
	}
	relations, err := loadRelations(ctx, tx, metadata.ItemID, "")
	if err != nil {
		return err
	}
	metadata.HomeCurationLocks, err = findHomeCurationLocks(groups, relations, access.AllowsField, func(relation Relation) (bool, error) {
		return canReadHomeCurationTarget(ctx, tx, session, relation)
	})
	return err
}

func findHomeCurationLocks(groups []homeCurationFields, relations []Relation, fieldReadable func(string) bool, targetReadable relationAccess) (map[string][]string, error) {
	readable := make([]homeCurationFields, 0, len(groups))
	for _, group := range groups {
		if group.allowsFields(fieldReadable) {
			readable = append(readable, group)
		}
	}
	locks := make(map[string][]string)
	for _, relation := range relations {
		groupIndex := slices.IndexFunc(readable, func(group homeCurationFields) bool { return group.containsSlot(relation.FieldID) })
		if groupIndex < 0 || relation.Locale == "" {
			continue
		}
		group := readable[groupIndex]
		if slices.Contains(locks[relation.Locale], group.namespace) {
			continue
		}
		allowed, err := targetReadable(relation)
		if err != nil {
			return nil, err
		}
		if !allowed {
			locks[relation.Locale] = append(locks[relation.Locale], group.namespace)
		}
	}
	return locks, nil
}
