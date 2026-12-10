package identity

import (
	"context"
	"database/sql"
	"errors"
)

// DraftDiscardAccess returns whether an accessible draft has publication history.
// Create access alone does not authorize discarding an existing item.
func (s Session) DraftDiscardAccess(ctx context.Context, tx *sql.Tx, typeKey, itemID string) (bool, error) {
	if s.kind != sessionFull {
		return false, ErrPermissionDenied
	}
	id, valid := canonicalMembershipID(itemID)
	if !valid {
		return false, ErrNotFound
	}
	var hasPublication bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT 1 FROM public.content_publications p WHERE p.item_id=i.id)
 FROM public.content_items i
 JOIN public.content_drafts d ON d.item_id=i.id
 JOIN public.content_types t ON t.id=i.type_id
 WHERE i.id=$2 AND t.key=$3 AND t.enabled AND i.discarded_at IS NULL
 AND EXISTS (
  SELECT 1 FROM public.role_grants g
  JOIN public.roles r ON r.id=g.role_id AND r.state='active'
  JOIN public.user_roles m ON m.role_id=r.id AND m.user_id=$1
  JOIN public.permission_operations o ON o.key=g.operation AND o.scope='content'
  WHERE g.type_id=i.type_id AND g.scope='content' AND g.operation=$4
  AND (g.object_scope='any' OR (g.object_scope='assigned' AND EXISTS (
   SELECT 1 FROM public.content_item_assignments a WHERE a.item_id=i.id AND a.user_id=$1)))
  AND NOT EXISTS (SELECT 1 FROM public.grant_fields f WHERE f.grant_id=g.id)
 )`, s.user, id, typeKey, OpContentDiscardDraft).Scan(&hasPublication)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	return hasPublication, err
}
