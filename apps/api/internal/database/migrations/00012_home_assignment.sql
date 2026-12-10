-- +goose Up
ALTER TABLE public.portal_home
ALTER COLUMN item_id DROP NOT NULL,
ADD COLUMN version bigint NOT NULL DEFAULT 1
CONSTRAINT portal_home_version_check CHECK (version > 0);

COMMENT ON COLUMN public.portal_home.item_id IS
'Clearing the assignment retains its version for concurrent editors.';
COMMENT ON COLUMN public.portal_home.version IS
'Optimistic version of the installation homepage assignment.';

REVOKE EXECUTE ON FUNCTION public.set_portal_home_selection(uuid)
FROM sp_publisher;

-- +goose StatementBegin
CREATE FUNCTION public.change_portal_home(
    material uuid, assigned boolean, expected_version bigint
) RETURNS bigint
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    current_item uuid;
    current_version bigint;
BEGIN
    IF NOT (
        pg_catalog.pg_has_role(session_user, 'sp_publisher', 'USAGE')
        AND pg_catalog.pg_has_role(session_user, 'sp_security', 'USAGE')
    ) THEN
        RAISE EXCEPTION 'homepage assignment requires a draft editor login' USING ERRCODE = '42501';
    END IF;
    PERFORM pg_catalog.pg_advisory_xact_lock(1398031696, 1);
    SELECT h.item_id,h.version INTO current_item,current_version FROM public.portal_home h WHERE h.singleton;
    IF COALESCE(current_version,1) IS DISTINCT FROM expected_version THEN RETURN -1; END IF;
    IF assigned THEN
        IF NOT EXISTS (
            SELECT 1 FROM public.public_content_items p
            JOIN public.content_types t ON t.key=p.type_key AND t.enabled
            WHERE p.item_id=material
        ) THEN RETURN 0; END IF;
        IF current_item=material THEN RETURN expected_version; END IF;
    ELSIF material IS DISTINCT FROM current_item OR material IS NULL THEN
        RETURN -1;
    END IF;
    INSERT INTO public.portal_home(item_id,version)
    VALUES (CASE WHEN assigned THEN material END, expected_version+1)
    ON CONFLICT (singleton) DO UPDATE SET item_id=EXCLUDED.item_id,version=EXCLUDED.version;
    RETURN expected_version+1;
END;
$$;
-- +goose StatementEnd

COMMENT ON FUNCTION public.change_portal_home(uuid, boolean, bigint) IS
'Changes the homepage assignment at its expected version. Zero denotes an '
'ineligible publication and -1 denotes a stale assignment.';
REVOKE ALL ON FUNCTION public.change_portal_home(uuid, boolean, bigint)
FROM public;
GRANT EXECUTE ON FUNCTION public.change_portal_home(uuid, boolean, bigint)
TO sp_publisher;

CREATE VIEW public.public_home_material WITH (security_barrier = true) AS
SELECT
    p.language_code,
    p.type_key,
    p.route_namespace,
    p.slug
FROM public.portal_home AS h
INNER JOIN public.public_content_items AS p ON h.item_id = p.item_id;

COMMENT ON VIEW public.public_home_material IS
'Canonical material route for each available translation of the assigned home.';
REVOKE ALL ON public.public_home_material FROM public;
GRANT SELECT ON public.public_home_material TO sp_publisher;

-- Import installation-owned composition and retain historic settings.
-- Any conflict rolls this migration back before its readers can be switched.
-- +goose StatementBegin
CREATE FUNCTION pg_temp.home_sections(
    config jsonb, fields jsonb, articles_first boolean
) RETURNS jsonb
LANGUAGE plpgsql SET search_path = pg_catalog AS $$
DECLARE
    nodes jsonb := '[]';
    feeds jsonb := '[]';
    role text;
    binding text;
    label_id text;
    target_id text;
    source record;
    pins jsonb;
BEGIN
    FOREACH role IN ARRAY ARRAY['eyebrow','title','date','lead','body'] LOOP
        binding := fields->>(config->'intro'->>role);
        IF binding IS NOT NULL THEN
            nodes := nodes || jsonb_strip_nulls(jsonb_build_object('id',role,'kind',
                CASE role WHEN 'title' THEN 'heading' ELSE 'field' END,
                'field_id',binding,
                'tone',CASE role WHEN 'eyebrow' THEN 'eyebrow' WHEN 'lead' THEN 'lead' WHEN 'body' THEN 'prose' END,
                'format',CASE role WHEN 'date' THEN 'date' END,
                'omit_if_field_id',CASE role WHEN 'body' THEN fields->(config->'intro'->>'lead') END));
        END IF;
    END LOOP;
    FOREACH role IN ARRAY ARRAY['primary','secondary'] LOOP
        label_id := fields->>(config->'intro'->>(role||'_label'));
        target_id := fields->>(config->'intro'->>(role||'_section'));
        IF label_id IS NOT NULL AND target_id IS NOT NULL THEN
            nodes := nodes || jsonb_build_object('id',role,'kind','link',
                'label_field_id',label_id,'destination_field_id',target_id,'tone',role);
        END IF;
    END LOOP;
    binding := fields->>(config->'intro'->>'cover');
    IF binding IS NOT NULL THEN
        nodes := nodes || jsonb_build_object('id','cover','kind','image','field_id',binding);
    END IF;
    FOR source IN SELECT section.*,t.id,t.route_namespace,t.display_name,t.display_names FROM jsonb_to_recordset(config->'sections')
        AS section(slot text, collection text, default_limit int, mode_field text, limit_field text,pins jsonb)
        JOIN public.content_types t ON t.key=section.collection
        ORDER BY (section.slot=CASE WHEN articles_first THEN 'articles' ELSE 'events' END) DESC
    LOOP
        SELECT jsonb_agg(fields->p.key ORDER BY p.position) INTO pins
        FROM jsonb_array_elements_text(source.pins) WITH ORDINALITY AS p(key,position)
        WHERE fields ? p.key;
        feeds := feeds || jsonb_strip_nulls(jsonb_build_object('id',source.slot,'kind','feed',
            'source_type_id',source.id,'card_style',CASE source.slot WHEN 'articles' THEN 'grid' ELSE 'compact' END,
            'captions',(SELECT jsonb_object_agg(l.language_code,
                CASE WHEN source.route_namespace IN ('articles','events') THEN m.message_value
                ELSE coalesce(nullif(source.display_names->>l.language_code,''),nullif(source.display_name,''),source.collection) END)
                FROM public.public_ui_languages l LEFT JOIN public.public_ui_messages m
                ON m.language_code=l.language_code AND m.message_key=source.route_namespace),
            'limit',source.default_limit,'order','newest',
            'limit_field_id',fields->source.limit_field,'mode_field_id',fields->source.mode_field,'pin_field_ids',pins));
    END LOOP;
    RETURN jsonb_build_array(
       jsonb_build_object('id','introduction','layout','feature','blocks',nodes),
       jsonb_build_object('id','collections','layout','flow','blocks',feeds));
END;
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    target record;
    fields jsonb;
    config jsonb;
    draft_config jsonb;
    standard jsonb;
    standard_draft jsonb;
    sections jsonb;
    draft_sections jsonb;
    scope record;
    variant_name text;
BEGIN
    SELECT h.item_id,i.type_id,coalesce(i.published_id,(
        SELECT p.id FROM public.content_publications p WHERE p.item_id=i.id AND p.sealed
        ORDER BY p.revision_no DESC LIMIT 1)) AS publication_id
    INTO target FROM public.portal_home h JOIN public.content_items i ON h.item_id=i.id;
    IF NOT FOUND THEN
        RETURN;
    END IF;
    SELECT coalesce(p.home_layout,layout.bindings),coalesce(d.home_layout,p.home_layout,layout.bindings)
    INTO config,draft_config FROM public.public_home_layout layout
    LEFT JOIN public.site_state s ON s.singleton
    LEFT JOIN public.site_revisions p ON p.id=s.published_id
    LEFT JOIN public.site_revisions d ON d.id=s.draft_id;
    -- Direct selection lists remain in the source revision until ordered relation
    -- fields and material snapshots receive them in the subsequent migration.
    SELECT coalesce(jsonb_object_agg(f.key,f.field_id),'{}') INTO fields
    FROM public.content_fields f WHERE f.type_id=target.type_id AND NOT f.public_hidden
    AND EXISTS (SELECT 1 FROM public.content_field_definitions d WHERE d.type_id=f.type_id
        AND d.field_id=f.field_id AND d.visibility='public');
    SELECT coalesce(nullif(i.localized_values->>'title',''),'Homepage') INTO variant_name
    FROM public.public_content_items i JOIN public.site_state s ON s.singleton
    JOIN public.site_revisions r ON r.id=s.published_id
    WHERE i.item_id=target.item_id ORDER BY (i.language_code=r.default_language) DESC,i.language_code LIMIT 1;
    variant_name := left(coalesce(variant_name,'Homepage'),120);
    standard := pg_temp.home_sections(config,fields,config->>'section_order'='articles_first');
    standard_draft := pg_temp.home_sections(draft_config,fields,draft_config->>'section_order'='articles_first');
    FOR scope IN
        WITH languages AS (
            SELECT l.locale_code FROM public.content_publication_locales l WHERE l.publication_id=target.publication_id
            UNION SELECT l.locale_code FROM public.content_draft_locales l WHERE l.item_id=target.item_id
            UNION SELECT ''
        )
        SELECT s.locale_code,p.scalar_values AS publication_values,d.scalar_values AS draft_values
        FROM languages s LEFT JOIN public.content_publication_locales p
          ON p.publication_id=target.publication_id AND p.locale_code=s.locale_code
        LEFT JOIN public.content_draft_locales d ON d.item_id=target.item_id AND d.locale_code=s.locale_code
    LOOP
        sections := pg_temp.home_sections(config,fields,coalesce(config->>'section_order',
            scope.publication_values->>(config->>'order_field'),'events_first')='articles_first');
        draft_sections := pg_temp.home_sections(draft_config,fields,coalesce(draft_config->>'section_order',
            scope.draft_values->>(draft_config->>'order_field'),'events_first')='articles_first');
        IF scope.locale_code<>'' AND sections=standard AND draft_sections=standard_draft THEN CONTINUE; END IF;
        INSERT INTO public.content_presentation_revisions(type_id,view_kind,variant,language_scope,version,sections,revision_action)
        VALUES (target.type_id,'detail',variant_name,scope.locale_code,1,sections,'published');
        IF sections<>draft_sections THEN
            INSERT INTO public.content_presentation_revisions(type_id,view_kind,variant,language_scope,version,sections,revision_action)
            VALUES (target.type_id,'detail',variant_name,scope.locale_code,2,draft_sections,'draft');
        END IF;
        INSERT INTO public.content_presentations(type_id,view_kind,variant,language_scope,version,published_version)
        VALUES (target.type_id,'detail',variant_name,scope.locale_code,CASE WHEN sections=draft_sections THEN 1 ELSE 2 END,1);
    END LOOP;
    UPDATE public.content_drafts SET presentation_variant=variant_name WHERE item_id=target.item_id;
    IF target.publication_id IS NOT NULL THEN
        -- Initialize only the newly introduced shared metadata. Existing sealed values,
        -- publication identity, revision, routes, relations and timestamps stay intact.
        ALTER TABLE public.content_publications DISABLE TRIGGER content_publications_guard;
        UPDATE public.content_publications SET presentation_variant=variant_name WHERE id=target.publication_id;
        SET CONSTRAINTS content_publications_require_seal IMMEDIATE;
        ALTER TABLE public.content_publications ENABLE TRIGGER content_publications_guard;
    END IF;
END;
$$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.home_sections(jsonb, jsonb, boolean);

-- Upgrade installations with existing catalog revisions. The old snapshots
-- remain available, and the settings draft keeps its unpublished values.
-- +goose StatementBegin
DO $$
DECLARE
    catalog CONSTANT text := $catalog$
<embedded UI catalog>
$catalog$;
    previous uuid;
    next_revision uuid;
    state public.site_state%ROWTYPE;
    published uuid;
    draft uuid;
BEGIN
    CREATE TEMP TABLE home_catalog_delta (
        language_code text, message_key text, previous_value text, message_value text,
        PRIMARY KEY (language_code,message_key)
    ) ON COMMIT DROP;
    INSERT INTO home_catalog_delta
    SELECT tr.language_code,e.v[1],old.message_value,tr.message_value
    FROM (SELECT string_to_array(block,E'\n') AS v
        FROM string_to_table(btrim(catalog,E'\n'),E'\n\n') AS blocks(block)) e
    CROSS JOIN LATERAL (VALUES ('en',e.v[2]),('pl',e.v[3]),('ru',e.v[4]),('kk',e.v[5])) tr(language_code,message_value)
    LEFT JOIN public.initial_ui_messages old ON old.language_code=tr.language_code AND old.message_key=e.v[1]
    WHERE old.message_value IS DISTINCT FROM tr.message_value;
    IF NOT FOUND THEN RETURN; END IF;
    INSERT INTO public.ui_message_keys(message_key,placeholders)
    SELECT message_key,public.ui_placeholders(message_value) FROM home_catalog_delta WHERE language_code='en'
    ON CONFLICT DO NOTHING;
    INSERT INTO public.initial_ui_messages(language_code,message_key,message_value)
    SELECT language_code,message_key,message_value FROM home_catalog_delta
    ON CONFLICT (language_code,message_key) DO UPDATE SET message_value=EXCLUDED.message_value;

    SELECT * INTO STRICT state FROM public.site_state WHERE singleton FOR UPDATE;
    FOREACH previous IN ARRAY ARRAY[state.published_id,state.draft_id] LOOP
        IF previous IS NULL THEN CONTINUE; END IF;
        next_revision := gen_random_uuid();
        INSERT INTO public.site_revisions(id,title,description,default_language,fallback_language,tagline,notice,accent,theme_snapshot,home_layout)
        SELECT next_revision,title,description,default_language,fallback_language,tagline,notice,accent,theme_snapshot,home_layout
        FROM public.site_revisions WHERE id=previous;
        INSERT INTO public.site_revision_keys SELECT next_revision,message_key,placeholders FROM public.ui_message_keys;
        INSERT INTO public.site_revision_languages(revision_id,language_code,name,native_name,direction)
        SELECT next_revision,language_code,name,native_name,direction FROM public.site_revision_languages WHERE revision_id=previous;
        INSERT INTO public.site_revision_messages(revision_id,language_code,message_key,message_value)
        SELECT next_revision,m.language_code,m.message_key,CASE WHEN m.message_value=change.previous_value
            THEN change.message_value ELSE m.message_value END
        FROM public.site_revision_languages l JOIN public.site_revision_messages m
          ON m.revision_id=coalesce(l.catalog_revision_id,l.revision_id) AND m.language_code=l.language_code
        LEFT JOIN home_catalog_delta change ON change.language_code=m.language_code AND change.message_key=m.message_key
        WHERE l.revision_id=previous;
        INSERT INTO public.site_revision_messages(revision_id,language_code,message_key,message_value)
        SELECT next_revision,l.language_code,k.message_key,coalesce(translated.message_value,base.message_value)
        FROM public.site_revision_languages l JOIN public.site_revision_keys k ON k.revision_id=l.revision_id
        JOIN public.initial_ui_messages base ON base.message_key=k.message_key AND base.language_code='en'
        LEFT JOIN public.initial_ui_messages translated ON translated.message_key=k.message_key AND translated.language_code=l.language_code
        WHERE l.revision_id=next_revision AND k.revision_id=next_revision
        AND NOT EXISTS (SELECT 1 FROM public.site_revision_keys old WHERE old.revision_id=previous AND old.message_key=k.message_key)
        ON CONFLICT DO NOTHING;
        INSERT INTO public.site_revision_language_flags
        SELECT next_revision,language_code,svg FROM public.site_revision_language_flags WHERE revision_id=previous;
        INSERT INTO public.site_revision_slug_rules
        SELECT next_revision,language_code,source_character,replacement FROM public.site_revision_slug_rules WHERE revision_id=previous;
        IF previous=state.published_id THEN
            UPDATE public.site_revisions SET sealed=true WHERE id=next_revision;
            published := next_revision;
        ELSE
            draft := next_revision;
        END IF;
    END LOOP;
    IF state.published_id IS NOT NULL OR state.draft_id IS NOT NULL THEN
        UPDATE public.site_state SET published_id=published,draft_id=draft,version=version+1 WHERE singleton;
    END IF;
END;
$$;
-- +goose StatementEnd

-- +goose Down
DROP VIEW public.public_home_material;
DROP FUNCTION public.change_portal_home(uuid, boolean, bigint);
GRANT EXECUTE ON FUNCTION public.set_portal_home_selection(uuid)
TO sp_publisher;
DELETE FROM public.portal_home
WHERE item_id IS null;
ALTER TABLE public.portal_home
ALTER COLUMN item_id SET NOT NULL,
DROP COLUMN version;
