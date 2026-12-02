package content

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"stepolonia/apps/api/internal/identity"
)

// Leave time to write the response within the HTTP server deadline.
const draftCandidateTimeout = 8 * time.Second

type draftCandidateTarget struct {
	typeKey, itemID string
	version, schema int64
}

type draftCandidateCommand func(context.Context, *sql.Tx, *DraftState, TypeSchema, relationAccess, identity.Session) error

// MarkSharedReadyForType records readiness for the draft's shared fields.
func (e *DraftEditor) MarkSharedReadyForType(ctx context.Context, req identity.AuthRequest, typeKey, itemID string, expected, schemaNo int64) (DraftState, error) {
	return e.runCandidate(ctx, req, draftCandidateTarget{typeKey, itemID, expected, schemaNo}, identity.OpContentReady, scopeShared,
		func(ctx context.Context, tx *sql.Tx, state *DraftState, schema TypeSchema, readable relationAccess, _ identity.Session) error {
			return markSharedReady(ctx, tx, state, schema, readable)
		})
}

// MarkReadyForType records readiness for one locale and its shared dependencies.
func (e *DraftEditor) MarkReadyForType(ctx context.Context, req identity.AuthRequest, typeKey, itemID, locale string, expected, schemaNo int64) (DraftState, error) {
	return e.runCandidate(ctx, req, draftCandidateTarget{typeKey, itemID, expected, schemaNo}, identity.OpContentReady, "", func(ctx context.Context, tx *sql.Tx, state *DraftState, schema TypeSchema, readable relationAccess, _ identity.Session) error {
		return markLocaleReady(ctx, tx, state, schema, locale, readable)
	})
}

// PublishForType publishes a snapshot of the authorized draft.
func (e *DraftEditor) PublishForType(ctx context.Context, req identity.AuthRequest, typeKey, itemID string, expected, schemaNo int64, options PublicationOptions) (DraftState, error) {
	return e.runCandidate(ctx, req, draftCandidateTarget{typeKey, itemID, expected, schemaNo}, identity.OpContentPublish, "", func(ctx context.Context, tx *sql.Tx, state *DraftState, schema TypeSchema, readable relationAccess, session identity.Session) error {
		options.publisherID = session.UserID()
		return publishCandidate(ctx, tx, state, schema, options, readable)
	})
}

func (e *DraftEditor) runCandidate(ctx context.Context, req identity.AuthRequest, target draftCandidateTarget, operation identity.Operation, fieldScope string, command draftCandidateCommand) (DraftState, error) {
	if e == nil || e.auth == nil {
		return DraftState{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var out DraftState
	err := e.auth.WithDraftCandidate(ctx, req, operation, target.itemID, func(ctx context.Context, tx *sql.Tx, session identity.Session, itemID string) error {
		access, err := session.LoadContentItemAccess(ctx, tx, operation, itemID)
		if err != nil {
			return err
		}
		if access.TypeKey != target.typeKey {
			return identity.ErrNotFound
		}
		state, schema, err := loadAuthorizedCandidate(ctx, tx, target, access, itemID, fieldScope)
		if err != nil {
			return auditedCandidateError(err)
		}
		readable := func(relation Relation) (bool, error) {
			return canReadRelation(ctx, tx, session, relation)
		}
		if operation == identity.OpContentPublish {
			readable, err = readHomeAwareRelations(ctx, tx, session, itemID, schema)
			if err != nil {
				return auditedCandidateError(databaseError(err))
			}
		}
		if err := command(ctx, tx, &state, schema, readable, session); err != nil {
			return auditedCandidateError(databaseError(err))
		}
		out, err = candidateResponse(ctx, tx, session, state, schema, operation)
		return err
	})
	return draftCommandResult(out, err)
}

func candidateResponse(ctx context.Context, tx *sql.Tx, session identity.Session, state DraftState, schema TypeSchema, operation identity.Operation) (DraftState, error) {
	read, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, state.ItemID)
	if err != nil && !errors.Is(err, identity.ErrNotFound) {
		return DraftState{}, err
	}
	out, err := draftUpdateResponse(ctx, tx, session, state, schema, read)
	if err == nil && operation == identity.OpContentPublish {
		out.PublicationID = state.PublicationID
	}
	return out, err
}

func loadAuthorizedCandidate(ctx context.Context, tx *sql.Tx, target draftCandidateTarget, access identity.ContentItemAccess, itemID, fieldScope string) (DraftState, TypeSchema, error) {
	if err := checkDraftReadSize(ctx, tx, itemID); err != nil {
		return DraftState{}, TypeSchema{}, err
	}
	state, err := loadDraft(ctx, tx, itemID)
	if err != nil {
		return DraftState{}, TypeSchema{}, databaseError(err)
	}
	schema, err := loadSchema(ctx, tx, state.TypeID, state.SchemaNo)
	if err != nil {
		return DraftState{}, TypeSchema{}, databaseError(err)
	}
	for _, field := range schema.Fields {
		if (fieldScope == "" || fieldScope == field.Scope) && !access.AllowsField(field.ID) {
			return DraftState{}, TypeSchema{}, identity.ErrPermissionDenied
		}
	}
	if err := validateDraftVersions(state, target.version, target.schema); err != nil {
		return DraftState{}, TypeSchema{}, err
	}
	current, err := currentSchema(ctx, tx, state)
	return state, current, databaseError(err)
}

// Preserve the content error while letting the administration audit expected denials.
func auditedCandidateError(err error) error {
	var domain *Error
	if errors.As(err, &domain) {
		switch domain.Kind {
		case Forbidden:
			return errors.Join(identity.ErrPermissionDenied, err)
		case Validation:
			return errors.Join(identity.ErrValidation, err)
		case Conflict:
			return errors.Join(identity.ErrVersionConflict, err)
		case NotFound:
			return errors.Join(identity.ErrNotFound, err)
		}
	}
	return err
}
