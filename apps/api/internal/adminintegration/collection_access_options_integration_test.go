package adminintegration

import (
	"encoding/json"
	"net/http"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

func TestAdminCollectionDelegationOptionsIntegration(t *testing.T) {
	f := newCollectionRegistryFixture(t)
	var created collectionNamesReceipt
	requireNoError(t, json.Unmarshal([]byte(f.requests(t)(http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)), &created))
	role := fixturePublicationRole(t, f.state.db, "Kalendarz redakcji")
	manager := fixturePublicationAccount(t, f.state, f.admin, "calendar-manager@example.test", role)
	_, err := f.state.db.Exec(`INSERT INTO public.role_grants(id,role_id,operation) SELECT gen_random_uuid(),$1,op
 FROM unnest(ARRAY['content_types.manage','content_types.initialize_access','roles.edit']) AS op`, role)
	requireNoError(t, err)
	_, err = f.state.db.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,delegate_operations,target_scope,object_ceiling)
 VALUES(gen_random_uuid(),$1,'content.permissions.delegate','installation', ARRAY['content.items.read'],'installation','assigned')`, role)
	requireNoError(t, err)
	grantPublicationFields(t, f.state.db, role, created.ID, bootstrapOpRead, bootstrapAny)
	const change = `{"expected_schema_no":"1","initialize_new_field_access":true,"add":[{"key":"town","kind":"string","scope":"localized","visibility":"public","required":false}]}`
	post := func(path, body string, status int) {
		t.Helper()
		sendDraftRequest(t, f.server, http.MethodPost, manager.Token, draftHTTPRequest{path: path, csrf: manager.CSRF, body: body, status: status})
	}

	// Existing typed grants alone cannot be extended without a role to receive the new policy.
	assertDelegationOptions(t, f, manager, false, false)
	post(eventCollectionPath+"/fields", change, http.StatusForbidden)
	_, err = f.state.db.Exec(`INSERT INTO public.role_grants(id,role_id,operation) SELECT gen_random_uuid(),$1,op
 FROM unnest(ARRAY['roles.create','roles.assign','roles.enable']) AS op`, role)
	requireNoError(t, err)

	// The assigned-only ceiling permits adding a field to the Event policy, but cannot initialize a new collection.
	assertDelegationOptions(t, f, manager, false, true)
	const create = `{"route_namespace":"collection-kroniki","type_key":"kroniki","display_name":"Kroniki","initial_access":true,"fields":[` + eventBaseFields + `]}`
	post(managedCollectionsPath, create, http.StatusForbidden)
	_, err = f.state.db.Exec(`UPDATE public.role_grants SET target_scope='type',type_id=$2 WHERE role_id=$1 AND operation='content.permissions.delegate'`, role, created.ID)
	requireNoError(t, err)
	assertDelegationOptions(t, f, manager, false, false)
	post(eventCollectionPath+"/fields", change, http.StatusForbidden)
	_, err = f.state.db.Exec(`UPDATE public.role_grants SET target_scope='installation',type_id=NULL WHERE role_id=$1 AND operation='content.permissions.delegate'`, role)
	requireNoError(t, err)
	post(eventCollectionPath+"/fields", change, http.StatusOK)
	_, err = f.state.db.Exec(`DELETE FROM public.role_grants WHERE role_id=$1 AND operation='roles.create'`, role)
	requireNoError(t, err)
	assertDelegationOptions(t, f, manager, false, true)
	_, err = f.state.db.Exec(`UPDATE public.roles SET state='disabled' WHERE self_access_type_id=$1
 AND self_access_user_id=(SELECT id FROM public.users WHERE login_key='calendar-manager@example.test')`, created.ID)
	requireNoError(t, err)
	assertDelegationOptions(t, f, manager, false, false)

	verifyBoundRoleCapacityOptions(t, f)
}

func verifyBoundRoleCapacityOptions(t *testing.T, f collectionRegistryFixture) {
	t.Helper()
	assertDelegationOptions(t, f, authReq(f.admin), true, true)
	_, err := f.state.db.Exec(`WITH extra AS (INSERT INTO public.roles(id,name,state)
 SELECT gen_random_uuid(),'Library desk '||n,'active'
 FROM generate_series(1,16-(SELECT count(*) FROM public.user_roles WHERE user_id=$1)::int) AS n RETURNING id)
 INSERT INTO public.user_roles(user_id,role_id) SELECT $1,id FROM extra`, f.state.user)
	requireNoError(t, err)
	assertDelegationOptions(t, f, authReq(f.admin), false, true)
	_, err = f.state.db.Exec(`DELETE FROM public.user_roles m USING public.roles r
 WHERE r.id=m.role_id AND r.name LIKE 'Library desk %' AND m.user_id=$1`, f.state.user)
	requireNoError(t, err)
	assertDelegationOptions(t, f, authReq(f.admin), true, true)
	_, err = f.state.db.Exec(`INSERT INTO public.roles(id,name) SELECT gen_random_uuid(),'Reference desk '||n
 FROM generate_series(1,32-(SELECT count(*) FROM public.roles)::int) AS n`)
	requireNoError(t, err)
	assertDelegationOptions(t, f, authReq(f.admin), false, true)
}

func assertDelegationOptions(t *testing.T, f collectionRegistryFixture, actor identity.AuthRequest, initial, extendEvent bool) {
	t.Helper()
	response := sendDraftRequest(t, f.server, http.MethodGet, actor.Token, draftHTTPRequest{path: managedCollectionsPath + "/renderers", status: http.StatusOK})
	var catalog struct {
		Initialize  *bool `json:"can_initialize_access"`
		Collections []struct {
			Key    string `json:"type_key"`
			Extend *bool  `json:"can_extend_field_access"`
		} `json:"collections"`
	}
	requireNoError(t, json.Unmarshal([]byte(response), &catalog))
	if catalog.Initialize == nil || *catalog.Initialize != initial {
		t.Fatalf("initial collection access: got %s, want %v", response, initial)
	}
	found := map[string]bool{}
	for _, collection := range catalog.Collections {
		if collection.Extend == nil {
			t.Fatalf("missing field-access capability for %s", collection.Key)
		}
		found[collection.Key] = *collection.Extend
	}
	event, exists := found["event"]
	if !exists || event != extendEvent {
		t.Fatalf("event field access: got %v, want %v", found, extendEvent)
	}
	article, exists := found["article"]
	if !exists || actor.Token != f.admin.Token && article {
		t.Fatal("field access was not scoped to the manager's Event collection")
	}
}
