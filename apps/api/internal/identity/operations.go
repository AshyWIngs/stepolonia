// Package identity contains administration identity and access rules and operator-only bootstrap enrollment.
package identity

import "fmt"

// Operation is a registered action, never a role name or a client-defined capability.
type Operation string

// Operations shared with content writers are owned by the authorization registry.
const (
	OpContentRead         Operation = "content.items.read"
	OpContentUpdate       Operation = "content.items.update"
	OpContentReady        Operation = "content.items.ready"
	OpContentPublish      Operation = "content.items.publish"
	OpContentUnpublish    Operation = "content.items.unpublish"
	OpContentDiscardDraft Operation = "content.items.discard_draft"
	OpContentTypesManage  Operation = "content_types.manage"
)

const (
	opContentCreate           = "content.items.create"
	opContentAssign           = "content.items.assign"
	opContentDelegate         = "content.permissions.delegate"
	opContentInitializeAccess = "content_types.initialize_access"
	opSettingsManage          = "settings.manage"
	opSessionPolicyManage     = "security_policy.manage"
)

// OperationScope distinguishes exact content grants from installation operations.
type OperationScope uint8

const (
	// InstallationScope does not itself grant access to content data.
	InstallationScope OperationScope = iota + 1
	// ContentScope requires explicit type, item scope and field authorization.
	ContentScope
)

// Scope returns the operation's allowed grant category. Unknown operations fail closed.
func (o Operation) Scope() (OperationScope, error) {
	switch o {
	case opContentCreate, OpContentRead, OpContentUpdate,
		OpContentReady, OpContentPublish, OpContentUnpublish, OpContentDiscardDraft, opContentAssign:
		return ContentScope, nil
	case OpContentTypesManage, opContentInitializeAccess, opContentDelegate,
		"users.create", "users.read", "users.activate", "users.disable",
		"roles.create", "roles.read", "roles.edit", opRolesAssign, opRolesDisable, opRolesEnable,
		opRolesArchive, opRolesRestore, "roles.delete", opSessionsRevokeAny, opAuditRead, opSettingsManage, opSessionPolicyManage:
		return InstallationScope, nil
	default:
		return 0, fmt.Errorf("unregistered operation %q", o)
	}
}
