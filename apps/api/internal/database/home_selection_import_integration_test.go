package database

import (
	"context"
	"database/sql"
	"testing"

	"stepolonia/apps/api/internal/siteconfig"
)

// The same legacy UI saved different selections into its settings draft and
// publication. The migration must never expose the pending editorial choice.
func TestDomainMigrationsHomeSelectionImportIntegration(t *testing.T) {
	db, _ := domainQAFixture(t)
	ctx := context.Background()
	provider, err := Provider(db)
	requireNoError(t, err)
	_, err = provider.UpTo(ctx, 10)
	requireNoError(t, err)
	home := createHomeSectionOrderFixtures(t, ctx, db)
	previous := publishHomeSectionOrderFixture(t, ctx, db, home, 1, `{"en":null}`)
	tx := beginRoleTx(t, ctx, db, "")
	execSQL(t, ctx, tx, `INSERT INTO public.content_drafts(item_id,type_id,schema_no)
 SELECT id,type_id,2 FROM public.content_items WHERE id=$1`, home)
	execSQL(t, ctx, tx, `INSERT INTO public.content_draft_locales(item_id,locale_code) VALUES ($1,'en')`, home)
	execSQL(t, ctx, tx, `INSERT INTO public.portal_home(item_id) VALUES ($1)`, home)
	requireNoError(t, tx.Commit())

	var first, second string
	create := `INSERT INTO public.content_items(id,type_id) SELECT gen_random_uuid(),type_id FROM public.content_items WHERE id=$1 RETURNING id`
	requireNoError(t, db.QueryRowContext(ctx, create, home).Scan(&first))
	requireNoError(t, db.QueryRowContext(ctx, create, home).Scan(&second))
	draft := siteFixture(registeredFixtureSignatures(t, ctx, db))
	service := siteconfig.NewService(db)
	version, err := service.SaveDraft(ctx, 1, draft)
	requireNoError(t, err)
	prepareSelectionSettings(t, db, first, second)
	_, version, err = service.Publish(ctx, version)
	requireNoError(t, err)
	_, err = service.SaveDraft(ctx, version, draft)
	requireNoError(t, err)
	prepareSelectionSettings(t, db, second, first)
	_, err = provider.Up(ctx)
	requireNoError(t, err)
	requireNoError(t, CheckSchema(ctx, db))
	assertImportedSelections(t, db, home, previous, first, second)
}

func prepareSelectionSettings(t *testing.T, db *sql.DB, first, second string) {
	t.Helper()
	_, err := db.Exec(`UPDATE public.site_revisions r SET home_layout=jsonb_build_object(
 'sections',jsonb_build_array(jsonb_build_object('slot','articles','collection','portal_home','default_limit',5)),
 'section_pins',jsonb_build_object('portal_home',jsonb_build_object('en',jsonb_build_array($1::text,$2::text))))
 FROM public.site_state s WHERE r.id=s.draft_id`, first, second)
	requireNoError(t, err)
}

func assertImportedSelections(t *testing.T, db *sql.DB, home, previous, first, second string) {
	t.Helper()
	var published, draft, history, layout bool
	requireNoError(t, db.QueryRow(`WITH owner AS (SELECT * FROM public.content_items WHERE id=$1),
 selected AS (SELECT f.field_id FROM public.content_fields f JOIN owner ON f.type_id=owner.type_id WHERE f.key='selected_portal_home')
 SELECT
  (SELECT array_agg(r.target_item_id ORDER BY r.position) FROM public.content_publication_relations r JOIN owner ON owner.published_id=r.publication_id
   JOIN selected USING(field_id))=ARRAY[$3::uuid,$4::uuid],
  (SELECT array_agg(r.target_item_id ORDER BY r.position) FROM public.content_draft_relations r JOIN selected USING(field_id)
   WHERE r.item_id=$1)=ARRAY[$4::uuid,$3::uuid],
  EXISTS(SELECT 1 FROM public.content_publications p,owner WHERE p.id=$2 AND p.sealed AND p.id<>owner.published_id AND p.schema_no=1)
   AND NOT EXISTS(SELECT 1 FROM public.content_publication_relations r,selected WHERE r.publication_id=$2 AND r.field_id=selected.field_id),
  EXISTS(SELECT 1 FROM public.content_presentations c JOIN public.content_presentation_revisions p
   ON (c.type_id,c.view_kind,c.variant,c.language_scope,c.published_version)=(p.type_id,p.view_kind,p.variant,p.language_scope,p.version)
   CROSS JOIN LATERAL jsonb_path_query(p.sections,'$[*].blocks[*]') b
   JOIN selected ON b->>'field_id'=selected.field_id::text WHERE p.language_scope='en' AND b @> '{"kind":"feed","fill_from_feed":true}')`,
		home, previous, first, second).Scan(&published, &draft, &history, &layout))
	if !published || !draft || !history || !layout {
		t.Fatalf("selection import: publication=%t draft=%t history=%t layout=%t", published, draft, history, layout)
	}
}
