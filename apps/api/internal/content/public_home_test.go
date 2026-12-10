package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const (
	homepageFixtureSlug       = "public-home"
	homepageRelatedArticleKey = "related_article"
)

func TestContentPublicHomeHeroIntegration(t *testing.T) {
	ctx := context.Background()
	owner := contentDatabase(t)
	prepareContent(t, owner)
	reader := NewPublicReader(qaRuntime(t, owner))
	service := testService(owner)
	input := initialType()
	input.Key, input.RouteNamespace = portalHomeTypeKey, fixtureHomeNamespace
	input.Fields = append(input.Fields,
		Definition{Key: "home_eyebrow", Kind: kindString, Scope: scopeLocalized, Visibility: visibilityPrivate},
		Definition{Key: "home_lead", Kind: kindString, Scope: scopeLocalized, Visibility: visibilityPublic},
		Definition{Key: "home_primary_label", Kind: kindString, Scope: scopeLocalized, Visibility: visibilityPublic},
		Definition{Key: "home_primary_section", Kind: kindEnum, Scope: scopeLocalized, Visibility: visibilityPublic,
			Config: json.RawMessage(`{"codes":["articles","events","preview"]}`)},
	)
	schema, err := service.CreateType(ctx, Actor{}, input)
	must(t, err)
	locale := fullLocale(homepageFixtureSlug)
	locale.Values["home_eyebrow"] = stringValue("Editorial only")
	locale.Values["home_lead"] = stringValue("Historie i wydarzenia")
	locale.Values["home_primary_label"] = stringValue("Wydarzenia")
	locale.Values["home_primary_section"] = FieldValue{kindEnum, json.RawMessage(`"events"`)}
	draft := createTestDraft(t, service, schema.TypeID, map[string]ValuePatch{"pl": locale})
	_, err = owner.ExecContext(ctx, `INSERT INTO public.portal_home(item_id) VALUES ($1)`, draft.ItemID)
	must(t, err)
	before, err := reader.GetHomeIntro(ctx, "pl")
	must(t, err)
	if before.Intro != nil {
		t.Fatalf("draft leaked in home introduction: %+v", before.Intro)
	}
	qaPublish(t, service, draft, "pl")
	home, err := reader.GetHomeIntro(ctx, "pl")
	must(t, err)
	if home.Intro == nil || home.Intro.Hero == nil {
		t.Fatalf("no published hero: %+v", home)
	}
	hero := home.Intro.Hero
	if hero.Eyebrow != "" || hero.Lead != "Historie i wydarzenia" || hero.Primary == nil ||
		*hero.Primary != (PublicHomeLink{Label: "Wydarzenia", Section: "events"}) || hero.Secondary != nil {
		t.Fatalf("unexpected hero projection: %+v", hero)
	}
	english, err := reader.GetHomeIntro(ctx, "en")
	must(t, err)
	if english.Intro != nil {
		t.Fatalf("unexpected fallback to Polish hero: %+v", english.Intro)
	}
}

func TestContentPublicHomeCurationIntegration(t *testing.T) {
	ctx := context.Background()
	owner := contentDatabase(t)
	prepareContent(t, owner)
	reader := NewPublicReader(qaRuntime(t, owner))
	s := testService(owner)
	articleType := typeID(t, owner, articleTypeKey)
	eventInput := initialType()
	eventInput.Key, eventInput.RouteNamespace = eventTypeKey, eventsNamespace
	events, err := s.CreateType(ctx, Actor{}, eventInput)
	must(t, err)

	earlier := publishHomeTestCard(t, s, articleType, "pl", "earlier-article")
	oldest := publishHomeTestCard(t, s, articleType, "pl", "oldest-article")
	second := publishHomeTestCard(t, s, articleType, "pl", "second-article")
	latest := publishHomeTestCard(t, s, articleType, "pl", "latest-article")
	otherLanguage := publishHomeTestCard(t, s, articleType, "en", "english-article")
	publishHomeTestCard(t, s, events.TypeID, "pl", "available-event")

	schema := createHomeTestSchema(t, s, articleType, events.TypeID)
	item := createTestDraft(t, s, schema.TypeID, map[string]ValuePatch{"pl": fullLocale(homepageFixtureSlug)})
	_, err = owner.ExecContext(ctx, `INSERT INTO public.portal_home(item_id) VALUES ($1)`, item.ItemID)
	must(t, err)

	checkPublicHomeCards(t, reader, "pl", eventsNamespace, articlesNamespace, latest.ItemID, second.ItemID, oldest.ItemID)
	selected := []string{oldest.ItemID, otherLanguage.ItemID, second.ItemID}
	storeHomeTestPublication(t, owner, item, schema, articleType, selected, "1")
	checkPublicHomeCards(t, reader, "pl", articlesNamespace, eventsNamespace, oldest.ItemID)
	storeHomeTestPublication(t, owner, item, schema, articleType, selected, "4")
	checkPublicHomeCards(t, reader, "pl", articlesNamespace, eventsNamespace, oldest.ItemID, second.ItemID, latest.ItemID, earlier.ItemID)
	checkPublicHomeCards(t, reader, "en", eventsNamespace, articlesNamespace, otherLanguage.ItemID)
	assertPublicHomeHelpersHidden(t, reader)

	_, err = s.Unpublish(ctx, Actor{}, oldest.ItemID, oldest.Version, oldest.SchemaNo)
	must(t, err)
	checkPublicHomeCards(t, reader, "pl", articlesNamespace, eventsNamespace, second.ItemID, latest.ItemID, earlier.ItemID)
	newest := publishHomeTestCard(t, s, articleType, "pl", "new-article")
	checkPublicHomeCards(t, reader, "pl", articlesNamespace, eventsNamespace, second.ItemID, newest.ItemID, latest.ItemID, earlier.ItemID)

	_, err = owner.Exec(`UPDATE public.content_types SET public_date_enabled=false, public_author_enabled=false WHERE id=$1`, articleType)
	must(t, err)
	unpinned := []string{newest.ItemID, latest.ItemID, earlier.ItemID}
	slices.Sort(unpinned)
	slices.Reverse(unpinned)
	checkPublicHomeCards(t, reader, "pl", articlesNamespace, eventsNamespace, append([]string{second.ItemID}, unpinned...)...)
}

func publishHomeTestCard(t *testing.T, s *Service, typeID, locale, slug string) DraftState {
	t.Helper()
	return qaPublish(t, s, createTestDraft(t, s, typeID, map[string]ValuePatch{locale: fullLocale(slug)}), locale)
}

func createHomeTestSchema(t *testing.T, s *Service, articleType, eventType string) TypeSchema {
	t.Helper()
	input := initialType()
	input.Key, input.RouteNamespace = "portal_home", fixtureHomeNamespace
	input.Fields = append(input.Fields,
		Definition{Key: "home_articles_count", Kind: kindInteger, Scope: scopeLocalized, Visibility: visibilityPublic,
			Config: json.RawMessage(`{"min":"1","max":"12"}`)},
		Definition{Key: "home_sections_order", Kind: kindEnum, Scope: scopeLocalized, Visibility: visibilityPublic,
			Config: json.RawMessage(`{"codes":["events_first","articles_first"]}`)},
		Definition{Key: "home_articles_mode", Kind: kindEnum, Scope: scopeLocalized, Visibility: visibilityPublic,
			Config: json.RawMessage(`{"codes":["latest","manual"]}`), DisplayLabels: json.RawMessage(`{"pl":{"label":"Private control"}}`)},
		Definition{Key: "home_events_mode", Kind: kindEnum, Scope: scopeLocalized, Visibility: visibilityPublic,
			Config: json.RawMessage(`{"codes":["manual","latest"]}`)},
	)
	for _, key := range []string{"home_article_1", "home_article_2", "home_article_3", homepageRelatedArticleKey} {
		input.Fields = append(input.Fields, Definition{Key: key, Kind: kindRelation, Scope: scopeLocalized, Visibility: visibilityPublic, TargetTypeID: articleType})
	}
	for _, key := range []string{"home_event_1", "home_event_2", "home_event_3"} {
		input.Fields = append(input.Fields, Definition{Key: key, Kind: kindRelation, Scope: scopeLocalized, Visibility: visibilityPublic, TargetTypeID: eventType})
	}
	schema, err := s.CreateType(context.Background(), Actor{}, input)
	must(t, err)
	return schema
}

// Seed the read boundary directly so a historically unavailable foreign-language
// target can exercise projection without depending on the editor's validation.
func storeHomeTestPublication(t *testing.T, db *sql.DB, item DraftState, schema TypeSchema, articleType string, selected []string, count string) {
	t.Helper()
	ctx := context.Background()
	tx, err := db.BeginTx(ctx, nil)
	must(t, err)
	defer func() { _ = tx.Rollback() }()
	generation, err := languageGeneration(ctx, tx, "pl")
	must(t, err)
	var relations []Relation
	targets := map[string]string{
		"home_article_1": selected[0], "home_article_2": selected[1], "home_article_3": selected[2],
		homepageRelatedArticleKey: selected[2],
	}
	for _, field := range schema.Fields {
		if id, found := targets[field.Key]; found {
			relations = append(relations, Relation{FieldID: field.ID, Locale: "pl", TargetTypeID: articleType, TargetItemID: id})
		}
	}
	manual := json.RawMessage(fixtureManualHomeMode)
	values := map[string]json.RawMessage{
		"title": json.RawMessage(`"Polskie historie"`), "slug": json.RawMessage(`"public-home"`), "body": json.RawMessage(`"Witamy w portalu."`),
		"home_sections_order": json.RawMessage(`"articles_first"`), "home_articles_mode": manual, "home_events_mode": manual,
	}
	values["home_articles_count"], err = json.Marshal(count)
	must(t, err)
	id, err := storePublication(ctx, tx, item, schema, publicationCandidate{
		Shared: map[string]json.RawMessage{},
		Locales: map[string]publicationLocale{"pl": {
			Locale: "pl", Generation: generation, Slug: homepageFixtureSlug, Values: values, Relations: relations,
		}},
	})
	must(t, err)
	_, err = tx.ExecContext(ctx, `UPDATE public.content_items SET published_id=$1,version=version+1 WHERE id=$2`, id, item.ItemID)
	must(t, err)
	must(t, tx.Commit())
}

func checkPublicHomeCards(t *testing.T, reader *PublicReader, locale, first, second string, articles ...string) {
	t.Helper()
	home, err := reader.GetHome(context.Background(), locale)
	must(t, err)
	if len(home.Sections) != 2 || home.Sections[0].Namespace != first || home.Sections[1].Namespace != second {
		t.Fatalf("unexpected sections for %s: %+v", locale, home.Sections)
	}
	var returned []string
	for _, section := range home.Sections {
		if section.Items == nil {
			t.Fatalf("%s section returned null items", section.Namespace)
		}
		if section.Namespace == articlesNamespace {
			for _, item := range section.Items {
				returned = append(returned, item.ItemID)
			}
		}
		if home.Intro != nil && section.Namespace == eventsNamespace && (len(section.Items) != 1 || section.Items[0].Slug != "available-event") {
			t.Fatal("expected the latest event when the saved section has no pins")
		}
	}
	if !slices.Equal(returned, articles) {
		t.Fatalf("unexpected articles for %s: %v, want %v", locale, returned, articles)
	}
}

func assertPublicHomeHelpersHidden(t *testing.T, reader *PublicReader) {
	t.Helper()
	ctx := context.Background()
	resolved, err := reader.Resolve(ctx, portalHomeTypeKey, "pl", homepageFixtureSlug)
	must(t, err)
	page, err := reader.List(ctx, portalHomeTypeKey, "pl", Page{Limit: 20})
	must(t, err)
	if len(page.Items) != 1 {
		t.Fatalf("expected the published homepage item in the generic list, got %d", len(page.Items))
	}
	for _, item := range []PublicItem{resolved.Item, page.Items[0]} {
		if len(item.Relations) != 1 || item.Relations[0].FieldKey != homepageRelatedArticleKey || len(item.Localized) != 4 {
			t.Fatal("expected ordinary public fields and links, with curation helper fields excluded")
		}
		raw, err := json.Marshal(item)
		must(t, err)
		if strings.Contains(string(raw), `"home_article`) || strings.Contains(string(raw), `"home_event`) {
			t.Fatalf("curation controls entered the public item envelope: %s", raw)
		}
	}
}
