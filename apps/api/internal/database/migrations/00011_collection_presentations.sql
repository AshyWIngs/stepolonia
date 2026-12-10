-- +goose Up
ALTER TABLE public.content_field_definitions
DROP CONSTRAINT content_field_definitions_kind_check;
ALTER TABLE public.content_field_definitions
ADD CONSTRAINT content_field_definitions_kind_check
CHECK (
    kind IN (
        'string',
        'text',
        'markdown',
        'boolean',
        'integer',
        'decimal',
        'datetime',
        'enum',
        'relation',
        'image'
    )
);

CREATE OR REPLACE VIEW public.public_content_images WITH (
    security_barrier = true
) AS
SELECT
    a.id,
    a.media_type,
    a.raster_bytes
FROM public.content_images AS a
WHERE EXISTS (
    SELECT 1
    FROM public.content_publication_images AS link
    INNER JOIN public.public_content_items AS p
        ON
            link.publication_id = p.publication_id
            AND a.item_id = p.item_id
            AND a.locale_scope IN ('', p.language_code)
    INNER JOIN public.content_fields AS f
        ON a.type_id = f.type_id AND a.field_id = f.field_id
    WHERE
        link.image_id = a.id
        AND p.field_metadata -> f.key ->> 'kind' IN ('markdown', 'image')
        AND p.field_metadata -> f.key ->> 'scope' = CASE
            WHEN a.locale_scope = '' THEN 'shared'
            ELSE 'localized'
        END
);


CREATE TABLE public.content_presentation_revisions (
    type_id uuid NOT NULL REFERENCES public.content_types (id),
    view_kind text NOT NULL CHECK (view_kind IN ('detail', 'card', 'list')),
    variant text COLLATE "C" NOT NULL CHECK (
        length(variant) <= 120 AND (view_kind = 'detail' OR variant = '')
    ),
    language_scope text COLLATE "C" NOT NULL CHECK (
        length(language_scope) <= 63
    ),
    version bigint NOT NULL CHECK (version > 0),
    revision_action text NOT NULL DEFAULT 'draft' CHECK (
        revision_action IN ('draft', 'published', 'inherited')
    ),
    sections jsonb NOT NULL CHECK (
        jsonb_typeof(sections) = 'array' AND jsonb_array_length(sections) <= 24
        AND octet_length(sections::text) <= 262144
    ),
    PRIMARY KEY (type_id, view_kind, variant, language_scope, version)
);

COMMENT ON TABLE public.content_presentation_revisions IS
'An immutable ordered collection layout saved by the Registry.';
COMMENT ON COLUMN public.content_presentation_revisions.language_scope IS
'An empty scope applies to all languages without their own publication.';
COMMENT ON COLUMN public.content_presentation_revisions.variant IS
'An empty name selects the standard presentation for the view.';

CREATE TABLE public.content_presentations (
    type_id uuid NOT NULL,
    view_kind text NOT NULL,
    variant text COLLATE "C" NOT NULL,
    language_scope text COLLATE "C" NOT NULL,
    version bigint NOT NULL,
    published_version bigint CHECK (published_version <= version),
    PRIMARY KEY (type_id, view_kind, variant, language_scope),
    FOREIGN KEY (type_id, view_kind, variant, language_scope, version)
    REFERENCES public.content_presentation_revisions,
    FOREIGN KEY (type_id, view_kind, variant, language_scope, published_version)
    REFERENCES public.content_presentation_revisions
);

COMMENT ON TABLE public.content_presentations IS
'Current draft and independently promoted revision for each collection view.';
COMMENT ON COLUMN public.content_presentations.published_version IS
'NULL before first publication. Empty published layouts remain effective.';

ALTER TABLE public.content_drafts
ADD COLUMN presentation_variant text COLLATE "C" NOT NULL DEFAULT ''
CHECK (length(presentation_variant) <= 120);
ALTER TABLE public.content_publications
ADD COLUMN presentation_variant text COLLATE "C" NOT NULL DEFAULT ''
CHECK (length(presentation_variant) <= 120);

COMMENT ON COLUMN public.content_drafts.presentation_variant IS
'Detail variant shared across the material translations.';
COMMENT ON COLUMN public.content_publications.presentation_variant IS
'Collection detail presentation selected by this sealed snapshot.';

CREATE VIEW public.public_presentations WITH (security_barrier = true) AS
SELECT
    t.key AS type_key,
    p.view_kind,
    p.variant,
    p.language_scope,
    r.sections
FROM public.content_presentations AS p
INNER JOIN public.content_types AS t ON p.type_id = t.id
INNER JOIN public.content_presentation_revisions AS r ON
    p.type_id = r.type_id
    AND p.view_kind = r.view_kind
    AND p.variant = r.variant
    AND p.language_scope = r.language_scope AND p.published_version = r.version;

CREATE VIEW public.public_presentation_fields WITH (security_barrier = true) AS
SELECT
    t.key AS type_key,
    f.field_id,
    f.key AS field_key
FROM public.content_types AS t
INNER JOIN public.content_field_definitions AS d
    ON
        t.id = d.type_id AND t.current_schema_no = d.schema_no
INNER JOIN
    public.content_fields AS f
    ON d.type_id = f.type_id AND d.field_id = f.field_id
WHERE d.visibility = 'public' AND NOT f.public_hidden;

CREATE VIEW public.public_presentation_sources WITH (security_barrier = true) AS
SELECT
    id AS type_id,
    key AS type_key,
    route_namespace
FROM public.content_types;

CREATE VIEW public.public_presentation_choices WITH (security_barrier = true) AS
SELECT
    i.item_id,
    i.language_code,
    p.presentation_variant AS variant
FROM public.public_content_items AS i
INNER JOIN public.content_publications AS p ON i.publication_id = p.id;

COMMENT ON VIEW public.public_presentations IS
'Published layouts exposed to the composition reader.';
COMMENT ON VIEW public.public_presentation_fields IS
'Currently visible Registry bindings available to compose a public page.';
COMMENT ON VIEW public.public_presentation_sources IS
'Public collection identities for feeds and section links.';
COMMENT ON VIEW public.public_presentation_choices IS
'Detail variant selected by a currently available translated publication.';

GRANT SELECT,
INSERT ON public.content_presentation_revisions,
public.content_presentations TO sp_publisher;
GRANT UPDATE (
    version, published_version
) ON public.content_presentations TO sp_publisher;
GRANT UPDATE (presentation_variant) ON public.content_drafts TO sp_publisher;
GRANT SELECT ON public.public_content_publication_metadata TO sp_publisher;
GRANT SELECT ON public.public_presentations, public.public_presentation_fields,
public.public_presentation_choices,
public.public_presentation_sources TO sp_publisher;

-- +goose Down
REVOKE SELECT ON public.public_content_publication_metadata FROM sp_publisher;
DROP VIEW public.public_presentation_choices;
DROP VIEW public.public_presentation_sources;
DROP VIEW public.public_presentation_fields;
DROP VIEW public.public_presentations;
ALTER TABLE public.content_publications DROP COLUMN presentation_variant;
ALTER TABLE public.content_drafts DROP COLUMN presentation_variant;
DROP TABLE public.content_presentations;
DROP TABLE public.content_presentation_revisions;

CREATE OR REPLACE VIEW public.public_content_images WITH (
    security_barrier = true
) AS
SELECT
    a.id,
    a.media_type,
    a.raster_bytes
FROM public.content_images AS a
WHERE EXISTS (
    SELECT 1
    FROM public.content_publication_images AS link
    INNER JOIN public.public_content_items AS p
        ON
            link.publication_id = p.publication_id
            AND a.item_id = p.item_id
            AND a.locale_scope IN ('', p.language_code)
    INNER JOIN public.content_fields AS f
        ON a.type_id = f.type_id AND a.field_id = f.field_id
    WHERE
        link.image_id = a.id
        AND p.field_metadata -> f.key ->> 'kind' = 'markdown'
        AND p.field_metadata -> f.key ->> 'scope' = CASE
            WHEN a.locale_scope = '' THEN 'shared'
            ELSE 'localized'
        END
);


ALTER TABLE public.content_field_definitions
DROP CONSTRAINT content_field_definitions_kind_check;
ALTER TABLE public.content_field_definitions
ADD CONSTRAINT content_field_definitions_kind_check
CHECK (
    kind IN (
        'string',
        'text',
        'markdown',
        'boolean',
        'integer',
        'decimal',
        'datetime',
        'enum',
        'relation'
    )
);
