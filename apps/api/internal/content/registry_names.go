package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"maps"
	"strings"
	"unicode"
	"unicode/utf8"

	"stepolonia/apps/api/internal/identity"
)

const MaxCollectionTranslations = 128

func validCollectionName(name string) bool {
	return utf8.RuneCountInString(name) <= MaxCollectionNameLength && !strings.ContainsFunc(name, unicode.IsControl)
}

func encodeCollectionNames(translations map[string]string) (json.RawMessage, error) {
	if len(translations) > MaxCollectionTranslations {
		return nil, identity.ErrValidation
	}
	if len(translations) == 0 {
		return json.RawMessage(`{}`), nil
	}
	for language, name := range translations {
		canonical, err := normalizeLanguage(language)
		if err != nil || canonical != language || name == "" || strings.TrimSpace(name) != name || !validCollectionName(name) {
			return nil, identity.ErrValidation
		}
	}
	return json.Marshal(translations)
}

func (e *DraftEditor) SetCollectionNames(ctx context.Context, req identity.AuthRequest, key string, version int64, name string, translations map[string]string) (TypeSchema, error) {
	if e == nil || e.auth == nil {
		return TypeSchema{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var out TypeSchema
	_, err := e.auth.WithCollectionRevision(ctx, req, false, func(ctx context.Context, tx *sql.Tx) (identity.CollectionMutation, error) {
		current, err := loadManagedCollection(ctx, tx, key)
		if err != nil {
			return identity.CollectionMutation{}, auditedCandidateError(err)
		}
		out, err = updateCollectionNames(ctx, tx, current, version, name, translations)
		if err != nil {
			return identity.CollectionMutation{}, err
		}
		return identity.CollectionMutation{TypeID: out.TypeID}, nil
	})
	return registryCommandResult(out, err)
}

func updateCollectionNames(ctx context.Context, tx *sql.Tx, current TypeSchema, version int64, name string, translations map[string]string) (TypeSchema, error) {
	if current.Version != version {
		return TypeSchema{}, identity.ErrVersionConflict
	}
	name = strings.TrimSpace(name)
	if !validCollectionName(name) || name == "" && strings.HasPrefix(current.RouteNamespace, collectionNamespacePrefix) || translations == nil {
		return TypeSchema{}, identity.ErrValidation
	}
	encoded, err := encodeCollectionNames(translations)
	if err != nil {
		return TypeSchema{}, err
	}
	if current.DisplayName == name && maps.Equal(current.DisplayNames, translations) {
		return current, nil
	}
	err = tx.QueryRowContext(ctx, `UPDATE public.content_types SET display_name=$2,display_names=$3,version=version+1 WHERE id=$1 RETURNING version`, current.TypeID, name, encoded).Scan(&current.Version)
	if err != nil {
		return TypeSchema{}, err
	}
	current.DisplayName, current.DisplayNames = name, translations
	return current, nil
}
