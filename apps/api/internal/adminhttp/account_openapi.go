package adminhttp

import (
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
)

const accountTag = "account-security"

func isAccountOperation(id string) bool {
	for _, route := range accountRoutes {
		if id == route.operationID {
			return true
		}
	}
	return false
}

func addAccountSchemas(schemas map[string]*huma.Schema) {
	const sessionItem = "AccountSession"
	const auditItem = "SecurityAuditEntry"
	const exampleAuditLogin = "maria.nowak"
	now := time.Date(2030, 1, 1, 10, 0, 0, 0, time.UTC)
	session := accountSessionResponse{ID: exampleUUID, CreatedAt: now, LastSeen: now, ExpiresAt: now.Add(12 * time.Hour), Current: true}
	event := auditEntryResponse{ID: exampleUUID, OccurredAt: now, Operation: "auth.login_completed", Result: "success", ActorLogin: exampleAuditLogin, TargetLogin: exampleAuditLogin}
	schemas[accountProfileSchema] = responseDTOSchema("Identifier and normalized login of the signed-in account. Does not contain credentials or session tokens.", accountProfileResponse{ID: exampleUUID, Login: "editor"})
	schemas[sessionItem] = responseDTOSchema("Active full session metadata. Does not contain bearer or CSRF credentials.", session)
	schemas[auditItem] = responseDTOSchema("Safe audit record with a timestamp and optional identifiers.", event)
	schemas[accountSessionsSchema] = accountListSchema("Active full sessions of the signed-in account.", sessionItem, accountPageResponse[accountSessionResponse]{Items: []accountSessionResponse{session}})
	schemas[auditListSchema] = accountListSchema("Bounded page of security events in newest-first order.", auditItem, accountPageResponse[auditEntryResponse]{Items: []auditEntryResponse{event}})

}

func accountListSchema(description, item string, example any) *huma.Schema {
	return closedObjectSchema(description, map[string]*huma.Schema{
		privatePageItemsField: {Type: huma.TypeArray, Items: schemaRef(item)},
	}, []string{privatePageItemsField}, example)
}

func accountErrorCodes(rt route) map[int][]string {
	codes := map[int][]string{400: {validationCode}, 401: {authenticationCode}, 403: {originCode}, 405: {methodNotAllowedCode}, 503: {securityUnavailableCode}}
	if rt.operationID == listAuditOperation {
		codes[403] = append(codes[403], permissionCode)
	}
	if rt.method == http.MethodPost {
		codes[403] = append(codes[403], csrfCode, stepUpRequiredCode)
		codes[413] = []string{bodyTooLargeCode}
		codes[429] = []string{rateLimitedCode}
	}
	if rt.operationID == revokeSessionOperation || rt.operationID == listTargetSessionsOperation {
		codes[404] = []string{notFoundCode}
	}
	if rt.operationID == listTargetSessionsOperation {
		codes[403] = append(codes[403], stepUpRequiredCode)
	}
	return codes
}

func adjustAccountResponse(rt route, response *huma.Response) {
	switch rt.operationID {
	case accountPasswordOperation, revokeAllSessionsOperation, revokeSessionOperation:
		response.Headers[setCookieHeader] = sessionCookieHeader()
	}
}
