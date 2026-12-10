package adminintegration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

// A publisher can restore the last sealed material after its draft adopts a
// schema with additional restricted fields. Preserve this narrower ability.
func TestAdminImportedHomeSnapshotRestoreHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	enablePolishContentLocale(t, f.owner)
	f.request(t, f.manager, http.MethodPost, managedCollectionsPath, eventCreateBody, http.StatusCreated)
	home := publishHomeBrowserEvent(t, f, "Zapis spotkania", "zapis-spotkania")
	chosen := publishHomeBrowserEvent(t, f, "Pracownia", "pracownia")
	grant := splitSnapshotPublisherGrant(t, f)
	path := draftHTTPPrefix + publicationEventType + "/" + home
	f.request(t, f.manager, http.MethodPost, eventCollectionPath+"/fields", `{"expected_schema_no":"1","initialize_new_field_access":true,
 "add":[{"key":"unreleased_note","kind":"string","scope":"localized","visibility":"private","required":false}]}`, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, path+"/adopt-schema", adoptRetiredFieldsPayload(2), http.StatusOK)
	assertSnapshotOnlyPublisher(t, f, home, path)

	provider := prepareLegacyHomeSelection(t, f, home, chosen)
	_, err := provider.Up(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Homepage snapshot restoration combines partial grants") {
		t.Fatalf("migration must identify the existing split restoration grant: %v", err)
	}
	var rolledBack bool
	requireNoError(t, f.owner.QueryRow(`SELECT NOT EXISTS(SELECT 1 FROM public.content_fields WHERE type_id=(SELECT type_id FROM public.content_items WHERE id=$1)
 AND key='selected_event')`, home).Scan(&rolledBack))
	if !rolledBack {
		t.Fatal("selection migration partially applied after detecting a composite grant")
	}
	_, err = f.owner.Exec(`INSERT INTO public.grant_fields(grant_id,type_id,field_id) SELECT g.id,g.type_id,f.field_id
 FROM public.role_grants g JOIN public.content_fields f ON f.type_id=g.type_id AND f.key='title' WHERE g.id=$1`, grant)
	requireNoError(t, err)
	_, err = provider.Up(context.Background())
	requireNoError(t, err)
	assertSnapshotOnlyPublisher(t, f, home, path)
}

func splitSnapshotPublisherGrant(t *testing.T, f settingsHTTPFixture) string {
	t.Helper()
	var roleID, typeID, userID string
	requireNoError(t, f.owner.QueryRow(`SELECT ur.role_id,t.id,u.id FROM public.user_roles ur JOIN public.users u ON u.id=ur.user_id
 CROSS JOIN public.content_types t WHERE u.login_key=$1 AND t.key=$2`, settingsObserverLogin, publicationEventType).Scan(&roleID, &typeID, &userID))
	grantPublicationFields(t, f.owner, roleID, typeID, string(identity.OpContentRead), bootstrapAny)
	grantPublicationFields(t, f.owner, roleID, typeID, string(identity.OpContentUnpublish), bootstrapAny)
	main := grantPublicationFields(t, f.owner, roleID, typeID, string(identity.OpContentPublish), bootstrapAny)
	secondRole := fixturePublicationRole(t, f.owner, "Tytuł publikacji")
	remaining := grantPublicationFields(t, f.owner, secondRole, typeID, string(identity.OpContentPublish), bootstrapAny)
	_, err := f.owner.Exec(`DELETE FROM public.grant_fields g USING public.content_fields f
 WHERE g.field_id=f.field_id AND ((g.grant_id=$1 AND f.key='title') OR (g.grant_id=$2 AND f.key<>'title'))`, main, remaining)
	requireNoError(t, err)
	assignTestRole(t, f.owner, userID, secondRole)
	return main
}

func assertSnapshotOnlyPublisher(t *testing.T, f settingsHTTPFixture, home, path string) {
	t.Helper()
	read := func() content.DraftMetadata {
		t.Helper()
		var meta content.DraftMetadata
		body := f.request(t, f.withoutGrant, http.MethodGet, path+"/schema", "", http.StatusOK)
		requireNoError(t, json.Unmarshal([]byte(body), &meta))
		return meta
	}
	command := func(action, extra string, code int) {
		t.Helper()
		meta := read()
		f.request(t, f.withoutGrant, http.MethodPost, path+"/"+action,
			fmt.Sprintf(`{"expected_version":"%d","schema_no":"%d"%s}`, meta.Version, meta.SchemaNo, extra), code)
	}
	publication := currentPublicationID(t, f.owner, home)
	if read().Actions.Publish {
		t.Fatal("snapshot-only publisher received authority over the newer draft")
	}
	command(unpublishCommand, "", http.StatusOK)
	if !slices.Contains(read().RestorableLocales, "pl") {
		t.Fatal("publisher lost the authorized restore action for the withdrawn Polish snapshot")
	}
	command("restore-publication", "", http.StatusOK)
	if currentPublicationID(t, f.owner, home) != publication {
		t.Fatal("the restored material must use the exact withdrawn snapshot")
	}
	command(publishCommand, `,"intended_locales":["pl"]`, http.StatusForbidden)
}
