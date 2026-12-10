package adminintegration

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

func TestAdminRoleDirectoryActionsHTTPSIntegration(t *testing.T) {
	f := newAuthHTTPFixture(t)
	admin := authFull(t, f.state)
	account := lifecycleEnrolled(t, f.state, admin, "role-catalog-reader@example.test")
	var err error
	account.user, err = f.state.service.ActivateUser(context.Background(), authReq(admin), account.user.ID, account.user.Version)
	requireNoError(t, err)
	readerRole := createAssignedTestRole(t, f.state, "Policy reviewer", activeRoleFixtureState, account.user.ID)
	_, err = f.state.db.Exec(`INSERT INTO public.role_grants(id,role_id,operation) VALUES(gen_random_uuid(),$1,$2)`, readerRole, "roles.read")
	requireNoError(t, err)
	reader := lifecycleLoginFull(t, f.state, account)

	assertReaderActions(t, readDirectoryActions(t, f, reader))

	var target string
	requireNoError(t, f.state.db.QueryRow(`INSERT INTO public.roles(id,name,state) VALUES(gen_random_uuid(),'Draft policy','disabled') RETURNING id::text`).Scan(&target))
	_, err = f.state.db.Exec(`INSERT INTO public.role_grants(id,role_id,operation)
 SELECT gen_random_uuid(),$1,operation FROM unnest(ARRAY['roles.enable','roles.edit']) AS operation`, readerRole)
	requireNoError(t, err)
	actions := readDirectoryActions(t, f, reader)
	var protected string
	requireNoError(t, f.state.db.QueryRow(`SELECT id::text FROM public.roles WHERE name='Site Admin'`).Scan(&protected))
	if actions.Create || actions.PermissionTexts || len(actions.Roles[protected]) != 0 ||
		!reflect.DeepEqual(actions.Roles[target], []string{"edit", "enable"}) {
		t.Fatalf("unexpected actions for an empty policy or a protected policy: %v", actions)
	}

	_, err = f.state.db.Exec(`DELETE FROM public.role_grants WHERE role_id=$1 AND operation IN ('roles.enable','roles.edit')`, readerRole)
	requireNoError(t, err)
	assertReaderActions(t, readDirectoryActions(t, f, reader))
}

type directoryActionsResponse struct {
	Create          bool                `json:"create"`
	PermissionTexts bool                `json:"permission_texts"`
	Roles           map[string][]string `json:"roles"`
}

func readDirectoryActions(t *testing.T, f authHTTPFixture, actor identity.SessionTokens) directoryActionsResponse {
	t.Helper()
	page, _ := f.roleHTTP(t, http.MethodGet, rolesHTTPPath, "", actor, http.StatusOK)
	raw, err := json.Marshal(page["available_actions"])
	requireNoError(t, err)
	var actions directoryActionsResponse
	requireNoError(t, json.Unmarshal(raw, &actions))
	if actions.Roles == nil {
		t.Fatal("expected an action map, including for readers")
	}
	return actions
}

func assertReaderActions(t *testing.T, actions directoryActionsResponse) {
	t.Helper()
	if actions.Create || actions.PermissionTexts || len(actions.Roles) != 0 {
		t.Fatalf("reader received write actions: %v", actions)
	}
}
