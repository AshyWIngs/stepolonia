package adminintegration

import (
	"encoding/json"
	"net/http"
	"testing"
)

func TestAdminGeneratedCollectionRoleNamesHTTPSIntegration(t *testing.T) {
	f := newCollectionRegistryFixture(t)
	create := f.requests(t)
	for _, body := range []string{
		`{"route_namespace":"events","display_names":{"pl":"Kronika"},"initial_access":true,"fields":[` + eventBaseFields + ` ]}`,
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
	seen := verifyGeneratedRoleNames(t, read)
	verifyBoundRoleWithoutGrants(t, f, read, seen["event"])
}

type generatedDirectoryRole struct {
	ID          string `json:"id"`
	Bound       bool   `json:"collection_bound"`
	Collection  string `json:"generated_collection_role"`
	Collections map[string]struct {
		Key   string            `json:"type_key"`
		Names map[string]string `json:"display_names"`
	} `json:"collections"`
}

func verifyGeneratedRoleNames(t *testing.T, read func(string) string) map[string]string {
	t.Helper()
	var directory struct {
		Items []generatedDirectoryRole `json:"items"`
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
		var detail generatedDirectoryRole
		requireNoError(t, json.Unmarshal([]byte(read(rolesHTTPPath+"/"+item.ID)), &detail))
		if !detail.Bound || detail.Collection != item.Collection {
			t.Fatal("role detail uses a different collection from the directory")
		}
	}
	if seen["event"] == "" || seen["kroniki"] == "" || seen["event"] == seen["kroniki"] || len(seen) != 2 {
		t.Fatalf("expected two distinct collection roles, got %v", seen)
	}

	return seen
}

func verifyBoundRoleWithoutGrants(t *testing.T, f collectionRegistryFixture, read func(string) string, roleID string) {
	t.Helper()

	_, err := f.state.db.Exec(`DELETE FROM public.grant_fields WHERE grant_id IN (
 SELECT id FROM public.role_grants WHERE role_id=$1)`, roleID)
	requireNoError(t, err)
	result, err := f.state.db.Exec(`DELETE FROM public.role_grants WHERE role_id=$1 AND type_id IS NOT NULL`, roleID)
	requireNoError(t, err)
	deleted, err := result.RowsAffected()
	requireNoError(t, err)
	if deleted == 0 {
		t.Fatal("fixture had no collection grants to remove")
	}
	raw := read(rolesHTTPPath + "/" + roleID)
	var boundWithoutGrants generatedDirectoryRole
	requireNoError(t, json.Unmarshal([]byte(raw), &boundWithoutGrants))
	if !boundWithoutGrants.Bound || boundWithoutGrants.Collection != "" || len(boundWithoutGrants.Collections) != 0 {
		t.Fatal("role detail revealed a collection absent from the role's policy")
	}
}
