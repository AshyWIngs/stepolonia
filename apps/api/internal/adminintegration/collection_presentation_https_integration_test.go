package adminintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
)

const (
	testConcertHeading = "heading"
	testConcertField   = "field"
	concertTitleTone   = "lead"
	concertNamespace   = "collection-concerts"
	concertCollection  = "concerts"
)

func TestAdminCollectionPresentationFourLanguagesHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	languages := []string{"en", "ru", "pl", "kk"}
	titles := map[string]string{"en": "Spring concert", "ru": "Весенний концерт", "pl": "Koncert wiosenny", "kk": "Көктемгі концерт"}
	base := managedCollectionsPath + "/" + concertCollection + "/presentations"
	itemID, fieldID := publishTranslatedConcert(t, f, languages, titles)
	var sourceID string
	requireNoError(t, f.owner.QueryRow(`SELECT id FROM public.content_types WHERE key=$1`, concertCollection).Scan(&sourceID))
	makeLayout := func(lang, kind, field string) string {
		tone := ""
		if kind == testConcertField {
			tone = concertTitleTone
		}
		return fmt.Sprintf(`{"view":"detail","variant":"","language":%q,"expected_version":"0","sections":[{"id":"body","layout":"feature","blocks":[
{"id":"main","kind":%q,"field_id":%q,"tone":%q},
{"id":"fallback","kind":"heading","captions":{"en":"Location","ru":"Место","pl":"Miejsce","kk":"Орын"},"omit_if_field_id":%q},
{"id":"related","kind":"feed","limit":1,"card_style":"compact","source_type_id":%q,"captions":{"en":"More concerts"}}]}]}`, lang, kind, field, tone, fieldID, sourceID)
	}
	promote := func(lang string) string {
		return fmt.Sprintf(`{"view":"detail","variant":"","language":%q,"expected_version":"1"}`, lang)
	}
	f.request(t, f.withoutGrant, http.MethodGet, base, "", http.StatusForbidden)
	f.request(t, f.manager, http.MethodPost, base+"/save", makeLayout("", testConcertHeading, "00000000-0000-4000-8000-000000000001"), http.StatusBadRequest)
	f.request(t, f.manager, http.MethodPost, base+"/save", makeLayout("", testConcertHeading, fieldID), http.StatusOK)
	f.request(t, f.manager, http.MethodPost, base+"/save", makeLayout("", testConcertHeading, fieldID), http.StatusConflict)
	f.request(t, f.manager, http.MethodPost, base+"/publish", promote(""), http.StatusOK)
	localized := makeLayout("pl", testConcertField, fieldID)
	f.request(t, f.manager, http.MethodPost, base+"/save", localized, http.StatusConflict)
	localized = strings.Replace(localized, `"expected_version":"0"`, `"expected_version":"0","base":{"variant":"","language":"","version":"2"}`, 1)
	stale := strings.Replace(localized, `"language":"","version":"2"`, `"language":"","version":"1"`, 1)
	f.request(t, f.manager, http.MethodPost, base+"/save", stale, http.StatusConflict)
	f.request(t, f.manager, http.MethodPost, base+"/save", localized, http.StatusOK)
	before := readSettingsPublication[content.PublicComposition](t, f.server, "/api/v1/composition/concerts/concert?language=pl")
	if before.Sections[0].Blocks[0].Kind != testConcertHeading {
		t.Fatal("unpublished locale override superseded shared layout")
	}
	f.request(t, f.manager, http.MethodPost, base+"/publish", promote("pl"), http.StatusOK)
	card := fmt.Sprintf(`{"view":"card","variant":"","language":"","expected_version":"0","sections":[{"id":"card","layout":"flow","blocks":[{"id":"title","kind":"heading","field_id":%q}]}]}`, fieldID)
	f.request(t, f.manager, http.MethodPost, base+"/save", card, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, base+"/publish", `{"view":"card","variant":"","language":"","expected_version":"1"}`, http.StatusOK)
	for _, lang := range languages {
		t.Run(lang, func(t *testing.T) {
			checkConcertTranslation(t, f, base, itemID, lang, titles[lang])
			checkConcertList(t, f, base, itemID, lang, titles[lang])
		})
	}
	f.request(t, f.manager, http.MethodPost, base+"/publish", `{"view":"detail","variant":"","language":"pl","expected_version":"2","inherit":true}`, http.StatusOK)
	inherited := readSettingsPublication[content.PublicComposition](t, f.server, "/api/v1/composition/concerts/concert?language=pl")
	if !inherited.Configured || inherited.Sections[0].Blocks[0].Label != titles["pl"] {
		t.Fatal("the reverted Polish layout must inherit the shared heading")
	}
	f.request(t, f.manager, http.MethodPost, base+"/publish", `{"view":"detail","variant":"","language":"pl","expected_version":"3","restore_version":"1"}`, http.StatusBadRequest)
	f.request(t, f.manager, http.MethodPost, base+"/publish", `{"view":"detail","variant":"","language":"pl","expected_version":"3","restore_version":"2"}`, http.StatusOK)
	checkConcertTranslation(t, f, base, itemID, "pl", titles["pl"])
}

func checkConcertTranslation(t *testing.T, f settingsHTTPFixture, base, itemID, lang, title string) {
	t.Helper()
	out := readSettingsPublication[content.PublicComposition](t, f.server, "/api/v1/composition/concerts/concert?language="+lang)
	if !out.Configured || len(out.Sections) != 1 || len(out.Sections[0].Blocks) != 2 || out.Sections[0].Layout != "feature" {
		t.Fatalf("missing localized page: %+v", out)
	}
	preview := fmt.Sprintf(`{"view":"detail","variant":"","language":%q,"item_id":%q}`, lang, itemID)
	var proposed content.PublicComposition
	requireNoError(t, json.Unmarshal([]byte(f.request(t, f.manager, http.MethodPost, base+"/preview", preview, http.StatusOK)), &proposed))
	if len(proposed.Sections) != 1 || len(proposed.Sections[0].Blocks) != 2 || proposed.Sections[0].Layout != "feature" || proposed.Item == nil {
		t.Fatal("preview lost the projected material")
	}
	checkTranslatedConcertBlock(t, lang, title, out.Sections[0].Blocks[0], proposed.Sections[0].Blocks[0])
	checkConcertFeed(t, lang, itemID, out.Sections[0].Blocks[1], proposed.Sections[0].Blocks[1])
	if out.Item == nil || out.Item.CanonicalURL != "/"+lang+"/"+concertNamespace+"/concert" {
		t.Fatal("canonical material address was changed")
	}
}

func checkConcertFeed(t *testing.T, lang, itemID string, public, preview content.ComposedBlock) {
	t.Helper()
	feedLabels := map[string]string{"en": "More concerts", "ru": "Концерты", "pl": "Koncerty", "kk": "Concerts"}
	for _, block := range []content.ComposedBlock{public, preview} {
		if block.Label != feedLabels[lang] || block.CardStyle != "compact" || block.URL != "/"+lang+"/"+concertNamespace || len(block.Cards) != 1 || block.Cards[0].Item.ItemID != itemID {
			t.Fatalf("incorrect %s feed: %+v", lang, block)
		}
	}
}

func checkConcertList(t *testing.T, f settingsHTTPFixture, base, itemID, lang, title string) {
	t.Helper()
	labels := map[string]string{"en": "Concerts in town", "ru": "Концерты", "pl": "Koncerty", "kk": "Concerts"}
	out := readSettingsPublication[content.CompositionPage](t, f.server, "/api/v1/composition/concerts?language="+lang)
	if out.DisplayName != labels[lang] || len(out.Items) != 1 {
		t.Fatalf("wrong collection heading or items on %s list: %+v", lang, out)
	}
	command := fmt.Sprintf(`{"view":"list","variant":"","language":%q,"item_id":%q,"sections":[{"id":"results","layout":"flow","blocks":[{"id":"cards","kind":"results"}]}]}`, lang, itemID)
	raw := f.request(t, f.manager, http.MethodPost, base+"/preview", command, http.StatusOK)
	var sample content.DraftComposition
	requireNoError(t, json.Unmarshal([]byte(raw), &sample))
	if strings.Contains(raw, `"publication_id"`) || sample.SampleCard == nil || !sample.SampleCard.Configured || len(sample.SampleCard.Sections) != 1 || len(sample.SampleCard.Sections[0].Blocks) != 1 || sample.SampleCard.Sections[0].Blocks[0].Label != title {
		t.Fatalf("invalid listing sample in %s: %+v", lang, sample)
	}
}

func publishTranslatedConcert(t *testing.T, f settingsHTTPFixture, languages []string, titles map[string]string) (string, string) {
	t.Helper()
	for _, lang := range languages {
		_, err := f.owner.Exec(`INSERT INTO public.languages(code,name,native_name,direction,is_enabled) VALUES($1,$1,$1,'ltr',true) ON CONFLICT(code) DO UPDATE SET is_enabled=true`, lang)
		requireNoError(t, err)
	}
	path := draftHTTPPrefix + concertCollection
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, `{"type_key":"concerts","route_namespace":"collection-concerts","display_name":"Concerts","display_names":{"en":"Concerts in town","ru":"Концерты","pl":"Koncerty"},"initial_access":true,"fields":[`+eventBaseFields+`]}`, http.StatusCreated)
	var created struct {
		ItemID string `json:"item_id"`
	}
	requireNoError(t, json.Unmarshal([]byte(f.request(t, f.manager, http.MethodPost, path, createDraftHTTPSBody, http.StatusCreated)), &created))
	item := path + "/" + created.ItemID
	var fieldID string
	requireNoError(t, f.owner.QueryRow(`SELECT f.field_id FROM public.content_types t JOIN public.content_fields f ON t.id=f.type_id WHERE t.key=$1 AND f.key='title'`, concertCollection).Scan(&fieldID))
	translations := []string{}
	for _, lang := range languages {
		translations = append(translations, fmt.Sprintf(`%q:{"values":{"title":{"kind":"string","value":%q},"slug":{"kind":"string","value":"concert"}}}`, lang, titles[lang]))
	}
	f.request(t, f.manager, http.MethodPatch, item, `{"schema_no":"1","expected_version":"1","locales":{`+strings.Join(translations, ",")+`}}`, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, item+"/"+sharedReadyCommand, sharedReadyBody, http.StatusOK)
	for i, lang := range languages {
		f.request(t, f.manager, http.MethodPost, item+"/"+localeReadyCommand, fmt.Sprintf(`{"schema_no":"1","expected_version":"%d","locale":%q}`, 3+i, lang), http.StatusOK)
	}
	f.request(t, f.manager, http.MethodPost, item+"/"+publishCommand, `{"schema_no":"1","expected_version":"7","intended_locales":["en","ru","pl","kk"]}`, http.StatusOK)
	return created.ItemID, fieldID
}

func checkTranslatedConcertBlock(t *testing.T, lang, title string, got, shown content.ComposedBlock) {
	t.Helper()

	if lang == "pl" {
		if got.Tone != concertTitleTone || shown.Tone != got.Tone {
			t.Fatal("missing reading style on the Polish title")
		}
		if got.Kind != testConcertField || shown.Kind != testConcertField || got.Value == nil || shown.Value == nil || string(got.Value.Value) != fmt.Sprintf("%q", title) || string(got.Value.Value) != string(shown.Value.Value) {
			t.Fatalf("incorrect Polish override: %+v", got)
		}
	} else if got.Kind != testConcertHeading || got.Label != title || got.Label != shown.Label {
		t.Fatalf("wrong translated heading: %+v", got)
	}
}
