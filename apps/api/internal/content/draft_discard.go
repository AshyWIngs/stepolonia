package content

import (
	"context"
	"database/sql"
	"errors"

	"stepolonia/apps/api/internal/identity"
)

const (
	DraftHasPublicationCode = "draft_has_publication"
	DraftInUseCode          = "draft_in_use"
)

// DiscardDraftForType removes a never-published draft while retaining its item identity.
func (e *DraftEditor) DiscardDraftForType(ctx context.Context, req identity.AuthRequest, typeKey, itemID string, expected int64) error {
	if e == nil || e.auth == nil {
		return identity.ErrSecurityUnavailable
	}
	if expected < 1 {
		return identity.ErrValidation
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	return e.auth.WithDraftDiscard(ctx, req, itemID, func(ctx context.Context, tx *sql.Tx, session identity.Session, itemID string) error {
		if _, err := session.DraftDiscardAccess(ctx, tx, typeKey, itemID); err != nil {
			return err
		}
		return auditedCandidateError(discardDraft(ctx, tx, itemID, expected))
	})
}

func discardDraft(ctx context.Context, tx *sql.Tx, itemID string, expected int64) error {
	var status string
	if err := tx.QueryRowContext(ctx, `SELECT public.discard_content_draft($1,$2)`, itemID, expected).Scan(&status); err != nil {
		return databaseError(err)
	}
	switch status {
	case "discarded":
		return nil
	case string(NotFound):
		return identity.ErrNotFound
	case versionConflictCode, DraftHasPublicationCode, DraftInUseCode:
		return problem(Conflict, status)
	default:
		return identity.ErrSecurityUnavailable
	}
}

func canDiscardDraft(ctx context.Context, tx *sql.Tx, session identity.Session, typeKey, itemID string) (bool, error) {
	hasPublication, err := session.DraftDiscardAccess(ctx, tx, typeKey, itemID)
	if errors.Is(err, identity.ErrNotFound) {
		return false, nil
	}
	return !hasPublication && err == nil, err
}
