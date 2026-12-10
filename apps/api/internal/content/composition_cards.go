package content

import (
	"context"
	"database/sql"
)

// All cards share one snapshot and language. Fetch their translations, labels and links in two indexed batches.
func completeCompositionCards(ctx context.Context, tx *sql.Tx, items []PublicItem, language string) error {
	ids := make([]string, 0, len(items))
	byID := make(map[string]*PublicItem, len(items))
	for i := range items {
		item := &items[i]
		ids = append(ids, item.PublicationID)
		byID[item.PublicationID] = item
		item.Translations = []PublicTranslation{}
		item.Relations = []PublicRelation{}
	}
	if err := loadCardRelations(ctx, tx, ids, byID, language); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT publication_id,language_code,slug,route_namespace,CASE WHEN language_code=$2 THEN display_metadata END FROM public.public_content_items
 WHERE publication_id=ANY($1::uuid[]) ORDER BY language_code COLLATE "C"`, ids, language)
	if err != nil {
		return databaseError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, lang, slug, ns string
		var metadata []byte
		if err = rows.Scan(&id, &lang, &slug, &ns, &metadata); err != nil {
			return err
		}
		item := byID[id]
		if !registeredNamespace(ns) {
			return problem(Unavailable, invalidPublicProjectionCode)
		}
		item.Translations = append(item.Translations, PublicTranslation{Language: lang, Slug: slug, CanonicalURL: publicPath(lang, ns, slug)})
		if lang == language {
			item.FieldLabels, err = publicFieldLabels(metadata, *item)
			if err != nil {
				return err
			}
		}
	}
	return databaseError(rows.Err())
}

func loadCardRelations(ctx context.Context, tx *sql.Tx, ids []string, byID map[string]*PublicItem, language string) error {
	rows, err := tx.QueryContext(ctx, `SELECT publication_id,field_key,target_item_id,target_route_namespace,target_slug FROM public.public_composition_relations
 WHERE publication_id=ANY($1::uuid[]) AND language_code=$2 ORDER BY publication_id,field_key COLLATE "C",position`, ids, language)
	if err != nil {
		return databaseError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id, field, target, namespace, slug string
		if err = rows.Scan(&id, &field, &target, &namespace, &slug); err != nil {
			return err
		}
		item := byID[id]
		if !registeredNamespace(namespace) {
			err = problem(Unavailable, invalidPublicProjectionCode)
			return err
		}
		item.Relations = appendOrderedTarget(item.Relations, field, PublicTarget{ItemID: target, CanonicalURL: publicPath(language, namespace, slug)})
	}
	return rows.Err()
}

// Relations arrive grouped by field and sorted by the stored position.
func appendOrderedTarget(relations []PublicRelation, key string, target PublicTarget) []PublicRelation {
	last := len(relations) - 1
	if last < 0 || relations[last].FieldKey != key {
		return append(relations, PublicRelation{FieldKey: key, Targets: []PublicTarget{target}})
	}
	relations[last].Targets = append(relations[last].Targets, target)
	return relations
}
