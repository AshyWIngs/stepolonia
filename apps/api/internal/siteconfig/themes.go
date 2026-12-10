package siteconfig

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgconn"
	"stepolonia/apps/api/internal/staticsvg"
)

const (
	InvalidThemeCode   = "invalid_site_theme"
	ThemeNameInUseCode = "site_theme_name_in_use"
	BrandPath          = "/api/v1/site/brand/"
)

type ThemePalette struct {
	Background string `json:"background" pattern:"^#[0-9a-fA-F]{6}$" example:"#f5f7f8" doc:"Background color of the public page outside cards and controls."`
	Surface    string `json:"surface" pattern:"^#[0-9a-fA-F]{6}$" example:"#ffffff" doc:"Card and control background color."`
	Text       string `json:"text" pattern:"^#[0-9a-fA-F]{6}$" example:"#0b2545" doc:"Primary text color on the page and on cards."`
	Muted      string `json:"muted" pattern:"^#[0-9a-fA-F]{6}$" example:"#475569" doc:"Secondary text color for descriptions and metadata."`
	Border     string `json:"border" pattern:"^#[0-9a-fA-F]{6}$" example:"#7f92a7" doc:"Border and separator color."`
	Link       string `json:"link" pattern:"^#[0-9a-fA-F]{6}$" example:"#a30d2b" doc:"Link and keyboard focus color."`
}

type ThemeConfiguration struct {
	Layout    string       `json:"layout" enum:"classic,editorial" doc:"Registered public page layout."`
	Light     ThemePalette `json:"light" doc:"Colors applied in light mode or with a light system preference."`
	Dark      ThemePalette `json:"dark" doc:"Colors applied in dark mode or with a dark system preference."`
	LightLogo string       `json:"light_logo" maxLength:"2048" doc:"Published light logo URL. Leave empty in theme writes."`
	DarkLogo  string       `json:"dark_logo" maxLength:"2048" doc:"Published dark logo URL. Leave empty in theme writes."`
	Favicon   string       `json:"favicon" maxLength:"2048" doc:"Published favicon URL. Leave empty in theme writes."`
}

type ThemeDraftConfiguration struct {
	ThemeConfiguration
	LightLogoSVG string `json:"light_logo_svg,omitempty" maxLength:"196608" doc:"Uploaded static SVG for the light logo."`
	DarkLogoSVG  string `json:"dark_logo_svg,omitempty" maxLength:"196608" doc:"Uploaded static SVG for the dark logo."`
	FaviconSVG   string `json:"favicon_svg,omitempty" maxLength:"196608" doc:"Uploaded static SVG for the favicon."`
}

type ThemeRecord struct {
	ID            string                  `json:"id" format:"uuid"`
	Version       string                  `json:"version" format:"uuid"`
	Name          string                  `json:"name" minLength:"1" maxLength:"80"`
	Configuration ThemeDraftConfiguration `json:"configuration"`
}

type ThemeLibrary struct {
	Themes    []ThemeRecord `json:"themes" nullable:"false"`
	Published *ThemeRecord  `json:"published,omitempty"`
	Version   string        `json:"version" doc:"Version of the published theme selection, including the built-in appearance."`
}

func (theme *ThemeConfiguration) setPublishedBrandURLs(light, dark, favicon string) {
	for _, image := range []struct {
		version string
		slot    string
		url     *string
	}{
		{light, "light", &theme.LightLogo}, {dark, "dark", &theme.DarkLogo}, {favicon, "favicon", &theme.Favicon},
	} {
		if image.version != "" {
			*image.url = BrandPath + image.slot + "?v=" + image.version
		} else {
			*image.url = ""
		}
	}
}

// ReadBrand reads one SVG from the current published settings view.
func (r *Reader) ReadBrand(ctx context.Context, slot string) (string, error) {
	var key string
	switch slot {
	case "light":
		key = "light_logo_svg"
	case "dark":
		key = "dark_logo_svg"
	case "favicon":
		key = "favicon_svg"
	default:
		return "", nil
	}
	if r == nil || r.db == nil {
		return "", failure(503, unavailableCode)
	}
	var image string
	err := r.db.QueryRowContext(ctx, `SELECT coalesce(theme ->> $1::text, '') FROM public.public_site`, key).Scan(&image)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return image, dbError(err)
}

func relativeLuminance(color string) float64 {
	rgb, _ := strconv.ParseUint(color[1:], 16, 24)
	linear := func(channel uint64) float64 {
		value := float64(channel) / 255
		if value <= 0.04045 {
			return value / 12.92
		}
		return math.Pow((value+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(rgb>>16) + 0.7152*linear(rgb>>8&255) + 0.0722*linear(rgb&255)
}

func (p ThemePalette) valid() bool {
	for _, color := range []string{p.Background, p.Surface, p.Text, p.Muted, p.Border, p.Link} {
		if !accentValue.MatchString(color) {
			return false
		}
	}
	for _, background := range []string{p.Background, p.Surface} {
		b := relativeLuminance(background) + 0.05
		for _, color := range []string{p.Text, p.Muted, p.Link} {
			f := relativeLuminance(color) + 0.05
			if max(b, f)/min(b, f) < 4.5 {
				return false
			}
		}
	}
	return true
}

func (c ThemeConfiguration) valid() bool {
	return (c.Layout == "classic" || c.Layout == "editorial") && c.Light.valid() && c.Dark.valid() &&
		c.LightLogo == "" && c.DarkLogo == "" && c.Favicon == ""
}

func validThemeReference(id, version string) bool {
	return id == "" && version == "" || validUUID(id) && validUUID(version)
}

func ReadThemeLibrary(ctx context.Context, tx *sql.Tx) (ThemeLibrary, error) {
	library := ThemeLibrary{Themes: []ThemeRecord{}}
	if err := checkEditorRole(ctx, tx); err != nil {
		return library, err
	}
	var snapshot []byte
	err := tx.QueryRowContext(ctx, `SELECT r.theme_snapshot FROM public.site_state s
JOIN public.site_revisions r ON r.id=s.published_id WHERE s.singleton`).Scan(&snapshot)
	if err != nil {
		return library, dbError(err)
	}
	library.Version = ScopeVersion(string(snapshot))
	if snapshot != nil {
		if err := json.Unmarshal(snapshot, &library.Published); err != nil {
			return library, dbError(err)
		}
	}
	rows, err := tx.QueryContext(ctx, `SELECT id,version,name,theme_configuration FROM public.site_themes ORDER BY lower(name),id`)
	if err != nil {
		return library, dbError(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var theme ThemeRecord
		var configuration []byte
		if err := rows.Scan(&theme.ID, &theme.Version, &theme.Name, &configuration); err != nil {
			return library, dbError(err)
		}
		if err := json.Unmarshal(configuration, &theme.Configuration); err != nil {
			return library, dbError(err)
		}
		library.Themes = append(library.Themes, theme)
	}
	return library, dbError(rows.Err())
}

func (c *ThemeDraftConfiguration) normalizeBrandImages() bool {
	for _, field := range []*string{&c.LightLogoSVG, &c.DarkLogoSVG, &c.FaviconSVG} {
		normalized, err := staticsvg.NormalizeBrand(*field)
		if err != nil {
			return false
		}
		*field = normalized
	}
	return true
}

func SaveThemeTx(ctx context.Context, tx *sql.Tx, id, expected, name string, config ThemeDraftConfiguration) (ThemeRecord, error) {
	if err := checkEditorRole(ctx, tx); err != nil {
		return ThemeRecord{}, err
	}
	name = strings.TrimSpace(name)
	if !config.normalizeBrandImages() {
		return ThemeRecord{}, failure(400, InvalidThemeCode)
	}
	if name == "" || utf8.RuneCountInString(name) > 80 || !config.valid() || !validThemeReference(id, expected) {
		return ThemeRecord{}, failure(400, InvalidThemeCode)
	}
	version, err := identifier()
	if err != nil {
		return ThemeRecord{}, err
	}
	configuration, err := json.Marshal(config)
	if err != nil {
		return ThemeRecord{}, dbError(err)
	}
	if id == "" {
		id, err = insertTheme(ctx, tx, version, name, configuration)
	} else {
		err = tx.QueryRowContext(ctx, `UPDATE public.site_themes SET version=$2,name=$3,theme_configuration=$4
 WHERE id=$1 AND version=$5 RETURNING id`, id, version, name, configuration, expected).Scan(&id)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ThemeRecord{}, failure(409, versionConflictCode)
	}
	if err != nil {
		var pgerr *pgconn.PgError
		if errors.As(err, &pgerr) && pgerr.ConstraintName == "site_themes_name_key" {
			return ThemeRecord{}, failure(409, ThemeNameInUseCode)
		}
		return ThemeRecord{}, dbError(err)
	}
	return ThemeRecord{ID: id, Version: version, Name: name, Configuration: config}, nil
}

func insertTheme(ctx context.Context, tx *sql.Tx, version, name string, configuration []byte) (string, error) {
	id, err := identifier()
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.site_themes(id,version,name,theme_configuration) VALUES($1,$2,$3,$4)`, id, version, name, configuration)
	return id, err
}

func PublishThemeTx(ctx context.Context, tx *sql.Tx, expected, themeID, themeVersion string) (ScopedPublication, error) {
	if !validThemeReference(themeID, themeVersion) {
		return ScopedPublication{}, failure(400, InvalidThemeCode)
	}
	state, err := lockPublishedSettings(ctx, tx)
	if err != nil {
		return ScopedPublication{}, err
	}
	var current []byte
	if err := tx.QueryRowContext(ctx, `SELECT theme_snapshot FROM public.site_revisions WHERE id=$1`, state.id).Scan(&current); err != nil {
		return ScopedPublication{}, dbError(err)
	}
	if ScopeVersion(string(current)) != expected {
		return ScopedPublication{}, failure(409, versionConflictCode)
	}
	var snapshot []byte
	if themeID != "" {
		err := tx.QueryRowContext(ctx, `SELECT jsonb_build_object('id',id,'version',version,'name',name,'configuration',theme_configuration)
FROM public.site_themes WHERE id=$1 AND version=$2 FOR SHARE`, themeID, themeVersion).Scan(&snapshot)
		if err == sql.ErrNoRows {
			return ScopedPublication{}, failure(409, versionConflictCode)
		}
		if err != nil {
			return ScopedPublication{}, dbError(err)
		}
	}
	id, err := createScopedRevision(ctx, tx, state, true)
	if err != nil {
		return ScopedPublication{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE public.site_revisions SET theme_snapshot=$2 WHERE id=$1`, id, snapshot); err != nil {
		return ScopedPublication{}, dbError(err)
	}
	return activateScopedRevision(ctx, tx, state, id, ScopeVersion(string(snapshot)))
}
