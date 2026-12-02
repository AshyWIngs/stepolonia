package adminhttp

import (
	"net/http"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

const candidateTestRequest = "/api/v1/admin/portal-home/candidates?section=articles&language=pl"

func TestPortalHomeCandidateQuery(t *testing.T) {
	for _, raw := range []string{
		"", "section=articles", "section=unknown&language=pl", "section=articles&language=",
		"section=articles&language=pl&section=events", "section=articles&language=pl&language=en",
		"section=articles&language=pl&q=%zz", "section=articles&language=pl&q=%00",
		"section=articles&language=pl&q=%20", "section=articles&language=pl&item_id=secret",
		"section=articles&language=pl&q=A&item_id=" + exampleUUID,
		"section=articles&language=pl&limit=20", "section=articles&language=pl&offset=10001",
		"section=articles&language=pl&offset=1&offset=2", "section=articles&language=pl&unexpected=1",
	} {
		if _, _, _, err := parsePortalHomeCandidatesQuery(raw); err == nil {
			t.Errorf("accepted invalid candidate query %q", raw)
		}
	}
	section, locale, query, err := parsePortalHomeCandidatesQuery("section=events&language=pl&q=+100%25+&offset=20")
	if err != nil || section != "events" || locale != "pl" || query.Title != "100%" || query.Offset != 20 || query.Limit != identity.DefaultDraftPageLimit {
		t.Fatalf("unexpected candidate query: %s %s %+v %v", section, locale, query, err)
	}
}

func TestPortalHomeCandidatesRequireFullSameOriginSession(t *testing.T) {
	editor := &fakeDraftEditor{}
	server := newDraftTLSServer(t, editor)
	anonymous := lifecycleGET(t, server, candidateTestRequest, preauthKind)
	lifecycleResponse(t, server, anonymous, http.StatusUnauthorized)
	foreign := lifecycleGET(t, server, candidateTestRequest, fullKind)
	foreign.Header.Set(originHeader, "https://other.example.test")
	lifecycleResponse(t, server, foreign, http.StatusForbidden)
	if editor.calls != 0 {
		t.Fatal("a request outside the security boundary reached the editor")
	}
	response := lifecycleResponse(t, server, lifecycleGET(t, server, candidateTestRequest, fullKind), http.StatusOK)
	if editor.calls != 1 || editor.req.Token != testToken || len(response) != 2 ||
		editor.target.typeKey != "articles" || editor.target.id != "pl" || response["next_offset"] != nil {
		t.Fatalf("unexpected candidate response: %v", response)
	}
}

func TestPortalHomeCandidatePrivateContract(t *testing.T) {
	spec := OpenAPI()
	operation := spec.Paths["/api/v1/admin/portal-home/candidates"].Get
	if operation.OperationID != "contentListPortalHomeCandidates" || len(operation.Security) != 1 || operation.RequestBody != nil {
		t.Fatal("missing private homepage candidate read contract")
	}
	if _, ok := operation.Security[0]["__Host-sp_session"]; !ok {
		t.Fatal("homepage candidate read requires a full session")
	}
	required := map[string]bool{}
	for _, parameter := range operation.Parameters {
		if parameter.In == openAPIQueryParameter && parameter.Required {
			required[parameter.Name] = true
		}
	}
	if len(required) != 2 || !required["section"] || !required["language"] {
		t.Fatalf("unexpected required query fields %v", required)
	}
}
