package adminintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
)

func TestAdminCollectionPresentationAccessHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	createGenericHomeCollection(t, f)
	const title = "Otwarcie sezonu"
	const introduction = "Informacje o sezonie."
	item := publishGenericHomeMaterial(t, f, title, "otwarcie")
	base := managedCollectionsPath + "/" + genericHomeKey + "/presentations"
	var typeID, titleID, introID, privateID, observerRole string
	requireNoError(t, f.owner.QueryRow(`SELECT t.id, title.field_id, intro.field_id, note.field_id FROM public.content_types t
 JOIN public.content_fields title ON title.type_id=t.id AND title.key='title'
 JOIN public.content_fields intro ON intro.type_id=t.id AND intro.key='introduction'
 JOIN public.content_fields note ON note.type_id=t.id AND note.key='internal_note' WHERE t.key=$1`, genericHomeKey).Scan(&typeID, &titleID, &introID, &privateID))
	requireNoError(t, f.owner.QueryRow(`SELECT id FROM public.roles WHERE name='Support observer'`).Scan(&observerRole))
	sections := func(field string) string {
		return fmt.Sprintf(`[{"id":"body","layout":"flow","blocks":[{"id":"title","kind":"heading","field_id":%q},{"id":"note","kind":"field","field_id":%q},{"id":"selection","kind":"feed","limit":2,"source_type_id":%q}]}]`, titleID, field, typeID)
	}
	save := func(field string) string {
		return `{"view":"detail","variant":"","language":"","expected_version":"0","sections":` + sections(field) + "}"
	}
	publish := `{"view":"detail","variant":"","language":"","expected_version":"1"}`
	itemPreview := fmt.Sprintf(`{"view":"detail","variant":"","language":"pl","item_id":%q}`, item)
	proposed := fmt.Sprintf(`{"view":"detail","variant":"","language":"pl","item_id":%q,"sections":%s}`, item, sections(introID))
	noCSRF := f.manager
	noCSRF.CSRF = ""
	f.request(t, noCSRF, http.MethodPost, base+"/save", save(introID), http.StatusForbidden)
	f.request(t, f.withoutGrant, http.MethodPost, base+"/save", save(introID), http.StatusForbidden)
	f.request(t, f.manager, http.MethodPost, base+"/save", save(privateID), http.StatusBadRequest)
	f.request(t, f.manager, http.MethodPost, base+"/save", save(introID), http.StatusOK)
	f.request(t, f.withoutGrant, http.MethodPost, base+"/publish", publish, http.StatusForbidden)
	f.request(t, f.manager, http.MethodPost, base+"/publish", publish, http.StatusOK)
	grant := grantPublicationFields(t, f.owner, observerRole, typeID, bootstrapOpRead, bootstrapAny)
	_, err := f.owner.Exec(`DELETE FROM public.grant_fields WHERE grant_id=$1 AND field_id<>$2`, grant, titleID)
	requireNoError(t, err)

	f.request(t, f.withoutGrant, http.MethodPost, base+"/preview", proposed, http.StatusForbidden)
	assign := fmt.Sprintf(`{"item_id":%q,"assigned":true,"expected_version":"1"}`, item)
	f.request(t, f.withoutGrant, http.MethodPut, "/api/v1/admin/portal-home", assign, http.StatusForbidden)
	preview := f.request(t, f.withoutGrant, http.MethodPost, base+"/preview", itemPreview, http.StatusOK)
	var limited content.PublicComposition
	requireNoError(t, json.Unmarshal([]byte(preview), &limited))
	if limited.Item == nil || !strings.Contains(preview, title) || strings.Contains(preview, introduction) || strings.Contains(preview, "internal_note") {
		t.Fatal("the reader preview must expose the granted title and withhold other fields")
	}

	cards := limited.Sections[0].Blocks[len(limited.Sections[0].Blocks)-1].Cards
	if len(cards) != 1 || cards[0].Item.Slug != "" || cards[0].Item.CanonicalURL != "" || len(cards[0].Item.Translations) != 0 {
		t.Fatal("a title-only preview must not disclose publication routes")
	}
	canonical := "/api/v1/composition/" + genericHomeKey + "/otwarcie?language=pl"
	public := readSettingsPublication[json.RawMessage](t, f.server, canonical)
	if !strings.Contains(string(public), introduction) {
		t.Fatal("the published page must include its public introduction")
	}
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath+"/"+genericHomeKey+"/field-visibility", fieldVisibilityPayload(1, genericHomeBody, true), http.StatusOK)
	public = readSettingsPublication[json.RawMessage](t, f.server, canonical)
	preview = f.request(t, f.manager, http.MethodPost, base+"/preview", itemPreview, http.StatusOK)
	for _, rendered := range []string{string(public), preview} {
		if strings.Contains(rendered, introduction) || !strings.Contains(rendered, title) {
			t.Fatal("hiding the introduction must remove it from existing presentations and preserve the title")
		}
	}
}

func TestAdminCollectionPresentationHomeAccessHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	createGenericHomeCollection(t, f)
	item := publishGenericHomeMaterial(t, f, "Zimowy sezon", "zima")
	_, err := f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope)
 SELECT gen_random_uuid(),r.role_id,'content_types.manage','installation' FROM public.user_roles r
 JOIN public.users u ON u.id=r.user_id WHERE u.login_key=$1`, settingsObserverLogin)
	requireNoError(t, err)
	base := managedCollectionsPath + "/" + genericHomeKey + "/presentations"
	save := func(version, caption string) {
		t.Helper()
		body := fmt.Sprintf(`{"view":"detail","variant":"","language":"pl","expected_version":%q,"sections":[{"id":"intro","layout":"flow","blocks":[{"id":"caption","kind":"heading","captions":{"pl":%q}}]}]}`, version, caption)
		f.request(t, f.withoutGrant, http.MethodPost, base+"/save", body, http.StatusOK)
	}
	promote := func(version string) string {
		return fmt.Sprintf(`{"view":"detail","variant":"","language":"pl","expected_version":%q}`, version)
	}
	const original = "Witamy zimą"
	const replacement = "Plan na luty"
	save("0", original)
	f.request(t, f.withoutGrant, http.MethodPost, base+"/publish", promote("1"), http.StatusOK)
	setMaterialHome(t, f, item, true, "1", http.StatusOK)
	save("2", replacement)
	f.request(t, f.withoutGrant, http.MethodPost, base+"/publish", promote("3"), http.StatusForbidden)
	home := func(want, absent string) {
		t.Helper()
		result := readSettingsPublication[json.RawMessage](t, f.server, "/api/v1/home/composition?language=pl")
		if !strings.Contains(string(result), want) || strings.Contains(string(result), absent) {
			t.Fatalf("unexpected public homepage caption, expected %q", want)
		}
	}
	home(original, replacement)
	f.request(t, f.manager, http.MethodPost, base+"/publish", promote("3"), http.StatusOK)
	home(replacement, original)
}

func TestAdminPresentationDisabledFeedSourceHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	createGenericHomeCollection(t, f)
	var eventID string
	requireNoError(t, f.owner.QueryRow(`SELECT id FROM public.content_types WHERE key='event'`).Scan(&eventID))
	base := managedCollectionsPath + "/" + genericHomeKey + "/presentations/save"
	save := func(version, blockID string, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"view":"detail","variant":"","language":"","expected_version":%q,"sections":[{"id":"row","layout":"flow","blocks":[{"id":%q,"kind":"feed","limit":3,"source_type_id":%q}]}]}`, version, blockID, eventID)
		f.request(t, f.manager, http.MethodPost, base, body, status)
	}
	save("0", "calendar", http.StatusOK)
	f.request(t, f.manager, http.MethodPatch, eventCollectionPath+"/availability", `{"expected_version":"1","enabled":false}`, http.StatusOK)
	save("1", "calendar", http.StatusOK)
	save("2", "new-events", http.StatusBadRequest)
}
