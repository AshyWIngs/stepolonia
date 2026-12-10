package content

import (
	"context"
	"database/sql"
)

func saveRelationList(ctx context.Context, tx *sql.Tx, state DraftState, field Definition, list RelationList, readable relationAccess) error {
	targets, err := list.selectedTargets()
	if err != nil {
		return err
	}
	// Replacing a projected list must not silently remove targets the editor cannot see.
	for _, before := range state.Relations {
		if before.FieldID == field.ID && before.Locale == list.Locale {
			targets[before.TargetItemID] = before.Position
		}
	}
	for id, position := range targets {
		allowed, err := readable(Relation{Position: position, FieldID: field.ID, Locale: list.Locale, TargetTypeID: field.TargetTypeID, TargetItemID: id})
		if err != nil {
			return err
		}
		if !allowed {
			return problem(Forbidden, relationEditDeniedCode)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM public.content_draft_relations WHERE item_id=$1 AND field_id=$2 AND locale_scope=$3`, state.ItemID, field.ID, list.Locale); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.content_draft_relations(item_id,type_id,schema_no,field_id,locale_scope,target_type_id,target_item_id,position)
 SELECT $1,$2,$3,$4,$5,$6,selected.id,selected.position FROM unnest($7::uuid[]) WITH ORDINALITY selected(id,position)`,
		state.ItemID, state.TypeID, state.SchemaNo, field.ID, list.Locale, field.TargetTypeID, list.ItemIDs)
	return err
}

func (list RelationList) selectedTargets() (map[string]int, error) {
	if list.ItemIDs == nil || len(list.ItemIDs) > MaxRelationListItems {
		return nil, problem(Validation, invalidRelationCode)
	}
	targets := make(map[string]int, len(list.ItemIDs))
	for index, id := range list.ItemIDs {
		if targets[id] != 0 || !validImageID(id) {
			return nil, problem(Validation, invalidRelationCode)
		}
		targets[id] = index + 1
	}
	return targets, nil
}
