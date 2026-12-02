package database

import (
	"context"
	"database/sql"
	"testing"
)

func TestDomainMigrationsHomeCurationIntegration(t *testing.T) {
	db, runtime := domainQAFixture(t)
	ctx := context.Background()
	requireNoError(t, Up(ctx, db, runtime))
	assertHomeCurationReadModel(t, ctx, db, runtime)
	rejectSQL(t, ctx, db, publisherTestRole, `SELECT * FROM public.public_home_curation`, "42501")
	rejectSQL(t, ctx, db, runtime, `SELECT * FROM public.content_publication_relations`, "42501")
}

func assertHomeCurationReadModel(t *testing.T, ctx context.Context, db *sql.DB, runtime string) {
	t.Helper()
	tx := beginRoleTx(t, ctx, db, runtime)
	var count int
	requireNoError(t, tx.QueryRowContext(ctx, `SELECT count(*) FROM public.public_home_curation`).Scan(&count))
	requireNoError(t, tx.Commit())
	var canWrite bool
	var comment string
	requireNoError(t, db.QueryRowContext(ctx, `SELECT
 pg_catalog.has_table_privilege($1,'public.public_home_curation','INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER'),
 pg_catalog.obj_description('public.public_home_curation'::regclass,'pg_class')`, runtime).Scan(&canWrite, &comment))
	if count != 0 || canWrite || comment == "" {
		t.Fatal("fresh curation read model must be empty, read-only and documented")
	}
}
