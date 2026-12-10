package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"bloomy.local/pkg/dbtest"
	"bloomy.local/pkg/domain"
	"bloomy.local/pkg/events"
)

// clock is the time of the tests: 2026-12-10 09:00 in Moscow.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

var moscow = mustLoc("Europe/Moscow")

func mustLoc(name string) *time.Location {
	l, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return l
}

// fakeCatalog answers every reservation with the same price per piece unless a
// test sets fn.
type fakeCatalog struct {
	mu    sync.Mutex
	price int64
	fn    func(orderID string, items []events.Item) (Reservation, error)
	calls int
}

func (f *fakeCatalog) Reserve(_ context.Context, orderID string, items []events.Item) (Reservation, error) {
	f.mu.Lock()
	f.calls++
	fn, price := f.fn, f.price
	f.mu.Unlock()
	if fn != nil {
		return fn(orderID, items)
	}
	res := Reservation{ExpiresAt: time.Now().Add(15 * time.Minute)}
	for i, it := range items {
		res.Items = append(res.Items, ReservedItem{ItemID: it.ItemID, Name: "item " + string(rune('A'+i)), Price: price, Qty: it.Qty})
	}
	return res, nil
}

// fakePayments keeps what was asked and answers with the configured results.
type fakePayments struct {
	mu        sync.Mutex
	chargeFn  func(orderID string, amount int64) (string, error)
	voidFn    func(orderID string) (string, error)
	charged   []int64
	voidCalls int
}

func (f *fakePayments) Charge(_ context.Context, orderID string, amount int64) (string, error) {
	f.mu.Lock()
	f.charged = append(f.charged, amount)
	fn := f.chargeFn
	f.mu.Unlock()
	if fn != nil {
		return fn(orderID, amount)
	}
	return domain.PaymentSucceeded, nil
}

func (f *fakePayments) Void(_ context.Context, orderID string) (string, error) {
	f.mu.Lock()
	f.voidCalls++
	fn := f.voidFn
	f.mu.Unlock()
	if fn != nil {
		return fn(orderID)
	}
	return domain.PaymentVoided, nil
}

func (f *fakePayments) Confirm(context.Context, string) (string, error) {
	return domain.PaymentSucceeded, nil
}

func (f *fakePayments) Decline(context.Context, string) (string, error) {
	return domain.PaymentFailed, nil
}

func (f *fakePayments) set(charge func(string, int64) (string, error), void func(string) (string, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.chargeFn, f.voidFn = charge, void
}

func returns(status string) func(string, int64) (string, error) {
	return func(string, int64) (string, error) { return status, nil }
}

func voidReturns(status string) func(string) (string, error) {
	return func(string) (string, error) { return status, nil }
}

type env struct {
	svc      *Service
	pool     *pgxpool.Pool
	clock    *clock
	catalog  *fakeCatalog
	payments *fakePayments
}

func newEnv(t *testing.T) *env {
	t.Helper()
	pool := dbtest.New(t, os.DirFS("../.."), "migrations")
	e := &env{
		pool:     pool,
		clock:    &clock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, moscow)},
		catalog:  &fakeCatalog{price: 10000},
		payments: &fakePayments{},
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	e.svc = New(pool, e.catalog, e.payments, nil, log, Options{Location: moscow, Now: e.clock.Now})
	return e
}

type ids struct{ flower, flower2, wrap, ribbon, addon string }

func newIDs() ids {
	return ids{uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
}

// input is a valid order: 5 flowers (50.00 each piece in the fake catalog is
// 100.00: price 10000 kopecks), wrapping S, a ribbon, one addition, delivery tomorrow 10-13.
func input(user string) CreateInput {
	i := newIDs()
	return CreateInput{
		UserID:         user,
		IdempotencyKey: uuid.NewString(),
		Flowers:        []Line{{ItemID: i.flower, Qty: 5}},
		Wrapping:       &Wrapping{ItemID: i.wrap, Size: WrapS},
		RibbonID:       i.ribbon,
		Addons:         []Line{{ItemID: i.addon, Qty: 1}},
		CardText:       "С днём рождения!",
		Fulfillment:    domain.FulfillmentDelivery,
		AddressText:    "Санкт-Петербург, Невский пр., 12, кв. 4",
		RecipientName:  "Мария",
		RecipientPhone: "+7 921 000-00-00",
		DeliveryDate:   "2026-12-11",
		Slot:           "10-13",
	}
}

type outboxRow struct {
	Type    string
	Payload json.RawMessage
}

func (e *env) outbox(t *testing.T) []outboxRow {
	t.Helper()
	rows, err := e.pool.Query(context.Background(), `SELECT event_type, envelope->'payload' FROM outbox_events ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []outboxRow
	for rows.Next() {
		var r outboxRow
		if err := rows.Scan(&r.Type, &r.Payload); err != nil {
			t.Fatal(err)
		}
		out = append(out, r)
	}
	return out
}

// eventsOf lists the outbox rows of one type.
func (e *env) eventsOf(t *testing.T, typ string) []outboxRow {
	t.Helper()
	var out []outboxRow
	for _, r := range e.outbox(t) {
		if r.Type == typ {
			out = append(out, r)
		}
	}
	return out
}

func (e *env) count(t *testing.T, table string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func eventFrom(t *testing.T, typ string, payload any) events.Envelope {
	t.Helper()
	env, err := events.NewEnvelope(context.Background(), typ, payload)
	if err != nil {
		t.Fatal(err)
	}
	return env
}
