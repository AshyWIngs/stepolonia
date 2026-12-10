package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"stepolonia/apps/api/internal/identity"
)

func writePresentation(ctx context.Context, tx *sql.Tx, schema TypeSchema, change PresentationChange, publish bool) (Presentation, bool, error) {
	if !schema.Enabled || !validPresentationScope(change.PresentationScope) {
		return Presentation{}, false, identity.ErrValidation
	}
	current, err := readPresentation(ctx, tx, schema.TypeID, change.PresentationScope)
	if err != nil {
		return current, false, err
	}
	if err := change.validateChange(ctx, tx, schema, current, publish); err != nil {
		return current, false, err
	}
	before, err := requirePresentationImpact(ctx, tx, schema.TypeID, change.PresentationScope, change.Inherit)
	if err != nil {
		return current, false, err
	}
	if err = change.saveRevision(ctx, tx, schema.TypeID, current.Version, publish); err != nil {
		return current, false, err
	}
	after, err := requirePresentationImpact(ctx, tx, schema.TypeID, change.PresentationScope, publish)
	if err != nil {
		return current, false, err
	}
	saved, err := readPresentation(ctx, tx, schema.TypeID, change.PresentationScope)
	return saved, before || after, err
}

func (c *PresentationChange) validateChange(ctx context.Context, tx *sql.Tx, schema TypeSchema, current Presentation, publish bool) error {
	if current.Version != c.ExpectedVersion {
		return identity.ErrVersionConflict
	}
	if publish {
		if err := c.loadRevision(ctx, tx, schema.TypeID, current); err != nil {
			return err
		}
	} else if current.Version == "0" || current.Inherited {
		if err := c.checkBase(ctx, tx, schema.TypeID); err != nil {
			return err
		}
	}
	// An obsolete field in the discarded override must not prevent returning to inheritance.
	if c.Inherit {
		return nil
	}
	return validatePresentation(ctx, tx, schema, c.PresentationScope, c.Sections)
}

func requirePresentationImpact(ctx context.Context, tx *sql.Tx, typeID string, scope PresentationScope, promoted bool) (bool, error) {
	if !promoted {
		return false, nil
	}
	return presentationAffectsHome(ctx, tx, typeID, scope)
}

func readPresentation(ctx context.Context, tx *sql.Tx, typeID string, scope PresentationScope) (Presentation, error) {
	p, err := scanPresentation(tx.QueryRowContext(ctx, presentationRows+` AND p.view_kind=$2 AND p.variant=$3 AND p.language_scope=$4`, typeID, scope.View, scope.Variant, scope.Language))
	if errors.Is(err, sql.ErrNoRows) {
		return Presentation{PresentationScope: scope, Version: "0", PublishedVersion: "0"}, nil
	}
	return p, err
}
func (c *PresentationChange) loadRevision(ctx context.Context, tx *sql.Tx, typeID string, current Presentation) error {
	if current.Version == "0" || current.Inherited && c.RestoreVersion == "" || c.Inherit && (c.Language == "" || c.RestoreVersion != "" || current.PublishedVersion == "0") {
		return identity.ErrValidation
	}
	c.Sections = current.Sections
	if c.RestoreVersion == "" {
		return nil
	}
	version, err := strconv.ParseInt(c.RestoreVersion, 10, 64)
	if err != nil || version < 1 {
		return identity.ErrValidation
	}
	var raw []byte
	err = tx.QueryRowContext(ctx, `SELECT sections FROM public.content_presentation_revisions WHERE type_id=$1 AND view_kind=$2 AND variant=$3 AND language_scope=$4 AND version=$5 AND revision_action='published'`, typeID, c.View, c.Variant, c.Language, version).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ErrValidation
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, &c.Sections)
}
func (c PresentationChange) saveRevision(ctx context.Context, tx *sql.Tx, typeID, version string, publish bool) error {
	seq, err := strconv.ParseInt(version, 10, 64)
	if err != nil {
		return err
	}
	seq++
	raw, err := json.Marshal(c.Sections)
	if err != nil {
		return err
	}
	var withinLimit bool
	err = tx.QueryRowContext(ctx, `SELECT count(*)<256 AND coalesce(sum(octet_length(r.sections::text)),0)+$5<=4194304 FROM public.content_presentations p
 JOIN public.content_presentation_revisions r USING(type_id,view_kind,variant,language_scope,version)
 WHERE p.type_id=$1 AND (p.view_kind,p.variant,p.language_scope)<>($2,$3,$4)`, typeID, c.View, c.Variant, c.Language, len(raw)).Scan(&withinLimit)
	if err != nil {
		return err
	}
	if !withinLimit {
		return identity.ErrValidation
	}
	action := "draft"
	if publish {
		action = "published"
	}
	if c.Inherit {
		action = "inherited"
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO public.content_presentation_revisions(type_id,view_kind,variant,language_scope,version,sections,revision_action) VALUES($1,$2,$3,$4,$5,$6,$7)`, typeID, c.View, c.Variant, c.Language, seq, raw, action); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.content_presentations(type_id,view_kind,variant,language_scope,version,published_version) VALUES($1,$2,$3,$4,$5,CASE WHEN $6::boolean THEN $5::bigint END)
 ON CONFLICT(type_id,view_kind,variant,language_scope) DO UPDATE SET version=excluded.version,
 published_version=CASE WHEN $7 THEN NULL ELSE coalesce(excluded.published_version,content_presentations.published_version) END`, typeID, c.View, c.Variant, c.Language, seq, publish, c.Inherit)
	return err
}

func (c PresentationChange) checkBase(ctx context.Context, tx *sql.Tx, typeID string) error {
	var base PresentationBase
	err := tx.QueryRowContext(ctx, `SELECT variant,language_scope,published_version::text FROM public.content_presentations
 WHERE type_id=$1 AND view_kind=$2 AND variant IN ('',$3) AND language_scope IN ('',$4)
 AND (variant,language_scope)<>($3,$4) AND published_version IS NOT NULL
 ORDER BY (variant=$3) DESC,(language_scope=$4) DESC LIMIT 1`, typeID, c.View, c.Variant, c.Language).Scan(&base.Variant, &base.Language, &base.Version)
	if errors.Is(err, sql.ErrNoRows) {
		if c.Base == nil {
			return nil
		}
		return identity.ErrVersionConflict
	}
	if err != nil {
		return err
	}
	if c.Base == nil || base != *c.Base {
		return identity.ErrVersionConflict
	}
	return nil
}
