package adminhttp

import (
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
	"stepolonia/apps/api/internal/publication"
)

const (
	listDraftsOperation    = "contentListDrafts"
	draftPageSchemaName    = "ContentDraftPage"
	draftSummarySchemaName = "ContentDraftSummary"
	draftTitleQuery        = "q"
)

var listDraftsRoute = route{
	kind: fullKind, method: http.MethodGet, operationID: listDraftsOperation,
	summary: "List accessible content drafts", response: draftPageSchemaName,
	description: "Requires a full session, current content.items.read permission and a verified draft database login. Item, authorized title and publication time filters apply before pagination. Date filters match any current translation; sorting uses the latest matching translation. Without an explicit order drafts are sorted by item UUID. Lookup by item_id resolves an authorized summary with a readable title and cannot be combined with filters.",
}

func (h *handler) serveDraftList(w http.ResponseWriter, r *http.Request, target routeTarget, ip string) {
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		writeError(w, identity.ErrValidation)
		return
	}
	query, err := parseDraftListQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, err)
		return
	}
	req, _, err := requestSession(r, fullKind, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	if !attachRequestID(w, &req) {
		return
	}
	page, err := h.draftEditor.ListDraftsForType(r.Context(), req, target.typeKey, query)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, page)
}

func parseDraftListQuery(raw string) (identity.DraftListQuery, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return identity.DraftListQuery{}, identity.ErrValidation
	}
	var query identity.DraftListQuery
	if titles, ok := values[draftTitleQuery]; ok {
		if len(titles) != 1 || values.Has(itemIDField) {
			return query, identity.ErrValidation
		}
		query.Title = strings.TrimSpace(titles[0])
		if query.Title == "" || strings.ContainsRune(query.Title, 0) || !utf8.ValidString(query.Title) ||
			utf8.RuneCountInString(query.Title) > identity.MaxDraftTitleQueryChars {
			return query, identity.ErrValidation
		}
	}
	if ids, ok := values[itemIDField]; ok {
		if len(ids) != 1 || !roleUUID(ids[0]) {
			return query, identity.ErrValidation
		}
		query.ItemID = ids[0]
	}
	query.Publication, err = extractDraftPublicationWindow(values, query.ItemID != "")
	if err != nil {
		return query, identity.ErrValidation
	}
	values.Del(draftTitleQuery)
	values.Del(itemIDField)
	query.Limit, query.Offset, err = boundedPage(values.Encode(), identity.DefaultDraftPageLimit, identity.MaxDraftPageLimit, identity.MaxDraftPageOffset)
	return query, err
}

func extractDraftPublicationWindow(values url.Values, lookup bool) (publication.Window, error) {
	keys := []string{publication.FromQuery, publication.BeforeQuery, publication.SortQuery}
	for _, key := range keys {
		if entries, ok := values[key]; ok && (lookup || len(entries) != 1 || entries[0] == "") {
			return publication.Window{}, identity.ErrValidation
		}
	}
	result, err := publication.ParseWindow(values.Get(publication.FromQuery), values.Get(publication.BeforeQuery), values.Get(publication.SortQuery))
	for _, key := range keys {
		values.Del(key)
	}
	return result, err
}

func draftListSchemas() map[string]*huma.Schema {
	example := identity.DraftSummary{ItemID: exampleUUID, TypeID: exampleUUID, SchemaNo: 1, Version: 2,
		Titles: map[string]string{"pl": "Spacer po Ałmaty"}, PublishedLocales: []string{"pl"}}
	summary := closedObjectSchema("Identity, versions and available presentation for an authorized draft.", map[string]*huma.Schema{
		itemIDField: uuidSchema(exampleUUID), typeIDField: uuidSchema(exampleUUID),
		schemaNoField:     contentVersionSchema("Collection schema pinned to the draft.", "1"),
		draftVersionField: contentVersionSchema("Item version at the time the page was read.", "2"),
		"titles": {
			Type: huma.TypeObject, MaxProperties: intPointer(content.MaxDraftLocales),
			Description:          "Locale-keyed titles from the pinned draft schema available to the actor. Values are trimmed and shortened for the list. Omitted when no title is available.",
			AdditionalProperties: &huma.Schema{Type: huma.TypeString, MinLength: intPointer(1), MaxLength: intPointer(identity.MaxDraftSummaryTitleChars)},
		},
		"author_login": stringSchema("Private login of the account that created this draft, when known."),
		"published_locales": {
			Type: huma.TypeArray, MaxItems: intPointer(content.MaxDraftLocales), UniqueItems: true,
			Description: "Locales with a currently visible public translation, in locale-code order. Omitted when there is no public translation.",
			Items:       &huma.Schema{Type: huma.TypeString},
		},
		"published_translations": {
			Type: huma.TypeObject, MaxProperties: intPointer(content.MaxDraftLocales),
			Description: "Current published translations keyed by language. Only the private drafting API includes the publisher account.",
			AdditionalProperties: closedObjectSchema("Publication time and known publisher account of one visible translation.", map[string]*huma.Schema{
				"published_at":    {Type: huma.TypeString, Format: dateTimeFormat, Description: "Timestamp of the translation or its legacy snapshot."},
				"publisher_login": {Type: huma.TypeString, Description: "Installation account that published this translation. Omitted for older releases without publisher metadata."},
			}, []string{"published_at"}, nil),
		},
	}, []string{itemIDField, typeIDField, schemaNoField, draftVersionField}, example)
	page := privatePageSchema("Page of authorized draft summaries. next_offset is null when there is no following page within the supported range.",
		draftSummarySchemaName, identity.MaxDraftPageLimit, identity.MaxDraftPageOffset, identity.DraftPage{Items: []identity.DraftSummary{example}})
	return map[string]*huma.Schema{draftSummarySchemaName: summary, draftPageSchemaName: page}
}
