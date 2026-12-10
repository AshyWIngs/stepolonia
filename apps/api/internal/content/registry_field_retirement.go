package content

import (
	"context"
	"database/sql"
	"slices"

	"stepolonia/apps/api/internal/identity"
)

const (
	FieldRetirementLockedCode = "field_retirement_locked"
	FieldKeyRetiredCode       = "field_key_retired"
)

// FieldRetirementEditable excludes required and renderer identity fields.
func FieldRetirementEditable(field Definition) bool {
	return !field.Required && field.Key != titleFieldKey && field.Key != slugFieldKey
}

func (e *DraftEditor) RetireCollectionField(ctx context.Context, req identity.AuthRequest, typeKey, key string, version int64) (TypeSchema, error) {
	if e == nil || e.auth == nil {
		return TypeSchema{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var out TypeSchema
	err := e.auth.WithFieldRetirement(ctx, req, func(ctx context.Context, tx *sql.Tx) (string, error) {
		current, err := loadManagedCollection(ctx, tx, typeKey)
		if err != nil {
			return "", auditedCandidateError(err)
		}
		out = current
		fieldID, err := retireCollectionField(ctx, tx, &out, key, version)
		return fieldID, auditedCandidateError(err)
	})
	return registryCommandResult(out, err)
}

func retireCollectionField(ctx context.Context, tx *sql.Tx, schema *TypeSchema, key string, version int64) (string, error) {
	index, err := registryFieldIndex(*schema, key, version)
	if err != nil {
		return "", err
	}
	field := schema.Fields[index]
	if !schema.Enabled || !FieldRetirementEditable(field) {
		return "", problem(Conflict, FieldRetirementLockedCode)
	}
	remaining := slices.Delete(schema.Fields, index, index+1)
	input := TypeInput{Key: schema.Key, RouteNamespace: schema.RouteNamespace, Fields: remaining}
	if err := ValidateType(input); err != nil {
		return "", err
	}
	next := schema.SchemaNo + 1
	if err := storeSchema(ctx, tx, schema.TypeID, next, remaining); err != nil {
		return "", databaseError(err)
	}
	if err := setRegistryFieldHidden(ctx, tx, schema.TypeID, field.ID, true); err != nil {
		return "", err
	}
	err = tx.QueryRowContext(ctx, `UPDATE public.content_types SET current_schema_no=$2,version=version+1
 WHERE id=$1 RETURNING version`, schema.TypeID, next).Scan(&schema.Version)
	schema.Fields, schema.SchemaNo = remaining, next
	return field.ID, databaseError(err)
}

// Draft relations must be pruned before switching schemas because their
// definitions are referenced through a non-deferrable foreign key.
func pruneRetiredDraftFields(ctx context.Context, tx *sql.Tx, state DraftState, target TypeSchema) error {
	pinned, err := loadSchema(ctx, tx, state.TypeID, state.SchemaNo)
	if err != nil {
		return err
	}
	remaining := make(map[string]struct{}, len(target.Fields))
	for _, field := range target.Fields {
		remaining[field.ID] = struct{}{}
	}
	var relations, shared, localized []string
	for _, field := range pinned.Fields {
		if _, kept := remaining[field.ID]; kept {
			continue
		}
		switch {
		case field.isRelation():
			relations = append(relations, field.ID)
		case field.Scope == scopeShared:
			shared = append(shared, field.Key)
		default:
			localized = append(localized, field.Key)
		}
	}
	for _, operation := range []struct {
		sql  string
		keys []string
	}{
		{`DELETE FROM public.content_draft_relations WHERE item_id=$1 AND field_id::text=ANY($2::text[])`, relations},
		{`UPDATE public.content_drafts SET shared_values=shared_values-$2::text[]
 WHERE item_id=$1 AND shared_values ?| $2::text[]`, shared},
		{`UPDATE public.content_draft_locales SET scalar_values=scalar_values-$2::text[]
 WHERE item_id=$1 AND scalar_values ?| $2::text[]`, localized},
	} {
		if len(operation.keys) > 0 {
			if _, err := tx.ExecContext(ctx, operation.sql, state.ItemID, operation.keys); err != nil {
				return err
			}
		}
	}
	return nil
}
