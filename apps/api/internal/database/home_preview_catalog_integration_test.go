package database

import (
	"context"
	"database/sql"
	"testing"

	"github.com/jackc/pgx/v5"
	"stepolonia/apps/api/internal/siteconfig"
	"stepolonia/apps/api/internal/testpostgres"
)

var homeEditorEnglish = map[string]string{
	"admin.home_curation_search":    "Search published materials",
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
	for key, want := range homeEditorEnglish {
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
	_, err = db.ExecContext(ctx, `UPDATE public.languages SET is_enabled=true WHERE code IN ('en','pl')`)
	requireNoError(t, err)
	editor := siteconfig.NewService(db)
	version, err := editor.SaveDraft(ctx, 1, siteFixture(registeredFixtureSignatures(t, ctx, db)))
	requireNoError(t, err)
	_, _, err = editor.Publish(ctx, version)
	requireNoError(t, err)
	assertHomePreviewAudiences(t, ctx, homePreviewRuntimeReader(t, ctx, db, runtime))
}

func homePreviewRuntimeReader(t *testing.T, ctx context.Context, db *sql.DB, role string) *siteconfig.Reader {
	t.Helper()
	runtime := pgx.Identifier{role}.Sanitize()
	tx := beginRoleTx(t, ctx, db, "")
	execSQL(t, ctx, tx, "ALTER ROLE "+runtime+" LOGIN")
	requireNoError(t, tx.Commit())
	config := testpostgres.AdminConfig(t)
	config.User = role
	requireNoError(t, db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&config.Database))
	runtimeDB := Open(config)
	t.Cleanup(func() { _ = runtimeDB.Close() })
	return siteconfig.NewReader(runtimeDB)
}

func assertHomePreviewAudiences(t *testing.T, ctx context.Context, reader *siteconfig.Reader) {
	t.Helper()
	entry, err := reader.ReadAdminEntry(ctx, "pl")
	requireNoError(t, err)
	public, err := reader.Read(ctx, "pl", "")
	requireNoError(t, err)
	for key := range homeEditorEnglish {
		if _, found := entry.Messages[key]; found {
			t.Errorf("sign-in exposed admin key %s", key)
		}
		if _, found := public.Messages[key]; found {
			t.Errorf("public API exposed admin key %s", key)
		}
	}
}
