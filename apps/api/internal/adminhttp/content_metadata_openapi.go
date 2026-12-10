package adminhttp

import (
	"encoding/json"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

func addContentMetadataSchemas(schemas map[string]*huma.Schema) {
	const collectionSchema = "ReadableContentCollection"
	const fieldSchema = "ReadableDraftField"
	collection := identity.ReadableCollection{TypeID: exampleUUID, TypeKey: "local_calendar", DisplayName: "Local calendar", DisplayNames: map[string]string{"pl": "Kalendarium"}, SchemaNo: 2, CanCreate: true}
	schemas[collectionSchema] = closedObjectSchema("A collection available for draft browsing.", map[string]*huma.Schema{
		typeIDField:               uuidSchema(exampleUUID),
		typeKeyField:              contentTypeParameter("").Schema,
		registryDisplayNameField:  collectionDisplayNameSchema(),
		registryDisplayNamesField: collectionDisplayNamesSchema(),
		collectionIconField:       collectionIconSchema(defaultIconDescription),
		schemaNoField:             contentVersionSchema("Current sealed schema number.", "2"),
		"can_create":              {Type: huma.TypeBoolean, Description: "The current session may create drafts in this collection."},
	}, []string{typeIDField, typeKeyField, registryDisplayNameField, registryDisplayNamesField, collectionIconField, schemaNoField, "can_create"}, collection)
	schemas[collectionPageSchemaName] = privatePageSchema(
		"Authorized collections ordered by collection key.", collectionSchema, identity.MaxDraftPageLimit, identity.MaxDraftPageOffset,
		identity.ReadableCollectionPage{Items: []identity.ReadableCollection{collection}},
	)

	field := content.DraftFieldMetadata{
		FieldID: exampleUUID, Key: "format", Kind: "enum", Scope: "shared", Visibility: "public", Required: true, Editable: true,
		Config: json.RawMessage(`{"codes":["meeting","workshop"]}`), DisplayLabels: json.RawMessage(`{"pl":{"label":"Format wydarzenia"}}`),
	}
	schemas[fieldSchema] = responseDTOSchema("A readable field with pinned constraints and current display text.", field)
	const currentSchemaField = "current_schema_no"
	schemas[draftMetadataSchemaName] = closedObjectSchema(
		"Field definitions visible to the actor for the draft's pinned schema.",
		map[string]*huma.Schema{
			itemIDField:             uuidSchema(exampleUUID),
			"is_author":             {Type: huma.TypeBoolean, Description: "Whether the signed-in account created this draft."},
			"author_login":          stringSchema("Account that created this item, when known."),
			"public_author_enabled": {Type: huma.TypeBoolean, Description: "Whether the collection displays a public byline."},
			"anonymous_locales":     {Type: huma.TypeArray, Items: stringSchema("Language marked for anonymous publication.")},
			schemaNoField:           contentVersionSchema("Schema number pinned to the draft.", "1"),
			draftVersionField:       contentVersionSchema("Item version for these metadata and publication links.", "2"),
			currentSchemaField:      contentVersionSchema("Latest sealed schema for the collection.", "2"),
			"adopt_removes_fields":  {Type: huma.TypeBoolean, Description: "Updating to the current schema will remove retired fields from this draft."},
			contentFieldsProperty:   {Type: huma.TypeArray, Items: schemaRef(fieldSchema)},
			"actions":               responseDTOSchema("Permissions for the draft controls. Write commands always recheck authorization.", content.DraftActions{Ready: true}),
			"published": {Type: huma.TypeArray, Items: responseDTOSchema("A language, link, timestamp and optional private account for a current publication.", content.DraftPublishedTranslation{
				PublicTranslation: content.PublicTranslation{Language: "pl", Slug: "warsztaty", CanonicalURL: "/pl/articles/warsztaty"},
				DraftPublication:  identity.DraftPublication{PublishedAt: time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC), PublisherLogin: "wydawca"},
			})},
			"ready_locales":          {Type: huma.TypeArray, Items: stringSchema("Language code with current readiness."), Description: "Enabled locales approved for the draft's current sequences, schema and language generation."},
			"restorable_locales":     {Type: huma.TypeArray, Items: stringSchema("Language code eligible for restoration."), Description: "Available translations of the last sealed publication for this session."},
			presentationVariantField: {Type: huma.TypeString, Description: "Detail layout selected in this draft. The empty name selects the standard layout."},
			"presentation_variants":  {Type: huma.TypeArray, Items: &huma.Schema{Type: huma.TypeString}, Description: "Published named detail layouts available in this collection."},
			"home_assignment":        homeAssignmentResponse(),
		}, []string{itemIDField, schemaNoField, draftVersionField, currentSchemaField, contentFieldsProperty, "actions", "published", "ready_locales", "public_author_enabled", "anonymous_locales", "is_author", presentationVariantField, "presentation_variants"},
		content.DraftMetadata{PresentationVariants: []string{}, ItemID: exampleUUID, SchemaNo: 1, Version: 2, CurrentSchemaNo: 2, Fields: []content.DraftFieldMetadata{field},
			AnonymousLocales: []string{}, Actions: content.DraftActions{Ready: true}, Published: []content.DraftPublishedTranslation{}, ReadyLocales: []string{}, RestorableLocales: []string{"pl"}},
	)
}
