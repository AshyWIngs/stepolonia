package adminintegration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const singleRelationKind = "relation"
const linkedDraftField = "b1000000-0000-4000-8000-000000000082"

func TestAdminDraftRelationChangeHTTPSIntegration(t *testing.T) {
	f := newDraftEditorFixture(t)
	server := newDraftTLSServer(t, f)
	installDraftRelationFixture(t, f, draftEditorType, singleRelationKind)
	const path = draftEditorialPath + draftEditItem
	post := func(body string, status int) string {
		t.Helper()
		return sendDraftPatch(t, server, f.actor.Token, draftHTTPRequest{path: path, body: body, csrf: f.actor.CSRF, status: status})
	}
	relation := fmt.Sprintf(`{"field_id":%q,"target_item_id":%q}`, linkedDraftField, draftOtherItem)
	set := func(version int, changes string) string {
		return fmt.Sprintf(`{"expected_version":"%d","schema_no":"2","relation_changes":[%s]}`, version, changes)
	}
	post(set(1, relation), http.StatusForbidden)
	assertDraftEditState(t, f.owner, draftEditItem, 1, initialDraftHeadline, initialDraftNote)
	_, err := f.owner.Exec(`INSERT INTO public.content_item_assignments(user_id,item_id) VALUES($1,$2)`, f.userID, draftOtherItem)
	requireNoError(t, err)
	post(set(1, relation+","+relation), http.StatusBadRequest)
	assertDraftEditState(t, f.owner, draftEditItem, 1, initialDraftHeadline, initialDraftNote)
	response := post(set(1, relation), http.StatusOK)
	if !strings.Contains(response, draftOtherItem) || !strings.Contains(response, `"shared_ready_seq":null`) {
		t.Fatalf("written relation or readiness reset missing: %s", response)
	}
	assertDraftEditState(t, f.owner, draftEditItem, 2, initialDraftHeadline, initialDraftNote)

	// A loss of read access to the old target does not prevent explicitly
	// clearing the slot or reveal whether it previously held a target.
	_, err = f.owner.Exec(`DELETE FROM public.content_item_assignments WHERE item_id=$1 AND user_id=$2`, draftOtherItem, f.userID)
	requireNoError(t, err)
	clearRelation := fmt.Sprintf(`{"field_id":%q}`, linkedDraftField)
	post(set(2, clearRelation), http.StatusOK)
	post(set(3, clearRelation), http.StatusOK)
	assertDraftEditState(t, f.owner, draftEditItem, 4, initialDraftHeadline, initialDraftNote)
	var count int
	requireNoError(t, f.owner.QueryRow(`SELECT count(*) FROM public.content_draft_relations WHERE item_id=$1`, draftEditItem).Scan(&count))
	if count != 0 {
		t.Fatalf("relations remain after clearing: %d", count)
	}
}

func TestAdminOrderedSelectionHTTPSIntegration(t *testing.T) {
	f := newDraftEditorFixture(t)
	installDraftRelationFixture(t, f, draftEditorType, "relations")
	server := newDraftTLSServer(t, f)
	const path = draftEditorialPath + draftEditItem
	save := func(version string, ids []string, status int) string {
		t.Helper()
		type patch struct {
			Version string                 `json:"expected_version"`
			Schema  string                 `json:"schema_no"`
			Lists   []content.RelationList `json:"relation_lists"`
		}
		body, err := json.Marshal(patch{version, "2", []content.RelationList{{FieldID: linkedDraftField, ItemIDs: ids}}})
		requireNoError(t, err)
		return sendDraftPatch(t, server, f.actor.Token, draftHTTPRequest{path: path, body: string(body), csrf: f.actor.CSRF, status: status})
	}
	targets := []string{draftOtherItem, draftEditItem}
	save("1", targets, http.StatusForbidden)
	_, err := f.owner.Exec(`INSERT INTO public.content_item_assignments(user_id,item_id) VALUES($1,$2)`, f.userID, draftOtherItem)
	requireNoError(t, err)
	save("1", targets, http.StatusForbidden)
	grantAssignedSelectionTitles(t, f)
	assertDraftSelection(t, save("1", targets, http.StatusOK), targets)
	save("1", []string{}, http.StatusConflict)
	save("2", []string{draftOtherItem, draftOtherItem}, http.StatusBadRequest)
	_, err = f.owner.Exec(`DELETE FROM public.content_item_assignments WHERE user_id=$1 AND item_id=$2`, f.userID, draftOtherItem)
	requireNoError(t, err)
	assertDraftSelection(t, sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{path: path, status: http.StatusOK}), []string{draftEditItem})
	save("2", []string{}, http.StatusForbidden)
	assertDraftEditState(t, f.owner, draftEditItem, 2, initialDraftHeadline, initialDraftNote)
}

func assertDraftSelection(t *testing.T, response string, want []string) {
	t.Helper()
	var draft struct {
		RelationLists []content.RelationList `json:"relation_lists"`
		Relations     []json.RawMessage      `json:"relations"`
	}
	requireNoError(t, json.Unmarshal([]byte(response), &draft))
	if len(draft.RelationLists) != 1 || draft.RelationLists[0].FieldID != linkedDraftField || !slices.Equal(draft.RelationLists[0].ItemIDs, want) || len(draft.Relations) != 0 {
		t.Fatal("unexpected readable selection", draft)
	}
}

func grantAssignedSelectionTitles(t *testing.T, f draftEditorFixture) {
	t.Helper()
	_, err := f.owner.Exec(`INSERT INTO public.grant_fields(grant_id,type_id,field_id)
 SELECT g.id,g.type_id,field.field_id FROM public.role_grants g JOIN public.content_fields field ON field.type_id=g.type_id
 WHERE g.type_id=$1 AND g.role_id=$2 AND g.operation=$3 AND g.object_scope='assigned' AND field.key='title'`, draftEditorType, f.roleID, bootstrapOpRead)
	requireNoError(t, err)
	// The other item remains readable after its assignment is removed, but its title does not.
	_, err = f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 VALUES(gen_random_uuid(),$1,$2,'content',$3,'any')`, f.roleID, bootstrapOpRead, draftEditorType)
	requireNoError(t, err)
}

func TestAdminDraftRelationTargetMetadataHTTPSIntegration(t *testing.T) {
	f := newDraftEditorFixture(t)
	targetTypeID := fixtureEventCollection(t, f.owner)
	installDraftRelationFixture(t, f, targetTypeID, singleRelationKind)
	server := newDraftTLSServer(t, f)
	readTarget := func() string {
		t.Helper()
		body := sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{
			path: draftEditorialPath + draftEditItem + "/schema", status: http.StatusOK,
		})
		var metadata content.DraftMetadata
		requireNoError(t, json.Unmarshal([]byte(body), &metadata))
		for _, field := range metadata.Fields {
			if field.FieldID == linkedDraftField {
				return field.RelationTarget
			}
		}
		t.Fatal("readable relation field is missing")
		return ""
	}
	if readTarget() != "" {
		t.Fatal("metadata exposed a collection outside the actor's read scope")
	}
	_, err := f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 VALUES(gen_random_uuid(),$1,'content.items.read','content',$2,'assigned')`, f.roleID, targetTypeID)
	requireNoError(t, err)
	if readTarget() != publicationEventType {
		t.Fatal("metadata did not expose the readable relation collection")
	}
}

func installDraftRelationFixture(t *testing.T, f draftEditorFixture, targetTypeID, kind string) {
	t.Helper()
	requireNoError(t, identity.WithWriteMutex(context.Background(), f.owner, func(ctx context.Context, tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `WITH schema AS (
 INSERT INTO public.content_schemas(type_id,schema_no) VALUES($1,2) RETURNING type_id,schema_no
 ), field AS (
 INSERT INTO public.content_fields(type_id,field_id,key) SELECT type_id,$2::uuid,'related_draft' FROM schema RETURNING type_id,field_id
 )
 INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,required,target_type_id)
 SELECT type_id,2,field_id,$4,'shared','public',false,$3::uuid FROM field`, draftEditorType, linkedDraftField, targetTypeID, kind); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,required,config)
 SELECT type_id,2,field_id,kind,scope,visibility,required,config FROM public.content_field_definitions WHERE type_id=$1 AND schema_no=1`, draftEditorType); err != nil {
			return err
		}
		if kind == "relations" {
			if _, err := tx.ExecContext(ctx, `WITH field AS (
 INSERT INTO public.content_fields(type_id,field_id,key) VALUES($1,gen_random_uuid(),'title') RETURNING type_id,field_id)
 INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,required)
 SELECT type_id,2,field_id,'string','localized','public',false FROM field`, draftEditorType); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `WITH sealed AS (
 UPDATE public.content_schemas SET sealed=true WHERE type_id=$1 AND schema_no=2 RETURNING type_id,schema_no
 )
 UPDATE public.content_drafts d SET schema_no=s.schema_no,shared_ready_seq=d.shared_seq
 FROM sealed s WHERE d.type_id=s.type_id AND d.item_id=$2`, draftEditorType, draftEditItem); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `WITH read_grant AS (
 UPDATE public.role_grants SET object_scope='assigned' WHERE role_id=$1 AND type_id=$2 AND operation='content.items.read'
 RETURNING id,type_id
 )
 INSERT INTO public.grant_fields(grant_id,type_id,field_id)
 SELECT id,type_id,$3::uuid FROM read_grant
 UNION ALL SELECT id,type_id,$3::uuid FROM public.role_grants WHERE role_id=$1 AND type_id=$2 AND operation='content.items.update' AND object_scope='assigned'`, f.roleID, draftEditorType, linkedDraftField)
		return err
	}))
}
