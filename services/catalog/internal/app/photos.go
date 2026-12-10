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

// StartPhotoUpload checks the file the admin chose and signs a PUT URL to MinIO
// for a new key items/{id}/{upload_id}/photo.webp (scenario 9, steps 2–4).
func (s *Service) StartPhotoUpload(ctx context.Context, id string, in PhotoUploadInput) (PhotoUpload, error) {
	if in.ContentType != photoType || in.Size <= 0 || in.Size > maxPhotoSize {
		return PhotoUpload{}, invalid("bad_photo", "Фото: только WebP до 1 МБ")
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
	key := fmt.Sprintf("items/%s/%s/photo.webp", id, uuid.NewString())
	url, err := s.photos.PresignPut(ctx, key, uploadTTL)
	if err != nil {
		return PhotoUpload{}, err
	}
	return PhotoUpload{UploadURL: url, Key: key}, nil
}

// PhotoUploaded checks the uploaded file (a WebP up to 1 MB and 2000×2000) and
// attaches it to the item; the change goes out as catalog.item_changed, which
// drops the cached shop window (scenario 9, steps 6–10). A bad file is deleted.
func (s *Service) PhotoUploaded(ctx context.Context, id, key string) (Item, error) {
	if uuid.Validate(id) != nil {
		return Item{}, errNoItem
	}
	if !validKey(id, key) {
		return Item{}, invalid("bad_key", "Неверный ключ загрузки")
	}
	if err := s.checkPhoto(ctx, key); err != nil {
		if _, ok := AsError(err); ok {
			if derr := s.photos.Delete(ctx, key); derr != nil {
				s.log.WarnContext(ctx, "cannot delete a rejected photo", "key", key, "error", derr)
			}
		}
		return Item{}, err
	}
	return s.update(ctx, id, func(it *Item) error { it.PhotoKey = key; return nil })
}

// validKey accepts only the shape StartPhotoUpload makes for this item.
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
