package identity

import (
	"context"
	"database/sql"
	"slices"
)

type CollectionAccessOptions struct {
	CanInitializeAccess bool `json:"can_initialize_access" doc:"Can request initial self-access when creating a collection. The command rechecks the actor's session, delegation and relation targets."`
	extend              map[string]bool
}

func (options CollectionAccessOptions) CanExtend(typeID string) bool { return options.extend[typeID] }

func (s *AuthService) WithCollectionCatalog(ctx context.Context, req AuthRequest, read func(context.Context, *sql.Tx, CollectionAccessOptions) error) error {
	return s.withCollectionRead(ctx, req, func(ctx context.Context, tx *sql.Tx, user string) error {
		options, err := readCollectionAccessOptions(ctx, tx, user)
		if err != nil {
			return err
		}
		return read(ctx, tx, options)
	})
}

var boundRolePermissions = []string{opRolesCreate, opRolesAssign, opRolesEnable}

func usableBoundRole(state string, member bool) bool { return state == roleStateActive && member }

func hasBoundRoleCapacity(ctx context.Context, tx *sql.Tx, user string) (bool, error) {
	var available bool
	err := tx.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM public.roles)<$2
 AND (SELECT count(*) FROM public.user_roles WHERE user_id=$1)<$3`, user, maxRoles, MaxUserRoles).Scan(&available)
	return available, err
}

func readCollectionAccessOptions(ctx context.Context, tx *sql.Tx, user string) (CollectionAccessOptions, error) {
	const activeUserGrants = roleGrantProjection + ` JOIN public.roles r ON r.id=g.role_id AND r.state='active'
 JOIN public.user_roles m ON m.role_id=r.id WHERE m.user_id=$1`
	grants, err := readRoleGrants(tx.QueryContext(ctx, activeUserGrants, user))
	if err != nil {
		return CollectionAccessOptions{}, err
	}
	capacity, err := hasBoundRoleCapacity(ctx, tx, user)
	if err != nil {
		return CollectionAccessOptions{}, err
	}
	bound, err := readBoundRoleAvailability(ctx, tx, user)
	if err != nil {
		return CollectionAccessOptions{}, err
	}
	return collectionAccessOptions(accessGrants(grants), bound, capacity), nil
}

func readBoundRoleAvailability(ctx context.Context, tx *sql.Tx, user string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT r.self_access_type_id::text,r.state,m.user_id IS NOT NULL
 FROM public.roles r LEFT JOIN public.user_roles m ON m.role_id=r.id AND m.user_id=r.self_access_user_id
 WHERE r.self_access_user_id=$1`, user)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	bound := map[string]bool{}
	for rows.Next() {
		var id, state string
		var member bool
		if err := rows.Scan(&id, &state, &member); err != nil {
			return nil, err
		}
		bound[id] = usableBoundRole(state, member)
	}
	return bound, rows.Err()
}

func collectionAccessOptions(active []accessGrant, bound map[string]bool, capacity bool) CollectionAccessOptions {
	var installation []accessGrant
	var permissions []string
	byType := map[string][]accessGrant{}
	for _, grant := range active {
		if grant.scope == grantScopeInstallation {
			permissions = append(permissions, grant.operation)
		}
		if grant.typeID == "" {
			installation = append(installation, grant)
		} else {
			byType[grant.typeID] = append(byType[grant.typeID], grant)
		}
	}
	createRole := capacity && coversFields(permissions, boundRolePermissions)
	options := CollectionAccessOptions{extend: map[string]bool{}}
	if createRole && coversFields(permissions, collectionWritePermissions(collectionCreatedEvent, true)) {
		options.CanInitializeAccess = canGrantNewCollectionFields(installation, "", true)
	}
	if !coversFields(permissions, collectionWritePermissions(collectionRevisedEvent, true)) {
		return options
	}
	for id, grants := range byType {
		usable, exists := bound[id]
		if !usable && (exists || !createRole) {
			continue
		}
		options.extend[id] = canGrantNewCollectionFields(slices.Concat(installation, grants), id, false)
	}
	return options
}

// Empty IDs cannot match a persisted UUID. Check the same grant construction
// and delegation envelope as the write before the new identities exist.
func canGrantNewCollectionFields(active []accessGrant, typeID string, fresh bool) bool {
	change := CollectionMutation{TypeID: typeID, NewFieldIDs: []string{""}}
	grants := newCollectionGrants(active, change, fresh)
	return len(grants) > 0 && withinEnvelope(active, accessGrants(grants))
}
