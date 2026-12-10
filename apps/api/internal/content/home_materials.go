package content

import (
	"context"
	"database/sql"
)

const homeMaterialPageSize = 20

type HomeMaterial struct {
	ID            string `json:"id" format:"uuid"`
	CollectionKey string `json:"collection_key"`
	Title         string `json:"title"`
	Slug          string `json:"slug"`
	Language      string `json:"language"`
}

type HomeMaterialPage struct {
	Items      []HomeMaterial `json:"items" nullable:"false"`
	NextOffset *int           `json:"next_offset" nullable:"true"`
}

// ReadHomeMaterials uses published titles only. Keep the active material on the
// first page, selecting a title in the installation language when available.
func ReadHomeMaterials(ctx context.Context, tx *sql.Tx, collectionKey, assignedItemID string, offset int) (HomeMaterialPage, error) {
	page := HomeMaterialPage{Items: []HomeMaterial{}}
	rows, err := tx.QueryContext(ctx, `WITH materials AS (
 SELECT DISTINCT ON (p.item_id) p.item_id, p.type_key, p.language_code, p.slug,
 COALESCE(NULLIF(p.localized_values->>'title',''), p.slug) AS title
 FROM public.public_content_items p JOIN public.content_types t ON t.key=p.type_key
 WHERE p.type_key=$1 AND (p.item_id::text=$2 OR t.enabled AND EXISTS (
  SELECT 1 FROM jsonb_each(p.field_metadata) AS field(key, metadata)
  WHERE field.metadata @> '{"kind":"markdown","scope":"localized"}'::jsonb
    AND jsonb_typeof(p.localized_values->field.key)='string'
 ))
 ORDER BY p.item_id, (p.language_code=(SELECT r.default_language FROM public.site_state s
 JOIN public.site_revisions r ON r.id=s.published_id WHERE s.singleton)) DESC, p.language_code
)
SELECT item_id::text,type_key,title,slug,language_code FROM materials
ORDER BY (item_id::text=$2) DESC, lower(title), item_id LIMIT $3 OFFSET $4`, collectionKey, assignedItemID, homeMaterialPageSize+1, offset)
	if err != nil {
		return page, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var item HomeMaterial
		if err := rows.Scan(&item.ID, &item.CollectionKey, &item.Title, &item.Slug, &item.Language); err != nil {
			return page, err
		}
		page.Items = append(page.Items, item)
	}
	if len(page.Items) > homeMaterialPageSize {
		next := offset + homeMaterialPageSize
		page.NextOffset = &next
		page.Items = page.Items[:homeMaterialPageSize]
	}
	return page, rows.Err()
}

// PublishedHomeMaterialCollection looks up only public, currently enabled
// content when the editor proposes a new homepage assignment.
func PublishedHomeMaterialCollection(ctx context.Context, tx *sql.Tx, itemID string) (string, error) {
	var key string
	err := tx.QueryRowContext(ctx, `SELECT p.type_key FROM public.public_content_items p
 JOIN public.content_types t ON t.key=p.type_key WHERE p.item_id=$1 AND t.enabled LIMIT 1`, itemID).Scan(&key)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return key, err
}

// HasPublishedHomeIntro checks the two mandatory bindings against published
// snapshots. Optional bindings can be empty on any individual translation.
func HasPublishedHomeIntro(ctx context.Context, tx *sql.Tx, itemID string, intro HomeIntroFields) (bool, error) {
	var compatible bool
	err := tx.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT FROM public.public_content_items p JOIN public.content_types t ON t.key=p.type_key
 WHERE p.item_id=$1::uuid AND t.enabled
 AND p.field_metadata->$2::text->>'kind'='string' AND jsonb_typeof(p.localized_values->$2::text)='string'
 AND p.field_metadata->$3::text->>'kind'='markdown' AND jsonb_typeof(p.localized_values->$3::text)='string'
)`, itemID, intro.Title, intro.Body).Scan(&compatible)
	return compatible, err
}
