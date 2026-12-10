package content

import (
	"context"
	"database/sql"
	"encoding/json"

	"stepolonia/apps/api/internal/identity"
)

type FieldLabelChange struct {
	Key             string
	ExpectedVersion string
	DisplayLabels   json.RawMessage
}

type FieldRulesChange struct {
	Key    string          `json:"key"`
	Config json.RawMessage `json:"config"`
}

type CollectionFieldChanges struct {
	PublicationFields *PublicationFields
	ExpectedVersion   int64
	TypeKey           string
	ExpectedSchema    int64
	Add               []Definition
	Labels            []FieldLabelChange
	Rules             []FieldRulesChange
	Initialize        bool
}

func FieldLabelVersion(labels json.RawMessage) string {
	return collectionVersionToken(string(canonicalJSON(defaultObject(labels))))
}

func (e *DraftEditor) ChangeCollectionFields(ctx context.Context, req identity.AuthRequest, input CollectionFieldChanges) (RegistryWriteResult, error) {
	return e.reviseManagedCollection(ctx, req, input.TypeKey, input.Initialize, len(input.Rules) > 0, func(ctx context.Context, tx *sql.Tx, current *TypeSchema) ([]Definition, error) {
		if input.PublicationFields != nil {
			if input.ExpectedVersion != current.Version {
				return nil, problem(Conflict, versionConflictCode)
			}
			if err := input.PublicationFields.validate(); err != nil {
				return nil, err
			}
			value := *input.PublicationFields
			if _, err := tx.ExecContext(ctx, `UPDATE public.content_types SET public_author_enabled=$2,public_date_enabled=$3,
 public_author_labels=$4,public_date_labels=$5 WHERE id=$1`, current.TypeID, value.Author.Enabled, value.Date.Enabled, value.Author.Labels, value.Date.Labels); err != nil {
				return nil, err
			}
			current.PublicationFields = value
		}
		return mergeCollectionFields(*current, input)
	})
}

func mergeCollectionFields(current TypeSchema, input CollectionFieldChanges) ([]Definition, error) {
	if input.PublicationFields == nil && len(input.Add)+len(input.Labels)+len(input.Rules) == 0 || input.Initialize && len(input.Add) == 0 {
		return nil, problem(Validation, invalidFieldCode)
	}
	if len(input.Add)+len(input.Rules) > 0 && current.SchemaNo != input.ExpectedSchema {
		return nil, problem(Conflict, versionConflictCode)
	}
	fields := append([]Definition(nil), current.Fields...)
	positions := make(map[string]int, len(fields))
	for i, field := range fields {
		positions[field.Key] = i
	}
	for _, field := range input.Add {
		if _, exists := positions[field.Key]; exists || field.ID != "" || field.Required {
			return nil, problem(Validation, invalidFieldCode)
		}
	}
	if err := applyFieldLabels(fields, positions, input.Labels); err != nil {
		return nil, err
	}
	if err := applyFieldRules(fields, positions, input.Rules); err != nil {
		return nil, err
	}
	return append(fields, input.Add...), nil
}

func applyFieldRules(fields []Definition, positions map[string]int, rules []FieldRulesChange) error {
	seenRules := make(map[string]bool, len(rules))
	for _, rule := range rules {
		position, exists := positions[rule.Key]
		if !exists || seenRules[rule.Key] || len(rule.Config) == 0 {
			return problem(Validation, invalidFieldCode)
		}
		seenRules[rule.Key] = true
		fields[position].Config = rule.Config
	}
	return nil
}

func applyFieldLabels(fields []Definition, positions map[string]int, labels []FieldLabelChange) error {
	seen := make(map[string]bool, len(labels))
	for _, label := range labels {
		position, exists := positions[label.Key]
		if !exists || seen[label.Key] {
			return problem(Validation, invalidFieldCode)
		}
		seen[label.Key] = true
		if FieldLabelVersion(fields[position].DisplayLabels) != label.ExpectedVersion {
			return problem(Conflict, versionConflictCode)
		}
		fields[position].DisplayLabels = label.DisplayLabels
	}
	return nil
}
