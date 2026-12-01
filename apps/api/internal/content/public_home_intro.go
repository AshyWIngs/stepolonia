package content

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/danielgtaylor/huma/v2"
)

type PublicHomeIntro struct {
	Title string `json:"title" doc:"Published introduction title in the requested language."`
	Body  string `json:"body" doc:"Published Markdown source for safe rendering in the requested language."`
}

func (PublicHomeIntro) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "The published homepage introduction for the requested content language."
	return schema
}

func (r *PublicReader) GetHomeIntro(ctx context.Context, language string) (*PublicHomeIntro, error) {
	code, err := normalizeLanguage(language)
	if err != nil {
		return nil, err
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return nil, homeIntroReadError(err)
	}
	defer func() { _ = tx.Rollback() }()

	var published bool
	var title, body sql.NullString
	err = tx.QueryRowContext(ctx, `
SELECT intro.language_code IS NOT NULL, intro.title, intro.body
FROM public.public_languages AS language
LEFT JOIN public.public_home_intro AS intro ON intro.language_code = language.code
WHERE language.code = $1`, code).Scan(&published, &title, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, problem(NotFound, contentNotFoundCode)
	}
	if err != nil {
		return nil, homeIntroReadError(err)
	}
	if published && (!title.Valid || !body.Valid) {
		return nil, problem(Unavailable, invalidPublicProjectionCode)
	}
	if err = tx.Commit(); err != nil {
		return nil, homeIntroReadError(err)
	}
	if !published {
		return nil, nil
	}
	return &PublicHomeIntro{Title: title.String, Body: body.String}, nil
}

func homeIntroReadError(err error) error {
	var failure *Error
	if errors.As(err, &failure) && failure.Kind == Unavailable {
		return err
	}
	return fmt.Errorf("%w: %w", problem(Unavailable, "dependency_unavailable"), err)
}
