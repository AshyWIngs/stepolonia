package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"stepolonia/apps/api/internal/identity"
)

type PresentationPreview struct {
	PresentationScope
	Sections []PresentationSection `json:"sections,omitempty" maxItems:"24"`
	ItemID   string                `json:"item_id,omitempty" format:"uuid"`
}

type DraftComposition struct {
	Configured bool              `json:"configured"`
	Item       *PreviewMaterial  `json:"item,omitempty"`
	SampleCard *PreviewCard      `json:"sample_card,omitempty"`
	Sections   []ComposedSection `json:"sections" nullable:"false"`
}

type PreviewCard struct {
	Configured bool          `json:"configured"`
	Sections   []CardSection `json:"sections" nullable:"false"`
}

type PreviewMaterial struct {
	ItemID       string                      `json:"item_id" format:"uuid"`
	TypeKey      string                      `json:"type_key"`
	SchemaNo     string                      `json:"schema_no"`
	Language     string                      `json:"language"`
	Slug         string                      `json:"slug,omitempty"`
	CanonicalURL string                      `json:"canonical_url,omitempty"`
	Shared       map[string]PublicFieldValue `json:"shared"`
	Localized    map[string]PublicFieldValue `json:"localized"`
	Relations    []PublicRelation            `json:"relations" nullable:"false"`
	Translations []PublicTranslation         `json:"translations" nullable:"false"`
	FieldLabels  map[string]string           `json:"field_labels,omitempty"`
}

func (e *DraftEditor) PreviewPresentation(ctx context.Context, req identity.AuthRequest, key string, in PresentationPreview) (DraftComposition, error) {
	if e == nil || e.auth == nil {
		return DraftComposition{}, identity.ErrSecurityUnavailable
	}
	if in.Language == "" || !validPresentationScope(in.PresentationScope) || in.Sections == nil && in.ItemID == "" {
		return DraftComposition{}, identity.ErrValidation
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var out DraftComposition
	err := e.auth.WithPresentationPreview(ctx, req, in.Sections != nil, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		var err error
		out, err = in.preview(ctx, tx, session, key)
		return err
	})
	return out, err
}

func (in PresentationPreview) preview(ctx context.Context, tx *sql.Tx, session identity.Session, key string) (DraftComposition, error) {
	item := PublicItem{TypeKey: key, Language: in.Language, Shared: map[string]PublicFieldValue{}, Localized: map[string]PublicFieldValue{}, FieldLabels: map[string]string{}, Relations: []PublicRelation{}, Translations: []PublicTranslation{}}
	var variant string
	var hasTranslation bool
	var err error
	if in.ItemID != "" {
		variant, hasTranslation, err = in.projectItem(ctx, tx, session, &item)
		if err != nil {
			return DraftComposition{}, err
		}
	}
	layout, err := in.layout(ctx, tx, key, variant)
	if err != nil {
		return DraftComposition{}, err
	}
	page, err := composePage(ctx, tx, item, layout, in.ItemID != "", &session)
	if err != nil {
		return DraftComposition{}, err
	}
	out := DraftComposition{Sections: page.Sections, Configured: page.Configured}
	if in.ItemID != "" {
		out.Item = &PreviewMaterial{ItemID: item.ItemID, TypeKey: key, SchemaNo: item.SchemaNo, Language: item.Language, Slug: item.Slug, CanonicalURL: item.CanonicalURL, Shared: item.Shared, Localized: item.Localized, Relations: item.Relations, Translations: item.Translations, FieldLabels: item.FieldLabels}
	}
	if in.View == listView && hasTranslation {
		card, err := publishedLayout(ctx, tx, key, in.Language, cardView, "")
		if err != nil {
			return DraftComposition{}, err
		}
		out.SampleCard = &PreviewCard{Configured: card.configured, Sections: card.card(item).Sections}
	}
	return out, nil
}

func (in PresentationPreview) layout(ctx context.Context, tx *sql.Tx, key, variant string) (resolvedLayout, error) {
	if in.Sections == nil {
		return publishedLayout(ctx, tx, key, in.Language, in.View, variant)
	}
	schema, err := loadManagedCollection(ctx, tx, key)
	if err != nil {
		return resolvedLayout{}, err
	}
	if err := validatePresentation(ctx, tx, schema, in.PresentationScope, in.Sections); err != nil {
		return resolvedLayout{}, err
	}
	return prepareLayout(ctx, tx, key, in.Language, in.Sections)
}

func (in PresentationPreview) projectItem(ctx context.Context, tx *sql.Tx, session identity.Session, item *PublicItem) (string, bool, error) {
	state, access, err := loadDraftForTransition(ctx, tx, session, identity.OpContentRead, item.TypeKey, in.ItemID)
	if err != nil {
		return "", false, err
	}
	pinned, err := loadSchema(ctx, tx, state.TypeID, state.SchemaNo)
	if err != nil {
		return "", false, err
	}
	state, err = projectAuthorizedDraft(ctx, tx, session, state, pinned, access)
	if err != nil {
		return "", false, err
	}
	item.ItemID = state.ItemID
	item.SchemaNo = strconv.FormatInt(state.SchemaNo, 10)
	for _, f := range pinned.Fields {
		if !access.AllowsField(f.ID) || f.Visibility != visibilityPublic || f.PublicHidden {
			continue
		}
		if err = previewField(item, f, state); err != nil {
			return "", false, err
		}
	}
	item.Slug = boundText(*item, slugFieldKey)
	if item.Slug != "" {
		item.CanonicalURL = publicPath(item.Language, pinned.RouteNamespace, item.Slug)
	}
	_, hasTranslation := state.Locales[item.Language]
	return state.PresentationVariant, hasTranslation, previewRelations(ctx, tx, session, item, state, pinned)
}

func previewField(item *PublicItem, f Definition, state DraftState) error {
	if v, ok := state.Shared[f.Key]; ok {
		item.Shared[f.Key] = PublicFieldValue{Kind: f.Kind, Value: v}
	}
	if v, ok := state.Locales[item.Language].Values[f.Key]; ok {
		item.Localized[f.Key] = PublicFieldValue{Kind: f.Kind, Value: v}
	}
	if len(f.DisplayLabels) == 0 {
		return nil
	}
	var labels map[string]struct {
		Label string `json:"label"`
	}
	if err := json.Unmarshal(f.DisplayLabels, &labels); err != nil {
		return err
	}
	item.FieldLabels[f.Key] = labels[item.Language].Label
	return nil
}

func previewRelations(ctx context.Context, tx *sql.Tx, session identity.Session, item *PublicItem, state DraftState, schema TypeSchema) error {
	fields := map[string]string{}
	for _, f := range schema.Fields {
		if f.Visibility == visibilityPublic && !f.PublicHidden {
			fields[f.ID] = f.Key
		}
	}
	for _, r := range state.Relations {
		if (r.Locale != "" && r.Locale != item.Language) || fields[r.FieldID] == "" {
			continue
		}
		url, err := previewTargetURL(ctx, tx, session, r.TargetItemID, item.Language)
		if err != nil {
			return err
		}
		if url != "" {
			item.Relations = appendOrderedTarget(item.Relations, fields[r.FieldID], PublicTarget{ItemID: r.TargetItemID, CanonicalURL: url})
		}
	}
	prunePreviewLabels(item)
	return nil
}

func prunePreviewLabels(item *PublicItem) {
	for key := range item.FieldLabels {
		if _, exists := selectedScalar(*item, key); !exists && len(selectedTargets(*item, key)) == 0 {
			delete(item.FieldLabels, key)
		}
	}
}

func previewTargetURL(ctx context.Context, tx *sql.Tx, session identity.Session, id, language string) (string, error) {
	read, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, id)
	if errors.Is(err, identity.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var ns, slug string
	err = tx.QueryRowContext(ctx, `SELECT route_namespace,slug FROM public.public_content_items WHERE item_id=$1 AND language_code=$2 AND EXISTS(
 SELECT 1 FROM public.content_fields WHERE type_id=$3 AND key='slug' AND field_id=ANY($4::uuid[]))`, id, language, read.TypeID, read.FieldIDs()).Scan(&ns, &slug)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return publicPath(language, ns, slug), nil
}
