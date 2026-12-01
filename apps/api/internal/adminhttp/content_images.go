package adminhttp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

const (
	uploadImagePath      = contentDraftPath + "/images/{field_id}"
	uploadImageOperation = "contentUploadImage"
	imageVersionHeader   = "X-Expected-Version"
	imageSchemaHeader    = "X-Schema-No"
	imageLanguageHeader  = "X-Content-Language"
	imageLimitCode       = "image_limit"
	imageUnsupportedCode = "unsupported_image_type"
	imageInvalidCode     = "invalid_image"
)

// Re-encoding can allocate up to the accepted dimensions. Limit requests before
// reading bodies, so slow or simultaneous uploads cannot multiply that memory.
var imageUploadSlot = make(chan struct{}, 1)

var uploadImageRoute = route{
	kind: fullKind, method: http.MethodPost, operationID: uploadImageOperation, summary: "Upload an inline draft image",
	description: "Stores a static PNG or JPEG for one editable Markdown field. The raw body and re-encoded image are each limited to 5 MiB, with at most 16,777,216 pixels and 8192 pixels per side. Requires a full session, CSRF, field read and update access and current draft and schema versions. Supply an active X-Content-Language for a localized field and omit it for a shared field. The returned URL is private until an actual reference in that public field is published. Upload does not modify the draft version.",
}

type contentImageEditor interface {
	AuthorizeImageUpload(context.Context, identity.AuthRequest, content.ImageUpload) error
	UploadImage(context.Context, identity.AuthRequest, content.ImageUpload) (string, error)
	ReadDraftImage(context.Context, identity.AuthRequest, string) (content.Image, error)
}

type uploadImageReceipt struct {
	URL string `json:"url"`
}

func uploadImageTarget(path string) (routeTarget, bool) {
	value, ok := strings.CutPrefix(path, adminContentPrefix)
	if !ok {
		return routeTarget{}, false
	}
	segments := strings.Split(value, "/")
	if len(segments) != 4 || segments[0] == "" || segments[1] == "" || segments[2] != "images" || segments[3] == "" {
		return routeTarget{}, false
	}
	return routeTarget{path: uploadImagePath, typeKey: segments[0], id: segments[1], fieldID: segments[3]}, true
}

func (h *handler) serveUploadImage(w http.ResponseWriter, r *http.Request, target routeTarget, ip string) {
	editor, ok := h.draftEditor.(contentImageEditor)
	if !ok {
		problem(w, http.StatusNotFound, notFoundCode)
		return
	}
	req, ok := replacementRequest(w, r, uploadImageRoute, ip)
	if !ok {
		return
	}
	input, ok := imageUploadInput(w, r, target)
	if !ok {
		return
	}
	if err := editor.AuthorizeImageUpload(r.Context(), req, input); err != nil {
		writeImageUploadError(w, err)
		return
	}
	select {
	case imageUploadSlot <- struct{}{}:
		defer func() { <-imageUploadSlot }()
	default:
		w.Header().Set("Retry-After", "1")
		problem(w, http.StatusTooManyRequests, rateLimitedCode)
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, content.MaxImageBytes))
	if err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			problem(w, http.StatusRequestEntityTooLarge, bodyTooLargeCode)
		} else {
			problem(w, http.StatusBadRequest, validationCode)
		}
		return
	}
	input.Image.Data = data
	path, err := editor.UploadImage(r.Context(), req, input)
	if err != nil {
		writeImageUploadError(w, err)
		return
	}
	respondStatus(w, http.StatusCreated, uploadImageReceipt{URL: path})
}

func imageUploadInput(w http.ResponseWriter, r *http.Request, target routeTarget) (content.ImageUpload, bool) {
	media := r.Header.Values(contentTypeHeader)
	if len(media) != 1 || (media[0] != content.JPEGMediaType && media[0] != content.PNGMediaType) {
		problem(w, http.StatusUnsupportedMediaType, imageUnsupportedCode)
		return content.ImageUpload{}, false
	}
	versions, schemas := r.Header.Values(imageVersionHeader), r.Header.Values(imageSchemaHeader)
	languages := r.Header.Values(imageLanguageHeader)
	if len(versions) != 1 || len(schemas) != 1 || !isContentVersion(versions[0]) || !isContentVersion(schemas[0]) ||
		len(languages) > 1 || len(languages) == 1 && languages[0] == "" {
		problem(w, http.StatusBadRequest, validationCode)
		return content.ImageUpload{}, false
	}
	version, _ := strconv.ParseInt(versions[0], 10, 64)
	schema, _ := strconv.ParseInt(schemas[0], 10, 64)
	return content.ImageUpload{
		TypeKey: target.typeKey, ItemID: target.id, FieldID: target.fieldID, Language: r.Header.Get(imageLanguageHeader),
		ExpectedVersion: version, SchemaNo: schema, Image: content.Image{MediaType: media[0]},
	}, true
}

func writeImageUploadError(w http.ResponseWriter, err error) {
	var domain *content.Error
	if errors.As(err, &domain) {
		switch domain.Code {
		case imageInvalidCode:
			problem(w, http.StatusBadRequest, imageInvalidCode)
			return
		case imageLimitCode:
			problem(w, http.StatusConflict, imageLimitCode)
			return
		}
	}
	writeDraftError(w, err)
}

// ReadDraftImage is the authenticated fallback for the shared image URL. The
// public layer presents all authentication and permission failures as 404.
func (h *handler) ReadDraftImage(r *http.Request, id string) (content.Image, bool) {
	editor, ok := h.draftEditor.(contentImageEditor)
	if !ok {
		return content.Image{}, false
	}
	ip, secure := h.boundary.clientIP(r)
	if !secure || r.Host != h.boundary.authority || !h.boundary.validReadOrigin(r, r.Header.Values(originHeader)) {
		return content.Image{}, false
	}
	req, _, err := requestSession(r, fullKind, ip)
	if err != nil {
		return content.Image{}, false
	}
	image, err := editor.ReadDraftImage(r.Context(), req, id)
	return image, err == nil
}

func imageUploadContract() *huma.Operation {
	params := append(authParameters(uploadImageRoute), contentItemParameters()...)
	params = append(params, &huma.Param{Name: "field_id", In: openAPIPathParameter, Required: true, Schema: uuidSchema(exampleUUID)})
	params = append(params,
		&huma.Param{Name: imageVersionHeader, In: openAPIHeaderParameter, Required: true, Schema: stringSchema("Current positive draft version.")},
		&huma.Param{Name: imageSchemaHeader, In: openAPIHeaderParameter, Required: true, Schema: stringSchema("Current positive draft schema number.")},
		&huma.Param{Name: imageLanguageHeader, In: openAPIHeaderParameter, Schema: languageCodeSchema()},
	)
	body := map[string]*huma.MediaType{}
	for _, kind := range []string{content.JPEGMediaType, content.PNGMediaType} {
		body[kind] = &huma.MediaType{Schema: &huma.Schema{Type: huma.TypeString, Format: "binary"}}
	}
	response := &huma.Schema{Type: huma.TypeObject, Required: []string{"url"}, Properties: map[string]*huma.Schema{
		"url": stringSchema("Same-origin image path.", content.ImagePath+exampleUUID),
	}}
	responses := map[string]*huma.Response{
		"201": {Description: "Image stored; insert this URL into the draft.", Headers: authResponseHeaders(), Content: map[string]*huma.MediaType{jsonMediaType: {Schema: response, Example: uploadImageReceipt{URL: content.ImagePath + exampleUUID}}}},
	}
	for status, codes := range map[int][]string{400: {validationCode, imageInvalidCode}, 401: {authenticationCode}, 403: {originCode, csrfCode},
		404: {notFoundCode}, 405: {methodNotAllowedCode}, 409: {versionConflictCode, schemaConflictCode, imageLimitCode},
		413: {bodyTooLargeCode}, 415: {imageUnsupportedCode}, 429: {rateLimitedCode}, 503: {securityUnavailableCode}} {
		responses[strconv.Itoa(status)] = authErrorResponse(uploadImageRoute, status, codes)
	}
	return &huma.Operation{OperationID: uploadImageOperation, Summary: uploadImageRoute.summary, Description: uploadImageRoute.description,
		Tags: []string{contentDraftTag}, Security: authSecurity(uploadImageRoute), Parameters: params,
		RequestBody: &huma.RequestBody{Required: true, Content: body}, Responses: responses}
}
