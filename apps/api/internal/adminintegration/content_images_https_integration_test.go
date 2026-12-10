package adminintegration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
)

func imageDraftFixture(t *testing.T) (publicationFixture, string, string) {
	t.Helper()
	f := newPublicationFixture(t, publicationArticleType, publicationArticlesNamespace)
	item := f.prepareDraft(t)
	_, err := f.owner.Exec("UPDATE public.languages SET is_enabled=true WHERE code='en'")
	requireNoError(t, err)
	var field string
	requireNoError(t, f.owner.QueryRow(`SELECT field_id::text FROM public.content_fields
 WHERE type_id=$1 AND key='body'`, f.typeID).Scan(&field))
	return f, item, draftHTTPPrefix + f.typeKey + "/" + item + "/images/" + field
}

func TestAdminInlineImagePublicationHTTPSIntegration(t *testing.T) {
	f, item, path := imageDraftFixture(t)
	imageBytes := inlineFixtureImage(t, color.RGBA{R: 42, A: 255})
	verifyRejectedInlineUploads(t, f, path, imageBytes)
	url := uploadInlineImage(t, f, path, "pl", imageBytes)
	expireInlineImage(t, f, url)
	duplicate := uploadInlineImage(t, f, path, "pl", imageBytes)
	if duplicate != url {
		t.Fatal("same raster upload consumed an additional asset")
	}
	otherLocale := uploadInlineImage(t, f, path, "en", imageBytes)
	anonymous := identity.AuthRequest{}
	inlineImageRead(t, f, anonymous, url, false, http.StatusNotFound)
	inlineImageRead(t, f, f.author, url, false, http.StatusNotFound)
	inlineImageRead(t, f, f.publisher, url, true, http.StatusNotFound)
	inlineImageRead(t, f, f.author, url, true, http.StatusOK)
	assertImageUploadAudit(t, f, item)
	// Only the first reference is a rendered image. Preserve the text in both other uses.
	source := fmt.Sprintf("![Plakat](%s)\n\n`![Kod](%s)`\n\n![Opis ![Ilustracja](%s)](https://example.test/poster.png)", url, otherLocale, otherLocale)
	saveInlineImageBody(t, f, item, source)
	readyInlineImageDraft(t, f, item)
	publishInlineImageDraft(t, f, item, http.StatusOK)
	inlineImageRead(t, f, anonymous, url, false, http.StatusOK)
	inlineImageRead(t, f, anonymous, otherLocale, false, http.StatusNotFound)
	unpublishInlineImageDraft(t, f, item)
	inlineImageRead(t, f, anonymous, url, false, http.StatusNotFound)
	inlineImageRead(t, f, f.author, url, true, http.StatusOK)
}

func TestAdminInlineImageWrongLanguageHTTPSIntegration(t *testing.T) {
	f, item, path := imageDraftFixture(t)
	imageBytes := inlineFixtureImage(t, color.RGBA{G: 90, A: 255})
	url := uploadInlineImage(t, f, path, "en", imageBytes)
	saveInlineImageBody(t, f, item, fmt.Sprintf("![Zdjęcie](%s)", url))
	readyInlineImageDraft(t, f, item)
	if response := publishInlineImageDraft(t, f, item, http.StatusBadRequest); !strings.Contains(response, `"code":"invalid_image_reference"`) {
		t.Fatalf("publication did not report a mismatched image: %s", response)
	}
	inlineImageRead(t, f, identity.AuthRequest{}, url, false, http.StatusNotFound)
}

func expireInlineImage(t *testing.T, f publicationFixture, path string) {
	t.Helper()
	_, err := f.owner.Exec("UPDATE public.content_images SET retained_at=now()-interval '8 days' WHERE id=$1", strings.TrimPrefix(path, content.ImagePath))
	requireNoError(t, err)
}

func saveInlineImageBody(t *testing.T, f publicationFixture, item, source string) {
	t.Helper()
	patch := fmt.Sprintf(`{"expected_version":"2","schema_no":"1","locales":{"pl":{"values":{"body":{"kind":"markdown","value":%q}}}}}`, source)
	sendDraftPatch(t, f.server, f.author.Token, draftHTTPRequest{draftHTTPPrefix + f.typeKey + "/" + item, patch, f.author.CSRF, http.StatusOK})
}

func verifyRejectedInlineUploads(t *testing.T, f publicationFixture, path string, data []byte) {
	t.Helper()
	draftImageUpload(t, f, path, inlineUpload{f.author, "", 2, "pl", data, http.StatusForbidden})
	draftImageUpload(t, f, path, inlineUpload{f.publisher, f.publisher.CSRF, 2, "pl", data, http.StatusNotFound})
	draftImageUpload(t, f, path, inlineUpload{f.author, f.author.CSRF, 1, "pl", data, http.StatusConflict})
	draftImageUpload(t, f, path, inlineUpload{f.author, f.author.CSRF, 2, "pl", []byte("not an image"), http.StatusBadRequest})
}

func uploadInlineImage(t *testing.T, f publicationFixture, path, language string, data []byte) string {
	t.Helper()
	return draftImageUpload(t, f, path, inlineUpload{f.author, f.author.CSRF, 2, language, data, http.StatusCreated})
}

func assertImageUploadAudit(t *testing.T, f publicationFixture, item string) {
	t.Helper()
	var uploaded int
	requireNoError(t, f.owner.QueryRow(`SELECT count(*) FROM public.security_audit
 WHERE target_id=$1 AND operation='content.image_uploaded' AND result='success'`, item).Scan(&uploaded))
	if uploaded != 3 {
		t.Fatalf("image uploads were not individually audited: got %d, want 3", uploaded)
	}
}

func readyInlineImageDraft(t *testing.T, f publicationFixture, item string) {
	t.Helper()
	f.command(t, f.author, item, sharedReadyCommand, fmt.Sprintf(`{"expected_version":"%d","schema_no":"1"}`, 3), http.StatusOK)
	f.command(t, f.author, item, localeReadyCommand, `{"expected_version":"4","schema_no":"1","locale":"pl"}`, http.StatusOK)
}

func publishInlineImageDraft(t *testing.T, f publicationFixture, item string, want int) string {
	t.Helper()
	body := fmt.Sprintf(`{"expected_version":"%d","schema_no":"1","intended_locales":["pl"]}`, 5)
	return f.command(t, f.publisher, item, publishCommand, body, want)
}

func unpublishInlineImageDraft(t *testing.T, f publicationFixture, item string) {
	t.Helper()
	var roleID string
	requireNoError(t, f.owner.QueryRow("SELECT role_id FROM public.role_grants WHERE id=$1", f.publisherGrant).Scan(&roleID))
	grantPublicationFields(t, f.owner, roleID, f.typeID, string(identity.OpContentUnpublish), bootstrapAny)
	f.command(t, f.publisher, item, "unpublish", `{"expected_version":"6","schema_no":"1"}`, http.StatusOK)
}

func inlineFixtureImage(t *testing.T, shade color.RGBA) []byte {
	t.Helper()
	raster := image.NewRGBA(image.Rect(0, 0, 2, 2))
	raster.SetRGBA(0, 0, shade)
	out := &bytes.Buffer{}
	requireNoError(t, png.Encode(out, raster))
	return out.Bytes()
}

type inlineUpload struct {
	actor    identity.AuthRequest
	csrf     string
	version  int
	language string
	data     []byte
	status   int
}

func draftImageUpload(t *testing.T, f publicationFixture, path string, input inlineUpload) string {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, f.server.URL+path, bytes.NewReader(input.data))
	requireNoError(t, err)
	setAuthHTTPHeaders(req, f.server.URL, input.csrf)
	req.Header.Set(qaContentTypeHeader, content.PNGMediaType)
	req.Header.Set("X-Expected-Version", strconv.Itoa(input.version))
	req.Header.Set("X-Schema-No", "1")
	if input.language != "" {
		req.Header.Set("X-Content-Language", input.language)
	}
	req.AddCookie(&http.Cookie{Name: authFullSessionCookie, Value: input.actor.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	res, err := f.server.Client().Do(req)
	requireNoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	requireNoError(t, err)
	assertAuthNoStore(t, res)
	if res.StatusCode != input.status {
		t.Fatalf("upload status %d want %d: %s", res.StatusCode, input.status, body)
	}
	if input.status != http.StatusCreated {
		return ""
	}
	var receipt struct{ URL string }
	requireNoError(t, json.Unmarshal(body, &receipt))
	if !strings.HasPrefix(receipt.URL, content.ImagePath) {
		t.Fatal("upload response did not return the managed image path")
	}
	return receipt.URL
}

func inlineImageRead(t *testing.T, f publicationFixture, actor identity.AuthRequest, path string, sameOrigin bool, want int) {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, f.server.URL+path, nil)
	requireNoError(t, err)
	if actor.Token != "" {
		req.AddCookie(&http.Cookie{Name: authFullSessionCookie, Value: actor.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	}
	if sameOrigin {
		setDraftReadHeaders(req, f.server.URL)
	}
	res, err := f.server.Client().Do(req)
	requireNoError(t, err)
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	requireNoError(t, err)
	assertAuthNoStore(t, res)
	if res.StatusCode != want {
		t.Fatalf("image GET status %d want %d: %q", res.StatusCode, want, body)
	}
	if want == http.StatusOK {
		decoded, err := png.Decode(bytes.NewReader(body))
		requireNoError(t, err)
		if res.Header.Get(qaContentTypeHeader) != content.PNGMediaType || decoded.Bounds().Dx() != 2 {
			t.Fatal("image response does not contain the expected raster")
		}
	}
}
