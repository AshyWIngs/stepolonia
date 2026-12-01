package adminintegration

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"stepolonia/apps/api/internal/identity"
	"strings"
	"testing"
)

const (
	onboardingIssuerCookie     = "session"
	onboardingPreauthCookie    = "preauth"
	onboardingRestrictedCookie = "enrollment"
)

const onboardingUsersPath = "/api/v1/admin/users"

type onboardingUserHTTP struct {
	ID      string `json:"id"`
	State   string `json:"state"`
	Version int64  `json:"version"`
}

func (f authHTTPFixture) onboardingHTTP(t *testing.T, path, body, kind string, session identity.SessionTokens, status int, out any) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, f.server.URL+path, strings.NewReader(body))
	requireNoError(t, err)
	setAuthHTTPHeaders(req, f.server.URL, session.CSRF)
	req.AddCookie(&http.Cookie{Name: "__Host-sp_" + kind, Value: session.Token, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	client := f.server.Client()
	client.Jar = nil
	res, err := client.Do(req)
	requireNoError(t, err)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != status {
		// Secret-bearing success bodies are never included in diagnostic output.
		t.Fatalf("private account command status=%d expected=%d", res.StatusCode, status)
	}
	assertAuthNoStore(t, res)
	if res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("private account response lost security headers")
	}
	if out != nil {
		requireNoError(t, json.NewDecoder(res.Body).Decode(out))
	} else {
		_, err = io.Copy(io.Discard, res.Body)
		requireNoError(t, err)
	}
	return res
}

func onboardingVersionJSON(t *testing.T, version int64) string {
	t.Helper()
	raw, err := json.Marshal(struct {
		Version int64 `json:"expected_version"`
	}{version})
	requireNoError(t, err)
	return string(raw)
}
