-- +goose Up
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

-- +goose Down
DROP VIEW public.public_home_curation;
