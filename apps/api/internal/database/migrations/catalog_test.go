package migrations

import (
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
)

func TestUICatalogAssembly(t *testing.T) {
	files := fstest.MapFS{
		initialSettingsMigration:   {Data: []byte("start\n" + uiCatalogMarker + "\nend\n")},
		homePreviewMigration:       {Data: []byte("start\n" + uiCatalogUpdateMarker + "\nend\n")},
		homeCurationMigration:      {Data: []byte("start\n" + uiCatalogUpdateMarker + "\nend\n")},
		uiCatalogUpdateSQL:         {Data: []byte("update\n" + uiCatalogMarker + "\n")},
		homePreviewCatalog:         {Data: []byte("preview\n")},
		homeCurationCatalog:        {Data: []byte("curation\n")},
		"ui_catalogs/settings.txt": {Data: []byte("settings\n")},
		"ui_catalogs/public.txt":   {Data: []byte("public\n")},
	}
	initial, err := withUICatalog(files, initialSettingsMigration, initialCatalogPattern)
	if err != nil {
		t.Fatal(err)
	}
	assembled, err := withUICatalog(initial, homePreviewMigration, homePreviewCatalog)
	if err != nil {
		t.Fatal(err)
	}
	assembled, err = withUICatalog(assembled, homeCurationMigration, homeCurationCatalog)
	if err != nil {
		t.Fatal(err)
	}
	if err := fstest.TestFS(assembled, initialSettingsMigration, homePreviewMigration, homeCurationMigration); err != nil {
		t.Fatal(err)
	}
	got, err := fs.ReadFile(assembled, initialSettingsMigration)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "start\npublic\n\nsettings\nend\n" {
		t.Fatal("initial migration must include only the initial catalogs in path order")
	}
	got, err = fs.ReadFile(assembled, homePreviewMigration)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "start\nupdate\npreview\nend\n" {
		t.Fatal("preview migration must include only its catalog update")
	}
	got, err = fs.ReadFile(assembled, homeCurationMigration)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "start\nupdate\ncuration\nend\n" {
		t.Fatal("curation migration must include only its catalog update")
	}
}

func TestUICatalogRejectsBrokenSources(t *testing.T) {
	for _, input := range []struct {
		name     string
		template string
		fragment string
	}{
		{"missing marker", "start\nend", "public"},
		{"duplicate marker", strings.Repeat(uiCatalogMarker, 2), "public"},
		{"missing fragment", uiCatalogMarker, ""},
		{"whitespace fragment", uiCatalogMarker, "\n \n"},
		{"Goose annotation", uiCatalogMarker, "public\n --  +goose Down"},
		{"catalog delimiter", uiCatalogMarker, "public\n$catalog$"},
		{"SQL block delimiter", uiCatalogMarker, "public\n$$"},
	} {
		t.Run(input.name, func(t *testing.T) {
			files := fstest.MapFS{initialSettingsMigration: {Data: []byte(input.template)}}
			if input.fragment != "" {
				files["ui_catalogs/public.txt"] = &fstest.MapFile{Data: []byte(input.fragment)}
			}
			if _, err := withUICatalog(files, initialSettingsMigration, initialCatalogPattern); err == nil {
				t.Fatal("invalid embedded source was accepted")
			}
		})
	}
}
