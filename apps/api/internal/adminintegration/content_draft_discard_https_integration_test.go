package adminintegration

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const discardCommand = "discard"
const discardDraftVersionOne = `{"expected_version":"1"}`
const discardDraftVersionTwo = `{"expected_version":"2"}`

func TestAdminDiscardDraftHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationEventType, publicationEventsNamespace)
	itemID := f.prepareDraft(t)
	path := draftHTTPPrefix + f.typeKey + "/" + itemID
	withdraw := func(actor identity.AuthRequest, version string, want int) string {
		return f.command(t, actor, itemID, discardCommand, version, want)
	}
	grantAssignedCreatorDiscard(t, f, itemID)
	assertDiscardHint(t, f, itemID, true)
	noCSRF := f.author
	noCSRF.CSRF = ""
	withdraw(noCSRF, discardDraftVersionTwo, http.StatusForbidden)
	assertPublicationProblem(t, withdraw(f.author, discardDraftVersionOne, http.StatusConflict), stalePublicationCode)
	sendDraftRequest(t, f.server, http.MethodPost, f.author.Token, draftHTTPRequest{
		draftHTTPPrefix + "article/" + itemID + "/" + discardCommand, discardDraftVersionTwo, f.author.CSRF, http.StatusNotFound,
	})

	// Create access cannot discard an existing draft, even with an assignment.
	_, err := f.owner.Exec(`INSERT INTO public.content_item_assignments(user_id,item_id)
 SELECT user_id,$2 FROM public.user_roles WHERE role_id=(
 SELECT role_id FROM public.role_grants WHERE id=$1)`, f.publisherGrant, itemID)
	requireNoError(t, err)
	_, err = f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 SELECT gen_random_uuid(),role_id,'content.items.create','content',type_id,'type'
 FROM public.role_grants WHERE id=$1`, f.publisherGrant)
	requireNoError(t, err)
	withdraw(f.publisher, discardDraftVersionTwo, http.StatusNotFound)
	_, err = f.owner.Exec(`DELETE FROM public.content_item_assignments a USING public.content_items i
 WHERE a.item_id=i.id AND a.user_id=i.author_id AND i.id=$1`, itemID)
	requireNoError(t, err)
	withdraw(f.author, discardDraftVersionTwo, http.StatusNotFound)

	// A delegated item-scoped discard grant can remove the same assigned draft.
	_, err = f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 SELECT gen_random_uuid(),role_id,'content.items.discard_draft','content',type_id,'assigned'
 FROM public.role_grants WHERE id=$1`, f.publisherGrant)
	requireNoError(t, err)
	_, err = f.owner.Exec(`INSERT INTO public.content_images(id,item_id,type_id,field_id,locale_scope,media_type,raster_bytes,digest)
 SELECT gen_random_uuid(),$1,type_id,field_id,'pl','image/png',decode('aa','hex'),decode(repeat('ab',32),'hex')
 FROM public.content_fields WHERE type_id=$2 AND key='body'`, itemID, f.typeID)
	requireNoError(t, err)
	withdraw(f.publisher, discardDraftVersionTwo, http.StatusNoContent)
	withdraw(f.publisher, discardDraftVersionTwo, http.StatusNotFound)
	sendDraftRequest(t, f.server, http.MethodGet, f.author.Token, draftHTTPRequest{path: path, status: http.StatusNotFound})
	assertDraftDiscarded(t, f, itemID)

	own := f.prepareDraft(t)
	f.command(t, f.author, own, discardCommand, discardDraftVersionTwo, http.StatusNoContent)
	list := sendDraftRequest(t, f.server, http.MethodGet, f.author.Token, draftHTTPRequest{
		path: draftHTTPPrefix + f.typeKey + "?item_id=" + own, status: http.StatusOK,
	})
	assertDraftListPage(t, list, nil)
	assertDraftDiscarded(t, f, own)
	assertDiscardDatabasePrivileges(t, f)
}

func TestAdminDiscardDraftDeniesCreateOnlyHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationEventType, publicationEventsNamespace)
	itemID := f.prepareDraft(t)
	assertDiscardHint(t, f, itemID, false)
	f.command(t, f.author, itemID, discardCommand, discardDraftVersionTwo, http.StatusNotFound)
	assertDraftEdit := observePublication(t, f.owner, itemID)
	if assertDraftEdit.version != 2 || assertDraftEdit.snapshots != 0 {
		t.Fatalf("unauthorized discard changed the draft: %+v", assertDraftEdit)
	}
}

func TestAdminDiscardDraftPreservesPublicationHistoryHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationEventType, publicationEventsNamespace)
	itemID := f.prepareDraft(t)
	grantAssignedCreatorDiscard(t, f, itemID)
	f.command(t, f.author, itemID, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, itemID, localeReadyCommand, localeReadyBody, http.StatusOK)
	f.command(t, f.publisher, itemID, publishCommand, publishBody, http.StatusOK)
	grantFixtureUnpublish(t, f)
	f.command(t, f.publisher, itemID, unpublishCommand, translationCommandVersion(5), http.StatusOK)
	assertDiscardHint(t, f, itemID, false)
	response := f.command(t, f.author, itemID, discardCommand, `{"expected_version":"6"}`, http.StatusConflict)
	assertPublicationProblem(t, response, "draft_has_publication")
	observed := observePublication(t, f.owner, itemID)
	if observed.pointer != "" || observed.version != 6 || observed.snapshots != 1 {
		t.Fatalf("discard attempt altered publication history: %+v", observed)
	}
}

func TestAdminDiscardDraftRejectsIncomingDependencyHTTPSIntegration(t *testing.T) {
	f := newDraftEditorFixture(t)
	installDraftRelationFixture(t, f, draftEditorType, singleRelationKind)
	server := newDraftTLSServer(t, f)
	_, err := f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 VALUES(gen_random_uuid(),$1,'content.items.discard_draft','content',$2,'assigned')`, f.roleID, draftEditorType)
	requireNoError(t, err)
	_, err = f.owner.Exec(`UPDATE public.content_item_assignments SET item_id=$1
 WHERE item_id=$2 AND user_id=$3`, draftOtherItem, draftEditItem, f.userID)
	requireNoError(t, err)
	const rawRelation = `INSERT INTO public.content_draft_relations(item_id,type_id,schema_no,field_id,target_type_id,target_item_id)
 VALUES($1,$2,2,$3,$2,$4)`
	_, err = f.owner.Exec(rawRelation, draftEditItem, draftEditorType, linkedDraftField, draftOtherItem)
	requireNoError(t, err)
	const discardPath = draftEditorialPath + draftOtherItem + "/" + discardCommand
	response := sendDraftRequest(t, server, http.MethodPost, f.actor.Token, draftHTTPRequest{discardPath, discardDraftVersionOne, f.actor.CSRF, http.StatusConflict})
	assertPublicationProblem(t, response, "draft_in_use")
	if strings.Contains(response, draftEditItem) || strings.Contains(response, initialDraftHeadline) {
		t.Fatal("discard response disclosed an unreadable item")
	}
	_, err = f.owner.Exec(`DELETE FROM public.content_draft_relations WHERE item_id=$1`, draftEditItem)
	requireNoError(t, err)
	sendDraftRequest(t, server, http.MethodPost, f.actor.Token, draftHTTPRequest{discardPath, discardDraftVersionOne, f.actor.CSRF, http.StatusNoContent})
	_, err = f.owner.Exec(rawRelation, draftEditItem, draftEditorType, linkedDraftField, draftOtherItem)
	if err == nil {
		t.Fatal("the database accepted a new relation to a discarded draft")
	}
}

func TestAdminDiscardDraftRacesPublicationHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationEventType, publicationEventsNamespace)
	itemID := f.prepareDraft(t)
	grantAssignedCreatorDiscard(t, f, itemID)
	f.command(t, f.author, itemID, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, itemID, localeReadyCommand, localeReadyBody, http.StatusOK)
	path := f.server.URL + draftHTTPPrefix + f.typeKey + "/" + itemID + "/"
	publish := makeDraftRaceRequest(t, f, f.publisher, path+publishCommand, publishBody)
	discard := makeDraftRaceRequest(t, f, f.author, path+discardCommand, `{"expected_version":"4"}`)
	type result struct {
		status int
		err    error
	}
	start := make(chan struct{})
	call := func(request *http.Request) <-chan result {
		results := make(chan result, 1)
		go func() {
			<-start
			response, err := f.server.Client().Do(request)
			if err != nil {
				results <- result{err: err}
				return
			}
			_ = response.Body.Close()
			results <- result{status: response.StatusCode}
		}()
		return results
	}
	published, discarded := call(publish), call(discard)
	close(start)
	p, d := <-published, <-discarded
	requireNoError(t, p.err)
	requireNoError(t, d.err)
	var version, snapshots int
	var publishedPointer, tombstone bool
	requireNoError(t, f.owner.QueryRow(`SELECT i.version,i.published_id IS NOT NULL,i.discarded_at IS NOT NULL,
 (SELECT count(*) FROM public.content_publications p WHERE p.item_id=i.id)
 FROM public.content_items i WHERE i.id=$1`, itemID).Scan(&version, &publishedPointer, &tombstone, &snapshots))
	if version != 5 {
		t.Fatalf("expected one commit, item version is %d", version)
	}
	switch d.status {
	case http.StatusNoContent:
		if p.status != http.StatusNotFound || snapshots != 0 || publishedPointer || !tombstone {
			t.Fatalf("discard won with publish status %d, snapshots %d, pointer %t, tombstone %t", p.status, snapshots, publishedPointer, tombstone)
		}
	case http.StatusConflict:
		if p.status != http.StatusOK || snapshots != 1 || !publishedPointer || tombstone {
			t.Fatalf("publish won with status %d, snapshots %d, pointer %t, tombstone %t", p.status, snapshots, publishedPointer, tombstone)
		}
	default:
		t.Fatalf("unexpected discard status %d", d.status)
	}
}

func grantAssignedCreatorDiscard(t *testing.T, f publicationFixture, itemID string) {
	t.Helper()
	_, err := f.owner.Exec(`INSERT INTO public.role_grants(id,role_id,operation,scope,type_id,object_scope)
 SELECT gen_random_uuid(),m.role_id,'content.items.discard_draft','content',i.type_id,'assigned'
 FROM public.content_items i JOIN public.user_roles m ON m.user_id=i.author_id WHERE i.id=$1`, itemID)
	requireNoError(t, err)
}

func makeDraftRaceRequest(t *testing.T, f publicationFixture, actor identity.AuthRequest, path, payload string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, path, strings.NewReader(payload))
	requireNoError(t, err)
	setAuthHTTPHeaders(req, f.server.URL, actor.CSRF)
	req.AddCookie(&http.Cookie{Name: authFullSessionCookie, Value: actor.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	return req
}

func assertDiscardHint(t *testing.T, f publicationFixture, itemID string, want bool) {
	t.Helper()
	result := sendDraftRequest(t, f.server, http.MethodGet, f.author.Token, draftHTTPRequest{
		path: draftHTTPPrefix + f.typeKey + "/" + itemID + "/schema", status: http.StatusOK,
	})
	var metadata content.DraftMetadata
	requireNoError(t, json.Unmarshal([]byte(result), &metadata))
	if metadata.Actions.Discard != want {
		t.Fatalf("discard hint = %t, want %t", metadata.Actions.Discard, want)
	}
}

func assertDraftDiscarded(t *testing.T, f publicationFixture, itemID string) {
	t.Helper()
	var discarded bool
	requireNoError(t, f.owner.QueryRow(`SELECT i.discarded_at IS NOT NULL AND i.version=3
 AND NOT EXISTS (SELECT 1 FROM public.content_drafts d WHERE d.item_id=i.id)
 AND NOT EXISTS (SELECT 1 FROM public.content_draft_locales l WHERE l.item_id=i.id)
 AND NOT EXISTS (SELECT 1 FROM public.content_item_assignments a WHERE a.item_id=i.id)
 AND NOT EXISTS (SELECT 1 FROM public.content_images b WHERE b.item_id=i.id)
 AND (SELECT count(*) FROM public.security_audit a WHERE a.target_id=i.id
 AND a.operation='content.draft_discarded' AND a.result='success')=1
 FROM public.content_items i WHERE i.id=$1`, itemID).Scan(&discarded))
	if !discarded {
		t.Fatal("discard did not retain the identity, scrub the draft or commit its audit")
	}
	_, err := f.owner.Exec(`INSERT INTO public.content_drafts(item_id,type_id,schema_no) VALUES($1,$2,1)`, itemID, f.typeID)
	if err == nil {
		t.Fatal("the database accepted a new draft for a discarded identity")
	}
}

func assertDiscardDatabasePrivileges(t *testing.T, f publicationFixture) {
	t.Helper()
	var restricted bool
	requireNoError(t, f.owner.QueryRow(`SELECT
 pg_catalog.has_function_privilege('sp_publisher','public.discard_content_draft(uuid,bigint)','EXECUTE')
 AND NOT pg_catalog.has_function_privilege('sp_security','public.discard_content_draft(uuid,bigint)','EXECUTE')
 AND NOT pg_catalog.has_function_privilege('sp_publication_test_reader','public.discard_content_draft(uuid,bigint)','EXECUTE')
 AND NOT pg_catalog.has_column_privilege('sp_publisher','public.content_items','discarded_at','UPDATE')`).Scan(&restricted))
	if !restricted {
		t.Fatal("the discard routine or tombstone column has unexpected database privileges")
	}
	for _, command := range []string{
		"SET LOCAL SESSION AUTHORIZATION sp_publisher",
		"SET LOCAL SESSION AUTHORIZATION sp_security",
		"SET LOCAL SESSION AUTHORIZATION sp_publication_test_reader",
	} {
		func() {
			tx, err := f.owner.BeginTx(context.Background(), nil)
			requireNoError(t, err)
			defer func() { _ = tx.Rollback() }()
			_, err = tx.Exec(command)
			requireNoError(t, err)
			_, err = tx.Exec(`SELECT public.discard_content_draft('00000000-0000-4000-8000-000000000099',1)`)
			assertSQLState(t, err, "42501")
		}()
	}
}
