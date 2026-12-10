package content

import (
	"context"
	"database/sql"
	"slices"

	"stepolonia/apps/api/internal/identity"
)

const FieldVisibilityLockedCode = "field_visibility_locked"

// FieldPublicVisibilityEditable excludes private fields and renderer identity fields.
func FieldPublicVisibilityEditable(field Definition) bool {
	return field.Visibility == visibilityPublic && field.Key != titleFieldKey && field.Key != slugFieldKey
}

func (e *DraftEditor) SetFieldPublicVisibility(ctx context.Context, req identity.AuthRequest, typeKey, fieldKey string, version int64, hidden bool) (TypeSchema, error) {
	if e == nil || e.auth == nil {
		return TypeSchema{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var out TypeSchema
	err := e.auth.WithFieldPublicVisibility(ctx, req, hidden, func(ctx context.Context, tx *sql.Tx) (string, error) {
		current, err := loadManagedCollection(ctx, tx, typeKey)
		if err != nil {
			return "", auditedCandidateError(err)
		}
		out = current
		fieldID, err := updateFieldPublicVisibility(ctx, tx, &out, fieldKey, version, hidden)
		return fieldID, auditedCandidateError(err)
	})
	return registryCommandResult(out, err)
}

func updateFieldPublicVisibility(ctx context.Context, tx *sql.Tx, current *TypeSchema, key string, version int64, hidden bool) (string, error) {
	index, err := registryFieldIndex(*current, key, version)
	if err != nil {
		return "", err
	}
	field := &current.Fields[index]
	if !current.Enabled || !FieldPublicVisibilityEditable(*field) {
		return "", problem(Conflict, FieldVisibilityLockedCode)
	}
	if field.PublicHidden == hidden {
		return field.ID, nil
	}
	if err := setRegistryFieldHidden(ctx, tx, current.TypeID, field.ID, hidden); err != nil {
		return "", err
	}
	err = tx.QueryRowContext(ctx, `UPDATE public.content_types SET version=version+1 WHERE id=$1 RETURNING version`, current.TypeID).Scan(&current.Version)
	field.PublicHidden = hidden
	return field.ID, databaseError(err)
}

func registryFieldIndex(current TypeSchema, key string, version int64) (int, error) {
	if !typeKeyPattern.MatchString(key) || version < 1 {
		return -1, identity.ErrValidation
	}
	if current.Version != version {
		return -1, identity.ErrVersionConflict
	}
	index := slices.IndexFunc(current.Fields, func(field Definition) bool { return field.Key == key })
	if index < 0 {
		return -1, identity.ErrNotFound
	}
	return index, nil
}

func setRegistryFieldHidden(ctx context.Context, tx *sql.Tx, typeID, fieldID string, hidden bool) error {
	_, err := tx.ExecContext(ctx, `UPDATE public.content_fields SET public_hidden=$3 WHERE type_id=$1 AND field_id=$2`, typeID, fieldID, hidden)
	return databaseError(err)
}
