package content

import (
	"context"
	"database/sql"

	"github.com/danielgtaylor/huma/v2"
)

type PublicHomepage struct {
	PublicHome
	Sections []PublicHomeSection `json:"sections" nullable:"false" maxItems:"2" doc:"Available sections in display order. A section may have no visible cards."`
}

type PublicHomeSection struct {
	Namespace string       `json:"namespace" enum:"events,articles" doc:"Public route namespace for the section."`
	Items     []PublicItem `json:"items" nullable:"false" maxItems:"12" doc:"Published cards up to the section limit. Pinned materials appear first in editorial order, followed by the section feed."`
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

const defaultHomeCardCount = 3

type homeSectionOption struct {
	typeKey, namespace string
	cardLimit          int
}

func homeSectionOptions(ctx context.Context, tx *sql.Tx, language string, order HomeSectionOrder) ([]homeSectionOption, error) {
	first := eventsNamespace
	if order == HomeArticlesFirst {
		first = articlesNamespace
	}
	rows, err := tx.QueryContext(ctx, `
 SELECT t.key,t.route_namespace,coalesce(l.card_limit,$7)
 FROM public.public_content_types t
 LEFT JOIN public.public_home_section_limits l ON l.route_namespace=t.route_namespace AND l.language_code=$6
 WHERE (t.key,t.route_namespace) IN (($1,$2),($3,$4))
 ORDER BY (t.route_namespace=$5) DESC`, articleTypeKey, articlesNamespace, eventTypeKey, eventsNamespace, first, language, defaultHomeCardCount)
	if err != nil {
		return nil, databaseError(err)
	}
	defer func() { _ = rows.Close() }()
	options := make([]homeSectionOption, 0, 2)
	for rows.Next() {
		var option homeSectionOption
		if err = rows.Scan(&option.typeKey, &option.namespace, &option.cardLimit); err != nil {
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
	rows, err := tx.QueryContext(ctx, `SELECT `+publicItemColumns+`
 FROM public.public_content_items i`+publicItemMetadataJoin+`
 LEFT JOIN public.public_home_curation c ON c.target_item_id=i.item_id
 AND c.language_code=i.language_code AND c.target_type_key=i.type_key
 WHERE i.language_code=$1 AND i.type_key=$2
 ORDER BY c.card_position ASC NULLS LAST, m.published_at DESC, i.item_id DESC
 LIMIT $3`, language, option.typeKey, option.cardLimit)
	if err != nil {
		return nil, databaseError(err)
	}
	return scanPublicItems(rows)
}
