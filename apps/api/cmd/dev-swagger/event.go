package main

import (
	"encoding/json"
	"fmt"

	"stepolonia/apps/api/internal/apiexamples"
	"stepolonia/apps/api/internal/content"
)

// displayMetadata expands the example's labels into the stored publication format.
func displayMetadata(item content.PublicItem) map[string]map[string]map[string]string {
	metadata := make(map[string]map[string]map[string]string, len(item.FieldLabels))
	for key, label := range item.FieldLabels {
		metadata[key] = map[string]map[string]string{item.Language: {"label": label}}
	}
	return metadata
}

// eventSchema defines the pinned Registry schema used by the synthetic Event.
// articleTypeID is the installation's initial Article type identity.
func eventSchema(articleTypeID string) content.TypeSchema {
	// Visibility and scopes apply only to this fixed demonstration schema.
	const (
		publicVisibility = "public"
		sharedScope      = "shared"
		localizedScope   = "localized"
		shortTextKind    = "string"
	)
	event := apiexamples.Event()
	schema := content.TypeSchema{
		TypeID: "66666666-6666-4666-8666-666666666666",
		Key:    event.TypeKey, Version: 1, SchemaNo: 1, RouteNamespace: "events",
		Fields: []content.Definition{
			{Key: "title", Kind: shortTextKind, Scope: localizedScope, Visibility: publicVisibility, Required: true, Config: json.RawMessage(`{"min_length":1,"max_length":500}`)},
			{Key: "slug", Kind: shortTextKind, Scope: localizedScope, Visibility: publicVisibility, Required: true, Config: json.RawMessage(`{"slug":true,"max_length":200}`)},
			{Key: "body", Kind: "markdown", Scope: localizedScope, Visibility: publicVisibility, Required: true, Config: json.RawMessage(`{"min_length":1}`)},
			{Key: "featured", Kind: "boolean", Scope: sharedScope, Visibility: publicVisibility, Config: json.RawMessage(`{}`)},
			{Key: "price", Kind: "decimal", Scope: sharedScope, Visibility: publicVisibility, Config: json.RawMessage(`{}`)},
			{Key: "related", Kind: "relation", Scope: sharedScope, Visibility: publicVisibility, TargetTypeID: articleTypeID, Config: json.RawMessage(`{}`)},
		},
	}
	metadata := displayMetadata(event)
	for i := range schema.Fields {
		field := &schema.Fields[i]
		field.ID = fmt.Sprintf("77777777-7777-4777-8777-%012d", i+1)
		if labels, exists := metadata[field.Key]; exists {
			field.DisplayLabels, _ = json.Marshal(labels)
		}
	}
	return schema
}
