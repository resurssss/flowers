package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/image/webp"
)

const (
	photoType    = "image/webp"
	maxPhotoSize = 1 << 20 // 1 MiB
	maxPhotoSide = 2000    // px
	uploadTTL    = 5 * time.Minute
)

// PhotoUploadInput is the body of POST /catalog/items/{id}/photo-upload.
type PhotoUploadInput struct {
	ContentType string `json:"content_type" example:"image/webp"`
	Size        int64  `json:"size" example:"245760"`
}

// PhotoUpload is where the browser puts the file.
type PhotoUpload struct {
	UploadURL string `json:"upload_url"` // PUT the file here, valid 5 minutes
	Key       string `json:"key"`        // pass it to photo-uploaded
}

func (in PhotoUploadInput) check() error {
	if in.ContentType != photoType || in.Size <= 0 || in.Size > maxPhotoSize {
		return invalid("bad_photo", "Фото: только WebP до 1 МБ")
	}
	return nil
}

// newItemScope is the folder of photos uploaded before their item exists.
const newItemScope = "new"

// StartNewPhotoUpload signs a PUT URL for a photo of an item that is not created
// yet (POST /catalog/photo-upload). The admin uploads the file first and then
// sends its key together with the item data, so the item appears with its photo
// in one request. The key is items/new/{upload_id}/photo.webp.
func (s *Service) StartNewPhotoUpload(ctx context.Context, in PhotoUploadInput) (PhotoUpload, error) {
	if err := in.check(); err != nil {
		return PhotoUpload{}, err
	}
	return s.signUpload(ctx, newItemScope)
}

func (s *Service) signUpload(ctx context.Context, scope string) (PhotoUpload, error) {
	key := fmt.Sprintf("items/%s/%s/photo.webp", scope, uuid.NewString())
	url, err := s.photos.PresignPut(ctx, key, uploadTTL)
	if err != nil {
		return PhotoUpload{}, err
	}
	return PhotoUpload{UploadURL: url, Key: key}, nil
}

// StartPhotoUpload checks the file the admin chose and signs a PUT URL to MinIO
// for a new key items/{id}/{upload_id}/photo.webp (scenario 9, steps 2–4).
func (s *Service) StartPhotoUpload(ctx context.Context, id string, in PhotoUploadInput) (PhotoUpload, error) {
	if err := in.check(); err != nil {
		return PhotoUpload{}, err
	}
	if uuid.Validate(id) != nil {
		return PhotoUpload{}, errNoItem
	}
	if _, err := s.store.Get(ctx, id); err != nil {
		if errors.Is(err, ErrNotFound) {
			return PhotoUpload{}, errNoItem
		}
		return PhotoUpload{}, err
	}
	return s.signUpload(ctx, id)
}

// PhotoUploaded checks the uploaded file (a WebP up to 1 MB and 2000×2000) and
// attaches it to the item; the change goes out as catalog.item_changed, which
// drops the cached shop window (scenario 9, steps 6–10). A bad file is deleted.
func (s *Service) PhotoUploaded(ctx context.Context, id, key string) (Item, error) {
	if uuid.Validate(id) != nil {
		return Item{}, errNoItem
	}
	if err := s.verifyPhoto(ctx, id, key); err != nil {
		return Item{}, err
	}
	return s.update(ctx, id, func(it *Item) error { it.PhotoKey = key; return nil })
}

// verifyPhoto accepts a key made for this item (or for a new one when id is
// empty) and checks the uploaded file; a bad file is deleted.
func (s *Service) verifyPhoto(ctx context.Context, id, key string) error {
	scope := id
	if id == "" {
		scope = newItemScope
	}
	if !validKey(scope, key) {
		return invalid("bad_key", "Неверный ключ загрузки")
	}
	if err := s.checkPhoto(ctx, key); err != nil {
		if _, ok := AsError(err); ok {
			if derr := s.photos.Delete(ctx, key); derr != nil {
				s.log.WarnContext(ctx, "cannot delete a rejected photo", "key", key, "error", derr)
			}
		}
		return err
	}
	return nil
}

// validKey accepts only the shape signUpload makes for this scope (an item id or "new").
func validKey(id, key string) bool {
	rest, ok := strings.CutPrefix(key, "items/"+id+"/")
	if !ok {
		return false
	}
	upload, ok := strings.CutSuffix(rest, "/photo.webp")
	return ok && uuid.Validate(upload) == nil
}

func (s *Service) checkPhoto(ctx context.Context, key string) error {
	r, size, err := s.photos.Open(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return invalid("photo_missing", "Файл не загружен")
	}
	if err != nil {
		return err
	}
	defer r.Close()
	if size > maxPhotoSize {
		return invalid("bad_photo", "Фото больше 1 МБ")
	}
	cfg, err := webp.DecodeConfig(io.LimitReader(r, maxPhotoSize))
	if err != nil {
		return invalid("bad_photo", "Файл не WebP")
	}
	if cfg.Width > maxPhotoSide || cfg.Height > maxPhotoSide {
		return invalid("bad_photo", "Фото больше 2000×2000")
	}
	return nil
}
