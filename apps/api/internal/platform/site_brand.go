package platform

import (
	"context"
	"log/slog"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/siteconfig"
)

const brandRoute = siteconfig.BrandPath + "{slot}"
const brandVersionQuery = "v"
const brandVersionPattern = `^[0-9a-f]{64}$`

var brandVersion = regexp.MustCompile(brandVersionPattern)

func registerBrandContract(api huma.API) {
	responses := problemResponses(api, http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable)
	responses["200"] = &huma.Response{Description: "The current public brand image as static SVG.", Content: map[string]*huma.MediaType{
		"image/svg+xml": {
			Schema:  &huma.Schema{Type: huma.TypeString},
			Example: `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 20 20"><circle cx="10" cy="10" r="8"/></svg>`,
		},
	}}
	api.OpenAPI().AddOperation(&huma.Operation{
		OperationID: "getSiteBrandImage", Method: http.MethodGet, Path: brandRoute, Tags: []string{sitePublicationTag},
		Summary:     "Read a published brand image",
		Description: "Serves the selected SVG from the currently published installation theme without a session. An optional image version from the settings response refreshes the browser URL. Historical versions are unavailable. An unset slot returns 404. Invalid query parameters return 400.",
		Parameters: []*huma.Param{
			{Name: "slot", In: pathParameter, Required: true, Description: "Image slot from the current site publication.", Schema: &huma.Schema{
				Type: huma.TypeString, Enum: []any{"light", "dark", "favicon"}, Examples: []any{"light"},
			}},
			{Name: brandVersionQuery, In: "query", Description: "Optional refresh key from the published image URL.", Schema: &huma.Schema{
				Type: huma.TypeString, Pattern: brandVersionPattern, Examples: []any{strings.Repeat("a", 64)},
			}},
		},
		Responses: responses,
	})
}

func registerBrandHandler(mux *http.ServeMux, api huma.API, reader *siteconfig.Reader, logger *slog.Logger) {
	mux.HandleFunc(http.MethodGet+" "+brandRoute, func(w http.ResponseWriter, r *http.Request) {
		setSameOriginImageHeaders(w)
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
		if (r.URL.RawQuery != "" || r.URL.ForceQuery) &&
			(!validPublicQuery(r.URL.RawQuery, []string{brandVersionQuery}) || !brandVersion.MatchString(r.URL.Query().Get(brandVersionQuery))) {
			writeImageProblem(w, api, http.StatusBadRequest, invalidParametersCode)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		image, err := reader.ReadBrand(ctx, r.PathValue("slot"))
		if err != nil {
			logDependency(ctx, logger, err)
			writeImageProblem(w, api, http.StatusServiceUnavailable, siteUnavailableCode)
			return
		}
		if image == "" {
			writeImageProblem(w, api, http.StatusNotFound, "resource_not_found")
			return
		}
		w.Header().Set(contentTypeHeader, "image/svg+xml")
		// #nosec G705 -- Only normalized static SVG from the published site view; SVG MIME and sandbox are enforced above.
		_, _ = w.Write([]byte(image))
	})
}
