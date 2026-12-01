-- +goose Up
ALTER TABLE public.security_audit
DROP CONSTRAINT security_audit_operation_check;

ALTER TABLE public.security_audit
ADD CONSTRAINT security_audit_operation_check CHECK (
    operation IN (
        'bootstrap.started', 'bootstrap.restarted', 'bootstrap.completed',
        'bootstrap.denied', 'auth.login_started', 'auth.login_completed',
        'auth.denied',
        'auth.logout',
        'auth.session_revoked', 'auth.sessions_revoked',
        'auth.password_changed',
        'auth.step_up',
        'users.created', 'users.onboarding_issued',
        'roles.created', 'roles.edited', 'roles.enabled', 'roles.disabled',
        'roles.archived', 'roles.restored', 'roles.copied', 'roles.deleted',
        'users.activated', 'users.disabled', 'users.roles_replaced',
        'content.assignees_replaced', 'content.draft_created',
        'content.draft_saved', 'content.draft_ready',
        'content.image_uploaded',
        'content.draft_published', 'content.draft_unpublished',
        'content.draft_schema_adopted',
        'content.collection_created', 'content.collection_revised',
        'content.collection_enabled', 'content.collection_disabled',
        'content.initial_access_granted',
        'content.new_field_access_granted',
        'settings.draft_saved', 'settings.published',
        'settings.languages_changed',
        'settings.initialized', 'security.session_policy_changed',
        'security.rate_policy_changed',
        'auth.enrollment_started', 'auth.enrollment_completed',
        'auth.enrollment_cancelled',
        'mfa.recovery_started', 'mfa.recovery_cancelled',
        'mfa.recovery_expired', 'mfa.recovery_completed',
        'mfa.replacement_started', 'mfa.replaced',
        'mfa.recovery_codes_regenerated'
    )
);

CREATE TABLE public.content_images (
    id uuid CONSTRAINT content_images_pkey PRIMARY KEY,
    item_id uuid NOT NULL,
    type_id uuid NOT NULL,
    field_id uuid NOT NULL,
    locale_scope text COLLATE "C" NOT NULL,
    media_type text NOT NULL,
    raster_bytes bytea NOT NULL,
    digest bytea NOT NULL,
    retained_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    CONSTRAINT content_images_content_key UNIQUE (
        type_id, item_id, field_id, locale_scope, digest
    ),
    CONSTRAINT content_images_digest_check CHECK (octet_length(digest) = 32),
    CONSTRAINT content_images_item_fkey FOREIGN KEY (
        type_id, item_id
    ) REFERENCES public.content_items (type_id, id) ON DELETE RESTRICT,
    CONSTRAINT content_images_field_fkey FOREIGN KEY (
        type_id, field_id
    ) REFERENCES public.content_fields (type_id, field_id) ON DELETE RESTRICT,
    CONSTRAINT content_images_media_type_check CHECK (
        media_type IN ('image/png', 'image/jpeg')
    ),
    CONSTRAINT content_images_size_check CHECK (
        octet_length(raster_bytes) BETWEEN 1 AND 5242880
    )
);

CREATE INDEX content_images_item_idx
ON public.content_images (type_id, item_id);
CREATE INDEX content_images_field_idx
ON public.content_images (type_id, field_id);
CREATE INDEX content_images_retained_idx
ON public.content_images (retained_at, id);

COMMENT ON TABLE public.content_images IS
'Immutable raster image bytes owned by one draft field and language scope.';

COMMENT ON COLUMN public.content_images.locale_scope IS
'An empty string denotes a shared field.';

COMMENT ON COLUMN public.content_images.retained_at IS
'The upload or deduplication time used to expire unreferenced images.';

CREATE TABLE public.content_publication_images (
    publication_id uuid NOT NULL,
    image_id uuid NOT NULL,
    CONSTRAINT content_publication_images_pkey PRIMARY KEY (
        publication_id, image_id
    ),
    CONSTRAINT content_publication_images_publication_fkey FOREIGN KEY (
        publication_id
    ) REFERENCES public.content_publications (id) ON DELETE RESTRICT,
    CONSTRAINT content_publication_images_image_fkey FOREIGN KEY (
        image_id
    ) REFERENCES public.content_images (id) ON DELETE RESTRICT
);

CREATE INDEX content_publication_images_image_idx
ON public.content_publication_images (image_id, publication_id);

COMMENT ON TABLE public.content_publication_images IS
'Links extracted from Markdown fields before sealing a publication.';

CREATE TRIGGER content_publication_images_guard
BEFORE INSERT OR UPDATE OR DELETE ON public.content_publication_images
FOR EACH ROW EXECUTE FUNCTION public.guard_content_publication_child();

CREATE TRIGGER content_images_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.content_images
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER content_publication_images_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE
ON public.content_publication_images
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

CREATE VIEW public.public_content_images WITH (security_barrier = true) AS
SELECT
    a.id,
    a.media_type,
    a.raster_bytes
FROM public.content_images AS a
WHERE EXISTS (
    SELECT 1
    FROM public.content_publication_images AS link
    INNER JOIN public.public_content_items AS p
        ON
            link.publication_id = p.publication_id
            AND a.item_id = p.item_id
            AND a.locale_scope IN ('', p.language_code)
    INNER JOIN public.content_fields AS f
        ON a.type_id = f.type_id AND a.field_id = f.field_id
    WHERE
        link.image_id = a.id
        AND p.field_metadata -> f.key ->> 'kind' = 'markdown'
        AND p.field_metadata -> f.key ->> 'scope' = CASE
            WHEN a.locale_scope = '' THEN 'shared'
            ELSE 'localized'
        END
);

COMMENT ON VIEW public.public_content_images IS
'Raster images available from a current visible publication and language.';

REVOKE ALL ON public.content_images,
public.content_publication_images, public.public_content_images FROM public;

GRANT SELECT, INSERT ON public.content_images,
public.content_publication_images TO sp_publisher;

GRANT DELETE, UPDATE (retained_at) ON public.content_images TO sp_publisher;

-- +goose Down
ALTER TABLE public.security_audit DISABLE TRIGGER security_audit_append_only;
DELETE FROM public.security_audit
WHERE operation = 'content.image_uploaded';
ALTER TABLE public.security_audit ENABLE TRIGGER security_audit_append_only;

ALTER TABLE public.security_audit
DROP CONSTRAINT security_audit_operation_check;

ALTER TABLE public.security_audit
ADD CONSTRAINT security_audit_operation_check CHECK (
    operation IN (
        'bootstrap.started', 'bootstrap.restarted', 'bootstrap.completed',
        'bootstrap.denied', 'auth.login_started', 'auth.login_completed',
        'auth.denied',
        'auth.logout',
        'auth.session_revoked', 'auth.sessions_revoked',
        'auth.password_changed',
        'auth.step_up',
        'users.created', 'users.onboarding_issued',
        'roles.created', 'roles.edited', 'roles.enabled', 'roles.disabled',
        'roles.archived', 'roles.restored', 'roles.copied', 'roles.deleted',
        'users.activated', 'users.disabled', 'users.roles_replaced',
        'content.assignees_replaced', 'content.draft_created',
        'content.draft_saved', 'content.draft_ready',
        'content.draft_published', 'content.draft_unpublished',
        'content.draft_schema_adopted',
        'content.collection_created', 'content.collection_revised',
        'content.collection_enabled', 'content.collection_disabled',
        'content.initial_access_granted',
        'content.new_field_access_granted',
        'settings.draft_saved', 'settings.published',
        'settings.languages_changed',
        'settings.initialized', 'security.session_policy_changed',
        'security.rate_policy_changed',
        'auth.enrollment_started', 'auth.enrollment_completed',
        'auth.enrollment_cancelled',
        'mfa.recovery_started', 'mfa.recovery_cancelled',
        'mfa.recovery_expired', 'mfa.recovery_completed',
        'mfa.replacement_started', 'mfa.replaced',
        'mfa.recovery_codes_regenerated'
    )
);

DROP VIEW public.public_content_images;
DROP TABLE public.content_publication_images;
DROP TABLE public.content_images;
