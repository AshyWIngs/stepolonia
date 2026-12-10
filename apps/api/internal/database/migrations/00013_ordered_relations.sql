-- +goose Up
ALTER TABLE public.content_field_definitions
DROP CONSTRAINT content_field_definitions_kind_check,
DROP CONSTRAINT content_field_definitions_target_check,
ADD CONSTRAINT content_field_definitions_kind_check CHECK (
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
        'image',
        'relations'
    )
),
ADD CONSTRAINT content_field_definitions_target_check CHECK (
    (
        kind IN ('relation', 'relations')
        AND target_type_id IS NOT null
        AND NOT required
    )
    OR (kind NOT IN ('relation', 'relations') AND target_type_id IS null)
);

ALTER TABLE public.content_draft_relations
ADD COLUMN position integer NOT NULL DEFAULT 0,
DROP CONSTRAINT content_draft_relations_pkey,
ADD CONSTRAINT content_draft_relations_pkey PRIMARY KEY (
    item_id, field_id, locale_scope, position
),
ADD CONSTRAINT content_draft_relations_position_check CHECK (
    position BETWEEN 0 AND 64
),
ADD CONSTRAINT content_draft_relations_item_key UNIQUE (
    item_id, field_id, locale_scope, target_item_id
);

COMMENT ON COLUMN public.content_draft_relations.position IS
'Zero identifies a single relation. Positive positions order the '
'selected targets within one field and language.';

ALTER TABLE public.content_publication_relations
ADD COLUMN position integer NOT NULL DEFAULT 0,
DROP CONSTRAINT content_publication_relations_pkey,
ADD CONSTRAINT content_publication_relations_pkey PRIMARY KEY (
    publication_id, field_id, locale_scope, position
),
ADD CONSTRAINT content_publication_relations_position_check CHECK (
    position BETWEEN 0 AND 64
),
ADD CONSTRAINT content_publication_relations_item_key UNIQUE (
    publication_id, field_id, locale_scope, target_item_id
);

COMMENT ON COLUMN public.content_publication_relations.position IS
'Zero identifies a single relation. Positive positions order the '
'selected targets within one field and language.';

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.guard_content_relation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $body$
DECLARE
    definition public.content_field_definitions%ROWTYPE;
BEGIN
    IF EXISTS (
        SELECT 1 FROM public.content_items i
        WHERE i.id=NEW.target_item_id AND i.discarded_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'relations cannot target a discarded item' USING ERRCODE = '23514';
    END IF;
    SELECT * INTO definition FROM public.content_field_definitions
        WHERE type_id=NEW.type_id AND schema_no=NEW.schema_no AND field_id=NEW.field_id;
    IF NOT FOUND OR definition.kind NOT IN ('relation','relations')
        OR (definition.kind='relation') IS DISTINCT FROM (NEW.position=0)
        OR definition.target_type_id IS DISTINCT FROM NEW.target_type_id
        OR (definition.scope='shared' AND NEW.locale_scope <> '')
        OR (definition.scope='localized' AND NEW.locale_scope = '') THEN
        RAISE EXCEPTION 'relation definition or scope mismatch' USING ERRCODE = '23514';
    END IF;
    IF NEW.locale_scope <> '' THEN
        IF TG_TABLE_NAME='content_draft_relations' THEN
            IF NOT EXISTS (SELECT 1 FROM public.content_draft_locales l WHERE l.item_id=NEW.item_id AND l.locale_code=NEW.locale_scope) THEN
                RAISE EXCEPTION 'localized relation needs own draft locale' USING ERRCODE = '23514';
            END IF;
        ELSE
            IF NOT EXISTS (SELECT 1 FROM public.content_publication_locales l WHERE l.publication_id=NEW.publication_id AND l.item_id=NEW.item_id AND l.locale_code=NEW.locale_scope) THEN
                RAISE EXCEPTION 'localized relation needs own publication locale' USING ERRCODE = '23514';
            END IF;
        END IF;
    END IF;
    RETURN NEW;
END;
$body$;
-- +goose StatementEnd

CREATE VIEW public.public_composition_relations WITH (
    security_barrier = true
) AS
SELECT
    visible_source.publication_id,
    visible_source.language_code,
    source_field.key AS field_key,
    visible_target.item_id AS target_item_id,
    visible_target.type_key AS target_type_key,
    visible_target.route_namespace AS target_route_namespace,
    visible_target.slug AS target_slug,
    link.position
FROM public.public_content_items AS visible_source
INNER JOIN public.content_publication_relations AS link
    ON
        visible_source.publication_id = link.publication_id
        AND (
            link.locale_scope = ''
            OR visible_source.language_code = link.locale_scope
        )
INNER JOIN public.content_field_definitions AS definition
    ON
        link.type_id = definition.type_id
        AND link.schema_no = definition.schema_no
        AND link.field_id = definition.field_id
        AND definition.visibility = 'public'
INNER JOIN
    public.content_fields AS source_field
    ON
        link.type_id = source_field.type_id
        AND link.field_id = source_field.field_id
        AND NOT source_field.public_hidden
INNER JOIN
    public.public_content_items AS visible_target
    ON
        link.target_item_id = visible_target.item_id
        AND visible_source.language_code = visible_target.language_code;

COMMENT ON VIEW public.public_composition_relations IS
'Visible publication targets in the source language, in the '
'order selected for each relation field.';
REVOKE ALL ON public.public_composition_relations FROM public;
GRANT SELECT ON public.public_composition_relations TO sp_publisher;

CREATE OR REPLACE VIEW public.public_content_relations WITH (
    security_barrier = true
) AS
SELECT
    publication_id,
    language_code,
    field_key,
    target_item_id,
    target_type_key,
    target_route_namespace,
    target_slug
FROM public.public_composition_relations
WHERE position = 0;

-- +goose Down
CREATE OR REPLACE VIEW public.public_content_relations WITH (
    security_barrier = true
) AS
SELECT
    visible_source.publication_id,
    visible_source.language_code,
    source_field.key AS field_key,
    visible_target.item_id AS target_item_id,
    visible_target.type_key AS target_type_key,
    visible_target.route_namespace AS target_route_namespace,
    visible_target.slug AS target_slug
FROM public.public_content_items AS visible_source
INNER JOIN public.content_publication_relations AS link
    ON
        visible_source.publication_id = link.publication_id
        AND (
            link.locale_scope = ''
            OR visible_source.language_code = link.locale_scope
        )
INNER JOIN public.content_field_definitions AS definition
    ON
        link.type_id = definition.type_id
        AND link.schema_no = definition.schema_no
        AND link.field_id = definition.field_id
        AND definition.visibility = 'public'
INNER JOIN
    public.content_fields AS source_field
    ON
        link.type_id = source_field.type_id
        AND link.field_id = source_field.field_id
        AND NOT source_field.public_hidden
INNER JOIN
    public.public_content_items AS visible_target
    ON
        link.target_item_id = visible_target.item_id
        AND visible_source.language_code = visible_target.language_code;

DROP VIEW public.public_composition_relations;

-- +goose StatementBegin
CREATE OR REPLACE FUNCTION public.guard_content_relation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $body$
DECLARE
    definition public.content_field_definitions%ROWTYPE;
BEGIN
    IF EXISTS (
        SELECT 1 FROM public.content_items i
        WHERE i.id=NEW.target_item_id AND i.discarded_at IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'relations cannot target a discarded item' USING ERRCODE = '23514';
    END IF;
    SELECT * INTO definition FROM public.content_field_definitions
        WHERE type_id=NEW.type_id AND schema_no=NEW.schema_no AND field_id=NEW.field_id;
    IF NOT FOUND OR definition.kind <> 'relation' OR definition.target_type_id IS DISTINCT FROM NEW.target_type_id
        OR (definition.scope='shared' AND NEW.locale_scope <> '')
        OR (definition.scope='localized' AND NEW.locale_scope = '') THEN
        RAISE EXCEPTION 'relation definition or scope mismatch' USING ERRCODE = '23514';
    END IF;
    IF NEW.locale_scope <> '' THEN
        IF TG_TABLE_NAME='content_draft_relations' THEN
            IF NOT EXISTS (SELECT 1 FROM public.content_draft_locales l WHERE l.item_id=NEW.item_id AND l.locale_code=NEW.locale_scope) THEN
                RAISE EXCEPTION 'localized relation needs own draft locale' USING ERRCODE = '23514';
            END IF;
        ELSE
            IF NOT EXISTS (SELECT 1 FROM public.content_publication_locales l WHERE l.publication_id=NEW.publication_id AND l.item_id=NEW.item_id AND l.locale_code=NEW.locale_scope) THEN
                RAISE EXCEPTION 'localized relation needs own publication locale' USING ERRCODE = '23514';
            END IF;
        END IF;
    END IF;
    RETURN NEW;
END;
$body$;
-- +goose StatementEnd

ALTER TABLE public.content_field_definitions
DROP CONSTRAINT content_field_definitions_kind_check,
DROP CONSTRAINT content_field_definitions_target_check,
ADD CONSTRAINT content_field_definitions_kind_check CHECK (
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
),
ADD CONSTRAINT content_field_definitions_target_check CHECK (
    (kind = 'relation' AND target_type_id IS NOT null AND NOT required)
    OR (kind <> 'relation' AND target_type_id IS null)
);

ALTER TABLE public.content_publication_relations
DROP CONSTRAINT content_publication_relations_item_key,
DROP CONSTRAINT content_publication_relations_pkey,
DROP COLUMN position,
ADD CONSTRAINT content_publication_relations_pkey PRIMARY KEY (
    publication_id, field_id, locale_scope
);

ALTER TABLE public.content_draft_relations
DROP CONSTRAINT content_draft_relations_item_key,
DROP CONSTRAINT content_draft_relations_pkey,
DROP COLUMN position,
ADD CONSTRAINT content_draft_relations_pkey PRIMARY KEY (
    item_id, field_id, locale_scope
);
