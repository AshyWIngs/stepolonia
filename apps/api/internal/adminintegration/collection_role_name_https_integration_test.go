package adminintegration

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestAdminGeneratedCollectionRoleNamesHTTPSIntegration(t *testing.T) {
	f := newCollectionRegistryFixture(t)
	create := f.requests(t)
	for _, body := range []string{
		strings.Replace(eventCreateBody, `"route_namespace"`, `"display_names":{"pl":"Kronika"},"route_namespace"`, 1),
		`{"route_namespace":"collection-kroniki","type_key":"kroniki","display_name":"Kronika","display_names":{"pl":"Kronika"},"initial_access":true,"fields":[` + eventBaseFields + `]}`,
	} {
		create(http.MethodPost, managedCollectionsPath, body, http.StatusCreated)
	}
	roleID := fixturePublicationRole(t, f.state.db, "Role directory reader")
	reader := fixturePublicationAccount(t, f.state, f.admin, "role-label-reader@example.test", roleID)
	_, err := f.state.db.Exec(`INSERT INTO public.role_grants(id,role_id,operation) VALUES(gen_random_uuid(),$1,'roles.read')`, roleID)
	requireNoError(t, err)
	read := func(path string) string {
		return sendDraftRequest(t, f.server, http.MethodGet, reader.Token, draftHTTPRequest{path: path, status: http.StatusOK})
	}
	type directoryRole struct {
		ID          string `json:"id"`
		Bound       bool   `json:"collection_bound"`
		Collection  string `json:"generated_collection_role"`
		Collections map[string]struct {
			Key   string            `json:"type_key"`
			Names map[string]string `json:"display_names"`
		} `json:"collections"`
	}
	var directory struct {
		Items []directoryRole `json:"items"`
	}
	requireNoError(t, json.Unmarshal([]byte(read(rolesHTTPPath)), &directory))
	seen := make(map[string]string)
	for _, item := range directory.Items {
		if item.Collection == "" {
			continue
		}
		entry := item.Collections[item.Collection]
		if !item.Bound || entry.Names["pl"] != "Kronika" || len(item.Collections) != 1 {
			t.Fatal("generated role label must use the collection already present in its grants")
		}
		seen[entry.Key] = item.ID
		var detail directoryRole
		requireNoError(t, json.Unmarshal([]byte(read(rolesHTTPPath+"/"+item.ID)), &detail))
		if !detail.Bound || detail.Collection != item.Collection {
			t.Fatal("role detail uses a different collection from the directory")
		}
	}
	if seen["event"] == "" || seen["kroniki"] == "" || seen["event"] == seen["kroniki"] || len(seen) != 2 {
		t.Fatalf("expected two distinct collection roles, got %v", seen)
	}

	_, err = f.state.db.Exec(`DELETE FROM public.grant_fields WHERE grant_id IN (
 SELECT id FROM public.role_grants WHERE role_id=$1)`, seen["event"])
	requireNoError(t, err)
	_, err = f.state.db.Exec(`DELETE FROM public.role_grants WHERE role_id=$1`, seen["event"])
	requireNoError(t, err)
	raw := read(rolesHTTPPath + "/" + seen["event"])
	var boundWithoutGrants directoryRole
	requireNoError(t, json.Unmarshal([]byte(raw), &boundWithoutGrants))
	if !boundWithoutGrants.Bound || boundWithoutGrants.Collection != "" || len(boundWithoutGrants.Collections) != 0 {
		t.Fatal("role detail revealed a collection absent from the role's policy")
	}
}
