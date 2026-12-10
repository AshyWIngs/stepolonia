package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
)

// HomeLayout binds registered homepage slots to fields and collection keys.
// Field keys are stable within the collection of the selected material.
type HomeLayout struct {
	Intro        HomeIntroFields     `json:"intro"`
	OrderField   string              `json:"order_field"`
	SectionOrder HomeSectionOrder    `json:"section_order,omitempty" enum:"events_first,articles_first"`
	Sections     []HomeSectionSource `json:"sections" nullable:"false" minItems:"2" maxItems:"2"`
}

type HomeIntroFields struct {
	Title            string `json:"title"`
	Body             string `json:"body"`
	Eyebrow          string `json:"eyebrow"`
	Lead             string `json:"lead"`
	Cover            string `json:"cover"`
	Date             string `json:"date,omitempty"`
	PrimaryLabel     string `json:"primary_label"`
	PrimarySection   string `json:"primary_section"`
	SecondaryLabel   string `json:"secondary_label"`
	SecondarySection string `json:"secondary_section"`
}

type HomeSectionSource struct {
	Slot         string   `json:"slot" enum:"articles,events"`
	Collection   string   `json:"collection"`
	LimitField   string   `json:"limit_field"`
	DefaultLimit int      `json:"default_limit" minimum:"1" maximum:"12"`
	ModeField    string   `json:"mode_field"`
	Pins         []string `json:"pins" nullable:"false" maxItems:"3"`
}

// ApplyDirectHomeSettings removes legacy material controls when the editor
// explicitly changes their settings-owned values.
func (layout HomeLayout) ApplyDirectHomeSettings(previous HomeLayout) HomeLayout {
	if layout.SectionOrder != "" {
		layout.OrderField = ""
	}
	layout.Sections = slices.Clone(layout.Sections)
	for index := range layout.Sections {
		section := &layout.Sections[index]
		if slices.ContainsFunc(previous.Sections, func(old HomeSectionSource) bool {
			return old.Slot == section.Slot && old.DefaultLimit != section.DefaultLimit
		}) {
			section.LimitField = ""
		}
	}
	return layout
}

// ReadHomeLayoutJSON returns the published layout, including installation defaults.
func ReadHomeLayoutJSON(ctx context.Context, tx *sql.Tx) (json.RawMessage, error) {
	var raw json.RawMessage
	err := tx.QueryRowContext(ctx, `SELECT bindings FROM public.public_home_layout`).Scan(&raw)
	return raw, err
}

// ReadInheritedHomeLimits returns the limits still supplied by the assigned
// material, keyed by section and language. Missing values use the settings limit.
func ReadInheritedHomeLimits(ctx context.Context, tx *sql.Tx) (map[string]map[string]int, error) {
	limits := map[string]map[string]int{}
	rows, err := tx.QueryContext(ctx, `SELECT section.slot, inherited.language_code, inherited.card_limit
 FROM public.public_home_layout layout
 CROSS JOIN LATERAL jsonb_to_recordset(layout.bindings->'sections') AS section(slot text,collection text)
 JOIN public.public_content_types t ON t.key=section.collection
 JOIN public.public_home_section_limits inherited ON inherited.route_namespace=t.route_namespace
 WHERE inherited.card_limit IS NOT NULL`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var slot, lang string
		var limit int
		if err := rows.Scan(&slot, &lang, &limit); err != nil {
			return nil, err
		}
		if limits[slot] == nil {
			limits[slot] = map[string]int{}
		}
		limits[slot][lang] = limit
	}
	return limits, rows.Err()
}

func readHomeLayout(ctx context.Context, tx *sql.Tx) (HomeLayout, error) {
	raw, err := ReadHomeLayoutJSON(ctx, tx)
	if err != nil {
		return HomeLayout{}, err
	}
	var layout HomeLayout
	err = json.Unmarshal(raw, &layout)
	return layout, err
}

type HomeLayoutOptions struct {
	Fields              []HomeLayoutField      `json:"fields" nullable:"false"`
	Collections         []HomeLayoutCollection `json:"collections" nullable:"false"`
	MaterialCollections []HomeLayoutCollection `json:"material_collections" nullable:"false"`
}

type HomeLayoutField struct {
	Key           string          `json:"key"`
	Kind          string          `json:"kind"`
	TargetTypeID  string          `json:"target_type_id,omitempty"`
	Required      bool            `json:"required"`
	Config        json.RawMessage `json:"config"`
	DisplayLabels json.RawMessage `json:"display_labels"`
}

type HomeLayoutCollection struct {
	ID           string            `json:"id" format:"uuid"`
	Key          string            `json:"key"`
	DisplayName  string            `json:"display_name"`
	DisplayNames map[string]string `json:"display_names"`
	Disabled     bool              `json:"disabled,omitempty"`
}

// ReadHomeLayoutOptions returns the chosen material collection's fields and the
// separate collection choices for homepage materials and section feeds.
func ReadHomeLayoutOptions(ctx context.Context, tx *sql.Tx, collectionKey, assignedKey string) (HomeLayoutOptions, error) {
	fields, err := ReadHomeLayoutFields(ctx, tx, collectionKey)
	options := HomeLayoutOptions{Fields: fields, Collections: []HomeLayoutCollection{}, MaterialCollections: []HomeLayoutCollection{}}
	if err != nil {
		return options, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT t.id,t.key,t.display_name,t.display_names,NOT t.enabled,
 (t.enabled OR t.key IN (
  SELECT source.collection FROM public.public_home_layout layout
  CROSS JOIN LATERAL jsonb_to_recordset(layout.bindings->'sections') AS source(collection text)
 )) AS feed_source,
 (t.key=$1 OR t.enabled AND 2=(
  SELECT count(DISTINCT d.kind) FROM public.content_field_definitions d
  JOIN public.content_fields f ON f.type_id=d.type_id AND f.field_id=d.field_id
  WHERE d.type_id=t.id AND d.schema_no=t.current_schema_no AND d.scope='localized'
    AND d.visibility='public' AND NOT f.public_hidden AND d.kind IN ('string','markdown')
 )) AS material_source
 FROM public.content_types t ORDER BY t.key`, assignedKey)
	if err != nil {
		return options, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var collection HomeLayoutCollection
		var names json.RawMessage
		var feedSource, materialSource bool
		if err := rows.Scan(&collection.ID, &collection.Key, &collection.DisplayName, &names, &collection.Disabled, &feedSource, &materialSource); err != nil {
			return options, err
		}
		if err := json.Unmarshal(names, &collection.DisplayNames); err != nil {
			return options, err
		}
		if feedSource {
			options.Collections = append(options.Collections, collection)
		}
		if materialSource {
			options.MaterialCollections = append(options.MaterialCollections, collection)
		}
	}
	return options, rows.Err()
}

func ReadHomeLayoutFields(ctx context.Context, tx *sql.Tx, collectionKey string) ([]HomeLayoutField, error) {
	fields := []HomeLayoutField{}
	var typeID string
	err := tx.QueryRowContext(ctx, `SELECT id FROM public.content_types WHERE key=$1`, collectionKey).Scan(&typeID)
	if err == sql.ErrNoRows {
		return fields, nil
	}
	if err != nil {
		return nil, err
	}
	schema, err := loadSchema(ctx, tx, typeID, 0)
	if err != nil {
		return nil, err
	}
	for _, field := range schema.Fields {
		if field.Scope == scopeLocalized && field.Visibility == visibilityPublic && !field.PublicHidden {
			fields = append(fields, HomeLayoutField{field.Key, field.Kind, field.TargetTypeID, field.Required, field.Config, field.DisplayLabels})
		}
	}
	return fields, nil
}

// ValidHomeLayout checks submitted bindings against the current schema and source
// catalog in the settings write transaction. A published snapshot can still omit
// newly added fields until the homepage draft adopts its schema and is published.
func (options HomeLayoutOptions) ValidHomeLayout(layout, previous HomeLayout, hasMaterial bool) bool {
	if !validDirectHomeSectionOrder(layout.SectionOrder) {
		return false
	}
	fields := make(map[string]HomeLayoutField, len(options.Fields))
	for _, field := range options.Fields {
		fields[field.Key] = field
	}
	intro := layout.Intro
	order := fields[layout.OrderField]
	for _, binding := range []struct{ key, kind string }{
		{intro.Eyebrow, kindString}, {intro.Lead, kindString}, {intro.Cover, kindMarkdown}, {intro.Date, kindDatetime},
		{intro.PrimaryLabel, kindString}, {intro.SecondaryLabel, kindString},
	} {
		if binding.key != "" && fields[binding.key].Kind != binding.kind {
			return false
		}
	}
	if hasMaterial && (fields[intro.Title].Kind != kindString || fields[intro.Body].Kind != kindMarkdown) ||
		!matchesHomeLink(intro.PrimaryLabel, intro.PrimarySection, fields) || !matchesHomeLink(intro.SecondaryLabel, intro.SecondarySection, fields) ||
		layout.OrderField != "" && (order.Required || !homeFieldHasCodes(order, string(HomeArticlesFirst), string(HomeEventsFirst))) {
		return false
	}
	return options.validHomeSources(layout.Sections, previous.Sections, fields)
}

func validDirectHomeSectionOrder(order HomeSectionOrder) bool {
	switch order {
	case "", HomeEventsFirst, HomeArticlesFirst:
		return true
	default:
		return false
	}
}

// EditableHomeLayout clears optional baseline bindings that have no compatible
// field in the installation's current homepage schema.
func (options HomeLayoutOptions) EditableHomeLayout(layout HomeLayout) HomeLayout {
	fields := make(map[string]HomeLayoutField, len(options.Fields))
	for _, field := range options.Fields {
		fields[field.Key] = field
	}
	bindings := &layout.Intro
	if fields[bindings.Title].Kind != kindString && fields[titleFieldKey].Kind == kindString {
		bindings.Title = titleFieldKey
	}
	if fields[bindings.Body].Kind != kindMarkdown && fields["body"].Kind == kindMarkdown {
		bindings.Body = "body"
	}
	for _, entry := range []struct {
		key  *string
		kind string
	}{
		{&bindings.Eyebrow, kindString}, {&bindings.Lead, kindString}, {&bindings.Cover, kindMarkdown}, {&bindings.Date, kindDatetime},
		{&bindings.PrimaryLabel, kindString}, {&bindings.SecondaryLabel, kindString},
	} {
		if fields[*entry.key].Kind != entry.kind {
			*entry.key = ""
		}
	}
	if !matchesHomeLink(bindings.PrimaryLabel, bindings.PrimarySection, fields) {
		bindings.PrimaryLabel, bindings.PrimarySection = "", ""
	}
	if !matchesHomeLink(bindings.SecondaryLabel, bindings.SecondarySection, fields) {
		bindings.SecondaryLabel, bindings.SecondarySection = "", ""
	}
	order := fields[layout.OrderField]
	if order.Required || !homeFieldHasCodes(order, string(HomeArticlesFirst), string(HomeEventsFirst)) {
		layout.OrderField = ""
	}
	options.normalizeHomeSources(layout.Sections, fields)
	return layout
}

func (options HomeLayoutOptions) normalizeHomeSources(sections []HomeSectionSource, fields map[string]HomeLayoutField) {
	for index := range sections {
		section := &sections[index]
		if limit := fields[section.LimitField]; limit.Kind != kindInteger || limit.Required {
			section.LimitField = ""
		}
		source := slices.IndexFunc(options.Collections, func(collection HomeLayoutCollection) bool { return collection.Key == section.Collection })
		if source < 0 {
			section.Collection = ""
		}
		if source < 0 || !validHomePins(*section, options.Collections[source].ID, fields) {
			section.ModeField, section.Pins = "", []string{}
		}
	}
}

func matchesHomeLink(label, section string, fields map[string]HomeLayoutField) bool {
	return label == "" && section == "" || (label != "" && homeFieldHasCodes(fields[section], articlesNamespace, eventsNamespace))
}

func homeFieldHasCodes(field HomeLayoutField, codes ...string) bool {
	if field.Kind != kindEnum {
		return false
	}
	config, err := configFor(Definition{Kind: field.Kind, Config: field.Config})
	return err == nil && len(config.Codes) == len(codes) && !slices.ContainsFunc(codes, func(code string) bool { return !slices.Contains(config.Codes, code) })
}

func (options HomeLayoutOptions) validHomeSources(sources, previous []HomeSectionSource, fields map[string]HomeLayoutField) bool {
	if len(sources) != 2 || sources[0].Slot != articlesNamespace || sources[1].Slot != eventsNamespace ||
		sources[0].Collection != "" && sources[0].Collection == sources[1].Collection ||
		sources[0].ModeField != "" && sources[0].ModeField == sources[1].ModeField {
		return false
	}
	for _, source := range sources {
		if !options.validHomeSource(source, previous, fields) {
			return false
		}
	}
	return true
}

func (options HomeLayoutOptions) validHomeSource(source HomeSectionSource, previous []HomeSectionSource, fields map[string]HomeLayoutField) bool {
	limit := fields[source.LimitField]
	if source.DefaultLimit < 1 || source.DefaultLimit > maxHomeCardCount ||
		source.LimitField != "" && (limit.Kind != kindInteger || limit.Required) {
		return false
	}
	if source.Collection == "" {
		return source.ModeField == "" && source.Pins != nil && len(source.Pins) == 0
	}
	index := slices.IndexFunc(options.Collections, func(collection HomeLayoutCollection) bool { return source.Collection == collection.Key })
	if index < 0 || options.Collections[index].Disabled && !slices.ContainsFunc(previous, func(published HomeSectionSource) bool {
		return source.Slot == published.Slot && source.Collection == published.Collection
	}) {
		return false
	}
	return validHomePins(source, options.Collections[index].ID, fields)
}

func validHomePins(source HomeSectionSource, target string, fields map[string]HomeLayoutField) bool {
	if len(source.Pins) == 0 {
		return source.Pins != nil && source.ModeField == ""
	}
	mode := fields[source.ModeField]
	if len(source.Pins) != homeCurationLimit || mode.Required || !homeFieldHasCodes(mode, homeCurationLatest, homeCurationManual) {
		return false
	}
	seen := map[string]bool{}
	for _, key := range source.Pins {
		field := fields[key]
		if field.Kind != kindRelation || field.Required || field.TargetTypeID != target || seen[key] {
			return false
		}
		seen[key] = true
	}
	return true
}
