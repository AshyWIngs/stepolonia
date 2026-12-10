package adminintegration

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

func TestAdminDraftMetadataHTTPSIntegration(t *testing.T) {
	f := newDraftEditorFixture(t)
	ctx := context.Background()
	eventType := fixtureEventCollection(t, f.owner)
	server := newDraftTLSServer(t, f)
	const types = "/api/v1/admin/content-types"
	const schemaSuffix = "/schema"
	itemSchema := draftEditorialPath + draftEditItem + schemaSuffix
	get := func(path string, status int) string {
		t.Helper()
		return sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{path: path, status: status})
	}

	reviseMetadataFixture(t, f)
	expireSessionStepUp(t, f.owner, f.actor.Token)
	assertCollectionPage(t, get(types+"?limit=1", http.StatusOK), "editorial", "2", false)
	get(draftHTTPPrefix+"event/"+draftEditItem+schemaSuffix, http.StatusNotFound)
	get(itemSchema+"?limit=1", http.StatusBadRequest)

	_, err := f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 VALUES(gen_random_uuid(),$1,'content.items.read','content',$2,'assigned')`, f.roleID, eventType)
	requireNoError(t, err)
	assertCollectionPage(t, get(types+"?limit=1", http.StatusOK), "editorial", "2", true)
	assertCollectionPage(t, get(types+"?limit=1&offset=1", http.StatusOK), publicationEventType, "1", false)
	assertPinnedDraftMetadata(t, get(itemSchema, http.StatusOK))
	assertMetadataReadyGeneration(t, f, func() string { return get(itemSchema, http.StatusOK) })

	_, err = f.owner.Exec(`UPDATE public.role_grants SET object_scope='assigned'
 WHERE role_id=$1 AND type_id=$2 AND operation='content.items.read'`, f.roleID, draftEditorType)
	requireNoError(t, err)
	get(draftEditorialPath+draftOtherItem+schemaSuffix, http.StatusNotFound)
	requireNoError(t, disableDraftFixtureRole(ctx, f))
	get(itemSchema, http.StatusNotFound)
	page := get(types, http.StatusOK)
	if strings.TrimSpace(page) != `{"items":[],"next_offset":null}` {
		t.Fatalf("disabled role disclosed collections: %s", page)
	}
	requireNoError(t, f.auth.Logout(ctx, f.actor, fullSessionFixtureKind))
	get(types, http.StatusUnauthorized)
}

func assertCollectionPage(t *testing.T, body, key, schema string, hasNext bool) {
	t.Helper()
	var page struct {
		Items []struct {
			Key    string `json:"type_key"`
			Schema string `json:"schema_no"`
		} `json:"items"`
		Next *int `json:"next_offset"`
	}
	requireNoError(t, json.Unmarshal([]byte(body), &page))
	if len(page.Items) != 1 || page.Items[0].Key != key || page.Items[0].Schema != schema || (page.Next != nil) != hasNext {
		t.Fatalf("unexpected collection page: %s", body)
	}
}

func assertPinnedDraftMetadata(t *testing.T, body string) {
	t.Helper()
	type fieldResponse struct {
		FieldID    string                       `json:"field_id"`
		Key        string                       `json:"key"`
		Kind       string                       `json:"kind"`
		Scope      string                       `json:"scope"`
		Visibility string                       `json:"visibility"`
		Required   bool                         `json:"required"`
		Editable   bool                         `json:"editable"`
		Config     map[string]int               `json:"config"`
		Labels     map[string]map[string]string `json:"display_labels"`
	}
	var data struct {
		ItemID        string            `json:"item_id"`
		Schema        string            `json:"schema_no"`
		Version       string            `json:"version"`
		CurrentSchema string            `json:"current_schema_no"`
		Actions       map[string]bool   `json:"actions"`
		Published     []json.RawMessage `json:"published"`
		ReadyLocales  []string          `json:"ready_locales"`
		IsAuthor      bool              `json:"is_author"`
		AuthorEnabled bool              `json:"public_author_enabled"`
		Anonymous     []string          `json:"anonymous_locales"`
		Fields        []fieldResponse   `json:"fields"`
		Variant       *string           `json:"presentation_variant"`
		Variants      []string          `json:"presentation_variants"`
	}
	decoder := json.NewDecoder(strings.NewReader(body))
	decoder.DisallowUnknownFields()
	requireNoError(t, decoder.Decode(&data))
	assertStandardLayoutSelection(t, data.Variant, data.Variants)
	if data.IsAuthor || !data.AuthorEnabled || !reflect.DeepEqual(data.Anonymous, []string{}) {
		t.Fatal("a draft without a recorded creator must preserve the type's default publication settings")
	}
	wantActions := map[string]bool{"adopt": false, "ready": false, "shared_ready": false, "publish": false, "unpublish": false}
	if data.ItemID != draftEditItem || data.Schema != "1" || data.Version != "1" || data.CurrentSchema != "2" ||
		!reflect.DeepEqual(data.Actions, wantActions) || data.Published == nil || len(data.Published) != 0 ||
		data.ReadyLocales == nil || len(data.ReadyLocales) != 0 {
		t.Fatalf("unexpected pinned schema or field subset: %s", body)
	}
	wantFields := []fieldResponse{{
		FieldID: draftHeadline, Key: "headline", Kind: editorStringKind, Scope: "shared", Visibility: "public", Editable: true,
		Config: map[string]int{}, Labels: map[string]map[string]string{"pl": {"label": "Zmieniony nagłówek"}},
	}}
	if !reflect.DeepEqual(data.Fields, wantFields) {
		t.Fatalf("expected old semantic constraints and current label: %s", body)
	}
}

func assertStandardLayoutSelection(t *testing.T, selected *string, available []string) {
	t.Helper()
	if selected == nil {
		t.Fatal("draft metadata omitted the selected layout")
	}
	if *selected != "" || !reflect.DeepEqual(available, []string{}) {
		t.Fatalf("expected the standard layout and an empty list of named layouts, got %q and %#v", *selected, available)
	}
}

func assertMetadataReadyGeneration(t *testing.T, f draftEditorFixture, read func() string) {
	t.Helper()
	_, err := f.owner.Exec(`INSERT INTO public.languages(code,name,native_name,direction,is_enabled)
 VALUES('pl','Polish','Polski','ltr',true) ON CONFLICT (code) DO UPDATE SET is_enabled=true`)
	requireNoError(t, err)
	_, err = f.owner.Exec(`INSERT INTO public.content_draft_locales(
 item_id,locale_code,ready_local_seq,ready_shared_seq,ready_schema_no,ready_locale_generation)
 SELECT d.item_id,l.code,1,d.shared_seq,d.schema_no,l.generation
 FROM public.content_drafts d CROSS JOIN public.languages l WHERE d.item_id=$1 AND l.code='pl'`, draftEditItem)
	requireNoError(t, err)
	var result struct {
		Ready []string `json:"ready_locales"`
	}
	requireNoError(t, json.Unmarshal([]byte(read()), &result))
	if !reflect.DeepEqual(result.Ready, []string{"pl"}) {
		t.Fatalf("initial ready locales: %v", result.Ready)
	}
	_, err = f.owner.Exec(`UPDATE public.languages SET is_enabled=false WHERE code='pl'`)
	requireNoError(t, err)
	_, err = f.owner.Exec(`UPDATE public.languages SET is_enabled=true WHERE code='pl'`)
	requireNoError(t, err)
	requireNoError(t, json.Unmarshal([]byte(read()), &result))
	if result.Ready == nil || len(result.Ready) != 0 {
		t.Fatalf("old language generation inherited readiness: %v", result.Ready)
	}
}

func reviseMetadataFixture(t *testing.T, f draftEditorFixture) {
	t.Helper()
	const freshField = "b1000000-0000-4000-8000-000000000081"
	ctx := context.Background()
	requireNoError(t, identity.WithWriteMutex(ctx, f.owner, func(ctx context.Context, tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO public.content_schemas(type_id,schema_no) SELECT id,2 FROM public.content_types WHERE id=$1`, draftEditorType)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO public.content_fields(type_id,field_id,key) VALUES($1,$2,'subtitle')`, draftEditorType, freshField)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,required,config)
 SELECT type_id,2,field_id,kind,scope,visibility,required,'{"max_length":100}'::jsonb FROM public.content_field_definitions WHERE type_id=$1 AND schema_no=1
 UNION ALL SELECT type_id,2,field_id,'string','shared','public',false,'{}'::jsonb FROM public.content_fields WHERE type_id=$1 AND field_id=$2`, draftEditorType, freshField)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `WITH revised AS (
 UPDATE public.content_schemas SET sealed=true WHERE type_id=$1 AND schema_no=2 RETURNING type_id)
 UPDATE public.content_types SET current_schema_no=2,version=2 WHERE id IN (SELECT type_id FROM revised)`, draftEditorType)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE public.content_fields SET display_labels='{"pl":{"label":"Zmieniony nagłówek"}}' WHERE type_id=$1 AND field_id=$2`, draftEditorType, draftHeadline)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO public.grant_fields(grant_id,type_id,field_id)
 SELECT id,type_id,$3 FROM public.role_grants WHERE role_id=$1 AND type_id=$2 AND operation='content.items.read'`, f.roleID, draftEditorType, freshField)
		return err
	}))
}
