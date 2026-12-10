package content

import (
	"context"
	"database/sql"
)

func readDirectHomePinArray(ctx context.Context, tx *sql.Tx, collection, language string) (string, bool, error) {
	var direct bool
	var pins string
	err := tx.QueryRowContext(ctx, `SELECT count(*)>0,coalesce(array_agg(target_item_id ORDER BY card_position)
 FILTER (WHERE target_item_id IS NOT NULL)::text,'{}')
 FROM public.public_home_direct_pins WHERE language_code=$1 AND target_type_key=$2`, language, collection).Scan(&direct, &pins)
	return pins, direct, err
}
