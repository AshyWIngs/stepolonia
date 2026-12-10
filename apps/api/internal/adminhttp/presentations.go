package adminhttp

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	collectionPresentationName   = "CollectionPresentation"
	presentationVariantField     = "presentation_variant"
	presentationsPath            = registryCollectionPath + "/presentations"
	readPresentationsOperation   = "registryReadPresentations"
	savePresentationOperation    = "registrySavePresentation"
	publishPresentationOperation = "registryPublishPresentation"
	previewPresentationOperation = "registryPreviewPresentation"
)

var presentationRoutes = map[string]route{
	"presentations":         {kind: fullKind, method: http.MethodGet, operationID: readPresentationsOperation, response: "PresentationCatalog", summary: "Read collection presentation drafts", description: "Requires a full session and content_types.manage. Returns shared and language-specific layout revisions without material values."},
	"presentations/save":    {kind: fullKind, method: http.MethodPost, operationID: savePresentationOperation, response: collectionPresentationName, summary: "Save a collection presentation draft", description: "Validates block sources and saves an immutable draft at its expected version under the installation write lock. Requires content_types.manage and CSRF."},
	"presentations/publish": {kind: fullKind, method: http.MethodPost, operationID: publishPresentationOperation, response: collectionPresentationName, summary: "Publish a collection presentation", description: "Promotes the current layout draft. Requires content_types.manage and CSRF. Layouts affecting the assigned homepage additionally require settings.manage."},
	"presentations/preview": {kind: fullKind, method: http.MethodPost, operationID: previewPresentationOperation, response: "PresentationPreview", summary: "Preview a layout for an authorized draft", description: "Resolves a collection layout against the caller's readable draft fields in the requested language. Omit item_id for a structure-only preview."},
}

type presentationEditor interface {
	ReadPresentations(context.Context, identity.AuthRequest, string) (content.PresentationCatalog, error)
	ChangePresentation(context.Context, identity.AuthRequest, string, content.PresentationChange, bool) (content.Presentation, error)
	PreviewPresentation(context.Context, identity.AuthRequest, string, content.PresentationPreview) (content.DraftComposition, error)
}

type presentationPublish struct {
	RestoreVersion string `json:"restore_version,omitempty" pattern:"^[1-9][0-9]{0,18}$"`
	Inherit        bool   `json:"inherit,omitempty"`
	content.PresentationScope
	ExpectedVersion string `json:"expected_version" pattern:"^[1-9][0-9]{0,18}$"`
}

func presentationCommandSchema(operation string) *huma.Schema {
	scope := content.PresentationScope{View: "detail"}
	var example any
	switch operation {
	case savePresentationOperation:
		example = content.PresentationChange{PresentationScope: scope, ExpectedVersion: "0", Sections: []content.PresentationSection{}}
	case publishPresentationOperation:
		example = presentationPublish{PresentationScope: scope, ExpectedVersion: "1"}
	case previewPresentationOperation:
		scope.Language = "en"
		example = content.PresentationPreview{PresentationScope: scope, Sections: []content.PresentationSection{}}
	default:
		return nil
	}
	s := inlineObjectSchema(example)
	if operation == savePresentationOperation {
		delete(s.Properties, "restore_version")
		delete(s.Properties, "inherit")
	}
	if operation == previewPresentationOperation {
		s.Properties["language"].MinLength = new(1)
	}
	s.Examples = []any{example}
	s.Description = "Collection presentation command. An empty variant is the standard view. An empty language scope inherits across translations."
	s.PrecomputeMessages()
	return s
}

func (h *handler) servePresentations(w http.ResponseWriter, r *http.Request, rt route, target routeTarget, ip string) {
	service, ok := h.draftEditor.(presentationEditor)
	if !ok {
		writeError(w, identity.ErrSecurityUnavailable)
		return
	}
	if r.Method == http.MethodGet {
		readPresentationCatalog(w, r, target.typeKey, ip, service)
		return
	}
	req, ok := replacementRequest(w, r, rt, ip)
	if !ok {
		return
	}
	raw, code, status := readJSONBody(w, r, maxDraftBodyBytes)
	if code != "" {
		problem(w, status, code)
		return
	}
	schema := registryWriteContracts[rt.operationID]
	if rt.operationID == previewPresentationOperation {
		var in content.PresentationPreview
		if !decodeClosedCommand(raw, schema, &in) {
			writeError(w, identity.ErrValidation)
			return
		}
		out, err := service.PreviewPresentation(r.Context(), req, target.typeKey, in)
		if err != nil {
			writeRegistryError(w, err)
			return
		}
		respond(w, out)
		return
	}
	var in content.PresentationChange
	if !decodeClosedCommand(raw, schema, &in) {
		writeError(w, identity.ErrValidation)
		return
	}
	out, err := service.ChangePresentation(r.Context(), req, target.typeKey, in, rt.operationID == publishPresentationOperation)
	if err != nil {
		writeRegistryError(w, err)
		return
	}
	respond(w, out)
}

func readPresentationCatalog(w http.ResponseWriter, r *http.Request, key, ip string, service presentationEditor) {
	req, ok := draftReadRequest(w, r, ip)
	if !ok {
		return
	}
	out, err := service.ReadPresentations(r.Context(), req, key)
	if err != nil {
		writeRegistryError(w, err)
		return
	}
	respond(w, out)
}
