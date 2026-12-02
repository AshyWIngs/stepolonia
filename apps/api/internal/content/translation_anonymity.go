package content

import (
	"context"
	"database/sql"
	"errors"
)

// Only the creator can remove anonymity. A moderator may withhold attribution
// when publishing. Both commands already hold the item lock and check its version.
func setTranslationAnonymity(ctx context.Context, tx *sql.Tx, itemID, locale, actorID string, anonymous, publishing bool) (bool, error) {
	var current, creator bool
	err := tx.QueryRowContext(ctx, `SELECT l.publish_anonymously,coalesce(i.author_id::text=$3,false)
 FROM public.content_draft_locales l JOIN public.content_items i ON i.id=l.item_id
 WHERE l.item_id=$1 AND l.locale_code=$2`, itemID, locale, actorID).Scan(&current, &creator)
	if errors.Is(err, sql.ErrNoRows) {
		return false, problem(Validation, "invalid_locales")
	}
	if err != nil {
		return false, err
	}
	if !creator && (!publishing || current && !anonymous) {
		return false, problem(Forbidden, "author_consent_required")
	}
	if current == anonymous {
		return false, nil
	}
	_, err = tx.ExecContext(ctx, `UPDATE public.content_draft_locales SET publish_anonymously=$3
 WHERE item_id=$1 AND locale_code=$2`, itemID, locale, anonymous)
	return err == nil, err
}
