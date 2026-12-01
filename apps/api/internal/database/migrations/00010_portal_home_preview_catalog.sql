-- +goose Up
-- +goose StatementBegin
DO $$
DECLARE
    catalog CONSTANT text := $catalog$
<embedded UI catalog>
$catalog$;
    additions jsonb := '{}'::jsonb;
    fields text[];
    previous_publication uuid;
    current_draft uuid;
    next_publication uuid;
BEGIN
    FOR fields IN
        SELECT pg_catalog.string_to_array(block, E'\n')
        FROM pg_catalog.string_to_table(pg_catalog.btrim(catalog, E'\n'), E'\n\n') AS blocks (block)
    LOOP
        IF pg_catalog.cardinality(fields) <> 5 OR additions ? fields[1] THEN
            RAISE EXCEPTION 'invalid homepage preview UI message %', fields[1];
        END IF;
        additions := additions || pg_catalog.jsonb_build_object(fields[1], pg_catalog.jsonb_build_object(
            'en', fields[2], 'pl', fields[3], 'ru', fields[4], 'kk', fields[5]
        ));
    END LOOP;
    IF NOT FOUND THEN
        RAISE EXCEPTION 'homepage preview UI catalog is empty';
    END IF;

    -- Match the lock order of administrative writes and language changes.
    PERFORM pg_catalog.pg_advisory_xact_lock(1398031696, 1);
    SELECT published_id, draft_id INTO STRICT previous_publication, current_draft
    FROM public.site_state WHERE singleton FOR UPDATE;

    IF previous_publication IS NOT NULL AND EXISTS (
        (SELECT message_key, placeholders FROM public.site_revision_keys WHERE revision_id = previous_publication
         EXCEPT SELECT message_key, placeholders FROM public.ui_message_keys)
        UNION ALL
        (SELECT message_key, placeholders FROM public.ui_message_keys
         EXCEPT SELECT message_key, placeholders FROM public.site_revision_keys WHERE revision_id = previous_publication)
    ) THEN
        RAISE EXCEPTION 'the published UI catalog differs from the key registry; publish a complete catalog with the previous application before upgrading';
    END IF;

    IF EXISTS (
        SELECT 1 FROM public.site_revision_languages
        WHERE revision_id = current_draft AND catalog_revision_id IS NOT NULL
    ) THEN
        RAISE EXCEPTION 'the site settings draft unexpectedly reuses published catalogs';
    END IF;

    INSERT INTO public.ui_message_keys (message_key, placeholders)
    SELECT message_key, public.ui_placeholders(translations ->> 'en')
    FROM pg_catalog.jsonb_each(additions) AS entry (message_key, translations);

    INSERT INTO public.initial_ui_messages (language_code, message_key, message_value)
    SELECT language_code, message_key, message_value
    FROM pg_catalog.jsonb_each(additions) AS entry (message_key, translations)
    CROSS JOIN LATERAL pg_catalog.jsonb_each_text(entry.translations) AS translation (language_code, message_value);

    IF EXISTS (
        SELECT 1 FROM public.initial_ui_messages AS message
        JOIN public.ui_message_keys AS key USING (message_key)
        WHERE additions ? message.message_key
          AND (public.ui_placeholders(message.message_value) <> key.placeholders
               OR pg_catalog.regexp_replace(message.message_value, '\{[a-z][a-z0-9_]*\}', '', 'g') ~ '[{}]')
    ) THEN
        RAISE EXCEPTION 'homepage preview UI messages have invalid placeholders';
    END IF;

    IF previous_publication IS NOT NULL THEN
        -- CSV imports can update directory metadata independently of publication.
        PERFORM public.lock_languages(ARRAY(
            SELECT language_code FROM public.site_revision_languages WHERE revision_id = previous_publication
            UNION SELECT default_language FROM public.site_revisions WHERE id = previous_publication
            UNION SELECT fallback_language FROM public.site_revisions WHERE id = previous_publication
        ));

        next_publication := pg_catalog.gen_random_uuid();
        INSERT INTO public.site_revisions (
            id, title, description, default_language, fallback_language, tagline, notice, accent
        )
        SELECT next_publication, title, description, default_language, fallback_language, tagline, notice, accent
        FROM public.site_revisions WHERE id = previous_publication;

        INSERT INTO public.site_revision_keys (revision_id, message_key, placeholders)
        SELECT next_publication, message_key, placeholders FROM public.ui_message_keys;

        INSERT INTO public.site_revision_languages (revision_id, language_code, name, native_name, direction)
        SELECT next_publication, lang.code, lang.name, lang.native_name, lang.direction
        FROM public.site_revision_languages AS published
        JOIN public.languages AS lang ON lang.code = published.language_code
        WHERE published.revision_id = previous_publication;

        -- Scoped settings edits can reuse a sealed catalog. A revision with new
        -- keys must own its full catalogs, including the inherited texts.
        INSERT INTO public.site_revision_messages (revision_id, language_code, message_key, message_value)
        SELECT next_publication, message.language_code, message.message_key, message.message_value
        FROM public.site_revision_languages AS lang
        JOIN public.site_revision_messages AS message
          ON message.revision_id = coalesce(lang.catalog_revision_id, lang.revision_id)
         AND message.language_code = lang.language_code
        WHERE lang.revision_id = previous_publication;

        INSERT INTO public.site_revision_language_flags (revision_id, language_code, svg)
        SELECT next_publication, language_code, svg
        FROM public.site_revision_language_flags WHERE revision_id = previous_publication;

        INSERT INTO public.site_revision_slug_rules (revision_id, language_code, source_character, replacement)
        SELECT next_publication, language_code, source_character, replacement
        FROM public.site_revision_slug_rules WHERE revision_id = previous_publication;
    END IF;

    INSERT INTO public.site_revision_keys (revision_id, message_key, placeholders)
    SELECT current_draft, key.message_key, key.placeholders
    FROM public.ui_message_keys AS key
    WHERE current_draft IS NOT NULL AND additions ? key.message_key
      AND NOT EXISTS (
          SELECT 1 FROM public.site_revision_keys AS existing
          WHERE existing.revision_id = current_draft AND existing.message_key = key.message_key
      );

    -- Only the new messages may use another language. Prefer the configured
    -- UI fallback, then the content default and finally English.
    INSERT INTO public.site_revision_messages (revision_id, language_code, message_key, message_value)
    SELECT lang.revision_id, lang.language_code, entry.message_key,
           coalesce(entry.translations ->> lang.language_code,
                    entry.translations ->> revision.fallback_language,
                    entry.translations ->> revision.default_language,
                    entry.translations ->> 'en')
    FROM public.site_revision_languages AS lang
    JOIN public.site_revisions AS revision ON revision.id = lang.revision_id
    CROSS JOIN pg_catalog.jsonb_each(additions) AS entry (message_key, translations)
    WHERE lang.revision_id IN (next_publication, current_draft)
      AND NOT EXISTS (
          SELECT 1 FROM public.site_revision_messages AS existing
          WHERE existing.revision_id = lang.revision_id AND existing.language_code = lang.language_code
            AND existing.message_key = entry.message_key
      );

    IF next_publication IS NOT NULL THEN
        UPDATE public.site_revisions SET sealed = true WHERE id = next_publication;
    END IF;
    IF next_publication IS NOT NULL OR current_draft IS NOT NULL THEN
        UPDATE public.site_state SET published_id = next_publication, version = version + 1 WHERE singleton;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
-- Guarded Down runs to version zero. Snapshots, including their keys and texts,
-- are removed with the site settings tables in 00002.
DELETE FROM public.initial_ui_messages
WHERE message_key IN (
    'admin.home_intro', 'admin.home_preview', 'admin.home_preview_save',
    'admin.home_preview_incomplete', 'admin.home_open_published'
);

DELETE FROM public.ui_message_keys
WHERE message_key IN (
    'admin.home_intro', 'admin.home_preview', 'admin.home_preview_save',
    'admin.home_preview_incomplete', 'admin.home_open_published'
);
