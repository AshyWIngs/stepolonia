package adminintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"stepolonia/apps/api/internal/content"
)

const materialHomePath = "/api/v1/admin/portal-home"

func setMaterialHome(t *testing.T, f settingsHTTPFixture, id string, assigned bool, version string, status int) content.HomeAssignment {
	t.Helper()
	var receipt content.HomeAssignment
	body := fmt.Sprintf(`{"item_id":%q,"assigned":%t,"expected_version":%q}`, id, assigned, version)
	raw := f.request(t, f.manager, http.MethodPut, materialHomePath, body, status)
	if status == http.StatusOK {
		requireNoError(t, json.Unmarshal([]byte(raw), &receipt))
	}
	return receipt
}

func TestAdminMaterialHomeAssignmentHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	enablePolishContentLocale(t, f.owner)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	first := publishHomeBrowserEvent(t, f, "Poranek", "poranek")
	second := publishHomeBrowserEvent(t, f, "Wieczór", "wieczor")
	expireSessionStepUp(t, f.owner, f.manager.Token)
	if got := setMaterialHome(t, f, first, true, "1", http.StatusOK); !got.Assigned || got.Version != 2 {
		t.Fatal("unexpected first assignment", got)
	}
	setMaterialHome(t, f, second, true, "1", http.StatusConflict)
	var meta content.DraftMetadata
	raw := f.request(t, f.manager, http.MethodGet, draftHTTPPrefix+"event/"+second+"/schema", "", http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(raw), &meta))
	if meta.HomeAssignment == nil || meta.HomeAssignment.PreviousTitles["pl"] != "Poranek" || meta.HomeAssignment.Titles["pl"] != "Wieczór" {
		t.Fatal("the previous authorized title must be visible before replacing the homepage", meta.HomeAssignment)
	}
	if got := setMaterialHome(t, f, second, true, "2", http.StatusOK); !got.Assigned || got.Version != 3 {
		t.Fatal("unexpected replacement", got)
	}
	setMaterialHome(t, f, first, false, "3", http.StatusConflict)
	if got := setMaterialHome(t, f, second, false, "3", http.StatusOK); got.Assigned || got.Version != 4 {
		t.Fatal("unexpected clear", got)
	}
	setMaterialHome(t, f, first, true, "1", http.StatusConflict)
	f.request(t, f.manager, http.MethodGet, materialHomePath, "", http.StatusNotFound)
	var audit int
	requireNoError(t, f.owner.QueryRow(`SELECT count(*) FROM public.security_audit WHERE result='success' AND details ? 'home_assigned' AND target_id=ANY($1::uuid[])`, []string{first, second}).Scan(&audit))
	if audit != 3 {
		t.Fatalf("expected exactly three committed changes, got %d", audit)
	}
}

func TestAdminMaterialHomeAssignmentScopeHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	enablePolishContentLocale(t, f.owner)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	first := publishHomeBrowserEvent(t, f, "Spotkanie", "spotkanie")
	draft := createHomeSourceFixture(t, f, publicationEventType, "", "")
	setMaterialHome(t, f, draft, true, "1", http.StatusBadRequest)
	body := fmt.Sprintf(`{"item_id":%q,"assigned":true,"expected_version":"1"}`, first)
	noCSRF := f.manager
	noCSRF.CSRF = ""
	f.request(t, noCSRF, http.MethodPut, materialHomePath, body, http.StatusForbidden)
	f.request(t, f.withoutGrant, http.MethodPut, materialHomePath, body, http.StatusForbidden)
	_, err := f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope)
 SELECT gen_random_uuid(),r.role_id,'settings.manage','installation' FROM public.user_roles r JOIN public.users u ON u.id=r.user_id WHERE u.login_key=$1`, settingsObserverLogin)
	requireNoError(t, err)
	f.request(t, f.withoutGrant, http.MethodPut, materialHomePath, body, http.StatusNotFound)
}
