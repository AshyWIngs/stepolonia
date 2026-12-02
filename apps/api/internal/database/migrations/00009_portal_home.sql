-- +goose Up
CREATE TABLE public.portal_home (
    singleton boolean CONSTRAINT portal_home_pkey PRIMARY KEY DEFAULT true,
    item_id uuid NOT NULL,
    CONSTRAINT portal_home_singleton_check CHECK (singleton),
    CONSTRAINT portal_home_item_fkey FOREIGN KEY (
        item_id
    ) REFERENCES public.content_items (id) ON DELETE RESTRICT
);

COMMENT ON TABLE public.portal_home IS
'The homepage material, fixed by item identity '
'across translation and slug edits.';

CREATE VIEW public.public_home_intro WITH (security_barrier = true) AS
SELECT
    p.language_code,
    p.localized_values ->> 'title' AS title,
    p.localized_values ->> 'body' AS body
FROM public.portal_home AS home
INNER JOIN public.public_content_items AS p ON home.item_id = p.item_id
WHERE
    p.type_key = 'portal_home'
    AND (p.field_metadata -> 'title' ->> 'kind') = 'string'
    AND (p.field_metadata -> 'body' ->> 'kind') = 'markdown'
    AND jsonb_typeof(p.localized_values -> 'title') = 'string'
    AND jsonb_typeof(p.localized_values -> 'body') = 'string';

COMMENT ON VIEW public.public_home_intro IS
'Homepage title and introduction from current public translations.';

REVOKE ALL ON public.portal_home, public.public_home_intro FROM public;
GRANT SELECT ON public.portal_home TO sp_publisher;

CREATE VIEW public.public_home_section_order WITH (security_barrier = true) AS
SELECT
    p.language_code,
    p.localized_values ->> 'home_sections_order' AS section_order
FROM public.portal_home AS home
INNER JOIN public.public_content_items AS p ON home.item_id = p.item_id
WHERE
    p.type_key = 'portal_home'
    AND (p.field_metadata -> 'home_sections_order' ->> 'kind') = 'enum'
    AND (p.field_metadata -> 'home_sections_order' ->> 'scope') = 'localized'
    AND (
        p.field_metadata -> 'home_sections_order' -> 'required'
    ) = 'false'::jsonb
    AND (p.field_metadata -> 'home_sections_order' -> 'config' -> 'codes') IN (
        '["articles_first","events_first"]'::jsonb,
        '["events_first","articles_first"]'::jsonb
    )
    AND (p.localized_values -> 'home_sections_order') IN (
        '"articles_first"'::jsonb, '"events_first"'::jsonb
    );

COMMENT ON VIEW public.public_home_section_order IS
'Explicit section order from the designated homepage material per published '
'language. Missing or invalid choices produce no row.';

REVOKE ALL ON public.public_home_section_order FROM public;

CREATE VIEW public.public_home_curation WITH (security_barrier = true) AS
WITH section_fields (type_key, mode_key, slot_keys) AS (
    VALUES
    (
        'article',
        'home_articles_mode',
        ARRAY['home_article_1', 'home_article_2', 'home_article_3']
    ),
    (
        'event',
        'home_events_mode',
        ARRAY['home_event_1', 'home_event_2', 'home_event_3']
    )
)

SELECT
    p.language_code,
    target_type.key AS target_type_key,
    selection.card_position,
    selection.target_item_id
FROM public.portal_home AS home
INNER JOIN public.public_content_items AS p ON home.item_id = p.item_id
INNER JOIN public.content_types AS source_type ON p.type_key = source_type.key
CROSS JOIN section_fields AS section
INNER JOIN
    public.content_types AS target_type
    ON section.type_key = target_type.key
LEFT JOIN LATERAL (
    -- Keep the first position if a stored publication contains duplicates.
    SELECT DISTINCT ON (link.target_item_id)
        link.target_item_id,
        array_position(section.slot_keys, link.field_key) AS card_position
    FROM public.public_content_relations AS link
    WHERE
        link.publication_id = p.publication_id
        AND link.language_code = p.language_code
        AND link.target_type_key = target_type.key
        AND link.field_key = any(section.slot_keys)
    ORDER BY link.target_item_id, card_position
) AS selection ON true
WHERE
    p.type_key = 'portal_home'
    AND (p.localized_values -> section.mode_key) = '"manual"'::jsonb
    AND (p.field_metadata -> section.mode_key ->> 'kind') = 'enum'
    AND (p.field_metadata -> section.mode_key ->> 'scope') = 'localized'
    AND (p.field_metadata -> section.mode_key -> 'required') = 'false'::jsonb
    AND (p.field_metadata -> section.mode_key -> 'config' -> 'codes') IN (
        '["latest","manual"]'::jsonb, '["manual","latest"]'::jsonb
    )
    AND (
        SELECT count(*)
        FROM public.content_fields AS field
        INNER JOIN public.content_field_definitions AS definition
            ON
                field.type_id = definition.type_id
                AND field.field_id = definition.field_id
        WHERE
            field.type_id = source_type.id
            AND field.key = any(section.slot_keys)
            AND definition.schema_no = p.schema_no
            AND definition.kind = 'relation'
            AND definition.scope = 'localized'
            AND definition.visibility = 'public'
            AND NOT definition.required
            AND definition.target_type_id = target_type.id
    ) = cardinality(section.slot_keys);

COMMENT ON VIEW public.public_home_curation IS
'Visible targets and positions in manual homepage sections. A row without a '
'target preserves manual mode when no selected item is currently public.';

REVOKE ALL ON public.public_home_curation FROM public;

CREATE VIEW public.public_home_section_limits WITH (security_barrier = true) AS
SELECT
    p.language_code,
    section.route_namespace,
    CASE
        WHEN (p.localized_values ->> section.field_key) ~ '^([1-9]|1[0-2])$'
            THEN (p.localized_values ->> section.field_key)::integer
    END AS card_limit
FROM public.portal_home AS home
INNER JOIN public.public_content_items AS p ON home.item_id = p.item_id
CROSS JOIN (
    VALUES ('articles', 'home_articles_count'), ('events', 'home_events_count')
) AS section (route_namespace, field_key)
WHERE
    p.type_key = 'portal_home'
    AND p.field_metadata -> section.field_key @> '{
        "kind":"integer","scope":"localized","required":false,
        "config":{"min":"1","max":"12"}
    }'::jsonb;

COMMENT ON VIEW public.public_home_section_limits IS
'Published card limits for the designated homepage and content language.';
REVOKE ALL ON public.public_home_section_limits FROM public;

-- +goose Down
DROP VIEW public.public_home_section_limits;
DROP VIEW public.public_home_curation;
DROP VIEW public.public_home_section_order;
DROP VIEW public.public_home_intro;
DROP TABLE public.portal_home;
