package adminintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
)

func TestAdminRestorePublicationHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	fixture := prepareRestoreFixture(t, f)
	f.request(t, f.manager, http.MethodPost, fixture.itemPath+"/"+unpublishCommand, restoreTestVersion(t, "6"), http.StatusOK)
	assertRestorationWithOutdatedDraft(t, f, fixture)
}

func TestAdminRestorePublicationAnonymityHTTPSIntegration(t *testing.T) {
	f := newPublicationFixture(t, publicationArticleType, publicationArticlesNamespace)
	item := f.prepareDraft(t)
	f.command(t, f.author, item, sharedReadyCommand, sharedReadyBody, http.StatusOK)
	f.command(t, f.author, item, localeReadyCommand, localeReadyBody, http.StatusOK)
	f.command(t, f.publisher, item, publishCommand, publishBody, http.StatusOK)
	if publication := readPolishPublicationMetadata(t, f); publication.Author == nil {
		t.Fatal("fixture must initially publish with the creator's name")
	}
	grantFixtureUnpublish(t, f)
	f.command(t, f.publisher, item, unpublishCommand, translationCommandVersion(5), http.StatusOK)
	path := draftHTTPPrefix + f.typeKey + "/" + item
	sendDraftPatch(t, f.server, f.author.Token, draftHTTPRequest{path,
		`{"expected_version":"6","schema_no":"1","anonymous_by_locale":{"pl":true}}`, f.author.CSRF, http.StatusOK})
	denied := f.command(t, f.publisher, item, "restore-publication", translationCommandVersion(7), http.StatusConflict)
	if !strings.Contains(denied, translationAnonymityConflict) {
		t.Fatal("restoring the named snapshot must preserve the creator's anonymity")
	}
	var stillUnpublished bool
	requireNoError(t, f.owner.QueryRow(`SELECT published_id IS NULL FROM public.content_items WHERE id=$1`, item).Scan(&stillUnpublished))
	if !stillUnpublished {
		t.Fatal("the rejected restoration changed public visibility")
	}
}

type restorationFixture struct {
	itemID, itemPath, publicationID string
	draftTitle, publicTitle         string
}

func prepareRestoreFixture(t *testing.T, f settingsHTTPFixture) restorationFixture {
	t.Helper()
	enablePolishContentLocale(t, f.owner)
	for _, namespace := range []string{publicationArticlesNamespace, "collection-portal-home"} {
		payload := fmt.Sprintf(`{"route_namespace":%q,"initial_access":true,"fields":[%s,
{"key":"body","kind":"markdown","scope":"localized","visibility":"public","required":true}]}`, namespace, eventBaseFields)
		f.request(t, f.manager, http.MethodPost, managedCollectionsPath, payload, http.StatusCreated)
	}
	const publishedTitle = "Opublikowana strona"
	itemID := createHomeMaterialFixture(t, f, publishedTitle, "opublikowana-strona")
	setMaterialHome(t, f, itemID, true, "1", http.StatusOK)
	assertHomeMaterialTitle(t, f, publishedTitle)
	publishedID := currentPublicationID(t, f.owner, itemID)
	item := draftHTTPPrefix + homeCollectionFixture + "/" + itemID
	const draftTitle = "Tytuł zapisany w szkicu"
	payload := fmt.Sprintf(`{"expected_version":"5","schema_no":"1","locales":{"pl":{"values":{"title":{"kind":"string","value":%q}}}}}`, draftTitle)
	f.request(t, f.manager, http.MethodPatch, item, payload, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath+"/"+homeCollectionFixture+"/fields",
		`{"expected_schema_no":"1","add":[{"key":"editorial_note","kind":"string","scope":"localized","visibility":"private","required":false}]}`, http.StatusOK)
	return restorationFixture{itemID: itemID, itemPath: item, publicationID: publishedID, draftTitle: draftTitle, publicTitle: publishedTitle}
}

func assertRestorationWithOutdatedDraft(t *testing.T, f settingsHTTPFixture, fixture restorationFixture) {
	t.Helper()
	var metadata content.DraftMetadata
	response := f.request(t, f.manager, http.MethodGet, fixture.itemPath+"/schema", "", http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(response), &metadata))
	if metadata.CurrentSchemaNo != 2 || metadata.SchemaNo != 1 || metadata.Actions.Adopt || len(metadata.Published) != 0 || len(metadata.RestorableLocales) != 1 || metadata.RestorableLocales[0] != "pl" {
		t.Fatalf("expected outdated draft with an available Polish publication restore, got %+v", metadata)
	}
	// Authentication remains active, but publishing the known snapshot must not request step-up.
	_, err := f.owner.Exec(`UPDATE public.sessions SET step_up_at=NULL WHERE kind='full'`)
	requireNoError(t, err)
	endpoint := fixture.itemPath + "/restore-publication"
	versionedBody := restoreTestVersion(t, "7")
	f.request(t, f.manager, http.MethodPost, endpoint, restoreTestVersion(t, "6"), http.StatusConflict)
	noCSRF := f.manager
	noCSRF.CSRF = ""
	f.request(t, noCSRF, http.MethodPost, endpoint, versionedBody, http.StatusForbidden)
	f.request(t, f.withoutGrant, http.MethodPost, endpoint, versionedBody, http.StatusNotFound)
	if hidden := readSettingsPublication[content.PublicHomepage](t, f.server, publicPolishHomePath); hidden.Intro != nil {
		t.Fatal("rejected operations restored the public material")
	}
	receipt := f.request(t, f.manager, http.MethodPost, endpoint, versionedBody, http.StatusOK)
	if !strings.Contains(receipt, fmt.Sprintf(`"publication_id":%q`, fixture.publicationID)) || !strings.Contains(receipt, fixture.draftTitle) {
		t.Fatalf("receipt should identify the prior publication and keep the saved draft: %s", receipt)
	}
	assertRestoredHome(t, f, fixture)
}

func assertRestoredHome(t *testing.T, f settingsHTTPFixture, fixture restorationFixture) {
	t.Helper()
	assertHomeMaterialTitle(t, f, fixture.publicTitle)
	var version, revisions, audit int
	requireNoError(t, f.owner.QueryRow(`SELECT i.version,
 (SELECT count(*) FROM public.content_publications WHERE item_id=i.id),
 (SELECT count(*) FROM public.security_audit WHERE target_id=i.id AND operation='content.publication_restored' AND result='success')
	 FROM public.content_items i WHERE i.id=$1`, fixture.itemID).Scan(&version, &revisions, &audit))
	if version != 8 || revisions != 1 || audit != 1 {
		t.Fatalf("restore version=%d snapshots=%d audit=%d", version, revisions, audit)
	}
}

func TestAdminRestorePublicationBrowserIntegration(t *testing.T) {
	requireAdminUIBrowser(t)
	f := newSettingsFixture(t, true)
	fixture := prepareRestoreFixture(t, f)
	runSettingsBrowser(t, f, func(ctx context.Context) *exec.Cmd {
		return exec.CommandContext(ctx, nodeExecutable, "../../../web/tests/admin-publication-restore.mjs")
	}, "QA_RESTORE_PUBLIC_TITLE="+fixture.publicTitle, "QA_RESTORE_DRAFT_TITLE="+fixture.draftTitle)
	assertRestoredHome(t, f, fixture)
}

func restoreTestVersion(t *testing.T, version string) string {
	t.Helper()
	return marshalScopedSettings(t, struct {
		Expected string `json:"expected_version"`
		Schema   string `json:"schema_no"`
	}{Expected: version, Schema: "1"})
}
