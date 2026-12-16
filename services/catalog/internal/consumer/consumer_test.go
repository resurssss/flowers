package consumer_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"bloomy.local/pkg/events"

	"bloomy.local/services/catalog/internal/consumer"
)

type fakeSvc struct {
	dropped []string
	err     error
	hub     *fakeHub
	orderOK bool // the cache was dropped before the push
}

func (f *fakeSvc) InvalidateItem(_ context.Context, id string) error {
	f.dropped = append(f.dropped, id)
	return f.err
}

type fakeHub struct {
	svc               *fakeSvc
	group, event, raw string
	n                 int
}

func (h *fakeHub) Send(group, event string, data []byte) {
	h.n++
	h.group, h.event, h.raw = group, event, string(data)
	h.svc.orderOK = len(h.svc.dropped) == 1
}

func TestChangesToSSE(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	env, _ := events.NewEnvelope(ctx, events.CatalogItemChanged, events.CatalogItemChangedPayload{ItemID: "item-1", Version: 7})

	svc := &fakeSvc{}
	hub := &fakeHub{svc: svc}
	h := consumer.ChangesToSSE(log, svc, hub, "shop")
	if err := h(ctx, env); err != nil {
		t.Fatal(err)
	}
	if hub.n != 1 || hub.group != "shop" || hub.event != "item" || hub.raw != string(env.Payload) {
		t.Fatalf("push: %+v", hub)
	}
	if !svc.orderOK {
		t.Fatal("the cache must be dropped before the push")
	}

	// Redis down: the page must still be told, it reads the database.
	svc, hub = &fakeSvc{err: errors.New("redis down")}, nil
	hub = &fakeHub{svc: svc}
	if err := consumer.ChangesToSSE(log, svc, hub, "shop")(ctx, env); err != nil || hub.n != 1 {
		t.Fatalf("redis down: %v, pushed %d", err, hub.n)
	}

	// A broken payload is dropped, not retried forever.
	bad := events.Envelope{EventType: events.CatalogItemChanged, Payload: []byte(`{`)}
	svc = &fakeSvc{}
	hub = &fakeHub{svc: svc}
	if err := consumer.ChangesToSSE(log, svc, hub, "shop")(ctx, bad); err != nil || hub.n != 0 {
		t.Fatalf("bad payload: %v, pushed %d", err, hub.n)
	}
}
