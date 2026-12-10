package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

type PublicHomeIntro struct {
	Title        string          `json:"title" doc:"Published introduction title in the requested language."`
	Body         string          `json:"body" doc:"Published Markdown source for safe rendering in the requested language."`
	Hero         *PublicHomeHero `json:"hero,omitempty" doc:"Optional editorial introduction fields in the requested language."`
	DisableCover bool            `json:"disable_cover,omitempty" doc:"Whether the installation leaves the cover slot unbound, including the body-image fallback."`
}

type PublicHomeHero struct {
	Eyebrow   string          `json:"eyebrow,omitempty" doc:"Short line displayed above the title."`
	Lead      string          `json:"lead,omitempty" doc:"Plain text shown beneath the title."`
	Cover     string          `json:"cover,omitempty" doc:"Markdown image reference to managed media with alternative text."`
	Date      string          `json:"date,omitempty" format:"date-time" doc:"Date and time of the localized public field bound to the introduction."`
	Primary   *PublicHomeLink `json:"primary,omitempty" doc:"Primary link to a registered public collection."`
	Secondary *PublicHomeLink `json:"secondary,omitempty" doc:"Secondary link to a registered public collection."`
}

type PublicHomeLink struct {
	Label   string `json:"label" doc:"Published label in the requested content language."`
	Section string `json:"section" enum:"articles,events" doc:"Destination collection in the same content language."`
}

func (PublicHomeHero) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "Optional editorial display fields read from the current public homepage translation. Older publications may omit every field."
	return schema
}

func (PublicHomeLink) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "One optional editorial link. A complete label and supported destination are required before the response includes the link."
	return schema
}

func homeHero(raw []byte) (*PublicHomeHero, error) {
	var values map[string]string
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	return homeHeroValues(values), nil
}

func homeHeroValues(values map[string]string) *PublicHomeHero {
	link := func(labelKey, sectionKey string) *PublicHomeLink {
		label, section := strings.TrimSpace(values[labelKey]), values[sectionKey]
		if label == "" || (section != "articles" && section != "events") {
			return nil
		}
		return &PublicHomeLink{Label: label, Section: section}
	}
	hero := PublicHomeHero{
		Eyebrow:   strings.TrimSpace(values["eyebrow"]),
		Lead:      strings.TrimSpace(values["lead"]),
		Cover:     strings.TrimSpace(values["cover"]),
		Primary:   link("primary_label", "primary_section"),
		Secondary: link("secondary_label", "secondary_section"),
	}
	if _, err := time.Parse(time.RFC3339, values["date"]); err == nil {
		hero.Date = values["date"]
	}
	if hero == (PublicHomeHero{}) {
		return nil
	}
	return &hero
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
	var published, disableCover bool
	var title, body, sectionOrder sql.NullString
	var heroJSON []byte
	err := tx.QueryRowContext(ctx, `
SELECT intro.language_code IS NOT NULL, intro.title, intro.body, layout.section_order, intro.hero,
 coalesce(config.bindings->'intro'->>'cover','')=''
FROM public.public_languages AS language
CROSS JOIN public.public_home_layout AS config
LEFT JOIN public.public_home_intro AS intro ON intro.language_code = language.code
LEFT JOIN public.public_home_section_order AS layout ON layout.language_code = language.code
WHERE language.code = $1`, code).Scan(&published, &title, &body, &sectionOrder, &heroJSON, &disableCover)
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
		hero, err := homeHero(heroJSON)
		if err != nil {
			return PublicHome{}, homeIntroReadError(err)
		}
		home.Intro = &PublicHomeIntro{Title: title.String, Body: body.String, Hero: hero, DisableCover: disableCover}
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
