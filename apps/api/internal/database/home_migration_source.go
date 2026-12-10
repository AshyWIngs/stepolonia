package database

import (
	"context"
	"database/sql"
	"errors"
)

// The previous homepage installation and a clean ten-domain migration share
// this PostgreSQL 18 catalog, including function bodies, ACLs and triggers.
const previousHomeCatalog = "07b1561d737f715b90b2e58d083285689525ffe76d97d91f08735d62c63ddb0b"

func checkMigrationSource(ctx context.Context, db *sql.DB) error {
	version, err := readMigrationVersion(ctx, db)
	if err != nil {
		return err
	}
	fingerprint := previousHomeCatalog
	switch version {
	case orderedRelationsDomainVersion:
		// Importing existing selections changes data without changing the ordered-relations catalog.
		if err := checkAdministrationDefaultPrivileges(ctx, db); err != nil {
			return err
		}
		return checkDefinitions(ctx, db, version)
	case previousHomeDomainVersion:
	case previousPresentationDomainVersion:
		fingerprint = "8b3bbf5ec991ee7f0a9d5e0e7da57fb5556d0b98fc68b6dcee0a05e5a19c1a62"
	default:
		return CheckSchema(ctx, db)
	}
	if err := checkAdministrationDefaultPrivileges(ctx, db); err != nil {
		return err
	}
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, catalogSearchPath); err != nil {
		return err
	}
	if err := checkSchemaMetadata(ctx, tx); err != nil {
		return err
	}
	if err := checkAdministrationPrivileges(ctx, tx); err != nil {
		return err
	}
	var matches bool
	err = tx.QueryRowContext(ctx, `WITH defs(category,name,value) AS (`+schemaDefinitionsQuery+`)
 SELECT current_setting('server_version_num')::int/10000=18 AND encode(sha256(convert_to(
 string_agg(jsonb_build_array(category,name,btrim(value))::text,E'\n' ORDER BY category COLLATE "C",name COLLATE "C"),'UTF8')),'hex')=$1
 FROM defs`, fingerprint).Scan(&matches)
	if err != nil {
		return err
	}
	if !matches {
		return errors.New("unexpected source schema; migration stopped before DDL")
	}
	return tx.Commit()
}
