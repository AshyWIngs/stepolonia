package content

import (
	"context"
	"database/sql"
	"encoding/json"

	"maps"
	"slices"
	"strconv"

	"stepolonia/apps/api/internal/identity"
)

func boundText(item PublicItem, key string) string {
	v, ok := item.Localized[key]
	if !ok {
		v = item.Shared[key]
	}
	var text string
	_ = json.Unmarshal(v.Value, &text)
	return text
}

func (layout resolvedLayout) feed(ctx context.Context, tx *sql.Tx, item PublicItem, b PresentationBlock, session *identity.Session) (ComposedBlock, error) {
	source := layout.sources[b.SourceTypeID]
	block := ComposedBlock{DisplayBlock: DisplayBlock{Kind: feedBlock, Label: source.label, URL: collectionURL(item.Language, source.namespace), CardStyle: b.CardStyle}}
	if caption := b.Captions[item.Language]; caption != "" {
		block.Label = caption
	}
	if source.key == "" {
		return block, nil
	}
	items, err := layout.feedItems(ctx, tx, item, b, session)
	if err != nil {
		return block, err
	}
	if len(items) == 0 {
		return block, nil
	}
	if err = completeCompositionCards(ctx, tx, items, item.Language); err != nil {
		return block, err
	}
	card, err := publishedLayout(ctx, tx, source.key, item.Language, cardView, "")
	if err != nil {
		return block, err
	}
	for _, i := range items {
		if session != nil {
			if err := projectPreviewCard(ctx, tx, *session, &i); err != nil {
				return block, err
			}
		}
		block.Cards = append(block.Cards, card.card(i))
	}
	return block, nil
}

func (layout resolvedLayout) feedItems(ctx context.Context, tx *sql.Tx, item PublicItem, b PresentationBlock, session *identity.Session) ([]PublicItem, error) {
	limit := b.Limit
	if configured, err := strconv.Atoi(boundText(item, layout.fields[b.LimitFieldID])); err == nil && configured >= 1 && configured <= 12 {
		limit = configured
	}
	pins := layout.pins(item, b)
	query := `WITH page AS MATERIALIZED (SELECT m.*,array_position($5::uuid[],m.item_id) AS card_position FROM public.public_content_feed m WHERE m.type_key=$1 AND m.language_code=$2`
	args := []any{layout.sources[b.SourceTypeID].key, item.Language, limit, 0, pins}
	if b.FieldID != "" && !b.FillFromFeed {
		query += " AND m.item_id=ANY($5::uuid[])"
	}
	if session != nil {
		// Filter before sampling the page. A missing item or title grant cannot affect card counts or ordering.
		query += ` AND EXISTS(SELECT 1 FROM public.user_roles ur JOIN public.content_types t ON t.id=$7::uuid AND t.enabled JOIN public.roles r ON r.id=ur.role_id AND r.state='active'
 JOIN public.role_grants g ON g.role_id=r.id AND g.type_id=$7::uuid AND g.operation='content.items.read' AND g.scope='content'
 JOIN public.grant_fields gf ON gf.grant_id=g.id JOIN public.content_fields f ON (f.type_id,f.field_id)=(gf.type_id,gf.field_id) AND f.key='title'
 WHERE ur.user_id=$6 AND (g.object_scope='any' OR g.object_scope='assigned' AND EXISTS(SELECT 1 FROM public.content_item_assignments a WHERE a.item_id=m.item_id AND a.user_id=ur.user_id)))`
		args = append(args, session.UserID(), b.SourceTypeID)
	}
	order := " ORDER BY card_position ASC NULLS LAST,m.published_at DESC,m.item_id DESC"
	if b.Order == "oldest" {
		order = " ORDER BY card_position ASC NULLS LAST,m.published_at ASC,m.item_id DESC"
	}
	rows, err := tx.QueryContext(ctx, query+order+publicPageCards+order, args...)
	return scanItemRows(rows, err, true)
}

func projectPreviewCard(ctx context.Context, tx *sql.Tx, session identity.Session, item *PublicItem) error {
	read, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, item.ItemID)
	if err != nil {
		return err
	}
	visible, err := previewFieldKeys(ctx, tx, read)
	if err != nil {
		return err
	}
	if !visible[slugFieldKey] {
		item.Slug = ""
		item.CanonicalURL = ""
		item.Translations = []PublicTranslation{}
	}
	maps.DeleteFunc(item.Localized, func(key string, _ PublicFieldValue) bool { return !visible[key] })
	maps.DeleteFunc(item.Shared, func(key string, _ PublicFieldValue) bool { return !visible[key] })
	maps.DeleteFunc(item.FieldLabels, func(key, _ string) bool { return !visible[key] })
	links := []PublicRelation{}
	for _, r := range item.Relations {
		if !visible[r.FieldKey] || len(r.Targets) == 0 {
			continue
		}
		for _, target := range r.Targets {
			url, err := previewTargetURL(ctx, tx, session, target.ItemID, item.Language)
			if err != nil {
				return err
			}
			if url != "" {
				links = appendOrderedTarget(links, r.FieldKey, PublicTarget{ItemID: target.ItemID, CanonicalURL: url})
			}
		}
	}
	item.Relations = links
	prunePreviewLabels(item)
	return nil
}

func (layout resolvedLayout) pins(item PublicItem, b PresentationBlock) []string {
	pins := []string{}
	if b.ModeFieldID != "" && boundText(item, layout.fields[b.ModeFieldID]) != "manual" {
		return pins
	}
	if b.FieldID != "" {
		for _, target := range selectedTargets(item, layout.fields[b.FieldID]) {
			pins = append(pins, target.ItemID)
		}
		return pins
	}
	for _, id := range b.PinFieldIDs {
		r, ok := selectedRelation(item, layout.fields[id])
		if ok && !slices.Contains(pins, r.ItemID) {
			pins = append(pins, r.ItemID)
		}
	}
	return pins
}

func previewFieldKeys(ctx context.Context, tx *sql.Tx, read identity.ContentItemAccess) (map[string]bool, error) {
	fields, err := tx.QueryContext(ctx, `SELECT key FROM public.content_fields WHERE type_id=$1 AND field_id=ANY($2::uuid[])`, read.TypeID, read.FieldIDs())
	if err != nil {
		return nil, err
	}
	visible := map[string]bool{}
	for fields.Next() {
		var key string
		if err = fields.Scan(&key); err != nil {
			break
		}
		visible[key] = true
	}
	if err == nil {
		err = fields.Err()
	}
	_ = fields.Close()
	if err != nil {
		return nil, err
	}
	return visible, nil
}
