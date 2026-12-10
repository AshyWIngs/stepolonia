package adminhttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	readySharedOperation        = "contentMarkSharedReady"
	readyLocaleOperation        = "contentMarkReady"
	publishOperation            = "contentPublish"
	adoptSchemaOperation        = "contentAdoptDraftSchema"
	unpublishOperation          = "contentUnpublish"
	restorePublicationOperation = "contentRestorePublication"
	discardDraftOperation       = "contentDiscardDraft"
	readySharedPath             = contentDraftPath + "/ready-shared"
	readyLocalePath             = contentDraftPath + "/ready"
	publishPath                 = contentDraftPath + "/publish"
	adoptSchemaPath             = contentDraftPath + "/adopt-schema"
	unpublishPath               = contentDraftPath + "/unpublish"
	restorePublicationPath      = contentDraftPath + "/restore-publication"
	discardDraftPath            = contentDraftPath + "/discard"
	publishedDraftSchema        = "PublishedContentDraft"
	candidateLocaleField        = "locale"
	invalidImageReferenceCode   = "invalid_image_reference"
	intendedLocalesField        = "intended_locales"
	allocateSlugField           = "allocate_slug"
	anonymousByLocaleField      = "anonymous_by_locale"
)

var draftCandidateRoutes = map[string]route{
	readySharedPath:        candidateRoute(readySharedOperation, "Mark the shared draft ready", "Validates shared values and relations and approves the current shared sequence."),
	readyLocalePath:        candidateRoute(readyLocaleOperation, "Mark a draft locale ready", "Approves the current locale, shared and schema versions and the enabled language generation."),
	publishPath:            publishDraftRoute(),
	adoptSchemaPath:        candidateRoute(adoptSchemaOperation, "Adopt the current collection schema", "Requires update access to all target-schema fields. Preserves retained values and relations, removes retired draft values and relations, and resets readiness."),
	unpublishPath:          candidateRoute(unpublishOperation, "Remove a published content item", "Requires content.items.unpublish on the item. Clears public visibility and readiness. Preserves immutable history and route reservations. Accepts the current draft's pinned schema even when a newer schema exists."),
	restorePublicationPath: restorePublicationRoute(),
	discardDraftPath: {kind: fullKind, method: http.MethodPost, operationID: discardDraftOperation,
		summary:     "Discard a never-published draft",
		description: "Requires a verified draft database login, a full session, CSRF and content.items.discard_draft scoped to the item. Checks the expected item version, publication history and incoming dependencies under the shared security mutex. Removes draft values and attachments, preserving the item identity. The command and its audit commit together."},
}

func restorePublicationRoute() route {
	rt := candidateRoute(restorePublicationOperation, "Restore the last published version", "Requires content.items.publish on the item and its sealed publication fields. Restores the last sealed revision and its translations still valid for the enabled language generations. Leaves draft values and readiness unchanged.")
	rt.response = publishedDraftSchema
	return rt
}

func publishDraftRoute() route {
	rt := candidateRoute(publishOperation, "Publish ready draft locales", "Publishes a sealed snapshot of the intended ready locales and retains eligible previously published locales. Incompatible retained locales must be approved again and included in the request. An inline image must belong to the item, Markdown field and language referring to it. With allocate_slug enabled, the draft slug is the base and collisions receive a numbered suffix.")
	rt.response = publishedDraftSchema
	return rt
}

func candidateRoute(operation, summary, detail string) route {
	return route{kind: fullKind, method: http.MethodPost, operationID: operation, summary: summary, response: contentDraftSchema,
		description: "Requires a verified draft database login, a full session and CSRF. Rechecks the collection, item scope, required field permissions and expected versions under the shared security mutex. " + detail + " The result and its audit commit together."}
}

func draftCandidateTarget(path string) (routeTarget, route, bool) {
	slash := strings.LastIndexByte(path, '/')
	if slash < 0 {
		return routeTarget{}, route{}, false
	}
	base, ok := contentDraftTarget(path[:slash])
	if !ok {
		return routeTarget{}, route{}, false
	}
	base.path += path[slash:]
	rt, ok := draftCandidateRoutes[base.path]
	return base, rt, ok
}

type draftCandidateInput struct {
	ExpectedVersion   int64           `json:"expected_version,string"`
	SchemaNo          int64           `json:"schema_no,string"`
	Locale            string          `json:"locale,omitempty"`
	IntendedLocales   []string        `json:"intended_locales,omitempty"`
	AllocateSlug      bool            `json:"allocate_slug,omitempty"`
	AnonymousByLocale map[string]bool `json:"anonymous_by_locale,omitempty"`
}

func (h *handler) serveDraftCandidate(w http.ResponseWriter, r *http.Request, rt route, target routeTarget, ip string) {
	req, ok := replacementRequest(w, r, rt, ip)
	if !ok {
		return
	}
	raw, code, status := readJSONBody(w, r, maxCredentialBodyBytes)
	if code != "" {
		problem(w, status, code)
		return
	}
	input, ok := parseDraftCandidateInput(raw, rt.operationID)
	if !ok {
		writeError(w, identity.ErrValidation)
		return
	}
	if rt.operationID == discardDraftOperation {
		err := h.draftEditor.DiscardDraftForType(r.Context(), req, target.typeKey, target.id, input.ExpectedVersion)
		if err != nil {
			writeDraftCandidateError(w, rt.operationID, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	state, err := h.runDraftCandidate(r.Context(), req, rt.operationID, target, input)
	if err != nil {
		writeDraftCandidateError(w, rt.operationID, err)
		return
	}
	respond(w, draftResponse(state))
}

func (h *handler) runDraftCandidate(ctx context.Context, req identity.AuthRequest, operation string, target routeTarget, input draftCandidateInput) (content.DraftState, error) {
	switch operation {
	case readySharedOperation:
		return h.draftEditor.MarkSharedReadyForType(ctx, req, target.typeKey, target.id, input.ExpectedVersion, input.SchemaNo)
	case readyLocaleOperation:
		return h.draftEditor.MarkReadyForType(ctx, req, target.typeKey, target.id, input.Locale, input.ExpectedVersion, input.SchemaNo)
	case publishOperation:
		options := content.PublicationOptions{Locales: input.IntendedLocales, AllocateSlug: input.AllocateSlug, AnonymousByLocale: input.AnonymousByLocale}
		return h.draftEditor.PublishForType(ctx, req, target.typeKey, target.id, input.ExpectedVersion, input.SchemaNo, options)
	case adoptSchemaOperation:
		return h.draftEditor.AdoptSchemaForType(ctx, req, target.typeKey, target.id, input.ExpectedVersion, input.SchemaNo)
	case unpublishOperation:
		return h.draftEditor.UnpublishForType(ctx, req, target.typeKey, target.id, input.ExpectedVersion, input.SchemaNo)
	case restorePublicationOperation:
		return h.draftEditor.RestorePublicationForType(ctx, req, target.typeKey, target.id, input.ExpectedVersion, input.SchemaNo)
	default:
		return content.DraftState{}, identity.ErrNotFound
	}
}

func parseDraftCandidateInput(raw []byte, operation string) (draftCandidateInput, bool) {
	var input draftCandidateInput
	value, ok := decodeUniqueJSON(raw)
	if !ok || !utf8.Valid(raw) {
		return input, false
	}
	schema := draftCandidateContracts[operation]
	object, ok := value.(map[string]any)
	if !ok || schema == nil || !exactDraftProperties(value, schema) {
		return input, false
	}
	if operation == discardDraftOperation {
		expected, _ := object[expectedVersionField].(string)
		if !isContentVersion(expected) {
			return input, false
		}
	} else if !canonicalDraftVersions(object) {
		return input, false
	}
	var result huma.ValidateResult
	huma.Validate(nil, schema, huma.NewPathBuffer(nil, 0), huma.ModeWriteToServer, value, &result)
	ok = len(result.Errors) == 0 && json.Unmarshal(raw, &input) == nil
	return input, ok
}

const (
	notReadyCode                     = "not_ready"
	relationUnavailableCode          = "relation_unavailable"
	localeUnavailableCode            = "locale_unavailable"
	routeConflictCode                = "route_conflict"
	translationAnonymityConflictCode = "translation_anonymity_conflict"
)

var draftCandidateConflicts = map[string][]string{
	readySharedOperation:        {schemaConflictCode, versionConflictCode, relationUnavailableCode},
	readyLocaleOperation:        {schemaConflictCode, versionConflictCode, localeUnavailableCode, relationUnavailableCode},
	publishOperation:            {schemaConflictCode, versionConflictCode, notReadyCode, localeUnavailableCode, routeConflictCode, relationUnavailableCode, translationAnonymityConflictCode},
	adoptSchemaOperation:        {schemaConflictCode, versionConflictCode},
	unpublishOperation:          {schemaConflictCode, versionConflictCode},
	restorePublicationOperation: {schemaConflictCode, versionConflictCode, relationUnavailableCode, translationAnonymityConflictCode, content.PublicationRestoreUnavailableCode},
	discardDraftOperation:       {versionConflictCode, content.DraftHasPublicationCode, content.DraftInUseCode},
}

func writeDraftCandidateError(w http.ResponseWriter, operation string, err error) {
	var domain *content.Error
	if errors.As(err, &domain) && operation == publishOperation && domain.Code == invalidImageReferenceCode {
		problem(w, http.StatusBadRequest, invalidImageReferenceCode)
		return
	}
	if domain != nil && domain.Kind == content.Conflict && slices.Contains(draftCandidateConflicts[operation], domain.Code) {
		problem(w, http.StatusConflict, domain.Code)
		return
	}
	writeDraftError(w, err)
}
