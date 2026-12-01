package adminhttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

const testCSRFHeader = "X-CSRF-Token"

type fakeAccountCommands struct {
	fakeAuth
	commandErr error
	userID     string
	version    int64
}

type fakeUserCreation struct {
	fakeAccountCommands
	password string
}

func (s *fakeUserCreation) CreatePasswordUser(_ context.Context, req identity.AuthRequest, login, password string) (identity.User, error) {
	s.calls++
	s.req, s.password = req, password
	return identity.User{ID: exampleUUID, Login: login, State: accountActiveFixtureState, Version: 1}, s.commandErr
}

func postAccountCommand(t *testing.T, server *httptest.Server, path, body, kind string) *http.Response {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, server.URL+path, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set(originHeader, server.URL)
	req.Header.Set(contentTypeHeader, jsonMediaType)
	req.Header.Set(testCSRFHeader, testToken)
	req.AddCookie(&http.Cookie{Name: cookieNames[kind], Value: testToken, Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	res, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	assertPrivateNoStore(t, res)
	if res.Header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("private command lost response security headers")
	}
	return res
}

func TestUserCreationTLSBoundary(t *testing.T) {
	service := &fakeUserCreation{}
	server := newAdminTLSServer(t, service)
	cases := []struct {
		name, path, body, kind string
		status                 int
	}{
		{"actor injection", usersPath, `{"login":"x","actor_id":"admin"}`, fullKind, 400},
		{"permission injection", usersPath, `{"login":"x","permissions":["users.create"]}`, fullKind, 400},
		{"role assignment", usersPath, `{"login":"x","role":"admin"}`, fullKind, 400},
		{"state assignment", usersPath, `{"login":"x","state":"active"}`, fullKind, 400},
		{"duplicate login", usersPath, `{"login":"x","login":"y"}`, fullKind, 400},
		{"duplicate password", usersPath, `{"login":"x","password":"x","password":"y"}`, fullKind, 400},
		{"preauth create", usersPath, `{"login":"x","password":"synthetic password"}`, preauthKind, 401},
		{"onboarding token retired", usersPath + "/" + exampleUUID + "/onboarding-token", `{}`, fullKind, 404},
		{"enrollment retired", authPrefix + "/enrollment", `{}`, preauthKind, 404},
		{"MFA retired", authPrefix + "/mfa/verify", `{}`, fullKind, 404},
		{"recovery retired", authPrefix + "/recovery", `{}`, preauthKind, 404},
		{"authenticator replacement retired", "/api/v1/admin/me/mfa/replace", `{}`, fullKind, 404},
		{"recovery codes retired", "/api/v1/admin/me/recovery-codes", `{}`, fullKind, 404},
		{"extra route segment", usersPath + "/one/two/onboarding-token", `{}`, fullKind, 404},
		{"unknown lifecycle command", usersPath + "/" + exampleUUID + "/delete", `{}`, fullKind, 404},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := postAccountCommand(t, server, tc.path, tc.body, tc.kind)
			if res.StatusCode != tc.status {
				t.Fatalf("status %d want %d", res.StatusCode, tc.status)
			}
			if len(res.Cookies()) != 0 {
				t.Fatal("rejected request changed session cookies")
			}
		})
	}
	if service.calls != 0 {
		t.Fatal("invalid input or restricted routing reached service")
	}
}

func TestUserCreationUsesVerifiedSessionAndPrivateDTO(t *testing.T) {
	service := &fakeUserCreation{}
	server := newAdminTLSServer(t, service)
	const password = "synthetic account password"
	res := postAccountCommand(t, server, usersPath, `{"login":"docs-editor","password":"`+password+`"}`, fullKind)
	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || service.password != password || len(out) != 4 || out["state"] != accountActiveFixtureState || out["login"] != "docs-editor" || out["id"] != exampleUUID || out["version"] != float64(1) || len(res.Cookies()) != 0 {
		t.Fatal("expected the safe active account without changing the session")
	}
	assertVerifiedAccountRequest(t, service.req, res)
}

func TestUserCreationServiceErrorsPreserveHTTPMeaning(t *testing.T) {
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{identity.ErrAuthenticationRequired, 401, authenticationCode},
		{identity.ErrPermissionDenied, 403, "permission_denied"},
		{identity.ErrStepUpRequired, 403, "step_up_required"},
		{identity.ErrVersionConflict, 409, "version_conflict"},
		{identity.ErrInvalidTransition, 409, "invalid_transition"},
		{identity.ErrNotFound, 404, "not_found"},
		{identity.ErrValidation, 400, validationCode},
		{identity.ErrCSRF, 403, csrfCode},
		{identity.ErrRateLimited, 429, "rate_limited"},
		{errors.New("database failed with private details"), 503, "security_unavailable"},
	} {
		t.Run(tc.code, func(t *testing.T) {
			service := &fakeUserCreation{fakeAccountCommands: fakeAccountCommands{commandErr: tc.err}}
			server := newAdminTLSServer(t, service)
			res := postAccountCommand(t, server, usersPath, `{"login":"editor","password":"synthetic password"}`, fullKind)
			var out authProblem
			if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
				t.Fatal(err)
			}
			if res.StatusCode != tc.status || out.Code != tc.code || len(res.Cookies()) != 0 {
				t.Fatal("wrong failure mapping", res.StatusCode, out.Code)
			}
			if tc.status == 429 && res.Header.Get("Retry-After") != "900" {
				t.Fatal("rate limit lost retry delay")
			}
		})
	}
}

func assertVerifiedAccountRequest(t *testing.T, req identity.AuthRequest, res *http.Response) {
	t.Helper()
	if req.Token != testToken || req.CSRF != testToken || req.RequestID == "" || req.RequestID != res.Header.Get("X-Request-ID") || !req.ClientIP.IsLoopback() {
		t.Fatal("account command lost verified session or audit correlation")
	}
}
