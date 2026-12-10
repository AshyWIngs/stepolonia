package content

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"stepolonia/apps/api/internal/publication"
)

// PublicReader reads only security-barrier views through a dedicated runtime pool.
type PublicReader struct{ db *sql.DB }

func NewPublicReader(db *sql.DB) *PublicReader { return &PublicReader{db: db} }
func (r *PublicReader) begin(ctx context.Context) (*sql.Tx, error) {
	if r == nil || r.db == nil {
		return nil, problem(Unavailable, "database_unavailable")
	}
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if err != nil {
		return nil, databaseError(err)
	}
	var allowed bool
	err = tx.QueryRowContext(ctx, `SELECT current_user=session_user
 AND NOT (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls)
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_auth_members WHERE member=r.oid)
 AND NOT pg_catalog.has_schema_privilege(r.oid,'public','CREATE')
 AND NOT pg_catalog.has_database_privilege(r.oid,current_database(),'CREATE,TEMP')
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_class c JOIN pg_catalog.pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname='public' AND c.relkind IN ('r','p') AND
 (pg_catalog.has_table_privilege(r.oid,c.oid,'SELECT') OR pg_catalog.has_any_column_privilege(r.oid,c.oid,'SELECT')))
 FROM pg_catalog.pg_roles r WHERE rolname=current_user`).Scan(&allowed)
	if err != nil || !allowed {
		_ = tx.Rollback()
		if err != nil {
			return nil, databaseError(err)
		}
		return nil, problem(Unavailable, "public_connection_required")
	}
	return tx, nil
}
func (r *PublicReader) ListLanguages(ctx context.Context) ([]Language, error) {
	tx, err := r.begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT code,name,native_name,direction FROM public.public_languages ORDER BY code COLLATE "C"`)
	if err != nil {
		return nil, databaseError(err)
	}
	result := []Language{}
	for rows.Next() {
		var l Language
		if err = rows.Scan(&l.Code, &l.Name, &l.NativeName, &l.Direction); err != nil {
			_ = rows.Close()
			return nil, databaseError(err)
		}
		result = append(result, l)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return nil, databaseError(err)
	}
	return result, databaseError(tx.Commit())
}
func publicPath(language, namespace, slug string) string {
	return "/" + url.PathEscape(language) + "/" + url.PathEscape(namespace) + "/" + url.PathEscape(slug)
}
func validatePublicInput(typeKey, language string) (string, error) {
	if !typeKeyPattern.MatchString(typeKey) {
		return "", problem(Validation, "invalid_type_key")
	}
	return normalizeLanguage(language)
}
func (r *PublicReader) List(ctx context.Context, typeKey, language string, page Page) (PublicPage, error) {
	code, err := validatePublicInput(typeKey, language)
	if err != nil {
		return PublicPage{}, err
	}
	if page.Limit < 1 || page.Limit > 100 || page.Offset < 0 || page.Offset > 10000 || !page.Publication.Valid() {
		return PublicPage{}, problem(Validation, invalidPageCode)
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return PublicPage{}, err
	}
	defer func() { _ = tx.Rollback() }()
	dateEnabled, err := publicCollectionDateEnabled(ctx, tx, code, typeKey)
	if err != nil {
		return PublicPage{}, err
	}
	if !dateEnabled && page.Publication != (publication.Window{}) {
		return PublicPage{}, problem(Validation, "publication_date_unavailable")
	}
	items, err := listPublishedItems(ctx, tx, typeKey, code, page, false)
	if err != nil {
		return PublicPage{}, err
	}
	items, next, err := completePublicPage(ctx, tx, items, page.Limit, page.Offset)
	if err != nil {
		return PublicPage{}, err
	}
	return PublicPage{Items: items, NextOffset: next, PublicationDateEnabled: dateEnabled}, databaseError(tx.Commit())
}

func completePublicPage(ctx context.Context, tx *sql.Tx, items []PublicItem, limit, offset int) ([]PublicItem, *int, error) {
	var nextOffset *int
	if len(items) > limit {
		items = items[:limit]
		next := offset + limit
		if next <= 10000 {
			nextOffset = &next
		}
	}
	for i := range items {
		if err := completePublicItem(ctx, tx, &items[i]); err != nil {
			return nil, nil, err
		}
	}
	return items, nextOffset, nil
}

// Keep the column order in sync with scanPublicItem.
const publicItemColumns = `i.item_id,i.type_key,i.route_namespace,i.schema_no,i.publication_id,
 i.language_code,i.slug,i.shared_values,i.localized_values,i.field_metadata,m.published_at,m.public_author_enabled,
 coalesce(m.author_login,''),coalesce(m.profile_id::text,''),coalesce(m.public_publisher_name,''),coalesce(m.author_label,''),coalesce(m.date_label,'')`

// Read heavy field projections only for the selected page. The bounded key
// array lets PostgreSQL push an index condition through the public view.
const publicPageCards = ` LIMIT $3 OFFSET $4),
 cards AS MATERIALIZED (SELECT i.* FROM public.public_content_items i
 WHERE i.language_code=$2 AND i.item_id=ANY((SELECT array_agg(item_id) FROM page)::uuid[]))
 SELECT ` + publicItemColumns + ` FROM page m JOIN cards i USING(item_id,publication_id,language_code)`

func listPublishedItems(ctx context.Context, tx *sql.Tx, typeKey, language string, page Page, composition bool) ([]PublicItem, error) {
	const filteredPage = `WITH page AS MATERIALIZED (SELECT m.* FROM public.public_content_feed m
 WHERE m.type_key=$1 AND m.language_code=$2
 AND ($5::timestamptz IS NULL OR m.published_at >= $5)
 AND ($6::timestamptz IS NULL OR m.published_at < $6)`
	const newestOrder = " ORDER BY m.published_at DESC, m.item_id DESC"
	const oldestOrder = " ORDER BY m.published_at ASC, m.item_id DESC"
	const newestPage = filteredPage + newestOrder + publicPageCards + newestOrder
	const oldestPage = filteredPage + oldestOrder + publicPageCards + oldestOrder

	query := newestPage
	if page.Publication.Sort == publication.Oldest {
		query = oldestPage
	}
	from, before := page.Publication.SQLBounds()
	rows, err := tx.QueryContext(ctx, query, typeKey, language, page.Limit+1, page.Offset, from, before)
	return scanItemRows(rows, err, composition)
}

func publicCollectionDateEnabled(ctx context.Context, tx *sql.Tx, code, typeKey string) (bool, error) {
	var enabled bool
	err := tx.QueryRowContext(ctx, `SELECT f.public_date_enabled FROM public.public_content_system_fields f
 WHERE f.key=$2 AND EXISTS(SELECT 1 FROM public.public_languages WHERE code=$1)`, code, typeKey).Scan(&enabled)
	if errors.Is(err, sql.ErrNoRows) {
		return false, problem(NotFound, contentNotFoundCode)
	}
	return enabled, databaseError(err)
}
func scanPublicItems(rows *sql.Rows, err error) ([]PublicItem, error) {
	return scanItemRows(rows, err, false)
}
func scanItemRows(rows *sql.Rows, err error, composition bool) ([]PublicItem, error) {
	if err != nil {
		return nil, databaseError(err)
	}
	defer func() { _ = rows.Close() }()
	items := []PublicItem{}
	for rows.Next() {
		item, err := scanItem(rows, nil, composition)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, databaseError(rows.Err())
}

type publicScanner interface{ Scan(...any) error }

func scanItem(row publicScanner, displayMetadata *[]byte, composition bool) (PublicItem, error) {
	var item PublicItem
	var namespace string
	var schema int64
	var author PublicAuthor
	var authorEnabled bool
	var publishedAt sql.NullTime
	var shared, localized, metadata []byte
	destinations := []any{&item.ItemID, &item.TypeKey, &namespace, &schema, &item.PublicationID, &item.Language, &item.Slug, &shared, &localized, &metadata, &publishedAt, &authorEnabled, &author.Login, &author.ProfileID, &author.Credit, &author.Label, &item.PublicationDateLabel}
	if displayMetadata != nil {
		destinations = append(destinations, displayMetadata)
	}
	err := row.Scan(destinations...)
	if err != nil {
		return item, databaseError(err)
	}
	if !registeredNamespace(namespace) || schema < 1 {
		return item, problem(Unavailable, invalidPublicProjectionCode)
	}
	item.SchemaNo = strconv.FormatInt(schema, 10)
	if publishedAt.Valid {
		item.PublishedAt = publishedAt.Time.UTC()
	}
	if authorEnabled {
		item.Author = &author
	}
	item.CanonicalURL = publicPath(item.Language, namespace, item.Slug)
	filterType := item.TypeKey
	if composition {
		filterType = ""
	}
	item.Shared, err = tagPublicValues(shared, metadata, scopeShared, filterType)
	if err != nil {
		return item, err
	}
	item.Localized, err = tagPublicValues(localized, metadata, scopeLocalized, filterType)
	return item, err
}
func tagPublicValues(data, metadata []byte, scope, typeKey string) (map[string]PublicFieldValue, error) {
	var values map[string]json.RawMessage
	var fields map[string]struct{ Kind, Scope string }
	if json.Unmarshal(data, &values) != nil || json.Unmarshal(metadata, &fields) != nil {
		return nil, problem(Unavailable, invalidPublicProjectionCode)
	}
	result := map[string]PublicFieldValue{}
	for key, value := range values {
		if typeKey == portalHomeTypeKey && isHomePresentationField(key) {
			continue
		}
		field, ok := fields[key]
		if !ok || field.Scope != scope {
			return nil, problem(Unavailable, invalidPublicProjectionCode)
		}
		if !validPublicScalar(field.Kind, value) {
			return nil, problem(Unavailable, invalidPublicProjectionCode)
		}
		result[key] = PublicFieldValue{Kind: field.Kind, Value: value}
	}
	return result, nil
}
func validPublicScalar(kind string, value json.RawMessage) bool {
	if string(value) == "null" {
		return false
	}
	switch kind {
	case kindBoolean:
		var b bool
		return json.Unmarshal(value, &b) == nil
	case kindString, kindText, kindImage, kindMarkdown, kindEnum, kindInteger, kindDecimal, kindDatetime:
		var s string
		return json.Unmarshal(value, &s) == nil
	default:
		return false
	}
}

func (r *PublicReader) Resolve(ctx context.Context, typeKey, language, slug string) (Resolution, error) {
	code, err := validatePublicInput(typeKey, language)
	if err != nil {
		return Resolution{}, err
	}
	if len(slug) > 200 || !slugPattern.MatchString(slug) {
		return Resolution{}, problem(Validation, invalidSlugCode)
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return Resolution{}, err
	}
	defer func() { _ = tx.Rollback() }()
	resolved, err := resolvePublicItem(ctx, tx, typeKey, code, slug, false)
	if err != nil {
		return Resolution{}, err
	}
	return resolved, databaseError(tx.Commit())
}

func resolvePublicItem(ctx context.Context, tx *sql.Tx, typeKey, code, slug string, composition bool) (Resolution, error) {
	// Resolve the canonical route or alias before loading this translation's fields.
	const resolveRoute = `WITH route AS MATERIALIZED (
 SELECT item_id,publication_id FROM public.public_content_routes
 WHERE namespace=(SELECT route_namespace FROM public.public_content_types WHERE key=$1)
 AND type_key=$1 AND language_code=$2 AND requested_slug=$3)
 SELECT ` + publicItemColumns + `,i.display_metadata FROM public.public_content_items i
 JOIN public.public_content_publication_metadata m USING(publication_id,language_code)
 WHERE i.item_id=(SELECT item_id FROM route) AND m.publication_id=(SELECT publication_id FROM route)
 AND i.language_code=$2`
	row := tx.QueryRowContext(ctx, resolveRoute, typeKey, code, slug)
	var displayMetadata []byte
	item, err := scanItem(row, &displayMetadata, composition)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Resolution{}, problem(NotFound, contentNotFoundCode)
		}
		return Resolution{}, err
	}
	if err = completeItem(ctx, tx, &item, composition); err != nil {
		return Resolution{}, err
	}
	item.FieldLabels, err = publicFieldLabels(displayMetadata, item)
	if err != nil {
		return Resolution{}, err
	}
	return Resolution{Item: item, Redirect: item.Slug != slug}, nil
}

func publicFieldLabels(metadata []byte, item PublicItem) (map[string]string, error) {
	var fields map[string]map[string]struct {
		Label string `json:"label"`
	}
	if err := json.Unmarshal(metadata, &fields); err != nil {
		return nil, problem(Unavailable, invalidPublicProjectionCode)
	}
	labels := make(map[string]string)
	add := func(key string) {
		if label := strings.TrimSpace(fields[key][item.Language].Label); label != "" {
			labels[key] = label
		}
	}
	for key := range item.Shared {
		add(key)
	}
	for key := range item.Localized {
		add(key)
	}
	for _, relation := range item.Relations {
		add(relation.FieldKey)
	}
	return labels, nil
}
func completePublicItem(ctx context.Context, tx *sql.Tx, item *PublicItem) error {
	return completeItem(ctx, tx, item, false)
}
func completeItem(ctx context.Context, tx *sql.Tx, item *PublicItem, composition bool) error {
	item.Translations = []PublicTranslation{}
	rows, err := tx.QueryContext(ctx, `SELECT language_code,slug,route_namespace FROM public.public_content_items WHERE item_id=$1 AND publication_id=$2 ORDER BY language_code COLLATE "C"`, item.ItemID, item.PublicationID)
	if err != nil {
		return databaseError(err)
	}
	for rows.Next() {
		var t PublicTranslation
		var namespace string
		if err = rows.Scan(&t.Language, &t.Slug, &namespace); err != nil {
			_ = rows.Close()
			return databaseError(err)
		}
		if !registeredNamespace(namespace) {
			_ = rows.Close()
			return problem(Unavailable, invalidPublicProjectionCode)
		}
		t.CanonicalURL = publicPath(t.Language, namespace, t.Slug)
		item.Translations = append(item.Translations, t)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return databaseError(err)
	}
	return completeRelations(ctx, tx, item, composition)
}

func completeRelations(ctx context.Context, tx *sql.Tx, item *PublicItem, composition bool) error {
	item.Relations = []PublicRelation{}
	const itemRelations = `SELECT field_key,target_item_id,target_route_namespace,target_slug
 FROM public.public_composition_relations WHERE publication_id=$1 AND language_code=$2 AND ($3 OR position=0)
 ORDER BY field_key COLLATE "C",position`
	rows, err := tx.QueryContext(ctx, itemRelations, item.PublicationID, item.Language, composition)
	if err != nil {
		return databaseError(err)
	}
	for rows.Next() {
		var key, id, namespace, slug string
		if err = rows.Scan(&key, &id, &namespace, &slug); err != nil {
			_ = rows.Close()
			return databaseError(err)
		}
		if !composition && item.TypeKey == portalHomeTypeKey && isHomePresentationField(key) {
			continue
		}
		if !registeredNamespace(namespace) {
			_ = rows.Close()
			return problem(Unavailable, invalidPublicProjectionCode)
		}
		item.Relations = appendOrderedTarget(item.Relations, key, PublicTarget{ItemID: id, CanonicalURL: publicPath(item.Language, namespace, slug)})
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return fmt.Errorf("public relations: %w", databaseError(err))
	}
	return nil
}
