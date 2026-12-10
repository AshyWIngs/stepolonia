-- +goose Up
CREATE TABLE public.users (
    id uuid CONSTRAINT users_pkey PRIMARY KEY,
    login_key text COLLATE "C" NOT NULL CONSTRAINT users_login_key_key UNIQUE,
    state text NOT NULL DEFAULT 'pending',
    version bigint NOT NULL DEFAULT 1,
    credential_version bigint NOT NULL DEFAULT 1,
    password_hash text,
    enrollment_completed_at timestamptz,
    profile_id uuid NOT NULL DEFAULT gen_random_uuid()
    CONSTRAINT users_profile_id_key UNIQUE,
    CONSTRAINT users_login_key_check CHECK (
        length(login_key) BETWEEN 1 AND 256 AND login_key = btrim(login_key)
    ),
    CONSTRAINT users_state_check CHECK (
        state IN ('pending', 'disabled', 'active')
    ),
    CONSTRAINT users_password_check CHECK (
        password_hash IS null
        OR (
            length(password_hash) BETWEEN 40 AND 512
            AND password_hash LIKE '$argon2id$%'
        )
    ),
    CONSTRAINT users_enrollment_check CHECK (
        state <> 'active'
        OR (password_hash IS NOT null AND enrollment_completed_at IS NOT null)
    ),
    CONSTRAINT users_version_check CHECK (
        version > 0 AND credential_version > 0
    )
);

COMMENT ON COLUMN public.users.profile_id IS
'Public profile identifier independent of the private account ID.';

CREATE TABLE public.sessions (
    id uuid CONSTRAINT sessions_pkey PRIMARY KEY,
    token_digest bytea NOT NULL CONSTRAINT sessions_token_digest_key UNIQUE,
    csrf_digest bytea NOT NULL,
    user_id uuid,
    kind text NOT NULL,
    credential_version bigint,
    step_up_at timestamptz,
    failed_attempts integer NOT NULL DEFAULT 0,
    idle_timeout_minutes integer NOT NULL DEFAULT 30,
    created_at timestamptz NOT NULL DEFAULT current_timestamp,
    last_seen timestamptz NOT NULL DEFAULT current_timestamp,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    CONSTRAINT sessions_user_fkey FOREIGN KEY (
        user_id
    ) REFERENCES public.users (id) ON DELETE RESTRICT,
    CONSTRAINT sessions_digest_check CHECK (
        octet_length(token_digest) = 32 AND octet_length(csrf_digest) = 32
    ),
    CONSTRAINT sessions_kind_check CHECK (
        kind IN ('preauth', 'login', 'full', 'recovery', 'enrollment')
        AND (user_id IS null) = (kind = 'preauth')
        AND (credential_version IS null) = (kind = 'preauth')
        AND (credential_version IS null OR credential_version > 0)
        AND (step_up_at IS null OR kind = 'full')
        AND failed_attempts BETWEEN 0 AND 5
    ),
    CONSTRAINT sessions_idle_timeout_check CHECK (
        idle_timeout_minutes BETWEEN 15 AND 60
    ),
    CONSTRAINT sessions_time_check CHECK (
        last_seen >= created_at AND expires_at > last_seen
        AND expires_at <= created_at + CASE kind
            WHEN 'full' THEN interval '12 hours'
            WHEN 'recovery' THEN interval '10 minutes'
            WHEN 'enrollment' THEN interval '24 hours'
            ELSE interval '5 minutes'
        END
        AND (revoked_at IS null OR revoked_at >= created_at)
        AND (step_up_at IS null OR step_up_at BETWEEN created_at AND last_seen)
    )
);

CREATE INDEX sessions_user_idx ON public.sessions (user_id);

CREATE TABLE public.session_policy (
    id integer CONSTRAINT session_policy_pkey PRIMARY KEY,
    version bigint NOT NULL DEFAULT 1,
    idle_timeout_minutes integer NOT NULL DEFAULT 30,
    absolute_timeout_hours integer NOT NULL DEFAULT 12,
    CONSTRAINT session_policy_singleton_check CHECK (id = 1),
    CONSTRAINT session_policy_version_check CHECK (version > 0),
    CONSTRAINT session_policy_duration_check CHECK (
        idle_timeout_minutes BETWEEN 15 AND 60
        AND absolute_timeout_hours BETWEEN 1 AND 12
        AND idle_timeout_minutes <= absolute_timeout_hours * 60
    )
);

INSERT INTO public.session_policy (id) VALUES (1);

COMMENT ON TABLE public.session_policy IS
'Installation policy applied when issuing a new full session.';

COMMENT ON COLUMN public.sessions.idle_timeout_minutes IS
'Idle timeout captured at full-session issuance '
'and retained on token rotation.';

CREATE TRIGGER session_policy_write_mutex
BEFORE UPDATE OR INSERT OR DELETE OR TRUNCATE
ON public.session_policy
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

REVOKE ALL ON public.session_policy FROM
public, sp_publisher, sp_language_importer;
GRANT SELECT ON public.session_policy TO sp_security;
GRANT UPDATE (version, idle_timeout_minutes, absolute_timeout_hours)
ON public.session_policy TO sp_security;

CREATE TABLE public.security_state (
    id integer CONSTRAINT security_state_pkey PRIMARY KEY,
    site text,
    bootstrap_completed boolean NOT NULL DEFAULT false,
    bootstrap_user_id uuid,
    CONSTRAINT security_state_singleton_check CHECK (id = 1),
    CONSTRAINT security_state_site_check CHECK (
        site IS null
        OR (
            length(site) <= 253
            AND site
            ~
            '^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$'
        )
    ),
    CONSTRAINT security_state_shape_check CHECK (
        (site IS null) = (bootstrap_user_id IS null)
        AND (NOT bootstrap_completed OR bootstrap_user_id IS NOT null)
    ),
    CONSTRAINT security_state_user_fkey FOREIGN KEY (
        bootstrap_user_id
    ) REFERENCES public.users (id) ON DELETE RESTRICT
);

INSERT INTO public.security_state (id) VALUES (1);

CREATE TABLE public.mfa_totp (
    user_id uuid CONSTRAINT mfa_totp_pkey PRIMARY KEY,
    ciphertext bytea NOT NULL,
    key_version integer NOT NULL,
    confirmed_at timestamptz,
    last_counter bigint NOT NULL DEFAULT -1,
    CONSTRAINT mfa_totp_user_fkey FOREIGN KEY (
        user_id
    ) REFERENCES public.users (id) ON DELETE RESTRICT,
    CONSTRAINT mfa_totp_shape_check CHECK (
        octet_length(ciphertext) BETWEEN 48 AND 1024
        AND key_version > 0
        AND last_counter >= -1
        AND (confirmed_at IS null OR last_counter >= 0)
    )
);

CREATE TABLE public.recovery_codes (
    user_id uuid NOT NULL,
    digest bytea NOT NULL CONSTRAINT recovery_codes_digest_key UNIQUE,
    consumed_at timestamptz,
    CONSTRAINT recovery_codes_pkey PRIMARY KEY (user_id, digest),
    CONSTRAINT recovery_codes_user_fkey FOREIGN KEY (
        user_id
    ) REFERENCES public.users (id) ON DELETE RESTRICT,
    CONSTRAINT recovery_codes_digest_check CHECK (octet_length(digest) = 32)
);

CREATE TABLE public.recovery_attempts (
    id uuid CONSTRAINT recovery_attempts_pkey PRIMARY KEY,
    session_id uuid NOT NULL CONSTRAINT recovery_attempts_session_key UNIQUE,
    user_id uuid NOT NULL,
    code_digest bytea NOT NULL,
    credential_version bigint NOT NULL,
    pending_ciphertext bytea NOT NULL,
    key_version integer NOT NULL,
    created_at timestamptz NOT NULL DEFAULT current_timestamp,
    expires_at timestamptz NOT NULL,
    ended_at timestamptz,
    CONSTRAINT recovery_attempts_session_fkey FOREIGN KEY (
        session_id
    ) REFERENCES public.sessions (id) ON DELETE RESTRICT,
    CONSTRAINT recovery_attempts_code_fkey FOREIGN KEY (
        user_id, code_digest
    ) REFERENCES public.recovery_codes (user_id, digest) ON DELETE RESTRICT,
    CONSTRAINT recovery_attempts_shape_check CHECK (
        octet_length(code_digest) = 32
        AND octet_length(pending_ciphertext) BETWEEN 48 AND 1024
        AND credential_version > 0 AND key_version > 0
        AND expires_at > created_at
        AND expires_at <= created_at + interval '10 minutes'
        AND (ended_at IS null OR ended_at >= created_at)
    )
);

CREATE UNIQUE INDEX recovery_attempts_active_user_idx
ON public.recovery_attempts (user_id) WHERE ended_at IS null;

CREATE UNIQUE INDEX recovery_attempts_active_code_idx
ON public.recovery_attempts (code_digest) WHERE ended_at IS null;

CREATE TABLE public.onboarding_tokens (
    digest bytea CONSTRAINT onboarding_tokens_pkey PRIMARY KEY,
    user_id uuid NOT NULL,
    credential_version bigint NOT NULL,
    created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    expires_at timestamptz NOT NULL,
    consumed_at timestamptz,
    CONSTRAINT onboarding_tokens_user_fkey FOREIGN KEY (
        user_id
    ) REFERENCES public.users (id) ON DELETE RESTRICT,
    CONSTRAINT onboarding_tokens_identity_key UNIQUE (
        digest, user_id, credential_version
    ),
    CONSTRAINT onboarding_tokens_shape_check CHECK (
        octet_length(digest) = 32 AND credential_version > 0
        AND expires_at > created_at
        AND expires_at <= created_at + interval '24 hours'
        AND (consumed_at IS null OR consumed_at >= created_at)
    )
);

CREATE INDEX onboarding_tokens_user_idx ON public.onboarding_tokens (user_id);

CREATE UNIQUE INDEX onboarding_tokens_live_user_idx
ON public.onboarding_tokens (user_id) WHERE consumed_at IS null;

CREATE TABLE public.enrollment_attempts (
    session_id uuid CONSTRAINT enrollment_attempts_pkey PRIMARY KEY,
    user_id uuid NOT NULL,
    token_digest bytea NOT NULL,
    credential_version bigint NOT NULL,
    password_hash text NOT NULL,
    pending_ciphertext bytea NOT NULL,
    key_version integer NOT NULL,
    created_at timestamptz NOT NULL,
    expires_at timestamptz NOT NULL,
    ended_at timestamptz,
    CONSTRAINT enrollment_attempts_session_fkey FOREIGN KEY (
        session_id
    ) REFERENCES public.sessions (id) ON DELETE RESTRICT,
    CONSTRAINT enrollment_attempts_token_fkey FOREIGN KEY (
        token_digest, user_id, credential_version
    ) REFERENCES public.onboarding_tokens (
        digest, user_id, credential_version
    ) ON DELETE RESTRICT,
    CONSTRAINT enrollment_attempts_shape_check CHECK (
        credential_version > 0 AND key_version > 0
        AND length(password_hash) BETWEEN 40 AND 512
        AND password_hash LIKE '$argon2id$%'
        AND octet_length(pending_ciphertext) BETWEEN 48 AND 1024
        AND expires_at > created_at
        AND expires_at <= created_at + interval '10 minutes'
        AND (ended_at IS null OR ended_at >= created_at)
    )
);

CREATE INDEX enrollment_attempts_token_idx
ON public.enrollment_attempts (token_digest, user_id, credential_version);

CREATE UNIQUE INDEX enrollment_attempts_active_user_idx
ON public.enrollment_attempts (user_id) WHERE ended_at IS null;

COMMENT ON TABLE public.onboarding_tokens IS
'Single-use SHA-256 onboarding digests bound to the pending credential '
'version.';

COMMENT ON COLUMN public.onboarding_tokens.consumed_at IS
'Set when enrollment starts or the issuer invalidates an earlier token.';

COMMENT ON TABLE public.enrollment_attempts IS
'Restricted own-account enrollment; completion leaves the account disabled.';

COMMENT ON COLUMN public.enrollment_attempts.pending_ciphertext IS
'AEAD-encrypted TOTP seed; confirmation is required before factors are '
'installed.';

COMMENT ON COLUMN public.enrollment_attempts.password_hash IS
'Pending Argon2id PHC; never used by login before enrollment completion.';

CREATE TABLE public.auth_rate_policies (
    scope text CONSTRAINT auth_rate_policies_pkey PRIMARY KEY,
    version bigint NOT NULL DEFAULT 1,
    window_seconds integer NOT NULL DEFAULT 900,
    subject_attempts integer,
    ip_attempts integer NOT NULL DEFAULT 30,
    installation_attempts integer NOT NULL DEFAULT 100,
    hash_jobs integer,
    CONSTRAINT auth_rate_policies_scope_check CHECK (
        CASE
            WHEN scope = 'credentials'
                THEN subject_attempts IS NOT null AND hash_jobs IS NOT null
            WHEN scope = 'preauth'
                THEN subject_attempts IS null AND hash_jobs IS null
            WHEN scope IN ('step_up', 'denial_audit')
                THEN subject_attempts IS NOT null AND hash_jobs IS null
            ELSE false
        END
    ),
    CONSTRAINT auth_rate_policies_bounds_check CHECK (
        version > 0
        AND window_seconds BETWEEN 60 AND 3600
        AND subject_attempts BETWEEN 1 AND 20
        AND ip_attempts BETWEEN 1 AND 120
        AND installation_attempts BETWEEN 1 AND 400
        AND (hash_jobs IS null OR hash_jobs BETWEEN 1 AND 4)
    )
);

COMMENT ON TABLE public.auth_rate_policies IS
'Rolling limits for credential checks, preauthentication, '
'authenticated step-up, and denial audits.';

COMMENT ON COLUMN public.auth_rate_policies.subject_attempts IS
'Limit per account or denied action and client address. '
'Preauthentication uses only address and installation limits.';

COMMENT ON COLUMN public.auth_rate_policies.hash_jobs IS
'Per-process admission limit for password work. '
'Authenticated step-up can use the remaining hard process capacity.';

INSERT INTO public.auth_rate_policies (scope, subject_attempts, hash_jobs)
VALUES
('credentials', 5, 4), ('preauth', null, null),
('step_up', 5, null), ('denial_audit', 5, null);

CREATE TRIGGER auth_rate_policies_write_mutex
BEFORE UPDATE OR INSERT OR DELETE OR TRUNCATE ON public.auth_rate_policies
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

REVOKE ALL ON public.auth_rate_policies FROM
public, sp_publisher, sp_language_importer;
GRANT SELECT ON public.auth_rate_policies TO sp_security;
GRANT UPDATE (
    version, window_seconds, subject_attempts, ip_attempts,
    installation_attempts, hash_jobs
)
ON public.auth_rate_policies TO sp_security;

CREATE TABLE public.auth_attempt_buckets (
    bucket_start timestamptz NOT NULL,
    kind text NOT NULL,
    key_digest bytea NOT NULL,
    count integer NOT NULL DEFAULT 0,
    CONSTRAINT auth_attempt_buckets_pkey PRIMARY KEY (
        bucket_start, kind, key_digest
    ),
    CONSTRAINT auth_attempt_buckets_shape_check CHECK (
        kind IN (
            'account', 'ip', 'site', 'preauth_ip', 'preauth_site',
            'denial_action', 'denial_ip', 'denial_site',
            'step_up_account', 'step_up_ip', 'step_up_site'
        )
        AND octet_length(key_digest) = 32
        AND count BETWEEN 0 AND CASE kind
            WHEN 'account' THEN 5
            WHEN 'denial_action' THEN 5
            WHEN 'step_up_account' THEN 5
            WHEN 'ip' THEN 30
            WHEN 'preauth_ip' THEN 30
            WHEN 'denial_ip' THEN 30
            WHEN 'step_up_ip' THEN 30
            ELSE 100
        END
    )
);

CREATE INDEX auth_attempt_buckets_scope_idx
ON public.auth_attempt_buckets (kind, key_digest, bucket_start);

COMMENT ON TABLE public.recovery_attempts IS
'Recovery reservations ended explicitly under the installation write lock.';

COMMENT ON COLUMN public.recovery_attempts.pending_ciphertext IS
'AEAD-encrypted replacement TOTP seed confirmed only at completion.';

COMMENT ON TABLE public.auth_attempt_buckets IS
'Rate-limit counters by time window and digested scope key.';

CREATE TABLE public.security_audit (
    id uuid CONSTRAINT security_audit_pkey PRIMARY KEY,
    occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),
    operation text NOT NULL,
    result text NOT NULL DEFAULT 'success',
    actor_id uuid,
    target_id uuid,
    request_id uuid,
    reason text NOT NULL DEFAULT '',
    details jsonb NOT NULL DEFAULT '{}',
    CONSTRAINT security_audit_operation_check CHECK (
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
            'content.draft_discarded',
            'content.image_uploaded',
            'content.draft_published', 'content.draft_unpublished',
            'content.publication_restored',
            'content.draft_schema_adopted',
            'content.collection_created', 'content.collection_revised',
            'content.field_hidden', 'content.field_shown',
            'content.field_retired',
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
    ),
    CONSTRAINT security_audit_result_check CHECK (
        result IN ('success', 'denied', 'failure')
    ),
    CONSTRAINT security_audit_reason_check CHECK (
        reason IN (
            '', 'operator_enrollment', 'operator_restart', 'totp_verified',
            'invalid_credentials', 'expired', 'cancelled', 'session_revoked',
            'rate_limited', 'credential_changed'
        )
    ),
    CONSTRAINT security_audit_details_check CHECK (
        jsonb_typeof(details) = 'object'
        AND octet_length(details::text) <= 65536
    )
);

CREATE INDEX security_audit_recent_idx
ON public.security_audit (occurred_at DESC, id DESC);

COMMENT ON TABLE public.security_state IS
'Installation binding and irreversible one-time operator bootstrap marker.';

COMMENT ON COLUMN public.security_state.bootstrap_completed IS
'Never resets when accounts or administrative grants change.';

COMMENT ON TABLE public.mfa_totp IS
'AEAD-encrypted TOTP enrollment, key version and replay counter; never public.';

COMMENT ON COLUMN public.mfa_totp.last_counter IS
'Highest accepted TOTP time counter; -1 means no accepted code.';

COMMENT ON TABLE public.recovery_codes IS
'SHA-256 recovery digests; plaintext codes are returned only once after '
'commit.';

COMMENT ON TABLE public.security_audit IS
'Append-only security events with actor and target IDs.';

COMMENT ON COLUMN public.security_audit.details IS
'Event identifiers and access changes. No credentials or content values.';

COMMENT ON TABLE public.users IS
'Account identities with password credentials and versioned state.';

COMMENT ON COLUMN public.users.login_key IS
'Canonical login identifier used for sign-in.';

COMMENT ON COLUMN public.users.state IS
'Only active accounts can sign in.';

COMMENT ON COLUMN public.users.credential_version IS
'Credential generation checked on every authenticated session access.';

COMMENT ON TABLE public.sessions IS
'Opaque session digests; never exposed through public views.';

COMMENT ON COLUMN public.sessions.kind IS
'Only full sessions authorize administration; other kinds have restricted '
'allowlists.';

COMMENT ON COLUMN public.sessions.credential_version IS
'Credential generation at issuance; NULL only for anonymous preauth.';

COMMENT ON COLUMN public.sessions.step_up_at IS
'Database time of successful password authentication.';

COMMENT ON COLUMN public.sessions.expires_at IS
'Absolute expiry; idle touches update last_seen without extending this value.';

COMMENT ON COLUMN public.sessions.csrf_digest IS
'SHA-256 digest of a separate CSRF token; never a plaintext bearer.';

-- +goose StatementBegin
CREATE FUNCTION public.guard_security_state() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $body$
BEGIN
    IF TG_OP IN ('DELETE', 'TRUNCATE') THEN
        RAISE EXCEPTION 'bootstrap marker cannot be removed' USING ERRCODE = '23514';
    END IF;
    IF OLD.bootstrap_completed AND NEW IS DISTINCT FROM OLD THEN
        RAISE EXCEPTION 'completed bootstrap marker is immutable' USING ERRCODE = '23514';
    END IF;
    IF OLD.site IS NOT NULL AND (NEW.site IS DISTINCT FROM OLD.site OR NEW.bootstrap_user_id IS DISTINCT FROM OLD.bootstrap_user_id) THEN
        RAISE EXCEPTION 'bootstrap installation binding is immutable' USING ERRCODE = '23514';
    END IF;
    IF NEW.bootstrap_completed AND NOT EXISTS (SELECT 1 FROM public.users u WHERE u.id=NEW.bootstrap_user_id AND u.state='active' AND u.enrollment_completed_at IS NOT NULL) THEN
        RAISE EXCEPTION 'bootstrap completion requires active account with initialized credentials' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$body$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.guard_security_audit() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $body$
BEGIN
    RAISE EXCEPTION 'security audit is append-only' USING ERRCODE = '23514';
END;
$body$;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE FUNCTION public.guard_user_activation() RETURNS trigger
LANGUAGE plpgsql SET search_path = pg_catalog AS $body$
BEGIN
    IF TG_OP = 'DELETE' THEN
        RAISE EXCEPTION 'accounts cannot be deleted' USING ERRCODE = '23514';
    END IF;
    RETURN NEW;
END;
$body$;
-- +goose StatementEnd

REVOKE ALL ON FUNCTION public.guard_security_state(),
public.guard_security_audit(),
public.guard_user_activation() FROM public;

CREATE TRIGGER security_state_immutable
BEFORE UPDATE OR DELETE
ON public.security_state
FOR EACH ROW
EXECUTE FUNCTION public.guard_security_state();

CREATE TRIGGER security_state_no_truncate
BEFORE TRUNCATE
ON public.security_state
FOR EACH STATEMENT
EXECUTE FUNCTION public.guard_security_state();

CREATE TRIGGER security_audit_append_only
BEFORE UPDATE OR DELETE OR TRUNCATE
ON public.security_audit
FOR EACH STATEMENT
EXECUTE FUNCTION public.guard_security_audit();

CREATE TRIGGER users_activation_guard
BEFORE INSERT OR UPDATE OR DELETE
ON public.users
FOR EACH ROW
EXECUTE FUNCTION public.guard_user_activation();

CREATE TRIGGER users_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.users
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER sessions_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.sessions
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER security_state_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE
ON public.security_state
FOR EACH STATEMENT
EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER mfa_totp_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE
ON public.mfa_totp
FOR EACH STATEMENT
EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER recovery_codes_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE
ON public.recovery_codes
FOR EACH STATEMENT
EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER recovery_attempts_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE
ON public.recovery_attempts
FOR EACH STATEMENT
EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER security_audit_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE
ON public.security_audit
FOR EACH STATEMENT
EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER onboarding_tokens_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.onboarding_tokens
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

CREATE TRIGGER enrollment_attempts_write_mutex
BEFORE INSERT OR UPDATE OR DELETE OR TRUNCATE ON public.enrollment_attempts
FOR EACH STATEMENT EXECUTE FUNCTION public.installation_write_mutex();

REVOKE ALL ON public.security_state,
public.mfa_totp,
public.recovery_codes,
public.security_audit,
public.users,
public.sessions,
public.recovery_attempts,
public.onboarding_tokens,
public.enrollment_attempts,
public.auth_attempt_buckets FROM public,
sp_publisher,
sp_language_importer;

GRANT USAGE ON SCHEMA public TO sp_security;

GRANT SELECT ON public.users,
public.security_state,
public.mfa_totp,
public.recovery_codes,
public.sessions,
public.recovery_attempts,
public.auth_attempt_buckets,
public.onboarding_tokens,
public.enrollment_attempts TO sp_security;

GRANT UPDATE ON public.users, public.mfa_totp, public.recovery_codes,
public.sessions, public.recovery_attempts,
public.auth_attempt_buckets, public.onboarding_tokens,
public.enrollment_attempts TO sp_security;

GRANT INSERT ON public.sessions, public.recovery_attempts,
public.auth_attempt_buckets, public.recovery_codes, public.users,
public.mfa_totp, public.onboarding_tokens,
public.enrollment_attempts TO sp_security;

GRANT DELETE ON public.auth_attempt_buckets, public.sessions TO sp_security;

GRANT INSERT ON public.security_audit TO sp_security;
GRANT SELECT (
    id, occurred_at, operation, result, reason, actor_id, target_id, request_id
) ON public.security_audit TO sp_security;

-- +goose Down
DROP TABLE public.enrollment_attempts;
DROP TABLE public.onboarding_tokens;
DROP TABLE public.auth_attempt_buckets;
DROP TABLE public.auth_rate_policies;
DROP TABLE public.recovery_attempts;
DROP TABLE public.security_audit;
DROP TABLE public.recovery_codes;
DROP TABLE public.mfa_totp;
DROP TABLE public.security_state;
DROP TABLE public.session_policy;
DROP TABLE public.sessions;
DROP TABLE public.users;
DROP FUNCTION public.guard_security_state();
DROP FUNCTION public.guard_security_audit();
DROP FUNCTION public.guard_user_activation();
