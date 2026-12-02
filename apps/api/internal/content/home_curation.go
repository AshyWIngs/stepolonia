package content

import (
	"context"
	"database/sql"
	"slices"
)

const (
	homeCurationLatest = "latest"
	homeCurationManual = "manual"
	homeCurationLimit  = 3
)

type homeCurationFields struct {
	Mode         Definition
	Slots        [homeCurationLimit]Definition
	TargetTypeID string
	targetKey    string
	namespace    string
}

func homeCurationKeys(namespace string) (string, [homeCurationLimit]string, string) {
	switch namespace {
	case articlesNamespace:
		return "home_articles_mode", [homeCurationLimit]string{"home_article_1", "home_article_2", "home_article_3"}, articleTypeKey
	case eventsNamespace:
		return "home_events_mode", [homeCurationLimit]string{"home_event_1", "home_event_2", "home_event_3"}, eventTypeKey
	default:
		return "", [homeCurationLimit]string{}, ""
	}
}

func isHomePresentationField(key string) bool {
	return key == "home_articles_count" || key == "home_events_count" || isHomeCurationKey(key)
}

func isHomeCurationKey(key string) bool {
	for _, namespace := range []string{articlesNamespace, eventsNamespace} {
		mode, slots, _ := homeCurationKeys(namespace)
		if key == mode || slices.Contains(slots[:], key) {
			return true
		}
	}
	return false
}

func homeCurationSection(schema TypeSchema, namespace string) (homeCurationFields, bool) {
	mode, slots, targetKey := homeCurationKeys(namespace)
	if schema.Key != portalHomeTypeKey || targetKey == "" {
		return homeCurationFields{}, false
	}
	group := homeCurationFields{targetKey: targetKey, namespace: namespace}
	for _, field := range schema.Fields {
		if field.Required || field.Scope != scopeLocalized || field.Visibility != visibilityPublic {
			continue
		}
		if field.Key == mode && homeCurationModeDefinition(field) {
			group.Mode = field
		}
		if index := slices.Index(slots[:], field.Key); index >= 0 && homeCurationSlotDefinition(field) {
			group.Slots[index] = field
		}
	}
	group.TargetTypeID = group.Slots[0].TargetTypeID
	validSlots := !slices.ContainsFunc(group.Slots[:], func(slot Definition) bool {
		return slot.ID == "" || slot.TargetTypeID != group.TargetTypeID
	})
	return group, group.Mode.ID != "" && validSlots
}

func homeCurationSlotDefinition(field Definition) bool {
	return field.Kind == kindRelation && field.TargetTypeID != ""
}

func homeCurationModeDefinition(field Definition) bool {
	if field.Kind != kindEnum {
		return false
	}
	config, err := configFor(field)
	return err == nil && len(config.Codes) == 2 &&
		slices.Contains(config.Codes, homeCurationLatest) && slices.Contains(config.Codes, homeCurationManual)
}

func (group homeCurationFields) containsSlot(fieldID string) bool {
	return slices.ContainsFunc(group.Slots[:], func(slot Definition) bool { return slot.ID == fieldID })
}

func homeCurationRelation(groups []homeCurationFields, relation Relation) bool {
	return relation.Locale != "" && slices.ContainsFunc(groups, func(group homeCurationFields) bool {
		return relation.TargetTypeID == group.TargetTypeID && group.containsSlot(relation.FieldID)
	})
}

func (group homeCurationFields) allowsFields(allows func(string) bool) bool {
	if allows == nil || !allows(group.Mode.ID) {
		return false
	}
	for _, slot := range group.Slots {
		if !allows(slot.ID) {
			return false
		}
	}
	return true
}

func boundHomeCuration(ctx context.Context, tx *sql.Tx, itemID string, schema TypeSchema) ([]homeCurationFields, bool, error) {
	if schema.Key != portalHomeTypeKey || !slices.ContainsFunc(schema.Fields, func(field Definition) bool { return isHomeCurationKey(field.Key) }) {
		return nil, false, nil
	}
	var bound bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.portal_home WHERE item_id=$1)`, itemID).Scan(&bound); err != nil || !bound {
		return nil, false, err
	}
	groups := make([]homeCurationFields, 0, 2)
	for _, namespace := range []string{articlesNamespace, eventsNamespace} {
		if group, ok := homeCurationSection(schema, namespace); ok {
			groups = append(groups, group)
		}
	}
	valid := groups[:0]
	for _, group := range groups {
		var target bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM public.content_types WHERE id=$1 AND key=$2)`,
			group.TargetTypeID, group.targetKey).Scan(&target); err != nil {
			return nil, false, err
		}
		if target {
			valid = append(valid, group)
		}
	}
	return valid, true, nil
}
