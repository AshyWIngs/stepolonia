package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"testing"
)

const (
	fixtureHomeNamespace       = "collection-portal-home"
	fixtureManualHomeMode      = `"manual"`
	fixtureUnavailableRelation = "relation_unavailable"
)

func TestContentHomeCurationRetainsOtherLocaleIntegration(t *testing.T) {
	db := contentDatabase(t)
	prepareContent(t, db)
	s := testService(db)
	ctx := context.Background()
	article := typeID(t, db, articleTypeKey)
	ruTarget := createTestDraft(t, s, article, map[string]ValuePatch{"ru": fullLocale("featured-russian")})
	home, slot := createHomeCurationFixture(t, db, s, article)

	patch := DraftPatch{SchemaNo: home.SchemaNo, RelationChanges: []RelationChange{{FieldID: slot, Locale: "ru", TargetItemID: ruTarget.ItemID}}}
	home, err := s.SaveDraft(ctx, Actor{}, home.ItemID, home.Version, patch)
	must(t, err)
	ruTarget = readyTestDraft(t, s, ruTarget, "ru")
	ruTarget, err = s.Publish(ctx, Actor{}, ruTarget.ItemID, ruTarget.Version, ruTarget.SchemaNo, []string{"ru"})
	must(t, err)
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

func createHomeCurationFixture(t *testing.T, db *sql.DB, s *Service, targetType string) (DraftState, string) {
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
	var firstSlot string
	for _, field := range schema.Fields {
		if field.Key == slots[0] {
			firstSlot = field.ID
		}
	}
	change := PresentationChange{PresentationScope: PresentationScope{View: detailView}, ExpectedVersion: "0",
		Sections: []PresentationSection{{ID: "news", Layout: "flow", Blocks: []PresentationBlock{{ID: "latest", Kind: feedBlock, SourceTypeID: targetType, Limit: 4}}}}}
	publishTestPresentation(t, s, schema, change)
	return home, firstSlot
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
