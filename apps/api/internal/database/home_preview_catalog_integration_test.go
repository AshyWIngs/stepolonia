package database

import (
	"context"
	"database/sql"
	"maps"
	"reflect"
	"slices"
	"stepolonia/apps/api/internal/siteconfig"
	"stepolonia/apps/api/internal/testpostgres"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

const homePreviewImportedFrenchName = "French (directory update)"

var homePreviewEnglish = map[string]string{
	"admin.home_intro":              "Homepage introduction",
	"admin.home_preview":            "Draft preview",
	"admin.home_preview_save":       "Save the draft to preview your changes.",
	"admin.home_preview_incomplete": "Save a title and introduction to preview this language.",
	"admin.home_open_published":     "Open the published homepage",
}

func TestDomainMigrationsHomePreviewCleanIntegration(t *testing.T) {
	db, runtime := domainQAFixture(t)
	ctx := context.Background()
	requireNoError(t, Up(ctx, db, runtime))
	assertInitialSiteSettings(t, db, true)
	draft, err := siteconfig.ReadInitialDraft(ctx, db)
	requireNoError(t, err)
	for key, want := range homePreviewEnglish {
		if draft.Catalogs["en"][key] != want {
			t.Errorf("first installation is missing English text for %s", key)
		}
		for _, language := range []string{"pl", "ru", "kk"} {
			if got := draft.Catalogs[language][key]; got == "" || got == want {
				t.Errorf("first installation is missing %s text for %s", language, key)
			}
		}
	}
	rejectSQL(t, ctx, db, runtime, "SELECT * FROM public.initial_ui_messages", "42501")
}

func TestDomainMigrationsHomePreviewUpgradeIntegration(t *testing.T) {
	db, runtime := domainQAFixture(t)
	ctx := context.Background()
	provider, err := Provider(db)
	requireNoError(t, err)
	_, err = provider.UpTo(ctx, portalHomeVersion)
	requireNoError(t, err)
	requireNoError(t, CheckSchema(ctx, db))
	reader := homePreviewRuntimeReader(t, ctx, db, runtime)
	input, version := homePreviewPublishedFixture(t, ctx, db)
	previousPublication := homePreviewAdminCatalog(t, ctx, reader, "fr")

	input.Settings.Title = "Unpublished homepage settings"
	input.Settings.FallbackLanguage = "en"
	input.Catalogs["fr"][siteArticlesKey] = "Articles du brouillon"
	input.LanguageFlags["fr"] = ""
	input.SlugRules[0].Replacement = "draft-o"
	editor := siteconfig.NewService(db)
	_, err = editor.SaveDraft(ctx, version, input)
	requireNoError(t, err)
	var draftID string
	requireNoError(t, db.QueryRowContext(ctx, `SELECT draft_id FROM public.site_state WHERE singleton`).Scan(&draftID))
	previousDraft := homePreviewEditable(t, ctx, db)

	_, err = provider.UpTo(ctx, homePreviewVersion)
	requireNoError(t, err)
	requireNoError(t, CheckSchema(ctx, db))
	assertHomePreviewPublication(t, ctx, db, reader, previousPublication)
	assertHomePreviewAudiences(t, ctx, reader)
	currentDraft := assertHomePreviewDraft(t, ctx, db, previousDraft)
	_, err = provider.UpTo(ctx, homePreviewVersion)
	requireNoError(t, err)
	if repeatedDraft := homePreviewEditable(t, ctx, db); !reflect.DeepEqual(currentDraft, repeatedDraft) {
		t.Fatal("repeated Up changed the migrated draft or publication")
	}
	published, _, err := editor.Publish(ctx, currentDraft.Version)
	requireNoError(t, err)
	if published != draftID {
		t.Fatal("upgraded draft lost its identity")
	}
	requireNoError(t, Down(ctx, db, domainQAMarker))
	requireNoError(t, CheckSchema(ctx, db))
	if version, err := readMigrationVersion(ctx, db); err != nil || version != 0 {
		t.Fatalf("guarded Down left migration version %d, error %v", version, err)
	}
	requireNoError(t, Up(ctx, db, runtime))
	assertInitialSiteSettings(t, db, true)
}

func assertHomePreviewDraft(t *testing.T, ctx context.Context, db *sql.DB, before siteconfig.Editable) siteconfig.Editable {
	t.Helper()
	after := homePreviewEditable(t, ctx, db)
	if after.Version != before.Version+1 || after.PublishedID == before.PublishedID {
		t.Fatal("upgrade did not advance the site settings version and publication")
	}
	seed, err := siteconfig.ReadInitialDraft(ctx, db)
	requireNoError(t, err)
	for key, english := range homePreviewEnglish {
		before.MessageKeys = append(before.MessageKeys, key)
		before.Catalogs["en"][key] = english
		before.Catalogs["pl"][key] = seed.Catalogs["pl"][key]
		before.Catalogs["fr"][key] = english
	}
	slices.Sort(before.MessageKeys)
	before.PublishedID, before.Version = after.PublishedID, after.Version
	if !reflect.DeepEqual(after, before) {
		t.Fatal("upgrade changed saved draft data outside the five new UI messages")
	}
	return after
}

func TestDomainMigrationsHomePreviewRejectsCatalogDriftIntegration(t *testing.T) {
	db, runtime := domainQAFixture(t)
	ctx := context.Background()
	provider, err := Provider(db)
	requireNoError(t, err)
	_, err = provider.UpTo(ctx, portalHomeVersion)
	requireNoError(t, err)
	homePreviewPublishedFixture(t, ctx, db)
	_, err = db.ExecContext(ctx, `UPDATE public.ui_message_keys SET placeholders=ARRAY['added'] WHERE message_key=$1`, siteArticlesKey)
	requireNoError(t, err)
	before := homePreviewEditable(t, ctx, db)
	schema := domainQASnapshot(t, db)
	err = Up(ctx, db, runtime)
	if err == nil || !strings.Contains(err.Error(), "publish a complete catalog with the previous application") {
		t.Fatalf("upgrade returned %v for a publication whose key signatures differ from the registry", err)
	}
	if !reflect.DeepEqual(homePreviewEditable(t, ctx, db), before) || domainQASnapshot(t, db) != schema {
		t.Fatal("rejected upgrade changed the installation state, registry, publication or migration history")
	}
	starter, err := siteconfig.ReadInitialDraft(ctx, db)
	requireNoError(t, err)
	if _, exists := starter.Catalogs["en"]["admin.home_intro"]; exists {
		t.Fatal("rejected upgrade registered new starter texts")
	}
}

func homePreviewPublishedFixture(t *testing.T, ctx context.Context, db *sql.DB) (siteconfig.Draft, int64) {
	t.Helper()
	french := Language{Code: "fr", Name: "French", NativeName: "Français", Direction: "ltr"}
	requireNoError(t, ImportLanguages(ctx, db, []Language{french}))
	_, err := db.ExecContext(ctx, `UPDATE public.languages SET is_enabled=true WHERE code IN ('en','pl','fr')`)
	requireNoError(t, err)
	signatures := registeredFixtureSignatures(t, ctx, db)
	input := siteFixture(signatures)
	input.Settings.FallbackLanguage = "pl"
	input.Catalogs["fr"] = fixtureMessages("fr", signatures)
	input.Catalogs["fr"][siteArticlesKey] = "Articles du portail"
	input.LanguageFlags = map[string]string{"fr": `<svg viewBox="0 0 2 2"><rect width="2" height="2" fill="#aabbcc"/></svg>`}
	input.SlugRules = []siteconfig.SlugRule{{LanguageCode: "fr", Character: "ô", Replacement: "portal-o"}}
	editor := siteconfig.NewService(db)
	version, err := editor.SaveDraft(ctx, 1, input)
	requireNoError(t, err)
	_, _, err = editor.Publish(ctx, version)
	requireNoError(t, err)
	tx := beginRoleTx(t, ctx, db, publisherTestRole)
	// An appearance-only publication inherits all catalog rows from the first revision.
	appearance, err := siteconfig.ApplyAppearanceTx(ctx, tx, siteconfig.ScopeVersion(input.Settings.Accent), "#224466")
	requireNoError(t, err)
	requireNoError(t, tx.Commit())
	french.Name = homePreviewImportedFrenchName
	requireNoError(t, ImportLanguages(ctx, db, []Language{french}))
	return input, appearance.Version
}

func homePreviewRuntimeReader(t *testing.T, ctx context.Context, db *sql.DB, role string) *siteconfig.Reader {
	t.Helper()
	runtime := pgx.Identifier{role}.Sanitize()
	tx := beginRoleTx(t, ctx, db, "")
	execSQL(t, ctx, tx, "ALTER ROLE "+runtime+" LOGIN")
	execSQL(t, ctx, tx, "GRANT USAGE ON SCHEMA public TO "+runtime)
	// The predecessor has only the existing site settings read models.
	execSQL(t, ctx, tx, `GRANT SELECT ON public.public_site, public.public_ui_languages, public.public_ui_messages,
public.public_language_flags, public.public_slug_rules TO `+runtime)
	requireNoError(t, tx.Commit())
	config := testpostgres.AdminConfig(t)
	config.User = role
	requireNoError(t, db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&config.Database))
	runtimeDB := Open(config)
	t.Cleanup(func() { _ = runtimeDB.Close() })
	return siteconfig.NewReader(runtimeDB)
}

func homePreviewAdminCatalog(t *testing.T, ctx context.Context, reader *siteconfig.Reader, language string) siteconfig.AdminCatalog {
	t.Helper()
	catalog, err := reader.ReadAdminCatalog(ctx, language, true)
	requireNoError(t, err)
	return catalog
}

func homePreviewEditable(t *testing.T, ctx context.Context, db *sql.DB) siteconfig.Editable {
	t.Helper()
	tx := beginRoleTx(t, ctx, db, publisherTestRole)
	editable, err := siteconfig.ReadEditable(ctx, tx)
	requireNoError(t, err)
	requireNoError(t, tx.Commit())
	return editable
}

func assertHomePreviewPublication(t *testing.T, ctx context.Context, db *sql.DB, reader *siteconfig.Reader, before siteconfig.AdminCatalog) {
	t.Helper()
	previousID := before.Version
	previousFrenchName := before.Language.Name
	localized := homePreviewAdminCatalog(t, ctx, reader, "pl")
	after := homePreviewAdminCatalog(t, ctx, reader, "fr")
	if after.Version == previousID {
		t.Fatal("upgrade did not create a new sealed publication")
	}
	before.Version = after.Version
	before.Language.Name = homePreviewImportedFrenchName
	for index := range before.Languages {
		if before.Languages[index].Code == "fr" {
			before.Languages[index].Name = homePreviewImportedFrenchName
		}
	}
	for key := range homePreviewEnglish {
		if localized.Messages[key] == "" || after.Messages[key] != localized.Messages[key] {
			t.Fatalf("published French text for %s did not fall back to Polish", key)
		}
		before.Messages[key] = localized.Messages[key]
	}
	if !reflect.DeepEqual(after, before) {
		t.Fatal("upgrade changed published texts, settings, flags or slug rules outside the new keys")
	}
	var sealed bool
	var frenchName string
	var inherited, newKeys int
	requireNoError(t, db.QueryRowContext(ctx, `SELECT
 (SELECT sealed FROM public.site_revisions WHERE id=$1),
 (SELECT name FROM public.site_revision_languages WHERE revision_id=$1 AND language_code='fr'),
 (SELECT count(*) FROM public.site_revision_languages WHERE revision_id=$1 AND catalog_revision_id IS NOT NULL),
 (SELECT count(*) FROM public.site_revision_keys WHERE revision_id=$1 AND message_key=ANY($2))`,
		previousID, slices.Collect(maps.Keys(homePreviewEnglish))).Scan(&sealed, &frenchName, &inherited, &newKeys))
	if !sealed || frenchName != previousFrenchName || inherited != 3 || newKeys != 0 {
		t.Fatal("upgrade changed the previous sealed publication or its inherited catalogs")
	}
	rejectSQL(t, ctx, db, publisherTestRole, `UPDATE public.site_revision_messages SET message_value='invalid' WHERE revision_id=$1`, "23514", after.Version)
}

func assertHomePreviewAudiences(t *testing.T, ctx context.Context, reader *siteconfig.Reader) {
	t.Helper()
	entry, err := reader.ReadAdminEntry(ctx, "fr")
	requireNoError(t, err)
	public, err := reader.Read(ctx, "fr", "")
	requireNoError(t, err)
	for key := range homePreviewEnglish {
		if _, found := entry.Messages[key]; found {
			t.Errorf("sign-in exposed admin key %s", key)
		}
		if _, found := public.Messages[key]; found {
			t.Errorf("public API exposed admin key %s", key)
		}
	}
}
