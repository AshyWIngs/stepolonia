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
		return false, problem(Validation, invalidLocalesCode)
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

// Linked translations must agree, including translations still in draft that have recorded
// an opt-out. An explicitly supplied legacy credit can also identify someone.
func requirePublicationAnonymity(ctx context.Context, tx *sql.Tx, itemID string, locales map[string]publicationLocale) error {
	var named, anonymous bool
	for _, locale := range locales {
		if locale.ShowAuthor || locale.LegacyCredit.Valid {
			named = true
		} else {
			anonymous = true
		}
	}
	if !named {
		return nil
	}
	if !anonymous {
		err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.content_draft_locales
 WHERE item_id=$1 AND publish_anonymously)`, itemID).Scan(&anonymous)
		if err != nil {
			return err
		}
	}
	if anonymous {
		return problem(Conflict, translationAnonymityConflictCode)
	}
	return nil
}

func assignPublicationAttribution(ctx context.Context, tx *sql.Tx, itemID string, locale *publicationLocale, options PublicationOptions) error {
	locale.PublisherID = sql.NullString{String: options.publisherID, Valid: options.publisherID != ""}
	if anonymous, specified := options.AnonymousByLocale[locale.Locale]; specified {
		if _, err := setTranslationAnonymity(ctx, tx, itemID, locale.Locale, options.publisherID, anonymous, true); err != nil {
			return err
		}
	}
	return tx.QueryRowContext(ctx, `SELECT NOT l.publish_anonymously AND i.author_id IS NOT NULL
 FROM public.content_draft_locales l JOIN public.content_items i ON i.id=l.item_id
 WHERE l.item_id=$1 AND l.locale_code=$2`, itemID, locale.Locale).Scan(&locale.ShowAuthor)
}
