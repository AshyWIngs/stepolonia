package content

import (
	"context"
	"database/sql"
	"slices"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

const (
	selectionField        = "picks"
	privateSelectionField = "internal_picks"
	sharedSelectionField  = "shared_picks"
	selectionSlug         = "reading-list"
)

func selectionTranslations(slug string, locales []string) map[string]ValuePatch {
	values := map[string]ValuePatch{}
	for _, lang := range locales {
		values[lang] = fullLocale(slug)
	}
	return values
}

func publishedSelectionTarget(t *testing.T, s *Service, article, slug string, locales ...string) DraftState {
	t.Helper()
	item := createTestDraft(t, s, article, selectionTranslations(slug, locales))
	item = readyTestDraft(t, s, item, locales...)
	item, err := s.Publish(t.Context(), Actor{}, item.ItemID, item.Version, 1, locales)
	must(t, err)
	return item
}

func selectionCollection(t *testing.T, s *Service, article string) (TypeSchema, map[string]string) {
	t.Helper()
	input := initialType()
	input.Key, input.RouteNamespace = eventTypeKey, eventsNamespace
	input.Fields = append(input.Fields,
		Definition{Key: selectionField, Kind: kindRelations, Scope: scopeLocalized, Visibility: visibilityPublic, TargetTypeID: article},
		Definition{Key: sharedSelectionField, Kind: kindRelations, Scope: scopeShared, Visibility: visibilityPublic, TargetTypeID: article},
		Definition{Key: privateSelectionField, Kind: kindRelations, Scope: scopeShared, Visibility: visibilityPrivate, TargetTypeID: article})
	schema, err := s.CreateType(t.Context(), Actor{}, input)
	must(t, err)
	ids := map[string]string{}
	for _, f := range schema.Fields {
		ids[f.Key] = f.ID
	}
	change := PresentationChange{PresentationScope: PresentationScope{View: detailView}, ExpectedVersion: "0", Sections: []PresentationSection{{ID: "selection", Layout: "flow", Blocks: []PresentationBlock{{ID: selectionField, Kind: feedBlock, FieldID: ids[selectionField], SourceTypeID: article, Limit: 6}}}}}
	publishTestPresentation(t, s, schema, change)
	return schema, ids
}

func publishTestPresentation(t *testing.T, s *Service, schema TypeSchema, change PresentationChange) {
	t.Helper()
	must(t, identity.WithWriteMutex(t.Context(), s.db, func(ctx context.Context, tx *sql.Tx) error {
		saved, _, err := writePresentation(ctx, tx, schema, change, false)
		if err != nil {
			return err
		}
		change.ExpectedVersion = saved.Version
		_, _, err = writePresentation(ctx, tx, schema, change, true)
		return err
	}))
}

func assertCompositionSelection(t *testing.T, reader *PublicReader, lang string, want ...string) {
	t.Helper()
	page, err := reader.Composition(t.Context(), eventTypeKey, lang, selectionSlug, detailView)
	must(t, err)
	var ids []string
	for _, relation := range page.Item.Relations {
		if relation.FieldKey == privateSelectionField {
			t.Fatal("private ordered field exposed")
		}
		if relation.FieldKey == selectionField {
			for _, target := range relation.Targets {
				ids = append(ids, target.ItemID)
			}
		}
	}
	if !slices.Equal(ids, want) {
		t.Fatalf("%s selected targets %v, want %v", lang, ids, want)
	}
	cards := compositionCardIDs(page.Sections)
	if !slices.Equal(cards, want) {
		t.Fatalf("%s feed cards %v, want %v", lang, cards, want)
	}
	legacy, err := reader.Resolve(t.Context(), eventTypeKey, lang, selectionSlug)
	must(t, err)
	if len(legacy.Item.Relations) != 0 {
		t.Fatal("ordered selection escaped the single-target contract")
	}
}

func compositionCardIDs(sections []ComposedSection) []string {
	var cards []string
	for _, section := range sections {
		for _, block := range section.Blocks {
			for _, card := range block.Cards {
				cards = append(cards, card.Item.ItemID)
			}
		}
	}
	return cards
}

func TestContentOrderedRelationPublications(t *testing.T) {
	db := contentDatabase(t)
	prepareContent(t, db)
	s := testService(db)
	article := typeID(t, db, articleTypeKey)
	locales := []string{"en", "ru", "pl", "kk"}
	first := publishedSelectionTarget(t, s, article, "first", locales...)
	a, b := first.ItemID, publishedSelectionTarget(t, s, article, "second", locales...).ItemID
	third := publishedSelectionTarget(t, s, article, "third", "pl")
	c, d := third.ItemID, publishedSelectionTarget(t, s, article, "fourth", "pl").ItemID
	schema, field := selectionCollection(t, s, article)
	source := createTestDraft(t, s, schema.TypeID, selectionTranslations(selectionSlug, locales))
	set := func(lists ...RelationList) {
		t.Helper()
		next, err := s.SaveDraft(t.Context(), Actor{}, source.ItemID, source.Version, DraftPatch{SchemaNo: 1, RelationLists: lists})
		must(t, err)
		source = next
	}
	publish := func(languages ...string) {
		t.Helper()
		source = readyTestDraft(t, s, source, languages...)
		next, err := s.Publish(t.Context(), Actor{}, source.ItemID, source.Version, 1, languages)
		must(t, err)
		source = next
	}
	set(RelationList{field[selectionField], "en", []string{a, b}}, RelationList{field[selectionField], "pl", []string{d, b, c, a}}, RelationList{field[privateSelectionField], "", []string{b}})
	publish(locales...)
	reader := NewPublicReader(qaRuntime(t, db))
	assertCompositionSelection(t, reader, "pl", d, b, c, a)
	assertCompositionSelection(t, reader, "ru")
	assertCompositionSelection(t, reader, "kk")
	set(RelationList{field[selectionField], "en", []string{b, a}})
	assertCompositionSelection(t, reader, "en", a, b)
	if source.Locales["en"].Ready != nil || source.Locales["pl"].Ready == nil {
		t.Fatal("localized reorder invalidated the wrong translations")
	}
	publish("en")
	assertCompositionSelection(t, reader, "en", b, a)
	assertCompositionSelection(t, reader, "pl", d, b, c, a)
	assertRetainedSelection(t, s, reader, third, publish, []string{d, b, a}, []string{d, b, c, a})
	set(RelationList{field[sharedSelectionField], "", []string{a, b}})
	source = readyTestDraft(t, s, source, "en")
	_, err := s.Publish(t.Context(), Actor{}, source.ItemID, source.Version, 1, []string{"en"})
	if err == nil {
		t.Fatal("shared selection changed without readiness for all retained translations")
	}
	publish(locales...)
	_, err = s.Unpublish(t.Context(), Actor{}, a, first.Version, 1)
	must(t, err)
	assertCompositionSelection(t, reader, "en", b)
	assertCompositionSelection(t, reader, "pl", d, b, c)
}

func assertRetainedSelection(t *testing.T, s *Service, reader *PublicReader, target DraftState, publish func(...string), visible, restored []string) {
	t.Helper()
	state, err := s.Unpublish(t.Context(), Actor{}, target.ItemID, target.Version, target.SchemaNo)
	must(t, err)
	publish("en")
	assertCompositionSelection(t, reader, "pl", visible...)
	qaPublish(t, s, state, "pl")
	assertCompositionSelection(t, reader, "pl", restored...)
}

func TestContentOrderedSelectionTitlePermissions(t *testing.T) {
	db := contentDatabase(t)
	prepareContent(t, db)
	s := testService(db)
	article := typeID(t, db, articleTypeKey)
	target := publishedSelectionTarget(t, s, article, "selected", "pl")
	schema, fields := selectionCollection(t, s, article)
	source := createTestDraft(t, s, schema.TypeID, selectionTranslations(selectionSlug, []string{"en", "pl"}))
	list := RelationList{fields[selectionField], "pl", []string{target.ItemID}}
	source, err := s.SaveDraft(t.Context(), Actor{}, source.ItemID, source.Version, DraftPatch{SchemaNo: 1, RelationLists: []RelationList{list}})
	must(t, err)
	source = qaPublish(t, s, source, "en", "pl")
	s.authorize = func(_ context.Context, _ *sql.Tx, _ Actor, operation, _, item string, fields []string) error {
		if operation == string(identity.OpContentRead) && item == target.ItemID && slices.Contains(fields, titleFieldKey) {
			return problem(Forbidden, "permission_denied")
		}
		return nil
	}
	_, err = s.MarkReady(t.Context(), Actor{}, source.ItemID, "pl", source.Version, 1)
	errorCode(t, err, fixtureUnavailableRelation)
	for _, language := range []string{"en", "pl"} {
		_, err = s.Publish(t.Context(), Actor{}, source.ItemID, source.Version, 1, []string{language})
		errorCode(t, err, fixtureUnavailableRelation)
	}
}
