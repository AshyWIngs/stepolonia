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

-- +goose Down
DROP VIEW public.public_home_intro;
DROP TABLE public.portal_home;
