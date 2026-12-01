package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/jackc/pgx/v5/pgtype"
	"stepolonia/apps/api/internal/identity"
)

var (
	ErrInvalidHomeItem  = errors.New("select an enabled portal_home item with a public localized Markdown body")
	ErrHomeAlreadyBound = errors.New("a different material is already designated as the homepage")
)

// BindPortalHome designates an existing material once for this installation.
// Creating, editing and publishing the material remain editorial commands.
func BindPortalHome(ctx context.Context, db *sql.DB, rawItemID string) error {
	var itemID pgtype.UUID
	if len(rawItemID) != 36 || itemID.Scan(rawItemID) != nil || !itemID.Valid {
		return ErrInvalidHomeItem
	}
	return identity.WithWriteMutex(ctx, db, func(ctx context.Context, tx *sql.Tx) error {
		var owner bool
		if err := tx.QueryRowContext(ctx, `SELECT current_user=session_user AND current_user=pg_catalog.pg_get_userbyid(datdba)
 FROM pg_catalog.pg_database WHERE datname=current_database()`).Scan(&owner); err != nil {
			return err
		}
		if !owner {
			return identity.ErrPermissionDenied
		}
		return bindHomeItem(ctx, tx, itemID)
	})
}

func bindHomeItem(ctx context.Context, tx *sql.Tx, itemID pgtype.UUID) error {
	var existing pgtype.UUID
	err := tx.QueryRowContext(ctx, `SELECT item_id FROM public.portal_home WHERE singleton`).Scan(&existing)
	if err == nil {
		if existing == itemID {
			return nil
		}
		return ErrHomeAlreadyBound
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var valid bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT 1 FROM public.content_items AS i
 JOIN public.content_types AS t ON t.id=i.type_id
 JOIN public.content_fields AS f ON f.type_id=t.id AND f.key='body'
 JOIN public.content_field_definitions AS d
 ON d.type_id=t.id AND d.field_id=f.field_id AND d.schema_no=t.current_schema_no
 WHERE i.id=$1 AND t.key='portal_home' AND t.enabled
 AND d.kind='markdown' AND d.scope='localized' AND d.visibility='public' AND d.required
)`, itemID).Scan(&valid)
	if err != nil {
		return err
	}
	if !valid {
		return ErrInvalidHomeItem
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.portal_home(item_id) VALUES ($1)`, itemID)
	return err
}
