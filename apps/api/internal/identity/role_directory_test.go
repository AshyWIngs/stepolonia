package identity

import (
	"slices"
	"testing"
)

func TestRoleDirectoryArchivedRoleActions(t *testing.T) {
	role := Role{State: roleStateArchived}
	permissions := map[string]bool{opRolesDelete: true, opRolesRestore: true}
	if actions := roleCommands(role, permissions, false); !slices.Equal(actions, []string{"restore", "delete"}) {
		t.Fatalf("empty archived role actions = %v", actions)
	}
	role.Grants = []RoleGrant{{Operation: opRolesRead}}
	if actions := roleCommands(role, permissions, false); !slices.Equal(actions, []string{"restore"}) {
		t.Fatalf("archived role with a policy must retain Restore only, got %v", actions)
	}
}
