package content

import (
	"context"
	"database/sql"

	"stepolonia/apps/api/internal/identity"
)

// A withdrawn homepage retains its last sealed composition until it is restored or cleared.
const assignedHomeSnapshot = `SELECT i.id,i.type_id,t.key,p.id AS publication_id,p.presentation_variant
 FROM public.portal_home h JOIN public.content_items i ON i.id=h.item_id JOIN public.content_types t ON t.id=i.type_id
 JOIN LATERAL(SELECT p.id,p.presentation_variant FROM public.content_publications p WHERE p.item_id=i.id AND p.sealed
 ORDER BY (p.id IS NOT DISTINCT FROM i.published_id) DESC,p.revision_no DESC LIMIT 1) p ON true`

func presentationAffectsHome(ctx context.Context, tx *sql.Tx, typeID string, scope PresentationScope) (bool, error) {
	var affects bool
	err := tx.QueryRowContext(ctx, `WITH root AS (`+assignedHomeSnapshot+`), layouts AS (
 SELECT root.type_id,l.code,d.* FROM root CROSS JOIN public.public_languages l
 CROSS JOIN LATERAL(SELECT d.sections,d.variant,d.language_scope FROM public.public_presentations d
 WHERE d.type_key=root.key AND d.view_kind='detail' AND d.variant IN ('',root.presentation_variant) AND d.language_scope IN ('',l.code)
 ORDER BY (d.variant=root.presentation_variant) DESC,(d.language_scope=l.code) DESC LIMIT 1) d
 WHERE $4='' OR l.code=$4)
 SELECT EXISTS(SELECT 1 FROM layouts WHERE type_id=$1::uuid AND $2='detail' AND variant=$3 AND language_scope=$4)
 OR ($2='card' AND EXISTS(SELECT 1 FROM layouts h CROSS JOIN LATERAL jsonb_array_elements(h.sections) s
 CROSS JOIN LATERAL jsonb_array_elements(s->'blocks') b
 WHERE b->>'kind'='feed' AND b->>'source_type_id'=$1::text AND ($4=h.code OR NOT EXISTS(
 SELECT 1 FROM public.public_presentations c JOIN public.content_types t ON c.type_key=t.key
 WHERE t.id=$1::uuid AND c.view_kind='card' AND c.language_scope=h.code))))`, typeID, scope.View, scope.Variant, scope.Language).Scan(&affects)
	return affects, err
}

// Check the variant and only the fields that determine effective homepage curation.
// Ordinary text edits retain the existing publication authorization.
func requireHomeCompositionPublication(ctx context.Context, tx *sql.Tx, session identity.Session, state DraftState, locales []string) error {
	var changed bool
	err := tx.QueryRowContext(ctx, `WITH root AS (`+assignedHomeSnapshot+`), layouts AS (
 SELECT l.lang,root.*,d.sections FROM root CROSS JOIN unnest($3::text[]) l(lang)
 CROSS JOIN LATERAL(SELECT sections FROM public.public_presentations p WHERE p.type_key=root.key AND p.view_kind='detail'
 AND p.variant IN ('',root.presentation_variant) AND p.language_scope IN ('',l.lang)
 ORDER BY (p.variant=root.presentation_variant) DESC,(p.language_scope=l.lang) DESC LIMIT 1) d WHERE root.id=$1
 ), bindings AS (
 SELECT h.lang,h.id,h.publication_id,h.type_id,b.value
 FROM layouts h CROSS JOIN LATERAL jsonb_array_elements(h.sections) s CROSS JOIN LATERAL jsonb_array_elements(s->'blocks') b
 WHERE b->>'kind'='feed'
 ), relevant AS (
 SELECT b.*, field.field_id FROM bindings b CROSS JOIN LATERAL (
 SELECT jsonb_array_elements_text(b.value->'pin_field_ids') AS field_id UNION ALL SELECT b.value->>'field_id' UNION ALL SELECT b.value->>'mode_field_id' UNION ALL SELECT b.value->>'limit_field_id' UNION ALL SELECT b.value->>'omit_if_field_id') field WHERE field.field_id IS NOT NULL)
 SELECT EXISTS(SELECT 1 FROM root WHERE id=$1 AND presentation_variant<>$2)
 OR EXISTS(SELECT 1 FROM relevant r JOIN public.content_fields f ON f.type_id=r.type_id AND f.field_id=r.field_id::uuid
 JOIN public.content_drafts d ON d.item_id=r.id JOIN public.content_publications p ON p.id=r.publication_id
 LEFT JOIN public.content_draft_locales dl ON dl.item_id=r.id AND dl.locale_code=r.lang
 LEFT JOIN public.content_publication_locales pl ON pl.publication_id=r.publication_id AND pl.locale_code=r.lang
 WHERE coalesce(d.shared_values->f.key,dl.scalar_values->f.key) IS DISTINCT FROM coalesce(p.shared_values->f.key,pl.scalar_values->f.key)
 OR (SELECT array_agg(target_item_id ORDER BY position) FROM public.content_draft_relations WHERE item_id=r.id AND field_id=f.field_id AND locale_scope IN ('',r.lang))
 IS DISTINCT FROM (SELECT array_agg(target_item_id ORDER BY position) FROM public.content_publication_relations WHERE publication_id=r.publication_id AND field_id=f.field_id AND locale_scope IN ('',r.lang)))`, state.ItemID, state.PresentationVariant, locales).Scan(&changed)
	if err != nil || !changed {
		return err
	}
	return session.RequireHomepageManagement(ctx, tx)
}
