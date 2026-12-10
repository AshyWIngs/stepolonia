package adminintegration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	eventFieldRetirementPath = eventCollectionPath + "/retire-field"
	orphanFieldFixture       = "unassigned_note"
)

func TestAdminRetireUngrantedFieldHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	enablePolishContentLocale(t, f.owner)
	itemPath, _ := publishFieldVisibilityFixture(t, f)
	item := readSettingsPublication[content.PublicItem](t, f.server, visibilityFixturePublicItemPath)
	const fieldsPath = eventCollectionPath + "/fields"
	add := func(schema int, expected int) string {
		t.Helper()
		body := fmt.Sprintf(`{"expected_schema_no":"%d","add":[{"key":%q,"kind":"string","scope":"localized","visibility":"public","required":false}]}`,
			schema, orphanFieldFixture)
		return f.request(t, f.manager, http.MethodPost, fieldsPath, body, expected)
	}
	add(1, http.StatusOK)
	f.request(t, f.manager, http.MethodPost, itemPath+"/adopt-schema", adoptRetiredFieldsPayload(2), http.StatusForbidden)
	assertFieldRetired(t, f, 2, 3, orphanFieldFixture)
	assertPublicationProblem(t, add(3, http.StatusConflict), "field_key_retired")
	f.request(t, f.manager, http.MethodPost, itemPath+"/adopt-schema", adoptRetiredFieldsPayload(3), http.StatusOK)
	var schema, historicalDefinitions, grants int
	requireNoError(t, f.owner.QueryRow(`SELECT d.schema_no,
 (SELECT count(*) FROM public.content_field_definitions old JOIN public.content_fields f USING(type_id,field_id)
  WHERE old.type_id=d.type_id AND f.key=$2),
 (SELECT count(*) FROM public.grant_fields g JOIN public.content_fields f USING(type_id,field_id)
  WHERE g.type_id=d.type_id AND f.key=$2)
 FROM public.content_drafts d WHERE d.item_id=$1`, item.ItemID, orphanFieldFixture).
		Scan(&schema, &historicalDefinitions, &grants))
	if schema != 3 || historicalDefinitions != 1 || grants != 0 {
		t.Fatalf("expected successful adoption with preserved orphan definition and no new grants: schema=%d old=%d grants=%d", schema, historicalDefinitions, grants)
	}
	assertVisibilityDraftPreserved(t, f, itemPath)
}

func TestAdminRetireUsedFieldsHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	enablePolishContentLocale(t, f.owner)
	itemPath, imageURL := publishFieldVisibilityFixture(t, f)
	before := readSettingsPublication[content.PublicItem](t, f.server, visibilityFixturePublicItemPath)
	assertFixtureFieldsVisible(t, before)
	guardFieldRetirement(t, f)
	for index, key := range []string{visibilityImageField, visibilitySharedField, visibilityRelationField} {
		assertFieldRetired(t, f, index+1, index+2, key)
	}
	assertFixtureFieldsHidden(t, readSettingsPublication[content.PublicItem](t, f.server, visibilityFixturePublicItemPath), before)
	assertVisibilityDraftPreserved(t, f, itemPath)
	inlineImageRead(t, publicationFixture{server: f.server}, identity.AuthRequest{}, imageURL, false, http.StatusNotFound)
	f.request(t, f.manager, http.MethodPost, itemPath+"/adopt-schema", adoptRetiredFieldsPayload(4), http.StatusOK)
	assertRetiredFieldsPruned(t, f, before.ItemID)
	f.request(t, f.manager, http.MethodPatch, itemPath,
		`{"expected_version":"6","schema_no":"4","locales":{"pl":{"values":{"title":{"kind":"string","value":"Nowa nazwa spotkania"}}}}}`, http.StatusOK)
	assertRetiredPublicationUnchanged(t, f, before)
}

func guardFieldRetirement(t *testing.T, f settingsHTTPFixture) {
	t.Helper()
	request := retirementPayload(1, visibilityImageField)
	noCSRF := f.manager
	noCSRF.CSRF = ""
	f.request(t, noCSRF, http.MethodPost, eventFieldRetirementPath, request, http.StatusForbidden)
	f.request(t, f.withoutGrant, http.MethodPost, eventFieldRetirementPath, request, http.StatusForbidden)
	f.request(t, f.manager, http.MethodPost, eventFieldRetirementPath, retirementPayload(2, visibilityImageField), http.StatusConflict)
	protected := f.request(t, f.manager, http.MethodPost, eventFieldRetirementPath, retirementPayload(1, "slug"), http.StatusConflict)
	assertPublicationProblem(t, protected, "field_retirement_locked")
}

func assertFieldRetired(t *testing.T, f settingsHTTPFixture, version, schema int, key string) {
	t.Helper()
	raw := f.request(t, f.manager, http.MethodPost, eventFieldRetirementPath, retirementPayload(version, key), http.StatusOK)
	var updated struct {
		Version  string `json:"version"`
		SchemaNo string `json:"schema_no"`
		Fields   []struct {
			Key string `json:"key"`
		} `json:"fields"`
	}
	requireNoError(t, json.Unmarshal([]byte(raw), &updated))
	if updated.Version != strconv.Itoa(version+1) || updated.SchemaNo != strconv.Itoa(schema) {
		t.Fatalf("retirement did not advance both the collection revision and schema: %+v", updated)
	}
	for _, field := range updated.Fields {
		if field.Key == key {
			t.Fatalf("retired field %s is in the current schema", key)
		}
	}
}

func assertRetiredFieldsPruned(t *testing.T, f settingsHTTPFixture, itemID string) {
	t.Helper()
	var adopted bool
	requireNoError(t, f.owner.QueryRow(`SELECT d.schema_no=4 AND d.shared_ready_seq IS NULL
 AND NOT (d.shared_values ? $2) AND NOT (l.scalar_values ? $3)
 AND l.ready_schema_no IS NULL AND l.scalar_values->>'title'='Spotkanie wydawców'
 AND NOT EXISTS (SELECT 1 FROM public.content_draft_relations r WHERE r.item_id=d.item_id)
 FROM public.content_drafts d JOIN public.content_draft_locales l USING(item_id)
 WHERE d.item_id=$1 AND l.locale_code='pl'`, itemID, visibilitySharedField, visibilityImageField).Scan(&adopted))
	if !adopted {
		t.Fatal("schema adoption must prune retired values and relations, preserve the title and reset readiness")
	}
}

func assertRetiredPublicationUnchanged(t *testing.T, f settingsHTTPFixture, before content.PublicItem) {
	t.Helper()
	after := readSettingsPublication[content.PublicItem](t, f.server, visibilityFixturePublicItemPath)
	assertFixtureFieldsHidden(t, after, before)
	var intact bool
	requireNoError(t, f.owner.QueryRow(`SELECT p.schema_no=1 AND p.shared_values ? $2 AND l.scalar_values ? $3
 AND EXISTS (SELECT 1 FROM public.content_publication_relations r WHERE r.publication_id=p.id)
 FROM public.content_publications p JOIN public.content_publication_locales l ON p.id=l.publication_id
 WHERE p.id=$1 AND l.locale_code='pl'`, before.PublicationID, visibilitySharedField, visibilityImageField).Scan(&intact))
	if !intact {
		t.Fatal("retirement touched an old published snapshot")
	}
}

func retirementPayload(version int, key string) string {
	return fmt.Sprintf(`{"expected_version":"%d","key":%q}`, version, key)
}

func adoptRetiredFieldsPayload(schema int) string {
	return fmt.Sprintf(`{"expected_version":"5","schema_no":"%d"}`, schema)
}
