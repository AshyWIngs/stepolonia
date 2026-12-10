// Package database contains one-shot schema and language-catalog tools.
package database

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"stepolonia/apps/api/internal/database/migrations"
)

func Open(cfg *pgx.ConnConfig) *sql.DB {
	db := stdlib.OpenDB(*cfg)
	db.SetMaxOpenConns(2)
	db.SetMaxIdleConns(1)
	return db
}

func Provider(db *sql.DB) (*goose.Provider, error) {
	return migrations.Provider(db)
}

// PrepareRoles is explicit cluster bootstrap. Roles deliberately survive down:
// dropping cluster-wide roles in a database migration could affect other DBs.
func PrepareRoles(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, name := range []string{"sp_publisher", "sp_language_importer", "sp_security"} {
		var safe bool
		err := tx.QueryRowContext(ctx, `SELECT NOT (r.rolcanlogin OR r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_auth_members WHERE member=r.oid)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_database WHERE datdba=r.oid)
 FROM pg_catalog.pg_roles r WHERE r.rolname=$1`, name).Scan(&safe)
		if err == sql.ErrNoRows {
			_, err = tx.ExecContext(ctx, "CREATE ROLE "+pgx.Identifier{name}.Sanitize()+" NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS")
		} else if err == nil && !safe {
			return fmt.Errorf("role %s has incompatible privileges", name)
		}
		if err != nil {
			return err
		}
	}
	return tx.Commit()
}

// CheckRuntime rejects privileged runtime roles before schema changes.
func CheckRuntime(ctx context.Context, db *sql.DB, name string) error {
	if name == "" {
		return fmt.Errorf("RUNTIME_DB_USER is required")
	}
	var safe bool
	err := db.QueryRowContext(ctx, `SELECT NOT (r.rolsuper OR r.rolcreatedb OR r.rolcreaterole OR r.rolreplication OR r.rolbypassrls)
 AND r.oid <> (SELECT datdba FROM pg_catalog.pg_database WHERE datname=current_database())
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_auth_members WHERE member=r.oid)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_default_acl d
 CROSS JOIN LATERAL pg_catalog.aclexplode(d.defaclacl) a
 WHERE d.defaclrole=current_user::regrole AND d.defaclnamespace IN (0,'public'::regnamespace::oid)
 AND ((d.defaclobjtype='r' AND a.grantee IN (0,r.oid))
 OR (d.defaclobjtype='f' AND a.grantee=r.oid AND a.privilege_type='EXECUTE')))
 AND NOT pg_catalog.has_database_privilege(r.oid,current_database(),'CREATE,TEMP')
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_class WHERE relowner=r.oid)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_proc WHERE proowner=r.oid)
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_proc p
 WHERE p.pronamespace='public'::regnamespace AND p.proname IN ('lock_languages','ui_placeholders','valid_slug_rule','guard_site_child','guard_site_revision','guard_site_state')
 AND pg_catalog.has_function_privilege(r.oid,p.oid,'EXECUTE'))
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_namespace WHERE
 pg_catalog.has_schema_privilege(r.oid,oid,'CREATE') AND nspname NOT LIKE 'pg_temp_%' AND nspname NOT LIKE 'pg_toast_temp_%')
 AND NOT EXISTS (SELECT 1 FROM pg_catalog.pg_namespace WHERE nspowner=r.oid
 AND nspname NOT LIKE 'pg_temp_%' AND nspname NOT LIKE 'pg_toast_temp_%')
 FROM pg_catalog.pg_roles r WHERE r.rolname=$1`, name).Scan(&safe)
	if err != nil {
		return err
	}
	if !safe {
		return fmt.Errorf("the runtime role must be a distinct unprivileged role")
	}
	return nil
}

// GrantRuntime limits the runtime role to the public read model.
func GrantRuntime(ctx context.Context, db *sql.DB, name string) error {
	if err := CheckRuntime(ctx, db, name); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	role := pgx.Identifier{name}.Sanitize()
	for _, query := range []string{
		"GRANT USAGE ON SCHEMA public TO " + role,
		"REVOKE ALL ON ALL TABLES IN SCHEMA public FROM " + role,
		"REVOKE ALL ON ALL FUNCTIONS IN SCHEMA public FROM " + role,
		"GRANT SELECT ON public.public_composition_relations,public.public_presentations,public.public_presentation_fields,public.public_presentation_choices,public.public_presentation_sources TO " + role,
		"GRANT SELECT ON public.public_home_material,public.public_home_layout,public.public_home_section_limits,public.public_home_direct_pins,public.public_content_feed TO " + role,
		"GRANT SELECT ON public.public_languages, public.public_content_types, public.public_content_items, public.public_content_routes, public.public_content_relations, public.public_content_images, public.public_site, public.public_ui_languages, public.public_ui_messages, public.public_slug_rules, public.public_language_flags, public.public_home_intro, public.public_home_section_order, public.public_home_curation, public.public_content_publication_metadata,public.public_content_system_fields TO " + role,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	var forbidden bool
	err = tx.QueryRowContext(ctx, `SELECT
 pg_catalog.has_database_privilege($1,current_database(),'CREATE,TEMP') OR
 pg_catalog.has_schema_privilege($1,'public','CREATE') OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_class c WHERE c.relnamespace='public'::regnamespace AND
 ((c.relkind='r' AND (pg_catalog.has_table_privilege($1,c.oid,'SELECT,INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') OR pg_catalog.has_any_column_privilege($1,c.oid,'SELECT,INSERT,UPDATE,REFERENCES')))
 OR (c.relkind='v' AND (pg_catalog.has_table_privilege($1,c.oid,'INSERT,UPDATE,DELETE,TRUNCATE,REFERENCES,TRIGGER') OR pg_catalog.has_any_column_privilege($1,c.oid,'INSERT,UPDATE,REFERENCES'))))) OR
 EXISTS(SELECT 1 FROM pg_catalog.pg_proc p WHERE p.pronamespace='public'::regnamespace AND pg_catalog.has_function_privilege($1,p.oid,'EXECUTE'))`, name).Scan(&forbidden)
	if err != nil {
		return err
	}
	if forbidden {
		return fmt.Errorf("runtime role inherits forbidden application privileges")
	}
	return tx.Commit()
}
