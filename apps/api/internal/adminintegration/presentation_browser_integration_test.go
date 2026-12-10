package adminintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"image/color"
	"net/http"
	"os/exec"
	"testing"
)

// A translated field must keep its own content when an editor changes the layout or preview language.
func TestAdminCollectionPresentationBrowserIntegration(t *testing.T) {
	requireAdminUIBrowser(t)
	f := newSettingsFixture(t, true)
	const collection = "studio_visits"
	const label = "Open studio"
	created := f.request(t, f.manager, http.MethodPost, managedCollectionsPath, `{"type_key":"studio_visits","display_name":"Open studio","route_namespace":"collection-studio-visits","initial_access":true,"fields":[`+
		eventBaseFields+`,{"key":"meeting_place","kind":"text","scope":"localized","visibility":"public","required":false,"display_labels":{"en":{"label":"Meeting place"},"pl":{"label":"Miejsce spotkania"},"ru":{"label":"Место встречи"},"kk":{"label":"Кездесу орны"}}},{"key":"cover","kind":"image","scope":"shared","visibility":"public","required":false}]}`, http.StatusCreated)
	path := draftHTTPPrefix + collection
	var draft struct {
		ID string `json:"item_id"`
	}
	requireNoError(t, json.Unmarshal([]byte(f.request(t, f.manager, http.MethodPost, path, createDraftHTTPSBody, http.StatusCreated)), &draft))
	path += "/" + draft.ID
	imageURL := createWorkshopVariant(t, f, collection, path, created)
	locales := []string{"en", "ru", "pl", "kk"}
	type value struct {
		Kind  string `json:"kind"`
		Value string `json:"value"`
	}
	stringValue := func(s string) value { return value{"string", s} }
	type workshopFields struct {
		Title value `json:"title"`
		Slug  value `json:"slug"`
		Place value `json:"meeting_place"`
	}
	type languageFields struct {
		Values workshopFields `json:"values"`
	}
	values := make(map[string]languageFields)
	titles := []string{"Printmaking workshop", "Мастерская печатной графики", "Warsztat grafiki", "Баспа графикасы шеберханасы"}
	places := []string{"Meet in the courtyard", "Встречаемся во дворе", "Spotykamy się na dziedzińcu", "Аулада кездесеміз"}
	for i, code := range locales {
		values[code] = languageFields{workshopFields{stringValue(titles[i]), stringValue("studio-" + code), value{"text", places[i]}}}
	}
	translations, err := json.Marshal(values)
	requireNoError(t, err)
	patch := fmt.Sprintf(`{"expected_version":"1","schema_no":"1","shared":{"cover":{"kind":"image","value":%q}},"locales":%s}`, imageURL, translations)
	f.request(t, f.manager, http.MethodPatch, path, patch, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, path+"/"+sharedReadyCommand, sharedReadyBody, http.StatusOK)
	for i, code := range locales {
		f.request(t, f.manager, http.MethodPost, path+"/"+localeReadyCommand, fmt.Sprintf(`{"expected_version":"%d","schema_no":"1","locale":%q}`, i+3, code), http.StatusOK)
	}
	f.request(t, f.manager, http.MethodPost, path+"/"+publishCommand, `{"expected_version":"7","schema_no":"1","intended_locales":["en","ru","pl","kk"]}`, http.StatusOK)
	runSettingsBrowser(t, f, func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, nodeExecutable, "../../../web/tests/admin-collection-presentation.mjs")
	}, "QA_COLLECTION_LABEL="+label)
}

func createWorkshopVariant(t *testing.T, f settingsHTTPFixture, key, itemPath, created string) string {
	t.Helper()
	var collection struct {
		TypeID string `json:"type_id"`
		Fields []struct {
			Key string `json:"key"`
			ID  string `json:"field_id"`
		} `json:"fields"`
	}
	requireNoError(t, json.Unmarshal([]byte(created), &collection))
	fields := make(map[string]string, len(collection.Fields))
	for _, field := range collection.Fields {
		fields[field.Key] = field.ID
	}
	path := managedCollectionsPath + "/" + key + "/presentations"
	const identity = `"view":"detail","variant":"Exhibition","language":""`
	definition := fmt.Sprintf(`{%s,"expected_version":"0","sections":[{"id":"workshop","layout":"columns","blocks":[
 {"id":"cover","kind":"image","field_id":%q,"label_field_id":%q},
 {"id":"title","kind":"heading","field_id":%q},
 {"id":"visit","kind":"link","source_type_id":%q,"label_field_id":%q}]}]}`, identity, fields["cover"], fields["meeting_place"], fields["title"], collection.TypeID, fields["meeting_place"])
	f.request(t, f.manager, http.MethodPost, path+"/save", definition, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, path+"/publish", "{"+identity+`,"expected_version":"1"}`, http.StatusOK)
	return draftImageUpload(t, publicationFixture{server: f.server}, itemPath+"/images/"+fields["cover"], inlineUpload{
		actor: f.manager, csrf: f.manager.CSRF, version: 1, data: inlineFixtureImage(t, color.RGBA{B: 86, A: 255}), status: http.StatusCreated,
	})
}
