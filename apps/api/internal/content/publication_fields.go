package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

// PublicationFields controls the reader-facing metadata for one collection.
type PublicationFields struct {
	Author PublicationFieldDisplay `json:"author"`
	Date   PublicationFieldDisplay `json:"date"`
}

type PublicationFieldDisplay struct {
	Enabled bool              `json:"enabled"`
	Labels  map[string]string `json:"labels"`
}

func (fields PublicationFields) validate() error {
	for _, field := range []PublicationFieldDisplay{fields.Author, fields.Date} {
		if field.Labels == nil || len(field.Labels) > 128 {
			return problem(Validation, invalidLabelsCode)
		}
		for code, label := range field.Labels {
			normalized, err := normalizeLanguage(code)
			if err != nil || normalized != code || !plainText(label) || strings.TrimSpace(label) == "" || len(label) > 512 {
				return problem(Validation, invalidLabelsCode)
			}
		}
	}
	return nil
}

func (schema *TypeSchema) loadPublicationFields(ctx context.Context, tx *sql.Tx) error {
	fields := &schema.PublicationFields
	var authorLabels, dateLabels []byte
	err := tx.QueryRowContext(ctx, `SELECT public_author_enabled,public_date_enabled,public_author_labels,public_date_labels FROM public.content_types WHERE id=$1`, schema.TypeID).Scan(&fields.Author.Enabled, &fields.Date.Enabled, &authorLabels, &dateLabels)
	if err != nil {
		return err
	}
	if err = json.Unmarshal(authorLabels, &fields.Author.Labels); err != nil {
		return err
	}
	return json.Unmarshal(dateLabels, &fields.Date.Labels)
}
