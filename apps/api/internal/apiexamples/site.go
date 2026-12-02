package apiexamples

import "stepolonia/apps/api/internal/siteconfig"

// PortalSettings illustrates the public settings response.
func PortalSettings() siteconfig.Settings {
	return siteconfig.Settings{
		Title:            "Polacy w Kazachstanie",
		Accent:           "#1d4ed8",
		Tagline:          "Historie naszej społeczności",
		Description:      "Poznaj historie i wydarzenia naszej społeczności.",
		DefaultLanguage:  "pl",
		FallbackLanguage: "pl",
	}
}

// PortalMessageExample illustrates the catalog shape with one message.
func PortalMessageExample() map[string]string {
	return map[string]string{"articles": "Materiały"}
}
