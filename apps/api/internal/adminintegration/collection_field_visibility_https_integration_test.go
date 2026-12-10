package adminintegration

import (
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"strconv"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	eventFieldVisibilityPath        = eventCollectionPath + "/field-visibility"
	visibilityFixturePublicItemPath = "/api/v1/content/event/spotkanie-wydawcow?language=pl"
	visibilityImageField            = "body"
	visibilitySharedField           = "organizer"
	visibilityRelationField         = "related"
)

func TestAdminFieldPublicVisibilityHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	enablePolishContentLocale(t, f.owner)
	itemPath, imageURL := publishFieldVisibilityFixture(t, f)
	read := func() content.PublicItem {
		t.Helper()
		return readSettingsPublication[content.PublicItem](t, f.server, visibilityFixturePublicItemPath)
	}
	before := read()
	assertFixtureFieldsVisible(t, before)
	verifyFieldVisibilityDenials(t, f)

	keys := []string{visibilityImageField, visibilitySharedField, visibilityRelationField}
	for index, key := range keys {
		assertFieldVisibilityWrite(t, f, index+1, key, true)
	}
	after := read()
	assertFixtureFieldsHidden(t, after, before)
	assertVisibilityDraftPreserved(t, f, itemPath)
	inlineImageRead(t, publicationFixture{server: f.server}, identity.AuthRequest{}, imageURL, false, http.StatusNotFound)
	inlineImageRead(t, publicationFixture{server: f.server}, f.manager, imageURL, true, http.StatusOK)

	for index, key := range keys {
		assertFieldVisibilityWrite(t, f, index+4, key, false)
	}
	after = read()
	assertFixtureFieldsVisible(t, after)
	if after.PublicationID != before.PublicationID {
		t.Fatal("showing fields replaced the immutable publication")
	}
	inlineImageRead(t, publicationFixture{server: f.server}, identity.AuthRequest{}, imageURL, false, http.StatusOK)
	var audit int
	requireNoError(t, f.owner.QueryRow(`SELECT count(*) FROM public.security_audit
 WHERE target_id=$1 AND operation IN ('content.field_hidden','content.field_shown') AND result='success'`,
		fixtureVisibilityFieldID(t, f, visibilityImageField)).Scan(&audit))
	if audit != 2 {
		t.Fatalf("expected two audited visibility changes against the field ID, got %d", audit)
	}
}

func assertVisibilityDraftPreserved(t *testing.T, f settingsHTTPFixture, path string) {
	t.Helper()
	var draft struct {
		Shared  map[string]json.RawMessage `json:"shared"`
		Locales map[string]struct {
			Values map[string]json.RawMessage `json:"values"`
		} `json:"locales"`
		Relations []struct {
			FieldID string `json:"field_id"`
		} `json:"relations"`
	}
	body := f.request(t, f.manager, http.MethodGet, path, "", http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(body), &draft))
	if len(draft.Shared[visibilitySharedField]) == 0 || len(draft.Locales["pl"].Values[visibilityImageField]) == 0 ||
		len(draft.Relations) != 1 || draft.Relations[0].FieldID != fixtureVisibilityFieldID(t, f, visibilityRelationField) {
		t.Fatal("hiding a public field removed authorized draft values or relations")
	}
}

func publishFieldVisibilityFixture(t *testing.T, f settingsHTTPFixture) (string, string) {
	t.Helper()
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, `{"route_namespace":"articles","initial_access":true,"fields":[`+
		eventBaseFields+`,{"key":"body","kind":"markdown","scope":"localized","visibility":"public","required":false}]}`, http.StatusCreated)
	target := createFieldVisibilityDraft(t, f, publicationArticleType)
	write := func(path string, extra string) {
		t.Helper()
		f.request(t, f.manager, http.MethodPatch, path, extra, http.StatusOK)
		f.request(t, f.manager, http.MethodPost, path+"/"+sharedReadyCommand, sharedReadyBody, http.StatusOK)
		f.request(t, f.manager, http.MethodPost, path+"/"+localeReadyCommand, localeReadyBody, http.StatusOK)
		f.request(t, f.manager, http.MethodPost, path+"/"+publishCommand, publishBody, http.StatusOK)
	}
	write(draftHTTPPrefix+"article/"+target, `{"expected_version":"1","schema_no":"1","locales":{"pl":{"values":{
"title":{"kind":"string","value":"Kronika"},"slug":{"kind":"string","value":"kronika"}}}}}`)
	var articleType string
	requireNoError(t, f.owner.QueryRow("SELECT id::text FROM public.content_types WHERE key=$1", publicationArticleType).Scan(&articleType))
	definition := fmt.Sprintf(`{"route_namespace":"events","initial_access":true,"fields":[%s,
{"key":"body","kind":"markdown","scope":"localized","visibility":"public","required":false,"display_labels":{"pl":{"label":"Fotografia"}}},
{"key":"organizer","kind":"string","scope":"shared","visibility":"public","required":false},
{"key":"related","kind":"relation","scope":"localized","visibility":"public","required":false,"target_type_id":%q},
{"key":"internal_note","kind":"string","scope":"localized","visibility":"private","required":false}]}`, eventBaseFields, articleType)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, definition, http.StatusCreated)
	itemPath := draftHTTPPrefix + "event/" + createFieldVisibilityDraft(t, f, "event")
	bodyField := fixtureVisibilityFieldID(t, f, visibilityImageField)
	imageURL := draftImageUpload(t, publicationFixture{server: f.server}, itemPath+"/images/"+bodyField, inlineUpload{
		actor: f.manager, csrf: f.manager.CSRF, version: 1, language: "pl", data: inlineFixtureImage(t, color.RGBA{B: 86, A: 255}), status: http.StatusCreated,
	})
	patch := fmt.Sprintf(`{"expected_version":"1","schema_no":"1","shared":{"organizer":{"kind":"string","value":"Dom kultury"}},
"locales":{"pl":{"values":{"title":{"kind":"string","value":"Spotkanie wydawców"},"slug":{"kind":"string","value":"spotkanie-wydawcow"},
"body":{"kind":"markdown","value":%q}}}},"relation_changes":[{"field_id":%q,"locale":"pl","target_item_id":%q}]}`,
		"![Plakat]("+imageURL+")", fixtureVisibilityFieldID(t, f, visibilityRelationField), target)
	write(itemPath, patch)
	return itemPath, imageURL
}

func createFieldVisibilityDraft(t *testing.T, f settingsHTTPFixture, typeKey string) string {
	t.Helper()
	var result struct {
		ItemID string `json:"item_id"`
	}
	body := f.request(t, f.manager, http.MethodPost, draftHTTPPrefix+typeKey, createDraftHTTPSBody, http.StatusCreated)
	requireNoError(t, json.Unmarshal([]byte(body), &result))
	return result.ItemID
}

func fixtureVisibilityFieldID(t *testing.T, f settingsHTTPFixture, key string) string {
	t.Helper()
	var id string
	requireNoError(t, f.owner.QueryRow(`SELECT f.field_id::text FROM public.content_fields f
 JOIN public.content_types t ON t.id=f.type_id WHERE t.key='event' AND f.key=$1`, key).Scan(&id))
	return id
}

func verifyFieldVisibilityDenials(t *testing.T, f settingsHTTPFixture) {
	t.Helper()
	body := fieldVisibilityPayload(1, visibilityImageField, true)
	noCSRF := f.manager
	noCSRF.CSRF = ""
	f.request(t, noCSRF, http.MethodPost, eventFieldVisibilityPath, body, http.StatusForbidden)
	f.request(t, f.withoutGrant, http.MethodPost, eventFieldVisibilityPath, body, http.StatusForbidden)
	f.request(t, f.manager, http.MethodPost, eventFieldVisibilityPath, `{"expected_version":"1","key":"body"}`, http.StatusBadRequest)
	f.request(t, f.manager, http.MethodPost, eventFieldVisibilityPath, fieldVisibilityPayload(2, visibilityImageField, true), http.StatusConflict)
	for _, key := range []string{"slug", "internal_note"} {
		reply := f.request(t, f.manager, http.MethodPost, eventFieldVisibilityPath, fieldVisibilityPayload(1, key, true), http.StatusConflict)
		assertPublicationProblem(t, reply, "field_visibility_locked")
	}
}

func assertFieldVisibilityWrite(t *testing.T, f settingsHTTPFixture, version int, key string, hidden bool) {
	t.Helper()
	body := f.request(t, f.manager, http.MethodPost, eventFieldVisibilityPath, fieldVisibilityPayload(version, key, hidden), http.StatusOK)
	var result struct {
		Version  string `json:"version"`
		SchemaNo string `json:"schema_no"`
		Fields   []struct {
			Key          string `json:"key"`
			PublicHidden bool   `json:"public_hidden"`
		} `json:"fields"`
	}
	requireNoError(t, json.Unmarshal([]byte(body), &result))
	if result.Version != strconv.Itoa(version+1) || result.SchemaNo != "1" {
		t.Fatalf("visibility did not advance only the collection version: %+v", result)
	}
	for _, field := range result.Fields {
		if field.Key == key && field.PublicHidden == hidden {
			return
		}
	}
	t.Fatalf("registry receipt does not confirm visibility for %s", key)
}

func fieldVisibilityPayload(version int, key string, hidden bool) string {
	return fmt.Sprintf(`{"expected_version":"%d","key":%q,"hidden":%t}`, version, key, hidden)
}

func assertFixtureFieldsVisible(t *testing.T, article content.PublicItem) {
	t.Helper()
	if _, visible := article.Localized[visibilityImageField]; !visible || article.FieldLabels[visibilityImageField] != "Fotografia" {
		t.Fatal("expected published body and its display label")
	}
	if _, visible := article.Shared[visibilitySharedField]; !visible || len(article.Relations) != 1 || article.Relations[0].FieldKey != visibilityRelationField {
		t.Fatal("expected shared field and same-language relation")
	}
}

func assertFixtureFieldsHidden(t *testing.T, after, before content.PublicItem) {
	t.Helper()
	if _, body := after.Localized[visibilityImageField]; body || after.PublicationID != before.PublicationID || len(after.Shared) != 0 || len(after.Relations) != 0 {
		t.Fatalf("hidden fields leaked or hiding replaced the snapshot: %+v", after)
	}
	if _, found := after.FieldLabels[visibilityImageField]; found {
		t.Fatal("hidden field leaked its display label")
	}
}
