package platform

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
)

const contentImageRoute = content.ImagePath + "{image_id}"
const pathParameter = "path"

type draftImageReader interface {
	ReadDraftImage(*http.Request, string) (content.Image, bool)
}

func registerImageContract(api huma.API) {
	binary := &huma.Schema{Type: huma.TypeString, Format: "binary"}
	responses := problemResponses(api, http.StatusBadRequest, http.StatusNotFound, http.StatusServiceUnavailable)
	responses["200"] = &huma.Response{Description: "Raw bytes of the authorized raster image.", Content: map[string]*huma.MediaType{
		content.PNGMediaType: {Schema: binary}, content.JPEGMediaType: {Schema: binary},
	}}
	api.OpenAPI().AddOperation(&huma.Operation{
		OperationID: "getContentImage", Path: contentImageRoute, Method: http.MethodGet, Tags: []string{publishedContentTag},
		Summary: "Get an inline content image", Description: "Serves PNG or JPEG from a current published public field in an active language. A same-origin administration session with current draft field read permission may preview unpublished images at the same URL. Unavailable or unauthorized images return 404. Responses are never cached.",
		Parameters: []*huma.Param{{Name: "image_id", In: pathParameter, Required: true, Description: "Identifier from the published inline image URL.", Schema: &huma.Schema{Type: huma.TypeString, Format: "uuid", Examples: []any{"6bd6dbc5-5d4e-4dcb-b1b5-d7377b7e80b9"}}}},
		Responses:  responses,
	})
}

func registerImageHandler(mux *http.ServeMux, api huma.API, reader *content.PublicReader, logger *slog.Logger, auth http.Handler) {
	drafts, _ := auth.(draftImageReader)
	mux.HandleFunc(http.MethodGet+" "+contentImageRoute, func(w http.ResponseWriter, r *http.Request) {
		setSameOriginImageHeaders(w)
		if r.URL.RawQuery != "" || r.URL.ForceQuery {
			writeImageProblem(w, api, http.StatusBadRequest, invalidParametersCode)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		serveContentImage(w, r.WithContext(ctx), api, reader, logger, drafts)
	})
}

func serveContentImage(w http.ResponseWriter, r *http.Request, api huma.API, reader *content.PublicReader, logger *slog.Logger, drafts draftImageReader) {
	id := r.PathValue("image_id")
	image, err := reader.ReadImage(r.Context(), id)
	if err == nil {
		writeRaster(w, r, image)
		return
	}
	var problem *content.Error
	if !errors.As(err, &problem) || problem.Kind != content.NotFound {
		logDependency(r.Context(), logger, err)
		writeImageProblem(w, api, http.StatusServiceUnavailable, databaseUnavailableCode)
		return
	}
	if drafts != nil && r.Method == http.MethodGet {
		if image, ok := drafts.ReadDraftImage(r, id); ok {
			writeRaster(w, r, image)
			return
		}
	}
	writeImageProblem(w, api, http.StatusNotFound, "content_not_found")
}

func writeRaster(w http.ResponseWriter, r *http.Request, image content.Image) {
	w.Header().Set(contentTypeHeader, image.MediaType)
	w.Header().Set("Content-Length", strconv.Itoa(len(image.Data)))
	if r.Method != http.MethodHead {
		_, _ = w.Write(image.Data)
	}
}

func writeImageProblem(w http.ResponseWriter, api huma.API, status int, code string) {
	w.Header().Set(contentTypeHeader, problemJSONMediaType)
	w.WriteHeader(status)
	_ = api.Marshal(w, problemJSONMediaType, newProblem(status, code))
}

func setSameOriginImageHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
}
