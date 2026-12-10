package adminhttp

import (
	"context"
	"encoding/json"
	"unicode/utf8"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	publicationFieldsProperty = "publication_fields"
	expectedSchemaField       = "expected_schema_no"
	fieldLabelsField          = "display_labels"
	addFieldsField            = "add"
	editLabelsField           = "labels"
	editRulesField            = "rules"
	fieldKeyProperty          = "key"
	contentKeyPattern         = `^[a-z][a-z0-9_]{0,63}$`
)

type registryFieldChangesInput struct {
	PublicationFields *content.PublicationFields `json:"publication_fields,omitempty"`
	ExpectedVersion   int64                      `json:"expected_version,string,omitempty"`
	ExpectedSchema    int64                      `json:"expected_schema_no,string,omitempty"`
	Add               []registryField            `json:"add,omitempty"`
	Labels            []registryLabelChange      `json:"labels,omitempty"`
	Rules             []content.FieldRulesChange `json:"rules,omitempty"`
	Initialize        bool                       `json:"initialize_new_field_access,omitempty"`
}

type registryLabelChange struct {
	Key             string          `json:"key"`
	ExpectedVersion string          `json:"expected_version"`
	DisplayLabels   json.RawMessage `json:"display_labels"`
}

func runRegistryFieldChanges(ctx context.Context, req identity.AuthRequest, key string, raw []byte, service RegistryEditor) (content.RegistryWriteResult, error) {
	var input registryFieldChangesInput
	if !decodeRegistryFieldChanges(raw, &input) {
		return content.RegistryWriteResult{}, identity.ErrValidation
	}
	labels := make([]content.FieldLabelChange, len(input.Labels))
	for i, label := range input.Labels {
		labels[i] = content.FieldLabelChange{Key: label.Key, ExpectedVersion: label.ExpectedVersion, DisplayLabels: label.DisplayLabels}
	}
	return service.ChangeCollectionFields(ctx, req, content.CollectionFieldChanges{
		PublicationFields: input.PublicationFields, ExpectedVersion: input.ExpectedVersion, TypeKey: key, ExpectedSchema: input.ExpectedSchema, Add: registryDefinitions(input.Add), Labels: labels, Rules: input.Rules, Initialize: input.Initialize,
	})
}

func decodeRegistryFieldChanges(raw []byte, input *registryFieldChangesInput) bool {
	value, ok := decodeUniqueJSON(raw)
	object, objectOK := value.(map[string]any)
	schema := registryWriteContracts[registryFieldChangesOperation]
	if !ok || !objectOK || !utf8.Valid(raw) || !onlyRegistryKeys(object, schema) {
		return false
	}
	if !closedRegistryItems(object, schema, addFieldsField) || !closedRegistryItems(object, schema, editLabelsField) ||
		!closedRegistryItems(object, schema, editRulesField) {
		return false
	}
	var result huma.ValidateResult
	huma.Validate(nil, schema, huma.NewPathBuffer(nil, 0), huma.ModeWriteToServer, value, &result)
	if len(result.Errors) != 0 || json.Unmarshal(raw, input) != nil {
		return false
	}
	if len(input.Add)+len(input.Rules) > 0 && input.ExpectedSchema <= 0 {
		return false
	}
	if input.Initialize && len(input.Add) == 0 {
		return false
	}
	return len(input.Add)+len(input.Labels)+len(input.Rules) > 0 || input.PublicationFields != nil
}

func closedRegistryItems(object map[string]any, schema *huma.Schema, field string) bool {
	items, ok := object[field].([]any)
	if !ok {
		return object[field] == nil
	}
	for _, item := range items {
		fields, ok := item.(map[string]any)
		if !ok || !onlyRegistryKeys(fields, schema.Properties[field].Items) {
			return false
		}
	}
	return true
}

func registryFieldChangesSchema() *huma.Schema {
	label := closedObjectSchema("Replace display labels for one field.", map[string]*huma.Schema{
		fieldKeyProperty:     {Type: huma.TypeString, Pattern: contentKeyPattern},
		expectedVersionField: registryScopeVersionSchema("Current version of this field's display labels."),
		fieldLabelsField:     {Type: huma.TypeObject, Description: "Locale-keyed plain-text labels and help. An empty object removes overrides."},
	}, []string{fieldKeyProperty, expectedVersionField, fieldLabelsField}, nil)
	const configKey = "config"
	rule := closedObjectSchema("Replace the supported validators of an existing field with compatible rules.", map[string]*huma.Schema{
		fieldKeyProperty: {Type: huma.TypeString, Pattern: contentKeyPattern},
		configKey:        {Type: huma.TypeObject, Description: "Full kind-specific options. Existing accepted values must remain valid."},
	}, []string{fieldKeyProperty, configKey}, nil)
	schema := closedObjectSchema("Add optional fields, revise compatible rules, or replace field label sets.", map[string]*huma.Schema{
		publicationFieldsProperty:     publicationFieldsSchema(),
		expectedVersionField:          contentVersionSchema("Current collection version, required to edit publication fields.", "1"),
		expectedSchemaField:           contentVersionSchema("Current schema number, required when adding fields or revising rules.", "1"),
		addFieldsField:                registryFieldsSchema(),
		editLabelsField:               {Type: huma.TypeArray, Items: label, MinItems: new(1), MaxItems: new(64)},
		editRulesField:                {Type: huma.TypeArray, Items: rule, MinItems: new(1), MaxItems: new(64)},
		"initialize_new_field_access": {Type: huma.TypeBoolean, Description: "Request exact grants for newly added optional fields."},
	}, nil, registryFieldChangesInput{
		Labels: []registryLabelChange{{
			Key: "headline", ExpectedVersion: content.FieldLabelVersion(nil), DisplayLabels: json.RawMessage(`{"pl":{"label":"Tytuł"}}`),
		}},
	})
	add := &huma.Schema{Type: huma.TypeObject, Required: []string{addFieldsField, expectedSchemaField},
		Properties: map[string]*huma.Schema{addFieldsField: schema.Properties[addFieldsField], expectedSchemaField: schema.Properties[expectedSchemaField]}}
	labels := &huma.Schema{Type: huma.TypeObject, Required: []string{editLabelsField},
		Properties: map[string]*huma.Schema{editLabelsField: schema.Properties[editLabelsField]}}
	rules := &huma.Schema{Type: huma.TypeObject, Required: []string{editRulesField, expectedSchemaField},
		Properties: map[string]*huma.Schema{editRulesField: schema.Properties[editRulesField], expectedSchemaField: schema.Properties[expectedSchemaField]}}
	settings := &huma.Schema{Type: huma.TypeObject, Required: []string{publicationFieldsProperty, expectedVersionField}, Properties: map[string]*huma.Schema{publicationFieldsProperty: schema.Properties[publicationFieldsProperty], expectedVersionField: schema.Properties[expectedVersionField]}}
	schema.AnyOf = []*huma.Schema{add, labels, rules, settings}
	schema.MinProperties = new(1)
	schema.DependentRequired = map[string][]string{addFieldsField: {expectedSchemaField}, editRulesField: {expectedSchemaField}, publicationFieldsProperty: {expectedVersionField}, expectedVersionField: {publicationFieldsProperty}}
	schema.PrecomputeMessages()
	return schema
}
