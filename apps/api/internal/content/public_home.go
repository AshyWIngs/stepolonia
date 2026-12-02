package content

import (
	"context"
	"database/sql"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/publication"
)

type PublicHomepage struct {
	PublicHome
	Sections []PublicHomeSection `json:"sections" nullable:"false" maxItems:"2" doc:"Available sections in display order. A section may have no visible cards."`
}

type PublicHomeSection struct {
	Namespace string       `json:"namespace" enum:"events,articles" doc:"Public route namespace for the section."`
	Items     []PublicItem `json:"items" nullable:"false" maxItems:"3" doc:"Up to three published cards, ordered for the selected section and language."`
}

func (PublicHomeSection) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "An ordered set of currently visible cards on the published homepage."
	return schema
}

// GetHome reads the homepage and its visible cards from one publication snapshot.
func (r *PublicReader) GetHome(ctx context.Context, language string) (PublicHomepage, error) {
	code, err := normalizeLanguage(language)
	if err != nil {
		return PublicHomepage{}, err
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return PublicHomepage{}, homeIntroReadError(err)
	}
	defer func() { _ = tx.Rollback() }()

	home, err := readPublicHomeIntro(ctx, tx, code)
	if err != nil {
		return PublicHomepage{}, err
	}
	sections, err := readPublicHomeSections(ctx, tx, code, home.SectionOrder)
	if err != nil {
		return PublicHomepage{}, err
	}
	if err = tx.Commit(); err != nil {
		return PublicHomepage{}, homeIntroReadError(err)
	}
	return PublicHomepage{PublicHome: home, Sections: sections}, nil
}

type homeSectionOption struct {
	typeKey, namespace string
	manual             bool
}

func homeSectionOptions(ctx context.Context, tx *sql.Tx, language string, order HomeSectionOrder) ([]homeSectionOption, error) {
	first := eventsNamespace
	if order == HomeArticlesFirst {
		first = articlesNamespace
	}
	rows, err := tx.QueryContext(ctx, `
 SELECT t.key,t.route_namespace,EXISTS(SELECT 1 FROM public.public_home_curation c
 WHERE c.language_code=$1 AND c.target_type_key=t.key)
 FROM public.public_content_types t
 WHERE (t.key,t.route_namespace) IN (($2,$3),($4,$5))
 ORDER BY (t.route_namespace=$6) DESC`, language, articleTypeKey, articlesNamespace, eventTypeKey, eventsNamespace, first)
	if err != nil {
		return nil, databaseError(err)
	}
	defer func() { _ = rows.Close() }()
	options := make([]homeSectionOption, 0, 2)
	for rows.Next() {
		var option homeSectionOption
		if err = rows.Scan(&option.typeKey, &option.namespace, &option.manual); err != nil {
			return nil, databaseError(err)
		}
		options = append(options, option)
	}
	return options, databaseError(rows.Err())
}

func readPublicHomeSections(ctx context.Context, tx *sql.Tx, language string, order HomeSectionOrder) ([]PublicHomeSection, error) {
	options, err := homeSectionOptions(ctx, tx, language, order)
	if err != nil {
		return nil, err
	}
	sections := make([]PublicHomeSection, 0, len(options))
	for _, option := range options {
		items, err := readHomeSectionItems(ctx, tx, language, option)
		if err != nil {
			return nil, err
		}
		for i := range items {
			if err = completePublicItem(ctx, tx, &items[i]); err != nil {
				return nil, err
			}
		}
		sections = append(sections, PublicHomeSection{Namespace: option.namespace, Items: items})
	}
	return sections, nil
}

func readHomeSectionItems(ctx context.Context, tx *sql.Tx, language string, option homeSectionOption) ([]PublicItem, error) {
	if !option.manual {
		return listPublishedItems(ctx, tx, option.typeKey, language, homeCurationLimit, 0, publication.Window{})
	}
	rows, err := tx.QueryContext(ctx, `SELECT `+publicItemColumns+`
 FROM public.public_home_curation c JOIN public.public_content_items i
 ON i.item_id=c.target_item_id AND i.language_code=c.language_code AND i.type_key=c.target_type_key
`+publicItemMetadataJoin+` WHERE c.language_code=$1 AND c.target_type_key=$2
 ORDER BY c.card_position`, language, option.typeKey)
	if err != nil {
		return nil, databaseError(err)
	}
	return scanPublicItems(rows)
}
