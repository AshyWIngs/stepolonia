package identity

import (
	"context"
	"database/sql"
	"errors"
)

const sitePublishedEvent = "settings.published"
const languageDirectoryEvent = "settings.languages_changed"
const settingsDraftSavedEvent = "settings.draft_saved"

// ReadSiteSettings verifies the current settings grant before loading a draft.
func (s *AuthService) ReadSiteSettings(ctx context.Context, req AuthRequest, read func(context.Context, *sql.Tx) error) error {
	return s.ReadSiteSettingsWithContent(ctx, req, func(ctx context.Context, tx *sql.Tx, _ Session) error {
		return read(ctx, tx)
	})
}

// ReadSiteSettingsWithContent additionally carries the verified content
// session for settings such as homepage pins that need scoped reads.
func (s *AuthService) ReadSiteSettingsWithContent(ctx context.Context, req AuthRequest, read func(context.Context, *sql.Tx, Session) error) error {
	return s.WithSession(ctx, req, false, func(ctx context.Context, tx *sql.Tx, session Session) error {
		if err := requirePermission(ctx, tx, session.user, opSettingsManage); err != nil {
			return err
		}
		return read(ctx, tx, session)
	})
}

func (s *AuthService) ApplySiteSettings(ctx context.Context, req AuthRequest, write func(context.Context, *sql.Tx) error) error {
	return s.applySettingsCommand(ctx, req, sitePublishedEvent, false, write)
}

// ApplySiteSettingsWithContent authorizes and audits a publication while
// allowing the command to check the user's content scope in that transaction.
func (s *AuthService) ApplySiteSettingsWithContent(ctx context.Context, req AuthRequest, write func(context.Context, *sql.Tx, Session) error) error {
	return s.applySettingsWithContent(ctx, req, sitePublishedEvent, false, write)
}

func (s *AuthService) SaveSiteTheme(ctx context.Context, req AuthRequest, write func(context.Context, *sql.Tx) error) error {
	return s.applySettingsCommand(ctx, req, settingsDraftSavedEvent, false, write)
}

func (s *AuthService) ApplyLanguageDirectory(ctx context.Context, req AuthRequest, write func(context.Context, *sql.Tx) error) error {
	return s.applySettingsCommand(ctx, req, languageDirectoryEvent, true, write)
}

func (s *AuthService) applySettingsCommand(ctx context.Context, req AuthRequest, event string, fresh bool, write func(context.Context, *sql.Tx) error) error {
	if write == nil {
		return ErrSecurityUnavailable
	}
	return s.applySettingsWithContent(ctx, req, event, fresh, func(ctx context.Context, tx *sql.Tx, _ Session) error {
		return write(ctx, tx)
	})
}

func (s *AuthService) applySettingsWithContent(ctx context.Context, req AuthRequest, event string, fresh bool, write func(context.Context, *sql.Tx, Session) error) error {
	if write == nil {
		return ErrSecurityUnavailable
	}
	var authorizedFailure error
	err := s.authorizedCommandWithFreshness(ctx, req, []string{opSettingsManage}, event, fresh, func(ctx context.Context, tx *sql.Tx, session Session) error {
		if err := write(ctx, tx, session); err != nil {
			if errors.Is(err, ErrValidation) || errors.Is(err, ErrVersionConflict) {
				authorizedFailure = err
			}
			return err
		}
		return securityAudit(ctx, tx, event, session.user, "", "")
	})
	if authorizedFailure != nil && errors.Is(err, ErrRateLimited) {
		return authorizedFailure
	}
	return err
}
