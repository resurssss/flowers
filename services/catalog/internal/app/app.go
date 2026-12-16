// Package app is the business logic of Catalog (board, sections 6 and 7,
// scenarios 3 and 9): the shop window with its Redis cache, the admin's
// assortment, the florist's stock and product photos. Handlers in internal/api
// call it; it uses a Store, a Cache and Photos.
package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"golang.org/x/sync/singleflight"

	"bloomy.local/pkg/domain"
)

const (
	cacheTTL      = 5 * time.Minute
	cachePrefix   = "catalog:v1:" // bump v1 when the cached JSON changes shape
	maxPrice      = 1_000_000_00  // 1 000 000 ₽ in kopecks
	maxStock      = 100_000
	maxAttributes = 2048 // bytes of JSON
)

// Types are the item types, in the order of the constructor steps.
var Types = []string{domain.ItemFlower, domain.ItemWrapping, domain.ItemRibbon, domain.ItemAddon}

// Service is Catalog. Create it with New.
type Service struct {
	store  Store
	cache  Cache
	photos Photos
	log    *slog.Logger
	group  singleflight.Group
	now    func() time.Time
}

// New makes the service.
func New(store Store, cache Cache, photos Photos, log *slog.Logger) *Service {
	return &Service{store: store, cache: cache, photos: photos, log: log, now: time.Now}
}

// ---- shop window (no token, cached) ----

// listKey is the cache key of the shop window: catalog:v1:items:flower, or :all.
func listKey(typ string) string {
	if typ == "" {
		typ = "all"
	}
	return cachePrefix + "items:" + typ
}

func itemKey(id string) string { return cachePrefix + "item:" + id }

// CacheKeys are the keys to drop when an item changes: every list and the item.
func CacheKeys(itemID string) []string {
	keys := []string{listKey(""), itemKey(itemID)}
	for _, t := range Types {
		keys = append(keys, listKey(t))
	}
	return keys
}

// Items is the shop window: active items of a type ("" = all). Cache-aside:
// Redis first; on a miss one request per key goes to the database (singleflight)
// and the result is stored for 5 minutes. If Redis is down the database answers.
func (s *Service) Items(ctx context.Context, typ string) ([]Item, error) {
	if typ != "" && !slices.Contains(Types, typ) {
		return nil, invalid("bad_type", "Тип: flower, wrapping, ribbon или addon")
	}
	var list []Item
	err := s.cached(ctx, listKey(typ), &list, func(ctx context.Context) (any, error) {
		items, err := s.store.List(ctx, typ, true)
		if err != nil {
			return nil, err
		}
		return s.withURLs(items), nil
	})
	if list == nil {
		list = []Item{}
	}
	return list, err
}

// Item is one active item of the shop window, cached like the list.
func (s *Service) Item(ctx context.Context, id string) (Item, error) {
	if uuid.Validate(id) != nil {
		return Item{}, errNoItem
	}
	var it Item
	err := s.cached(ctx, itemKey(id), &it, func(ctx context.Context) (any, error) {
		it, err := s.store.Get(ctx, id)
		if errors.Is(err, ErrNotFound) || (err == nil && !it.IsActive) {
			return nil, errNoItem
		}
		if err != nil {
			return nil, err
		}
		return s.withURL(it), nil
	})
	return it, err
}

// cached reads key into dst, or loads it once (singleflight) and stores it.
func (s *Service) cached(ctx context.Context, key string, dst any, load func(context.Context) (any, error)) error {
	if raw, ok, err := s.cache.Get(ctx, key); err != nil {
		s.log.WarnContext(ctx, "cache unavailable, reading the database", "key", key, "error", err)
	} else if ok && json.Unmarshal(raw, dst) == nil {
		return nil
	}
	raw, err, _ := s.group.Do(key, func() (any, error) {
		// Detached from the first caller: its cancel must not fail the others.
		v, err := load(context.WithoutCancel(ctx))
		if err != nil {
			return nil, err
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		if err := s.cache.Set(ctx, key, b, cacheTTL); err != nil {
			s.log.WarnContext(ctx, "cannot fill the cache", "key", key, "error", err)
		}
		return b, nil
	})
	if err != nil {
		return err
	}
	return json.Unmarshal(raw.([]byte), dst)
}

// InvalidateItem drops the cached shop window after catalog.item_changed.
func (s *Service) InvalidateItem(ctx context.Context, itemID string) error {
	return s.cache.Delete(ctx, CacheKeys(itemID)...)
}

// ---- admin: assortment ----

// ItemInput is the body of POST and PUT /catalog/items. Stock is not here: the
// florist keeps it.
type ItemInput struct {
	Type        string          `json:"type" example:"flower"`
	Name        string          `json:"name" example:"Роза Pink"`
	Description string          `json:"description" example:"Пастельная роза 50 см"`
	Price       int64           `json:"price" example:"25000"` // kopecks
	Attributes  json.RawMessage `json:"attributes" swaggertype:"object"`
	// PhotoKey is the key from POST /catalog/photo-upload (new item) or from
	// photo-upload of this item; the file must already be in MinIO. Empty keeps
	// the current photo (or none).
	PhotoKey string `json:"photo_key,omitempty" example:"items/new/5f1c.../photo.webp"`
}

func (in ItemInput) clean() (ItemInput, error) {
	if !slices.Contains(Types, in.Type) {
		return in, invalid("bad_type", "Тип: flower, wrapping, ribbon или addon")
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || utf8.RuneCountInString(in.Name) > 100 {
		return in, invalid("bad_name", "Укажите название (до 100 символов)")
	}
	in.Description = strings.TrimSpace(in.Description)
	if utf8.RuneCountInString(in.Description) > 1000 {
		return in, invalid("bad_description", "Описание до 1000 символов")
	}
	if in.Price < 0 || in.Price > maxPrice {
		return in, invalid("bad_price", "Цена в копейках, от 0 до 100 000 000")
	}
	attrs := bytes.TrimSpace(in.Attributes)
	if len(attrs) == 0 || string(attrs) == "null" {
		attrs = []byte("{}")
	}
	var obj map[string]any
	if len(attrs) > maxAttributes || json.Unmarshal(attrs, &obj) != nil {
		return in, invalid("bad_attributes", "attributes: JSON-объект до 2 КБ")
	}
	in.Attributes = attrs
	return in, nil
}

// AdminItems lists items of a type including those taken off sale. Not cached:
// the admin must see the database as it is.
func (s *Service) AdminItems(ctx context.Context, typ string) ([]Item, error) {
	if typ != "" && !slices.Contains(Types, typ) {
		return nil, invalid("bad_type", "Тип: flower, wrapping, ribbon или addon")
	}
	items, err := s.store.List(ctx, typ, false)
	if items == nil {
		items = []Item{}
	}
	return s.withURLs(items), err
}

// CreateItem adds an item with zero stock; the florist sets the stock.
func (s *Service) CreateItem(ctx context.Context, in ItemInput) (Item, error) {
	in, err := in.clean()
	if err != nil {
		return Item{}, err
	}
	if in.PhotoKey != "" {
		// The photo is checked before the item is saved: a bad file means no item.
		if err := s.verifyPhoto(ctx, "", in.PhotoKey); err != nil {
			return Item{}, err
		}
	}
	it, err := s.store.Create(ctx, Item{
		ID: uuid.NewString(), Type: in.Type, Name: in.Name, Description: in.Description,
		Price: in.Price, Attributes: in.Attributes, PhotoKey: in.PhotoKey, IsActive: true, Version: 1, UpdatedAt: s.now(),
	})
	if err == nil {
		// The new item must show up in the shop window at once, not after the event.
		if derr := s.InvalidateItem(ctx, it.ID); derr != nil {
			s.log.WarnContext(ctx, "cannot drop the cache after a new item", "item", it.ID, "error", derr)
		}
	}
	return s.withURL(it), err
}

// UpdateItem replaces type, name, description, price and attributes.
func (s *Service) UpdateItem(ctx context.Context, id string, in ItemInput) (Item, error) {
	in, err := in.clean()
	if err != nil {
		return Item{}, err
	}
	if in.PhotoKey != "" {
		if uuid.Validate(id) != nil {
			return Item{}, errNoItem
		}
		if err := s.verifyPhoto(ctx, id, in.PhotoKey); err != nil {
			return Item{}, err
		}
	}
	return s.update(ctx, id, func(it *Item) error {
		it.Type, it.Name, it.Description, it.Price, it.Attributes = in.Type, in.Name, in.Description, in.Price, in.Attributes
		if in.PhotoKey != "" {
			it.PhotoKey = in.PhotoKey
		}
		return nil
	})
}

// SetActive takes an item off sale (DELETE) or returns it (restore). The row
// stays: orders keep their own snapshot, and the item can come back.
func (s *Service) SetActive(ctx context.Context, id string, active bool) (Item, error) {
	return s.update(ctx, id, func(it *Item) error { it.IsActive = active; return nil })
}

// ---- florist: stock ----

// SetStock sets how many units are in the shop.
func (s *Service) SetStock(ctx context.Context, id string, stock int) (Item, error) {
	if stock < 0 || stock > maxStock {
		return Item{}, invalid("bad_stock", "Остаток от 0 до 100 000")
	}
	return s.update(ctx, id, func(it *Item) error {
		// Flowers held by unpaid orders cannot disappear from the shop.
		if stock < it.Reserved {
			return &Error{KindConflict, "stock_reserved", fmt.Sprintf("В резерве под заказы %d шт., остаток не может быть меньше", it.Reserved)}
		}
		it.Stock = stock
		return nil
	})
}

// ---- helpers ----

func (s *Service) update(ctx context.Context, id string, change func(*Item) error) (Item, error) {
	if uuid.Validate(id) != nil {
		return Item{}, errNoItem
	}
	it, err := s.store.Update(ctx, id, func(it *Item) error {
		if err := change(it); err != nil {
			return err
		}
		it.UpdatedAt = s.now()
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return Item{}, errNoItem
	}
	if err == nil {
		// Drop the cached shop window right after the commit, so whoever made the change (the florist
		// who sets a stock, the admin) reads the new value at once. The catalog.item_changed event drops it
		// again for the other copies and covers a failure here; without this the first read after a save
		// returned the old stock until the event was processed.
		if derr := s.InvalidateItem(ctx, id); derr != nil {
			s.log.WarnContext(ctx, "cannot drop the cache after a change", "item", id, "error", derr)
		}
	}
	return s.withURL(it), err
}

func (s *Service) withURL(it Item) Item {
	it.PhotoURL = ""
	if it.PhotoKey != "" {
		it.PhotoURL = s.photos.URL(it.PhotoKey)
	}
	return it
}

func (s *Service) withURLs(items []Item) []Item {
	for i := range items {
		items[i] = s.withURL(items[i])
	}
	return items
}
