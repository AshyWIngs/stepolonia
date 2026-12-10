package content

import (
	"github.com/danielgtaylor/huma/v2"
	"reflect"
)

func (PublicComposition) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A material page resolved in one language from the published presentation and publicly available snapshot."
	return s
}

func (ComposedSection) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A section groups visible blocks in the published reading order."
	return s
}

func (DisplayBlock) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A resolved field, caption, image or link containing visible display values."
	return s
}

func (ComposedBlock) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A page block can also contain a bounded feed of published material cards."
	return s
}

func (ComposedCard) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A published material and its resolved blocks in the collection card layout."
	return s
}

func (CardSection) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "An ordered section on a card or a collection listing without nested feeds."
	return s
}

func (CompositionPage) TransformSchema(_ huma.Registry, s *huma.Schema) *huma.Schema {
	s.Description = "A page of cards together with the resolved translated collection listing layout."
	return s
}

// CompositionItem documents all visible targets in selection order. List and detail
// endpoints retain their original single-target relation contract.
type CompositionItem PublicItem

type CompositionRelation struct {
	FieldKey string         `json:"field_key" doc:"Public field key from the material’s pinned schema."`
	Targets  []PublicTarget `json:"targets" nullable:"false" minItems:"1" maxItems:"64" doc:"Visible published targets in selection order and in the source language."`
}

func (CompositionRelation) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "A publicly visible selection omits targets whose publication or translation is unavailable."
	return schema
}
func (CompositionItem) TransformSchema(registry huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Description = "A published material in the requested language with its public field values and ordered selections for composition."
	return compositionRelationSchema(registry, schema)
}
func (PreviewMaterial) TransformSchema(registry huma.Registry, schema *huma.Schema) *huma.Schema {
	return compositionRelationSchema(registry, schema)
}

func compositionRelationSchema(registry huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Properties["relations"].Items = registry.Schema(reflect.TypeFor[CompositionRelation](), true, "")
	return schema
}
