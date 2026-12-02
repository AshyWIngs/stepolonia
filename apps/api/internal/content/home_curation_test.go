package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

const (
	fixtureHomeNamespace       = "collection-portal-home"
	fixtureManualHomeMode      = `"manual"`
	fixtureUnavailableRelation = "relation_unavailable"
)

func TestHomeCurationOrderRejectsDuplicateOrSparseSelection(t *testing.T) {
	for _, check := range []struct {
		name string
		mode string
		ids  [homeCurationLimit]string
	}{
		{name: "duplicate", mode: fixtureManualHomeMode, ids: [homeCurationLimit]string{"a", "A"}},
		{name: "sparse", mode: fixtureManualHomeMode, ids: [homeCurationLimit]string{"a", "", "b"}},
		{name: "automatic with card", mode: `"latest"`, ids: [homeCurationLimit]string{"a"}},
		{name: "null mode", mode: " null "},
	} {
		t.Run(check.name, func(t *testing.T) {
			ordered := make([]Relation, 0, len(check.ids))
			for _, id := range check.ids {
				ordered = append(ordered, Relation{TargetItemID: id})
			}
			errorCode(t, validateHomeCurationOrder(json.RawMessage(check.mode), ordered), homeCurationInvalidCode)
		})
	}
}

func TestContentHomeCurationRetainsOtherLocaleIntegration(t *testing.T) {
	db := contentDatabase(t)
	prepareContent(t, db)
	s := testService(db)
	ctx := context.Background()
	article := typeID(t, db, articleTypeKey)
	ruTarget := createTestDraft(t, s, article, map[string]ValuePatch{"ru": fullLocale("featured-russian")})
	home, schema, group := createHomeCurationFixture(t, db, s, article)

	patch := selectHomeCurationTarget(home.SchemaNo, group, "ru", ruTarget.ItemID)
	errorCode(t, saveHomeCurationFixture(ctx, db, &home, schema, patch), fixtureUnavailableRelation)
	ruTarget = readyTestDraft(t, s, ruTarget, "ru")
	ruTarget, err := s.Publish(ctx, Actor{}, ruTarget.ItemID, ruTarget.Version, ruTarget.SchemaNo, []string{"ru"})
	must(t, err)
	must(t, saveHomeCurationFixture(ctx, db, &home, schema, patch))
	home = readyTestDraft(t, s, home, "pl", "ru")
	home, err = s.Publish(ctx, Actor{}, home.ItemID, home.Version, home.SchemaNo, []string{"pl", "ru"})
	must(t, err)
	assertHomeCurationTargetPresence(t, db, home.PublicationID, ruTarget.ItemID, true)

	ruTarget, err = s.Unpublish(ctx, Actor{}, ruTarget.ItemID, ruTarget.Version, ruTarget.SchemaNo)
	must(t, err)
	assertHomeCurationTargetPresence(t, db, home.PublicationID, ruTarget.ItemID, false)
	pl := fullLocale("polish-home-edited")
	home, err = s.SaveDraft(ctx, Actor{}, home.ItemID, home.Version, DraftPatch{SchemaNo: home.SchemaNo, Locales: map[string]ValuePatch{"pl": pl}})
	must(t, err)
	home = readyTestDraft(t, s, home, "pl")
	home, err = s.Publish(ctx, Actor{}, home.ItemID, home.Version, home.SchemaNo, []string{"pl"})
	must(t, err)
	assertHomeCurationTargetPresence(t, db, home.PublicationID, ruTarget.ItemID, false)

	home = readyTestDraft(t, s, home, "ru")
	_, err = s.Publish(ctx, Actor{}, home.ItemID, home.Version, home.SchemaNo, []string{"ru"})
	errorCode(t, err, fixtureUnavailableRelation)
	ruTarget = readyTestDraft(t, s, ruTarget, "ru")
	_, err = s.Publish(ctx, Actor{}, ruTarget.ItemID, ruTarget.Version, ruTarget.SchemaNo, []string{"ru"})
	must(t, err)
	assertHomeCurationTargetPresence(t, db, home.PublicationID, ruTarget.ItemID, true)
}

func createHomeCurationFixture(t *testing.T, db *sql.DB, s *Service, targetType string) (DraftState, TypeSchema, homeCurationFields) {
	t.Helper()
	input := initialType()
	input.Key = portalHomeTypeKey
	input.RouteNamespace = fixtureHomeNamespace
	mode, slots, _ := homeCurationKeys(articlesNamespace)
	input.Fields = append(input.Fields, Definition{Key: mode, Kind: kindEnum, Scope: scopeLocalized, Visibility: visibilityPublic,
		Config: json.RawMessage(`{"codes":["latest","manual"]}`)})
	for _, key := range slots {
		input.Fields = append(input.Fields, Definition{Key: key, Kind: kindRelation, Scope: scopeLocalized, Visibility: visibilityPublic, TargetTypeID: targetType})
	}
	schema, err := s.CreateType(context.Background(), Actor{}, input)
	must(t, err)
	home := createTestDraft(t, s, schema.TypeID, map[string]ValuePatch{"pl": fullLocale("polish-home"), "ru": fullLocale("russian-home")})
	_, err = db.Exec(`INSERT INTO public.portal_home(item_id) VALUES($1)`, home.ItemID)
	must(t, err)
	group, ok := homeCurationSection(schema, articlesNamespace)
	if !ok {
		t.Fatal("the fixture must define one complete articles group")
	}
	return home, schema, group
}

func selectHomeCurationTarget(schema int64, group homeCurationFields, locale, itemID string) DraftPatch {
	changes := make([]RelationChange, 0, len(group.Slots))
	for _, slot := range group.Slots {
		changes = append(changes, RelationChange{FieldID: slot.ID, Locale: locale})
	}
	changes[0].TargetItemID = itemID
	return DraftPatch{
		SchemaNo: schema, RelationChanges: changes,
		Locales: map[string]ValuePatch{locale: {Values: map[string]FieldValue{
			group.Mode.Key: {Kind: kindEnum, Value: json.RawMessage(fixtureManualHomeMode)},
		}}},
	}
}

func saveHomeCurationFixture(ctx context.Context, db *sql.DB, state *DraftState, schema TypeSchema, patch DraftPatch) error {
	allowTarget := func(Relation) (bool, error) { return true, nil }
	return identity.WithWriteMutex(ctx, db, func(ctx context.Context, tx *sql.Tx) error {
		access := homeCurationWriteAccess{field: func(string) bool { return true }, target: allowTarget}
		if err := checkHomeCurationPatch(ctx, tx, *state, schema, patch, access); err != nil {
			return err
		}
		return applyDraftPatch(ctx, tx, state, schema, patch, nil, allowTarget)
	})
}

func assertHomeCurationTargetPresence(t *testing.T, db *sql.DB, publication, target string, visible bool) {
	t.Helper()
	var stored bool
	must(t, db.QueryRow(`SELECT EXISTS (SELECT 1 FROM public.content_publication_relations
 WHERE publication_id=$1 AND target_item_id=$2 AND locale_scope='ru')`, publication, target).Scan(&stored))
	if !stored {
		t.Fatal("the original localized selection was lost from the published revision")
	}
	var projected bool
	must(t, db.QueryRow(`SELECT EXISTS (SELECT 1 FROM public.public_content_relations
 WHERE publication_id=$1 AND target_item_id=$2 AND language_code='ru')`, publication, target).Scan(&projected))
	if projected != visible {
		t.Fatalf("unexpected public availability of selected article: got %v, want %v", projected, visible)
	}
}
