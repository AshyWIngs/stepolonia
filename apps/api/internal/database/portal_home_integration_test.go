package database

import (
	"context"
	"testing"
)

func TestDomainMigrationsPortalHomeIntegration(t *testing.T) {
	db, role := domainQAFixture(t)
	ctx := context.Background()
	requireNoError(t, Up(ctx, db, role))
	_, err := db.ExecContext(ctx, `UPDATE public.languages SET is_enabled=true WHERE code='pl'`)
	requireNoError(t, err)
	requireNoError(t, Up(ctx, db, role))
	requireNoError(t, CheckSchema(ctx, db))
	var languagePreserved, publicRead, privateRead, privateWrite bool
	requireNoError(t, db.QueryRowContext(ctx, `SELECT
 EXISTS(SELECT 1 FROM public.languages WHERE code='pl' AND is_enabled),
 pg_catalog.has_table_privilege($1,'public.public_home_intro','SELECT'),
 pg_catalog.has_table_privilege($1,'public.portal_home','SELECT'),
 pg_catalog.has_table_privilege($1,'public.portal_home','INSERT,UPDATE,DELETE')`, role).
		Scan(&languagePreserved, &publicRead, &privateRead, &privateWrite))
	if !languagePreserved || !publicRead || privateRead || privateWrite {
		t.Fatal("repeated Up must preserve languages and expose only the public projection")
	}
	var runtimeMayAssign, publisherMayAssign, publisherLegacy bool
	requireNoError(t, db.QueryRowContext(ctx, `SELECT
 pg_catalog.has_function_privilege($1,'public.change_portal_home(uuid,boolean,bigint)','EXECUTE'),
 pg_catalog.has_function_privilege('sp_publisher','public.change_portal_home(uuid,boolean,bigint)','EXECUTE'),
 pg_catalog.has_function_privilege('sp_publisher','public.set_portal_home_selection(uuid)','EXECUTE')`, role).
		Scan(&runtimeMayAssign, &publisherMayAssign, &publisherLegacy))
	if runtimeMayAssign || !publisherMayAssign || publisherLegacy {
		t.Fatal("homepage assignment must be limited to the publisher boundary")
	}
	var comment string
	requireNoError(t, db.QueryRowContext(ctx, `SELECT pg_catalog.obj_description('public.public_home_intro'::regclass,'pg_class')`).Scan(&comment))
	if comment == "" {
		t.Fatal("public homepage projection must document its purpose")
	}
	rejectSQL(t, ctx, db, role, `SELECT public.change_portal_home(gen_random_uuid(),true,1)`, "42501")
}
