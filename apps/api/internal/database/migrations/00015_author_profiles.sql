-- +goose Up
-- <embedded UI catalog update>

ALTER TABLE public.users
ADD COLUMN profile_id uuid NOT NULL DEFAULT gen_random_uuid()
CONSTRAINT users_profile_id_key UNIQUE;

COMMENT ON COLUMN public.users.profile_id IS
'Public profile identifier independent of the private account ID.';

ALTER TABLE public.content_items
ADD COLUMN author_id uuid
CONSTRAINT content_items_author_id_fkey
REFERENCES public.users (id) ON DELETE RESTRICT;

COMMENT ON COLUMN public.content_items.author_id IS
'Account that created the draft. Older or imported items may have no author.';

ALTER TABLE public.content_draft_locales
ADD COLUMN publish_anonymously boolean NOT NULL DEFAULT false;

GRANT UPDATE (publish_anonymously)
ON public.content_draft_locales TO sp_publisher;

ALTER TABLE public.content_publication_locales
ADD COLUMN show_author boolean NOT NULL DEFAULT false;

COMMENT ON COLUMN public.content_publication_locales.show_author IS
'Whether this published translation opted into public account attribution.';

ALTER TABLE public.content_types
ADD COLUMN public_author_enabled boolean NOT NULL DEFAULT true,
ADD COLUMN public_date_enabled boolean NOT NULL DEFAULT true,
ADD COLUMN public_author_labels jsonb NOT NULL DEFAULT '{}'::jsonb,
ADD COLUMN public_date_labels jsonb NOT NULL DEFAULT '{}'::jsonb,
ADD CONSTRAINT content_types_public_author_labels_check CHECK (
    jsonb_typeof(public_author_labels) = 'object'
),
ADD CONSTRAINT content_types_public_date_labels_check CHECK (
    jsonb_typeof(public_date_labels) = 'object'
);

GRANT UPDATE (
    public_author_enabled, public_date_enabled,
    public_author_labels, public_date_labels
) ON public.content_types TO sp_publisher;

CREATE VIEW public.public_content_system_fields
WITH (security_barrier = true) AS
SELECT
    key,
    public_date_enabled
FROM public.content_types;

COMMENT ON VIEW public.public_content_system_fields IS
'Publication date filter availability for each collection.';

REVOKE ALL ON public.public_content_system_fields FROM public;

CREATE OR REPLACE VIEW public.public_content_items WITH (
    security_barrier = true
) AS
SELECT
    i.id AS item_id,
    t.key AS type_key,
    t.route_namespace,
    p.schema_no,
    p.id AS publication_id,
    l.locale_code AS language_code,
    l.slug,
    CASE WHEN t.public_date_enabled THEN p.published_at END AS published_at,
    coalesce((
        SELECT jsonb_object_agg(f.key, p.shared_values -> f.key)
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id AND d.schema_no = p.schema_no
            AND d.scope = 'shared'
            AND d.visibility = 'public'
            AND d.kind <> 'relation'
            AND p.shared_values ? f.key
    ), '{}'::jsonb) AS shared_values,
    coalesce((
        SELECT jsonb_object_agg(f.key, l.scalar_values -> f.key)
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id AND d.schema_no = p.schema_no
            AND d.scope = 'localized'
            AND d.visibility = 'public'
            AND d.kind <> 'relation'
            AND l.scalar_values ? f.key
    ), '{}'::jsonb) AS localized_values,
    coalesce((
        SELECT jsonb_object_agg(f.key, p.display_metadata -> f.key)
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id AND d.schema_no = p.schema_no
            AND d.visibility = 'public' AND p.display_metadata ? f.key
    ), '{}'::jsonb) AS display_metadata,
    coalesce((
        SELECT
            jsonb_object_agg(
                f.key,
                jsonb_build_object(
                    'kind',
                    d.kind,
                    'scope',
                    d.scope,
                    'config',
                    d.config,
                    'required',
                    d.required
                )
            )
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id
            AND d.schema_no = p.schema_no
            AND d.visibility = 'public'
    ), '{}'::jsonb) AS field_metadata
FROM public.content_items AS i
INNER JOIN public.content_types AS t ON i.type_id = t.id
INNER JOIN
    public.content_publications AS p
    ON i.published_id = p.id AND i.id = p.item_id AND p.sealed
INNER JOIN public.content_publication_locales AS l ON p.id = l.publication_id
INNER JOIN
    public.languages AS lang
    ON
        l.locale_code = lang.code
        AND lang.is_enabled
        AND l.locale_generation = lang.generation;

DROP VIEW public.public_content_publication_metadata;

CREATE VIEW public.public_content_publication_metadata
WITH (security_barrier = true) AS
SELECT
    item.publication_id,
    item.language_code,
    t.public_author_enabled,
    author.login_key AS author_login,
    author.profile_id,
    CASE
        WHEN t.public_author_enabled AND material.author_id IS null
            THEN translation.public_publisher_name
    END AS public_publisher_name,
    CASE
        WHEN t.public_date_enabled
            THEN coalesce(translation.published_at, item.published_at)
    END AS published_at,
    CASE
        WHEN t.public_author_enabled
            THEN t.public_author_labels ->> item.language_code
    END AS author_label,
    CASE
        WHEN t.public_date_enabled
            THEN t.public_date_labels ->> item.language_code
    END AS date_label
FROM public.public_content_items AS item
INNER JOIN public.content_types AS t ON item.type_key = t.key
INNER JOIN public.content_items AS material ON item.item_id = material.id
INNER JOIN public.content_publication_locales AS translation
    ON
        item.publication_id = translation.publication_id
        AND item.language_code = translation.locale_code
LEFT JOIN public.users AS author
    ON
        t.public_author_enabled AND translation.show_author
        AND material.author_id = author.id;

COMMENT ON VIEW public.public_content_publication_metadata IS
'Public attribution excludes the identity behind an anonymous translation.';

REVOKE ALL ON public.public_content_publication_metadata FROM public;

-- +goose Down
DROP VIEW public.public_content_publication_metadata;

CREATE OR REPLACE VIEW public.public_content_items WITH (
    security_barrier = true
) AS
SELECT
    i.id AS item_id,
    t.key AS type_key,
    t.route_namespace,
    p.schema_no,
    p.id AS publication_id,
    l.locale_code AS language_code,
    l.slug,
    p.published_at,
    coalesce((
        SELECT jsonb_object_agg(f.key, p.shared_values -> f.key)
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id AND d.schema_no = p.schema_no
            AND d.scope = 'shared'
            AND d.visibility = 'public'
            AND d.kind <> 'relation'
            AND p.shared_values ? f.key
    ), '{}'::jsonb) AS shared_values,
    coalesce((
        SELECT jsonb_object_agg(f.key, l.scalar_values -> f.key)
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id AND d.schema_no = p.schema_no
            AND d.scope = 'localized'
            AND d.visibility = 'public'
            AND d.kind <> 'relation'
            AND l.scalar_values ? f.key
    ), '{}'::jsonb) AS localized_values,
    coalesce((
        SELECT jsonb_object_agg(f.key, p.display_metadata -> f.key)
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id AND d.schema_no = p.schema_no
            AND d.visibility = 'public' AND p.display_metadata ? f.key
    ), '{}'::jsonb) AS display_metadata,
    coalesce((
        SELECT
            jsonb_object_agg(
                f.key,
                jsonb_build_object(
                    'kind',
                    d.kind,
                    'scope',
                    d.scope,
                    'config',
                    d.config,
                    'required',
                    d.required
                )
            )
        FROM public.content_field_definitions AS d
        INNER JOIN
            public.content_fields AS f
            ON d.type_id = f.type_id AND d.field_id = f.field_id
        WHERE
            d.type_id = p.type_id
            AND d.schema_no = p.schema_no
            AND d.visibility = 'public'
    ), '{}'::jsonb) AS field_metadata
FROM public.content_items AS i
INNER JOIN public.content_types AS t ON i.type_id = t.id
INNER JOIN
    public.content_publications AS p
    ON i.published_id = p.id AND i.id = p.item_id AND p.sealed
INNER JOIN public.content_publication_locales AS l ON p.id = l.publication_id
INNER JOIN
    public.languages AS lang
    ON
        l.locale_code = lang.code
        AND lang.is_enabled
        AND l.locale_generation = lang.generation;

CREATE VIEW public.public_content_publication_metadata
WITH (security_barrier = true) AS
SELECT
    item.publication_id,
    item.language_code,
    translation.public_publisher_name,
    coalesce(translation.published_at, item.published_at) AS published_at
FROM public.public_content_items AS item
INNER JOIN public.content_publication_locales AS translation
    ON
        item.publication_id = translation.publication_id
        AND item.language_code = translation.locale_code;

COMMENT ON VIEW public.public_content_publication_metadata IS
'Publication time and public credit for visible translations.';

REVOKE ALL ON public.public_content_publication_metadata FROM public;

DROP VIEW public.public_content_system_fields;

ALTER TABLE public.content_types
DROP COLUMN public_date_labels,
DROP COLUMN public_author_labels,
DROP COLUMN public_date_enabled,
DROP COLUMN public_author_enabled;

ALTER TABLE public.content_publication_locales DROP COLUMN show_author;
ALTER TABLE public.content_draft_locales DROP COLUMN publish_anonymously;
ALTER TABLE public.content_items DROP COLUMN author_id;
ALTER TABLE public.users DROP COLUMN profile_id;

DELETE FROM public.initial_ui_messages
WHERE message_key IN (
    'publication_author', 'anonymous_author', 'author_publications',
    'admin.publish_anonymously',
    'publication_local_from',
    'publication_local_before',
    'publication_missing_local_time',
    'admin.registry_publication_fields',
    'admin.registry_show_field',
    'admin.home_pin',
    'admin.home_unpin',
    'admin.home_pinned',
    'admin.home_pin_help',
    'admin.home_card_count'
);

DELETE FROM public.ui_message_keys
WHERE message_key IN (
    'publication_author', 'anonymous_author', 'author_publications',
    'admin.publish_anonymously',
    'publication_local_from',
    'publication_local_before',
    'publication_missing_local_time',
    'admin.registry_publication_fields',
    'admin.registry_show_field',
    'admin.home_pin',
    'admin.home_unpin',
    'admin.home_pinned',
    'admin.home_pin_help',
    'admin.home_card_count'
);
