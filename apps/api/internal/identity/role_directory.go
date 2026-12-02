package identity

import (
	"context"
	"database/sql"
	"errors"
	"slices"
)

// RoleDirectoryActions describes the available entry points at the time of the read.
// Commands still check freshness, versions, input and write invariants on submission.
type RoleDirectoryActions struct {
	Create          bool                `json:"create" doc:"Whether the current session has the installation permission to create a role."`
	PermissionTexts bool                `json:"permission_texts" doc:"Whether the current session can manage interface translations."`
	Roles           map[string][]string `json:"roles" doc:"Available actions by role ID for policies on this page. Missing IDs have no actions."`
}

func roleDirectoryActions(ctx context.Context, tx *sql.Tx, user string, roles []Role) (RoleDirectoryActions, error) {
	out := RoleDirectoryActions{Roles: map[string][]string{}}
	permissions, err := roleDirectoryPermissions(ctx, tx, user)
	if err != nil {
		return out, err
	}
	out.Create = permissions[opRolesCreate]
	out.PermissionTexts = permissions[opSettingsManage]
	if !hasPolicyCommand(permissions) || len(roles) == 0 {
		return out, nil
	}

	// ListRoles checked the access caps before loading the page.
	policies, err := loadRolePolicies(ctx, tx)
	if err != nil {
		return out, err
	}
	snapshot, err := membershipAccess(ctx, tx, policies)
	if err != nil {
		return out, err
	}
	actor := snapshot[user].active
	knownRecipients := make(map[string]bool)
	for _, role := range roles {
		recipients, err := roleMutationRecipients(ctx, tx, snapshot, actor, policies[role.ID], role.ID, knownRecipients)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return out, err
		}
		canEnable := !slices.Contains(recipients, user) || accessDoesNotGrow(actor, policies[role.ID])
		if commands := roleCommands(role, permissions, canEnable); len(commands) != 0 {
			out.Roles[role.ID] = commands
		}
	}
	return out, nil
}

func roleDirectoryPermissions(ctx context.Context, tx *sql.Tx, user string) (map[string]bool, error) {
	operations := []string{opRolesCreate, opRolesEdit, opRolesEnable, opRolesDisable, opRolesArchive, opRolesRestore, opRolesDelete, opSettingsManage}
	rows, err := tx.QueryContext(ctx, `SELECT DISTINCT g.operation FROM public.user_roles ur
 JOIN public.roles r ON r.id=ur.role_id
 JOIN public.role_grants g ON g.role_id=r.id
 JOIN public.permission_operations o ON o.key=g.operation
 WHERE ur.user_id=$1 AND r.state='active' AND g.operation=ANY($2)
 AND g.scope='installation' AND o.scope='installation'`, user, operations)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	permissions := make(map[string]bool)
	for rows.Next() {
		var operation string
		if err := rows.Scan(&operation); err != nil {
			return nil, err
		}
		permissions[operation] = true
	}
	return permissions, rows.Err()
}

func hasPolicyCommand(permissions map[string]bool) bool {
	return permissions[opRolesEdit] || permissions[opRolesEnable] || permissions[opRolesDisable] ||
		permissions[opRolesArchive] || permissions[opRolesRestore] || permissions[opRolesDelete]
}

func roleCommands(role Role, permissions map[string]bool, canEnable bool) []string {
	var commands []string
	if !role.IsCollectionBound() && permissions[opRolesEdit] {
		commands = append(commands, "edit")
		if permissions[opRolesCreate] {
			commands = append(commands, "copy")
		}
	}
	for _, command := range roleStateCommands {
		if command.state != role.State || !permissions[command.permission] {
			continue
		}
		if command.permission == opRolesEnable && !canEnable || command.permission == opRolesDelete && len(role.Grants) != 0 {
			continue
		}
		commands = append(commands, command.name)
	}
	return commands
}

var roleStateCommands = [...]struct{ name, state, permission string }{
	{"enable", roleStateDisabled, opRolesEnable},
	{"disable", roleStateActive, opRolesDisable},
	{"archive", roleStateDisabled, opRolesArchive},
	{"restore", roleStateArchived, opRolesRestore},
	{"delete", roleStateArchived, opRolesDelete},
}
