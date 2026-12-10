package content

import (
	"context"
	"database/sql"
	"errors"

	"stepolonia/apps/api/internal/identity"
)

const portalHomeTypeKey = "portal_home"

type PortalHomeSelection struct {
	ItemID        string `json:"item_id" format:"uuid" doc:"Designated homepage material readable under the actor's content grant."`
	CollectionKey string `json:"collection_key" doc:"Registry collection of the designated material."`
}

// ReadPortalHome returns the designated homepage item within the actor's read scope.
func (e *DraftEditor) ReadPortalHome(ctx context.Context, req identity.AuthRequest) (PortalHomeSelection, error) {
	if e == nil || e.auth == nil {
		return PortalHomeSelection{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftReadTimeout)
	defer cancel()

	var selection PortalHomeSelection
	err := e.auth.WithSession(ctx, req, false, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		err := tx.QueryRowContext(ctx, `SELECT item_id FROM public.portal_home WHERE singleton AND item_id IS NOT NULL`).Scan(&selection.ItemID)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrNotFound
		}
		if err != nil {
			return err
		}
		access, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, selection.ItemID)
		if err != nil {
			return err
		}
		selection.CollectionKey = access.TypeKey
		return nil
	})
	if err != nil {
		return PortalHomeSelection{}, err
	}
	return selection, nil
}
