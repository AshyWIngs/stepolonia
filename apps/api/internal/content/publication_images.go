package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

var imageMarkdown = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough))

func managedImageIDs(source string) []string {
	if !strings.Contains(source, ImagePath) {
		return nil
	}
	doc := imageMarkdown.Parser().Parse(text.NewReader([]byte(source)))
	images := map[string]struct{}{}
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if image, ok := node.(*ast.Image); ok && entering {
			id, managed := strings.CutPrefix(string(image.Destination), ImagePath)
			if managed && validImageID(id) {
				images[id] = struct{}{}
			}
			// Images nested in alt text are descriptions, not rendered assets.
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	ids := make([]string, 0, len(images))
	for id := range images {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func storePublicationImages(ctx context.Context, tx *sql.Tx, state DraftState, schema TypeSchema, id string, candidate publicationCandidate) error {
	for _, field := range schema.Fields {
		if field.Kind != kindMarkdown && field.Kind != kindImage {
			continue
		}
		if field.Scope == scopeShared {
			if err := storeFieldImages(ctx, tx, id, state.ItemID, field, "", candidate.Shared[field.Key]); err != nil {
				return err
			}
			continue
		}
		for locale, snapshot := range candidate.Locales {
			if err := storeFieldImages(ctx, tx, id, state.ItemID, field, locale, snapshot.Values[field.Key]); err != nil {
				return err
			}
		}
	}
	return nil
}

func storeFieldImages(ctx context.Context, tx *sql.Tx, publicationID, itemID string, field Definition, locale string, value json.RawMessage) error {
	var source string
	if len(value) == 0 {
		return nil
	}
	if err := json.Unmarshal(value, &source); err != nil {
		return err
	}
	ids := imageReferences(field.Kind, source)
	if len(ids) == 0 {
		return nil
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO public.content_publication_images (publication_id,image_id)
 SELECT $1,id FROM public.content_images WHERE item_id=$2 AND field_id=$3 AND locale_scope=$4 AND id=ANY($5::uuid[])`,
		publicationID, itemID, field.ID, locale, ids)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count != int64(len(ids)) {
		return problem(Validation, "invalid_image_reference")
	}
	return err
}

func imageReferences(kind, source string) []string {
	if kind == kindImage {
		id, ok := strings.CutPrefix(source, ImagePath)
		if ok && validImageID(id) {
			return []string{id}
		}
		return nil
	}
	return managedImageIDs(source)
}

// Preserve editorial order and the original alternative text for an existing Markdown cover.
func firstManagedImage(source string) (string, string) {
	if !strings.Contains(source, ImagePath) {
		return "", ""
	}
	data := []byte(source)
	doc := imageMarkdown.Parser().Parse(text.NewReader(data))
	var path, description string
	_ = ast.Walk(doc, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		image, ok := node.(*ast.Image)
		if !ok || !entering {
			return ast.WalkContinue, nil
		}
		id, managed := strings.CutPrefix(string(image.Destination), ImagePath)
		if !managed || !validImageID(id) {
			return ast.WalkSkipChildren, nil
		}
		path = ImagePath + id
		var alt strings.Builder
		_ = ast.Walk(image, func(child ast.Node, enter bool) (ast.WalkStatus, error) {
			if t, ok := child.(*ast.Text); ok && enter {
				alt.Write(t.Segment.Value(data))
			}
			return ast.WalkContinue, nil
		})
		description = alt.String()
		return ast.WalkStop, nil
	})
	return path, description
}
