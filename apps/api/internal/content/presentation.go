package content

import (
	"context"
	"database/sql"
	"encoding/json"

	"slices"
	"strings"

	"stepolonia/apps/api/internal/identity"
)

type PresentationScope struct {
	View     string `json:"view" enum:"detail,card,list"`
	Variant  string `json:"variant" maxLength:"120"`
	Language string `json:"language" maxLength:"63"`
}

type PresentationSection struct {
	ID     string              `json:"id" maxLength:"64"`
	Layout string              `json:"layout" enum:"flow,columns,feature"`
	Blocks []PresentationBlock `json:"blocks" nullable:"false" maxItems:"96"`
}

type PresentationBlock struct {
	Tone               string            `json:"tone,omitempty" enum:",eyebrow,lead,prose,primary,secondary"`
	CardStyle          string            `json:"card_style,omitempty" enum:",grid,compact"`
	OmitIfFieldID      string            `json:"omit_if_field_id,omitempty" format:"uuid"`
	FillFromFeed       bool              `json:"fill_from_feed,omitempty" doc:"Fill remaining places after an ordered selection from the source collection."`
	LimitFieldID       string            `json:"limit_field_id,omitempty" format:"uuid"`
	ModeFieldID        string            `json:"mode_field_id,omitempty" format:"uuid"`
	PinFieldIDs        []string          `json:"pin_field_ids,omitempty" maxItems:"12"`
	DestinationFieldID string            `json:"destination_field_id,omitempty" format:"uuid"`
	ID                 string            `json:"id" maxLength:"64"`
	Kind               string            `json:"kind" enum:"field,heading,feed,link,image,results"`
	FieldID            string            `json:"field_id,omitempty" format:"uuid"`
	LabelFieldID       string            `json:"label_field_id,omitempty" format:"uuid"`
	Format             string            `json:"format,omitempty" enum:"date"`
	Captions           map[string]string `json:"captions,omitempty"`
	SourceTypeID       string            `json:"source_type_id,omitempty" format:"uuid"`
	Limit              int               `json:"limit,omitempty" minimum:"1" maximum:"12"`
	Order              string            `json:"order,omitempty" enum:"oldest,newest"`
}

type Presentation struct {
	Inherited      bool     `json:"inherited"`
	RecentVersions []string `json:"recent_versions" nullable:"false"`
	PresentationScope
	Version           string                 `json:"version"`
	PublishedSections *[]PresentationSection `json:"published_sections,omitempty"`
	PublishedVersion  string                 `json:"published_version"`
	Sections          []PresentationSection  `json:"sections" nullable:"false" maxItems:"24"`
}

// PresentationBase identifies the publication copied when an editor opens an inherited view.
type PresentationBase struct {
	Variant  string `json:"variant" maxLength:"120"`
	Language string `json:"language" maxLength:"63"`
	Version  string `json:"version" pattern:"^[1-9][0-9]{0,18}$"`
}

type PresentationChange struct {
	Base           *PresentationBase `json:"base,omitempty"`
	RestoreVersion string            `json:"restore_version,omitempty" pattern:"^[1-9][0-9]{0,18}$"`
	Inherit        bool              `json:"inherit,omitempty"`
	PresentationScope
	ExpectedVersion string                `json:"expected_version" pattern:"^(0|[1-9][0-9]{0,18})$"`
	Sections        []PresentationSection `json:"sections" nullable:"false" maxItems:"24"`
}

type PresentationCatalog struct {
	Items []Presentation `json:"items" nullable:"false"`
}

func validPresentationScope(scope PresentationScope) bool {
	if !slices.Contains([]string{detailView, cardView, listView}, scope.View) || scope.View != detailView && scope.Variant != "" || !validCollectionName(scope.Variant) || strings.TrimSpace(scope.Variant) != scope.Variant {
		return false
	}
	if scope.Language == "" {
		return true
	}
	code, err := normalizeLanguage(scope.Language)
	return err == nil && code == scope.Language
}

const presentationRows = `SELECT p.view_kind,p.variant,p.language_scope,p.version::text,coalesce(p.published_version,0)::text,r.sections,(SELECT prev.sections FROM public.content_presentation_revisions prev WHERE (prev.type_id,prev.view_kind,prev.variant,prev.language_scope,prev.version)=(p.type_id,p.view_kind,p.variant,p.language_scope,p.published_version)),
 to_json(ARRAY(SELECT v.version::text FROM public.content_presentation_revisions v WHERE (v.type_id,v.view_kind,v.variant,v.language_scope)=(p.type_id,p.view_kind,p.variant,p.language_scope) AND v.revision_action='published' ORDER BY v.version DESC LIMIT 20)),r.revision_action='inherited' FROM public.content_presentations p
 JOIN public.content_presentation_revisions r USING(type_id,view_kind,variant,language_scope,version)
 WHERE p.type_id=$1`

func scanPresentation(row publicScanner) (Presentation, error) {
	var p Presentation
	var raw, published, history []byte
	err := row.Scan(&p.View, &p.Variant, &p.Language, &p.Version, &p.PublishedVersion, &raw, &published, &history, &p.Inherited)
	if err == nil {
		err = json.Unmarshal(raw, &p.Sections)
	}
	if err == nil && len(published) > 0 {
		err = json.Unmarshal(published, &p.PublishedSections)
	}
	if err == nil {
		err = json.Unmarshal(history, &p.RecentVersions)
	}
	return p, err
}

func (e *DraftEditor) ReadPresentations(ctx context.Context, req identity.AuthRequest, key string) (PresentationCatalog, error) {
	if e == nil || e.auth == nil {
		return PresentationCatalog{}, identity.ErrSecurityUnavailable
	}
	out := PresentationCatalog{Items: []Presentation{}}
	err := e.auth.WithCollectionRead(ctx, req, func(ctx context.Context, tx *sql.Tx) error {
		schema, err := loadManagedCollection(ctx, tx, key)
		if err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, presentationRows+` ORDER BY p.view_kind,p.variant,p.language_scope`, schema.TypeID)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			p, err := scanPresentation(rows)
			if err != nil {
				return err
			}
			out.Items = append(out.Items, p)
		}
		return rows.Err()
	})
	return out, err
}

func (e *DraftEditor) ChangePresentation(ctx context.Context, req identity.AuthRequest, key string, change PresentationChange, publish bool) (Presentation, error) {
	if e == nil || e.auth == nil {
		return Presentation{}, identity.ErrSecurityUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var out Presentation
	err := e.auth.WithPresentationWrite(ctx, req, publish, func(ctx context.Context, tx *sql.Tx) (string, bool, error) {
		schema, err := loadManagedCollection(ctx, tx, key)
		if err != nil {
			return "", false, auditedCandidateError(err)
		}
		var affectsHome bool
		out, affectsHome, err = writePresentation(ctx, tx, schema, change, publish)
		return schema.TypeID, affectsHome, err
	})
	if err != nil {
		return Presentation{}, err
	}
	return out, nil
}
