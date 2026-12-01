package content

import (
	"context"
	"database/sql"
	"errors"

	"stepolonia/apps/api/internal/identity"
)

const portalHomeTypeKey = "portal_home"

// ReadPortalHome returns the designated homepage item within the actor's read scope.
func (e *DraftEditor) ReadPortalHome(ctx context.Context, req identity.AuthRequest) (string, error) {
	if e == nil || e.auth == nil {
		return "", identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftReadTimeout)
	defer cancel()

	var itemID string
	err := e.auth.WithSession(ctx, req, false, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		err := tx.QueryRowContext(ctx, `SELECT item_id FROM public.portal_home WHERE singleton`).Scan(&itemID)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrNotFound
		}
		if err != nil {
			return err
		}
		access, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, itemID)
		if err != nil {
			return err
		}
		if access.TypeKey != portalHomeTypeKey {
			return identity.ErrNotFound
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	return itemID, nil
}
