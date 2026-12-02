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

type HomeSectionOrder string

const (
	HomeEventsFirst   HomeSectionOrder = "events_first"
	HomeArticlesFirst HomeSectionOrder = "articles_first"
)

type PublicHome struct {
	Intro        *PublicHomeIntro `json:"intro" doc:"Published introduction, or null when no introduction is available in this language."`
	SectionOrder HomeSectionOrder `json:"section_order" enum:"events_first,articles_first" doc:"Order of the homepage sections in this language. Events appear first if no order is published."`
}

func (r *PublicReader) GetHomeIntro(ctx context.Context, language string) (PublicHome, error) {
	code, err := normalizeLanguage(language)
	if err != nil {
		return PublicHome{}, err
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return PublicHome{}, homeIntroReadError(err)
	}
	defer func() { _ = tx.Rollback() }()

	home, err := readPublicHomeIntro(ctx, tx, code)
	if err != nil {
		return PublicHome{}, err
	}
	if err = tx.Commit(); err != nil {
		return PublicHome{}, homeIntroReadError(err)
	}
	return home, nil
}

func readPublicHomeIntro(ctx context.Context, tx *sql.Tx, code string) (PublicHome, error) {
	var published bool
	var title, body, sectionOrder sql.NullString
	err := tx.QueryRowContext(ctx, `
SELECT intro.language_code IS NOT NULL, intro.title, intro.body, layout.section_order
FROM public.public_languages AS language
LEFT JOIN public.public_home_intro AS intro ON intro.language_code = language.code
LEFT JOIN public.public_home_section_order AS layout ON layout.language_code = language.code
WHERE language.code = $1`, code).Scan(&published, &title, &body, &sectionOrder)
	if errors.Is(err, sql.ErrNoRows) {
		return PublicHome{}, problem(NotFound, contentNotFoundCode)
	}
	if err != nil {
		return PublicHome{}, homeIntroReadError(err)
	}
	if published && (!title.Valid || !body.Valid) {
		return PublicHome{}, problem(Unavailable, invalidPublicProjectionCode)
	}
	home := PublicHome{SectionOrder: HomeEventsFirst}
	if HomeSectionOrder(sectionOrder.String) == HomeArticlesFirst {
		home.SectionOrder = HomeArticlesFirst
	}
	if published {
		home.Intro = &PublicHomeIntro{Title: title.String, Body: body.String}
	}
	return home, nil
}

func homeIntroReadError(err error) error {
	var failure *Error
	if errors.As(err, &failure) && failure.Kind == Unavailable {
		return err
	}
	return fmt.Errorf("%w: %w", problem(Unavailable, "dependency_unavailable"), err)
}
