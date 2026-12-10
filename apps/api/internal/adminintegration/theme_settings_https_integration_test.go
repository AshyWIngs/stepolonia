package adminintegration

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/identity"
	"stepolonia/apps/api/internal/siteconfig"
)

const themeLibraryEndpoint = settingsEndpoint + "/themes"
const themePublicationEndpoint = settingsEndpoint + "/theme-publication"
const invalidThemeProblem = "invalid_site_theme"

type saveThemeCommand struct {
	ID              string                             `json:"id,omitempty"`
	ExpectedVersion string                             `json:"expected_version,omitempty"`
	Name            string                             `json:"name"`
	Configuration   siteconfig.ThemeDraftConfiguration `json:"configuration"`
}

type publishThemeCommand struct {
	ExpectedVersion string `json:"expected_version"`
	ThemeID         string `json:"theme_id,omitempty"`
	ThemeVersion    string `json:"theme_version,omitempty"`
}

func TestAdminThemePublicationHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	otherInstallation, _, _ := bootstrapFixture(t)
	publishTestSiteCatalog(t, otherInstallation)
	otherPublication := readOtherInstallationTheme(t, otherInstallation)

	initial := f.public(t, "en")
	library := readThemeLibrary(t, f)
	if library.Version == "" || library.Published != nil || library.Themes == nil || len(library.Themes) != 0 {
		t.Fatalf("unexpected initial theme library: %+v", library)
	}
	assertPublicTheme(t, f, nil)
	saved := createThemeDraftForPublication(t, f, library.Version)
	initialTheme := saved.Configuration
	assertPublicSettingsUnchanged(t, f, initial)
	assertPublicTheme(t, f, nil)

	firstPublish := publishThemeCommand{library.Version, saved.ID, saved.Version}
	f.request(t, f.manager, http.MethodPost, themePublicationEndpoint, marshalScopedSettings(t, firstPublish), http.StatusOK)
	active, published := checkFirstThemePublication(t, f, saved, library.Version, initial)
	if readOtherInstallationTheme(t, otherInstallation) != otherPublication {
		t.Fatal("theme publication changed the second installation's public revision")
	}

	edit := saveThemeCommand{saved.ID, saved.Version, "Nowy wygląd", initialTheme}
	edit.Configuration.Light.Link = "#762e57"
	revised := saveTheme(t, f, edit)
	if revised.ID != saved.ID || revised.Version == saved.Version || revised.Configuration != edit.Configuration {
		t.Fatalf("editing did not store a new version of the existing theme: %+v", revised)
	}
	assertThemeConflict(t, f, themeLibraryEndpoint, edit)
	assertThemeConflict(t, f, themePublicationEndpoint, firstPublish)
	assertThemeConflict(t, f, themePublicationEndpoint, publishThemeCommand{active.Version, saved.ID, saved.Version})
	assertPublicSettingsUnchanged(t, f, published)
	assertPublicTheme(t, f, &initialTheme.ThemeConfiguration)
	assertSavedAndPublishedThemes(t, f, revised, active.Version, saved)

	checkThemeSurvivesSettingsPublication(t, f, initialTheme.ThemeConfiguration)
	f.request(t, f.manager, http.MethodPost, themePublicationEndpoint, marshalScopedSettings(t, publishThemeCommand{active.Version, revised.ID, revised.Version}), http.StatusOK)
	assertPublicTheme(t, f, &edit.Configuration.ThemeConfiguration)
	f.request(t, f.manager, http.MethodPost, themePublicationEndpoint, marshalScopedSettings(t, publishThemeCommand{ExpectedVersion: readThemeLibrary(t, f).Version}), http.StatusOK)
	assertPublicTheme(t, f, nil)
	fallback := readThemeLibrary(t, f)
	if fallback.Published != nil || len(fallback.Themes) != 1 || fallback.Themes[0] != revised {
		t.Fatalf("restoring the built-in appearance changed the saved theme: %+v", fallback)
	}
	assertSettingsSuccessAudit(t, f.owner, 2, 5)
}

func checkFirstThemePublication(t *testing.T, f settingsHTTPFixture, saved siteconfig.ThemeRecord, previousVersion string, initial siteconfig.Publication) (siteconfig.ThemeLibrary, siteconfig.Publication) {
	t.Helper()
	assertPublicTheme(t, f, &saved.Configuration.ThemeConfiguration)
	active := readThemeLibrary(t, f)
	if active.Version == previousVersion || active.Published == nil || *active.Published != saved {
		t.Fatalf("publication did not expose the saved theme snapshot: %+v", active)
	}
	published := f.public(t, "de")
	if published.Version == initial.Version || published.Language.Code != "en" || !maps.Equal(published.Messages, initial.Messages) || published.Settings != initial.Settings {
		t.Fatal("theme publication changed portal settings or the fallback catalog")
	}
	return active, published
}

func readOtherInstallationTheme(t *testing.T, db *sql.DB) string {
	t.Helper()
	var publicationID string
	var builtIn bool
	var drafts int
	requireNoError(t, db.QueryRow(`SELECT id::text, theme IS NULL, (SELECT count(*) FROM public.site_themes) FROM public.public_site`).Scan(&publicationID, &builtIn, &drafts))
	if !builtIn || drafts != 0 {
		t.Fatal("the second installation contains a custom theme")
	}
	return publicationID
}

func assertSavedAndPublishedThemes(t *testing.T, f settingsHTTPFixture, draft siteconfig.ThemeRecord, version string, published siteconfig.ThemeRecord) {
	t.Helper()
	library := readThemeLibrary(t, f)
	if library.Version != version || len(library.Themes) != 1 || library.Themes[0] != draft {
		t.Fatalf("unexpected saved theme or version: %+v", library)
	}
	if library.Published == nil || *library.Published != published {
		t.Fatalf("unexpected published theme: %+v", library.Published)
	}
}

func createThemeDraftForPublication(t *testing.T, f settingsHTTPFixture, publicationVersion string) siteconfig.ThemeRecord {
	t.Helper()
	configuration := siteconfig.ThemeDraftConfiguration{ThemeConfiguration: siteconfig.ThemeConfiguration{
		Layout: "classic",
		Light:  siteconfig.ThemePalette{Background: "#f9f5ec", Surface: "#fffdf8", Text: "#152336", Muted: "#364861", Border: "#63778d", Link: "#8b1734"},
		Dark:   siteconfig.ThemePalette{Background: "#182436", Surface: "#202d40", Text: "#f5f8fb", Muted: "#c4d2e4", Border: "#8296ab", Link: "#ffc3a1"},
	}}
	create := saveThemeCommand{Name: "Dom Polonii", Configuration: configuration}
	assertThemeWriteDenials(t, f, create, publishThemeCommand{ExpectedVersion: publicationVersion})
	assertSettingsSuccessAudit(t, f.owner, 0, 0)

	saved := saveTheme(t, f, create)
	if saved.ID == "" || saved.Version == "" || saved.Name != create.Name || saved.Configuration != configuration {
		t.Fatalf("unexpected theme creation: %+v", saved)
	}
	create.Name = strings.ToUpper(create.Name)
	duplicate := f.request(t, f.manager, http.MethodPost, themeLibraryEndpoint, marshalScopedSettings(t, create), http.StatusConflict)
	assertPublicationProblem(t, duplicate, "site_theme_name_in_use")
	draft := readThemeLibrary(t, f)
	if draft.Version != publicationVersion || draft.Published != nil || len(draft.Themes) != 1 || draft.Themes[0] != saved {
		t.Fatalf("saving did not persist only the theme draft: %+v", draft)
	}
	return saved
}

func readThemeLibrary(t *testing.T, f settingsHTTPFixture) siteconfig.ThemeLibrary {
	t.Helper()
	var library siteconfig.ThemeLibrary
	body := f.request(t, f.manager, http.MethodGet, themeLibraryEndpoint, "", http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(body), &library))
	return library
}

func saveTheme(t *testing.T, f settingsHTTPFixture, command saveThemeCommand) siteconfig.ThemeRecord {
	t.Helper()
	var saved siteconfig.ThemeRecord
	body := f.request(t, f.manager, http.MethodPost, themeLibraryEndpoint, marshalScopedSettings(t, command), http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(body), &saved))
	return saved
}

func assertPublicTheme(t *testing.T, f settingsHTTPFixture, expected *siteconfig.ThemeConfiguration) {
	t.Helper()
	public := readSettingsPublication[struct {
		Theme json.RawMessage `json:"theme"`
	}](t, f.server, "/api/v1/site?lang=en")
	if expected == nil {
		if len(public.Theme) != 0 {
			t.Fatalf("built-in appearance should omit theme, got %s", public.Theme)
		}
		return
	}
	var observed siteconfig.ThemeConfiguration
	decoder := json.NewDecoder(bytes.NewReader(public.Theme))
	decoder.DisallowUnknownFields()
	requireNoError(t, decoder.Decode(&observed))
	if observed != *expected {
		t.Fatalf("public theme = %+v, want %+v", observed, *expected)
	}
}

func assertThemeWriteDenials(t *testing.T, f settingsHTTPFixture, save saveThemeCommand, publish publishThemeCommand) {
	t.Helper()
	f.request(t, identity.AuthRequest{}, http.MethodGet, themeLibraryEndpoint, "", http.StatusUnauthorized)
	f.request(t, f.withoutGrant, http.MethodGet, themeLibraryEndpoint, "", http.StatusForbidden)
	noCSRF := f.manager
	noCSRF.CSRF = ""
	for _, mutation := range []struct{ path, body string }{
		{themeLibraryEndpoint, marshalScopedSettings(t, save)},
		{themePublicationEndpoint, marshalScopedSettings(t, publish)},
	} {
		f.request(t, f.withoutGrant, http.MethodPost, mutation.path, mutation.body, http.StatusForbidden)
		csrfFailure := f.request(t, noCSRF, http.MethodPost, mutation.path, mutation.body, http.StatusForbidden)
		assertPublicationProblem(t, csrfFailure, "csrf_failed")
	}
	save.Configuration.Light.Muted = save.Configuration.Light.Background
	rejected := f.request(t, f.manager, http.MethodPost, themeLibraryEndpoint, marshalScopedSettings(t, save), http.StatusBadRequest)
	assertPublicationProblem(t, rejected, invalidThemeProblem)
}

func assertThemeConflict(t *testing.T, f settingsHTTPFixture, path string, input any) {
	t.Helper()
	rejected := f.request(t, f.manager, http.MethodPost, path, marshalScopedSettings(t, input), http.StatusConflict)
	assertPublicationProblem(t, rejected, settingsVersionConflictProblem)
}

func checkThemeSurvivesSettingsPublication(t *testing.T, f settingsHTTPFixture, expected siteconfig.ThemeConfiguration) {
	t.Helper()
	editable := f.editable(t)
	const accent = "#734e67"
	f.request(t, f.manager, http.MethodPost, settingsEndpoint+"/appearance", marshalScopedSettings(t, appearanceCommand{editable.AppearanceVersion, accent}), http.StatusOK)
	assertPublicTheme(t, f, &expected)
	editable = f.editable(t)
	editable.Settings.Title = "Portal kulturalny"
	f.request(t, f.manager, http.MethodPut, applySettingsEndpoint, settingsSavePayload(t, editable), http.StatusOK)
	assertPublicTheme(t, f, &expected)
	if published := f.public(t, "en"); published.Settings.Title != editable.Settings.Title || published.Settings.Accent != accent {
		t.Fatal("theme workflow did not preserve published portal settings")
	}
}

func TestAdminBrandImagePublicationHTTPSIntegration(t *testing.T) {
	f := newSettingsHTTPFixture(t)
	const lightImage = "/api/v1/site/brand/light"
	const first = `<svg viewBox="0 0 40 20"><path d="M0 0H40V20Z" fill="#0b2545" /></svg>`
	const second = `<svg viewBox="0 0 40 20"><circle cx="10" cy="10" r="7" fill="#a30d2b" /></svg>`
	configuration := saveThemeCommand{Name: "Brand publication", Configuration: siteconfig.ThemeDraftConfiguration{
		ThemeConfiguration: siteconfig.ThemeConfiguration{
			Layout: "classic",
			Light:  siteconfig.ThemePalette{Background: "#fbfbfb", Surface: "#f5f7f9", Text: "#17243c", Muted: "#343f4e", Border: "#666666", Link: "#000066"},
			Dark:   siteconfig.ThemePalette{Background: "#0d141c", Surface: "#15202c", Text: "#f8fbfb", Muted: "#c5daee", Border: "#777777", Link: "#ddddff"},
		},
		LightLogoSVG: first,
	}}
	linked := configuration
	linked.Configuration.LightLogoSVG = ""
	linked.Configuration.LightLogo = "https://example.test/brand.svg"
	rejectedLink := f.request(t, f.manager, http.MethodPost, themeLibraryEndpoint, marshalScopedSettings(t, linked), http.StatusBadRequest)
	assertPublicationProblem(t, rejectedLink, invalidThemeProblem)
	unsafe := configuration
	unsafe.Configuration.LightLogoSVG = `<svg viewBox="0 0 40 20"><path d="M0 0H40V20Z" onload="unexpected()" /></svg>`
	rejected := f.request(t, f.manager, http.MethodPost, themeLibraryEndpoint, marshalScopedSettings(t, unsafe), http.StatusBadRequest)
	assertPublicationProblem(t, rejected, invalidThemeProblem)
	draft := saveTheme(t, f, configuration)
	f.request(t, identity.AuthRequest{}, http.MethodGet, lightImage, "", http.StatusNotFound)
	assertAdminThemeProjection(t, f, nil)
	publish := func(theme siteconfig.ThemeRecord) {
		t.Helper()
		f.request(t, f.manager, http.MethodPost, themePublicationEndpoint, marshalScopedSettings(t,
			publishThemeCommand{readThemeLibrary(t, f).Version, theme.ID, theme.Version}), http.StatusOK)
	}
	publish(draft)
	projected := configuration.Configuration.ThemeConfiguration
	projected.LightLogo = fmt.Sprintf("%s?v=%x", lightImage, sha256.Sum256([]byte(draft.Configuration.LightLogoSVG)))
	assertPublicTheme(t, f, &projected)
	assertAdminThemeProjection(t, f, &projected)

	configuration.ID, configuration.ExpectedVersion = draft.ID, draft.Version
	configuration.Configuration.LightLogoSVG = second
	revised := saveTheme(t, f, configuration)
	original := f.request(t, identity.AuthRequest{}, http.MethodGet, lightImage, "", http.StatusOK)
	if original != draft.Configuration.LightLogoSVG {
		t.Fatal("draft replacement modified the published image")
	}
	publish(revised)
	projected.LightLogo = fmt.Sprintf("%s?v=%x", lightImage, sha256.Sum256([]byte(revised.Configuration.LightLogoSVG)))
	assertAdminThemeProjection(t, f, &projected)
	if observed := f.request(t, identity.AuthRequest{}, http.MethodGet, projected.LightLogo, "", http.StatusOK); observed != revised.Configuration.LightLogoSVG {
		t.Fatal("the published URL did not return the replacement")
	}
	configuration.ExpectedVersion = revised.Version
	configuration.Configuration.LightLogoSVG = ""
	publish(saveTheme(t, f, configuration))
	f.request(t, identity.AuthRequest{}, http.MethodGet, lightImage, "", http.StatusNotFound)
	assertPublicTheme(t, f, &configuration.Configuration.ThemeConfiguration)
}

func assertAdminThemeProjection(t *testing.T, f settingsHTTPFixture, expected *siteconfig.ThemeConfiguration) {
	t.Helper()
	entry := readSettingsPublication[map[string]json.RawMessage](t, f.server, uiEntryEndpoint)
	var catalog map[string]json.RawMessage
	raw := f.request(t, f.manager, http.MethodGet, uiCatalogEndpoint, "", http.StatusOK)
	requireNoError(t, json.Unmarshal([]byte(raw), &catalog))
	for _, response := range []map[string]json.RawMessage{entry, catalog} {
		if expected == nil {
			if len(response["theme"]) != 0 {
				t.Fatal("built-in appearance should omit the administrative theme")
			}
			continue
		}
		var observed siteconfig.ThemeConfiguration
		decoder := json.NewDecoder(bytes.NewReader(response["theme"]))
		decoder.DisallowUnknownFields()
		requireNoError(t, decoder.Decode(&observed))
		if observed != *expected {
			t.Fatalf("administrative theme = %+v, want %+v", observed, *expected)
		}
	}
}
