-- +goose Up
CREATE TRIGGER content_item_assignments_active_item
BEFORE INSERT OR UPDATE OF item_id ON public.content_item_assignments
FOR EACH ROW EXECUTE FUNCTION public.guard_active_content_item();

CREATE TRIGGER content_images_active_item
BEFORE INSERT OR UPDATE OF item_id ON public.content_images
FOR EACH ROW EXECUTE FUNCTION public.guard_active_content_item();

CREATE TRIGGER portal_home_active_item
BEFORE INSERT OR UPDATE OF item_id ON public.portal_home
FOR EACH ROW EXECUTE FUNCTION public.guard_active_content_item();

CREATE TRIGGER portal_home_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.portal_home
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

-- +goose StatementBegin
CREATE FUNCTION public.discard_content_draft(
    item_id uuid, expected_version bigint
) RETURNS text
LANGUAGE plpgsql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
DECLARE
    target public.content_items%ROWTYPE;
BEGIN
    IF NOT (
        pg_catalog.pg_has_role(session_user, 'sp_publisher', 'USAGE')
        AND pg_catalog.pg_has_role(session_user, 'sp_security', 'USAGE')
    ) THEN
        RAISE EXCEPTION 'discard requires a draft editor login' USING ERRCODE = '42501';
    END IF;
    PERFORM pg_catalog.pg_advisory_xact_lock(1398031696, 1);
    SELECT i.* INTO target FROM public.content_items i
    JOIN public.content_drafts d ON d.item_id = i.id
    WHERE i.id = $1 AND i.discarded_at IS NULL FOR UPDATE OF i;
    IF NOT FOUND THEN RETURN 'not_found'; END IF;
    IF target.version IS DISTINCT FROM $2 THEN RETURN 'version_conflict'; END IF;
    IF EXISTS (SELECT 1 FROM public.content_publications p WHERE p.item_id = $1) THEN
        RETURN 'draft_has_publication';
    END IF;
    IF EXISTS (
        SELECT 1 FROM public.content_draft_relations r
        WHERE r.target_type_id = target.type_id AND r.target_item_id = $1 AND r.item_id <> $1
    ) OR EXISTS (
        SELECT 1 FROM public.content_publication_relations r
        WHERE r.target_type_id = target.type_id AND r.target_item_id = $1
    ) OR EXISTS (SELECT 1 FROM public.portal_home h WHERE h.item_id = $1)
      OR EXISTS (SELECT 1 FROM public.content_routes r WHERE r.item_id = $1) THEN
        RETURN 'draft_in_use';
    END IF;
    DELETE FROM public.content_draft_relations r WHERE r.item_id = $1;
    DELETE FROM public.content_draft_locales l WHERE l.item_id = $1;
    DELETE FROM public.content_item_assignments a WHERE a.item_id = $1;
    DELETE FROM public.content_images b WHERE b.type_id = target.type_id AND b.item_id = $1;
    DELETE FROM public.content_drafts d WHERE d.item_id = $1;
    UPDATE public.content_items i SET discarded_at = clock_timestamp(),
        version = version + 1 WHERE i.id = $1;
    RETURN 'discarded';
END;
$$;
-- +goose StatementEnd

COMMENT ON FUNCTION public.discard_content_draft(uuid, bigint) IS
'Discards a never-published draft without changing other materials or '
'releasing its identity.';

REVOKE ALL ON FUNCTION public.discard_content_draft(uuid, bigint) FROM public;
GRANT EXECUTE ON FUNCTION public.discard_content_draft(uuid, bigint)
TO sp_publisher;

-- +goose Down
DROP FUNCTION public.discard_content_draft(uuid, bigint);
DROP TRIGGER portal_home_write_mutex ON public.portal_home;
DROP TRIGGER portal_home_active_item ON public.portal_home;
DROP TRIGGER content_images_active_item ON public.content_images;
DROP TRIGGER content_item_assignments_active_item
ON public.content_item_assignments;
