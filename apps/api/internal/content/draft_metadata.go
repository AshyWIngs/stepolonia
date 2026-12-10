package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/identity"
)

type DraftFieldMetadata struct {
	FieldID        string          `json:"field_id" format:"uuid" doc:"Stable field ID used in grants."`
	Key            string          `json:"key" pattern:"^[a-z][a-z0-9_]{0,63}$" doc:"Stable key used in scalar draft changes."`
	Kind           string          `json:"kind" doc:"Registry kind of the field."`
	Scope          string          `json:"scope" doc:"Shared across locales or stored per locale."`
	Visibility     string          `json:"visibility" doc:"Whether the field can appear in public projections."`
	Required       bool            `json:"required" doc:"Requires a value for readiness. Drafts can remain incomplete."`
	Editable       bool            `json:"editable" doc:"The current session can update this field on the draft."`
	RelationTarget string          `json:"relation_target,omitempty" pattern:"^[a-z][a-z0-9_]{0,63}$" doc:"Target collection key for a relation, when the actor can browse that collection."`
	Config         json.RawMessage `json:"config"`
	DisplayLabels  json.RawMessage `json:"display_labels"`
}

func (DraftFieldMetadata) TransformSchema(_ huma.Registry, schema *huma.Schema) *huma.Schema {
	schema.Properties["kind"].Enum = []any{kindString, kindText, kindMarkdown, kindImage, kindEnum, kindInteger, kindDecimal, kindDatetime, kindBoolean, kindRelation, kindRelations}
	schema.Properties["scope"].Enum = []any{scopeShared, scopeLocalized}
	schema.Properties["visibility"].Enum = []any{visibilityPublic, visibilityPrivate}
	schema.Properties["config"] = &huma.Schema{
		Type: huma.TypeObject, Description: "Kind-specific constraints from the pinned definition.",
	}
	schema.Properties["display_labels"] = &huma.Schema{
		Type: huma.TypeObject, Description: "Current locale-keyed labels and help text.",
		AdditionalProperties: &huma.Schema{
			Type: huma.TypeObject, AdditionalProperties: false,
			Properties: map[string]*huma.Schema{"label": {Type: huma.TypeString}, "help": {Type: huma.TypeString}},
		},
	}
	schema.AdditionalProperties = false
	return schema
}

type DraftMetadata struct {
	PresentationVariant  string                      `json:"presentation_variant"`
	PresentationVariants []string                    `json:"presentation_variants" nullable:"false"`
	HomeAssignment       *HomeAssignment             `json:"home_assignment,omitempty"`
	IsAuthor             bool                        `json:"is_author"`
	AuthorLogin          string                      `json:"author_login,omitempty"`
	PublicAuthorEnabled  bool                        `json:"public_author_enabled"`
	AnonymousLocales     []string                    `json:"anonymous_locales" nullable:"false"`
	ItemID               string                      `json:"item_id"`
	SchemaNo             int64                       `json:"schema_no,string"`
	Version              int64                       `json:"version,string"`
	CurrentSchemaNo      int64                       `json:"current_schema_no,string"`
	AdoptRemovesFields   bool                        `json:"adopt_removes_fields,omitempty"`
	Fields               []DraftFieldMetadata        `json:"fields"`
	Actions              DraftActions                `json:"actions"`
	Published            []DraftPublishedTranslation `json:"published"`
	ReadyLocales         []string                    `json:"ready_locales"`
	RestorableLocales    []string                    `json:"restorable_locales,omitempty" doc:"Translations eligible for restoring the last sealed publication with the current session."`
}

type DraftPublishedTranslation struct {
	PublicTranslation
	identity.DraftPublication
}

type DraftActions struct {
	SharedReady bool `json:"shared_ready" doc:"The actor may mark the shared fields ready."`
	Ready       bool `json:"ready" doc:"The actor may mark a translation ready, subject to validation."`
	Publish     bool `json:"publish" doc:"The actor holds the item and field grants required for publication."`
	Unpublish   bool `json:"unpublish" doc:"The session holds a grant to remove this item's publication."`
	Adopt       bool `json:"adopt" doc:"The session can update all fields of the current collection schema."`
	Assign      bool `json:"assign,omitempty" doc:"The session can open the assignee editor for this material."`
	Discard     bool `json:"discard,omitempty" doc:"The actor may attempt to discard this never-published draft."`
}

// ListReadableCollections returns the collection choices for the draft browser.
func (e *DraftEditor) ListReadableCollections(ctx context.Context, req identity.AuthRequest, limit, offset int) (identity.ReadableCollectionPage, error) {
	if e == nil || e.auth == nil {
		return identity.ReadableCollectionPage{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftReadTimeout)
	defer cancel()
	return e.auth.ListReadableCollections(ctx, req, limit, offset)
}

// ReadDraftMetadata returns the readable field definitions from the pinned
// draft schema. Stable field IDs resolve the current labels and help text.
func (e *DraftEditor) ReadDraftMetadata(ctx context.Context, req identity.AuthRequest, typeKey, itemID string) (DraftMetadata, error) {
	if e == nil || e.auth == nil {
		return DraftMetadata{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftReadTimeout)
	defer cancel()
	var out DraftMetadata
	err := e.auth.WithSession(ctx, req, false, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		access, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, itemID)
		if err != nil {
			return err
		}
		if access.TypeKey != typeKey {
			return identity.ErrNotFound
		}
		out.ItemID = itemID
		var anonymousLocales, variants []byte
		err = tx.QueryRowContext(ctx, `SELECT d.schema_no,t.current_schema_no,i.version,coalesce(author.login_key,''),coalesce(i.author_id::text=$3,false),t.public_author_enabled,
 d.presentation_variant, to_json(ARRAY(SELECT DISTINCT cp.variant FROM public.content_presentations cp WHERE cp.type_id=d.type_id AND cp.view_kind='detail' AND cp.variant<>'' AND cp.published_version IS NOT NULL ORDER BY cp.variant)),
 to_json(ARRAY(SELECT locale_code FROM public.content_draft_locales WHERE item_id=d.item_id AND publish_anonymously ORDER BY locale_code)) FROM public.content_drafts d
 JOIN public.content_types t ON t.id=d.type_id
 JOIN public.content_items i ON i.id=d.item_id AND i.type_id=d.type_id
 LEFT JOIN public.users author ON author.id=i.author_id
 JOIN public.content_schemas s ON s.type_id=d.type_id AND s.schema_no=d.schema_no AND s.sealed
 WHERE d.item_id=$1 AND d.type_id=$2`, itemID, access.TypeID, session.UserID()).Scan(&out.SchemaNo, &out.CurrentSchemaNo, &out.Version, &out.AuthorLogin, &out.IsAuthor, &out.PublicAuthorEnabled, &out.PresentationVariant, &variants, &anonymousLocales)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := out.loadDraftLocaleChoices(variants, anonymousLocales); err != nil {
			return err
		}
		out.Fields, err = readGrantedDraftFields(ctx, tx, session.UserID(), access, out.SchemaNo)
		if err != nil {
			return err
		}
		return loadDraftMetadataStatus(ctx, tx, session, access, &out)
	})
	if err != nil {
		return DraftMetadata{}, err
	}
	return out, nil
}

func loadDraftMetadataStatus(ctx context.Context, tx *sql.Tx, session identity.Session, access identity.ContentItemAccess, out *DraftMetadata) error {
	canAssign, err := session.CanAssignContent(ctx, tx, access.TypeKey, out.ItemID)
	if err != nil {
		return err
	}
	out.Actions.Assign = canAssign
	out.Actions.Discard, err = canDiscardDraft(ctx, tx, session, access.TypeKey, out.ItemID)
	if err != nil {
		return err
	}
	if err := loadDraftActionHints(ctx, tx, session, out); err != nil {
		return err
	}
	if err := loadDraftLanguageStatus(ctx, tx, out); err != nil {
		return err
	}
	out.HomeAssignment, err = readHomeAssignment(ctx, tx, session, access, out.ItemID, len(out.Published) > 0)
	return err
}

func loadDraftLanguageStatus(ctx context.Context, tx *sql.Tx, out *DraftMetadata) error {
	var err error
	out.Published, err = readDraftPublicationLinks(ctx, tx, out.ItemID)
	if err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT l.locale_code FROM public.content_draft_locales l
 JOIN public.content_drafts d ON d.item_id=l.item_id
 JOIN public.languages lang ON lang.code=l.locale_code AND lang.is_enabled
 WHERE l.item_id=$1 AND l.ready_local_seq=l.local_seq AND l.ready_shared_seq=d.shared_seq
   AND l.ready_schema_no=d.schema_no AND l.ready_locale_generation=lang.generation
 ORDER BY l.locale_code`, out.ItemID)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	out.ReadyLocales = []string{}
	for rows.Next() {
		var code string
		if err := rows.Scan(&code); err != nil {
			return err
		}
		out.ReadyLocales = append(out.ReadyLocales, code)
	}
	return rows.Err()
}

func loadDraftActionHints(ctx context.Context, tx *sql.Tx, session identity.Session, out *DraftMetadata) error {
	update, err := optionalItemAccess(ctx, tx, session, identity.OpContentUpdate, out.ItemID)
	if err != nil {
		return err
	}
	for i := range out.Fields {
		out.Fields[i].Editable = update.AllowsField(out.Fields[i].FieldID)
	}
	if out.CurrentSchemaNo != out.SchemaNo && update.TypeID != "" {
		out.Actions.Adopt, _, err = schemaAccessCoverage(ctx, tx, update, out.CurrentSchemaNo)
		if err != nil {
			return err
		}
		if out.Actions.Adopt {
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (
 SELECT 1 FROM public.content_field_definitions old
 WHERE old.type_id=$1 AND old.schema_no=$2 AND NOT EXISTS (
  SELECT 1 FROM public.content_field_definitions next
  WHERE next.type_id=old.type_id AND next.field_id=old.field_id AND next.schema_no=$3))`,
				update.TypeID, out.SchemaNo, out.CurrentSchemaNo).Scan(&out.AdoptRemovesFields); err != nil {
				return err
			}
		}
	}
	return loadPublicationActionHints(ctx, tx, session, out)
}

func loadPublicationActionHints(ctx context.Context, tx *sql.Tx, session identity.Session, out *DraftMetadata) error {
	ready, err := optionalItemAccess(ctx, tx, session, identity.OpContentReady, out.ItemID)
	if err != nil {
		return err
	}
	out.Actions.Ready, out.Actions.SharedReady, err = schemaAccessCoverage(ctx, tx, ready, out.SchemaNo)
	if err != nil {
		return err
	}
	publish, err := optionalItemAccess(ctx, tx, session, identity.OpContentPublish, out.ItemID)
	if err != nil {
		return err
	}
	out.Actions.Publish, _, err = schemaAccessCoverage(ctx, tx, publish, out.SchemaNo)
	if err != nil {
		return err
	}
	out.RestorableLocales, err = restorableLocaleHints(ctx, tx, publish, out.ItemID)
	if err != nil {
		return err
	}
	unpublish, err := optionalItemAccess(ctx, tx, session, identity.OpContentUnpublish, out.ItemID)
	out.Actions.Unpublish = unpublish.TypeID != ""
	return err
}

func schemaAccessCoverage(ctx context.Context, tx *sql.Tx, access identity.ContentItemAccess, schemaNo int64) (all, shared bool, err error) {
	if access.TypeID == "" {
		return false, false, nil
	}
	ids := access.FieldIDs()
	if ids == nil {
		ids = []string{}
	}
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(bool_and(field_id=ANY($3::uuid[])),true),
 COALESCE(bool_and(field_id=ANY($3::uuid[])) FILTER (WHERE scope='shared'),true)
 FROM public.content_field_definitions WHERE type_id=$1 AND schema_no=$2`, access.TypeID, schemaNo, ids).Scan(&all, &shared)
	return all, shared, err
}

func optionalItemAccess(ctx context.Context, tx *sql.Tx, session identity.Session, op identity.Operation, itemID string) (identity.ContentItemAccess, error) {
	access, err := session.LoadContentItemAccess(ctx, tx, op, itemID)
	if errors.Is(err, identity.ErrNotFound) {
		return identity.ContentItemAccess{}, nil
	}
	return access, err
}

func readDraftPublicationLinks(ctx context.Context, tx *sql.Tx, itemID string) ([]DraftPublishedTranslation, error) {
	rows, err := tx.QueryContext(ctx, `SELECT l.locale_code,l.slug,t.route_namespace,
 coalesce(l.published_at,p.published_at),coalesce(u.login_key,'')
 FROM public.content_items i JOIN public.content_types t ON t.id=i.type_id
 JOIN public.content_publications p ON p.id=i.published_id AND p.item_id=i.id AND p.sealed
 JOIN public.content_publication_locales l ON l.publication_id=p.id
 JOIN public.languages lang ON lang.code=l.locale_code AND lang.is_enabled AND lang.generation=l.locale_generation
 LEFT JOIN public.users u ON u.id=l.publisher_id
 WHERE i.id=$1 ORDER BY l.locale_code`, itemID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []DraftPublishedTranslation{}
	for rows.Next() {
		var translation DraftPublishedTranslation
		var namespace string
		if err := rows.Scan(&translation.Language, &translation.Slug, &namespace, &translation.PublishedAt, &translation.PublisherLogin); err != nil {
			return nil, err
		}
		translation.PublishedAt = translation.PublishedAt.UTC()
		translation.CanonicalURL = publicPath(translation.Language, namespace, translation.Slug)
		out = append(out, translation)
	}
	return out, rows.Err()
}

func readGrantedDraftFields(ctx context.Context, tx *sql.Tx, actorID string, access identity.ContentItemAccess, schemaNo int64) ([]DraftFieldMetadata, error) {
	fields := []DraftFieldMetadata{}
	ids := access.FieldIDs()
	if len(ids) == 0 {
		return fields, nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT f.field_id::text,f.key,d.kind,d.scope,d.visibility,d.required,d.config,f.display_labels,COALESCE(target.key,'')
 FROM public.content_field_definitions d JOIN public.content_fields f USING(type_id,field_id)
 LEFT JOIN public.content_types target ON target.id=d.target_type_id AND target.enabled AND EXISTS (
   SELECT 1 FROM public.role_grants g
   JOIN public.permission_operations o ON o.key=g.operation AND o.scope='content'
   JOIN public.roles r ON r.id=g.role_id AND r.state='active'
   JOIN public.user_roles m ON m.role_id=r.id AND m.user_id=$4
   WHERE g.type_id=target.id AND g.operation=$5 AND g.scope='content' AND g.object_scope IN ('any','assigned')
 )
 WHERE d.type_id=$1 AND d.schema_no=$2 AND d.field_id=ANY($3::uuid[])
 ORDER BY f.key`, access.TypeID, schemaNo, ids, actorID, identity.OpContentRead)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var field DraftFieldMetadata
		if err := rows.Scan(&field.FieldID, &field.Key, &field.Kind, &field.Scope, &field.Visibility,
			&field.Required, &field.Config, &field.DisplayLabels, &field.RelationTarget); err != nil {
			return nil, err
		}
		fields = append(fields, field)
	}
	return fields, rows.Err()
}

func (m *DraftMetadata) loadDraftLocaleChoices(variants, anonymousLocales []byte) error {
	if err := json.Unmarshal(variants, &m.PresentationVariants); err != nil {
		return err
	}
	if err := json.Unmarshal(anonymousLocales, &m.AnonymousLocales); err != nil {
		return err
	}
	return nil
}
