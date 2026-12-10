package content

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"stepolonia/apps/api/internal/identity"
)

const (
	// ImagePath is the same-origin prefix for stored inline image URLs.
	ImagePath = "/api/v1/content-images/"
	// MaxImageBytes bounds the uploaded and stored raster payload.
	MaxImageBytes             = 5 * 1024 * 1024
	JPEGMediaType             = "image/jpeg"
	PNGMediaType              = "image/png"
	maxImagePixels            = 16 * 1024 * 1024
	maxImageSide              = 8192
	maxInstallationImages     = 4096
	maxInstallationImageBytes = 256 * 1024 * 1024
)

const invalidImageCode = "invalid_image"

type Image struct {
	MediaType string
	Data      []byte
}

type ImageUpload struct {
	TypeKey         string
	ItemID          string
	FieldID         string
	Language        string
	ExpectedVersion int64
	SchemaNo        int64
	Image           Image
}

func coerceImage(input Image) (Image, error) {
	if len(input.Data) > MaxImageBytes {
		return Image{}, problem(Validation, invalidImageCode)
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(input.Data))
	if err != nil || "image/"+format != input.MediaType || config.Width < 1 || config.Height < 1 ||
		config.Width > maxImageSide || config.Height > maxImageSide || config.Width > maxImagePixels/config.Height {
		return Image{}, problem(Validation, invalidImageCode)
	}
	raster, _, err := image.Decode(bytes.NewReader(input.Data))
	if err != nil {
		return Image{}, problem(Validation, invalidImageCode)
	}
	data := &imageBuffer{}
	switch input.MediaType {
	case JPEGMediaType:
		err = jpeg.Encode(data, raster, &jpeg.Options{Quality: 90})
	case PNGMediaType:
		err = png.Encode(data, raster)
	default:
		return Image{}, problem(Validation, invalidImageCode)
	}
	if err != nil {
		return Image{}, problem(Validation, invalidImageCode)
	}
	return Image{MediaType: input.MediaType, Data: data.Bytes()}, nil
}

type imageBuffer struct{ bytes.Buffer }

func (b *imageBuffer) Write(v []byte) (int, error) {
	if len(v) > MaxImageBytes-b.Len() {
		return 0, errors.New("image encoding exceeds size limit")
	}
	return b.Buffer.Write(v)
}

func validImageID(id string) bool {
	var parsed pgtype.UUID
	return len(id) == 36 && id[8] == '-' && id[13] == '-' && id[18] == '-' && id[23] == '-' && id == strings.ToLower(id) && parsed.Scan(id) == nil && parsed.Valid
}

// AuthorizeImageUpload checks credentials, CSRF and target ownership before the
// HTTP transport reads the body. The write repeats these checks after encoding.
func (e *DraftEditor) AuthorizeImageUpload(ctx context.Context, req identity.AuthRequest, input ImageUpload) error {
	if e == nil || e.auth == nil {
		return identity.ErrSecurityUnavailable
	}
	if !validImageID(input.ItemID) {
		return identity.ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, draftReadTimeout)
	defer cancel()
	return e.auth.WithDraftImageUploadPreflight(ctx, req, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		_, err := authorizeImageUpload(ctx, tx, session, input.ItemID, input)
		return err
	})
}

// UploadImage checks the exact field, language and version. The image is independent of today's
// draft value, allowing the author to preview it before saving the Markdown document.
func (e *DraftEditor) UploadImage(ctx context.Context, req identity.AuthRequest, input ImageUpload) (string, error) {
	if e == nil || e.auth == nil {
		return "", identity.ErrSecurityUnavailable
	}
	raster, err := coerceImage(input.Image)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, draftCandidateTimeout)
	defer cancel()
	var id string
	err = e.auth.WithDraftImageUpload(ctx, req, input.ItemID, func(ctx context.Context, tx *sql.Tx, session identity.Session, itemID string) error {
		typeID, err := authorizeImageUpload(ctx, tx, session, itemID, input)
		if err != nil {
			return err
		}
		id, err = storeImage(ctx, tx, itemID, typeID, input, raster)
		return err
	})
	if err != nil {
		return "", err
	}
	return ImagePath + id, nil
}

func authorizeImageUpload(ctx context.Context, tx *sql.Tx, session identity.Session, itemID string, input ImageUpload) (string, error) {
	if !validImageID(input.FieldID) {
		return "", identity.ErrNotFound
	}
	update, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentUpdate, itemID)
	if err != nil {
		return "", err
	}
	if update.TypeKey != input.TypeKey || !update.AllowsField(input.FieldID) {
		return "", identity.ErrNotFound
	}
	if err := requireImageRead(ctx, tx, session, itemID, input.FieldID); err != nil {
		return "", err
	}
	var state DraftState
	var scope string
	err = tx.QueryRowContext(ctx, `SELECT i.version, d.schema_no, f.scope
 FROM public.content_items AS i JOIN public.content_drafts AS d ON d.item_id=i.id
 JOIN public.content_field_definitions AS f ON f.type_id=d.type_id AND f.schema_no=d.schema_no
 WHERE i.id=$1 AND f.field_id=$2 AND f.kind IN ('markdown','image')`, itemID, input.FieldID).Scan(&state.Version, &state.SchemaNo, &scope)
	if errors.Is(err, sql.ErrNoRows) {
		return "", identity.ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if err := validateDraftVersions(state, input.ExpectedVersion, input.SchemaNo); err != nil {
		return "", err
	}
	if (scope == scopeLocalized) != (input.Language != "") {
		return "", problem(Validation, invalidLanguageCode)
	}
	if input.Language != "" {
		if _, err := languageGeneration(ctx, tx, input.Language); err != nil {
			return "", err
		}
	}
	return update.TypeID, nil
}

func storeImage(ctx context.Context, tx *sql.Tx, itemID, typeID string, input ImageUpload, raster Image) (string, error) {
	digest := sha256.Sum256(raster.Data)
	var existing string
	err := tx.QueryRowContext(ctx, `SELECT id::text FROM public.content_images
 WHERE type_id=$1 AND item_id=$2 AND field_id=$3 AND locale_scope=$4 AND digest=$5`,
		typeID, itemID, input.FieldID, input.Language, digest[:]).Scan(&existing)
	if err == nil {
		_, err = tx.ExecContext(ctx, `UPDATE public.content_images SET retained_at=clock_timestamp() WHERE id=$1`, existing)
		return existing, err
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if err := checkImageCapacity(ctx, tx, len(raster.Data)); err != nil {
		return "", err
	}
	id, err := newID()
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO public.content_images (id,item_id,type_id,field_id,locale_scope,media_type,raster_bytes,digest)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, id, itemID, typeID, input.FieldID, input.Language, raster.MediaType, raster.Data, digest[:])
	return id, err
}

func requireImageRead(ctx context.Context, tx *sql.Tx, session identity.Session, itemID, fieldID string) error {
	read, err := session.LoadContentItemAccess(ctx, tx, identity.OpContentRead, itemID)
	if err != nil {
		return err
	}
	if !read.AllowsField(fieldID) {
		return identity.ErrNotFound
	}
	return nil
}

func (e *DraftEditor) ReadDraftImage(ctx context.Context, req identity.AuthRequest, id string) (Image, error) {
	if e == nil || e.auth == nil || !validImageID(id) {
		return Image{}, identity.ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, draftReadTimeout)
	defer cancel()
	var result Image
	err := e.auth.WithSession(ctx, req, false, func(ctx context.Context, tx *sql.Tx, session identity.Session) error {
		var itemID, fieldID string
		err := tx.QueryRowContext(ctx, `SELECT a.item_id::text,a.field_id::text FROM public.content_images a
 JOIN public.content_drafts d ON a.item_id=d.item_id
 JOIN public.content_field_definitions f ON f.type_id=d.type_id AND f.schema_no=d.schema_no AND f.field_id=a.field_id
 WHERE a.id=$1 AND f.kind IN ('markdown','image') AND (
  (f.scope='shared' AND a.locale_scope='') OR
  (f.scope='localized' AND EXISTS(SELECT 1 FROM public.languages l WHERE l.code=a.locale_scope AND l.is_enabled))
 )`, id).Scan(&itemID, &fieldID)
		if errors.Is(err, sql.ErrNoRows) {
			return identity.ErrNotFound
		}
		if err != nil {
			return err
		}
		if err := requireImageRead(ctx, tx, session, itemID, fieldID); err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, `SELECT media_type,raster_bytes FROM public.content_images WHERE id=$1`, id).Scan(&result.MediaType, &result.Data)
	})
	return result, err
}

func (r *PublicReader) ReadImage(ctx context.Context, id string) (Image, error) {
	if !validImageID(id) {
		return Image{}, problem(NotFound, contentNotFoundCode)
	}
	tx, err := r.begin(ctx)
	if err != nil {
		return Image{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var result Image
	err = tx.QueryRowContext(ctx, `SELECT media_type,raster_bytes FROM public.public_content_images WHERE id=$1`, id).Scan(&result.MediaType, &result.Data)
	if errors.Is(err, sql.ErrNoRows) {
		return Image{}, problem(NotFound, contentNotFoundCode)
	}
	if err != nil {
		return Image{}, databaseError(err)
	}
	return result, databaseError(tx.Commit())
}
