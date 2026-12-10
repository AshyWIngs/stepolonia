package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"stepolonia/apps/api/internal/identity"
	"stepolonia/apps/api/internal/publication"
)

// PublicComposition carries only resolved output. Registry identities and editor commands are private.
type PublicComposition struct {
	CollectionName string            `json:"collection_name,omitempty" doc:"Localized collection name for navigation to the material list."`
	Configured     bool              `json:"configured" doc:"True for an explicit published layout, including an intentionally empty one."`
	Item           *CompositionItem  `json:"item,omitempty" doc:"Published material for this page. Absent when there is no homepage translation."`
	Sections       []ComposedSection `json:"sections" nullable:"false" doc:"Visible sections in the published reading order."`
}
type ComposedSection struct {
	Layout string          `json:"layout" enum:"flow,columns,feature" doc:"Placement of blocks along the reading order."`
	Blocks []ComposedBlock `json:"blocks" nullable:"false" doc:"Ordered blocks ready for safe rendering."`
}
type DisplayBlock struct {
	Tone      string            `json:"tone,omitempty" enum:"eyebrow,lead,prose,primary,secondary" doc:"Presentation of a text field or link."`
	CardStyle string            `json:"card_style,omitempty" enum:"grid,compact" doc:"Arrangement of the cards in this feed."`
	Kind      string            `json:"kind" doc:"Component used to display this block."`
	FieldKey  string            `json:"field_key,omitempty" doc:"Public key of the resolved field."`
	Value     *PublicFieldValue `json:"value,omitempty" doc:"Tagged value from the current public projection."`
	Format    string            `json:"format,omitempty" doc:"Optional display format for this field."`
	Label     string            `json:"label,omitempty" doc:"Caption resolved in the requested language."`
	URL       string            `json:"url,omitempty" doc:"Relative URL of the permitted target."`
}
type ComposedBlock struct {
	DisplayBlock

	Cards []ComposedCard `json:"cards,omitempty" doc:"Feed cards with their published layouts applied."`
}
type ComposedCard struct {
	Item       CompositionItem `json:"item" doc:"Published material represented by this card."`
	Configured bool            `json:"configured" doc:"Whether an explicit published layout applies."`
	Sections   []CardSection   `json:"sections" nullable:"false" doc:"Visible sections in the published reading order."`
}
type CardSection struct {
	Layout string         `json:"layout" enum:"flow,columns,feature" doc:"Placement of blocks along the reading order."`
	Blocks []DisplayBlock `json:"blocks" nullable:"false" doc:"Ordered blocks ready for safe rendering."`
}
type CompositionPage struct {
	DisplayName            string         `json:"display_name" doc:"Collection heading resolved in the requested language."`
	Configured             bool           `json:"configured" doc:"Whether an explicit published layout applies."`
	Sections               []CardSection  `json:"sections" nullable:"false" doc:"Visible sections in the published reading order."`
	PublicationDateEnabled bool           `json:"publication_date_enabled" doc:"Whether this collection supports publication date filters."`
	Items                  []ComposedCard `json:"items" nullable:"false" doc:"Publications selected for this collection page or feed."`
	NextOffset             *int           `json:"next_offset" doc:"Next list offset, or null at the end."`
}

type presentationSource struct{ key, namespace, label string }
type resolvedLayout struct {
	configured bool
	sections   []PresentationSection
	fields     map[string]string
	sources    map[string]presentationSource
}

func publishedLayout(ctx context.Context, tx *sql.Tx, key, language, view, variant string) (resolvedLayout, error) {
	var raw []byte
	err := tx.QueryRowContext(ctx, `SELECT sections FROM public.public_presentations WHERE type_key=$1 AND language_scope IN ('',$2)
 AND view_kind=$3 AND variant IN ('',$4) ORDER BY (variant=$4) DESC,(language_scope=$2) DESC LIMIT 1`, key, language, view, variant).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return resolvedLayout{}, nil
	}
	if err != nil {
		return resolvedLayout{}, databaseError(err)
	}
	var sections []PresentationSection
	if err := json.Unmarshal(raw, &sections); err != nil {
		return resolvedLayout{}, problem(Unavailable, invalidPublicProjectionCode)
	}
	return prepareLayout(ctx, tx, key, language, sections)
}

func prepareLayout(ctx context.Context, tx *sql.Tx, key, language string, sections []PresentationSection) (resolvedLayout, error) {
	layout := resolvedLayout{configured: true, sections: sections, fields: map[string]string{}, sources: map[string]presentationSource{}}
	if err := layout.readFields(ctx, tx, key); err != nil {
		return layout, err
	}
	var ids []string
	for _, s := range sections {
		for _, b := range s.Blocks {
			if b.SourceTypeID != "" {
				ids = append(ids, b.SourceTypeID)
			}
		}
	}
	if len(ids) == 0 {
		return layout, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT s.type_id,s.type_key,s.route_namespace,coalesce(nullif(t.display_names->>$2,''),t.display_name,'')
 FROM public.public_presentation_sources s JOIN public.public_content_types t ON t.key=s.type_key WHERE s.type_id=ANY($1::uuid[])`, ids, language)
	if err != nil {
		return layout, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var source presentationSource
		if err = rows.Scan(&id, &source.key, &source.namespace, &source.label); err != nil {
			return layout, err
		}
		layout.sources[id] = source
	}
	return layout, rows.Err()
}

func (layout resolvedLayout) card(item PublicItem) ComposedCard {
	out := ComposedCard{Item: CompositionItem(item), Configured: layout.configured, Sections: []CardSection{}}
	for _, section := range layout.sections {
		row := CardSection{Layout: section.Layout, Blocks: []DisplayBlock{}}
		for _, b := range section.Blocks {
			if block, ok := layout.displayBlock(b, item); ok {
				row.Blocks = append(row.Blocks, block)
			}
		}
		if len(row.Blocks) > 0 {
			out.Sections = append(out.Sections, row)
		}
	}
	return out
}

func composePage(ctx context.Context, tx *sql.Tx, item PublicItem, layout resolvedLayout, includeFeeds bool, session *identity.Session) (PublicComposition, error) {
	out := PublicComposition{Item: (*CompositionItem)(&item), Configured: layout.configured, Sections: []ComposedSection{}}
	for _, section := range layout.sections {
		row := ComposedSection{Layout: section.Layout, Blocks: []ComposedBlock{}}
		for _, b := range section.Blocks {
			block, show, err := layout.resolveBlock(ctx, tx, item, b, includeFeeds, session)
			if err != nil {
				return PublicComposition{}, err
			}
			if show {
				row.Blocks = append(row.Blocks, block)
			}
		}
		if len(row.Blocks) > 0 {
			out.Sections = append(out.Sections, row)
		}
	}
	return out, nil
}

func itemComposition(ctx context.Context, tx *sql.Tx, key, code, slug, view string) (PublicComposition, error) {
	res, err := resolvePublicItem(ctx, tx, key, code, slug, true)
	if err != nil {
		return PublicComposition{}, err
	}
	var variant string
	if view == detailView {
		err = tx.QueryRowContext(ctx, `SELECT variant FROM public.public_presentation_choices WHERE item_id=$1 AND language_code=$2`, res.Item.ItemID, code).Scan(&variant)
		if err != nil {
			return PublicComposition{}, databaseError(err)
		}
	}
	layout, err := publishedLayout(ctx, tx, key, code, view, variant)
	if err != nil {
		return PublicComposition{}, err
	}
	collection, err := collectionPage(ctx, tx, key, code)
	if err != nil {
		return PublicComposition{}, err
	}
	out, err := composePage(ctx, tx, res.Item, layout, true, nil)
	out.CollectionName = collection.DisplayName
	return out, err
}

func (r *PublicReader) Composition(ctx context.Context, key, language, slug, view string) (PublicComposition, error) {
	code, err := validatePublicInput(key, language)
	if err != nil {
		return PublicComposition{}, err
	}
	if len(slug) > 200 || !slugPattern.MatchString(slug) || view != detailView && view != cardView {
		return PublicComposition{}, problem(Validation, "invalid_parameters")
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return PublicComposition{}, err
	}
	defer func() { _ = tx.Rollback() }()
	out, err := itemComposition(ctx, tx, key, code, slug, view)
	if err != nil {
		return out, err
	}
	return out, databaseError(tx.Commit())
}

func (r *PublicReader) HomeComposition(ctx context.Context, language string) (PublicComposition, error) {
	code, err := normalizeLanguage(language)
	if err != nil {
		return PublicComposition{}, err
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return PublicComposition{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var key, slug string
	err = tx.QueryRowContext(ctx, `SELECT type_key,slug FROM public.public_home_material WHERE language_code=$1`, code).Scan(&key, &slug)
	if errors.Is(err, sql.ErrNoRows) {
		var enabled bool
		if err = tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.public_languages WHERE code=$1)`, code).Scan(&enabled); err != nil {
			return PublicComposition{}, databaseError(err)
		}
		if !enabled {
			return PublicComposition{}, problem(NotFound, contentNotFoundCode)
		}
		return PublicComposition{Sections: []ComposedSection{}}, databaseError(tx.Commit())
	}
	if err != nil {
		return PublicComposition{}, databaseError(err)
	}
	out, err := itemComposition(ctx, tx, key, code, slug, detailView)
	if err != nil {
		return out, err
	}
	return out, databaseError(tx.Commit())
}

func (r *PublicReader) ListCompositions(ctx context.Context, key, language string, page Page) (CompositionPage, error) {
	code, err := validatePublicInput(key, language)
	if err != nil {
		return CompositionPage{}, err
	}
	if page.Limit < 1 || page.Limit > 100 || page.Offset < 0 || page.Offset > 10000 || !page.Publication.Valid() {
		return CompositionPage{}, problem(Validation, invalidPageCode)
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return CompositionPage{}, err
	}
	defer func() { _ = tx.Rollback() }()
	out, err := composeList(ctx, tx, key, code, page)
	if err != nil {
		return out, err
	}
	return out, databaseError(tx.Commit())
}

func composeList(ctx context.Context, tx *sql.Tx, key, language string, page Page) (CompositionPage, error) {
	out, err := collectionPage(ctx, tx, key, language)
	if err != nil {
		return CompositionPage{}, err
	}
	if !out.PublicationDateEnabled && page.Publication != (publication.Window{}) {
		return CompositionPage{}, problem(Validation, "publication_date_unavailable")
	}
	items, err := listPublishedItems(ctx, tx, key, language, page, true)
	if err != nil {
		return CompositionPage{}, err
	}
	if len(items) > page.Limit {
		next := page.Offset + page.Limit
		if next <= 10000 {
			out.NextOffset = &next
		}
		items = items[:page.Limit]
	}
	frame, err := publishedLayout(ctx, tx, key, language, listView, "")
	if err != nil {
		return out, err
	}
	out.Configured = frame.configured
	out.Sections = frame.card(PublicItem{Language: language}).Sections
	if len(items) == 0 {
		return out, nil
	}
	if err := completeCompositionCards(ctx, tx, items, language); err != nil {
		return out, err
	}
	layout, err := publishedLayout(ctx, tx, key, language, cardView, "")
	if err != nil {
		return out, err
	}
	for _, item := range items {
		out.Items = append(out.Items, layout.card(item))
	}
	return out, nil
}

func collectionPage(ctx context.Context, tx *sql.Tx, key, language string) (CompositionPage, error) {
	out := CompositionPage{Items: []ComposedCard{}, Sections: []CardSection{}}
	err := tx.QueryRowContext(ctx, `SELECT coalesce(nullif(m.message_value,''),nullif(t.display_names->>$2,''),t.display_name),f.public_date_enabled
 FROM public.public_content_types t JOIN public.public_content_system_fields f ON f.key=t.key
 LEFT JOIN public.public_ui_messages m ON m.language_code=$2 AND m.message_key=t.route_namespace AND t.route_namespace=ANY($3::text[])
 WHERE t.key=$1 AND EXISTS(SELECT 1 FROM public.public_languages WHERE code=$2)`, key, language, []string{articlesNamespace, eventsNamespace}).Scan(&out.DisplayName, &out.PublicationDateEnabled)
	if errors.Is(err, sql.ErrNoRows) {
		return out, problem(NotFound, contentNotFoundCode)
	}
	return out, databaseError(err)
}

func (layout resolvedLayout) readFields(ctx context.Context, tx *sql.Tx, key string) error {
	rows, err := tx.QueryContext(ctx, `SELECT field_id,field_key FROM public.public_presentation_fields WHERE type_key=$1`, key)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, field string
		if err = rows.Scan(&id, &field); err != nil {
			return err
		}
		layout.fields[id] = field
	}
	return rows.Err()
}

func (layout resolvedLayout) resolveBlock(ctx context.Context, tx *sql.Tx, item PublicItem, b PresentationBlock, includeFeeds bool, session *identity.Session) (ComposedBlock, bool, error) {
	if b.Kind == feedBlock {
		if !includeFeeds || layout.omits(b, item) {
			return ComposedBlock{}, false, nil
		}
		block, err := layout.feed(ctx, tx, item, b, session)
		return block, true, err
	}
	display, shown := layout.displayBlock(b, item)
	return ComposedBlock{DisplayBlock: display}, shown, nil
}
