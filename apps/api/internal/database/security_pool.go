package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5/stdlib"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

// CheckSecurity verifies the dedicated authentication login and effective privileges.
func CheckSecurity(ctx context.Context, db *sql.DB) error {
	return checkAdministrationLogin(ctx, db, false)
}

// NewDraftEditor verifies the dedicated Engine login before constructing the editor.
func NewDraftEditor(ctx context.Context, db *sql.DB, config identity.AuthConfig) (*content.DraftEditor, error) {
	if err := checkAdministrationLogin(ctx, db, true); err != nil {
		return nil, err
	}
	auth, err := identity.NewAuthService(db, config)
	if err != nil {
		return nil, err
	}
	if err := auth.CheckReady(ctx); err != nil {
		return nil, err
	}
	return content.NewDraftEditor(auth), nil
}

func checkAdministrationLogin(ctx context.Context, db *sql.DB, contentEditor bool) error {
	connection, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = connection.Close() }()
	var login string
	if err = connection.Raw(func(driver any) error {
		postgres, ok := driver.(*stdlib.Conn)
		if !ok {
			return fmt.Errorf("authentication pool requires the PostgreSQL driver")
		}
		login = postgres.Conn().Config().User
		return nil
	}); err != nil {
		return err
	}
	if err = checkSecurityConnection(ctx, connection, login, contentEditor); err != nil {
		return err
	}
	if err = connection.Close(); err != nil {
		return err
	}
	return checkSecurityDefinitions(ctx, db, contentEditor)
}

func checkSecurityConnection(ctx context.Context, connection *sql.Conn, login string, contentEditor bool) error {
	var safe bool
	err := connection.QueryRowContext(ctx, `WITH effective AS (
 SELECT c.oid,c.relname,p.privilege
 FROM pg_catalog.pg_class c
 CROSS JOIN unnest(ARRAY['SELECT','INSERT','UPDATE','DELETE','TRUNCATE','REFERENCES','TRIGGER']) p(privilege)
 WHERE c.relnamespace='public'::regnamespace AND c.relkind IN ('r','v')
 ), expected AS (
 SELECT e.*, CASE e.privilege
 WHEN 'SELECT' THEN e.relname IN ('users','roles','role_display_names','public_languages','user_roles','permission_operations','role_grants',
 'grant_fields','security_state','session_policy','auth_rate_policies','mfa_totp','recovery_codes','sessions','recovery_attempts','auth_attempt_buckets','onboarding_tokens','enrollment_attempts','content_item_assignments')
 WHEN 'INSERT' THEN e.relname IN ('sessions','recovery_attempts','auth_attempt_buckets','recovery_codes','security_audit','users','mfa_totp','onboarding_tokens','enrollment_attempts','role_grants','grant_fields','user_roles','content_item_assignments','role_display_names')
 WHEN 'UPDATE' THEN e.relname IN ('users','mfa_totp','recovery_codes','sessions','recovery_attempts','auth_attempt_buckets','onboarding_tokens','enrollment_attempts')
 WHEN 'DELETE' THEN e.relname IN ('auth_attempt_buckets','sessions','role_grants','grant_fields','user_roles','content_item_assignments','role_display_names')
 ELSE false END AS allowed FROM effective e
 ) SELECT
 current_user=session_user AND session_user=$1 AND r.rolcanlogin AND NOT (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls)
 AND r.oid<>(SELECT datdba FROM pg_catalog.pg_database WHERE datname=current_database())
 AND pg_catalog.pg_has_role(r.oid,'sp_security','USAGE')
 AND (NOT $2 OR EXISTS (SELECT 1 FROM pg_catalog.pg_roles p WHERE p.rolname='sp_publisher'
 AND pg_catalog.pg_has_role(r.oid,p.oid,'USAGE')
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_auth_members WHERE member=p.oid)
 AND NOT (p.rolcanlogin OR p.rolsuper OR p.rolcreatedb OR p.rolcreaterole OR p.rolreplication OR p.rolbypassrls)
 AND NOT pg_catalog.has_database_privilege(p.oid,current_database(),'CREATE,TEMP')
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_namespace n
 WHERE n.nspowner=p.oid OR pg_catalog.has_schema_privilege(p.oid,n.oid,'CREATE'))
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE relowner=p.oid)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_proc WHERE proowner=p.oid)))
 AND EXISTS (SELECT 1 FROM pg_catalog.pg_roles s WHERE s.rolname='sp_security'
 AND NOT (s.rolcanlogin OR s.rolsuper OR s.rolcreatedb OR s.rolcreaterole OR s.rolreplication OR s.rolbypassrls))
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_roles p WHERE p.oid<>r.oid
 AND p.rolname<>'sp_security' AND (NOT $2 OR p.rolname<>'sp_publisher') AND pg_catalog.pg_has_role(r.oid,p.oid,'MEMBER'))
 AND (NOT $2 OR NOT EXISTS (SELECT 1 FROM pg_catalog.pg_auth_members WHERE member=r.oid AND admin_option))
 AND NOT pg_catalog.has_database_privilege(r.oid,current_database(),'CREATE,TEMP')
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_namespace n
 WHERE n.nspowner=r.oid OR pg_catalog.has_schema_privilege(r.oid,n.oid,'CREATE'))
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE relowner=r.oid)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_proc WHERE proowner=r.oid)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_proc p WHERE p.pronamespace='public'::regnamespace
 AND pg_catalog.has_function_privilege(r.oid,p.oid,'EXECUTE')<>
 (p.oid='public.delete_archived_role(uuid,bigint)'::regprocedure
 OR $2 AND pg_catalog.has_function_privilege('sp_publisher',p.oid,'EXECUTE')))
 AND pg_catalog.has_schema_privilege(r.oid,'public','USAGE')
 AND NOT EXISTS (SELECT 1 FROM expected e WHERE
 pg_catalog.has_table_privilege(r.oid,e.oid,e.privilege)<>
 (e.allowed OR $2 AND pg_catalog.has_table_privilege('sp_publisher',e.oid,e.privilege)))
 AND NOT EXISTS (SELECT 1 FROM expected e
 JOIN pg_catalog.pg_attribute col ON col.attrelid=e.oid AND col.attnum>0 AND NOT col.attisdropped
 WHERE e.privilege IN ('SELECT','INSERT','UPDATE','REFERENCES') AND
 pg_catalog.has_column_privilege(r.oid,e.oid,col.attnum,e.privilege)<>
 (e.allowed OR $2 AND pg_catalog.has_column_privilege('sp_publisher',e.oid,col.attnum,e.privilege)
 OR e.privilege='INSERT' AND e.relname='roles'
    AND col.attname IN ('id','name','self_access_user_id','self_access_type_id')
 OR e.privilege='UPDATE' AND e.relname='roles' AND col.attname IN ('name','state','version')
 OR e.privilege='UPDATE' AND e.relname='role_display_names' AND col.attname='display_name'
 OR e.privilege='UPDATE' AND e.relname='session_policy' AND col.attname IN ('version','idle_timeout_minutes','absolute_timeout_hours')
 OR e.privilege='UPDATE' AND e.relname='auth_rate_policies'
    AND col.attname IN ('version','window_seconds','subject_attempts','ip_attempts','installation_attempts','hash_jobs')
 OR e.privilege='UPDATE' AND e.relname='content_items' AND col.attname='version'
 OR e.privilege='SELECT' AND (e.relname='content_types' AND col.attname IN ('id','key','display_name','display_names','enabled')
 OR e.relname='content_items' AND col.attname IN ('id','type_id','version')
 OR e.relname='content_fields' AND col.attname IN ('type_id','field_id','key')
 OR e.relname='security_audit' AND col.attname IN ('id','occurred_at','operation','result','reason','actor_id','target_id','request_id'))))
 FROM pg_catalog.pg_roles r WHERE r.rolname=current_user`, login, contentEditor).Scan(&safe)
	if err != nil {
		return fmt.Errorf("check authentication pool privileges: %w", err)
	}
	if !safe {
		if contentEditor {
			return fmt.Errorf("draft editor pool requires an isolated login inheriting only sp_security and sp_publisher")
		}
		return fmt.Errorf("authentication pool requires an isolated login inheriting only sp_security")
	}
	return nil
}

func checkSecurityDefinitions(ctx context.Context, db *sql.DB, contentEditor bool) error {
	contract, err := readSchemaContract()
	if err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SET LOCAL search_path=pg_catalog"); err != nil {
		return err
	}
	var safe bool
	err = tx.QueryRowContext(ctx, `SELECT current_setting('server_version_num')::int/10000=$1
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_class c WHERE c.relnamespace='public'::regnamespace
 AND (c.relowner<>(SELECT relowner FROM pg_catalog.pg_class WHERE oid='public.security_state'::regclass)
 OR c.relowner=current_user::regrole OR c.relrowsecurity OR c.relforcerowsecurity))
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_proc p WHERE p.pronamespace='public'::regnamespace
 AND p.proowner<>(SELECT relowner FROM pg_catalog.pg_class WHERE oid='public.security_state'::regclass))
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_trigger t JOIN pg_catalog.pg_class c ON c.oid=t.tgrelid
 WHERE c.relnamespace='public'::regnamespace AND NOT t.tgisinternal AND t.tgenabled<>'O')`, contract.PostgresMajor).Scan(&safe)
	if err != nil {
		return fmt.Errorf("check authentication schema metadata: %w", err)
	}
	if !safe {
		return fmt.Errorf("authentication schema ownership or guards drifted")
	}
	if contentEditor {
		if err := checkAdministrationPrivileges(ctx, tx); err != nil {
			return err
		}
	}
	return checkSchemaDefinitions(ctx, tx, contract.definitions())
}
