package adminhttp

import (
	"context"
	"database/sql"
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/identity"
	"stepolonia/apps/api/internal/siteconfig"
)

const (
	themesPath             = settingsPath + "/themes"
	themePublicationPath   = settingsPath + "/theme-publication"
	readThemesOperation    = "settingsReadThemes"
	saveThemeOperation     = "settingsSaveTheme"
	publishThemeOperation  = "settingsPublishTheme"
	themeLibrarySchemaName = "InstallationThemeLibrary"
	themeRecordSchemaName  = "InstallationTheme"
)

type themeSaveInput struct {
	ID              string                             `json:"id,omitempty" format:"uuid" doc:"Omit to create a new theme."`
	ExpectedVersion string                             `json:"expected_version,omitempty" format:"uuid" doc:"Required when editing an existing theme."`
	Name            string                             `json:"name" minLength:"1" maxLength:"80"`
	Configuration   siteconfig.ThemeDraftConfiguration `json:"configuration"`
}

type themePublishInput struct {
	ExpectedVersion string `json:"expected_version" pattern:"^[0-9a-f]{64}$" doc:"Current version of the published selection from the theme library."`
	ThemeID         string `json:"theme_id,omitempty" format:"uuid" doc:"Omit with theme_version to publish the built-in appearance."`
	ThemeVersion    string `json:"theme_version,omitempty" format:"uuid" doc:"Saved version of the theme to publish."`
}

func (h *handler) serveThemeSettings(ctx context.Context, w http.ResponseWriter, r *http.Request, rt route, req identity.AuthRequest) {
	if rt.operationID == readThemesOperation {
		if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
			writeError(w, identity.ErrValidation)
			return
		}
		var library siteconfig.ThemeLibrary
		err := h.settings.ReadSiteSettings(ctx, req, func(ctx context.Context, tx *sql.Tx) error {
			var err error
			library, err = siteconfig.ReadThemeLibrary(ctx, tx)
			return settingsCommandError(err)
		})
		if err != nil {
			writeSettingsError(w, err)
			return
		}
		respond(w, library)
		return
	}
	raw, code, status := readJSONBody(w, r, settingsRequestLimit(rt))
	if code != "" {
		problem(w, status, code)
		return
	}
	if rt.operationID == saveThemeOperation {
		h.saveTheme(ctx, w, req, raw)
		return
	}
	var input themePublishInput
	if !decodeClosedCommand(raw, themePublishSchema, &input) {
		writeError(w, identity.ErrValidation)
		return
	}
	var saved siteconfig.ScopedPublication
	err := h.settings.ApplySiteSettings(ctx, req, func(ctx context.Context, tx *sql.Tx) error {
		var err error
		saved, err = siteconfig.PublishThemeTx(ctx, tx, input.ExpectedVersion, input.ThemeID, input.ThemeVersion)
		return settingsCommandError(err)
	})
	if err != nil {
		writeSettingsError(w, err)
		return
	}
	respond(w, scopedSettingsReceipt{settingsVersion{saved.Version}, saved.PreviousVersion, saved.PublicationID, saved.ScopeVersion})
}

func (h *handler) saveTheme(ctx context.Context, w http.ResponseWriter, req identity.AuthRequest, raw []byte) {
	var input themeSaveInput
	if !decodeClosedCommand(raw, themeSaveSchema, &input) {
		writeError(w, identity.ErrValidation)
		return
	}
	var saved siteconfig.ThemeRecord
	err := h.settings.SaveSiteTheme(ctx, req, func(ctx context.Context, tx *sql.Tx) error {
		var err error
		saved, err = siteconfig.SaveThemeTx(ctx, tx, input.ID, input.ExpectedVersion, input.Name, input.Configuration)
		return settingsCommandError(err)
	})
	if err != nil {
		writeSettingsError(w, err)
		return
	}
	respond(w, saved)
}

var exampleTheme = siteconfig.ThemeRecord{
	ID: exampleUUID, Version: exampleUUID, Name: "Editorial",
	Configuration: siteconfig.ThemeDraftConfiguration{ThemeConfiguration: siteconfig.ThemeConfiguration{
		Layout: "editorial",
		Light:  siteconfig.ThemePalette{Background: "#f5f7f8", Surface: "#ffffff", Text: "#0b2545", Muted: "#475569", Border: "#7f92a7", Link: "#a30d2b"},
		Dark:   siteconfig.ThemePalette{Background: "#101f2e", Surface: "#182b3b", Text: "#f5f7f8", Muted: "#b8c7d6", Border: "#7790a4", Link: "#ff8ca2"},
	}},
}

func themeConfigurationSchema() *huma.Schema {
	return themeSchema("Registered layout, color roles, and optional static SVG uploads. Set an image by uploading static SVG in its slot.", exampleTheme.Configuration)
}

func themeSchema(description string, configuration any) *huma.Schema {
	schema := responseDTOSchema(description, configuration)
	for _, mode := range []string{"light", "dark"} {
		registry := huma.NewMapRegistry(schemaPrefix, huma.DefaultSchemaNamer)
		schema.Properties[mode] = huma.SchemaFromType(registry, reflect.TypeFor[siteconfig.ThemePalette]())
		schema.Properties[mode].AdditionalProperties = false
	}
	schema.AdditionalProperties = false
	schema.PrecomputeMessages()
	return schema
}

var themeSaveSchema = func() *huma.Schema {
	schema := responseDTOSchema("Save a theme draft without changing the public site. Supply both id and expected_version to edit a saved theme.", themeSaveInput{Name: exampleTheme.Name, Configuration: exampleTheme.Configuration})
	schema.Properties["configuration"] = themeConfigurationSchema()
	schema.AdditionalProperties = false
	schema.PrecomputeMessages()
	return schema
}()

var themePublishSchema = func() *huma.Schema {
	schema := responseDTOSchema("Publish a saved theme independently of other portal settings.", themePublishInput{
		ExpectedVersion: siteconfig.ScopeVersion(""), ThemeID: exampleTheme.ID, ThemeVersion: exampleTheme.Version,
	})
	schema.AdditionalProperties = false
	schema.PrecomputeMessages()
	return schema
}()

func addThemeSchemas(schemas map[string]*huma.Schema) {
	record := responseDTOSchema("Editable installation theme with the version required for a subsequent edit or publication.", exampleTheme)
	record.Properties["configuration"] = themeConfigurationSchema()
	schemas[themeRecordSchemaName] = record
	library := responseDTOSchema("Installation-local theme library and current public selection. An omitted published theme selects the built-in appearance.", siteconfig.ThemeLibrary{
		Themes: []siteconfig.ThemeRecord{exampleTheme}, Published: &exampleTheme, Version: siteconfig.ScopeVersion(""),
	})
	library.Properties["themes"].Items = schemaRef(themeRecordSchemaName)
	library.Properties["published"] = schemaRef(themeRecordSchemaName)
	schemas[themeLibrarySchemaName] = library
}
