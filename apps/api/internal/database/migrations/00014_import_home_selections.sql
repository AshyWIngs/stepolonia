-- +goose Up
-- Import the selection from the retired installation editor as normal material
-- values. Other materials keep their pinned schema and publication. Inactive
-- historical settings snapshots are preserved.
CREATE TEMPORARY TABLE home_selection_fields (
    source_id uuid PRIMARY KEY,
    source_key text,
    field_id uuid
) ON COMMIT DROP;

-- +goose StatementBegin
CREATE FUNCTION pg_temp.bind_home_selections(
    layout_sections jsonb, selected jsonb, lang text
) RETURNS jsonb LANGUAGE sql AS $$
    SELECT jsonb_agg(section.node || jsonb_build_object('blocks',coalesce((
        SELECT jsonb_agg(CASE WHEN mapping.field_id IS NOT NULL AND selected->mapping.source_key ? lang
            THEN (block.node - 'mode_field_id' - 'pin_field_ids') ||
                jsonb_build_object('field_id',mapping.field_id,'fill_from_feed',true) ELSE block.node END ORDER BY block.ord)
        FROM jsonb_array_elements(section.node->'blocks') WITH ORDINALITY block(node,ord)
        LEFT JOIN pg_temp.home_selection_fields mapping ON block.node->>'kind'='feed'
          AND block.node->>'source_type_id'=mapping.source_id::text),'[]'::jsonb)) ORDER BY section.ord)
    FROM jsonb_array_elements(layout_sections) WITH ORDINALITY section(node,ord)
$$;
-- +goose StatementEnd

-- +goose StatementBegin
DO $$
DECLARE
    home record;
    active jsonb;
    pending jsonb;
    source record;
    field_key text;
    display jsonb;
    schemas jsonb;
    schema_pair record;
    missing_grant record;
    next_snapshot uuid := gen_random_uuid();
    locale text;
    active_layout jsonb;
    pending_layout jsonb;
    head bigint;
    live_version bigint;
BEGIN
    SELECT i.id,i.type_id,i.published_id,d.schema_no AS draft_schema,t.current_schema_no,d.presentation_variant,
        p.id AS snapshot,p.schema_no AS snapshot_schema INTO home
    FROM public.portal_home h JOIN public.content_items i ON h.item_id=i.id
    JOIN public.content_drafts d ON d.item_id=i.id JOIN public.content_types t ON t.id=i.type_id
    LEFT JOIN LATERAL (SELECT p0.id,p0.schema_no FROM public.content_publications p0
        WHERE p0.item_id=i.id AND p0.sealed ORDER BY (p0.id=i.published_id) DESC,p0.revision_no DESC LIMIT 1) p ON true;
    IF NOT FOUND THEN RETURN; END IF;
    SELECT p.home_layout,coalesce(d.home_layout,p.home_layout) INTO active,pending
    FROM public.site_state s LEFT JOIN public.site_revisions p ON p.id=s.published_id
    LEFT JOIN public.site_revisions d ON d.id=s.draft_id WHERE s.singleton;
    IF coalesce(active->'section_pins','{}')='{}' AND coalesce(pending->'section_pins','{}')='{}' THEN RETURN; END IF;

    INSERT INTO home_selection_fields
    SELECT t.id,t.key,gen_random_uuid() FROM public.content_types t WHERE EXISTS (
        SELECT 1 FROM (VALUES (active),(pending)) configs(config)
        CROSS JOIN LATERAL jsonb_array_elements(config->'sections') section
        WHERE section->>'collection'=t.key AND config->'section_pins'->t.key<>'{}');
    IF NOT FOUND THEN RETURN; END IF;
    FOR source IN SELECT m.*,t.display_names,t.display_name FROM home_selection_fields m JOIN public.content_types t ON t.id=m.source_id LOOP
        field_key := 'selected_'||left(source.source_key,55);
        IF EXISTS (SELECT 1 FROM public.content_fields WHERE type_id=home.type_id AND key=field_key) THEN
            field_key := 'selected_'||replace(source.field_id::text,'-','');
        END IF;
        SELECT jsonb_object_agg(m.language_code,jsonb_build_object('label',replace(m.message_value,'{collection}',
            coalesce(nullif(source.display_names->>m.language_code,''),nullif(source.display_name,''),source.source_key)))) INTO display
        FROM public.initial_ui_messages m WHERE m.message_key='admin.material_home_imported_selection';
        INSERT INTO public.content_fields(type_id,field_id,key,display_labels) VALUES(home.type_id,source.field_id,field_key,display);
    END LOOP;
    -- Publishing the draft and restoring the last sealed snapshot check the
    -- fields of their respective schemas. The same publication grant can
    -- cover either action independently.
    CREATE TEMP TABLE home_selection_capabilities ON COMMIT DROP AS
    SELECT capability.* FROM (VALUES
        ('content.items.read','material reading',home.draft_schema,false),
        ('content.items.update','material editing',home.draft_schema,false),
        ('content.items.ready','translation readiness',home.draft_schema,true),
        ('content.items.publish','draft publication',home.draft_schema,false),
        ('content.items.publish','snapshot restoration',home.snapshot_schema,false)
    ) AS capability(operation,action,schema_no,localized_only)
    WHERE capability.schema_no IS NOT NULL;
    WITH granted AS (
        INSERT INTO public.grant_fields(grant_id,type_id,field_id)
        SELECT g.id,home.type_id,m.field_id FROM public.role_grants g CROSS JOIN home_selection_fields m
        WHERE g.type_id=home.type_id AND g.scope='content'
          AND EXISTS (SELECT 1 FROM public.grant_fields f WHERE f.grant_id=g.id)
          AND EXISTS (SELECT 1 FROM home_selection_capabilities c WHERE c.operation=g.operation
              AND NOT EXISTS (SELECT 1 FROM public.content_field_definitions old
                  WHERE old.type_id=home.type_id AND old.schema_no=c.schema_no
                    AND (NOT c.localized_only OR old.scope='localized')
                    AND NOT EXISTS (SELECT 1 FROM public.grant_fields f WHERE f.grant_id=g.id AND f.field_id=old.field_id)))
        RETURNING grant_id
    )
    UPDATE public.roles r SET version=version+1 WHERE EXISTS (
        SELECT 1 FROM granted JOIN public.role_grants g ON g.id=granted.grant_id WHERE r.id=g.role_id);
    -- A union of partial grants can authorize an action although no single
    -- grant covers it. Stop rather than expanding a constituent role's scope.
    WITH effective AS (
        SELECT ur.user_id,g.operation,f.field_id FROM public.user_roles ur
        JOIN public.roles role ON role.id=ur.role_id AND role.state='active'
        JOIN public.role_grants g ON g.role_id=role.id AND g.type_id=home.type_id AND g.scope='content'
        JOIN public.grant_fields f ON f.grant_id=g.id
        WHERE g.operation IN ('content.items.ready','content.items.publish') AND
            (g.object_scope='any' OR EXISTS (SELECT 1 FROM public.content_item_assignments a WHERE a.item_id=home.id AND a.user_id=ur.user_id)))
    SELECT c.action,c.operation,c.schema_no INTO missing_grant
    FROM (SELECT DISTINCT user_id,operation FROM effective) actor
    JOIN home_selection_capabilities c ON c.operation=actor.operation
    WHERE NOT EXISTS (SELECT 1 FROM public.content_field_definitions old WHERE old.type_id=home.type_id AND old.schema_no=c.schema_no
        AND (NOT c.localized_only OR old.scope='localized') AND NOT EXISTS (
            SELECT 1 FROM effective e WHERE e.user_id=actor.user_id AND e.operation=actor.operation AND e.field_id=old.field_id))
    AND EXISTS (SELECT 1 FROM home_selection_fields m WHERE NOT EXISTS (
        SELECT 1 FROM effective e WHERE e.user_id=actor.user_id AND e.operation=actor.operation AND e.field_id=m.field_id))
    ORDER BY c.schema_no,c.action LIMIT 1;
    IF FOUND THEN
        RAISE EXCEPTION 'Homepage % combines partial grants. Assign one % grant covering schema % before migrating.',
            missing_grant.action,missing_grant.operation,missing_grant.schema_no;
    END IF;
    -- A draft or a publication can use an older schema than the Registry.
    -- Derive each successor from precisely its predecessor.
    SELECT jsonb_object_agg(n::text,maximum+(rowno::bigint)) INTO schemas FROM (
        SELECT n,(SELECT max(schema_no) FROM public.content_schemas WHERE type_id=home.type_id) AS maximum,
            row_number() OVER (ORDER BY (n=home.current_schema_no),n) AS rowno FROM (
            SELECT DISTINCT unnest(ARRAY[home.draft_schema,home.snapshot_schema,home.current_schema_no]) AS n
        ) old WHERE n IS NOT NULL) numbered;
    FOR schema_pair IN SELECT key::bigint AS old_no,value::bigint AS new_no FROM jsonb_each_text(schemas) LOOP
        INSERT INTO public.content_schemas(type_id,schema_no) VALUES(home.type_id,schema_pair.new_no);
        INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,required,target_type_id,config)
        SELECT type_id,schema_pair.new_no,field_id,kind,scope,visibility,required,target_type_id,config
        FROM public.content_field_definitions WHERE type_id=home.type_id AND schema_no=schema_pair.old_no;
        INSERT INTO public.content_field_definitions(type_id,schema_no,field_id,kind,scope,visibility,target_type_id)
        SELECT home.type_id,schema_pair.new_no,field_id,'relations','localized','public',source_id FROM home_selection_fields;
        UPDATE public.content_schemas SET sealed=true WHERE type_id=home.type_id AND schema_no=schema_pair.new_no;
    END LOOP;
    UPDATE public.content_types SET current_schema_no=(schemas->>home.current_schema_no::text)::bigint,version=version+1 WHERE id=home.type_id;
    UPDATE public.content_drafts SET schema_no=(schemas->>home.draft_schema::text)::bigint WHERE item_id=home.id;
    UPDATE public.content_draft_relations SET schema_no=(schemas->>home.draft_schema::text)::bigint WHERE item_id=home.id;
    UPDATE public.content_draft_locales SET ready_schema_no=(schemas->>home.draft_schema::text)::bigint
    WHERE item_id=home.id AND ready_schema_no=home.draft_schema;
    INSERT INTO public.content_draft_relations(item_id,type_id,schema_no,field_id,locale_scope,target_type_id,target_item_id,position)
    SELECT home.id,home.type_id,(schemas->>home.draft_schema::text)::bigint,m.field_id,l.locale_code,m.source_id,t.id,p.ord::int
    FROM home_selection_fields m CROSS JOIN public.content_draft_locales l
    CROSS JOIN LATERAL jsonb_array_elements_text(pending->'section_pins'->m.source_key->l.locale_code) WITH ORDINALITY p(id,ord)
    JOIN public.content_items t ON t.id=p.id::uuid AND t.type_id=m.source_id AND t.discarded_at IS NULL WHERE l.item_id=home.id;
    IF home.snapshot IS NOT NULL THEN
        INSERT INTO public.content_publications(id,item_id,type_id,schema_no,revision_no,shared_seq,shared_values,display_metadata,published_at,presentation_variant)
        SELECT next_snapshot,p.item_id,p.type_id,(schemas->>home.snapshot_schema::text)::bigint,
            (SELECT max(revision_no)+1 FROM public.content_publications WHERE item_id=home.id),
            p.shared_seq,p.shared_values,p.display_metadata||(SELECT jsonb_object_agg(f.key,f.display_labels)
            FROM public.content_fields f JOIN home_selection_fields m ON m.field_id=f.field_id WHERE f.type_id=home.type_id),
            p.published_at,p.presentation_variant FROM public.content_publications p WHERE p.id=home.snapshot;
        INSERT INTO public.content_publication_locales(publication_id,item_id,locale_code,scalar_values,locale_generation,slug,published_at,publisher_id,public_publisher_name,show_author)
        SELECT next_snapshot,item_id,locale_code,scalar_values,locale_generation,slug,published_at,publisher_id,public_publisher_name,show_author
        FROM public.content_publication_locales WHERE publication_id=home.snapshot;
        INSERT INTO public.content_publication_images SELECT next_snapshot,image_id FROM public.content_publication_images WHERE publication_id=home.snapshot;
        INSERT INTO public.content_publication_relations(publication_id,item_id,type_id,schema_no,field_id,locale_scope,target_type_id,target_item_id,position)
        SELECT next_snapshot,item_id,type_id,(schemas->>home.snapshot_schema::text)::bigint,field_id,locale_scope,target_type_id,target_item_id,position
        FROM public.content_publication_relations WHERE publication_id=home.snapshot;
        INSERT INTO public.content_publication_relations(publication_id,item_id,type_id,schema_no,field_id,locale_scope,target_type_id,target_item_id,position)
        SELECT next_snapshot,home.id,home.type_id,(schemas->>home.snapshot_schema::text)::bigint,m.field_id,l.locale_code,m.source_id,t.id,p.ord::int
        FROM home_selection_fields m CROSS JOIN public.content_publication_locales l
        CROSS JOIN LATERAL jsonb_array_elements_text(active->'section_pins'->m.source_key->l.locale_code) WITH ORDINALITY p(id,ord)
        JOIN public.content_items t ON t.id=p.id::uuid AND t.type_id=m.source_id AND t.discarded_at IS NULL WHERE l.publication_id=home.snapshot;
        UPDATE public.content_publications SET sealed=true WHERE id=next_snapshot;
    END IF;
    UPDATE public.content_items SET version=version+1,published_id=CASE WHEN home.published_id IS NOT NULL THEN next_snapshot END WHERE id=home.id;
    FOR locale IN SELECT DISTINCT lang FROM home_selection_fields m CROSS JOIN (VALUES(active),(pending)) configs(config)
        CROSS JOIN LATERAL jsonb_object_keys(config->'section_pins'->m.source_key) languages(lang)
    LOOP
        SELECT pg_temp.bind_home_selections(p.sections,active->'section_pins',locale),
            pg_temp.bind_home_selections(d.sections,pending->'section_pins',locale)
        INTO STRICT active_layout,pending_layout FROM public.content_presentations c
        JOIN public.content_presentation_revisions p ON (c.type_id,c.view_kind,c.variant,c.language_scope,c.published_version)=
            (p.type_id,p.view_kind,p.variant,p.language_scope,p.version)
        JOIN public.content_presentation_revisions d ON (c.type_id,c.view_kind,c.variant,c.language_scope,c.version)=
            (d.type_id,d.view_kind,d.variant,d.language_scope,d.version)
        WHERE c.type_id=home.type_id AND c.view_kind='detail' AND c.variant=home.presentation_variant AND c.language_scope IN ('',locale)
        ORDER BY (c.language_scope=locale) DESC LIMIT 1;
        SELECT coalesce(max(version),0)+1 INTO live_version FROM public.content_presentation_revisions
        WHERE type_id=home.type_id AND variant=home.presentation_variant AND language_scope=locale AND view_kind='detail';
        INSERT INTO public.content_presentation_revisions(type_id,view_kind,variant,language_scope,version,sections,revision_action)
        VALUES(home.type_id,'detail',home.presentation_variant,locale,live_version,active_layout,'published');
        head := live_version;
        IF pending_layout<>active_layout THEN
            head := live_version+1;
            INSERT INTO public.content_presentation_revisions(type_id,view_kind,variant,language_scope,version,sections,revision_action)
            VALUES(home.type_id,'detail',home.presentation_variant,locale,head,pending_layout,'draft');
        END IF;
        INSERT INTO public.content_presentations VALUES(home.type_id,'detail',home.presentation_variant,locale,head,live_version)
        ON CONFLICT (type_id,view_kind,variant,language_scope) DO UPDATE SET version=EXCLUDED.version,published_version=EXCLUDED.published_version;
    END LOOP;
END;
$$;
-- +goose StatementEnd
DROP FUNCTION pg_temp.bind_home_selections(jsonb, jsonb, text);

-- +goose Down
-- Retain owner-authored content and the successor snapshots. An empty or
-- disposable installation can proceed to the ordered-relations down migration.
SELECT 1;
