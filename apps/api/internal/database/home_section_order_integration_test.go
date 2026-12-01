package database

import (
	"context"
	"database/sql"
	"maps"
	"stepolonia/apps/api/internal/content"
	"testing"
)

const homeSectionChoices = `{"en":"articles_first","pl":"events_first","kk":23,"ru":"unknown_order"}`

func TestDomainMigrationsHomeSectionOrderUpgradeIntegration(t *testing.T) {
	db, runtime := domainQAFixture(t)
	ctx := context.Background()
	provider, err := Provider(db)
	requireNoError(t, err)
	_, err = provider.UpTo(ctx, homePreviewVersion)
	requireNoError(t, err)
	requireNoError(t, CheckSchema(ctx, db))
	requireNoError(t, content.SeedInitialRegistry(ctx, db))
	page := createHomeSectionOrderFixtures(t, ctx, db)
	original := publishHomeSectionOrderFixture(t, ctx, db, page, 1, `{"en":null}`)
	requireNoError(t, BindPortalHome(ctx, db, page))

	requireNoError(t, Up(ctx, db, runtime))
	assertHomeSectionOrderReady(t, ctx, db, page, original)
	assertHomeSectionOrder(t, ctx, db, runtime, nil)
	assertHomeSectionOrderBoundary(t, ctx, db, runtime)

	current := publishHomeSectionOrderFixture(t, ctx, db, page, 2, homeSectionChoices)
	orders := map[string]string{"en": "articles_first", "pl": "events_first"}
	assertHomeSectionOrder(t, ctx, db, runtime, orders)
	_, err = provider.DownTo(ctx, homePreviewVersion)
	requireNoError(t, err)
	requireNoError(t, CheckSchema(ctx, db))
	assertHomeSectionOrderReady(t, ctx, db, page, current)
	requireNoError(t, Up(ctx, db, runtime))
	assertHomeSectionOrder(t, ctx, db, runtime, orders)
	testHomeSectionOrderVisibility(t, ctx, db, runtime, page, orders)
}

func createHomeSectionOrderFixtures(t *testing.T, ctx context.Context, db *sql.DB) string {
	t.Helper()
	tx := beginRoleTx(t, ctx, db, "")
	execSQL(t, ctx, tx, `UPDATE public.languages SET is_enabled=true WHERE code IN ('en','pl','ru','kk');
INSERT INTO public.content_types(id,key,route_namespace) VALUES(gen_random_uuid(),'portal_home','home');
INSERT INTO public.content_schemas(type_id,schema_no)
SELECT t.id,n FROM public.content_types t CROSS JOIN generate_series(1,8) AS n WHERE t.key='portal_home';
INSERT INTO public.content_fields(type_id,field_id,key)
SELECT t.id,gen_random_uuid(),field.key FROM public.content_types t
CROSS JOIN (VALUES ('title'),('body'),('home_sections_order')) AS field(key) WHERE t.key='portal_home';
INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,required,config)
SELECT t.id,s.schema_no,f.field_id,
 CASE f.key WHEN 'body' THEN 'markdown' WHEN 'home_sections_order' THEN CASE WHEN s.schema_no=3 THEN 'string' ELSE 'enum' END ELSE 'string' END,
 CASE WHEN f.key='home_sections_order' AND s.schema_no=5 THEN 'shared' ELSE 'localized' END,
 CASE WHEN f.key='home_sections_order' AND s.schema_no=4 THEN 'private' ELSE 'public' END,
 f.key<>'home_sections_order' OR s.schema_no=6,
 CASE WHEN f.key='home_sections_order' AND s.schema_no<>3 THEN CASE s.schema_no
   WHEN 7 THEN '{"codes":["articles_first","events_first","other"]}'::jsonb
   WHEN 8 THEN '{"codes":["events_first","articles_first"]}'::jsonb
   ELSE '{"codes":["articles_first","events_first"]}'::jsonb END ELSE '{}'::jsonb END
FROM public.content_types t JOIN public.content_schemas s ON s.type_id=t.id JOIN public.content_fields f ON f.type_id=t.id
WHERE t.key='portal_home' AND (s.schema_no>1 OR f.key<>'home_sections_order');
UPDATE public.content_schemas SET sealed=true WHERE type_id=(SELECT id FROM public.content_types WHERE key='portal_home')`)
	create := `INSERT INTO public.content_items(id,type_id) SELECT gen_random_uuid(),id FROM public.content_types WHERE key='portal_home' RETURNING id`
	var home, other string
	requireNoError(t, tx.QueryRowContext(ctx, create).Scan(&home))
	requireNoError(t, tx.QueryRowContext(ctx, create).Scan(&other))
	requireNoError(t, tx.Commit())
	publishHomeSectionOrderFixture(t, ctx, db, other, 2, `{"ru":"events_first"}`)
	return home
}

func publishHomeSectionOrderFixture(t *testing.T, ctx context.Context, db *sql.DB, itemID string, schema int, orders string) string {
	t.Helper()
	tx := beginRoleTx(t, ctx, db, publisherTestRole)
	var publication string
	requireNoError(t, tx.QueryRowContext(ctx, `INSERT INTO public.content_publications(id,item_id,type_id,schema_no,revision_no,shared_seq)
 SELECT gen_random_uuid(),i.id,i.type_id,$2,1+(SELECT count(*) FROM public.content_publications WHERE item_id=i.id),1
 FROM public.content_items i WHERE i.id=$1 RETURNING id`, itemID, schema).Scan(&publication))
	execSQL(t, ctx, tx, `INSERT INTO public.content_routes(namespace,locale_code,slug,type_id,item_id)
 SELECT 'home',locale,'page-'||i.id,i.type_id,i.id FROM public.content_items i
 CROSS JOIN jsonb_object_keys($2::jsonb) AS locale WHERE i.id=$1 ON CONFLICT DO NOTHING`, itemID, orders)
	execSQL(t, ctx, tx, `INSERT INTO public.content_publication_locales(publication_id,item_id,locale_code,locale_generation,slug,scalar_values)
 SELECT $1,r.item_id,r.locale_code,l.generation,r.slug,
 jsonb_build_object('title','Sample homepage','body','Homepage introduction','home_sections_order',choice.value)
 FROM public.content_routes r JOIN public.languages l ON l.code=r.locale_code
 JOIN jsonb_each($3::jsonb) AS choice ON choice.key=r.locale_code WHERE r.item_id=$2`, publication, itemID, orders)
	execSQL(t, ctx, tx, `UPDATE public.content_publications SET sealed=true WHERE id=$1`, publication)
	execSQL(t, ctx, tx, `UPDATE public.content_items SET published_id=$1,version=version+1 WHERE id=$2`, publication, itemID)
	requireNoError(t, tx.Commit())
	return publication
}

func assertHomeSectionOrderReady(t *testing.T, ctx context.Context, db *sql.DB, itemID, publicationID string) {
	t.Helper()
	var preserved bool
	requireNoError(t, db.QueryRowContext(ctx, `SELECT
 EXISTS(SELECT 1 FROM public.portal_home h JOIN public.content_items i ON i.id=h.item_id
 WHERE h.item_id=$1 AND i.published_id=$2)
 AND EXISTS(SELECT 1 FROM public.public_home_intro WHERE language_code='en' AND title='Sample homepage' AND body='Homepage introduction')`,
		itemID, publicationID).Scan(&preserved))
	if !preserved {
		t.Fatal("migration changed the home binding, publication or introduction")
	}
}

func assertHomeSectionOrder(t *testing.T, ctx context.Context, db *sql.DB, role string, want map[string]string) {
	t.Helper()
	tx := beginRoleTx(t, ctx, db, role)
	rows, err := tx.QueryContext(ctx, `SELECT language_code,section_order FROM public.public_home_section_order`)
	requireNoError(t, err)
	defer func() { _ = rows.Close() }()
	got := make(map[string]string)
	for rows.Next() {
		var language, order string
		requireNoError(t, rows.Scan(&language, &order))
		if _, duplicate := got[language]; duplicate {
			t.Fatalf("multiple homepage section orders for %s", language)
		}
		got[language] = order
	}
	requireNoError(t, rows.Err())
	requireNoError(t, tx.Commit())
	if !maps.Equal(got, want) {
		t.Fatalf("published homepage section orders = %v, want %v", got, want)
	}
}

func assertHomeSectionOrderBoundary(t *testing.T, ctx context.Context, db *sql.DB, runtime string) {
	t.Helper()
	var canWrite bool
	var comment string
	requireNoError(t, db.QueryRowContext(ctx, `SELECT
 pg_catalog.has_table_privilege($1,'public.public_home_section_order','INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER'),
 pg_catalog.obj_description('public.public_home_section_order'::regclass,'pg_class')`, runtime).Scan(&canWrite, &comment))
	if canWrite || comment == "" {
		t.Fatal("the section order view must be read-only and documented")
	}
	rejectSQL(t, ctx, db, runtime, `SELECT * FROM public.portal_home`, "42501")
	rejectSQL(t, ctx, db, runtime, `SELECT * FROM public.content_publication_locales`, "42501")
	rejectSQL(t, ctx, db, publisherTestRole, `SELECT * FROM public.public_home_section_order`, "42501")
}

func testHomeSectionOrderVisibility(t *testing.T, ctx context.Context, db *sql.DB, runtime, page string, want map[string]string) {
	t.Helper()
	_, err := db.ExecContext(ctx, `UPDATE public.languages SET is_enabled=false WHERE code='en';
UPDATE public.languages SET is_enabled=true WHERE code='en'`)
	requireNoError(t, err)
	assertHomeSectionOrder(t, ctx, db, runtime, map[string]string{"pl": want["pl"]})
	for _, schema := range []int{3, 4, 5, 6, 7} {
		publishHomeSectionOrderFixture(t, ctx, db, page, schema, homeSectionChoices)
		assertHomeSectionOrder(t, ctx, db, runtime, nil)
	}
	publishHomeSectionOrderFixture(t, ctx, db, page, 8, homeSectionChoices)
	assertHomeSectionOrder(t, ctx, db, runtime, want)
}
