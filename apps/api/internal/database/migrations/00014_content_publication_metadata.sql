-- +goose Up
-- <embedded UI catalog update>

ALTER TABLE public.content_publication_locales
ADD COLUMN published_at timestamptz,
ADD COLUMN publisher_id uuid
CONSTRAINT content_publication_locales_publisher_id_fkey
REFERENCES public.users (id) ON DELETE RESTRICT,
ADD COLUMN public_publisher_name text,
ADD CONSTRAINT content_publication_locales_public_publisher_name_check CHECK (
    public_publisher_name IS null
    OR (
        publisher_id IS NOT null
        AND length(public_publisher_name) BETWEEN 1 AND 120
        AND public_publisher_name = btrim(public_publisher_name)
        AND public_publisher_name !~ '[[:cntrl:]]'
    )
);

CREATE INDEX content_publication_locales_publisher_idx
ON public.content_publication_locales (publisher_id)
WHERE publisher_id IS NOT null;

COMMENT ON COLUMN public.content_publication_locales.published_at IS
'Last publication time of this translation. NULL for older snapshots.';

COMMENT ON COLUMN public.content_publication_locales.publisher_id IS
'Private account that published this translation.';

COMMENT ON COLUMN public.content_publication_locales.public_publisher_name IS
'Public credit supplied when this translation was published.';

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

-- +goose Down
DROP VIEW public.public_content_publication_metadata;

ALTER TABLE public.content_publication_locales
DROP COLUMN public_publisher_name,
DROP COLUMN publisher_id,
DROP COLUMN published_at;

DELETE FROM public.initial_ui_messages
WHERE message_key IN (
    'published_label', 'event_date', 'publication_sort', 'publication_newest',
    'publication_oldest', 'publication_from', 'publication_before',
    'publication_filter', 'publication_reset', 'publication_empty',
    'publication_invalid', 'admin.public_publisher_name',
    'admin.publisher_unknown', 'admin.home_section_drag'
);

DELETE FROM public.ui_message_keys
WHERE message_key IN (
    'published_label', 'event_date', 'publication_sort', 'publication_newest',
    'publication_oldest', 'publication_from', 'publication_before',
    'publication_filter', 'publication_reset', 'publication_empty',
    'publication_invalid', 'admin.public_publisher_name',
    'admin.publisher_unknown', 'admin.home_section_drag'
);
