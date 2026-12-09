// Package apptest has in-memory doubles of the Catalog store, cache and photo
// storage for tests of internal/app and internal/api: no PostgreSQL, Redis or MinIO.
package apptest

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"sort"
	"sync"
	"time"

	"bloomy.local/pkg/events"

	"bloomy.local/services/catalog/internal/app"
)

// Store keeps items in a map and counts the catalog.item_changed events it would send.
type Store struct {
	mu      sync.Mutex
	items   map[string]app.Item
	res     map[string]*app.Reservation
	seen    map[string]bool // inbox: processed event ids
	Events  []string        // item ids, one per change
	Queries int             // List and Get calls, to see the cache working
}

func NewStore(items ...app.Item) *Store {
	s := &Store{items: map[string]app.Item{}, res: map[string]*app.Reservation{}, seen: map[string]bool{}}
	for _, it := range items {
		s.items[it.ID] = it
	}
	return s
}

var _ app.Store = (*Store)(nil)

func (s *Store) List(_ context.Context, typ string, onlyActive bool) ([]app.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Queries++
	var out []app.Item
	for _, it := range s.items {
		if (typ == "" || it.Type == typ) && (it.IsActive || !onlyActive) {
			out = append(out, s.withReserved(it))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s *Store) Get(_ context.Context, id string) (app.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Queries++
	it, ok := s.items[id]
	if !ok {
		return app.Item{}, app.ErrNotFound
	}
	return s.withReserved(it), nil
}

func (s *Store) Create(_ context.Context, it app.Item) (app.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it.Version = 1
	s.items[it.ID] = it
	s.Events = append(s.Events, it.ID)
	return it, nil
}

func (s *Store) Update(_ context.Context, id string, change func(*app.Item) error) (app.Item, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	it, ok := s.items[id]
	if !ok {
		return app.Item{}, app.ErrNotFound
	}
	it = s.withReserved(it)
	if err := change(&it); err != nil {
		return app.Item{}, err
	}
	it.Version++
	s.items[id] = it
	s.Events = append(s.Events, id)
	return it, nil
}

func (s *Store) withReserved(it app.Item) app.Item {
	it.Reserved = 0
	for _, r := range s.res {
		if r.Status != "active" || !r.ExpiresAt.After(time.Now()) {
			continue
		}
		for _, l := range r.Items {
			if l.ItemID == it.ID {
				it.Reserved += l.Qty
			}
		}
	}
	return it
}

func (s *Store) Reserve(_ context.Context, orderID string, lines []app.Line, expiresAt time.Time) (app.Reservation, []app.Shortage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if r, ok := s.res[orderID]; ok {
		return *r, nil, nil
	}
	var short []app.Shortage
	for _, l := range lines {
		it, ok := s.items[l.ItemID]
		available := 0
		if ok && it.IsActive {
			available = it.Stock - s.withReserved(it).Reserved
		}
		if available < l.Qty {
			short = append(short, app.Shortage{ItemID: l.ItemID, Name: it.Name, Requested: l.Qty, Available: max(available, 0)})
		}
	}
	if len(short) > 0 {
		return app.Reservation{}, short, nil
	}
	r := &app.Reservation{OrderID: orderID, Status: "active", ExpiresAt: expiresAt}
	for _, l := range lines {
		it := s.items[l.ItemID]
		r.Items = append(r.Items, app.ReservedLine{ItemID: it.ID, Name: it.Name, Price: it.Price, Qty: l.Qty})
		s.Events = append(s.Events, it.ID)
	}
	s.res[orderID] = r
	return *r, nil, nil
}

// Reservation returns a copy of the order's reservation.
func (s *Store) Reservation(orderID string) (app.Reservation, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.res[orderID]
	if !ok {
		return app.Reservation{}, false
	}
	return *r, true
}

func (s *Store) once(env events.Envelope) bool {
	if s.seen[env.EventID] {
		return false
	}
	s.seen[env.EventID] = true
	return true
}

func (s *Store) addStock(r *app.Reservation, sign int) {
	for _, l := range r.Items {
		it := s.items[l.ItemID]
		it.Stock = max(it.Stock+sign*l.Qty, 0)
		it.Version++
		s.items[l.ItemID] = it
		s.Events = append(s.Events, it.ID)
	}
}

func (s *Store) Paid(_ context.Context, env events.Envelope, orderID string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.once(env) {
		return true, nil
	}
	if r, ok := s.res[orderID]; ok && (r.Status == "active" || r.Status == "expired") {
		s.addStock(r, -1)
		r.Status = "confirmed"
	}
	return false, nil
}

func (s *Store) Cancelled(_ context.Context, env events.Envelope, orderID string, restock bool) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.once(env) {
		return true, nil
	}
	r, ok := s.res[orderID]
	if !ok || r.Status == "released" {
		return false, nil
	}
	if r.Status == "confirmed" && restock {
		s.addStock(r, +1)
	}
	r.Status = "released"
	return false, nil
}

func (s *Store) Expire(_ context.Context, now time.Time) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n := 0
	for _, r := range s.res {
		if r.Status == "active" && !r.ExpiresAt.After(now) {
			r.Status = "expired"
			n++
		}
	}
	return n, nil
}

// Cache is a map; Down makes every call fail like an unreachable Redis.
type Cache struct {
	mu   sync.Mutex
	data map[string][]byte
	Down bool
}

var errDown = errors.New("redis is down")

func (c *Cache) Get(_ context.Context, key string) ([]byte, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Down {
		return nil, false, errDown
	}
	v, ok := c.data[key]
	return v, ok, nil
}

func (c *Cache) Set(_ context.Context, key string, val []byte, _ time.Duration) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Down {
		return errDown
	}
	if c.data == nil {
		c.data = map[string][]byte{}
	}
	c.data[key] = val
	return nil
}

func (c *Cache) Delete(_ context.Context, keys ...string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.Down {
		return errDown
	}
	for _, k := range keys {
		delete(c.data, k)
	}
	return nil
}

// Has reports whether the key is cached.
func (c *Cache) Has(key string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.data[key]
	return ok
}

// Photos keeps uploaded files in memory; Put plays the browser's upload.
type Photos struct {
	mu    sync.Mutex
	files map[string][]byte
}

func (p *Photos) PresignPut(_ context.Context, key string, _ time.Duration) (string, error) {
	return "/media/bloomy-media/" + key + "?X-Amz-Signature=test", nil
}

// Put stores a file as if the browser had uploaded it.
func (p *Photos) Put(key string, data []byte) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.files == nil {
		p.files = map[string][]byte{}
	}
	p.files[key] = data
}

// Exists reports whether a file is stored.
func (p *Photos) Exists(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	_, ok := p.files[key]
	return ok
}

func (p *Photos) Open(_ context.Context, key string) (io.ReadCloser, int64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	b, ok := p.files[key]
	if !ok {
		return nil, 0, app.ErrNotFound
	}
	return io.NopCloser(bytes.NewReader(b)), int64(len(b)), nil
}

func (p *Photos) Delete(_ context.Context, key string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	delete(p.files, key)
	return nil
}

func (p *Photos) URL(key string) string { return "/media/bloomy-media/" + key }

// WebP returns the header of a lossless WebP of the given size: enough for
// webp.DecodeConfig, which is all Catalog reads.
func WebP(width, height int) []byte {
	bits := uint32(width-1) | uint32(height-1)<<14
	chunk := []byte{0x2f, 0, 0, 0, 0}
	binary.LittleEndian.PutUint32(chunk[1:], bits)
	var b bytes.Buffer
	b.WriteString("RIFF")
	binary.Write(&b, binary.LittleEndian, uint32(4+8+len(chunk)))
	b.WriteString("WEBPVP8L")
	binary.Write(&b, binary.LittleEndian, uint32(len(chunk)))
	b.Write(chunk)
	return b.Bytes()
}
