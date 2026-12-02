-- +goose Up
-- <embedded UI catalog update>

-- Translations share public URLs and item identifiers. If an imported snapshot
-- contains incompatible choices, every translation withholds the account.
CREATE OR REPLACE VIEW public.public_content_publication_metadata
WITH (security_barrier = true) AS
SELECT
    item.publication_id,
    item.language_code,
    t.public_author_enabled,
    author.login_key AS author_login,
    author.profile_id,
    CASE
        WHEN t.public_author_enabled AND material.author_id IS null
            THEN translation.public_publisher_name
    END AS public_publisher_name,
    CASE
        WHEN t.public_date_enabled
            THEN coalesce(translation.published_at, item.published_at)
    END AS published_at,
    CASE
        WHEN t.public_author_enabled
            THEN t.public_author_labels ->> item.language_code
    END AS author_label,
    CASE
        WHEN t.public_date_enabled
            THEN t.public_date_labels ->> item.language_code
    END AS date_label
FROM public.public_content_items AS item
INNER JOIN public.content_types AS t ON item.type_key = t.key
INNER JOIN public.content_items AS material ON item.item_id = material.id
INNER JOIN public.content_publication_locales AS translation
    ON
        item.publication_id = translation.publication_id
        AND item.language_code = translation.locale_code
LEFT JOIN public.users AS author
    ON
        t.public_author_enabled AND translation.show_author
        AND material.author_id = author.id
        AND NOT EXISTS (
            SELECT 1 FROM public.content_publication_locales AS sibling
            WHERE
                sibling.publication_id = item.publication_id
                AND NOT sibling.show_author
        );

-- +goose Down
CREATE OR REPLACE VIEW public.public_content_publication_metadata
WITH (security_barrier = true) AS
SELECT
    item.publication_id,
    item.language_code,
    t.public_author_enabled,
    author.login_key AS author_login,
    author.profile_id,
    CASE
        WHEN t.public_author_enabled AND material.author_id IS null
            THEN translation.public_publisher_name
    END AS public_publisher_name,
    CASE
        WHEN t.public_date_enabled
            THEN coalesce(translation.published_at, item.published_at)
    END AS published_at,
    CASE
        WHEN t.public_author_enabled
            THEN t.public_author_labels ->> item.language_code
    END AS author_label,
    CASE
        WHEN t.public_date_enabled
            THEN t.public_date_labels ->> item.language_code
    END AS date_label
FROM public.public_content_items AS item
INNER JOIN public.content_types AS t ON item.type_key = t.key
INNER JOIN public.content_items AS material ON item.item_id = material.id
INNER JOIN public.content_publication_locales AS translation
    ON
        item.publication_id = translation.publication_id
        AND item.language_code = translation.locale_code
LEFT JOIN public.users AS author
    ON
        t.public_author_enabled AND translation.show_author
        AND material.author_id = author.id;

DELETE FROM public.initial_ui_messages
WHERE message_key = 'admin.translation_anonymity_conflict';

DELETE FROM public.ui_message_keys
WHERE message_key = 'admin.translation_anonymity_conflict';
