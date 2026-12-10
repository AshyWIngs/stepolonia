package content

import (
	"context"
	"database/sql"
	"errors"

	"stepolonia/apps/api/internal/identity"
)

// HomeAssignment is scoped to the open material; previous titles require both
// an item grant and a grant on the previous material's published title field.
type HomeAssignment struct {
	Version        int64             `json:"version,string"`
	Assigned       bool              `json:"assigned"`
	Titles         map[string]string `json:"titles,omitempty"`
	PreviousTitles map[string]string `json:"previous_titles,omitempty"`
}

func readHomeAssignment(ctx context.Context, tx *sql.Tx, session identity.Session, access identity.ContentItemAccess, itemID string, published bool) (*HomeAssignment, error) {
	allowed, err := session.CanManageSettings(ctx, tx)
	if err != nil || !allowed {
		return nil, err
	}
	var current string
	out := HomeAssignment{Version: 1}
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(item_id::text,''),version FROM public.portal_home WHERE singleton`).Scan(&current, &out.Version)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	out.Assigned = current == itemID
	if !out.Assigned && !published {
		return nil, nil
	}
	if published {
		out.Titles, err = readableHomeTitles(ctx, tx, itemID, access)
		if err != nil {
			return nil, err
		}
	}
	if out.Assigned || current == "" {
		return &out, nil
	}
	previousAccess, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, current)
	if errors.Is(err, identity.ErrNotFound) {
		return &out, nil
	}
	if err != nil {
		return nil, err
	}
	out.PreviousTitles, err = readableHomeTitles(ctx, tx, current, previousAccess)
	return &out, err
}

func readableHomeTitles(ctx context.Context, tx *sql.Tx, itemID string, access identity.ContentItemAccess) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT p.language_code,p.localized_values->>f.key
 FROM public.public_content_items p JOIN public.content_fields f ON f.type_id=$2 AND f.key=$3
 WHERE p.item_id=$1 AND f.field_id=ANY($4::uuid[]) AND jsonb_typeof(p.localized_values->f.key)='string'`,
		itemID, access.TypeID, titleFieldKey, access.FieldIDs())
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	titles := make(map[string]string)
	for rows.Next() {
		var lang, title string
		if err := rows.Scan(&lang, &title); err != nil {
			return nil, err
		}
		titles[lang] = title
	}
	return titles, rows.Err()
}

// ChangeHomeAssignment checks material scope and installation authority in the
// same transaction as the versioned pointer update and its audit.
func (e *DraftEditor) ChangeHomeAssignment(ctx context.Context, req identity.AuthRequest, itemID string, assigned bool, expected int64) (HomeAssignment, error) {
	if e == nil || e.auth == nil {
		return HomeAssignment{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var result HomeAssignment
	err := e.auth.WithHomeAssignment(ctx, req, itemID, assigned, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		if expected < 1 {
			return identity.ErrValidation
		}
		if _, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, itemID); err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, `SELECT public.change_portal_home($1,$2,$3)`, itemID, assigned, expected).Scan(&result.Version); err != nil {
			return err
		}
		if result.Version < 0 {
			return identity.ErrVersionConflict
		}
		if result.Version == 0 {
			return identity.ErrValidation
		}
		result.Assigned = assigned
		return nil
	})
	if err != nil {
		return HomeAssignment{}, err
	}
	return result, nil
}
