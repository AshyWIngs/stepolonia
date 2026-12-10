package adminintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"stepolonia/apps/api/internal/content"
)

const (
	homeCollectionFixture = "portal_home"
	publicPolishHomePath  = "/api/v1/home?language=pl"
)

func createHomeMaterialFixture(t *testing.T, f settingsHTTPFixture, title, slug string) string {
	t.Helper()
	return createHomeSourceFixture(t, f, homeCollectionFixture, title, slug)
}

func createHomeSourceFixture(t *testing.T, f settingsHTTPFixture, collection, title, slug string) string {
	t.Helper()
	path := draftHTTPPrefix + collection
	var created struct {
		ItemID string `json:"item_id"`
	}
	requireNoError(t, json.Unmarshal([]byte(f.request(t, f.manager, http.MethodPost, path, createDraftHTTPSBody, http.StatusCreated)), &created))
	if title == "" {
		return created.ItemID
	}
	item := path + "/" + created.ItemID
	payload := fmt.Sprintf(`{"expected_version":"1","schema_no":"1","locales":{"pl":{"values":{"title":{"kind":"string","value":%q},"slug":{"kind":"string","value":%q},"body":{"kind":"markdown","value":"Treść strony."}}}}}`, title, slug)
	f.request(t, f.manager, http.MethodPatch, item, payload, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+localeReadyCommand, localeReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+publishCommand, publishBody, http.StatusOK)
	return created.ItemID
}

func assertHomeMaterialTitle(t *testing.T, f settingsHTTPFixture, title string) {
	t.Helper()
	home := readSettingsPublication[content.PublicHomepage](t, f.server, publicPolishHomePath)
	if title == "" {
		if home.Intro != nil || len(home.Sections) != 1 || home.Sections[0].Namespace != publicationArticlesNamespace {
			t.Fatalf("feeds-only homepage: %+v", home)
		}
	} else if home.Intro == nil || home.Intro.Title != title {
		t.Fatalf("homepage intro %+v, want %q", home.Intro, title)
	}
}
