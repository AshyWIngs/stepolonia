package content

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"stepolonia/apps/api/internal/identity"
)

func (s *Service) Create(ctx context.Context, actor Actor, typeID string, schemaNo int64) (DraftState, error) {
	var out DraftState
	err := s.withTx(ctx, actor, "content.items.create", typeID, "", nil, func(ctx context.Context, tx *sql.Tx) error {
		schema, err := loadSchema(ctx, tx, typeID, 0)
		if err != nil {
			return err
		}
		if schemaNo != schema.SchemaNo {
			return problem(Conflict, schemaConflictCode)
		}
		id, err := newID()
		if err != nil {
			return err
		}
		_, err = insertEmptyDraft(ctx, tx, typeID, id, schemaNo, "")
		if err != nil {
			return err
		}
		out, err = s.commandResponse(ctx, tx, actor, id)
		return err
	})
	return out, err
}

func insertEmptyDraft(ctx context.Context, tx *sql.Tx, typeID, itemID string, schemaNo int64, authorID string) (int64, error) {
	var version int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO public.content_items(id,type_id,author_id) VALUES($1,$2,NULLIF($3,'')::uuid) RETURNING version`, itemID, typeID, authorID).Scan(&version); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO public.content_drafts(item_id,type_id,schema_no) VALUES($1,$2,$3)`, itemID, typeID, schemaNo); err != nil {
		return 0, err
	}
	return version, nil
}

func (s *Service) GetDraft(ctx context.Context, actor Actor, item string) (DraftState, error) {
	var out DraftState
	err := s.withTx(ctx, actor, string(identity.OpContentRead), "", item, nil, func(ctx context.Context, tx *sql.Tx) error {
		state, err := loadDraft(ctx, tx, item)
		if err != nil {
			return err
		}
		schema, err := loadSchema(ctx, tx, state.TypeID, state.SchemaNo)
		if err != nil {
			return err
		}
		if err := s.authorize(ctx, tx, actor, string(identity.OpContentRead), state.TypeID, item, nil); err != nil {
			return err
		}
		out, err = s.projectDraft(ctx, tx, actor, state, schema)
		return err
	})
	return out, err
}
func (s *Service) SaveDraft(ctx context.Context, actor Actor, item string, expected int64, patch DraftPatch) (DraftState, error) {
	var out DraftState
	err := s.withTx(ctx, actor, string(identity.OpContentUpdate), "", item, nil, func(ctx context.Context, tx *sql.Tx) error {
		state, err := loadDraft(ctx, tx, item)
		if err != nil {
			return err
		}
		if err := validateDraftVersions(state, expected, patch.SchemaNo); err != nil {
			return err
		}
		schema, err := loadSchema(ctx, tx, state.TypeID, state.SchemaNo)
		if err != nil {
			return err
		}
		if err := s.authorize(ctx, tx, actor, string(identity.OpContentUpdate), state.TypeID, item, patchKeys(schema, patch)); err != nil {
			return err
		}
		if err := s.applyServiceDraftPatch(ctx, tx, actor, &state, schema, patch); err != nil {
			return err
		}
		out, err = s.commandResponse(ctx, tx, actor, item)
		return err
	})
	return out, err
}

func (s *Service) applyServiceDraftPatch(ctx context.Context, tx *sql.Tx, actor Actor, state *DraftState, schema TypeSchema, patch DraftPatch) error {
	for _, relation := range patch.Relations {
		if err := s.authorizeRelations(ctx, tx, actor, schema, []Relation{relation}, relation.Locale, false); err != nil {
			return err
		}
	}
	return applyDraftPatch(ctx, tx, state, schema, patch, nil, s.relationAccess(ctx, tx, actor))
}
func patchKeys(schema TypeSchema, patch DraftPatch) []string {
	keys := append([]string{}, patch.UnsetShared...)
	for key := range patch.Shared {
		keys = append(keys, key)
	}
	for _, locale := range patch.Locales {
		keys = append(keys, locale.Unset...)
		for key := range locale.Values {
			keys = append(keys, key)
		}
	}
	changed := make(map[string]bool, len(patch.RelationLists)+len(patch.RelationChanges))
	for _, list := range patch.RelationLists {
		changed[list.FieldID] = true
	}
	for _, change := range patch.RelationChanges {
		changed[change.FieldID] = true
	}
	for _, field := range schema.Fields {
		if changed[field.ID] || (patch.ReplaceRelations && field.Kind == kindRelation) {
			keys = append(keys, field.Key)
		}
	}
	return keys
}
func patchValues(schema TypeSchema, scope string, current ScalarValues, patch ValuePatch) (ScalarValues, bool, error) {
	values := ScalarValues{}
	for key, value := range current {
		values[key] = value
	}
	fields := map[string]Definition{}
	for _, field := range schema.Fields {
		fields[field.Key] = field
	}
	for _, key := range patch.Unset {
		field, ok := fields[key]
		if !ok || field.Scope != scope || field.isRelation() {
			return nil, false, problem(Validation, invalidFieldCode)
		}
		if _, exists := patch.Values[key]; exists {
			return nil, false, problem(Validation, "ambiguous_patch")
		}
		delete(values, key)
	}
	for key, value := range patch.Values {
		field, ok := fields[key]
		if !ok || field.Scope != scope {
			return nil, false, problem(Validation, invalidFieldCode)
		}
		scalar, err := validateValue(field, value)
		if err != nil {
			return nil, false, err
		}
		values[key] = scalar
	}
	if err := validateValues(schema, scope, values, false); err != nil {
		return nil, false, err
	}
	before, _ := json.Marshal(current)
	after, _ := json.Marshal(values)
	return values, !bytes.Equal(before, after), nil
}
func applyDraftPatch(ctx context.Context, tx *sql.Tx, state *DraftState, schema TypeSchema, patch DraftPatch, writeOnlyFields map[string]bool, readable relationAccess) error {
	if err := validateDraftLocaleLimit(state.Locales, patch.Locales); err != nil {
		return err
	}
	sharedPatch := ValuePatch{patch.Shared, patch.UnsetShared}
	variantChanged, err := selectDraftPresentation(ctx, tx, state, patch.PresentationVariant)
	if err != nil {
		return err
	}
	changed, err := saveSharedPatch(ctx, tx, *state, schema, sharedPatch, variantChanged || touchesWriteOnlyField(sharedPatch, writeOnlyFields))
	if err != nil {
		return err
	}
	localeChanged, err := saveLocalePatches(ctx, tx, *state, schema, patch.Locales, writeOnlyFields)
	if err != nil {
		return err
	}
	relationsChanged, err := applyDraftRelationPatch(ctx, tx, *state, schema, patch, readable)
	if err != nil {
		return err
	}
	anonymityChanged := false
	for locale, anonymous := range patch.AnonymousByLocale {
		modified, err := setTranslationAnonymity(ctx, tx, state.ItemID, locale, patch.actorID, anonymous, false)
		if err != nil {
			return err
		}
		anonymityChanged = anonymityChanged || modified
	}
	if changed || localeChanged || relationsChanged || anonymityChanged {
		return advanceVersion(ctx, tx, state)
	}
	return nil
}

func applyDraftRelationPatch(ctx context.Context, tx *sql.Tx, state DraftState, schema TypeSchema, patch DraftPatch, readable relationAccess) (bool, error) {
	if len(patch.RelationChanges) != 0 || len(patch.RelationLists) != 0 {
		if readable == nil || patch.ReplaceRelations {
			return false, problem(Forbidden, relationEditDeniedCode)
		}
		err := applyDraftRelationChanges(ctx, tx, state, schema, patch.RelationChanges, patch.RelationLists, readable)
		return err == nil, err
	}
	if !patch.ReplaceRelations {
		return false, nil
	}
	fresh, err := loadDraft(ctx, tx, state.ItemID)
	if err != nil {
		return false, err
	}
	return replaceRelations(ctx, tx, fresh, schema, patch.Relations)
}

func validateDraftLocaleLimit(existing map[string]LocaleDraft, changes map[string]ValuePatch) error {
	total := len(existing)
	for locale := range changes {
		if _, found := existing[locale]; !found {
			total++
			if total > MaxDraftLocales {
				return problem(Validation, "draft_locale_limit")
			}
		}
	}
	return nil
}
func saveSharedPatch(ctx context.Context, tx *sql.Tx, state DraftState, schema TypeSchema, patch ValuePatch, forceWrite bool) (bool, error) {
	values, changed, err := patchValues(schema, scopeShared, state.Shared, patch)
	if err != nil || !changed && !forceWrite {
		return false, err
	}
	raw, _ := json.Marshal(values)
	if _, err := tx.ExecContext(ctx, `UPDATE public.content_drafts SET shared_values=$2,shared_seq=shared_seq+1,shared_ready_seq=NULL WHERE item_id=$1`, state.ItemID, raw); err != nil {
		return false, err
	}
	return true, resetReady(ctx, tx, state.ItemID)
}

func saveLocalePatch(ctx context.Context, tx *sql.Tx, state DraftState, schema TypeSchema, locale string, patch ValuePatch, forceWrite bool) (bool, error) {
	if _, err := normalizeLanguage(locale); err != nil {
		return false, err
	}
	current, exists := state.Locales[locale]
	if !exists {
		current.Values = ScalarValues{}
	}
	values, changed, err := patchValues(schema, scopeLocalized, current.Values, patch)
	if err != nil {
		return false, err
	}
	if !changed && !forceWrite && exists {
		return false, nil
	}
	raw, _ := json.Marshal(values)
	_, err = tx.ExecContext(ctx, `INSERT INTO public.content_draft_locales(item_id,locale_code,scalar_values) VALUES($1,$2,$3) ON CONFLICT(item_id,locale_code) DO UPDATE SET scalar_values=EXCLUDED.scalar_values,local_seq=content_draft_locales.local_seq+1,ready_local_seq=NULL,ready_shared_seq=NULL,ready_schema_no=NULL,ready_locale_generation=NULL`, state.ItemID, locale, raw)
	return true, err
}
func (s *Service) AdoptSchema(ctx context.Context, actor Actor, item string, expected, current int64) (DraftState, error) {
	var out DraftState
	err := s.withTx(ctx, actor, string(identity.OpContentUpdate), "", item, nil, func(ctx context.Context, tx *sql.Tx) error {
		state, err := loadDraft(ctx, tx, item)
		if err != nil {
			return err
		}
		if expected != state.Version {
			return problem(Conflict, versionConflictCode)
		}
		schema, err := loadSchema(ctx, tx, state.TypeID, 0)
		if err != nil {
			return err
		}
		if schema.SchemaNo != current {
			return problem(Conflict, schemaConflictCode)
		}
		if err := s.authorize(ctx, tx, actor, string(identity.OpContentUpdate), state.TypeID, item, fieldKeys(schema)); err != nil {
			return err
		}
		if current == state.SchemaNo {
			out, err = s.visibleDraft(ctx, tx, actor, state)
			return err
		}
		if err := adoptDraftSchema(ctx, tx, &state, schema); err != nil {
			return err
		}
		out, err = s.commandResponse(ctx, tx, actor, item)
		return err
	})
	return out, err
}

func saveLocalePatches(ctx context.Context, tx *sql.Tx, state DraftState, schema TypeSchema, patches map[string]ValuePatch, writeOnlyFields map[string]bool) (bool, error) {
	changed := false
	for locale, patch := range patches {
		localeChanged, err := saveLocalePatch(ctx, tx, state, schema, locale, patch, touchesWriteOnlyField(patch, writeOnlyFields))
		if err != nil {
			return false, err
		}
		changed = changed || localeChanged
	}
	return changed, nil
}

// Blind writes must have identical version and readiness effects whether or not
// the old value matched the supplied value or was already absent.
func touchesWriteOnlyField(patch ValuePatch, fields map[string]bool) bool {
	if len(fields) == 0 {
		return false
	}
	for key := range patch.Values {
		if fields[key] {
			return true
		}
	}
	for _, key := range patch.Unset {
		if fields[key] {
			return true
		}
	}
	return false
}

func adoptDraftSchema(ctx context.Context, tx *sql.Tx, state *DraftState, current TypeSchema) error {
	if err := pruneRetiredDraftFields(ctx, tx, *state, current); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE public.content_drafts SET schema_no=$2 WHERE item_id=$1`, state.ItemID, current.SchemaNo); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE public.content_draft_relations SET schema_no=$2 WHERE item_id=$1`, state.ItemID, current.SchemaNo); err != nil {
		return err
	}
	if err := resetReady(ctx, tx, state.ItemID); err != nil {
		return err
	}
	if err := advanceVersion(ctx, tx, state); err != nil {
		return err
	}
	state.SchemaNo = current.SchemaNo
	return nil
}

func selectDraftPresentation(ctx context.Context, tx *sql.Tx, state *DraftState, selected *string) (bool, error) {
	variantChanged := selected != nil && *selected != state.PresentationVariant
	if variantChanged {
		variant := *selected
		if variant != "" {
			var allowed bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM public.content_presentations WHERE type_id=$1 AND view_kind='detail' AND variant=$2 AND published_version IS NOT NULL)`, state.TypeID, variant).Scan(&allowed); err != nil {
				return false, err
			}
			if !allowed {
				return false, problem(Validation, invalidFieldCode)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE public.content_drafts SET presentation_variant=$2 WHERE item_id=$1`, state.ItemID, variant); err != nil {
			return false, err
		}
		state.PresentationVariant = variant
	}
	return variantChanged, nil
}
