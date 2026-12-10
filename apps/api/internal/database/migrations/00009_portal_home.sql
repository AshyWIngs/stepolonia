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

CREATE VIEW public.public_home_layout WITH (security_barrier = true) AS
SELECT coalesce((
    SELECT r.home_layout - 'section_pins'
    FROM public.site_state AS s
    INNER JOIN public.site_revisions AS r ON s.published_id = r.id AND r.sealed
    WHERE s.singleton
), '{
    "intro":{"title":"title","body":"body","eyebrow":"home_eyebrow",
    "lead":"home_lead","cover":"home_cover","primary_label":"home_primary_label",
    "primary_section":"home_primary_section","secondary_label":"home_secondary_label",
    "secondary_section":"home_secondary_section"},"order_field":"home_sections_order",
    "sections":[
        {"slot":"articles","collection":"article","limit_field":"home_articles_count",
        "default_limit":3,"mode_field":"home_articles_mode",
        "pins":["home_article_1","home_article_2","home_article_3"]},
        {"slot":"events","collection":"event","limit_field":"home_events_count",
        "default_limit":3,"mode_field":"home_events_mode",
        "pins":["home_event_1","home_event_2","home_event_3"]}
    ]
}'::jsonb) AS bindings;

COMMENT ON VIEW public.public_home_layout IS
'Published homepage field and collection bindings, '
'with the installation baseline.';

REVOKE ALL ON public.public_home_layout FROM public;
GRANT SELECT ON public.public_home_layout TO sp_publisher;
GRANT SELECT ON public.public_languages, public.public_content_types,
public.public_content_items, public.public_content_feed,
public.public_content_relations TO sp_publisher;

CREATE VIEW public.public_home_intro WITH (security_barrier = true) AS
SELECT
    p.language_code,
    p.localized_values ->> (
        layout.bindings -> 'intro' ->> 'title'
    ) AS title,
    p.localized_values ->> (layout.bindings -> 'intro' ->> 'body') AS body,
    coalesce((
        SELECT
            jsonb_object_agg(
                field.slot, p.localized_values -> picked.field_key
            )
        FROM (
            VALUES
            ('eyebrow', 'string'),
            ('lead', 'string'),
            ('cover', 'markdown'),
            ('date', 'datetime'),
            ('primary_label', 'string'),
            ('primary_section', 'enum'),
            ('secondary_label', 'string'),
            ('secondary_section', 'enum')
        ) AS field (slot, kind)
        CROSS JOIN
            LATERAL (
                SELECT layout.bindings -> 'intro' ->> field.slot AS field_key
            ) AS picked
        WHERE
            p.field_metadata -> picked.field_key ->> 'kind' = field.kind
            AND jsonb_typeof(p.localized_values -> picked.field_key) = 'string'
    ), '{}'::jsonb) AS hero
FROM public.portal_home AS home
INNER JOIN public.public_content_items AS p ON home.item_id = p.item_id
CROSS JOIN public.public_home_layout AS layout
WHERE
    (
        p.field_metadata -> (layout.bindings -> 'intro' ->> 'title')
        ->> 'kind'
    ) = 'string'
    AND (
        p.field_metadata -> (layout.bindings -> 'intro' ->> 'body')
        ->> 'kind'
    ) = 'markdown'
    AND jsonb_typeof(
        p.localized_values -> (layout.bindings -> 'intro' ->> 'title')
    ) = 'string'
    AND jsonb_typeof(
        p.localized_values -> (layout.bindings -> 'intro' ->> 'body')
    ) = 'string';

COMMENT ON VIEW public.public_home_intro IS
'Homepage title and introduction from current public translations.';

REVOKE ALL ON public.portal_home, public.public_home_intro FROM public;
GRANT SELECT ON public.portal_home TO sp_publisher;

-- +goose StatementBegin
CREATE FUNCTION public.set_portal_home_selection(selected_item uuid)
RETURNS boolean
LANGUAGE plpgsql
SECURITY DEFINER
SET search_path = pg_catalog
AS $$
BEGIN
    IF selected_item IS NULL THEN
        DELETE FROM public.portal_home WHERE singleton;
        RETURN true;
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM public.public_content_items AS material
        INNER JOIN public.content_types AS collection
            ON material.type_key = collection.key
        WHERE material.item_id = selected_item
          AND collection.enabled
    ) THEN
        RETURN false;
    END IF;

    INSERT INTO public.portal_home (item_id) VALUES (selected_item)
    ON CONFLICT (singleton) DO UPDATE SET item_id = EXCLUDED.item_id;
    RETURN true;
END;
$$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION public.set_portal_home_selection(uuid) FROM public;
GRANT EXECUTE ON FUNCTION public.set_portal_home_selection(uuid)
TO sp_publisher;

CREATE VIEW public.public_home_section_order WITH (security_barrier = true) AS
WITH order_binding AS (
    SELECT
        layout.bindings ->> 'order_field' AS field_key,
        layout.bindings ->> 'section_order' AS direct_order
    FROM public.public_home_layout AS layout
)

SELECT
    enabled_language.code AS language_code,
    picked.direct_order AS section_order
FROM public.public_languages AS enabled_language
CROSS JOIN order_binding AS picked
WHERE picked.direct_order IN ('articles_first', 'events_first')
UNION ALL
SELECT
    p.language_code,
    p.localized_values ->> picked.field_key AS section_order
FROM public.portal_home AS home
INNER JOIN public.public_content_items AS p ON home.item_id = p.item_id
CROSS JOIN order_binding AS picked
WHERE
    coalesce(picked.direct_order, '') NOT IN ('articles_first', 'events_first')
    AND (p.field_metadata -> picked.field_key ->> 'kind') = 'enum'
    AND (p.field_metadata -> picked.field_key ->> 'scope') = 'localized'
    AND (p.field_metadata -> picked.field_key -> 'required') = 'false'::jsonb
    AND (p.field_metadata -> picked.field_key -> 'config' -> 'codes') IN (
        '["articles_first","events_first"]'::jsonb,
        '["events_first","articles_first"]'::jsonb
    )
    AND (p.localized_values -> picked.field_key) IN (
        '"articles_first"'::jsonb, '"events_first"'::jsonb
    );

COMMENT ON VIEW public.public_home_section_order IS
'Order from the published homepage settings, with a fallback to the '
'designated material per language until the settings choose an order.';

REVOKE ALL ON public.public_home_section_order FROM public;

CREATE VIEW public.public_home_curation WITH (security_barrier = true) AS
WITH section_fields AS (
    SELECT
        section.collection,
        section.mode_field,
        section.pins
    FROM public.public_home_layout AS layout
    CROSS JOIN LATERAL jsonb_to_recordset(layout.bindings -> 'sections')
        AS section (collection text, mode_field text, pins text[])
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
    ON section.collection = target_type.key
LEFT JOIN LATERAL (
    -- Keep the first position if a stored publication contains duplicates.
    SELECT DISTINCT ON (link.target_item_id)
        link.target_item_id,
        array_position(section.pins, link.field_key) AS card_position
    FROM public.public_content_relations AS link
    WHERE
        link.publication_id = p.publication_id
        AND link.language_code = p.language_code
        AND link.target_type_key = target_type.key
        AND link.field_key = any(section.pins)
    ORDER BY link.target_item_id, card_position
) AS selection ON true
WHERE
    cardinality(section.pins) > 0
    AND (p.localized_values -> section.mode_field) = '"manual"'::jsonb
    AND (p.field_metadata -> section.mode_field ->> 'kind') = 'enum'
    AND (p.field_metadata -> section.mode_field ->> 'scope') = 'localized'
    AND (p.field_metadata -> section.mode_field -> 'required') = 'false'::jsonb
    AND (p.field_metadata -> section.mode_field -> 'config' -> 'codes') IN (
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
            AND field.key = any(section.pins)
            AND NOT field.public_hidden
            AND definition.schema_no = p.schema_no
            AND definition.kind = 'relation'
            AND definition.scope = 'localized'
            AND definition.visibility = 'public'
            AND NOT definition.required
            AND definition.target_type_id = target_type.id
    ) = cardinality(section.pins);

COMMENT ON VIEW public.public_home_curation IS
'Visible targets and positions in manual homepage sections. A row without a '
'target preserves manual mode when no selected item is currently public.';

REVOKE ALL ON public.public_home_curation FROM public;

CREATE VIEW public.public_home_direct_pins WITH (security_barrier = true) AS
SELECT
    enabled_language.code AS language_code,
    section.collection AS target_type_key,
    visible.card_position,
    visible.item_id AS target_item_id
FROM public.site_state AS state
INNER JOIN public.site_revisions AS revision
    ON state.published_id = revision.id AND revision.sealed
CROSS JOIN
    LATERAL jsonb_to_recordset(revision.home_layout -> 'sections')
        AS section (collection text)
CROSS JOIN
    LATERAL jsonb_each(
        revision.home_layout -> 'section_pins' -> section.collection
    ) AS localized (language_code, pins)
INNER JOIN public.public_languages AS enabled_language
    ON localized.language_code = enabled_language.code
LEFT JOIN LATERAL (
    SELECT
        pinned.card_position,
        item.item_id
    FROM
        jsonb_array_elements_text(localized.pins) WITH ORDINALITY
            AS pinned (id, card_position)
    INNER JOIN public.public_content_items AS item
        ON
            pinned.id::uuid = item.item_id
            AND section.collection = item.type_key
            AND enabled_language.code = item.language_code
) AS visible ON true
WHERE state.singleton;

COMMENT ON VIEW public.public_home_direct_pins IS
'Public targets for a settings-owned pin list. An empty marker disables '
'the legacy fallback without exposing any unavailable target identity.';

REVOKE ALL ON public.public_home_direct_pins FROM public;
GRANT SELECT ON public.public_home_direct_pins TO sp_publisher;

CREATE VIEW public.public_home_section_limits WITH (security_barrier = true) AS
SELECT
    p.language_code,
    target_type.route_namespace,
    CASE
        WHEN (p.localized_values ->> section.limit_field) ~ '^([1-9]|1[0-2])$'
            THEN (p.localized_values ->> section.limit_field)::integer
    END AS card_limit
FROM public.portal_home AS home
INNER JOIN public.public_content_items AS p ON home.item_id = p.item_id
CROSS JOIN public.public_home_layout AS layout
CROSS JOIN
    LATERAL jsonb_to_recordset(layout.bindings -> 'sections')
        AS section (collection text, limit_field text)
INNER JOIN public.public_content_types AS target_type
    ON section.collection = target_type.key
WHERE
    p.field_metadata -> section.limit_field
    @> '{"kind":"integer","scope":"localized","required":false}'::jsonb;

COMMENT ON VIEW public.public_home_section_limits IS
'Published card limits for the designated homepage and content language.';
REVOKE ALL ON public.public_home_section_limits FROM public;
GRANT SELECT ON public.public_home_section_limits TO sp_publisher;

-- +goose Down
REVOKE SELECT ON public.public_languages, public.public_content_types,
public.public_content_items, public.public_content_feed,
public.public_content_relations FROM sp_publisher;
DROP VIEW public.public_home_section_limits;
DROP VIEW public.public_home_direct_pins;
DROP VIEW public.public_home_curation;
DROP VIEW public.public_home_section_order;
DROP VIEW public.public_home_intro;
DROP VIEW public.public_home_layout;
DROP FUNCTION public.set_portal_home_selection(uuid);
DROP TABLE public.portal_home;
