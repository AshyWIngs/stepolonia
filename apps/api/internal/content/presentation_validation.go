package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"
	"slices"

	"stepolonia/apps/api/internal/identity"
)

const (
	flowLayout   = "flow"
	detailView   = "detail"
	cardView     = "card"
	listView     = "list"
	fieldBlock   = "field"
	headingBlock = "heading"
	feedBlock    = "feed"
	linkBlock    = "link"
	resultsBlock = "results"
)

var layoutNodeID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

type presentationValidation struct {
	fields                         map[string]Definition
	nodes                          map[string]bool
	sources                        map[string]string
	view                           string
	blockCount, feedLimit, results int
}

func (v *presentationValidation) addNode(id string) bool {
	if !layoutNodeID.MatchString(id) || v.nodes[id] {
		return false
	}
	v.nodes[id] = true
	return true
}

func validatePresentation(ctx context.Context, tx *sql.Tx, schema TypeSchema, scope PresentationScope, sections []PresentationSection) error {
	if !schema.Enabled || !validPresentationScope(scope) || !validSectionCount(sections) {
		return identity.ErrValidation
	}
	v := presentationValidation{view: scope.View, fields: map[string]Definition{}, nodes: map[string]bool{}, sources: map[string]string{}}
	for _, f := range schema.Fields {
		if f.Visibility == visibilityPublic && !f.PublicHidden {
			v.fields[f.ID] = f
		}
	}
	for _, s := range sections {
		if !v.validSection(s) {
			return identity.ErrValidation
		}
	}
	if scope.View == listView && len(sections) > 0 && v.results != 1 {
		return identity.ErrValidation
	}
	return validatePresentationSources(ctx, tx, schema.TypeID, scope, v.sources)
}

// An existing block keeps its binding when a collection is disabled. A new or retargeted block needs an enabled source.
func validatePresentationSources(ctx context.Context, tx *sql.Tx, typeID string, scope PresentationScope, sources map[string]string) error {
	bindings, err := json.Marshal(sources)
	if err != nil {
		return err
	}
	var valid bool
	err = tx.QueryRowContext(ctx, `WITH baseline AS (
 SELECT r.sections FROM public.content_presentations p JOIN public.content_presentation_revisions r
 ON (r.type_id,r.view_kind,r.variant,r.language_scope)=(p.type_id,p.view_kind,p.variant,p.language_scope)
 WHERE p.type_id=$1 AND p.view_kind=$2 AND p.variant IN ('',$3) AND p.language_scope IN ('',$4)
 AND ((p.variant,p.language_scope)=($3,$4) AND r.version=p.version AND r.revision_action<>'inherited'
 OR (p.variant,p.language_scope)<>($3,$4) AND r.version=p.published_version)
 ORDER BY (p.variant=$3) DESC,(p.language_scope=$4) DESC LIMIT 1
 ) SELECT ($4='' OR EXISTS(SELECT 1 FROM public.public_languages WHERE code=$4))
 AND NOT EXISTS(SELECT 1 FROM jsonb_each_text($5::jsonb) n
 LEFT JOIN public.content_types t ON t.id=n.value::uuid
 WHERE t.id IS NULL OR (NOT t.enabled AND NOT EXISTS(
 SELECT FROM baseline r CROSS JOIN LATERAL jsonb_array_elements(r.sections) s
 CROSS JOIN LATERAL jsonb_array_elements(s->'blocks') b WHERE b->>'id'=n.key AND b->>'source_type_id'=n.value)))`, typeID, scope.View, scope.Variant, scope.Language, bindings).Scan(&valid)
	if err == nil && !valid {
		return identity.ErrValidation
	}
	return err
}

func validSectionCount(sections []PresentationSection) bool {
	return sections != nil && len(sections) <= 24
}

func (v *presentationValidation) validSection(s PresentationSection) bool {
	if !v.addNode(s.ID) || !slices.Contains([]string{flowLayout, "columns", "feature"}, s.Layout) || s.Blocks == nil {
		return false
	}
	for _, b := range s.Blocks {
		if !v.addNode(b.ID) || !v.validBlock(b) {
			return false
		}
		v.blockCount++
		if b.Kind == resultsBlock {
			v.results++
		}
		if b.Kind == feedBlock {
			v.feedLimit += b.Limit
			v.feedLimit += b.extraFeedBudget()
		}
		if b.SourceTypeID != "" {
			v.sources[b.ID] = b.SourceTypeID
		}
	}
	return v.blockCount <= 96 && v.feedLimit <= 48
}

func (b PresentationBlock) hasFeedSettings() bool {
	return b.FillFromFeed || b.Limit != 0 || b.Order != "" || b.ModeFieldID != "" || b.LimitFieldID != "" || len(b.PinFieldIDs) > 0
}
func (v presentationValidation) validInputs(b PresentationBlock) bool {
	if b.Kind != feedBlock && b.hasFeedSettings() || b.Kind != linkBlock && b.DestinationFieldID != "" || b.Kind != fieldBlock && b.Format != "" {
		return false
	}
	if b.SourceTypeID != "" && !validImageID(b.SourceTypeID) || b.FieldID != "" && v.fields[b.FieldID].ID == "" {
		return false
	}
	if b.LabelFieldID != "" && (!v.isText(b.LabelFieldID) || len(b.Captions) > 0) {
		return false
	}
	_, err := encodeCollectionNames(b.Captions)
	return err == nil
}
func (v presentationValidation) isText(id string) bool {
	return slices.Contains([]string{kindString, kindText}, v.fields[id].Kind)
}
func (v presentationValidation) validBlock(b PresentationBlock) bool {
	if !v.validInputs(b) || !v.validAppearance(b) {
		return false
	}
	if v.view == listView {
		return b.validListBlock()
	}
	switch b.Kind {
	case fieldBlock:
		return v.validField(b)
	case headingBlock:
		return v.validHeading(b)
	case kindImage:
		return slices.Contains([]string{kindMarkdown, kindImage}, v.fields[b.FieldID].Kind) && b.SourceTypeID == ""
	case linkBlock:
		return v.validLink(b)
	case feedBlock:
		return v.validFeed(b)
	default:
		return false
	}
}

func (v presentationValidation) validAppearance(b PresentationBlock) bool {
	if b.OmitIfFieldID != "" && (v.view == listView || !v.isText(b.OmitIfFieldID)) {
		return false
	}
	if b.CardStyle != "" && (b.Kind != feedBlock || !slices.Contains([]string{"grid", "compact"}, b.CardStyle)) {
		return false
	}
	if b.Tone == "" {
		return true
	}
	switch b.Kind {
	case fieldBlock:
		return slices.Contains([]string{"eyebrow", "lead", "prose"}, b.Tone) && slices.Contains([]string{kindString, kindText, kindMarkdown}, v.fields[b.FieldID].Kind)
	case linkBlock:
		return slices.Contains([]string{"primary", "secondary"}, b.Tone)
	default:
		return false
	}
}
func (b PresentationBlock) hasCaption() bool { return b.LabelFieldID != "" || len(b.Captions) > 0 }
func (b PresentationBlock) validListBlock() bool {
	if b.SourceTypeID != "" || b.FieldID != "" || b.LabelFieldID != "" {
		return false
	}
	return b.Kind == resultsBlock && len(b.Captions) == 0 || b.Kind == headingBlock && len(b.Captions) > 0
}
func (v presentationValidation) validField(b PresentationBlock) bool {
	return b.FieldID != "" && v.fields[b.FieldID].Kind != kindRelations && b.SourceTypeID == "" && !b.hasCaption() && (b.Format == "" || b.Format == "date" && v.fields[b.FieldID].Kind == kindDatetime)
}
func (v presentationValidation) validHeading(b PresentationBlock) bool {
	if b.SourceTypeID != "" || b.LabelFieldID != "" {
		return false
	}
	if b.FieldID != "" {
		return v.isText(b.FieldID) && len(b.Captions) == 0
	}
	return len(b.Captions) > 0
}
func (v presentationValidation) validLink(b PresentationBlock) bool {
	if !b.hasCaption() {
		return false
	}
	if b.FieldID != "" {
		return v.fields[b.FieldID].Kind == kindRelation && b.DestinationFieldID == "" && b.SourceTypeID == ""
	}
	if b.SourceTypeID != "" {
		return b.DestinationFieldID == ""
	}
	return v.fields[b.DestinationFieldID].Kind == kindEnum
}
func (v presentationValidation) validFeed(b PresentationBlock) bool {
	if v.view == cardView || b.LabelFieldID != "" || b.SourceTypeID == "" || b.Limit < 1 || b.Limit > 12 || !slices.Contains([]string{"", "newest", "oldest"}, b.Order) {
		return false
	}
	if b.LimitFieldID != "" && v.fields[b.LimitFieldID].Kind != kindInteger || b.ModeFieldID != "" && v.fields[b.ModeFieldID].Kind != kindEnum {
		return false
	}
	return v.validFeedSelection(b)
}
func (v presentationValidation) validFeedSelection(b PresentationBlock) bool {
	if b.FieldID == "" {
		return !b.FillFromFeed && v.validPinFields(b)
	}
	field := v.fields[b.FieldID]
	return field.Kind == kindRelations && field.TargetTypeID == b.SourceTypeID && len(b.PinFieldIDs) == 0 && b.ModeFieldID == ""
}
func (v presentationValidation) validPinFields(b PresentationBlock) bool {
	if len(b.PinFieldIDs) > 12 {
		return false
	}
	seen := map[string]bool{}
	for _, id := range b.PinFieldIDs {
		f := v.fields[id]
		if f.Kind != kindRelation || f.TargetTypeID != b.SourceTypeID || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

func (b PresentationBlock) extraFeedBudget() int {
	if b.LimitFieldID != "" {
		return 12 - b.Limit
	}
	return 0
}
