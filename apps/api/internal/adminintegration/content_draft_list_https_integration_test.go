package adminintegration

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

const lastListedDraft = "b1000000-0000-4000-8000-000000000006"

func TestAdminDraftListHTTPSIntegration(t *testing.T) {
	f := newDraftEditorFixture(t)
	server := newDraftTLSServer(t, f)
	const collection = draftHTTPPrefix + "editorial"
	read := func(path string, status int) string {
		t.Helper()
		return sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{path: path, status: status})
	}

	_, err := f.owner.Exec(`WITH item AS (
 INSERT INTO public.content_items(id,type_id,version) VALUES($1,$2,3) RETURNING id,type_id
 ), draft AS (
 INSERT INTO public.content_drafts(item_id,type_id,schema_no) SELECT id,type_id,1 FROM item RETURNING item_id
 )
 INSERT INTO public.content_item_assignments(item_id,user_id) SELECT item_id,$3 FROM draft`, lastListedDraft, draftEditorType, f.userID)
	requireNoError(t, err)
	expireSessionStepUp(t, f.owner, f.actor.Token)

	assertDraftListPage(t, read(collection, http.StatusOK), nil, draftEditItem, draftOtherItem, lastListedDraft)
	_, err = f.owner.Exec(`UPDATE public.role_grants SET object_scope='assigned'
 WHERE role_id=$1 AND type_id=$2 AND operation='content.items.read'`, f.roleID, draftEditorType)
	requireNoError(t, err)
	next := 1
	assertDraftListPage(t, read(collection+"?limit=1", http.StatusOK), &next, draftEditItem)
	assertDraftListPage(t, read(collection+"?limit=1&offset=1", http.StatusOK), nil, lastListedDraft)
	assertDraftListPage(t, read(collection+"?offset=2", http.StatusOK), nil)

	for _, query := range []string{"?limit=0", "?limit=101", "?offset=10001", "?offset=-1", "?limit=1&limit=2", "?sort=note", "?limit=%ZZ",
		"?q=%20", "?q=%00", "?q=%FF", "?q=one&q=two", "?item_id=no", "?q=one&item_id=" + draftEditItem} {
		read(collection+query, http.StatusBadRequest)
	}
	read(draftHTTPPrefix+"missing", http.StatusNotFound)
	_, err = f.owner.Exec(`DELETE FROM public.content_item_assignments WHERE user_id=$1`, f.userID)
	requireNoError(t, err)
	assertDraftListPage(t, read(collection, http.StatusOK), nil)
	requireNoError(t, disableDraftFixtureRole(context.Background(), f))
	read(collection, http.StatusNotFound)
	requireNoError(t, f.auth.Logout(context.Background(), f.actor, fullSessionFixtureKind))
	read(collection, http.StatusUnauthorized)
}

func TestAdminDraftListAuthorizesPresentationHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationEventType, publicationEventsNamespace)
	assigned := f.prepareDraft(t)
	unassigned := f.prepareDraft(t)
	if assigned < unassigned {
		assigned, unassigned = unassigned, assigned
	}
	f.command(t, f.author, assigned, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, assigned, localeReadyCommand, localeReadyBody, http.StatusOK)
	f.command(t, f.publisher, assigned, publishCommand, publishBody, http.StatusOK)
	_, err := f.owner.Exec(`UPDATE public.languages SET is_enabled=true WHERE code IN ('en','kk','ru')`)
	requireNoError(t, err)
	_, err = f.owner.Exec(`INSERT INTO public.content_draft_locales(item_id,locale_code,scalar_values) VALUES
 ($1,'en',jsonb_build_object('title',repeat('ą',300))),($1,'kk',jsonb_build_object('title',$2::text)),($1,'ru','{"title":12}')`,
		assigned, "\u00a0")
	requireNoError(t, err)

	var authorID string
	requireNoError(t, f.owner.QueryRow(`DELETE FROM public.content_item_assignments WHERE item_id=$1 RETURNING user_id::text`, unassigned).Scan(&authorID))
	// An any-item grant without the title field must not widen the assigned title grant.
	_, err = f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 SELECT gen_random_uuid(),role_id,'content.items.read','content',$1,'any' FROM public.user_roles WHERE user_id=$2`,
		f.typeID, authorID)
	requireNoError(t, err)
	_, err = f.owner.Exec(`UPDATE public.content_draft_locales
 SET scalar_values=jsonb_set(scalar_values,'{title}','"Hidden target title"')
 WHERE item_id=$1 AND locale_code='pl'`, unassigned)
	requireNoError(t, err)

	read := func(query string) []draftPresentationResponse {
		t.Helper()
		var response struct {
			Items      []draftPresentationResponse `json:"items"`
			NextOffset *int                        `json:"next_offset"`
		}
		body := sendDraftRequest(t, f.server, http.MethodGet, f.author.Token, draftHTTPRequest{
			path: draftHTTPPrefix + f.typeKey + query, status: http.StatusOK,
		})
		decoder := json.NewDecoder(strings.NewReader(body))
		decoder.DisallowUnknownFields()
		requireNoError(t, decoder.Decode(&response))
		if (query == "" && response.NextOffset != nil) || strings.Contains(body, editorialNote) || strings.Contains(body, "Hidden target title") {
			t.Fatalf("unexpected presentation page: %s", body)
		}
		return response.Items
	}
	all := func() map[string]draftPresentationResponse {
		t.Helper()
		items := read("")
		if len(items) != 2 {
			t.Fatalf("expected both items, found %d", len(items))
		}
		return map[string]draftPresentationResponse{
			items[0].ItemID: items[0], items[1].ItemID: items[1],
		}
	}

	assertDraftPresentation(t, all(), assigned, unassigned, []string{"pl"})
	assertDraftTitleLookup(t, read, assigned, unassigned)
	_, err = f.owner.Exec(`UPDATE public.languages SET is_enabled=false WHERE code='pl'`)
	requireNoError(t, err)
	assertDraftPresentation(t, all(), assigned, unassigned, nil)
	_, err = f.owner.Exec(`UPDATE public.languages SET is_enabled=true WHERE code='pl'`)
	requireNoError(t, err)
	assertDraftPresentation(t, all(), assigned, unassigned, nil)
}

func assertDraftTitleLookup(t *testing.T, read func(string) []draftPresentationResponse, assigned, unassigned string) {
	t.Helper()
	firstPage := read("?limit=1")
	matches := read("?limit=1&q=%C4%84")
	if len(firstPage) != 1 || firstPage[0].ItemID != unassigned || len(matches) != 1 || matches[0].ItemID != assigned {
		t.Fatal("title search did not find the authorized title beyond the ordinary first page")
	}
	for _, filter := range []string{"?q=Hidden+target", "?q=%25", "?item_id=" + unassigned} {
		if got := read(filter); len(got) != 0 {
			t.Fatalf("filtered lookup exposed a titleless or nonmatching item for %s", filter)
		}
	}
	found := read("?item_id=" + assigned)
	if len(found) != 1 || found[0].Titles["pl"] != editorialTitle {
		t.Fatal("item lookup failed to resolve the readable title")
	}
}

type draftPresentationResponse struct {
	AuthorLogin           string                               `json:"author_login"`
	ItemID                string                               `json:"item_id"`
	TypeID                string                               `json:"type_id"`
	Schema                string                               `json:"schema_no"`
	Version               string                               `json:"version"`
	Titles                map[string]string                    `json:"titles"`
	PublishedLocales      []string                             `json:"published_locales"`
	PublishedTranslations map[string]identity.DraftPublication `json:"published_translations"`
}

func assertDraftPresentation(t *testing.T, items map[string]draftPresentationResponse, assigned, unassigned string, published []string) {
	t.Helper()
	shown, hasAssigned := items[assigned]
	hidden, hasUnassigned := items[unassigned]
	if shown.AuthorLogin != fixtureDraftCreatorLogin || hidden.AuthorLogin != fixtureDraftCreatorLogin {
		t.Fatal("visible drafts must identify their creator regardless of their assignment")
	}
	wantTitles := map[string]string{"pl": editorialTitle, "en": strings.Repeat("ą", 256)}
	if !hasAssigned || !hasUnassigned || !reflect.DeepEqual(shown.Titles, wantTitles) ||
		!reflect.DeepEqual(shown.PublishedLocales, published) || hidden.Titles != nil || hidden.PublishedLocales != nil ||
		len(shown.PublishedTranslations) != len(published) || len(hidden.PublishedTranslations) != 0 {
		t.Fatal("draft presentation did not preserve field scope and active publication visibility")
	}
}

func assertDraftListPage(t *testing.T, body string, next *int, ids ...string) {
	t.Helper()
	type itemResponse struct {
		ItemID  string `json:"item_id"`
		TypeID  string `json:"type_id"`
		Schema  string `json:"schema_no"`
		Version string `json:"version"`
	}
	var page struct {
		Items      []itemResponse `json:"items"`
		NextOffset *int           `json:"next_offset"`
	}
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.DisallowUnknownFields()
	requireNoError(t, decoder.Decode(&page))
	want := make([]itemResponse, 0, len(ids))
	for _, id := range ids {
		wantVersion := "1"
		if id == lastListedDraft {
			wantVersion = "3"
		}
		want = append(want, itemResponse{ItemID: id, TypeID: draftEditorType, Schema: "1", Version: wantVersion})
	}
	if page.Items == nil || !slices.Equal(page.Items, want) || !reflect.DeepEqual(page.NextOffset, next) {
		t.Fatalf("unexpected items or next offset: %s", body)
	}
}
