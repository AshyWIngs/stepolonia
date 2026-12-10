package identity

import (
	"context"
	"database/sql"
)

// WithPresentationWrite verifies the effective homepage dependency before committing the layout.
func (s *AuthService) WithPresentationWrite(ctx context.Context, req AuthRequest, publish bool, write func(context.Context, *sql.Tx) (string, bool, error)) error {
	details := []byte(`{"presentation":"save"}`)
	if publish {
		details = []byte(`{"presentation":"publish"}`)
	}
	return s.authorizedCommandWithFreshness(ctx, req, []string{string(OpContentTypesManage)}, collectionRevisedEvent, false, func(ctx context.Context, tx *sql.Tx, session Session) error {
		id, affectsHome, err := write(ctx, tx)
		if err != nil {
			return err
		}
		if affectsHome {
			if err := requirePermission(ctx, tx, session.user, opSettingsManage); err != nil {
				return err
			}
		}
		return securityAuditDetails(ctx, tx, collectionRevisedEvent, session.user, id, "", details)
	})
}

// WithPresentationPreview checks the layout editor grant only when previewing a proposed layout.
// A material editor can preview its published template using the ordinary item and field read grants.
func (s *AuthService) WithPresentationPreview(ctx context.Context, req AuthRequest, proposed bool, read func(context.Context, *sql.Tx, Session) error) error {
	return s.WithSession(ctx, req, true, func(ctx context.Context, tx *sql.Tx, session Session) error {
		if proposed {
			if err := requirePermission(ctx, tx, session.user, string(OpContentTypesManage)); err != nil {
				return err
			}
		}
		return read(ctx, tx, session)
	})
}

func (session Session) RequireHomepageManagement(ctx context.Context, tx *sql.Tx) error {
	return requirePermission(ctx, tx, session.user, opSettingsManage)
}
