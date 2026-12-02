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
	const englishPatch = `{"expected_version":"5","schema_no":"1","anonymous_by_locale":{"en":true},"locales":{"en":{"values":{
		"title":{"kind":"string","value":"Community workshop"},
		"slug":{"kind":"string","value":"community-workshop"},
		"body":{"kind":"markdown","value":"Join the community workshop."}}}}}`
	f.command(t, f.author, first, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, first, localeReadyCommand, localeReadyBody, http.StatusOK)
	f.command(t, f.publisher, first, publishCommand, publishBody, http.StatusOK)
	polish := readPolishPublicationMetadata(t, f)
	if polish.Author == nil || polish.Author.Login != fixtureDraftCreatorLogin || polish.Author.ProfileID == "" || polish.PublishedAt.IsZero() {
		t.Fatalf("incorrect public credit: %#v", polish)
	}

	sendDraftPatch(t, f.server, f.author.Token, draftHTTPRequest{path, englishPatch, f.author.CSRF, http.StatusOK})
	f.command(t, f.author, first, localeReadyCommand, `{"expected_version":"6","schema_no":"1","locale":"en"}`, http.StatusOK)
	f.command(t, f.publisher, first, publishCommand, `{"expected_version":"7","schema_no":"1","intended_locales":["en"],"anonymous_by_locale":{"en":false}}`, http.StatusForbidden)
	var roleID string
	requireNoError(t, f.owner.QueryRow(`SELECT m.role_id::text FROM public.user_roles m JOIN public.users u ON u.id=m.user_id
WHERE u.login_key=$1`, fixtureDraftCreatorLogin).Scan(&roleID))
	grantPublicationFields(t, f.owner, roleID, f.typeID, "content.items.publish", bootstrapAssigned)
	mixed := f.command(t, f.author, first, publishCommand, `{"expected_version":"7","schema_no":"1","intended_locales":["en"]}`, http.StatusConflict)
	if !strings.Contains(mixed, "translation_anonymity_conflict") {
		t.Fatal("mixed attribution did not explain the conflict")
	}
	f.command(t, f.author, first, publishCommand, `{"expected_version":"7","schema_no":"1","intended_locales":["en"],"anonymous_by_locale":{"en":false}}`, http.StatusOK)
	current := readPolishPublicationMetadata(t, f)
	if current.PublicationID == polish.PublicationID || !current.PublishedAt.Equal(polish.PublishedAt) || current.Author == nil || *current.Author != *polish.Author {
		t.Fatal("publishing the English translation changed the attribution of its retained Polish counterpart")
	}
	verifyDraftPublicationDates(t, f, first, polish.PublishedAt)
	verifyPublicPublicationOrder(t, f, first, polish.PublishedAt)
	verifyProfileVisibility(t, f, polish)
}

func TestAdminUnpublishedTranslationAnonymityHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationArticleType, publicationArticlesNamespace)
	_, err := f.owner.Exec("UPDATE public.languages SET is_enabled=true WHERE code=$1", "en")
	requireNoError(t, err)
	item := f.prepareDraft(t)
	path := draftHTTPPrefix + f.typeKey + "/" + item
	// The creator withholds their identity on Polish before either translation has been published.
	sendDraftPatch(t, f.server, f.author.Token, draftHTTPRequest{path, `{"expected_version":"2","schema_no":"1","anonymous_by_locale":{"pl":true},"locales":{"en":{"values":{
    "title":{"kind":"string","value":"Private workshop"},"slug":{"kind":"string","value":"private-workshop"},"body":{"kind":"markdown","value":"Workshop notes."}}}}}`, f.author.CSRF, http.StatusOK})
	f.command(t, f.author, item, sharedReadyCommand, `{"expected_version":"3","schema_no":"1"}`, http.StatusOK)
	f.command(t, f.author, item, localeReadyCommand, `{"expected_version":"4","schema_no":"1","locale":"en"}`, http.StatusOK)
	named := `{"expected_version":"5","schema_no":"1","intended_locales":["en"]}`
	denied := f.command(t, f.publisher, item, publishCommand, named, http.StatusConflict)
	if !strings.Contains(denied, "translation_anonymity_conflict") {
		t.Fatal("unpublished sibling anonymity could be bypassed")
	}
	readPublicEndpoint(t, f, "/api/v1/content/article/private-workshop?language=en", http.StatusNotFound)
	f.command(t, f.publisher, item, publishCommand, `{"expected_version":"5","schema_no":"1","intended_locales":["en"],"anonymous_by_locale":{"en":true}}`, http.StatusOK)
	body := readPublicEndpoint(t, f, "/api/v1/content/article/private-workshop?language=en", http.StatusOK)
	if strings.Contains(body, fixtureDraftCreatorLogin) || strings.Contains(body, "profile_id") {
		t.Fatal("private creator or profile exposed")
	}
	// After removal, publishing starts from an empty candidate. The Polish draft still protects the material.
	var moderatorRole string
	requireNoError(t, f.owner.QueryRow("SELECT role_id::text FROM public.role_grants WHERE id=$1", f.publisherGrant).Scan(&moderatorRole))
	grantPublicationFields(t, f.owner, moderatorRole, f.typeID, "content.items.unpublish", bootstrapAny)
	f.command(t, f.publisher, item, "unpublish", `{"expected_version":"6","schema_no":"1"}`, http.StatusOK)
	sendDraftPatch(t, f.server, f.author.Token, draftHTTPRequest{path, `{"expected_version":"7","schema_no":"1","anonymous_by_locale":{"en":false}}`, f.author.CSRF, http.StatusOK})
	f.command(t, f.author, item, sharedReadyCommand, `{"expected_version":"8","schema_no":"1"}`, http.StatusOK)
	f.command(t, f.author, item, localeReadyCommand, `{"expected_version":"9","schema_no":"1","locale":"en"}`, http.StatusOK)
	f.command(t, f.publisher, item, publishCommand, `{"expected_version":"10","schema_no":"1","intended_locales":["en"]}`, http.StatusConflict)
	sendDraftPatch(t, f.server, f.author.Token, draftHTTPRequest{path, `{"expected_version":"10","schema_no":"1","anonymous_by_locale":{"pl":false}}`, f.author.CSRF, http.StatusOK})
	f.command(t, f.publisher, item, publishCommand, `{"expected_version":"11","schema_no":"1","intended_locales":["en"]}`, http.StatusOK)
	body = readPublicEndpoint(t, f, "/api/v1/content/article/private-workshop?language=en", http.StatusOK)
	if !strings.Contains(body, fixtureDraftCreatorLogin) {
		t.Fatal("explicit creator consent did not enable attribution")
	}
}

func verifyDraftPublicationDates(t *testing.T, f publicationFixture, first string, publishedAt time.Time) {
	t.Helper()
	read := func(query string, status int) string {
		t.Helper()
		return sendDraftRequest(t, f.server, http.MethodGet, f.author.Token, draftHTTPRequest{
			path: draftHTTPPrefix + f.typeKey + query, status: status,
		})
	}
	body := read("?publication_order=newest&published_from="+url.QueryEscape(publishedAt.Format(time.RFC3339Nano)), http.StatusOK)
	var drafts identity.DraftPage
	requireNoError(t, json.Unmarshal([]byte(body), &drafts))
	if len(drafts.Items) != 1 || drafts.Items[0].ItemID != first {
		t.Fatalf("inclusive publication filter excluded the matching draft: %s", body)
	}
	history := drafts.Items[0].PublishedTranslations
	if drafts.Items[0].AuthorLogin != fixtureDraftCreatorLogin || len(history) != 2 || history["pl"].PublisherLogin != fixtureModeratorLogin || history["en"].PublisherLogin != fixtureDraftCreatorLogin ||
		!history["pl"].PublishedAt.Equal(publishedAt) || !history["en"].PublishedAt.After(publishedAt) {
		t.Fatalf("incorrect private publication metadata: %s", body)
	}
	assertDraftListPage(t, read("?published_before="+url.QueryEscape(publishedAt.Format(time.RFC3339Nano)), http.StatusOK), nil)
	body = read("?"+publicationWindowQuery(publishedAt, publishedAt.Add(time.Nanosecond)), http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(body), &drafts))
	if len(drafts.Items) != 1 || drafts.Items[0].ItemID != first {
		t.Fatalf("fractional upper bound excluded the matching draft: %s", body)
	}
	assertDraftListPage(t, read("?"+publicationWindowQuery(publishedAt.Add(time.Nanosecond), publishedAt.Add(time.Microsecond)), http.StatusOK), nil)
	read("?published_from=invalid", http.StatusBadRequest)
}

func verifyProfileVisibility(t *testing.T, f publicationFixture, item content.PublicItem) {
	t.Helper()
	profilePath := "/api/v1/authors/" + item.Author.ProfileID
	body := readPublicEndpoint(t, f, profilePath+"?language=pl&limit=1", http.StatusOK)
	var profile content.AuthorProfile
	requireNoError(t, json.Unmarshal([]byte(body), &profile))
	if profile.Login != fixtureDraftCreatorLogin || len(profile.Items) != 1 || profile.NextOffset != nil || profile.Items[0].ItemID != item.ItemID {
		t.Fatal("profile included an anonymous item or paginated it before visibility checks")
	}
	readPublicEndpoint(t, f, profilePath+"?language=en", http.StatusOK)
	verifyImportedAnonymity(t, f, item.ItemID)
	var privateID string
	requireNoError(t, f.owner.QueryRow("SELECT id::text FROM public.users WHERE login_key=$1", profile.Login).Scan(&privateID))
	if privateID == item.Author.ProfileID || strings.Contains(body, privateID) {
		t.Fatal("public profile exposes a private account identifier")
	}
	readPublicEndpoint(t, f, "/api/v1/authors/"+privateID+"?language=pl", http.StatusNotFound)
	_, err := f.owner.Exec(`UPDATE public.content_types SET public_author_enabled=false,public_date_enabled=false WHERE id=$1`, f.typeID)
	requireNoError(t, err)
	readPublicEndpoint(t, f, profilePath+"?language=pl", http.StatusNotFound)
	hidden := f.public(t, http.StatusOK)
	if strings.Contains(hidden, `"author"`) || strings.Contains(hidden, `"published_at"`) {
		t.Fatal("disabled metadata remained public")
	}
	readPublicPublicationPage(t, f, "publication_order=oldest", http.StatusBadRequest)
	_, err = f.owner.Exec(`UPDATE public.content_types SET public_author_enabled=true,public_date_enabled=true WHERE id=$1`, f.typeID)
	requireNoError(t, err)
	f.command(t, f.publisher, item.ItemID, publishCommand, `{"expected_version":"8","schema_no":"1","intended_locales":["pl","en"],"anonymous_by_locale":{"en":true,"pl":true}}`, http.StatusOK)
	readPublicEndpoint(t, f, profilePath+"?language=pl", http.StatusNotFound)
	readPublicEndpoint(t, f, profilePath+"?language=en", http.StatusNotFound)
	anonymous := readPublicEndpoint(t, f, "/api/v1/content/"+f.typeKey+"/community-workshop?language=en", http.StatusOK)
	for _, private := range []string{privateID, item.Author.ProfileID, profile.Login, fixtureModeratorLogin} {
		if strings.Contains(anonymous, private) {
			t.Fatal("anonymous translation exposed an account")
		}
	}
}

// Pre-existing imports may contain different attribution choices on sibling translations.
func verifyImportedAnonymity(t *testing.T, f publicationFixture, itemID string) {
	t.Helper()
	tx, err := f.owner.Begin()
	requireNoError(t, err)
	defer func() { _ = tx.Rollback() }()
	var snapshot string
	requireNoError(t, tx.QueryRow(`INSERT INTO public.content_publications
 (id,item_id,type_id,schema_no,revision_no,shared_seq,shared_values,display_metadata)
 SELECT gen_random_uuid(),item_id,type_id,schema_no,revision_no+1,shared_seq,shared_values,display_metadata
 FROM public.content_publications WHERE id=(SELECT published_id FROM public.content_items WHERE id=$1)
 RETURNING id::text`, itemID).Scan(&snapshot))
	_, err = tx.Exec(`INSERT INTO public.content_publication_locales(publication_id,item_id,locale_code,scalar_values,locale_generation,slug,show_author)
 SELECT $2,item_id,locale_code,scalar_values,locale_generation,slug,locale_code='pl' FROM public.content_publication_locales
 WHERE publication_id=(SELECT published_id FROM public.content_items WHERE id=$1)`, itemID, snapshot)
	requireNoError(t, err)
	_, err = tx.Exec("UPDATE public.content_publications SET sealed=true WHERE id=$1", snapshot)
	requireNoError(t, err)
	_, err = tx.Exec("UPDATE public.content_items SET published_id=$2 WHERE id=$1", itemID, snapshot)
	requireNoError(t, err)
	var translations, logins, profiles int
	requireNoError(t, tx.QueryRow(`SELECT count(*),count(author_login),count(profile_id)
 FROM public.public_content_publication_metadata WHERE publication_id=$1`, snapshot).Scan(&translations, &logins, &profiles))
	if translations != 2 || logins != 0 || profiles != 0 {
		t.Fatal("imported mixed translations exposed a named sibling")
	}
}

func readPublicEndpoint(t *testing.T, f publicationFixture, path string, status int) string {
	t.Helper()
	response, err := f.server.Client().Get(f.server.URL + path)
	requireNoError(t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	requireNoError(t, err)
	if response.StatusCode != status {
		t.Fatalf("public GET %s: %d %s", path, response.StatusCode, body)
	}
	return string(body)
}

func verifyPublicPublicationOrder(t *testing.T, f publicationFixture, first string, publishedAt time.Time) {
	t.Helper()
	second := f.prepareDraft(t)
	f.command(t, f.author, second, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, second, localeReadyCommand, localeReadyBody, http.StatusOK)
	f.command(t, f.publisher, second, publishCommand, `{"expected_version":"4","schema_no":"1","intended_locales":["pl"],"allocate_slug":true,"anonymous_by_locale":{"pl":true}}`, http.StatusOK)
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
	for _, private := range []string{"publisher_login", "publisher_id", fixtureModeratorLogin} {
		if strings.Contains(body, private) {
			t.Fatalf("private publisher data leaked in public content: %s", body)
		}
	}
	var item content.PublicItem
	requireNoError(t, json.Unmarshal([]byte(body), &item))
	return item
}
