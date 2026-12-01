package identity

import (
	"context"
	"database/sql"
)

// PublishedCandidate contains the readable presentation of one published material.
type PublishedCandidate struct {
	ItemID string `json:"item_id" format:"uuid" doc:"Stable identity of the published item."`
	Title  string `json:"title" doc:"Readable published title for the requested language."`
	Slug   string `json:"slug" doc:"Canonical slug of the published translation."`
}

type PublishedCandidatePage struct {
	Items      []PublishedCandidate `json:"items"`
	NextOffset *int                 `json:"next_offset"`
}

// PublishedCandidateTarget describes the collection presentation expected by the caller.
type PublishedCandidateTarget struct {
	TypeID, TypeKey, Namespace, TitleKey string
}

const publishedCandidatesSQL = `WITH visible AS NOT MATERIALIZED (
 SELECT i.id, left(btrim(l.scalar_values ->> f.key, E' \t\n\r'), $7) AS title, l.slug
 FROM public.content_items i
 JOIN public.content_types t ON t.id=i.type_id
 JOIN public.content_publications p ON p.id=i.published_id AND p.type_id=i.type_id AND p.item_id=i.id AND p.sealed
 JOIN public.content_publication_locales l ON l.publication_id=p.id AND l.item_id=i.id AND l.locale_code=$4
 JOIN public.languages lang ON lang.code=l.locale_code AND lang.is_enabled AND lang.generation=l.locale_generation
 JOIN public.content_fields f ON f.type_id=i.type_id AND f.key=$6
 JOIN public.content_field_definitions d ON d.type_id=i.type_id AND d.field_id=f.field_id AND d.schema_no=p.schema_no
 WHERE i.type_id=$2 AND t.key=$3 AND t.route_namespace=$12 AND t.enabled
   AND (NULLIF($5,'') IS NULL OR i.id=NULLIF($5,'')::uuid)
   AND d.kind='string' AND d.scope='localized' AND d.visibility='public' AND d.required
   AND jsonb_typeof(l.scalar_values -> f.key)='string'
   AND EXISTS (
     SELECT 1 FROM public.user_roles m
     JOIN public.roles r ON r.id=m.role_id AND r.state='active'
     JOIN public.role_grants g ON g.role_id=r.id AND g.type_id=i.type_id
     JOIN public.permission_operations o ON o.key=g.operation AND o.scope='content'
     JOIN public.grant_fields gf ON gf.grant_id=g.id AND gf.type_id=g.type_id AND gf.field_id=f.field_id
     WHERE m.user_id=$1 AND g.operation=$8 AND g.scope='content'
       AND (g.object_scope='any' OR g.object_scope='assigned' AND EXISTS (
         SELECT 1 FROM public.content_item_assignments a WHERE a.item_id=i.id AND a.user_id=m.user_id))
   )
 )
 SELECT id::text,title,slug FROM visible
 WHERE title<>'' AND ($9='' OR strpos(lower(title),lower($9))>0)
 ORDER BY id LIMIT $10 OFFSET $11`

// ReadPublishedCandidates scopes the title query to the current actor before pagination.
// Call it only within the session transaction that authorized the calling feature.
func (s Session) ReadPublishedCandidates(ctx context.Context, tx *sql.Tx, target PublishedCandidateTarget, language string, query DraftListQuery) (PublishedCandidatePage, error) {
	if s.kind != sessionFull {
		return PublishedCandidatePage{}, ErrPermissionDenied
	}
	if !validDraftPage(query.Limit, query.Offset) {
		return PublishedCandidatePage{}, ErrValidation
	}
	rows, err := tx.QueryContext(ctx, publishedCandidatesSQL, s.user, target.TypeID, target.TypeKey, language, query.ItemID, target.TitleKey,
		MaxDraftSummaryTitleChars, OpContentRead, query.Title, query.Limit+1, query.Offset, target.Namespace)
	if err != nil {
		return PublishedCandidatePage{}, err
	}
	defer func() { _ = rows.Close() }()
	page := PublishedCandidatePage{Items: make([]PublishedCandidate, 0, query.Limit)}
	for rows.Next() {
		if len(page.Items) == query.Limit {
			page.NextOffset = nextDraftPageOffset(query.Limit, query.Offset)
			break
		}
		var item PublishedCandidate
		if err := rows.Scan(&item.ItemID, &item.Title, &item.Slug); err != nil {
			return PublishedCandidatePage{}, err
		}
		page.Items = append(page.Items, item)
	}
	if err := rows.Err(); err != nil {
		return PublishedCandidatePage{}, err
	}
	return page, nil
}
