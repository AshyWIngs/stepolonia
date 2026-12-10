package adminhttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	contentDraftPath   = adminContentPrefix + "{type_key}/{item_id}"
	readDraftOperation = "contentGetDraft"
	saveDraftOperation = "contentSaveDraft"
	schemaNoField      = "schema_no"
	schemaConflictCode = "schema_conflict"
	maxDraftBodyBytes  = 262144
)

// DraftEditor verifies current permissions before creating, projecting or editing a draft.
type DraftEditor interface {
	ChangeHomeAssignment(context.Context, identity.AuthRequest, string, bool, int64) (content.HomeAssignment, error)
	ReadPortalHome(context.Context, identity.AuthRequest) (content.PortalHomeSelection, error)
	ReadPortalHomeCandidates(context.Context, identity.AuthRequest, string, string, identity.DraftListQuery) (identity.PublishedCandidatePage, error)
	CreateDraftForType(context.Context, identity.AuthRequest, string, int64) (content.DraftState, error)
	ListDraftsForType(context.Context, identity.AuthRequest, string, identity.DraftListQuery) (identity.DraftPage, error)
	ListReadableCollections(context.Context, identity.AuthRequest, int, int) (identity.ReadableCollectionPage, error)
	ReadDraftMetadata(context.Context, identity.AuthRequest, string, string) (content.DraftMetadata, error)
	ReadDraftForType(context.Context, identity.AuthRequest, string, string) (content.DraftState, error)
	SaveDraftForType(context.Context, identity.AuthRequest, string, string, int64, content.DraftPatch) (content.DraftState, error)
	MarkSharedReadyForType(context.Context, identity.AuthRequest, string, string, int64, int64) (content.DraftState, error)
	MarkReadyForType(context.Context, identity.AuthRequest, string, string, string, int64, int64) (content.DraftState, error)
	PublishForType(context.Context, identity.AuthRequest, string, string, int64, int64, content.PublicationOptions) (content.DraftState, error)
	AdoptSchemaForType(context.Context, identity.AuthRequest, string, string, int64, int64) (content.DraftState, error)
	UnpublishForType(context.Context, identity.AuthRequest, string, string, int64, int64) (content.DraftState, error)
	RestorePublicationForType(context.Context, identity.AuthRequest, string, string, int64, int64) (content.DraftState, error)
	DiscardDraftForType(context.Context, identity.AuthRequest, string, string, int64) error
}

type saveDraftInput struct {
	PresentationVariant *string                       `json:"presentation_variant,omitempty"`
	AnonymousByLocale   map[string]bool               `json:"anonymous_by_locale,omitempty"`
	ExpectedVersion     int64                         `json:"expected_version,string"`
	SchemaNo            int64                         `json:"schema_no,string"`
	Shared              map[string]content.FieldValue `json:"shared,omitempty"`
	UnsetShared         []string                      `json:"unset_shared,omitempty"`
	Locales             map[string]draftLocalePatch   `json:"locales,omitempty"`
	RelationLists       []content.RelationList        `json:"relation_lists,omitempty"`
	RelationChanges     []content.RelationChange      `json:"relation_changes,omitempty"`
}

type draftLocalePatch struct {
	Values map[string]content.FieldValue `json:"values,omitempty"`
	Unset  []string                      `json:"unset,omitempty"`
}

var saveDraftRoute = route{
	kind: fullKind, method: http.MethodPatch, operationID: saveDraftOperation,
	summary: "Save content draft changes", response: contentDraftSchema,
	description: "Available only when the installation configures and verifies its separate draft database login. Requires a full session and CSRF. Checks the item's actual collection, scope, each touched field and the expected versions in one transaction. Single relations require read access to newly selected targets. Replacing an ordered selection also requires title access on every existing and submitted target. Changes and their audit commit together.",
}

var readDraftRoute = route{
	kind: fullKind, method: http.MethodGet, operationID: readDraftOperation,
	summary: "Read the current content draft", response: readableDraftSchema,
	description: "Available only with a verified draft database login. A full session and current read permissions on the item's actual collection and scope are required. The response contains only actor-readable fields and relations. Send no query or request body. The request returns 503 if the draft exceeds the locale read limit or the read deadline.",
}

var (
	collectionDraftRoutes = []route{createDraftRoute, listDraftsRoute}
	itemDraftRoutes       = []route{saveDraftRoute, readDraftRoute}
)

func contentDraftTarget(path string) (routeTarget, bool) {
	rest, ok := strings.CutPrefix(path, adminContentPrefix)
	if !ok {
		return routeTarget{}, false
	}
	typeKey, itemID, ok := strings.Cut(rest, "/")
	if !ok || typeKey == "" || itemID == "" || strings.Contains(itemID, "/") {
		return routeTarget{}, false
	}
	return routeTarget{path: contentDraftPath, id: itemID, typeKey: typeKey}, true
}

func (h *handler) serveDraft(w http.ResponseWriter, r *http.Request, rt route, target routeTarget, ip string) {
	if rt.operationID == readDraftOperation {
		h.serveDraftRead(w, r, target, ip)
		return
	}
	h.serveDraftSave(w, r, rt, target, ip)
}

func draftReadRequest(w http.ResponseWriter, r *http.Request, ip string) (identity.AuthRequest, bool) {
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		writeError(w, identity.ErrValidation)
		return identity.AuthRequest{}, false
	}
	return requestWithID(w, r, fullKind, ip)
}

func (h *handler) serveDraftRead(w http.ResponseWriter, r *http.Request, target routeTarget, ip string) {
	req, ok := draftReadRequest(w, r, ip)
	if !ok {
		return
	}
	state, err := h.draftEditor.ReadDraftForType(r.Context(), req, target.typeKey, target.id)
	if err != nil {
		writeDraftError(w, err)
		return
	}
	respond(w, draftResponse(state))
}

func (h *handler) serveDraftSave(w http.ResponseWriter, r *http.Request, rt route, target routeTarget, ip string) {
	req, ok := replacementRequest(w, r, rt, ip)
	if !ok {
		return
	}
	input, code, status := readDraftInput(w, r)
	if code != "" {
		problem(w, status, code)
		return
	}
	state, err := h.draftEditor.SaveDraftForType(r.Context(), req, target.typeKey, target.id, input.ExpectedVersion, input.patch())
	if err != nil {
		writeDraftError(w, err)
		return
	}
	respond(w, draftResponse(state))
}

func (input saveDraftInput) patch() content.DraftPatch {
	locales := make(map[string]content.ValuePatch, len(input.Locales))
	for locale, patch := range input.Locales {
		locales[locale] = content.ValuePatch{Values: patch.Values, Unset: patch.Unset}
	}
	return content.DraftPatch{PresentationVariant: input.PresentationVariant, AnonymousByLocale: input.AnonymousByLocale, SchemaNo: input.SchemaNo, Shared: input.Shared, UnsetShared: input.UnsetShared, Locales: locales, RelationChanges: input.RelationChanges, RelationLists: input.RelationLists}
}

func readDraftInput(w http.ResponseWriter, r *http.Request) (saveDraftInput, string, int) {
	var input saveDraftInput
	raw, code, status := readJSONBody(w, r, maxDraftBodyBytes)
	if code != "" {
		return input, code, status
	}
	if !validDraftInput(raw, &input) {
		return input, validationCode, http.StatusBadRequest
	}
	return input, "", 0
}

func validDraftInput(raw []byte, input *saveDraftInput) bool {
	value, ok := decodeUniqueJSON(raw)
	if !ok || !utf8.Valid(raw) {
		return false
	}
	object, ok := value.(map[string]any)
	if !ok || !canonicalDraftVersions(object) || !exactDraftProperties(value, draftRequestContract) {
		return false
	}
	var result huma.ValidateResult
	huma.Validate(nil, draftRequestContract, huma.NewPathBuffer(nil, 0), huma.ModeWriteToServer, value, &result)
	return len(result.Errors) == 0 && json.Unmarshal(raw, input) == nil
}

// Huma accepts case variants of fixed properties. Select exact property names
// here so they cannot merge when the transport decodes into a Go struct.
func exactDraftProperties(value any, schema *huma.Schema) bool {
	if list, ok := value.([]any); ok {
		return exactDraftArray(list, schema)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return true
	}
	if schema.Type != huma.TypeObject {
		return false
	}
	for key, child := range object {
		property := schema.Properties[key]
		if property == nil {
			property, ok = schema.AdditionalProperties.(*huma.Schema)
			if !ok {
				return false
			}
		}
		if !exactDraftProperties(child, property) {
			return false
		}
	}
	return true
}

func exactDraftArray(list []any, schema *huma.Schema) bool {
	if schema.Type != huma.TypeArray || schema.Items == nil {
		return false
	}
	for _, item := range list {
		if !exactDraftProperties(item, schema.Items) {
			return false
		}
	}
	return true
}

func canonicalDraftVersions(object map[string]any) bool {
	for _, key := range []string{expectedVersionField, schemaNoField} {
		text, ok := object[key].(string)
		if !ok || !isContentVersion(text) {
			return false
		}
	}
	return true
}

func writeDraftError(w http.ResponseWriter, err error) {
	var domain *content.Error
	if !errors.As(err, &domain) {
		writeError(w, err)
		return
	}
	switch domain.Kind {
	case content.Validation:
		problem(w, http.StatusBadRequest, validationCode)
	case content.Conflict:
		switch domain.Code {
		case schemaConflictCode, relationUnavailableCode, localeUnavailableCode:
			problem(w, http.StatusConflict, domain.Code)
		default:
			problem(w, http.StatusConflict, versionConflictCode)
		}
	case content.NotFound:
		writeError(w, identity.ErrNotFound)
	case content.Forbidden:
		writeError(w, identity.ErrPermissionDenied)
	default:
		writeError(w, identity.ErrSecurityUnavailable)
	}
}
