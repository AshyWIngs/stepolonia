-- +goose Up
-- +goose StatementBegin
DO $precondition$
BEGIN
 IF EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE relnamespace='public'::regnamespace AND relname IN
 ('article_draft_translations','article_drafts_pkey','article_revision_translations','article_revision_translations_pkey','article_revisions','article_revisions_number_key','article_revisions_owner_key','article_revisions_pkey','articles','articles_pkey','auth_attempt_buckets','auth_attempt_buckets_pkey','auth_attempts','auth_attempts_pkey','content_draft_locales','content_draft_locales_locale_idx','content_draft_locales_pkey','content_draft_relations','content_draft_relations_definition_idx','content_draft_relations_pkey','content_draft_relations_target_idx','content_drafts','content_drafts_owner_key','content_drafts_pkey','content_drafts_schema_idx','content_field_definitions','content_field_definitions_field_idx','content_field_definitions_pkey','content_field_definitions_target_idx','content_fields','content_fields_pkey','content_fields_type_key','content_item_assignments','content_item_assignments_pkey','content_item_assignments_user_idx','content_items','content_items_pkey','content_items_publication_idx','content_items_type_key','content_publication_locales','content_publication_locales_item_idx','content_publication_locales_locale_idx','content_publication_locales_pkey','content_publication_locales_route_idx','content_publication_relations','content_publication_relations_definition_idx','content_publication_relations_pkey','content_publication_relations_target_idx','content_publications','content_publications_item_idx','content_publications_item_key','content_publications_order_idx','content_publications_owner_key','content_publications_pkey','content_publications_revision_key','content_publications_schema_idx','content_routes','content_routes_item_idx','content_routes_locale_idx','content_routes_owner_key','content_routes_pkey','content_schemas','content_schemas_pkey','content_types','content_types_key_key','content_types_namespace_key','content_types_pkey','enrollment_attempts','enrollment_attempts_active_user_idx','enrollment_attempts_pkey','enrollment_attempts_token_idx','grant_fields','grant_fields_field_idx','grant_fields_pkey','initial_site_defaults','initial_site_defaults_pkey','initial_slug_rules','initial_slug_rules_pkey','initial_ui_messages','initial_ui_messages_pkey','languages','languages_pkey','mfa_totp','mfa_totp_pkey','onboarding_tokens','onboarding_tokens_identity_key','onboarding_tokens_live_user_idx','onboarding_tokens_pkey','onboarding_tokens_user_idx','permission_operations','permission_operations_pkey','public_article_routes','public_article_translations','public_content_items','public_content_relations','public_content_routes','public_content_types','public_languages','public_routes','public_routes_owner_key','public_routes_pkey','public_site','public_language_flags','public_slug_rules','public_ui_languages','public_ui_messages','recovery_attempts','recovery_attempts_active_code_idx','recovery_attempts_active_user_idx','recovery_attempts_pkey','recovery_attempts_session_key','recovery_codes','recovery_codes_digest_key','recovery_codes_pkey','role_display_names','role_display_names_pkey','role_grants','role_grants_id_type_key','role_grants_operation_idx','role_grants_operation_key','role_grants_pkey','role_grants_type_idx','roles','roles_name_key','roles_name_key_key','roles_pkey','roles_self_access_owner_key','security_audit','security_audit_pkey','security_audit_recent_idx','security_state','security_state_pkey','session_policy','session_policy_pkey','sessions','sessions_pkey','sessions_token_digest_key','sessions_user_idx','site_revision_keys','site_revision_keys_pkey','site_revision_languages','site_revision_languages_pkey','site_revision_messages','site_revision_messages_pkey','site_revision_language_flags','site_revision_slug_rules','site_revision_language_flags_pkey','site_revision_slug_rules_pkey','site_revisions','site_revisions_pkey','site_state','site_state_pkey','site_themes','site_themes_name_key','site_themes_pkey','ui_message_keys','ui_message_keys_pkey','user_roles','user_roles_pkey','user_roles_role_idx','users','users_login_key_key','users_pkey','auth_attempt_buckets_scope_idx','auth_rate_policies','auth_rate_policies_pkey','content_images','content_images_content_key','content_images_field_idx','content_images_item_idx','content_images_pkey','content_images_retained_idx','content_items_author_idx','content_publication_images','content_publication_images_image_idx','content_publication_images_pkey','content_publication_locales_publisher_idx','portal_home','portal_home_pkey','public_content_feed','public_content_images','public_content_publication_metadata','public_content_system_fields','public_home_curation','public_home_intro','public_home_layout','public_home_section_limits','public_home_section_order','users_profile_id_key'))
 OR EXISTS (SELECT 1 FROM pg_catalog.pg_type WHERE typnamespace='public'::regnamespace AND typname IN
 ('article_draft_translations','article_revision_translations','article_revisions','articles','auth_attempt_buckets','auth_attempts','content_draft_locales','content_draft_relations','content_drafts','content_field_definitions','content_fields','content_item_assignments','content_items','content_publication_locales','content_publication_relations','content_publications','content_routes','content_schemas','content_types','enrollment_attempts','grant_fields','initial_site_defaults','initial_slug_rules','initial_ui_messages','languages','mfa_totp','onboarding_tokens','permission_operations','public_article_routes','public_article_translations','public_content_items','public_content_relations','public_content_routes','public_content_types','public_languages','public_routes','public_site','public_language_flags','public_slug_rules','public_ui_languages','public_ui_messages','recovery_attempts','recovery_codes','role_display_names','role_grants','roles','security_audit','security_state','session_policy','sessions','site_revision_keys','site_revision_languages','site_revision_messages','site_revision_language_flags','site_revision_slug_rules','site_revisions','site_state','site_themes','ui_message_keys','user_roles','users','auth_rate_policies','content_images','content_publication_images','portal_home','public_content_feed','public_content_images','public_content_publication_metadata','public_content_system_fields','public_home_curation','public_home_intro','public_home_layout','public_home_section_limits','public_home_section_order'))
 OR EXISTS (SELECT 1 FROM pg_catalog.pg_proc WHERE pronamespace='public'::regnamespace AND proname IN
 ('installation_write_mutex','delete_archived_role','guard_bound_role_identity','guard_bound_role_membership','guard_bound_role_grant','guard_content_definition','guard_content_identity','guard_content_item_identity','guard_content_locale_relation','guard_content_publication','guard_content_publication_child','guard_content_relation','guard_content_route','guard_content_schema','guard_language_generation','guard_published_revision','guard_revision','guard_revision_translation','guard_security_audit','guard_security_state','guard_site_child','guard_site_revision','guard_site_state','guard_user_activation','keep_route_reservation','lock_languages','require_closed_revision','require_content_publication_sealed','require_content_schema_sealed','reset_draft_ready','set_language_availability','ui_placeholders','valid_slug_rule')) THEN
 RAISE EXCEPTION 'application objects already exist; installation stopped before DDL';
 END IF;
END;
$precondition$;
-- +goose StatementEnd
-- Match Go strings.TrimSpace Unicode White_Space independently of DB locale.
CREATE TABLE public.languages (
    code text COLLATE "C" CONSTRAINT languages_pkey PRIMARY KEY,
    name text NOT NULL,
    native_name text NOT NULL,
    direction text NOT NULL,
    initial_flag_svg text NOT NULL DEFAULT '',
    is_enabled boolean NOT NULL DEFAULT false,
    generation bigint NOT NULL DEFAULT 1,
    CONSTRAINT languages_generation_check CHECK (generation > 0),
    CONSTRAINT languages_code_check CHECK (
        length(code) BETWEEN 2 AND 63
        AND code = lower(code COLLATE "C")
        AND code ~ '^[a-z0-9]+(-[a-z0-9]+)*$'
    ),
    CONSTRAINT languages_name_check CHECK (
        btrim(
            name,
            E' \t\n\r\f\u000b\u0085\u00a0\u1680\u2000\u2001'
            '\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009'
            '\u200a\u2028\u2029\u202f\u205f\u3000'
        )
        <> ''
    ),
    CONSTRAINT languages_native_name_check CHECK (
        btrim(
            native_name,
            E' \t\n\r\f\u000b\u0085\u00a0\u1680\u2000\u2001'
            '\u2002\u2003\u2004\u2005\u2006\u2007\u2008\u2009'
            '\u200a\u2028\u2029\u202f\u205f\u3000'
        )
        <> ''
    ),
    CONSTRAINT languages_direction_check CHECK (direction IN ('ltr', 'rtl')),
    CONSTRAINT languages_initial_flag_size_check CHECK (
        octet_length(initial_flag_svg) <= 4096
    )
);
-- +goose StatementBegin
CREATE FUNCTION public.installation_write_mutex() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $body$
BEGIN
    PERFORM pg_catalog.pg_advisory_xact_lock(1398031696, 1);
    RETURN NULL;
END;
$body$;
-- +goose StatementEnd
COMMENT ON FUNCTION public.installation_write_mutex() IS
'Acquire the installation write lock before statement row locks.';
REVOKE ALL ON FUNCTION public.installation_write_mutex() FROM public;
-- +goose StatementBegin
CREATE FUNCTION public.guard_language_generation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $body$
BEGIN
    IF TG_OP = 'INSERT' THEN
        IF NEW.generation <> 1 THEN
            RAISE EXCEPTION 'new locale generation must be one' USING ERRCODE = '23514';
        END IF;
    ELSE
        IF NEW.code IS DISTINCT FROM OLD.code THEN
            RAISE EXCEPTION 'locale identity is immutable' USING ERRCODE = '23514';
        END IF;
        NEW.generation := OLD.generation + CASE WHEN NEW.is_enabled IS DISTINCT FROM OLD.is_enabled THEN 1 ELSE 0 END;
    END IF;
    RETURN NEW;
END;
$body$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.guard_language_generation() FROM public;
CREATE TRIGGER languages_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.languages
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();
CREATE TRIGGER languages_generation_guard
BEFORE INSERT OR UPDATE ON public.languages
FOR EACH ROW EXECUTE FUNCTION public.guard_language_generation();
COMMENT ON COLUMN public.languages.generation IS
'Increments on every enabled toggle; old published locale snapshots stay '
'hidden.';
-- Publication takes an ordered share lock without granting writes to the
-- availability or generation columns.
-- +goose StatementBegin
CREATE FUNCTION public.lock_languages(
    codes text[]
) RETURNS SETOF public.languages
LANGUAGE sql SECURITY DEFINER SET search_path = pg_catalog, pg_temp AS $$
 SELECT l.* FROM public.languages AS l WHERE l.code = ANY(codes)
 ORDER BY l.code COLLATE "C" FOR SHARE OF l;
$$;
-- +goose StatementEnd
REVOKE ALL ON FUNCTION public.lock_languages(text[]) FROM public;
REVOKE CREATE ON SCHEMA public FROM public;
REVOKE ALL ON public.languages FROM public;
GRANT USAGE ON SCHEMA public TO sp_publisher, sp_language_importer;
GRANT SELECT ON public.languages TO sp_publisher;
GRANT INSERT (code, name, native_name, direction),
UPDATE (name, native_name, direction) ON public.languages TO sp_publisher;
GRANT EXECUTE ON FUNCTION public.lock_languages(text[]) TO sp_publisher;
GRANT SELECT ON public.languages TO sp_language_importer;
GRANT INSERT (code, name, native_name, direction),
UPDATE (
    name, native_name, direction
) ON public.languages TO sp_language_importer;
COMMENT ON TABLE public.languages IS
'Installation language catalog. Import does not enable languages.';
COMMENT ON COLUMN public.languages.code IS
'Lowercase BCP 47 tag used for translations and routes.';
COMMENT ON COLUMN public.languages.is_enabled IS
'Controls public visibility. Imported languages start disabled.';
COMMENT ON COLUMN public.languages.initial_flag_svg IS
'Default flag for a language with no saved flag in the editable revision.';
COMMENT ON FUNCTION public.lock_languages(
    text[]
) IS
'Locks selected languages for publication without granting write access.';
-- The runtime reads enabled languages through this owner-rights view.
CREATE VIEW public.public_languages WITH (security_barrier = true) AS
SELECT
    code,
    name,
    native_name,
    direction
FROM public.languages
WHERE is_enabled;
COMMENT ON VIEW public.public_languages IS
'Public metadata for enabled installation languages.';
REVOKE ALL ON public.public_languages FROM public;
INSERT INTO public.languages (code, name, native_name, direction) VALUES
('en', 'English', 'English', 'ltr'),
('kk', 'Kazakh', 'Қазақша', 'ltr'),
('pl', 'Polish', 'Polski', 'ltr'),
('ru', 'Russian', 'Русский', 'ltr');

-- +goose Down
DROP VIEW public.public_languages;
DROP FUNCTION public.lock_languages(text[]);
DROP TABLE public.languages;
DROP FUNCTION public.guard_language_generation();
DROP FUNCTION public.installation_write_mutex();
