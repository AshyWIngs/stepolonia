package adminintegration

import (
	"bufio"
	"context"
	"database/sql"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/platform"
	"stepolonia/apps/api/internal/siteconfig"
)

func TestAdminSignInBrowserIntegration(t *testing.T) {
	requireAdminUIBrowser(t)
	f := newAuthHTTPFixtureWithPublication(t, func(state authFixtureState, auth http.Handler) http.Handler {
		logger := slog.New(slog.NewTextHandler(io.Discard, nil))
		runtime := state.runtime
		site := siteconfig.NewReader(runtime)
		reader := content.NewPublicReader(runtime)
		public := httptest.NewServer(platform.HandlerWithAuth(nil, reader, logger, auth, site))
		t.Cleanup(public.Close)
		web := startAdminFrontend(t, public.URL)
		return adminBrowserProxy(web, platform.HandlerWithAuth(nil, reader, logger, auth, site), logger)
	}, true, true)
	assertUnpublishedAdminUnavailable(t, f)
	publishTestSiteCatalog(t, f.state.db)

	ctx, cancel := context.WithTimeout(context.Background(), 110*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, nodeExecutable, "../../../web/tests/admin-signin.mjs")
	command.Env = append(os.Environ(),
		"QA_ADMIN_ORIGIN="+f.server.URL,
		"QA_ADMIN_LOGIN="+bootstrapTestLogin,
		"QA_ADMIN_PASSWORD="+bootstrapTestPassphrase,
	)
	output, err := command.CombinedOutput()
	diagnostic := redactBrowserPassword(output)
	if err != nil {
		t.Fatalf("Administration browser verification: %v: %s", err, diagnostic)
	}
	t.Log(diagnostic)

	var active, revoked int
	requireNoError(t, f.state.db.QueryRow(`SELECT
 count(*) FILTER (WHERE revoked_at IS NULL), count(*) FILTER (WHERE revoked_at IS NOT NULL)
 FROM public.sessions WHERE kind='full'`).Scan(&active, &revoked))
	// The author and editor signed out. The administrator rotated one session and signed out of its replacement.
	if active != 0 || revoked != 4 {
		t.Fatalf("logout storage state: active full=%d revoked full=%d", active, revoked)
	}
}

func requireAdminUIBrowser(t *testing.T) {
	t.Helper()
	requireAuthBrowser(t)
	if os.Getenv("ADMIN_UI_BROWSER_TEST") != "1" {
		t.Skip("NOT RUN: build Nuxt and set ADMIN_UI_BROWSER_TEST=1")
	}
}

func redactBrowserPassword(output []byte) string {
	return strings.ReplaceAll(string(output), bootstrapTestPassphrase, "[password]")
}

func adminBrowserProxy(web *url.URL, api http.Handler, logger *slog.Logger) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(web)
			req.Out.Header.Del("Cookie")
			for _, name := range []string{"sp_content_language", "sp_public_theme"} {
				if preference, err := req.In.Cookie(name); err == nil {
					req.Out.AddCookie(preference)
				}
			}
			req.Out.Header.Del("Authorization")
		},
		ErrorLog: slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			api.ServeHTTP(w, r)
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func startAdminFrontend(t *testing.T, apiOrigin string) *url.URL {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	command := exec.CommandContext(ctx, nodeExecutable, "../../../web/.output/server/index.mjs")
	command.Env = append(os.Environ(), "NITRO_HOST=127.0.0.1", "NITRO_PORT=0", "NUXT_API_ORIGIN="+apiOrigin)
	output, err := command.StdoutPipe()
	requireNoError(t, err)
	command.Stderr = io.Discard
	requireNoError(t, command.Start())
	t.Cleanup(func() {
		cancel()
		_ = command.Wait()
	})
	listening := make(chan frontendAddress, 1)
	go readFrontendAddress(output, listening)
	select {
	case startup := <-listening:
		requireNoError(t, startup.err)
		web, err := url.Parse(startup.address)
		requireNoError(t, err)
		if web.Scheme != "http" || web.Hostname() != "127.0.0.1" || web.Port() == "" || web.User != nil || web.Path != "" {
			t.Fatal("Nuxt did not announce a loopback HTTP listener")
		}
		return web
	case <-time.After(15 * time.Second):
		t.Fatal("Nuxt did not announce startup; build the app before running this test")
		return nil
	}
}

type frontendAddress struct {
	address string
	err     error
}

func readFrontendAddress(output io.Reader, listening chan<- frontendAddress) {
	defer close(listening)
	scanner := bufio.NewScanner(output)
	for scanner.Scan() {
		if address, ok := strings.CutPrefix(scanner.Text(), "Listening on "); ok {
			listening <- frontendAddress{address: address}
			_, _ = io.Copy(io.Discard, output)
			return
		}
	}
	err := scanner.Err()
	if err == nil {
		err = io.ErrUnexpectedEOF
	}
	listening <- frontendAddress{err: err}
}

func assertUnpublishedAdminUnavailable(t *testing.T, f authHTTPFixture) {
	t.Helper()
	request, err := http.NewRequestWithContext(context.Background(), http.MethodGet, f.server.URL+"/admin", nil)
	requireNoError(t, err)
	request.Header.Set("Accept", "text/html")
	response, err := f.client.Do(request)
	requireNoError(t, err)
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("admin without a published catalog returned %d, want 503", response.StatusCode)
	}
}

func publishTestSiteCatalog(t *testing.T, db *sql.DB) {
	t.Helper()
	ctx := context.Background()
	_, err := db.ExecContext(ctx, "UPDATE public.languages SET is_enabled=true WHERE code IN (SELECT language_code FROM public.initial_ui_messages)")
	requireNoError(t, err)
	site, err := siteconfig.ReadInitialDraft(ctx, db)
	requireNoError(t, err)
	site.Settings.Title = "Editorial workspace"
	site.Settings.DefaultLanguage = "en"
	site.Settings.FallbackLanguage = "en"
	service := siteconfig.NewService(db)
	version, err := service.SaveDraft(ctx, 1, site)
	requireNoError(t, err)
	_, _, err = service.Publish(ctx, version)
	requireNoError(t, err)
}
