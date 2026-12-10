package content

import (
	"context"
	"database/sql"
	"errors"
	"maps"
	"slices"

	"stepolonia/apps/api/internal/identity"
)

const PublicationRestoreUnavailableCode = "publication_restore_unavailable"

type restorablePublication struct {
	id       string
	schemaNo int64
	locales  map[string]publicationLocale
}

func findRestorablePublication(ctx context.Context, tx *sql.Tx, itemID string) (restorablePublication, error) {
	publication := restorablePublication{locales: map[string]publicationLocale{}}
	rows, err := tx.QueryContext(ctx, `SELECT p.id::text,p.schema_no,l.locale_code,l.show_author,l.public_publisher_name
 FROM public.content_items i
 JOIN LATERAL (SELECT id,schema_no FROM public.content_publications
  WHERE item_id=i.id AND sealed ORDER BY revision_no DESC LIMIT 1) p ON true
 JOIN public.content_publication_locales l ON l.publication_id=p.id
 JOIN public.languages lang ON lang.code=l.locale_code AND lang.is_enabled AND lang.generation=l.locale_generation
 WHERE i.id=$1 AND i.published_id IS NULL`, itemID)
	if err != nil {
		return publication, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var locale publicationLocale
		if err := rows.Scan(&publication.id, &publication.schemaNo, &locale.Locale, &locale.ShowAuthor, &locale.LegacyCredit); err != nil {
			return publication, err
		}
		publication.locales[locale.Locale] = locale
	}
	return publication, rows.Err()
}

func restorableLocaleHints(ctx context.Context, tx *sql.Tx, access identity.ContentItemAccess, itemID string) ([]string, error) {
	if access.TypeID == "" {
		return nil, nil
	}
	prior, err := findRestorablePublication(ctx, tx, itemID)
	if err != nil || len(prior.locales) == 0 {
		return nil, err
	}
	allowed, _, err := schemaAccessCoverage(ctx, tx, access, prior.schemaNo)
	if !allowed || err != nil {
		return nil, err
	}
	if err := requirePublicationAnonymity(ctx, tx, itemID, prior.locales); err != nil {
		var domain *Error
		if errors.As(err, &domain) && domain.Code == translationAnonymityConflictCode {
			return nil, nil
		}
		return nil, err
	}
	return slices.Sorted(maps.Keys(prior.locales)), nil
}

// RestorePublicationForType points at the last sealed revision without copying
// or approving editable draft values. The old schema only governs that snapshot.
func (e *DraftEditor) RestorePublicationForType(ctx context.Context, req identity.AuthRequest, typeKey, itemID string, expected, schemaNo int64) (DraftState, error) {
	if e == nil || e.auth == nil {
		return DraftState{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var out DraftState
	err := e.auth.WithDraftPublicationRestore(ctx, req, itemID, func(ctx context.Context, tx *sql.Tx, session identity.Session, itemID string) error {
		state, access, err := loadDraftForTransition(ctx, tx, session, identity.OpContentPublish, typeKey, itemID)
		if err != nil {
			return auditedCandidateError(err)
		}
		if err := validateDraftVersions(state, expected, schemaNo); err != nil {
			return auditedCandidateError(err)
		}
		if err := restorePreviousPublication(ctx, tx, session, access, &state); err != nil {
			return auditedCandidateError(err)
		}
		schema, err := loadSchema(ctx, tx, state.TypeID, state.SchemaNo)
		if err != nil {
			return databaseError(err)
		}
		out, err = candidateResponse(ctx, tx, session, state, schema, identity.OpContentPublish)
		return err
	})
	return draftCommandResult(out, err)
}

func restorePreviousPublication(ctx context.Context, tx *sql.Tx, session identity.Session, access identity.ContentItemAccess, state *DraftState) error {
	prior, err := findRestorablePublication(ctx, tx, state.ItemID)
	if err != nil {
		return databaseError(err)
	}
	if len(prior.locales) == 0 {
		return problem(Conflict, PublicationRestoreUnavailableCode)
	}
	allowed, _, err := schemaAccessCoverage(ctx, tx, access, prior.schemaNo)
	if err != nil {
		return databaseError(err)
	}
	if !allowed {
		return identity.ErrPermissionDenied
	}
	if err := requirePublicationAnonymity(ctx, tx, state.ItemID, prior.locales); err != nil {
		return err
	}
	if err := checkRestoredRelations(ctx, tx, session, state.ItemID, prior); err != nil {
		return err
	}
	if err := pointToPublication(ctx, tx, state, prior.id); err != nil {
		return databaseError(err)
	}
	return nil
}

func checkRestoredRelations(ctx context.Context, tx *sql.Tx, session identity.Session, itemID string, prior restorablePublication) error {
	relations, err := loadRelations(ctx, tx, itemID, prior.id)
	if err != nil {
		return databaseError(err)
	}
	for _, relation := range relations {
		if _, eligible := prior.locales[relation.Locale]; relation.Locale != "" && !eligible {
			continue
		}
		readable, err := canReadRelation(ctx, tx, session, relation)
		if err != nil {
			return err
		}
		if !readable {
			return problem(Conflict, relationUnavailableCode)
		}
	}
	return nil
}
