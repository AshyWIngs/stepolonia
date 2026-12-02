package adminintegration

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

func TestAdminPublicationMetadataHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationArticleType, publicationArticlesNamespace)
	_, err := f.owner.Exec("UPDATE public.languages SET is_enabled=true WHERE code=$1", "en")
	requireNoError(t, err)
	first := f.prepareDraft(t)
	path := draftHTTPPrefix + f.typeKey + "/" + first
	const englishPatch = `{"expected_version":"5","schema_no":"1","locales":{"en":{"values":{
		"title":{"kind":"string","value":"Community workshop"},
		"slug":{"kind":"string","value":"community-workshop"},
		"body":{"kind":"markdown","value":"Join the community workshop."}}}}}`
	f.command(t, f.author, first, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, first, localeReadyCommand, localeReadyBody, http.StatusOK)
	f.command(t, f.publisher, first, publishCommand, `{"expected_version":"4","schema_no":"1","intended_locales":["pl"],"public_publisher_name":"Dyżur redakcji"}`, http.StatusOK)
	polish := readPolishPublicationMetadata(t, f)
	if polish.PublicPublisherName != "Dyżur redakcji" || polish.PublishedAt.IsZero() {
		t.Fatalf("incorrect public credit: %#v", polish)
	}

	sendDraftPatch(t, f.server, f.author.Token, draftHTTPRequest{path, englishPatch, f.author.CSRF, http.StatusOK})
	f.command(t, f.author, first, localeReadyCommand, `{"expected_version":"6","schema_no":"1","locale":"en"}`, http.StatusOK)
	var roleID string
	requireNoError(t, f.owner.QueryRow(`SELECT m.role_id::text FROM public.user_roles m JOIN public.users u ON u.id=m.user_id
WHERE u.login_key='writer@example.test'`).Scan(&roleID))
	grantPublicationFields(t, f.owner, roleID, f.typeID, "content.items.publish", bootstrapAssigned)
	f.command(t, f.author, first, publishCommand, `{"expected_version":"7","schema_no":"1","intended_locales":["en"]}`, http.StatusOK)
	current := readPolishPublicationMetadata(t, f)
	if current.PublicationID == polish.PublicationID || !current.PublishedAt.Equal(polish.PublishedAt) || current.PublicPublisherName != polish.PublicPublisherName {
		t.Fatal("publishing the English translation changed the attribution of its retained Polish counterpart")
	}
	read := func(query string, status int) string {
		t.Helper()
		return sendDraftRequest(t, f.server, http.MethodGet, f.author.Token, draftHTTPRequest{
			path: draftHTTPPrefix + f.typeKey + query, status: status,
		})
	}
	body := read("?publication_order=newest&published_from="+url.QueryEscape(polish.PublishedAt.Format(time.RFC3339Nano)), http.StatusOK)
	var drafts identity.DraftPage
	requireNoError(t, json.Unmarshal([]byte(body), &drafts))
	if len(drafts.Items) != 1 || drafts.Items[0].ItemID != first {
		t.Fatalf("inclusive publication filter excluded the matching draft: %s", body)
	}
	history := drafts.Items[0].PublishedTranslations
	if len(history) != 2 || history["pl"].PublisherLogin != "publisher@example.test" || history["en"].PublisherLogin != "writer@example.test" ||
		!history["pl"].PublishedAt.Equal(polish.PublishedAt) || !history["en"].PublishedAt.After(polish.PublishedAt) {
		t.Fatalf("incorrect private publication metadata: %s", body)
	}
	assertDraftListPage(t, read("?published_before="+url.QueryEscape(polish.PublishedAt.Format(time.RFC3339Nano)), http.StatusOK), nil)
	body = read("?"+publicationWindowQuery(polish.PublishedAt, polish.PublishedAt.Add(time.Nanosecond)), http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(body), &drafts))
	if len(drafts.Items) != 1 || drafts.Items[0].ItemID != first {
		t.Fatalf("fractional upper bound excluded the matching draft: %s", body)
	}
	assertDraftListPage(t, read("?"+publicationWindowQuery(polish.PublishedAt.Add(time.Nanosecond), polish.PublishedAt.Add(time.Microsecond)), http.StatusOK), nil)
	read("?published_from=invalid", http.StatusBadRequest)
	verifyPublicPublicationOrder(t, f, first, polish.PublishedAt)
}

func verifyPublicPublicationOrder(t *testing.T, f publicationFixture, first string, publishedAt time.Time) {
	t.Helper()
	second := f.prepareDraft(t)
	f.command(t, f.author, second, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, second, localeReadyCommand, localeReadyBody, http.StatusOK)
	f.command(t, f.publisher, second, publishCommand, `{"expected_version":"4","schema_no":"1","intended_locales":["pl"],"allocate_slug":true}`, http.StatusOK)
	read := func(query string, status int) content.PublicPage {
		t.Helper()
		return readPublicPublicationPage(t, f, query, status)
	}
	oldest := read("publication_order=oldest&limit=1", http.StatusOK)
	if len(oldest.Items) != 1 || oldest.Items[0].ItemID != first || oldest.NextOffset == nil || *oldest.NextOffset != 1 {
		t.Fatalf("unexpected ascending page: %+v", oldest)
	}
	next := read("publication_order=oldest&limit=1&offset=1", http.StatusOK)
	newest := read("publication_order=newest&limit=1", http.StatusOK)
	if len(next.Items) != 1 || next.Items[0].ItemID != second || len(newest.Items) != 1 || newest.Items[0].ItemID != second {
		t.Fatal("timestamp sort and pagination disagree")
	}
	bounded := read(publicationWindowQuery(publishedAt, next.Items[0].PublishedAt), http.StatusOK)
	if len(bounded.Items) != 1 || bounded.Items[0].ItemID != first {
		t.Fatal("publication window did not apply its exact bounds")
	}
	read("published_from=2026-12-01T10%3A00%3A00%2C5Z", http.StatusBadRequest)
	exclusive := read(publicationWindowQuery(publishedAt, publishedAt.Add(time.Nanosecond)), http.StatusOK)
	empty := read(publicationWindowQuery(publishedAt.Add(time.Nanosecond), publishedAt.Add(time.Microsecond)), http.StatusOK)
	if len(exclusive.Items) != 1 || exclusive.Items[0].ItemID != first || len(empty.Items) != 0 {
		t.Fatal("sub-microsecond publication bounds changed the filter membership")
	}
}

func readPublicPublicationPage(t *testing.T, f publicationFixture, query string, status int) content.PublicPage {
	t.Helper()
	response, err := f.server.Client().Get(f.server.URL + "/api/v1/content/" + f.typeKey + "?language=pl&" + query)
	requireNoError(t, err)
	defer func() { _ = response.Body.Close() }()
	raw, err := io.ReadAll(response.Body)
	requireNoError(t, err)
	if response.StatusCode != status || strings.Contains(string(raw), "publisher_login") || strings.Contains(string(raw), "publisher_id") {
		t.Fatalf("unexpected public list response: %d %s", response.StatusCode, raw)
	}
	var page content.PublicPage
	if status == http.StatusOK {
		requireNoError(t, json.Unmarshal(raw, &page))
	}
	return page
}

func publicationWindowQuery(from, before time.Time) string {
	return url.Values{"published_from": {from.Format(time.RFC3339Nano)}, "published_before": {before.Format(time.RFC3339Nano)}}.Encode()
}

func readPolishPublicationMetadata(t *testing.T, f publicationFixture) content.PublicItem {
	t.Helper()
	body := f.public(t, http.StatusOK)
	for _, private := range []string{"publisher_login", "publisher_id", "@example.test"} {
		if strings.Contains(body, private) {
			t.Fatalf("private publisher data leaked in public content: %s", body)
		}
	}
	var item content.PublicItem
	requireNoError(t, json.Unmarshal([]byte(body), &item))
	return item
}
