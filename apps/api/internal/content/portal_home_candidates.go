package content

import (
	"context"
	"database/sql"
	"errors"

	"stepolonia/apps/api/internal/identity"
)

// ReadPortalHomeCandidates lists published materials eligible for one homepage section.
func (e *DraftEditor) ReadPortalHomeCandidates(ctx context.Context, req identity.AuthRequest, section, language string, query identity.DraftListQuery) (identity.PublishedCandidatePage, error) {
	if e == nil || e.auth == nil {
		return identity.PublishedCandidatePage{}, identity.ErrSecurityUnavailable
	}
	locale, err := normalizeLanguage(language)
	if err != nil {
		return identity.PublishedCandidatePage{}, identity.ErrValidation
	}
	if _, _, typeKey := homeCurationKeys(section); typeKey == "" {
		return identity.PublishedCandidatePage{}, identity.ErrValidation
	}

	ctx, cancel := context.WithTimeout(ctx, draftReadTimeout)
	defer cancel()
	var page identity.PublishedCandidatePage
	err = e.auth.WithSession(ctx, req, false, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		group, err := readableHomeCurationSection(ctx, tx, session, section)
		if err != nil {
			return err
		}
		target := identity.PublishedCandidateTarget{TypeID: group.TargetTypeID, TypeKey: group.targetKey, Namespace: section, TitleKey: titleFieldKey}
		page, err = session.ReadPublishedCandidates(ctx, tx, target, locale, query)
		return err
	})
	if err != nil {
		return identity.PublishedCandidatePage{}, err
	}
	return page, nil
}

func readableHomeCurationSection(ctx context.Context, tx *sql.Tx, session identity.Session, section string) (homeCurationFields, error) {
	var itemID, typeID string
	var schemaNo int64
	err := tx.QueryRowContext(ctx, `SELECT h.item_id::text, d.type_id::text, d.schema_no
 FROM public.portal_home h JOIN public.content_drafts d ON d.item_id=h.item_id WHERE h.singleton`).Scan(&itemID, &typeID, &schemaNo)
	if errors.Is(err, sql.ErrNoRows) {
		return homeCurationFields{}, identity.ErrNotFound
	}
	if err != nil {
		return homeCurationFields{}, err
	}
	access, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, itemID)
	if err != nil {
		return homeCurationFields{}, err
	}
	if access.TypeID != typeID || access.TypeKey != portalHomeTypeKey {
		return homeCurationFields{}, identity.ErrNotFound
	}
	schema, err := loadSchema(ctx, tx, typeID, schemaNo)
	if err != nil {
		return homeCurationFields{}, err
	}
	group, ok := homeCurationSection(schema, section)
	if !ok || !group.allowsFields(access.AllowsField) {
		return homeCurationFields{}, identity.ErrNotFound
	}
	return group, nil
}
