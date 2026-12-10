package adminhttp

import (
	"net/http"
	"slices"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const portalHomeTestPath = "/api/v1/admin/portal-home"

func TestPortalHomeRequiresFullSession(t *testing.T) {
	editor := &fakeDraftEditor{state: content.DraftState{ItemID: exampleUUID}}
	server := newDraftTLSServer(t, editor)
	for _, kind := range []string{"", preauthKind} {
		result := lifecycleResponse(t, server, lifecycleGET(t, server, portalHomeTestPath, kind), http.StatusUnauthorized)
		if result["code"] != authenticationCode || editor.calls != 0 {
			t.Fatalf("invalid session reached the editor: %v", result)
		}
	}
	foreign := lifecycleGET(t, server, portalHomeTestPath, fullKind)
	foreign.Header.Set(originHeader, "https://other.example.test")
	result := lifecycleResponse(t, server, foreign, http.StatusForbidden)
	if result["code"] != originCode || editor.calls != 0 {
		t.Fatalf("foreign origin reached the editor: %v", result)
	}
	result = lifecycleResponse(t, server, lifecycleGET(t, server, portalHomeTestPath, fullKind), http.StatusOK)
	if len(result) != 2 || result[itemIDField] != exampleUUID || result["collection_key"] != draftTestTypeKey ||
		editor.calls != 1 || editor.req.Token != testToken || editor.req.CSRF != "" {
		t.Fatalf("unexpected homepage response or session handling: %v", result)
	}
}

func TestPortalHomeTransportRejectsInputAndPreservesErrors(t *testing.T) {
	editor := &fakeDraftEditor{err: identity.ErrNotFound}
	server := newDraftTLSServer(t, editor)
	req := lifecycleGET(t, server, portalHomeTestPath+"?item_id="+exampleUUID, fullKind)
	result := lifecycleResponse(t, server, req, http.StatusBadRequest)
	if result["code"] != validationCode || editor.calls != 0 {
		t.Fatalf("caller-supplied item reached the editor: %v", result)
	}
	req = roleRequest(t, server, http.MethodPatch, portalHomeTestPath, "{}", fullKind)
	result = lifecycleResponse(t, server, req, http.StatusMethodNotAllowed)
	if result["code"] != methodNotAllowedCode || editor.calls != 0 {
		t.Fatalf("write reached the editor: %v", result)
	}
	result = lifecycleResponse(t, server, lifecycleGET(t, server, portalHomeTestPath, fullKind), http.StatusNotFound)
	if result["code"] != notFoundCode || editor.calls != 1 {
		t.Fatalf("unexpected missing-item response: %v", result)
	}
}

func TestPortalHomePrivateContract(t *testing.T) {
	spec := OpenAPI()
	operation := spec.Paths[portalHomeTestPath].Get
	if operation.OperationID != "contentGetPortalHome" || len(operation.Security) != 1 || len(operation.Security[0]) != 1 {
		t.Fatal("missing private homepage read contract")
	}
	if _, ok := operation.Security[0]["__Host-sp_session"]; !ok {
		t.Fatal("homepage read requires a full session")
	}
	if len(operation.Parameters) != 1 || operation.Parameters[0].Name != originHeader || operation.RequestBody != nil {
		t.Fatal("homepage read does not take caller-supplied item or write parameters")
	}
	schema := spec.Components.Schemas.SchemaFromRef(operation.Responses["200"].Content[jsonMediaType].Schema.Ref)
	if len(schema.Required) != 2 || !slices.Contains(schema.Required, itemIDField) || !slices.Contains(schema.Required, "collection_key") ||
		len(schema.Properties) != 2 {
		t.Fatal("homepage read must return the item UUID and collection key")
	}
	privateSchemaRejects(t, spec.Components.Schemas, schema, map[string]any{itemIDField: "invalid", "collection_key": draftTestTypeKey})
}
