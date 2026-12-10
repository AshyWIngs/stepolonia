package identity

import (
	"context"
	"database/sql"
	"errors"
)

// CanManageSettings checks the same current grant used by installation commands.
func (s Session) CanManageSettings(ctx context.Context, tx *sql.Tx) (bool, error) {
	err := requirePermission(ctx, tx, s.user, opSettingsManage)
	if errors.Is(err, ErrPermissionDenied) {
		return false, nil
	}
	return err == nil, err
}

// WithHomeAssignment commits the change and an item-specific audit under the installation mutex.
func (s *AuthService) WithHomeAssignment(ctx context.Context, req AuthRequest, itemID string, assigned bool, change func(context.Context, *sql.Tx, Session) error) error {
	return s.authorizedCommandWithFreshness(ctx, req, []string{opSettingsManage}, sitePublishedEvent, false, func(ctx context.Context, tx *sql.Tx, session Session) error {
		id, ok := canonicalMembershipID(itemID)
		if !ok {
			return ErrValidation
		}
		if err := change(ctx, tx, session); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO public.security_audit(id,operation,actor_id,target_id,result,request_id,details)
 VALUES(gen_random_uuid(),$1,$2,$3,'success',$4,jsonb_build_object('home_assigned',$5::boolean))`, sitePublishedEvent, session.user, id, ctx.Value(auditRequestKey{}), assigned)
		return err
	})
}
