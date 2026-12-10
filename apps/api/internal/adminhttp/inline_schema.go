package adminhttp

import (
	"github.com/danielgtaylor/huma/v2"
	"reflect"
)

func inlineObjectSchema(value any) *huma.Schema {
	registry := huma.NewMapRegistry(schemaPrefix, huma.DefaultSchemaNamer)
	var inline func(*huma.Schema) *huma.Schema
	inline = func(schema *huma.Schema) *huma.Schema {
		if schema.Ref != "" {
			return inline(registry.SchemaFromRef(schema.Ref))
		}
		for key, property := range schema.Properties {
			schema.Properties[key] = inline(property)
		}
		if schema.Items != nil {
			schema.Items = inline(schema.Items)
		}
		if additional, ok := schema.AdditionalProperties.(*huma.Schema); ok {
			schema.AdditionalProperties = inline(additional)
		}
		for _, alternatives := range [][]*huma.Schema{schema.OneOf, schema.AnyOf, schema.AllOf} {
			for index, alternative := range alternatives {
				alternatives[index] = inline(alternative)
			}
		}
		return schema
	}
	return inline(huma.SchemaFromType(registry, reflect.TypeOf(value)))
}
