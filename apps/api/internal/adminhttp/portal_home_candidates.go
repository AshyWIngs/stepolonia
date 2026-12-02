package adminhttp

import (
	"net/http"
	"net/url"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/identity"
	"stepolonia/apps/api/internal/publication"
)

const (
	portalHomeCandidatesPath      = portalHomePath + "/candidates"
	portalHomeCandidatesOperation = "contentListPortalHomeCandidates"
	portalHomeCandidateSchema     = "PortalHomeCandidate"
	portalHomeCandidatesSchema    = "PortalHomeCandidatePage"
	portalHomeSectionQuery        = "section"
	portalHomeLanguageQuery       = "language"
	portalHomeArticlesSection     = "articles"
	portalHomeEventsSection       = "events"
)

var portalHomeCandidatesRoute = route{
	kind: fullKind, method: http.MethodGet, operationID: portalHomeCandidatesOperation,
	summary: "Find published homepage candidates", response: portalHomeCandidatesSchema,
	description: "Requires a verified draft database login, a full session and current read grants for the designated homepage and all fields in the requested section. Titles and slugs come from currently published translations in the requested content language. Target title grants and assignments are checked before literal title matching and pagination. An unavailable item is omitted. The q and item_id filters are mutually exclusive.",
}

func (h *handler) servePortalHomeCandidates(w http.ResponseWriter, r *http.Request, ip string) {
	req, ok := draftReadRequest(w, r, ip)
	if !ok {
		return
	}
	section, locale, query, err := parsePortalHomeCandidatesQuery(r.URL.RawQuery)
	if err != nil {
		writeError(w, err)
		return
	}
	page, err := h.draftEditor.ReadPortalHomeCandidates(r.Context(), req, section, locale, query)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, page)
}

func parsePortalHomeCandidatesQuery(raw string) (section, locale string, query identity.DraftListQuery, err error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return "", "", query, identity.ErrValidation
	}
	sections, languages := values[portalHomeSectionQuery], values[portalHomeLanguageQuery]
	if len(sections) != 1 || len(languages) != 1 || languages[0] == "" || values.Has(pageLimitParameter) {
		return "", "", query, identity.ErrValidation
	}
	section, locale = sections[0], languages[0]
	if section != portalHomeArticlesSection && section != portalHomeEventsSection {
		return "", "", query, identity.ErrValidation
	}
	values.Del(portalHomeSectionQuery)
	values.Del(portalHomeLanguageQuery)
	query, err = parseDraftListQuery(values.Encode())
	if err == nil && query.Publication != (publication.Window{}) {
		err = identity.ErrValidation
	}
	return section, locale, query, err
}

func portalHomeCandidateParameters() []*huma.Param {
	return []*huma.Param{
		{Name: portalHomeSectionQuery, In: openAPIQueryParameter, Required: true,
			Description: "Homepage section for which to select a material.",
			Schema:      &huma.Schema{Type: huma.TypeString, Enum: []any{portalHomeArticlesSection, portalHomeEventsSection}, Examples: []any{portalHomeArticlesSection}}},
		{Name: portalHomeLanguageQuery, In: openAPIQueryParameter, Required: true,
			Description: "BCP 47 content language. The server normalizes the code and uses only this translation.",
			Schema:      &huma.Schema{Type: huma.TypeString, MinLength: intPointer(1), MaxLength: intPointer(64), Examples: []any{"pl"}}},
		{Name: draftTitleQuery, In: openAPIQueryParameter,
			Description: "Case-insensitive literal substring of the displayed title. Cannot be combined with item_id.",
			Schema:      &huma.Schema{Type: huma.TypeString, MinLength: intPointer(1), MaxLength: intPointer(identity.MaxDraftTitleQueryChars)}},
		{Name: itemIDField, In: openAPIQueryParameter, Description: "Find a visible candidate by UUID. Cannot be combined with q.", Schema: uuidSchema(exampleUUID)},
		{Name: pageOffsetParameter, In: openAPIQueryParameter, Description: "Single unsigned decimal offset. Use next_offset for the following page.",
			Schema: &huma.Schema{Type: huma.TypeInteger, Minimum: floatPointer(0), Maximum: floatPointer(float64(identity.MaxDraftPageOffset)), Default: 0, Examples: []any{0}}},
	}
}

func addPortalHomeCandidateSchemas(schemas map[string]*huma.Schema) {
	example := identity.PublishedCandidate{ItemID: exampleUUID, Title: "Spacer po Ałmaty", Slug: "spacer-po-almaty"}
	schemas[portalHomeCandidateSchema] = responseDTOSchema("A currently published translation visible in the actor's candidate list.", example)
	schemas[portalHomeCandidatesSchema] = privatePageSchema("Page of up to twenty authorized candidates in ascending item UUID order. next_offset is null when no following page is available.",
		portalHomeCandidateSchema, identity.DefaultDraftPageLimit, identity.MaxDraftPageOffset,
		identity.PublishedCandidatePage{Items: []identity.PublishedCandidate{example}})
}
