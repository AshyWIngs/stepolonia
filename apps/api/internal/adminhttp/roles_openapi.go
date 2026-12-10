package adminhttp

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"stepolonia/apps/api/internal/apiexamples"
	"stepolonia/apps/api/internal/identity"
)

const exampleRoleFieldKey = "title"

const roleAuthorityOperation = "content.permissions.delegate"

const (
	roleInstallationScope = "installation"
	roleContentScope      = "content"
)

const (
	roleAssignedObjects = "assigned"
	roleAnyObjects      = "any"
)

const rolesTag = "roles"

const (
	roleSchema               = "Role"
	roleListSchema           = "RoleList"
	roleGrantSchema          = "RoleGrant"
	roleNameField            = "name"
	operationField           = "operation"
	roleTypeObjects          = "type"
	exampleRoleName          = "docs-reviewer"
	upsertField              = "upsert"
	removeField              = "remove"
	roleDisplayNameField     = "display_name"
	roleDisplayLanguageField = "language_code"
)

func roleGrantExample() roleGrantDTO {
	return roleGrantDTO{Operation: "users.read", Scope: roleInstallationScope, CanDelegate: false}
}

func roleRequestBodyContract(rt route) (*huma.Schema, map[string]any, string) {
	if rt.fields == expectedVersionField {
		schema, example := credentialSchema(rt)
		schema.Description = "Positive current role version required for this command."
		schema.Properties[expectedVersionField].Description = "Positive current role version checked under the shared security mutex."
		return schema, example, "One JSON object, at most 4096 bytes, containing only the positive integer expected_version. Duplicate keys, unknown fields and trailing JSON are rejected."
	}
	schema, example := roleRequestSchema(rt.operationID)
	switch rt.operationID {
	case copyRoleOperation:
		return schema, example, "One JSON object, at most 4096 bytes. Supply the new name and positive expected_version of the source role. Unknown or duplicate keys and trailing JSON are rejected."
	case changeRoleOperation:
		return schema, example, "One JSON object, at most 262144 bytes. Supply a positive expected_version and one or more of name, upsert or remove. Duplicate grant identities, duplicate keys, nulls, unknown properties and trailing JSON are rejected."
	case roleDisplayNameOperation:
		return schema, example, "One JSON object, at most 4096 bytes. Supply a positive expected_version, an enabled language_code and a display_name string or explicit null. Unknown or duplicate keys and trailing JSON are rejected."
	default:
		return schema, example, "One JSON object, at most 262144 bytes. Name and complete grants are required, plus positive expected_version for PATCH. Unknown, duplicate and irrelevant keys, including nested grant keys, null, incorrect types and trailing JSON are rejected. Grant shapes are conditional; omitted field_ids means no fields. Examples are synthetic."
	}
}

func roleRequestSchema(operationID string) (*huma.Schema, map[string]any) {
	if operationID == roleDisplayNameOperation {
		return roleDisplayNameSchema()
	}
	if operationID == changeRoleOperation {
		return roleChangesSchema()
	}
	example := map[string]any{roleNameField: exampleRoleName}
	schema := responseDTOSchema("Complete explicit role policy. Name and grants are required; no actor, state, memberships, recipient list or implicit grant expansion is accepted.", roleWriteInput{})
	if operationID == copyRoleOperation {
		example[expectedVersionField] = 1
		delete(schema.Properties, "grants")
		schema.Description = "New role name and current source version."
		schema.Required = []string{roleNameField, expectedVersionField}
		schema.Examples = []any{example}
		return schema, example
	}
	example["grants"] = []roleGrantDTO{roleGrantExample()}
	schema.Examples = []any{example}
	replaceRoleGrantSchema(schema)
	if operationID == editRoleOperation {
		schema.Required = append(schema.Required, expectedVersionField)
		example[expectedVersionField] = 1
	} else {
		delete(schema.Properties, expectedVersionField)
	}
	return schema, example
}

func roleDisplayNameSchema() (*huma.Schema, map[string]any) {
	example := map[string]any{expectedVersionField: 1, roleDisplayLanguageField: "pl", roleDisplayNameField: "Redaktor"}
	return closedObjectSchema("Set one localized role label or remove it by sending null.", map[string]*huma.Schema{
		expectedVersionField:     {Type: huma.TypeInteger, Minimum: new(float64(1))},
		roleDisplayLanguageField: {Type: huma.TypeString, MinLength: new(1), MaxLength: new(63)},
		roleDisplayNameField:     {Type: huma.TypeString, Nullable: true, MinLength: new(1), MaxLength: new(128)},
	}, []string{expectedVersionField, roleDisplayLanguageField, roleDisplayNameField}, example), example
}

func roleChangesSchema() (*huma.Schema, map[string]any) {
	removed := identity.RoleGrantKey{Operation: "audit.read"}
	example := map[string]any{
		expectedVersionField: 1,
		roleNameField:        exampleRoleName,
		upsertField:          []roleGrantDTO{roleGrantExample()},
		removeField:          []identity.RoleGrantKey{removed},
	}
	key := closedObjectSchema("Unique grant identity in this role.", map[string]*huma.Schema{
		operationField: {Type: huma.TypeString, MinLength: new(1)},
		typeIDField:    uuidSchema(exampleUUID),
		"object_scope": {Type: huma.TypeString, Enum: []any{roleTypeObjects, roleAssignedObjects, roleAnyObjects}},
	}, []string{operationField}, removed)
	schema := closedObjectSchema("Save a sparse role name or grant change.", map[string]*huma.Schema{
		expectedVersionField: {Type: huma.TypeInteger, Minimum: new(float64(1))},
		roleNameField:        {Type: huma.TypeString, MinLength: new(1), MaxLength: new(128)},
		upsertField:          {Type: huma.TypeArray, Items: schemaRef(roleGrantSchema), MinItems: new(1), MaxItems: new(identity.MaxRoleGrants)},
		removeField:          {Type: huma.TypeArray, Items: key, MinItems: new(1), MaxItems: new(identity.MaxRoleGrants)},
	}, []string{expectedVersionField}, example)
	schema.MinProperties = new(2)
	return schema, example
}

func replaceRoleGrantSchema(schema *huma.Schema) {
	schema.Properties["grants"] = &huma.Schema{Type: huma.TypeArray, Items: schemaRef(roleGrantSchema), MaxItems: intPointer(identity.MaxRoleGrants), Description: "Complete explicit grant set; duplicated operation/type/object scopes and field IDs are rejected. Empty grants removes all access."}
}

func addRoleSchemas(schemas map[string]*huma.Schema) {
	schemas[roleGrantSchema] = roleGrantContract()
	const exampleRoleFieldID = "22222222-2222-4222-8222-222222222222"
	example := roleResponse{
		ID: exampleUUID, Name: exampleRoleName, State: roleDisabled, Version: 1,
		Grants: []roleGrantDTO{{Operation: string(identity.OpContentRead), Scope: roleContentScope, TypeID: exampleUUID,
			ObjectScope: roleAssignedObjects, FieldIDs: []string{exampleRoleFieldID}}},
		CollectionKeys: map[string]string{exampleUUID: apiexamples.Article().TypeKey},
		FieldKeys:      map[string]map[string]string{exampleUUID: {exampleRoleFieldID: exampleRoleFieldKey}},
	}
	schemas["GrantCollectionName"] = responseDTOSchema("Display names and stable key of a collection in the permitted set.", identity.GrantCollectionName{Key: "article", Name: "Article", Translations: map[string]string{"pl": "Artykuł"}})
	schema := responseDTOSchema("Safe role policy metadata including explicit grants and latent disabled/archived grants. No credentials, memberships, recipients, content values or field labels are exposed.", example)
	replaceRoleGrantSchema(schema)
	schemas[roleSchema] = schema
	actions := identity.RoleDirectoryActions{Roles: map[string][]string{}}
	const actionsSchemaName = "RoleDirectoryActions"
	schemas[actionsSchemaName] = responseDTOSchema("Permission-aware actions for the current actor and the policies on this page.", actions)
	list := privatePageSchema("Bounded safe policy page in stable stored-name and UUID order. Installation-wide roles.read is independent of the edit envelope; next_offset is null at the end.", roleSchema, identity.MaxRolePageLimit, identity.MaxRolePageOffset, roleListResponse{Items: []roleResponse{example}, Actions: actions})
	list.Properties["available_actions"] = schemaRef(actionsSchemaName)
	list.Required = append(list.Required, "available_actions")
	schemas[roleListSchema] = list
}

func roleGrantContract() *huma.Schema {
	mayDelegate := false
	installation := []string{"content_types.manage", "content_types.initialize_access", "users.create", "users.read", "users.activate", "users.disable", "roles.create", "roles.read", "roles.edit", "roles.assign", "roles.disable", "roles.enable", "roles.archive", "roles.restore", "roles.delete", "sessions.revoke_any", "audit.read", "settings.manage", "security_policy.manage"}
	content := []string{string(identity.OpContentRead), "content.items.update", "content.items.ready", "content.items.publish", "content.items.unpublish", "content.items.assign"}
	discardOperation := string(identity.OpContentDiscardDraft)
	allContent := append([]string{"content.items.create", discardOperation}, content...)
	security := roleGrantVariant(installation, roleInstallationScope)
	create := roleGrantVariant([]string{"content.items.create"}, roleContentScope)
	addContentGrantProperties(create, []string{roleTypeObjects})
	data := roleGrantVariant(content, roleContentScope)
	addContentGrantProperties(data, []string{roleAssignedObjects, roleAnyObjects})
	discard := roleGrantVariant([]string{discardOperation}, roleContentScope)
	addContentGrantProperties(discard, []string{roleAssignedObjects, roleAnyObjects})
	discard.Properties["field_ids"].MaxItems = intPointer(0)
	installationAuthority := roleAuthoritySchema(roleInstallationScope, allContent)
	typeAuthority := roleAuthoritySchema("type", allContent)
	typeAuthority.Properties[typeIDField] = uuidSchema(exampleUUID)
	typeAuthority.Properties["field_ids"] = roleFieldsSchema()
	typeAuthority.Required = append(typeAuthority.Required, typeIDField)
	return &huma.Schema{Description: "One explicit registered grant. Choose exactly one closed shape: installation security, content create, content item access or discard, installation delegation authority or type delegation authority. Irrelevant, null and unknown properties are rejected even when empty or false. Authority grants permission to delegate policies, without content data access.", OneOf: []*huma.Schema{security, create, data, discard, installationAuthority, typeAuthority}, Examples: []any{roleGrantExample(), roleGrantDTO{Operation: string(identity.OpContentRead), Scope: roleContentScope, TypeID: exampleUUID, ObjectScope: roleAssignedObjects, FieldIDs: []string{exampleUUID}}, roleGrantDTO{Operation: roleAuthorityOperation, Scope: roleInstallationScope, TargetScope: roleInstallationScope, ObjectCeiling: roleAnyObjects, MayDelegateContent: &mayDelegate, DelegateOperations: []string{string(identity.OpContentRead)}}}}
}

func roleGrantVariant(operations []string, scope string) *huma.Schema {
	return &huma.Schema{Type: huma.TypeObject, AdditionalProperties: false, Required: []string{operationField, "scope", "can_delegate"}, Properties: map[string]*huma.Schema{
		operationField: {Type: huma.TypeString, Enum: stringValues(operations), Description: "Exact registered operation; new or unknown operations never expand implicitly."},
		"scope":        {Type: huma.TypeString, Const: scope, Description: "Registered grant category."},
		"can_delegate": {Type: huma.TypeBoolean, Description: "Whether the grant may itself be delegated; bounded by the actor's current envelope."},
	}}
}

func addContentGrantProperties(schema *huma.Schema, scopes []string) {
	schema.Properties[typeIDField] = uuidSchema(exampleUUID)
	schema.Properties["object_scope"] = &huma.Schema{Type: huma.TypeString, Enum: stringValues(scopes), Description: "Create has type scope; other content actions require assigned or any."}
	schema.Properties["field_ids"] = roleFieldsSchema()
	schema.Required = append(schema.Required, typeIDField, "object_scope")
}

func roleFieldsSchema() *huma.Schema {
	return &huma.Schema{Type: huma.TypeArray, Items: uuidSchema(exampleUUID), UniqueItems: true, Description: "Exact existing field UUIDs belonging to type_id. Omitted or empty means no field access; no wildcard or future field expansion."}
}

func roleAuthoritySchema(target string, operations []string) *huma.Schema {
	schema := roleGrantVariant([]string{roleAuthorityOperation}, roleInstallationScope)
	schema.Properties["target_scope"] = &huma.Schema{Type: huma.TypeString, Const: target}
	schema.Properties["object_ceiling"] = &huma.Schema{Type: huma.TypeString, Enum: []any{roleAssignedObjects, roleAnyObjects}}
	schema.Properties["may_delegate_content"] = &huma.Schema{Type: huma.TypeBoolean, Description: "Whether the authority can issue delegable content grants; independent of can_delegate."}
	schema.Properties["delegate_operations"] = &huma.Schema{Type: huma.TypeArray, Items: &huma.Schema{Type: huma.TypeString, Enum: stringValues(operations)}, MinItems: intPointer(1), MaxItems: intPointer(len(operations)), UniqueItems: true}
	schema.Required = append(schema.Required, "target_scope", "object_ceiling", "may_delegate_content", "delegate_operations")
	return schema
}

func rolePageParameters() []*huma.Param {
	return privatePageParameters(identity.DefaultRolePageLimit, identity.MaxRolePageLimit, identity.MaxRolePageOffset)
}

func roleErrorCodes(rt route) map[int][]string {
	codes := map[int][]string{400: {validationCode}, 401: {authenticationCode}, 403: {originCode, permissionCode}, 405: {methodNotAllowedCode}, 503: {securityUnavailableCode}}
	if rt.operationID != listRolesOperation && rt.operationID != createRoleOperation {
		codes[404] = []string{notFoundCode}
	}
	if rt.method != http.MethodGet {
		codes[403] = append(codes[403], csrfCode, stepUpRequiredCode)
		codes[409] = []string{versionConflictCode, lastAdminRequiredCode}
		if rt.operationID != changeRoleOperation {
			codes[409] = append(codes[409], invalidTransitionCode)
		}
		if rt.operationID == deleteRoleOperation {
			codes[409] = append(codes[409], roleInUseCode)
		}
		codes[413] = []string{bodyTooLargeCode}
		codes[429] = []string{rateLimitedCode}
	}
	return codes
}

func roleSuccessDescription(rt route) string {
	if rt.roleState != nil {
		return "Role is now " + rt.resultState + ". State, version increment and audit committed atomically."
	}
	switch rt.operationID {
	case listRolesOperation:
		return "Bounded role policy page returned after current roles.read authorization; next_offset is null at the end."
	case getRoleOperation:
		return "Safe explicit role policy returned after current roles.read authorization."
	case copyRoleOperation:
		return "Disabled copy and explicit grants committed with audit. The source is unchanged."
	case deleteRoleOperation:
		return "Archived role deleted and audit committed."
	case createRoleOperation:
		return "Disabled role and explicit grants committed with audit; no memberships created."
	case changeRoleOperation:
		return "Supplied role changes committed with a version increment and atomic audit."
	case roleDisplayNameOperation:
		return "Localized role label saved with a version increment and atomic audit."
	default:
		return "Role name and complete explicit grants replaced with a version increment and atomic audit; state and memberships preserved."
	}
}
