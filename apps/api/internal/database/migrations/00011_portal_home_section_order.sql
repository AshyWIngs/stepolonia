-- +goose Up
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

-- +goose Down
DROP VIEW public.public_home_section_order;
