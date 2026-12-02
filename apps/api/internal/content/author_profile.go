package content

import (
	"context"
	"database/sql"
	"errors"

	"github.com/danielgtaylor/huma/v2"
	"github.com/jackc/pgx/v5/pgtype"
)

type AuthorProfile struct {
	Login      string       `json:"login" doc:"Public account login displayed on this author's named translations."`
	Items      []PublicItem `json:"items" nullable:"false" doc:"Current publications credited to this account in the requested language."`
	NextOffset *int         `json:"next_offset" doc:"Offset for the next page, or null at the end."`
}

func (AuthorProfile) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "An author's public profile and current named publications in the requested language."
	return schema
}
func (PublicAuthor) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "Public attribution for a translation. Anonymous translations omit account details and legacy credits have no profile."
	return schema
}

func (r *PublicReader) AuthorProfile(ctx context.Context, profileID, language string, limit, offset int) (AuthorProfile, error) {
	code, err := normalizeLanguage(language)
	if err != nil {
		return AuthorProfile{}, err
	}
	var id pgtype.UUID
	if len(profileID) != 36 || id.Scan(profileID) != nil || limit < 1 || limit > 100 || offset < 0 || offset > 10000 {
		return AuthorProfile{}, problem(Validation, "invalid_parameters")
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return AuthorProfile{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var profile AuthorProfile
	err = tx.QueryRowContext(ctx, `SELECT author_login FROM public.public_content_publication_metadata
 WHERE profile_id=$1 AND language_code=$2 LIMIT 1`, profileID, code).Scan(&profile.Login)
	if errors.Is(err, sql.ErrNoRows) {
		return AuthorProfile{}, problem(NotFound, contentNotFoundCode)
	}
	if err != nil {
		return AuthorProfile{}, databaseError(err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+publicItemColumns+`
 FROM public.public_content_items i`+publicItemMetadataJoin+` WHERE m.profile_id=$1 AND i.language_code=$2
 ORDER BY m.published_at DESC NULLS LAST,i.item_id DESC LIMIT $3 OFFSET $4`, profileID, code, limit+1, offset)
	if err != nil {
		return AuthorProfile{}, databaseError(err)
	}
	items, err := scanPublicItems(rows)
	if err != nil {
		return AuthorProfile{}, err
	}
	profile.Items, profile.NextOffset, err = completePublicPage(ctx, tx, items, limit, offset)
	if err != nil {
		return AuthorProfile{}, err
	}
	return profile, databaseError(tx.Commit())
}
