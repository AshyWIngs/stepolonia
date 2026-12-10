package adminhttp

import (
	"context"
	"net/http"
	"reflect"
	"strings"

	"stepolonia/apps/api/internal/identity"
)

// UserCreationService supplies the authorized account creation command.
type UserCreationService interface {
	CreatePasswordUser(context.Context, identity.AuthRequest, string, string) (identity.User, error)
}

var _ UserCreationService = (*identity.AuthService)(nil)

const (
	usersPath = "/api/v1/admin/users"
)

const (
	createUserOperation  = "usersCreate"
	expectedVersionField = "expected_version"
)

var userRoutes = map[string][]route{
	userPath:         {getUserRoute},
	activateUserPath: {activateUserRoute},
	disableUserPath:  {disableUserRoute},
	userRolesPath:    {readUserRolesRoute, replaceUserRolesRoute},
	usersPath: {listUsersRoute, {kind: fullKind, fields: requestFields(passwordSignInInput{}), method: http.MethodPost, operationID: createUserOperation, summary: "Create an account with a password", response: safeUserSchema,
		description: "Requires a full session, the current CSRF token, users.create permission and password authentication no older than five minutes. Creates an active account with the supplied password and no roles or sessions. The write and audit commit atomically. The response does not contain the password or hash."}},
}

func resolveRoute(path, method string, draftEditorEnabled bool) (route, routeTarget, bool) {
	if strings.HasPrefix(path, authPrefix+"/") {
		key := strings.TrimPrefix(path, authPrefix)
		rt, ok := routes[key]
		return rt, routeTarget{path: key}, ok
	}
	if target, ok := contentAssigneesTarget(path); ok {
		return routeForMethod(method, []route{readContentAssigneesRoute, replaceContentAssigneesRoute}), target, true
	}
	if draftEditorEnabled {
		rt, target, ok := resolveContentEditorRoute(path, method)
		if ok {
			return rt, target, true
		}
	}
	key, id, candidates := staticAdminRoutes(path)
	if len(candidates) == 0 {
		return route{}, routeTarget{}, false
	}
	return routeForMethod(method, candidates), routeTarget{path: key, id: id}, true
}

func resolveContentEditorRoute(path, method string) (route, routeTarget, bool) {
	if path == portalHomePath {
		return routeForMethod(method, []route{readPortalHomeRoute, changeHomeRoute}), routeTarget{path: path}, true
	}
	if path == portalHomeCandidatesPath {
		return portalHomeCandidatesRoute, routeTarget{path: path}, true
	}
	if target, ok := createDraftTarget(path); ok {
		return routeForMethod(method, collectionDraftRoutes), target, true
	}
	if target, ok := contentDraftTarget(path); ok {
		return routeForMethod(method, itemDraftRoutes), target, true
	}
	if target, ok := uploadImageTarget(path); ok {
		return uploadImageRoute, target, true
	}
	if target, rt, ok := draftCandidateTarget(path); ok {
		return rt, target, true
	}
	if target, rt, ok := registryTarget(path, method); ok {
		return rt, target, true
	}
	if target, rt, ok := contentMetadataTarget(path); ok {
		return rt, target, true
	}
	return route{}, routeTarget{}, false
}

func routeForMethod(method string, candidates []route) route {
	for _, rt := range candidates {
		if rt.method == method {
			return rt
		}
	}
	return candidates[0]
}

func staticAdminRoutes(path string) (string, string, []route) {
	if candidates := adminUIRoutes[path]; candidates != nil {
		return path, "", candidates
	}
	if path == roleGrantOptionsPath {
		return path, "", []route{readRoleGrantOptionsRoute}
	}
	if key, id := accountTarget(path); key != "" {
		return key, id, []route{accountRoutes[key]}
	}
	switch path {
	case sessionPolicyPath:
		return path, "", sessionPolicyRoutes
	case ratePolicyPath:
		return path, "", ratePolicyRoutes
	}
	if candidates := settingsRoutes[path]; candidates != nil {
		return path, "", candidates
	}
	key, id := userRoutePath(path)
	if key == targetSessionsPath {
		return key, id, []route{accountRoutes[key]}
	}
	if candidates := userRoutes[key]; candidates != nil {
		return key, id, candidates
	}
	key, id = roleRoutePath(path)
	return key, id, roleRoutes[key]
}

func userRoutePath(path string) (string, string) {
	if path == usersPath {
		return usersPath, ""
	}
	if !strings.HasPrefix(path, usersPath+"/") {
		return "", ""
	}
	segments := strings.Split(strings.TrimPrefix(path, usersPath+"/"), "/")
	if segments[0] == "" {
		return "", ""
	}
	if len(segments) == 1 {
		return userPath, segments[0]
	}
	if len(segments) == 2 {
		switch segments[1] {
		case "activate":
			return activateUserPath, segments[0]
		case "disable":
			return disableUserPath, segments[0]
		case "roles":
			return userRolesPath, segments[0]
		case "sessions":
			return targetSessionsPath, segments[0]
		}
	}
	return "", ""
}

func (h *handler) executeCreateUser(w http.ResponseWriter, r *http.Request, req identity.AuthRequest, input credentials) {
	service, ok := h.service.(UserCreationService)
	if !ok {
		writeError(w, identity.ErrSecurityUnavailable)
		return
	}
	user, err := service.CreatePasswordUser(r.Context(), req, input.Login, input.Password)
	if err != nil {
		writeError(w, err)
		return
	}
	respond(w, safeUser(user))
}

func requestFields(input any) string {
	typ := reflect.TypeOf(input)
	fields := make([]string, typ.NumField())
	for i := range fields {
		fields[i] = strings.Split(typ.Field(i).Tag.Get("json"), ",")[0]
	}
	return strings.Join(fields, ",")
}

func routeMethods(path string) string {
	switch path {
	case uploadImagePath:
		return http.MethodPost
	case sessionPolicyPath, contentAssigneesPath, portalHomePath:
		return "GET, PUT"
	case roleGrantOptionsPath, draftMetadataPath, registryRenderersPath, adminEntryPath, adminCatalogPath, portalHomeCandidatesPath:
		return http.MethodGet
	case contentCollectionsPath, ratePolicyPath:
		return "GET, POST"
	case registryCollectionPath:
		return "GET, PATCH"
	}
	if rt, ok := accountRoutes[path]; ok {
		return rt.method
	}
	if rt, ok := draftCandidateRoutes[path]; ok {
		return rt.method
	}
	if path == createDraftPath {
		return listDraftsRoute.method + ", " + createDraftRoute.method
	}
	if path == contentDraftPath {
		return readDraftRoute.method + ", " + saveDraftRoute.method
	}
	if rt, ok := routes[path]; ok {
		return rt.method
	}
	methods := make([]string, 0, len(userRoutes[path]))
	candidates := userRoutes[path]
	if routes := settingsRoutes[path]; routes != nil {
		candidates = routes
	}
	if isRoleRoute(path) {
		candidates = roleRoutes[path]
	}
	for _, rt := range candidates {
		methods = append(methods, rt.method)
	}
	return strings.Join(methods, ", ")
}
