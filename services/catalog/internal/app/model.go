package app

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"time"
)

// Item is a product of the shop window: a flower, a wrapping, a ribbon or an add-on.
type Item struct {
	ID          string          `json:"id"`
	Type        string          `json:"type" example:"flower"`
	Name        string          `json:"name" example:"Роза Pink"`
	Description string          `json:"description"`
	Price       int64           `json:"price" example:"25000"` // kopecks
	Stock       int             `json:"stock" example:"300"`
	Attributes  json.RawMessage `json:"attributes" swaggertype:"object"`
	PhotoKey    string          `json:"-"`
	PhotoURL    string          `json:"photo_url"` // empty when there is no photo
	IsActive    bool            `json:"is_active"`
	Version     int64           `json:"version"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

// Store errors.
var ErrNotFound = errors.New("not found")

// Store is catalog_db. Every change of an item increments its version and adds
// catalog.item_changed to the outbox in the same transaction.
type Store interface {
	// List returns items of a type ("" = all), only active ones when onlyActive.
	List(ctx context.Context, typ string, onlyActive bool) ([]Item, error)
	Get(ctx context.Context, id string) (Item, error) // ErrNotFound
	Create(ctx context.Context, it Item) (Item, error)
	// Update locks the item, lets change modify it, saves it with version+1 and
	// the event. An error from change is returned as is and nothing is saved.
	Update(ctx context.Context, id string, change func(*Item) error) (Item, error)
}

// Cache is the shared Redis of the shop window. Get reports a miss as ok=false;
// errors mean Redis is unavailable, and the service then reads the database.
type Cache interface {
	Get(ctx context.Context, key string) (val []byte, ok bool, err error)
	Set(ctx context.Context, key string, val []byte, ttl time.Duration) error
	Delete(ctx context.Context, keys ...string) error
}

// Photos is the MinIO bucket of product photos.
type Photos interface {
	// PresignPut returns a URL the browser can PUT the file to, valid for ttl.
	PresignPut(ctx context.Context, key string, ttl time.Duration) (string, error)
	// Open returns the object and its size. ErrNotFound if there is no such object.
	Open(ctx context.Context, key string) (io.ReadCloser, int64, error)
	Delete(ctx context.Context, key string) error
	// URL is the public address of an object for the site.
	URL(key string) string
}
