package adminhttp

import (
	"context"
	"net/http"
	"strings"
	"time"

	"stepolonia/apps/api/internal/identity"
)

const (
	accountPath           = "/api/v1/admin/me"
	accountPasswordPath   = accountPath + "/password"
	accountSessionsPath   = "/api/v1/admin/sessions"
	targetSessionsPath    = userPath + "/sessions"
	revokeSessionPath     = accountSessionsPath + "/{id}/revoke"
	revokeAllSessionsPath = accountSessionsPath + "/revoke-all"
	auditPath             = "/api/v1/admin/audit"

	accountProfileOperation     = "accountReadProfile"
	accountPasswordOperation    = "accountChangePassword"
	listSessionsOperation       = "accountListSessions"
	listTargetSessionsOperation = "accountListTargetSessions"
	revokeSessionOperation      = "accountRevokeSession"
	revokeAllSessionsOperation  = "accountRevokeAllSessions"
	listAuditOperation          = "listSecurityAudit"
	accountProfileSchema        = "AccountProfile"
	accountSessionsSchema       = "AccountSessions"
	auditListSchema             = "SecurityAuditPage"
)

type accountService interface {
	ReadAccountProfile(context.Context, identity.AuthRequest) (identity.AccountProfile, error)
	ListAccountSessions(context.Context, identity.AuthRequest, string, identity.AccountPage) ([]identity.AccountSession, error)
	RevokeAccountSession(context.Context, identity.AuthRequest, string) (bool, error)
	RevokeAll(context.Context, identity.AuthRequest) error
	ListSecurityAudit(context.Context, identity.AuthRequest, identity.AccountPage) ([]identity.SecurityAuditEntry, error)
	ChangeAccountPassword(context.Context, identity.AuthRequest, string) error
}

var _ accountService = (*identity.AuthService)(nil)

var accountRoutes = map[string]route{
	accountPath: {kind: fullKind, method: http.MethodGet, operationID: accountProfileOperation, response: accountProfileSchema,
		summary: "Read the signed-in account", description: "Returns the identifier and login of the signed-in account."},
	accountPasswordPath: {kind: fullKind, method: http.MethodPost, operationID: accountPasswordOperation, fields: credentialPasswordField,
		summary: "Change the signed-in account password", description: "Requires fresh password authentication. Revokes all account sessions and clears browser cookies after commit."},
	accountSessionsPath: {kind: fullKind, method: http.MethodGet, operationID: listSessionsOperation, response: accountSessionsSchema,
		summary: "List the signed-in account's active sessions", description: "Reports a bounded page of active full sessions in descending creation order. Identifiers cannot be used as authentication credentials."},
	targetSessionsPath: {kind: fullKind, method: http.MethodGet, operationID: listTargetSessionsOperation, response: accountSessionsSchema,
		summary: "List active sessions for a selected account", description: "Requires sessions.revoke_any, a target inside the actor's delegation envelope and fresh password authentication for another account. Returns only full-session metadata."},
	revokeSessionPath: {kind: fullKind, method: http.MethodPost, operationID: revokeSessionOperation,
		summary: "Revoke a full session", description: "Send an empty object. Revoking another account's session additionally requires sessions.revoke_any, an eligible target and fresh password authentication. Revoking the current session clears the browser cookies."},
	revokeAllSessionsPath: {kind: fullKind, method: http.MethodPost, operationID: revokeAllSessionsOperation,
		summary: "Revoke all sessions for the signed-in account", description: "Requires fresh password authentication. Send an empty object. Revokes all sessions for the current account and clears browser cookies."},
	auditPath: {kind: fullKind, method: http.MethodGet, operationID: listAuditOperation, response: auditListSchema,
		summary: "List security audit events", description: "Requires audit.read. Returns a bounded page in descending event order with immutable identifiers and reason codes. Includes account logins for the caller's account or when the caller has users.read. Excludes secrets and arbitrary event details."},
}

func accountTarget(path string) (string, string) {
	if _, ok := accountRoutes[path]; ok && path != revokeSessionPath {
		return path, ""
	}
	id, ok := strings.CutPrefix(path, accountSessionsPath+"/")
	if !ok {
		return "", ""
	}
	id, ok = strings.CutSuffix(id, "/revoke")
	if ok && id != "" && !strings.ContainsRune(id, '/') {
		return revokeSessionPath, id
	}
	return "", ""
}

type accountProfileResponse struct {
	ID    string `json:"id" format:"uuid"`
	Login string `json:"login"`
}

type accountSessionResponse struct {
	ID        string    `json:"id" format:"uuid"`
	CreatedAt time.Time `json:"created_at"`
	LastSeen  time.Time `json:"last_seen"`
	ExpiresAt time.Time `json:"expires_at"`
	Current   bool      `json:"current"`
}

type auditEntryResponse struct {
	ID          string    `json:"id" format:"uuid"`
	OccurredAt  time.Time `json:"occurred_at"`
	Operation   string    `json:"operation"`
	Result      string    `json:"result"`
	Reason      string    `json:"reason,omitempty"`
	ActorID     string    `json:"actor_id,omitempty" format:"uuid"`
	TargetID    string    `json:"target_id,omitempty" format:"uuid"`
	ActorLogin  string    `json:"actor_login,omitempty"`
	TargetLogin string    `json:"target_login,omitempty"`
	RequestID   string    `json:"request_id,omitempty" format:"uuid"`
}

type accountPageResponse[T any] struct {
	Items []T `json:"items"`
}

func (h *handler) serveAccount(w http.ResponseWriter, r *http.Request, rt route, target routeTarget, ip string) {
	service, ok := h.service.(accountService)
	if !ok {
		writeError(w, identity.ErrSecurityUnavailable)
		return
	}
	if rt.method == http.MethodGet {
		h.serveAccountRead(w, r, rt, target.id, ip, service)
		return
	}
	req, ok := replacementRequest(w, r, rt, ip)
	if !ok {
		return
	}
	input, code, status := readCredentials(w, r, rt.fields)
	if code != "" {
		problem(w, status, code)
		return
	}
	executeAccountWrite(w, r, service, req, rt.operationID, target.id, input.Password)
}

func (h *handler) serveAccountRead(w http.ResponseWriter, r *http.Request, rt route, id, ip string, service accountService) {
	if r.ContentLength != 0 || len(r.TransferEncoding) != 0 {
		writeError(w, identity.ErrValidation)
		return
	}
	req, _, err := requestSession(r, fullKind, ip)
	if err != nil {
		writeError(w, err)
		return
	}
	switch rt.operationID {
	case accountProfileOperation:
		if r.URL.RawQuery != "" {
			writeError(w, identity.ErrValidation)
			return
		}
		profile, err := service.ReadAccountProfile(r.Context(), req)
		if err != nil {
			writeError(w, err)
			return
		}
		respond(w, accountProfileResponse{ID: profile.ID, Login: profile.Login})
	case listSessionsOperation, listTargetSessionsOperation, listAuditOperation:
		listAccountResource(w, r, req, service, rt.operationID, id)
	}
}

func listAccountResource(w http.ResponseWriter, r *http.Request, req identity.AuthRequest, service accountService, operation, id string) {
	limit, offset, err := boundedPage(r.URL.RawQuery, identity.DefaultAccountPageLimit, identity.MaxAccountPageLimit, identity.MaxAccountPageOffset)
	if err != nil {
		writeError(w, err)
		return
	}
	page := identity.AccountPage{Limit: limit, Offset: offset}
	if operation != listAuditOperation {
		items, err := service.ListAccountSessions(r.Context(), req, id, page)
		if err != nil {
			writeError(w, err)
			return
		}
		out := make([]accountSessionResponse, 0, len(items))
		for _, item := range items {
			out = append(out, accountSessionResponse(item))
		}
		respond(w, accountPageResponse[accountSessionResponse]{Items: out})
		return
	}
	items, err := service.ListSecurityAudit(r.Context(), req, page)
	if err != nil {
		writeError(w, err)
		return
	}
	out := make([]auditEntryResponse, 0, len(items))
	for _, item := range items {
		out = append(out, auditEntryResponse{ID: item.ID, OccurredAt: item.OccurredAt, Operation: item.Operation, Result: item.Result,
			Reason: item.Reason, ActorID: item.ActorID, TargetID: item.TargetID, RequestID: item.RequestID,
			ActorLogin: item.ActorLogin, TargetLogin: item.TargetLogin})
	}
	respond(w, accountPageResponse[auditEntryResponse]{Items: out})
}

func executeAccountWrite(w http.ResponseWriter, r *http.Request, service accountService, req identity.AuthRequest, operation, id, password string) {
	ctx := r.Context()
	var err error
	clearSessionCookies := true
	switch operation {
	case accountPasswordOperation:
		err = service.ChangeAccountPassword(ctx, req, password)
	case revokeSessionOperation:
		clearSessionCookies, err = service.RevokeAccountSession(ctx, req, id)
	case revokeAllSessionsOperation:
		err = service.RevokeAll(ctx, req)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	if clearSessionCookies {
		clearCookies(w)
	}
	w.WriteHeader(http.StatusNoContent)
}
