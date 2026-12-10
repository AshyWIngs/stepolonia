package adminhttp

import (
	"encoding/json"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/content"
	"stepolonia/apps/api/internal/identity"
	"stepolonia/apps/api/internal/publication"
)

const dateTimeFormat = "date-time"

// OpenAPIJSON exports the private administration contract.
func OpenAPIJSON() ([]byte, error) {
	return json.Marshal(OpenAPI())
}

// OpenAPI builds a private document from the administration route registry.
func OpenAPI() *huma.OpenAPI {
	registry := huma.NewMapRegistry(schemaPrefix, huma.DefaultSchemaNamer)
	for name, schema := range privateSchemas() {
		registry.Map()[name] = schema
	}
	paths := map[string]*huma.PathItem{}
	for path, methods := range privateRoutes() {
		for _, rt := range methods {
			item := paths[path]
			if item == nil {
				item = &huma.PathItem{}
			}
			var op *huma.Operation
			switch rt.operationID {
			case uploadImageOperation:
				op = imageUploadContract()
			case adminEntryOperation, adminCatalogOperation:
				op = adminUIOperation(rt, registry.Map()[rt.response].Examples[0])
			default:
				op = privateOperationSchema(registry, path, rt)
			}
			switch rt.method {
			case http.MethodGet:
				item.Get = op
			case http.MethodPatch:
				item.Patch = op
			case http.MethodPut:
				item.Put = op
			case http.MethodDelete:
				item.Delete = op
			case http.MethodPost:
				item.Post = op
			}
			paths[path] = item
		}
	}
	return &huma.OpenAPI{
		OpenAPI: "3.1.0",
		Info:    &huma.Info{Title: "Private Administration API", Version: "1.0.0", Description: "Password sign-in, account creation, safe account reads, versioned activation, disable and membership replacement, role policy management, content assignee replacement, empty draft creation, scoped draft listing, projected draft reads, scalar draft editing, readiness and publication. This private contract is excluded from the public TypeScript SDK. Examples are synthetic and never authenticate. Flow: GET csrf, POST login; replace X-CSRF-Token after every successful token response. " + boundaryDescription},
		Tags:    authTags(),
		Servers: []*huma.Server{{URL: "/", Description: "Current installation; authentication requires its canonical HTTPS origin."}},
		Paths:   paths, Components: &huma.Components{Schemas: registry, SecuritySchemes: authSecuritySchemes()},
	}
}

const openAPIPathParameter = "path"
const openAPIHeaderParameter = "header"
const openAPIQueryParameter = "query"

func privateOperationSchema(registry huma.Registry, path string, rt route) *huma.Operation {
	op := &huma.Operation{OperationID: rt.operationID, Summary: rt.summary, Description: rt.description + " " + boundaryDescription, Tags: []string{authTag(rt)}, Parameters: authParameters(rt), Responses: authResponses(rt), Security: authSecurity(rt)}
	if rt.method != http.MethodGet {
		op.RequestBody = privateRequestBody(registry, rt)
	}
	if strings.Contains(path, "{id}") {
		target := "account"
		if authTag(rt) == rolesTag {
			target = "role"
		} else if rt.operationID == revokeSessionOperation {
			target = "session"
		}
		op.Parameters = append(op.Parameters, &huma.Param{Name: "id", In: openAPIPathParameter, Required: true, Description: "Target " + target + " UUID; never selects the actor or grants permissions.", Schema: uuidSchema(exampleUUID)})
	}
	switch rt.operationID {
	case portalHomeCandidatesOperation:
		op.Parameters = append(op.Parameters, portalHomeCandidateParameters()...)
	case readLanguagesOperation:
		op.Parameters = append(op.Parameters, &huma.Param{Name: languageCodeField, In: openAPIQueryParameter, Description: "Optional BCP 47 code. An unknown code returns an empty list.", Schema: languageCodeSchema()})
	case readLanguageDefinitionOperation:
		op.Parameters = append(op.Parameters, &huma.Param{Name: languageCodeField, In: openAPIQueryParameter, Required: true, Description: "BCP 47 code of the definition to export. An unknown code returns 404.", Schema: languageCodeSchema()})
	case createDraftOperation:
		op.Parameters = append(op.Parameters, contentTypeParameter("Collection in which to create the draft."))
	case listDraftsOperation:
		op.Parameters = append(op.Parameters, contentTypeParameter("Collection whose accessible drafts to list."))
		op.Parameters = append(op.Parameters, privatePageParameters(identity.DefaultDraftPageLimit, identity.MaxDraftPageLimit, identity.MaxDraftPageOffset)...)
		op.Parameters = append(op.Parameters,
			&huma.Param{Name: draftTitleQuery, In: openAPIQueryParameter, Schema: &huma.Schema{Type: huma.TypeString, MinLength: intPointer(1), MaxLength: intPointer(identity.MaxDraftTitleQueryChars)},
				Description: "Case-insensitive literal substring of an authorized draft title. Cannot be combined with item_id."},
			&huma.Param{Name: itemIDField, In: openAPIQueryParameter, Schema: uuidSchema(exampleUUID),
				Description: "Find an authorized draft with a readable title by UUID. Cannot be combined with filters."},
			&huma.Param{Name: publication.FromQuery, In: openAPIQueryParameter, Schema: &huma.Schema{Type: huma.TypeString, Format: dateTimeFormat},
				Description: "Inclusive publication timestamp. Matches a current translation with a timestamp at or after this value."},
			&huma.Param{Name: publication.BeforeQuery, In: openAPIQueryParameter, Schema: &huma.Schema{Type: huma.TypeString, Format: dateTimeFormat},
				Description: "Exclusive publication timestamp. Matches a current translation with a timestamp before this value."},
			&huma.Param{Name: publication.SortQuery, In: openAPIQueryParameter, Schema: &huma.Schema{Type: huma.TypeString, Enum: []any{publication.Newest, publication.Oldest}},
				Description: "Sort by the most recent matching translation. Unpublished drafts come last."},
		)
	case listSessionsOperation, listTargetSessionsOperation, listAuditOperation:
		op.Parameters = append(op.Parameters, privatePageParameters(identity.DefaultAccountPageLimit, identity.MaxAccountPageLimit, identity.MaxAccountPageOffset)...)
	case listCollectionsOperation:
		op.Parameters = append(op.Parameters, privatePageParameters(identity.DefaultDraftPageLimit, identity.MaxDraftPageLimit, identity.MaxDraftPageOffset)...)
	case readPresentationsOperation, savePresentationOperation, publishPresentationOperation, previewPresentationOperation, registryReadOperation, registryReviseOperation, registryAvailabilityOperation, registryNamesOperation, registryIconOperation, registryFieldChangesOperation, registryFieldVisibilityOperation, registryFieldRetirementOperation:
		op.Parameters = append(op.Parameters, contentTypeParameter("Collection to manage."))
	default:
		if strings.Contains(path, "{"+itemIDField+"}") {
			op.Parameters = append(op.Parameters, contentItemParameters()...)
		}
	}
	return op
}

func privateRequestBody(registry huma.Registry, rt route) *huma.RequestBody {

	if isRegistryOperation(rt.operationID) {
		return registryRequestBody(registry, rt.operationID)
	}
	if rt.operationID == changeHomeOperation {
		return draftCandidateRequestBody(registry, rt.operationID, changeHomeSchema)
	}
	if schema, ok := draftCandidateContracts[rt.operationID]; ok {
		return draftCandidateRequestBody(registry, rt.operationID, schema)
	}
	if rt.operationID == createDraftOperation {
		return createDraftRequestBody(registry)
	}
	name := rt.operationID + "Request"
	if schema := securityPolicyRequestSchema(rt.operationID); schema != nil {
		registry.Map()[name] = schema
		return &huma.RequestBody{Required: true, Description: "A JSON object up to 4096 bytes. Unknown, duplicate and null properties are rejected.", Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(name), Example: schema.Examples[0]}}}
	}
	if schema := settingsRequestSchema(rt.operationID); schema != nil {
		registry.Map()[name] = schema
		return &huma.RequestBody{Required: true, Description: settingsRequestDescription(rt), Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(name), Example: schema.Examples[0]}}}
	}
	if rt.operationID == replaceUserRolesOperation {
		schema, example := userRolesRequestSchema(rt)
		registry.Map()[name] = schema
		return &huma.RequestBody{Required: true, Description: "One JSON object, at most 4096 bytes. Supply the complete role_ids array and positive expected_version. Unknown or duplicate keys, null, incorrect types and trailing JSON are rejected.", Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(name), Example: example}}}
	}
	if rt.operationID == replaceContentAssigneesOperation {
		schema, example := contentAssigneesRequest()
		registry.Map()[name] = schema
		return &huma.RequestBody{Required: true, Description: "One JSON object, at most 4096 bytes. Supply the complete assignee_ids array and a canonical positive int64 string as expected_version. Unknown or duplicate keys, null, incorrect types and trailing JSON are rejected.", Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(name), Example: example}}}
	}
	if rt.operationID == saveDraftOperation {
		registry.Map()[name] = draftRequestContract
		return &huma.RequestBody{Required: true, Description: "One JSON object, at most 262144 bytes. Send a canonical positive int64 string for expected_version and schema_no. Duplicate or unknown properties, null and trailing JSON are rejected.", Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(name), Example: draftRequestExample()}}}
	}
	schema, example := credentialSchema(rt)
	description := "One JSON object, at most 4096 bytes. Unknown or duplicate keys, null, incorrect scalar types and trailing JSON are rejected. All listed credential fields are required for a successful command. Missing strings decode as empty strings and fail service checks with the documented generic error; expected_version is a required positive integer. Examples are synthetic. Replace any blank password with your own value before execution."
	if authTag(rt) == rolesTag {
		schema, example, description = roleRequestBodyContract(rt)
	}
	registry.Map()[name] = schema
	return &huma.RequestBody{Required: true, Description: description, Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(name), Example: example}}}
}

func securityPolicyRequestSchema(operationID string) *huma.Schema {
	switch operationID {
	case replaceSessionPolicyOperation:
		return sessionPolicyRequestContract
	case replaceRatePolicyOperation:
		return ratePolicyContract
	default:
		return nil
	}
}

func authSecurity(rt route) []map[string][]string {
	security := []map[string][]string{}
	for _, kind := range sortedCookieKinds() {
		if rt.kind == "" || kind == rt.kind {
			security = append(security, map[string][]string{cookieNames[kind]: {}})
		}
	}
	if rt.operationID == csrfOperation {
		security = append(security, map[string][]string{})
	}
	return security
}

func authSecuritySchemes() map[string]*huma.SecurityScheme {
	schemes := map[string]*huma.SecurityScheme{}
	for kind, name := range cookieNames {
		schemes[name] = &huma.SecurityScheme{Type: "apiKey", In: "cookie", Name: name,
			Description: "Browser-managed " + kind + " session; exactly one recognized session cookie is allowed. Secure, HttpOnly, SameSite=Strict, Path=/, no Domain. Swagger cannot set an HttpOnly cookie manually; use the same-origin HTTPS flow."}
	}
	return schemes
}

const boundaryDescription = "Protected administration routes require the configured canonical HTTPS authority, with TLS directly or HTTPS asserted by an explicitly trusted proxy. POST, PUT, PATCH and DELETE require exactly one matching Origin, application/json (optionally charset=utf-8), one 43-character X-CSRF-Token and one matching session cookie. Protected GET accepts that Origin or both Sec-Fetch-Site: same-origin and a same-origin HTTPS Referer. Send only the query parameters documented for the operation. There is no cross-origin CORS access. Responses are Cache-Control: no-store and X-Content-Type-Options: nosniff. Browser-managed Origin, Referer and cookies cannot be forged through Swagger UI; plain HTTP development cannot exercise authentication."

const schemaPrefix = "#/components/schemas/"

func schemaRef(name string) *huma.Schema {
	return &huma.Schema{Ref: schemaPrefix + name}
}

func stringSchema(description string, examples ...any) *huma.Schema {
	return &huma.Schema{Type: huma.TypeString, Description: description, Examples: examples}
}

func credentialSchema(rt route) (*huma.Schema, map[string]any) {
	props := map[string]*huma.Schema{}
	example := map[string]any{}
	if rt.fields != "" {
		for _, field := range strings.Split(rt.fields, ",") {
			property := credentialProperty(rt, field)
			props[field] = property
			if field == credentialPasswordField {
				// Keep the editor visible without suggesting a usable credential.
				example[field] = ""
			} else {
				example[field] = property.Examples[0]
			}
		}
	}
	var required []string
	if rt.fields != "" {
		required = strings.Split(rt.fields, ",")
	}
	schema := closedObjectSchema("Private command input accepted by "+rt.operationID+". All listed fields are necessary for a successful command. expected_version is required for existing-account mutations; operations without input require an empty object.", props, required, example)
	if props[credentialPasswordField] != nil {
		// The blank form example belongs to the media type, outside schema examples.
		schema.Examples = nil
	}
	return schema, example
}

func credentialProperty(rt route, field string) *huma.Schema {
	var property *huma.Schema
	switch field {
	case "login":
		property = stringSchema("Account login normalized by Unicode NFC and case folding. The normalized value must be nonempty, at most 256 UTF-8 bytes, without surrounding whitespace, NUL, CR or LF. Invalid or unknown accounts use the same credential failure response.", "docs-editor")
		property.MinLength = intPointer(1)
		property.Pattern = `^[^\x00\r\n]+$`
		if rt.operationID == createUserOperation {
			property.Description = "New account login normalized by Unicode NFC and case folding. Must be nonempty, at most 256 UTF-8 bytes, without surrounding whitespace, NUL, CR or LF. Invalid input returns 400; an existing normalized login returns 409."
		}
	case expectedVersionField:
		property = &huma.Schema{Type: huma.TypeInteger, Format: "int64", Description: "Required positive current user version; checked under the write mutex to reject stale lifecycle mutations.", Minimum: floatPointer(1), Examples: []any{1}}
	case credentialPasswordField:
		property = stringSchema("Enter your current account password. It is case-sensitive UTF-8, at most 512 bytes, and never returned. Empty or incorrect values do not authenticate.")
		property.WriteOnly = true
		property.MinLength = intPointer(1)
		if rt.operationID == createUserOperation || rt.operationID == accountPasswordOperation {
			property.MinLength, property.MaxLength = intPointer(15), intPointer(128)
			property.Description = "Choose a new account password of 15 to 128 Unicode code points and at most 512 UTF-8 bytes. The blank example must be replaced. The password is never returned."
		}
	}
	return property
}

const (
	csrfResponseSchema        = "CSRFResponse"
	csrfSessionResponseSchema = "CSRFSessionResponse"
	safeUserSchema            = "SafeUser"
	userListSchema            = "UserList"
)

const exampleUUID = "11111111-1111-4111-8111-111111111111"

const syntheticCSRF = "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"

func privateSchemas() map[string]*huma.Schema {
	const csrfField = "csrf_token"
	csrf := stringSchema("Current session CSRF token. Send it verbatim as X-CSRF-Token on the next write; successful token responses replace the previous value.", syntheticCSRF)
	csrf.MinLength, csrf.MaxLength = intPointer(43), intPointer(43)
	csrf.Pattern = "^[A-Za-z0-9_-]{43}$"
	schemas := map[string]*huma.Schema{
		csrfResponseSchema: closedObjectSchema(
			"Successful session transition. The opaque session bearer stays in a Secure HttpOnly cookie and is never returned in JSON.",
			map[string]*huma.Schema{csrfField: csrf}, []string{csrfField}, csrfResponse{CSRFToken: syntheticCSRF}),
		csrfSessionResponseSchema: closedObjectSchema(
			"CSRF token and verified session kind. Only a full session can access administration. The session bearer stays in the browser-managed cookie.",
			map[string]*huma.Schema{csrfField: csrf, "session_kind": {Type: huma.TypeString, Description: "The session kind confirmed by the server.", Enum: []any{preauthKind, fullKind}, Examples: []any{preauthKind}}},
			[]string{csrfField, "session_kind"}, csrfSessionResponse{CSRFToken: syntheticCSRF, SessionKind: preauthKind}),
		"AuthProblem": responseDTOSchema(
			"Private transport problem; uses status, code and title only, without account existence or secret details. It is not the public Huma error model.",
			authProblem{Status: 401, Code: authenticationCode, Title: "Unauthorized"}),
		homeAssignmentSchema: homeAssignmentResponse(),
		portalHomeResponseSchema: responseDTOSchema(
			"The designated homepage item visible under the actor's current content read grants.",
			content.PortalHomeSelection{ItemID: exampleUUID, CollectionKey: "bulletins"}),
	}

	addAccountSchemas(schemas)
	addAccessReadSetSchemas(schemas)
	addRoleGrantOptionSchemas(schemas)
	addSettingsSchemas(schemas)
	addAdminUISchemas(schemas)
	schemas[sessionPolicySchema] = sessionPolicyResponseSchema()
	addRatePolicySchemas(schemas)
	addLifecycleSchemas(schemas)
	addRoleSchemas(schemas)
	addContentMetadataSchemas(schemas)
	addPortalHomeCandidateSchemas(schemas)
	addRegistrySchemas(schemas)
	schemas[contentAssigneesSchema] = contentAssigneesResultSchema()
	schemas[createdDraftSchema] = createdDraftResultSchema()
	for name, schema := range draftListSchemas() {
		schemas[name] = schema
	}
	schemas[contentDraftSchema] = draftResultSchema()
	schemas[readableDraftSchema] = draftReadSchema()
	schemas[publishedDraftSchema] = publishedDraftResultSchema()
	return schemas
}

func closedObjectSchema(description string, properties map[string]*huma.Schema, required []string, example any) *huma.Schema {
	return &huma.Schema{Type: huma.TypeObject, Description: description, Properties: properties, Required: required, AdditionalProperties: false, Examples: []any{example}}
}

func intPointer(value int) *int { return &value }

func floatPointer(value float64) *float64 { return &value }

func authParameters(rt route) []*huma.Param {
	params := []*huma.Param{{Name: originHeader, In: openAPIHeaderParameter, Required: rt.method != http.MethodGet,
		Description: "Exactly the configured canonical HTTPS origin. Browser-controlled; GET may instead use same-origin Fetch Metadata and Referer.",
		Schema:      stringSchema("Canonical installation origin without path.", "https://admin.example.test")}}
	if rt.method != http.MethodGet {
		schema := stringSchema("Session-bound anti-CSRF token.", syntheticCSRF)
		schema.MinLength, schema.MaxLength = intPointer(43), intPointer(43)
		params = append(params, &huma.Param{Name: "X-CSRF-Token", In: openAPIHeaderParameter, Required: true,
			Description: "Latest token returned by csrf or a successful session transition; must match the accompanying session. The synthetic example is not a credential.", Schema: schema})
	}
	if rt.operationID == listUsersOperation {
		params = append(params, userPageParameters()...)
	}
	if rt.operationID == listRolesOperation {
		params = append(params, rolePageParameters()...)
	}
	return params
}

func constantStringSchema(value string, examples ...any) *huma.Schema {
	schema := stringSchema("", examples...)
	schema.Const = value
	return schema
}

func authResponseHeaders() map[string]*huma.Param {
	return map[string]*huma.Param{
		requestIDHeader:          {Description: "Server-generated correlation identifier. Audited account, role and content mutations use a UUID shared with their audit events. Incoming header values are never trusted.", Schema: stringSchema("Opaque server request correlation identifier.")},
		"Cache-Control":          {Description: "Authentication data must never be cached.", Schema: constantStringSchema("no-store")},
		"X-Content-Type-Options": {Description: "Disables content sniffing.", Schema: constantStringSchema("nosniff")},
	}
}

const setCookieHeader = "Set-Cookie"

func sessionCookieHeader() *huma.Param {
	return &huma.Param{Description: "Clears all recognized session cookies. Token responses also set exactly one current cookie with Secure; HttpOnly; SameSite=Strict; Path=/ and an expiry, without Domain. Completion, cancellation and logout only clear cookies. Multiple Set-Cookie header lines are emitted; JSON never exposes the bearer.", Schema: stringSchema("Browser-managed session cookie updates; not a request Authorization header.")}
}

func authResponses(rt route) map[string]*huma.Response {
	responses := map[string]*huma.Response{}
	successHeaders := authResponseHeaders()
	tag := authTag(rt)
	addAuthCookieHeader(rt, successHeaders)
	if rt.response == "" {
		responses["204"] = &huma.Response{Description: authSuccessDescription(rt), Headers: successHeaders}
	} else {
		schema := privateSchemas()[rt.response]
		example := schema.Examples[0]
		if rt.roleState != nil {
			role := example.(roleResponse)
			role.State = rt.resultState
			role.Version = 2
			example = role
		}
		status := "200"
		if rt.operationID == registryCreateOperation {
			status = "201"
		}
		if rt.operationID == createDraftOperation {
			status = "201"
			successHeaders["Location"] = &huma.Param{
				Description: "Relative private URL of the created draft. GET still requires current read permission.",
				Schema:      stringSchema("Created draft URL.", adminContentPrefix+"article/"+exampleUUID),
			}
		}
		responses[status] = &huma.Response{Description: authSuccessDescription(rt), Headers: successHeaders, Content: map[string]*huma.MediaType{jsonMediaType: {Schema: schemaRef(rt.response), Example: example}}}
	}
	if tag == accountTag {
		success := responses["200"]
		if success == nil {
			success = responses["204"]
		}
		adjustAccountResponse(rt, success)
	}
	for status, codes := range privateErrorCodes(rt) {
		responses[strconv.Itoa(status)] = authErrorResponse(rt, status, codes)
	}
	return responses
}

func addAuthCookieHeader(rt route, headers map[string]*huma.Param) {
	if rt.operationID == csrfOperation {
		headers[setCookieHeader] = &huma.Param{Description: "Emitted only when starting preauthentication. The Secure HttpOnly cookie is retained during CSRF rotation.", Schema: stringSchema("Browser-managed preauthentication session cookie.")}
		return
	}
	switch authTag(rt) {
	case usersTag, rolesTag, contentAssigneesTag, contentDraftTag, settingsTag, registryTag, accountTag, sessionPolicyTag:
		return
	default:
		headers[setCookieHeader] = sessionCookieHeader()
	}
}

func privateErrorCodes(rt route) map[int][]string {
	if authTag(rt) == sessionPolicyTag {
		return securityPolicyErrorCodes(rt)
	}
	if rt.operationID == readUserRolesOperation || rt.operationID == readContentAssigneesOperation || rt.operationID == readRoleGrantOptionsOperation {
		return accessReadSetErrorCodes()
	}
	if isAccountOperation(rt.operationID) {
		return accountErrorCodes(rt)
	}
	if isRegistryOperation(rt.operationID) {
		return registryErrorCodes(rt)
	}
	if authTag(rt) == settingsTag {
		return settingsErrorCodes(rt)
	}
	return authErrorCodes(rt)
}

func authErrorCodes(rt route) map[int][]string {
	if authTag(rt) == contentDraftTag {
		return draftErrorCodes(rt)
	}
	if rt.operationID == replaceContentAssigneesOperation {
		return contentAssigneesErrorCodes()
	}
	if authTag(rt) == rolesTag {
		return roleErrorCodes(rt)
	}
	codes := map[int][]string{400: {validationCode}, 401: {authenticationCode, rejectedAuthenticationCode}, 403: {originCode, csrfCode}, 429: {rateLimitedCode}, 503: {securityUnavailableCode}}
	if rt.method == http.MethodGet {
		codes[401] = []string{authenticationCode}
		codes[403] = []string{originCode}
	} else {
		codes[405] = []string{methodNotAllowedCode}
		codes[413] = []string{bodyTooLargeCode}
	}
	if authTag(rt) == usersTag || authTag(rt) == rolesTag {
		codes[401] = []string{authenticationCode}
		codes[403] = []string{originCode, csrfCode, permissionCode, stepUpRequiredCode}
		codes[409] = []string{versionConflictCode, invalidTransitionCode}
		if rt.operationID != createUserOperation && rt.operationID != listUsersOperation {
			codes[404] = []string{notFoundCode}
		}
	}
	if isUserRead(rt) {
		codes[405] = []string{methodNotAllowedCode}
		codes[403] = []string{originCode, permissionCode}
		delete(codes, 409)
		delete(codes, 429)
	} else if rt.operationID == activateUserOperation || rt.operationID == disableUserOperation || rt.operationID == replaceUserRolesOperation {
		codes[409] = append(codes[409], lastAdminRequiredCode)
	}

	if rt.operationID == logoutOperation {
		codes[401] = []string{authenticationCode}
		delete(codes, 429)
	}
	return codes
}

func authErrorResponse(rt route, status int, codes []string) *huma.Response {
	examples := map[string]*huma.Example{}
	for _, code := range codes {
		examples[code] = &huma.Example{Summary: code, Value: authProblem{Status: status, Code: code, Title: http.StatusText(status)}}
	}
	headers := authResponseHeaders()
	description := http.StatusText(status) + ": " + strings.Join(codes, ", ") + "."
	switch status {
	case http.StatusNotFound:
		description += authNotFoundDescription(rt.operationID)
	case http.StatusConflict:
		description += authConflictDescription(rt.operationID)
	case 429:
		description += authRateDescription(rt)
		headers["Retry-After"] = &huma.Param{Description: "Seconds until the applicable rolling budget can admit another attempt. Password-processing overload uses a short retry delay.",
			Schema: &huma.Schema{Type: huma.TypeString, Pattern: `^[1-9][0-9]*$`, Examples: []any{"60"}}}
	case 503:
		description += " Security dependencies or credential-check capacity unavailable; fails closed."
	case 401:
		if rt.operationID == logoutOperation {
			headers[setCookieHeader] = sessionCookieHeader()
			description += " Expired credentials clear cookies only after the request boundary succeeds."
		}
		if rt.operationID == csrfOperation {
			headers[setCookieHeader] = &huma.Param{Description: "Expires the single rejected session cookie.", Schema: stringSchema("Browser-managed session cookie expiration.")}
			description += " If one session cookie was present and rejected by the session store, it is cleared."
		}
	}
	schema := &huma.Schema{AllOf: []*huma.Schema{schemaRef("AuthProblem"), {
		Type: huma.TypeObject,
		Properties: map[string]*huma.Schema{
			"status": {Const: status},
			"code":   {Enum: stringValues(codes)},
			"title":  {Const: http.StatusText(status)},
		},
	}}}
	return &huma.Response{Description: description, Headers: headers, Content: map[string]*huma.MediaType{"application/problem+json": {Schema: schema, Examples: examples}}}
}

func authNotFoundDescription(operationID string) string {
	switch operationID {
	case replaceUserRolesOperation:
		return " Account or requested role is missing or outside the actor's assignment envelope."
	case createDraftOperation:
		return " Collection is missing or outside the actor's authorized create scope."
	case listDraftsOperation:
		return " Collection is missing or outside the actor's authorized read scope."
	case readySharedOperation, readyLocaleOperation, publishOperation, adoptSchemaOperation, unpublishOperation, restorePublicationOperation, discardDraftOperation:
		return " Item is missing, belongs to a different collection or is outside the actor's authorized command scope. A draft locale may also be absent."
	case saveDraftOperation:
		return " Item is missing, belongs to a different collection or is outside the actor's authorized update scope."
	case readDraftOperation, readDraftMetadataOperation:
		return " Item is missing, belongs to a different collection or is outside the actor's authorized read scope."
	case readPortalHomeOperation, portalHomeCandidatesOperation:
		return " The installation has no designated homepage item, or the item is unavailable to the actor."
	case replaceContentAssigneesOperation:
		return " Item is missing, belongs to a different type or is outside authorized assignment scope, or a recipient is missing or outside the delegation envelope."
	default:
		return ""
	}
}

func authConflictDescription(operationID string) string {
	switch operationID {
	case replaceContentAssigneesOperation:
		return " The item version differs or a recipient in scope is inactive."
	case saveDraftOperation:
		return " The expected item version or pinned schema differs, or a selected homepage target or translation is no longer available."
	case createDraftOperation:
		return " The expected schema differs from the current collection schema."
	case replaceSessionPolicyOperation, replaceRatePolicyOperation:
		return " The expected policy version differs. Reload the current policy before retrying."
	default:
		return ""
	}
}

func authRateDescription(rt route) string {
	if rt.operationID == readySharedOperation || rt.operationID == readyLocaleOperation {
		return " Shared and locale readiness use the same denial budget per action and client address. Publish has a separate action budget. Both count toward the configured denial audit limits per IP and installation. Successful commands do not consume denial capacity."
	}
	if authTag(rt) == usersTag || authTag(rt) == rolesTag || authTag(rt) == sessionPolicyTag || authTag(rt) == settingsTag ||
		isRegistryOperation(rt.operationID) || rt.operationID == replaceContentAssigneesOperation || authTag(rt) == contentDraftTag && rt.method != http.MethodGet {
		return " Denied commands reserve capacity under the installation's audit policy per action and client address, per IP and per installation. Rotating a forged bearer does not reset limits. Successful commands do not consume denial capacity."
	}
	if rt.method == http.MethodGet {
		return " New preauthentication issuance uses the configured limits per client IP and installation. Existing-session CSRF rotation does not consume issuance budget."
	}
	if rt.operationID == stepUpOperation {
		return " Authenticated step-up uses separate rolling limits per account, IP and installation. A current full session and CSRF are required before step-up can reserve capacity."
	}
	return " Credential checks use the configured account, IP and installation limits. Successful checks release their reservations. Failed checks retain them for the policy window. Denied administrative actions use a separate audit policy."
}

func sortedCookieKinds() []string {
	kinds := make([]string, 0, len(cookieNames))
	for kind := range cookieNames {
		kinds = append(kinds, kind)
	}
	slices.Sort(kinds)
	return kinds
}

func responseDTOSchema(description string, example any) *huma.Schema {
	registry := huma.NewMapRegistry(schemaPrefix, huma.DefaultSchemaNamer)
	schema := huma.SchemaFromType(registry, reflect.TypeOf(example))
	schema.Description, schema.Examples = description, []any{example}
	return schema
}

func uuidSchema(example string) *huma.Schema {
	schema := stringSchema("Account UUID.", example)
	schema.Format = "uuid"
	return schema
}

const usersTag = "users"

func authTags() []*huma.Tag {
	return []*huma.Tag{
		{Name: accountTag, Description: "Account profile, credentials, session management and audit."},
		{Name: "authentication-sessions", Description: "Password sign-in, session management, CSRF rotation and logout."},
		{Name: usersTag, Description: "Authorized safe account reads, password account creation, activation, disable and role membership replacement."},
		{Name: rolesTag, Description: "Authorized role policy reads, disabled creation, explicit-grant replacement, copying, versioned state transitions and deletion."},
		{Name: contentAssigneesTag, Description: "Versioned replacement of explicit content item assignees."},
		{Name: settingsTag, Description: "Authorized editing and atomic publication of installation settings and interface translations."},
		{Name: adminUITag, Description: "Published interface texts for administration entry and the authenticated workspace."},
		{Name: sessionPolicyTag, Description: "Installation-wide session lifetime and attempt limit policies."},
		{Name: contentDraftTag, Description: "Empty draft creation, projected reads, versioned editing, readiness and publication when the installation enables its draft editor."},
		{Name: registryTag, Description: "Managed collection schemas and explicit initial field access."},
	}
}

func authTag(rt route) string {
	if isAccountOperation(rt.operationID) {
		return accountTag
	}
	if isRegistryOperation(rt.operationID) {
		return registryTag
	}
	if rt.roleState != nil {
		return rolesTag
	}
	switch rt.operationID {
	case listRolesOperation, getRoleOperation, createRoleOperation, editRoleOperation, changeRoleOperation, roleDisplayNameOperation, copyRoleOperation, deleteRoleOperation, readRoleGrantOptionsOperation:
		return rolesTag
	case createUserOperation, listUsersOperation, getUserOperation, activateUserOperation, disableUserOperation, readUserRolesOperation, replaceUserRolesOperation:
		return usersTag
	case readContentAssigneesOperation, replaceContentAssigneesOperation:
		return contentAssigneesTag
	case changeHomeOperation, readPortalHomeOperation, portalHomeCandidatesOperation, createDraftOperation, listDraftsOperation, listCollectionsOperation, readDraftMetadataOperation, readDraftOperation, saveDraftOperation, readySharedOperation, readyLocaleOperation, publishOperation, adoptSchemaOperation, unpublishOperation, restorePublicationOperation, discardDraftOperation:
		return contentDraftTag
	case readSettingsOperation, applySettingsOperation, appearanceSettingsOperation, languageFlagSettingsOperation, portalDetailsSettingsOperation, localeDefaultsSettingsOperation, slugRulesSettingsOperation, catalogSettingsOperation, readLanguagesOperation, readLanguageDefinitionOperation, saveLanguageOperation, languageAvailabilityOperation, readThemesOperation, saveThemeOperation, publishThemeOperation:
		return settingsTag
	case readSessionPolicyOperation, replaceSessionPolicyOperation, readRatePoliciesOperation, replaceRatePolicyOperation:
		return sessionPolicyTag
	default:
		return "authentication-sessions"
	}
}

func domainSuccessDescription(rt route) string {
	switch authTag(rt) {
	case rolesTag:
		return roleSuccessDescription(rt)
	case usersTag:
		return userSuccessDescription(rt)
	case settingsTag, sessionPolicyTag:
		return rt.summary + "."
	case contentDraftTag:
		return draftSuccessDescription(rt.operationID)
	case registryTag:
		return rt.summary + "."
	case contentAssigneesTag:
		return "Complete assignee set and audit committed; returns the item UUID, assignment set and incremented version."
	}
	return ""
}

func authSuccessDescription(rt route) string {
	if isAccountOperation(rt.operationID) || rt.operationID == readUserRolesOperation || rt.operationID == readContentAssigneesOperation || rt.operationID == readRoleGrantOptionsOperation {
		return rt.description
	}
	if description := domainSuccessDescription(rt); description != "" {
		return description
	}
	switch rt.operationID {
	case csrfOperation:
		return "Preauth session created or existing session CSRF rotated; use the returned token on the next POST."
	case "authLogin":
		return "Password accepted. A full session replaces preauth and the returned CSRF token replaces the previous token."
	case stepUpOperation:
		return "Password confirmed. The full session and CSRF rotate and password authentication is fresh for five minutes."
	default:
		return "Current session revoked and browser session cookies cleared; no response body."
	}
}

func stringValues(values []string) []any {
	result := make([]any, len(values))
	for i, value := range values {
		result[i] = value
	}
	return result
}
