-- +goose Up
CREATE VIEW public.public_content_feed WITH (security_barrier = true) AS
SELECT
    sealed_item.item_id,
    item_type.key AS type_key,
    metadata.publication_id,
    metadata.language_code,
    metadata.public_author_enabled,
    metadata.author_login,
    metadata.profile_id,
    metadata.public_publisher_name,
    metadata.published_at,
    metadata.author_label,
    metadata.date_label
FROM public.public_content_publication_metadata AS metadata
INNER JOIN public.content_publications AS sealed_item
    ON metadata.publication_id = sealed_item.id
INNER JOIN public.content_types AS item_type
    ON sealed_item.type_id = item_type.id;

COMMENT ON VIEW public.public_content_feed IS
'Visible publication keys and metadata for paging before reading field values.';

REVOKE ALL ON public.public_content_feed FROM public;

CREATE INDEX content_items_author_idx ON public.content_items (author_id)
WHERE author_id IS NOT null;

-- +goose Down
DROP INDEX public.content_items_author_idx;
DROP VIEW public.public_content_feed;
