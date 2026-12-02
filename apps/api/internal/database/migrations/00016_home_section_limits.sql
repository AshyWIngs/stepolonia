-- +goose Up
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
