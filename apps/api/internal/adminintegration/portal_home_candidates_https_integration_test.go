package adminintegration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	homePickerTypeID      = "b2000000-0000-4000-8000-000000000001"
	homePickerItemID      = "b2000000-0000-4000-8000-000000000002"
	firstCandidateID      = "b2100000-0000-4000-8000-000000000023"
	secondCandidateID     = "b2100000-0000-4000-8000-000000000024"
	homeCandidatesQuery   = "/api/v1/admin/portal-home/candidates?section=articles&language=PL"
	firstPublishedTitle   = "Warsztaty 100% po polsku"
	secondPublishedTitle  = "Spotkanie w bibliotece"
	outsideCandidateScope = "b2100000-0000-4000-8000-000000000001"
	otherLocaleCandidate  = "b2100000-0000-4000-8000-000000000021"
)

func TestAdminPortalHomeCandidatesHTTPSIntegration(t *testing.T) {
	f, articleType := newArticleAuthorFixture(t)
	prepareHomePickerFixture(t, f, articleType)
	server := newDraftTLSServer(t, f)
	read := func(filter string) identity.PublishedCandidatePage {
		t.Helper()
		var page identity.PublishedCandidatePage
		body := sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{path: homeCandidatesQuery + filter, status: http.StatusOK})
		requireNoError(t, json.Unmarshal([]byte(body), &page))
		return page
	}
	first := identity.PublishedCandidate{ItemID: firstCandidateID, Title: firstPublishedTitle, Slug: "candidate-23"}
	second := identity.PublishedCandidate{ItemID: secondCandidateID, Title: secondPublishedTitle, Slug: "candidate-24"}
	assertCandidatePage(t, read(""), []identity.PublishedCandidate{first, second})
	assertCandidatePage(t, read("&offset=1"), []identity.PublishedCandidate{second})
	assertCandidatePage(t, read("&q=WARSZTATY+100%25"), []identity.PublishedCandidate{first})
	assertCandidatePage(t, read("&item_id="+secondCandidateID), []identity.PublishedCandidate{second})
	assertCandidatePage(t, read("&q=Draft+only"), []identity.PublishedCandidate{})
	assertCandidatePage(t, read("&item_id="+outsideCandidateScope), []identity.PublishedCandidate{})
	assertCandidateDraftWrite(t, f, server)
	assertExistingHomeSelectionLocked(t, f, server)
	assertLargeHomeCandidatePages(t, f, articleType, read)

	for _, enabled := range []bool{false, true} {
		_, err := f.owner.Exec(`UPDATE public.languages SET is_enabled=$1 WHERE code='pl'`, enabled)
		requireNoError(t, err)
	}
	assertCandidatePage(t, read(""), []identity.PublishedCandidate{})
	_, err := f.owner.Exec(`DELETE FROM public.grant_fields WHERE type_id=$1 AND field_id=(
 SELECT field_id FROM public.content_fields WHERE type_id=$1 AND key='home_article_2')`, homePickerTypeID)
	requireNoError(t, err)
	sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{path: homeCandidatesQuery, status: http.StatusNotFound})
}

// Add the remaining published materials to this editor's assignments. The
// first page stays bounded and title search reaches beyond the first 1,000.
func assertLargeHomeCandidatePages(t *testing.T, f draftEditorFixture, articleType string, read func(string) identity.PublishedCandidatePage) {
	t.Helper()
	_, err := f.owner.Exec(`INSERT INTO public.content_item_assignments(item_id,user_id)
 SELECT id,$2 FROM public.content_items WHERE type_id=$1 AND id>$3::uuid`, articleType, f.userID, secondCandidateID)
	requireNoError(t, err)
	first := read("")
	if len(first.Items) != 20 || first.NextOffset == nil || *first.NextOffset != 20 {
		t.Fatalf("unexpected first page of published candidates: size %d, next %v", len(first.Items), first.NextOffset)
	}
	last := identity.PublishedCandidate{ItemID: "b2100000-0000-4000-8000-000000001024", Title: "Archiwum 1024", Slug: "candidate-1024"}
	assertCandidatePage(t, read("&offset=1000"), []identity.PublishedCandidate{last})
	assertCandidatePage(t, read("&q=Archiwum+1024"), []identity.PublishedCandidate{last})
}

func assertExistingHomeSelectionLocked(t *testing.T, f draftEditorFixture, server *httptest.Server) {
	t.Helper()
	var version int64
	var first, second, third string
	requireNoError(t, f.owner.QueryRow(`SELECT i.version,
 min(field_id::text) FILTER (WHERE key='home_article_1'), min(field_id::text) FILTER (WHERE key='home_article_2'),
 min(field_id::text) FILTER (WHERE key='home_article_3')
 FROM public.content_items i JOIN public.content_fields f ON i.type_id=f.type_id WHERE i.id=$1 GROUP BY i.version`, homePickerItemID).
		Scan(&version, &first, &second, &third))
	_, err := f.owner.Exec(`DELETE FROM public.content_item_assignments WHERE item_id=$1 AND user_id=$2`, firstCandidateID, f.userID)
	requireNoError(t, err)
	path := draftHTTPPrefix + "portal_home/" + homePickerItemID
	metadata := sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{path: path + "/schema", status: http.StatusOK})
	var projected content.DraftMetadata
	requireNoError(t, json.Unmarshal([]byte(metadata), &projected))
	if !reflect.DeepEqual(projected.HomeCurationLocks, map[string][]string{"pl": {"articles"}}) {
		t.Fatalf("expected a lock only on the Polish articles group: %v", projected.HomeCurationLocks)
	}
	draft := sendDraftRequest(t, server, http.MethodGet, f.actor.Token, draftHTTPRequest{path: path, status: http.StatusOK})
	if strings.Contains(draft, firstCandidateID) || strings.Contains(metadata, firstCandidateID) {
		t.Fatal("the draft or read-only hint exposed the restricted material")
	}
	clearPinsRequest := fmt.Sprintf(`{"expected_version":"%d","schema_no":"1",
 "locales":{"pl":{"values":{"home_articles_mode":{"kind":"enum","value":"latest"}}}},
 "relation_changes":[{"field_id":%q,"locale":"pl"},{"field_id":%q,"locale":"pl"},{"field_id":%q,"locale":"pl"}]}`,
		version, first, second, third)
	sendDraftPatch(t, server, f.actor.Token, draftHTTPRequest{path: path, body: clearPinsRequest, csrf: f.actor.CSRF, status: http.StatusForbidden})
	var preserved bool
	requireNoError(t, f.owner.QueryRow(`SELECT version=$2 AND EXISTS (SELECT FROM public.content_draft_relations
 WHERE item_id=$1 AND target_item_id=$3 AND locale_scope='pl') FROM public.content_items WHERE id=$1`, homePickerItemID, version, firstCandidateID).Scan(&preserved))
	if !preserved {
		t.Fatal("the request changed a group containing a restricted material")
	}
}

func assertCandidatePage(t *testing.T, page identity.PublishedCandidatePage, expected []identity.PublishedCandidate) {
	t.Helper()
	if !reflect.DeepEqual(page.Items, expected) || page.NextOffset != nil {
		t.Fatalf("unexpected candidate page: %+v, want items %+v and no following page", page, expected)
	}
}

func assertCandidateDraftWrite(t *testing.T, f draftEditorFixture, server *httptest.Server) {
	t.Helper()
	var first, second, third string
	requireNoError(t, f.owner.QueryRow(`SELECT
 min(field_id::text) FILTER (WHERE key='home_article_1'),
 min(field_id::text) FILTER (WHERE key='home_article_2'),
 min(field_id::text) FILTER (WHERE key='home_article_3')
 FROM public.content_fields WHERE type_id=$1`, homePickerTypeID).Scan(&first, &second, &third))
	write := func(target string, status int) string {
		t.Helper()
		body := fmt.Sprintf(`{"expected_version":"1","schema_no":"1",
 "locales":{"pl":{"values":{"home_articles_mode":{"kind":"enum","value":"manual"}}}},
 "relation_changes":[{"field_id":%q,"locale":"pl","target_item_id":%q},
 {"field_id":%q,"locale":"pl"},{"field_id":%q,"locale":"pl"}]}`, first, target, second, third)
		return sendDraftPatch(t, server, f.actor.Token, draftHTTPRequest{
			path: draftHTTPPrefix + "portal_home/" + homePickerItemID, body: body, csrf: f.actor.CSRF, status: status,
		})
	}
	write(outsideCandidateScope, http.StatusForbidden)
	var unavailable map[string]any
	requireNoError(t, json.Unmarshal([]byte(write(otherLocaleCandidate, http.StatusConflict)), &unavailable))
	if unavailable["code"] != "relation_unavailable" {
		t.Fatalf("wrong candidate availability error: %v", unavailable)
	}
	var untouched bool
	requireNoError(t, f.owner.QueryRow(`SELECT i.version=1
 AND NOT EXISTS(SELECT FROM public.content_draft_locales d WHERE d.item_id=i.id)
 AND NOT EXISTS(SELECT FROM public.content_draft_relations r WHERE r.item_id=i.id)
 FROM public.content_items i WHERE i.id=$1`, homePickerItemID).Scan(&untouched))
	if !untouched {
		t.Fatal("a forbidden or unavailable selection changed the draft")
	}
	write(firstCandidateID, http.StatusOK)
	var selected string
	requireNoError(t, f.owner.QueryRow(`SELECT target_item_id::text FROM public.content_draft_relations WHERE item_id=$1`, homePickerItemID).Scan(&selected))
	if selected != firstCandidateID {
		t.Fatalf("wrong candidate saved: %s", selected)
	}
}

func prepareHomePickerFixture(t *testing.T, f draftEditorFixture, articleType string) {
	t.Helper()
	ctx := context.Background()
	requireNoError(t, identity.WithWriteMutex(ctx, f.owner, func(ctx context.Context, tx *sql.Tx) error {
		if err := insertHomePickerSchema(ctx, tx, articleType); err != nil {
			return err
		}
		return insertPickerCandidates(ctx, tx, f.userID, articleType)
	}))
	grantPublicationFields(t, f.owner, f.roleID, homePickerTypeID, bootstrapOpRead, bootstrapAny)
	grantPublicationFields(t, f.owner, f.roleID, homePickerTypeID, bootstrapOpUpdate, bootstrapAny)
	_, err := f.owner.Exec(`DELETE FROM public.grant_fields f USING public.role_grants g
 WHERE f.grant_id=g.id AND g.role_id=$1 AND g.type_id=$2 AND g.operation=$3`, f.roleID, articleType, bootstrapOpRead)
	requireNoError(t, err)
	_, err = f.owner.Exec(`DELETE FROM public.role_grants WHERE role_id=$1 AND type_id=$2 AND operation=$3`, f.roleID, articleType, bootstrapOpRead)
	requireNoError(t, err)
	_, err = f.owner.Exec(`WITH grants AS (
 INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope) VALUES
 (gen_random_uuid(),$1,$3,'content',$2,'assigned'), (gen_random_uuid(),$1,$3,'content',$2,'any')
 RETURNING id,type_id,object_scope
 ) INSERT INTO public.grant_fields(grant_id,type_id,field_id)
 SELECT g.id,g.type_id,f.field_id FROM grants g
 JOIN public.content_fields f ON f.type_id=g.type_id
   AND f.key=CASE g.object_scope WHEN 'any' THEN 'body' ELSE 'title' END`, f.roleID, articleType, bootstrapOpRead)
	requireNoError(t, err)
}

func insertHomePickerSchema(ctx context.Context, tx *sql.Tx, articleType string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.content_types(id,key,route_namespace)
 VALUES($1,'portal_home','collection-portal-home')`, homePickerTypeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `WITH schema AS (
 INSERT INTO public.content_schemas(type_id,schema_no) VALUES($1,1) RETURNING type_id, schema_no
 ), fields AS (
 INSERT INTO public.content_fields(type_id,field_id,key)
 SELECT schema.type_id,gen_random_uuid(),k FROM schema CROSS JOIN
 unnest(ARRAY['home_articles_mode','home_article_1','home_article_2','home_article_3']) AS key(k)
 RETURNING type_id,field_id,key
 )
 INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,required,config,target_type_id)
 SELECT type_id,1,field_id, CASE WHEN key='home_articles_mode' THEN 'enum' ELSE 'relation' END,
 'localized','public',false,CASE WHEN key='home_articles_mode' THEN '{"codes":["latest","manual"]}'::jsonb ELSE '{}'::jsonb END,
 CASE WHEN key='home_articles_mode' THEN NULL::uuid ELSE $2::uuid END FROM fields`, homePickerTypeID, articleType); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE public.content_schemas SET sealed=true WHERE type_id=$1`, homePickerTypeID); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `WITH item AS (
 INSERT INTO public.content_items(id,type_id) VALUES($1,$2) RETURNING id,type_id
 ), draft AS (
 INSERT INTO public.content_drafts(item_id,type_id,schema_no) SELECT id,type_id,1 FROM item RETURNING item_id
 ) INSERT INTO public.portal_home(item_id) SELECT item_id FROM draft`, homePickerItemID, homePickerTypeID)
	return err
}

func insertPickerCandidates(ctx context.Context, tx *sql.Tx, userID, typeID string) error {
	if _, err := tx.ExecContext(ctx, `WITH items AS (
 INSERT INTO public.content_items(id,type_id)
 SELECT ('b2100000-0000-4000-8000-'||lpad(n::text,12,'0'))::uuid,$1
 FROM generate_series(1,1024) AS series(n) RETURNING id,type_id
 ), drafts AS (
 INSERT INTO public.content_drafts(item_id,type_id,schema_no)
 SELECT id,type_id,1 FROM items RETURNING item_id
 ), translations AS (
 INSERT INTO public.content_draft_locales(item_id,locale_code,scalar_values)
 SELECT item_id,'pl','{"title":"Draft only"}'::jsonb FROM drafts RETURNING item_id
 )
 INSERT INTO public.content_item_assignments(item_id,user_id)
 SELECT item_id,$2 FROM translations WHERE right(item_id::text,12)::int BETWEEN 21 AND 24`, typeID, userID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.content_routes(namespace,locale_code,slug,type_id,item_id)
 SELECT 'articles',CASE right(id::text,12)::int WHEN 21 THEN 'en' ELSE 'pl' END,'candidate-'||right(id::text,12)::int,type_id,id
 FROM public.content_items WHERE type_id=$1 AND right(id::text,12)::int <> 22`, typeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `WITH publication AS (
 INSERT INTO public.content_publications(id,item_id,type_id,schema_no,revision_no,shared_seq,shared_values,display_metadata)
 SELECT gen_random_uuid(),id,type_id,1,1,1,'{}'::jsonb,'{}'::jsonb
 FROM public.content_items WHERE type_id=$1 AND right(id::text,12)::int <> 22 RETURNING id,item_id
 )
 INSERT INTO public.content_publication_locales(publication_id,item_id,locale_code,scalar_values,locale_generation,slug)
 SELECT p.id,p.item_id,lang.code,jsonb_build_object('title', CASE right(p.item_id::text,12)::int
 WHEN 23 THEN $2::text WHEN 24 THEN $3::text ELSE 'Archiwum '||right(p.item_id::text,12)::int END),
 lang.generation,r.slug
 FROM publication p JOIN public.content_routes r ON r.item_id=p.item_id
 JOIN public.languages lang ON lang.code=r.locale_code`, typeID, firstPublishedTitle, secondPublishedTitle); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `WITH sealed AS (
 UPDATE public.content_publications SET sealed=true WHERE type_id=$1 RETURNING id,item_id
 ) UPDATE public.content_items i SET published_id=sealed.id FROM sealed WHERE i.id=sealed.item_id`, typeID)
	return err
}
