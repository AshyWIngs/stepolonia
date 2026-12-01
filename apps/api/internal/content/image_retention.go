package content

import (
	"context"
	"database/sql"
)

func checkImageCapacity(ctx context.Context, tx *sql.Tx, size int) error {
	if err := discardExpiredImages(ctx, tx); err != nil {
		return err
	}
	var full bool
	err := tx.QueryRowContext(ctx, `SELECT count(*) >= $1 OR COALESCE(sum(octet_length(raster_bytes)),0) > $2 FROM public.content_images`,
		maxInstallationImages, maxInstallationImageBytes-size).Scan(&full)
	if err != nil {
		return err
	}
	if full {
		return problem(Conflict, "image_limit")
	}
	return nil
}

// The installation mutex serializes pruning, uploading, draft saves and
// publication. Ordinary Markdown may mention an image in alternate forms,
// so any occurrence of the ID in a current draft is treated as a reference.
func discardExpiredImages(ctx context.Context, tx *sql.Tx) error {
	_, err := tx.ExecContext(ctx, `DELETE FROM public.content_images WHERE id IN (
 SELECT a.id FROM public.content_images a
 WHERE a.retained_at < statement_timestamp() - INTERVAL '7 days'
 AND NOT EXISTS(SELECT 1 FROM public.content_publication_images p WHERE p.image_id=a.id)
 AND NOT EXISTS(SELECT 1 FROM public.content_drafts d WHERE d.item_id=a.item_id
  AND strpos(lower(d.shared_values::text),a.id::text) > 0)
 AND NOT EXISTS(SELECT 1 FROM public.content_draft_locales l WHERE l.item_id=a.item_id
  AND strpos(lower(l.scalar_values::text),a.id::text) > 0)
 -- The installation cap already bounds the candidates. A fixed smaller
 -- batch can miss the only removable assets when a quota is exhausted.
 )`)
	return err
}
