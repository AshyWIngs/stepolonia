package adminintegration

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"stepolonia/apps/api/internal/identity"
)

func TestBootstrapPasswordOnlyIntegration(t *testing.T) {
	db, _, _ := bootstrapFixture(t)
	ctx := context.Background()
	_, err := db.Exec(`INSERT INTO public.security_audit(id,operation,result,reason)
VALUES(gen_random_uuid(),'settings.initialized','success','')`)
	requireNoError(t, err)
	config := identity.AuthConfig{Site: bootstrapTestSite}
	bootstrap, err := identity.NewBootstrapService(db, config)
	requireNoError(t, err)
	requireNoError(t, bootstrap.Bootstrap(ctx, bootstrapTestLogin, bootstrapTestPassphrase))
	if err := bootstrap.Bootstrap(ctx, bootstrapTestLogin, bootstrapTestPassphrase); err == nil {
		t.Fatal("completed bootstrap could be repeated")
	}
	var clean bool
	requireNoError(t, db.QueryRow(`SELECT bootstrap_completed
AND EXISTS (SELECT 1 FROM public.users WHERE id=bootstrap_user_id AND state='active' AND password_hash LIKE '$argon2id$%')
AND EXISTS (SELECT 1 FROM public.user_roles JOIN public.roles ON roles.id=user_roles.role_id WHERE user_id=bootstrap_user_id AND name='Site Admin')
AND NOT EXISTS (SELECT 1 FROM public.mfa_totp)
AND NOT EXISTS (SELECT 1 FROM public.recovery_codes)
FROM public.security_state`).Scan(&clean))
	if !clean {
		t.Fatal("bootstrap did not activate exactly the password administrator")
	}
	service, err := identity.NewAuthService(db, config)
	requireNoError(t, err)
	requireNoError(t, service.CheckReady(ctx))
	full := authFull(t, authFixtureState{db: db, service: service})
	requireNoError(t, service.WithSession(ctx, authReq(full), true, authAllow))
}

func TestAuthPasswordAccountCreationHTTPSIntegration(t *testing.T) {
	f := newAuthHTTPFixture(t)
	admin := authReq(authFull(t, f.state))
	const login = "password-account@example.test"
	const password = "Synthetic independent password 42!"
	body, err := passwordCredentialsJSON(login, password)
	requireNoError(t, err)
	noCSRF := admin
	noCSRF.CSRF = ""
	accountCall(t, f, noCSRF, http.MethodPost, onboardingUsersPath, string(body), http.StatusForbidden)
	accountCall(t, f, admin, http.MethodPost, onboardingUsersPath, `{"login":"no-password"}`, http.StatusBadRequest)
	created := accountCall(t, f, admin, http.MethodPost, onboardingUsersPath, string(body), http.StatusOK)
	var user map[string]any
	requireNoError(t, json.Unmarshal([]byte(created), &user))
	if len(user) != 4 || user["login"] != login || user["state"] != activeAccountFixtureState || user["version"] != float64(1) {
		t.Fatal("created account response is not the safe active projection")
	}
	id, ok := user["id"].(string)
	if !ok || id == "" {
		t.Fatal("created account lacks an identifier")
	}
	accountCall(t, f, admin, http.MethodPost, onboardingUsersPath, string(body), http.StatusConflict)
	var onlyPassword bool
	requireNoError(t, f.state.db.QueryRow(`SELECT password_hash LIKE '$argon2id$%'
AND NOT EXISTS (SELECT 1 FROM public.user_roles WHERE user_id=$1)
AND NOT EXISTS (SELECT 1 FROM public.sessions WHERE user_id=$1)
AND NOT EXISTS (SELECT 1 FROM public.mfa_totp WHERE user_id=$1)
AND NOT EXISTS (SELECT 1 FROM public.onboarding_tokens WHERE user_id=$1)
AND EXISTS (SELECT 1 FROM public.security_audit WHERE operation='users.created' AND result='success' AND actor_id=$2 AND target_id=$1)
FROM public.users WHERE id=$1`, id, f.state.user).Scan(&onlyPassword))
	if !onlyPassword {
		t.Fatal("created account has unexpected security data or missing audit")
	}
	ctx := context.Background()
	pre, err := f.state.service.NewPreauth(ctx)
	requireNoError(t, err)
	full, err := f.state.service.Login(ctx, authReq(pre), login, password)
	requireNoError(t, err)
	accountCall(t, f, authReq(full), http.MethodPost, onboardingUsersPath, `{"login":"unauthorized","password":"Another synthetic password"}`, http.StatusForbidden)
	role := createAssignedTestRole(t, f.state, "Audit reader", activeRoleFixtureState, id)
	addTestInstallationGrant(t, f.state, role, "audit.read")
	auditPath := accountAuditHTTPPath + "?limit=20"
	visible := accountCall(t, f, admin, http.MethodGet, auditPath, "", http.StatusOK)
	restricted := accountCall(t, f, authReq(full), http.MethodGet, auditPath, "", http.StatusOK)
	adminLogin := fmt.Sprintf(`"actor_login":%q`, bootstrapTestLogin)
	accountLogin := fmt.Sprintf(`"target_login":%q`, login)
	if !strings.Contains(visible, adminLogin) || strings.Contains(restricted, adminLogin) ||
		!strings.Contains(restricted, accountLogin) {
		t.Fatal("audit projection must respect account-read authority and resolve the caller's own login")
	}
	for _, retired := range []string{
		"/api/v1/admin/auth/mfa/verify",
		"/api/v1/admin/auth/recovery",
		"/api/v1/admin/auth/enrollment",
		onboardingUsersPath + "/" + id + "/onboarding-token",
	} {
		accountCall(t, f, admin, http.MethodPost, retired, "{}", http.StatusNotFound)
	}
	var audit string
	requireNoError(t, f.state.db.QueryRow(securityAuditFixtureTextSQL).Scan(&audit))
	for _, secret := range []string{password, full.Token, full.CSRF, "$argon2id$"} {
		if strings.Contains(audit, secret) {
			t.Fatal("credential material in audit")
		}
	}
}

func TestAuthPasswordAccountCreationAuditRollbackIntegration(t *testing.T) {
	f := newRestrictedAuthHTTPFixture(t).state
	ctx := context.Background()
	admin := authReq(authFull(t, f))
	_, err := f.db.Exec(`ALTER TABLE public.security_audit ADD CONSTRAINT test_reject_account_audit CHECK(operation<>'users.created' OR result<>'success')`)
	requireNoError(t, err)
	const login = "rolled-back-password-account"
	_, err = f.service.CreatePasswordUser(ctx, admin, login, bootstrapTestPassphrase)
	if !errors.Is(err, identity.ErrSecurityUnavailable) {
		t.Fatalf("expected failure when audit cannot commit: %v", err)
	}
	var id string
	err = f.db.QueryRow(`SELECT id::text FROM public.users WHERE login_key=$1`, login).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("failed audit left an account")
	}
}
