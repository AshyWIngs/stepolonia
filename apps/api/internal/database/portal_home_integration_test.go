package database

import (
	"context"
	"errors"
	"testing"
)

func TestDomainMigrationsPortalHomeUpgradeIntegration(t *testing.T) {
	db, role := domainQAFixture(t)
	ctx := context.Background()
	provider, err := Provider(db)
	requireNoError(t, err)
	_, err = provider.UpTo(ctx, contentImagesVersion)
	requireNoError(t, err)
	requireNoError(t, CheckSchema(ctx, db))
	_, err = db.ExecContext(ctx, `UPDATE public.languages SET is_enabled=true WHERE code='pl'`)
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
		t.Fatal("homepage upgrade must preserve languages and expose only the public projection")
	}
	var comment string
	requireNoError(t, db.QueryRowContext(ctx, `SELECT pg_catalog.obj_description('public.public_home_intro'::regclass,'pg_class')`).Scan(&comment))
	if comment == "" {
		t.Fatal("public homepage projection must document its purpose")
	}
	var itemID string
	requireNoError(t, db.QueryRowContext(ctx, `INSERT INTO public.content_items(id,type_id)
 SELECT gen_random_uuid(),id FROM public.content_types WHERE key='article' RETURNING id`).Scan(&itemID))
	if err := BindPortalHome(ctx, db, itemID); !errors.Is(err, ErrInvalidHomeItem) {
		t.Fatalf("binding an article as homepage returned %v", err)
	}
	var empty bool
	requireNoError(t, db.QueryRowContext(ctx, `SELECT NOT EXISTS (SELECT FROM public.portal_home)`).Scan(&empty))
	if !empty {
		t.Fatal("rejected request changed the homepage binding")
	}
}
