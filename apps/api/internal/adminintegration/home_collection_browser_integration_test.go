package adminintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"testing"
)

func TestAdminHomeCollectionBrowserIntegration(t *testing.T) {
	requireAdminUIBrowser(t)
	f := newSettingsFixture(t, true)
	enablePolishContentLocale(t, f.owner)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	articles := `{"route_namespace":"articles","initial_access":true,"fields":[` + eventBaseFields +
		`,{"key":"body","kind":"markdown","scope":"localized","visibility":"public","required":true}]}`
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, articles, http.StatusCreated)
	const creation = `{"type_key":"community_pages","display_name":"Community pages","route_namespace":"collection-community-pages","initial_access":true,"fields":[` +
		eventBaseFields + `,{"key":"body","kind":"markdown","scope":"localized","visibility":"public","required":true},
 {"key":"community_date","kind":"datetime","scope":"localized","visibility":"public","required":false}]}`
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, creation, http.StatusCreated)
	const path = draftHTTPPrefix + "community_pages"
	var draft struct {
		ItemID string `json:"item_id"`
	}
	receipt := f.request(t, f.manager, http.MethodPost, path, createDraftHTTPSBody, http.StatusCreated)
	requireNoError(t, json.Unmarshal([]byte(receipt), &draft))
	item := path + "/" + draft.ItemID
	f.request(t, f.manager, http.MethodPatch, item,
		`{"expected_version":"1","schema_no":"1","locales":{"pl":{"values":{
        "title":{"kind":"string","value":"Kronika sąsiedzka"},"slug":{"kind":"string","value":"kronika-sasiedzka"},
        "body":{"kind":"markdown","value":"Historia naszej dzielnicy."},"community_date":{"kind":"datetime","value":"2026-12-09T12:30:00Z"}
        }}}}`, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+localeReadyCommand, localeReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+publishCommand, publishBody, http.StatusOK)
	runSettingsBrowser(t, f, func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, nodeExecutable, "../../../web/tests/admin-home-collection.mjs")
	})
}

func publishHomeBrowserEvent(t *testing.T, f settingsHTTPFixture, title, slug string) string {
	t.Helper()
	const path = draftHTTPPrefix + "event"
	var draft struct {
		ItemID string `json:"item_id"`
	}
	receipt := f.request(t, f.manager, http.MethodPost, path, createDraftHTTPSBody, http.StatusCreated)
	requireNoError(t, json.Unmarshal([]byte(receipt), &draft))
	item := path + "/" + draft.ItemID
	payload := fmt.Sprintf(`{"expected_version":"1","schema_no":"1","locales":{"pl":{"values":{
 "title":{"kind":"string","value":%q},"slug":{"kind":"string","value":%q}}}}}`, title, slug)
	f.request(t, f.manager, http.MethodPatch, item, payload, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+localeReadyCommand, localeReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+publishCommand, publishBody, http.StatusOK)
	return draft.ItemID
}
