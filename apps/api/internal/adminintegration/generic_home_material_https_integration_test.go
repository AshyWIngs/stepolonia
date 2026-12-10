package adminintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
)

const (
	genericHomeKey  = "season_guide"
	genericHomeBody = "introduction"
	genericHomeDate = "2026-10-12T14:30:00Z"
	homeCardTotal   = "card_total"
	homeOrderField  = "layout_order"
)

func createGenericHomeCollection(t *testing.T, f settingsHTTPFixture) {
	t.Helper()
	payload := `{"type_key":"season_guide","route_namespace":"collection-season-guide","display_name":"Przewodniki",
 "initial_access":true,"fields":[` + eventBaseFields + `,
 {"key":"introduction","kind":"markdown","scope":"localized","visibility":"public","required":true},
 {"key":"starts_at","kind":"datetime","scope":"localized","visibility":"public","required":false},
 {"key":"card_total","kind":"integer","scope":"localized","visibility":"public","required":false},
 {"key":"layout_order","kind":"enum","scope":"localized","visibility":"public","required":false,"config":{"codes":["articles_first","events_first"]}},
 {"key":"internal_note","kind":"string","scope":"localized","visibility":"private","required":false}]}`
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, payload, http.StatusCreated)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
}

func publishGenericHomeMaterial(t *testing.T, f settingsHTTPFixture, title, slug string) string {
	t.Helper()
	path := draftHTTPPrefix + genericHomeKey
	var created struct {
		ItemID string `json:"item_id"`
	}
	requireNoError(t, json.Unmarshal([]byte(f.request(t, f.manager, http.MethodPost, path, createDraftHTTPSBody, http.StatusCreated)), &created))
	item := path + "/" + created.ItemID
	payload := fmt.Sprintf(`{"expected_version":"1","schema_no":"1","locales":{"pl":{"values":{
 "title":{"kind":"string","value":%q},"slug":{"kind":"string","value":%q},
 "introduction":{"kind":"markdown","value":"Informacje o sezonie."},"starts_at":{"kind":"datetime","value":%q},
 "card_total":{"kind":"integer","value":"12"},"layout_order":{"kind":"enum","value":"articles_first"}
 }}}}`, title, slug, genericHomeDate)
	f.request(t, f.manager, http.MethodPatch, item, payload, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+localeReadyCommand, localeReadyBody, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+publishCommand, publishBody, http.StatusOK)
	return created.ItemID
}
