// Package migrations owns the filesystem supplied to the Goose migration provider.
package migrations

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/pressly/goose/v3"
)

//go:embed *.sql ui_catalogs/*.txt ui_catalogs/updates/*.txt ui_catalogs/updates/apply.sql
var sources embed.FS

func Provider(db *sql.DB) (*goose.Provider, error) {
	var files fs.FS = sources
	for _, source := range []struct{ migration, catalogs string }{
		{initialSettingsMigration, initialCatalogPattern},
		{homePreviewMigration, homePreviewCatalog},
		{homeCurationMigration, homeCurationCatalog},
		{publicationMetadataMigration, publicationMetadataCatalog},
		{"00015_author_profiles.sql", "ui_catalogs/updates/display_*.txt"},
		{"00017_translation_anonymity.sql", "ui_catalogs/updates/translation_anonymity.txt"},
	} {
		assembled, err := withUICatalog(files, source.migration, source.catalogs)
		if err != nil {
			return nil, err
		}
		files = assembled
	}
	return goose.NewProvider(goose.DialectPostgres, db, files)
}

const (
	initialSettingsMigration     = "00007_initial_site_settings.sql"
	initialCatalogPattern        = "ui_catalogs/*.txt"
	homePreviewMigration         = "00010_portal_home_preview_catalog.sql"
	homePreviewCatalog           = "ui_catalogs/updates/portal_home_preview.txt"
	homeCurationMigration        = "00013_portal_home_curation_catalog.sql"
	homeCurationCatalog          = "ui_catalogs/updates/portal_home_curation.txt"
	publicationMetadataMigration = "00014_content_publication_metadata.sql"
	publicationMetadataCatalog   = "ui_catalogs/updates/content_publication_metadata.txt"
	uiCatalogMarker              = "<embedded UI catalog>"
	uiCatalogUpdateMarker        = "-- <embedded UI catalog update>"
	uiCatalogUpdateSQL           = "ui_catalogs/updates/apply.sql"
)

func withUICatalog(files fs.FS, migration, pattern string) (fs.FS, error) {
	template, err := fs.ReadFile(files, migration)
	if err != nil {
		return nil, err
	}
	sql, err := expandCatalogUpdate(files, string(template))
	if err != nil {
		return nil, err
	}
	if strings.Count(sql, uiCatalogMarker) != 1 {
		return nil, fmt.Errorf("%s requires one embedded UI catalog marker", migration)
	}

	catalog, err := readUICatalog(files, pattern)
	if err != nil {
		return nil, err
	}
	info, err := fs.Stat(files, migration)
	if err != nil {
		return nil, err
	}
	sql = strings.Replace(sql, uiCatalogMarker, catalog, 1)
	return catalogMigrationFS{
		FS:        files,
		migration: migration,
		sql:       sql,
		info:      catalogMigrationInfo{FileInfo: info, size: int64(len(sql))},
	}, nil
}

func expandCatalogUpdate(files fs.FS, sql string) (string, error) {
	switch strings.Count(sql, uiCatalogUpdateMarker) {
	case 0:
		return sql, nil
	case 1:
		update, err := fs.ReadFile(files, uiCatalogUpdateSQL)
		if err != nil {
			return "", err
		}
		return strings.Replace(sql, uiCatalogUpdateMarker, strings.TrimSuffix(string(update), "\n"), 1), nil
	default:
		return "", fmt.Errorf("repeated UI catalog update marker")
	}
}

func readUICatalog(files fs.FS, pattern string) (string, error) {
	paths, err := fs.Glob(files, pattern)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", fmt.Errorf("UI catalog files are missing for %s", pattern)
	}
	fragments := make([]string, 0, len(paths))
	for _, path := range paths {
		data, err := fs.ReadFile(files, path)
		if err != nil {
			return "", err
		}
		fragment := strings.Trim(string(data), "\n")
		if strings.TrimSpace(fragment) == "" || hasMigrationDelimiters(fragment) {
			return "", fmt.Errorf("invalid UI catalog file %s", path)
		}
		fragments = append(fragments, fragment)
	}
	return strings.Join(fragments, "\n\n"), nil
}

func hasMigrationDelimiters(fragment string) bool {
	if strings.Contains(fragment, "$catalog$") || strings.Contains(fragment, "$$") {
		return true
	}
	for line := range strings.SplitSeq(fragment, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") && strings.Contains(line, "+goose") {
			return true
		}
	}
	return false
}

// Goose parses each template with its embedded catalog as a single SQL migration.
type catalogMigrationFS struct {
	fs.FS
	migration string
	sql       string
	info      fs.FileInfo
}

func (files catalogMigrationFS) Open(name string) (fs.File, error) {
	if name == files.migration {
		return catalogMigrationFile{
			Reader: strings.NewReader(files.sql),
			info:   files.info,
		}, nil
	}
	file, err := files.FS.Open(name)
	if err != nil || name != "." {
		return file, err
	}
	if dir, ok := file.(fs.ReadDirFile); ok {
		return catalogMigrationDir{ReadDirFile: dir, info: files.info}, nil
	}
	return file, nil
}

type catalogMigrationDir struct {
	fs.ReadDirFile
	info fs.FileInfo
}

func (d catalogMigrationDir) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := d.ReadDirFile.ReadDir(n)
	for i, entry := range entries {
		if entry.Name() == d.info.Name() {
			entries[i] = fs.FileInfoToDirEntry(d.info)
		}
	}
	return entries, err
}

type catalogMigrationFile struct {
	*strings.Reader
	info fs.FileInfo
}

func (f catalogMigrationFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (catalogMigrationFile) Close() error                 { return nil }

type catalogMigrationInfo struct {
	fs.FileInfo
	size int64
}

func (i catalogMigrationInfo) Size() int64 { return i.size }
