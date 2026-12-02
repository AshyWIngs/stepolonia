package content

import (
	"context"
	"database/sql"
	"slices"
)

func checkPublicationRelations(ctx context.Context, tx *sql.Tx, state DraftState, schema TypeSchema, candidate publicationCandidate, intended []string, readable relationAccess) error {
	groups, _, err := boundHomeCuration(ctx, tx, state.ItemID, schema)
	if err != nil {
		return err
	}
	for locale, local := range candidate.Locales {
		for _, group := range groups {
			if err := checkStoredCuration(local, group); err != nil {
				return err
			}
		}
		carriedGroups := groups
		if slices.Contains(intended, locale) {
			carriedGroups = nil
		}
		if err := checkPublicationLocaleRelations(ctx, tx, schema, local, candidate.Relations, carriedGroups, readable); err != nil {
			return err
		}
	}
	return nil
}

func checkPublicationLocaleRelations(ctx context.Context, tx *sql.Tx, schema TypeSchema, local publicationLocale, shared []Relation, carriedGroups []homeCurationFields, readable relationAccess) error {
	checkPublic := slices.Clone(shared)
	var carried []Relation
	for _, relation := range local.Relations {
		if relation.Locale == local.Locale && homeCurationRelation(carriedGroups, relation) {
			carried = append(carried, relation)
		} else {
			checkPublic = append(checkPublic, relation)
		}
	}
	if err := checkCandidateRelations(ctx, tx, schema, checkPublic, local.Locale, true, readable); err != nil || len(carried) == 0 {
		return err
	}
	// The planner retains a locale only from the previous sealed publication
	// on the same schema, shared version and active generation. Preserve its
	// selections and their target-read checks; public reads hide removed targets.
	return checkCandidateRelations(ctx, tx, schema, carried, local.Locale, false, readable)
}

func checkStoredCuration(local publicationLocale, group homeCurationFields) error {
	var ordered [homeCurationLimit]Relation
	for index, slot := range group.Slots {
		position := slices.IndexFunc(local.Relations, func(r Relation) bool { return r.FieldID == slot.ID })
		if position >= 0 {
			ordered[index] = local.Relations[position]
		}
	}
	return validateHomeCurationOrder(local.Values[group.Mode.Key], ordered[:])
}
