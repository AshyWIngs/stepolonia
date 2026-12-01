package database

import (
	"context"
	"reflect"
	"testing"

	"stepolonia/apps/api/internal/siteconfig"
)

func TestDomainMigrationsHomeCurationCatalogUpgradeIntegration(t *testing.T) {
	db, runtime := domainQAFixture(t)
	ctx := context.Background()
	provider, err := Provider(db)
	requireNoError(t, err)
	_, err = provider.UpTo(ctx, homeCurationVersion)
	requireNoError(t, err)
	requireNoError(t, CheckSchema(ctx, db))
	reader := homePreviewRuntimeReader(t, ctx, db, runtime)
	input, version := homePreviewPublishedFixture(t, ctx, db)
	before := homePreviewAdminCatalog(t, ctx, reader, "fr")
	const draftTitle = "Pending site title"
	input.Settings.Title = draftTitle
	editor := siteconfig.NewService(db)
	_, err = editor.SaveDraft(ctx, version, input)
	requireNoError(t, err)

	requireNoError(t, Up(ctx, db, runtime))
	after := homePreviewAdminCatalog(t, ctx, reader, "fr")
	const searchKey = "admin.home_curation_search"
	if after.Messages[searchKey] == "" || after.Messages[siteArticlesKey] != before.Messages[siteArticlesKey] || after.Title != before.Title {
		t.Fatal("catalog upgrade lost an existing publication or failed to add the new labels")
	}
	work := homePreviewEditable(t, ctx, db)
	if work.Settings.Title != draftTitle || work.Catalogs["fr"][searchKey] == "" {
		t.Fatal("catalog upgrade lost pending settings or omitted new labels from the draft")
	}
	visitor, err := reader.Read(ctx, "fr", "")
	requireNoError(t, err)
	if _, leaked := visitor.Messages[searchKey]; leaked {
		t.Fatal("the public site includes a curation editor label")
	}
	requireNoError(t, Up(ctx, db, runtime))
	repeated := homePreviewEditable(t, ctx, db)
	if !reflect.DeepEqual(repeated, work) {
		t.Fatal("rerunning Up changed the migrated curation catalog or pending settings")
	}
}
