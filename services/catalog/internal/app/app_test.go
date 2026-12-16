package app_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"

	"bloomy.local/services/catalog/internal/app"
	"bloomy.local/services/catalog/internal/app/apptest"
)

const roseID = "0b0e0000-0000-4000-8000-000000000101"

type env struct {
	svc    *app.Service
	store  *apptest.Store
	cache  *apptest.Cache
	photos *apptest.Photos
}

func setup(t *testing.T) env {
	t.Helper()
	store := apptest.NewStore(
		app.Item{ID: roseID, Type: "flower", Name: "Роза", Price: 25000, Stock: 300, Attributes: json.RawMessage(`{}`), IsActive: true, Version: 1},
		app.Item{ID: "0b0e0000-0000-4000-8000-000000000201", Type: "wrapping", Name: "Крафт", Attributes: json.RawMessage(`{}`), IsActive: true, Version: 1},
	)
	cache := &apptest.Cache{}
	photos := &apptest.Photos{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return env{svc: app.New(store, cache, photos, log), store: store, cache: cache, photos: photos}
}

func kind(err error) app.Kind {
	if e, ok := app.AsError(err); ok {
		return e.Kind
	}
	return 0
}

func TestShopWindowIsCachedAndDroppedOnChange(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	list, err := e.svc.Items(ctx, "flower")
	if err != nil || len(list) != 1 || list[0].Name != "Роза" {
		t.Fatalf("first read: %+v %v", list, err)
	}
	if _, err := e.svc.Items(ctx, "flower"); err != nil {
		t.Fatal(err)
	}
	if e.store.Queries != 1 {
		t.Fatalf("second read must come from the cache, database queries: %d", e.store.Queries)
	}
	if !e.cache.Has("catalog:v1:items:flower") {
		t.Fatal("cache key catalog:v1:items:flower is missing")
	}

	if _, err := e.svc.SetStock(ctx, roseID, 120); err != nil {
		t.Fatal(err)
	}
	if len(e.store.Events) != 1 {
		t.Fatalf("a change must add catalog.item_changed, got %v", e.store.Events)
	}
	// The change drops the cache at once: the florist reads the new stock right after saving.
	list, _ = e.svc.Items(ctx, "flower")
	if list[0].Stock != 120 {
		t.Fatalf("the new stock must be visible right after the change, got %d", list[0].Stock)
	}
	// The event drops it again (other copies, a failed first attempt): harmless.
	if err := e.svc.InvalidateItem(ctx, roseID); err != nil {
		t.Fatal(err)
	}
	list, _ = e.svc.Items(ctx, "flower")
	if list[0].Stock != 120 {
		t.Fatalf("after the event the stock stays 120, got %d", list[0].Stock)
	}
}

func TestOneDatabaseQueryForManyMisses(t *testing.T) {
	e := setup(t)
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := e.svc.Items(context.Background(), ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if e.store.Queries > 2 {
		t.Fatalf("thundering herd: %d database queries for one key", e.store.Queries)
	}
}

func TestRedisDownStillServesTheShopWindow(t *testing.T) {
	e := setup(t)
	e.cache.Down = true
	list, err := e.svc.Items(context.Background(), "")
	if err != nil || len(list) != 2 {
		t.Fatalf("without Redis: %+v %v", list, err)
	}
}

func TestAdminAssortment(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	bad := []app.ItemInput{
		{Type: "cake", Name: "Торт", Price: 1},
		{Type: "flower", Name: " ", Price: 1},
		{Type: "flower", Name: "Роза", Price: -1},
		{Type: "flower", Name: "Роза", Price: 1, Attributes: json.RawMessage(`[1,2]`)},
	}
	for i, in := range bad {
		if _, err := e.svc.CreateItem(ctx, in); kind(err) != app.KindInvalid {
			t.Errorf("case %d: want invalid, got %v", i, err)
		}
	}

	it, err := e.svc.CreateItem(ctx, app.ItemInput{Type: "addon", Name: " Мишка ", Price: 99000})
	if err != nil || it.Name != "Мишка" || it.Stock != 0 || !it.IsActive || string(it.Attributes) != "{}" {
		t.Fatalf("create: %+v %v", it, err)
	}
	it, err = e.svc.UpdateItem(ctx, it.ID, app.ItemInput{Type: "addon", Name: "Мишка", Price: 89000, Attributes: json.RawMessage(`{"code":"bear"}`)})
	if err != nil || it.Price != 89000 || it.Version != 2 {
		t.Fatalf("update: %+v %v", it, err)
	}

	if _, err := e.svc.SetActive(ctx, it.ID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.Item(ctx, it.ID); kind(err) != app.KindNotFound {
		t.Fatalf("an item off sale is 404 on the shop window: %v", err)
	}
	all, _ := e.svc.AdminItems(ctx, "addon")
	if len(all) != 1 || all[0].IsActive {
		t.Fatalf("admin sees items off sale: %+v", all)
	}
	if _, err := e.svc.SetActive(ctx, it.ID, true); err != nil {
		t.Fatal(err)
	}
	if _, err := e.svc.UpdateItem(ctx, "0b0e0000-0000-4000-8000-0000000009ff", app.ItemInput{Type: "addon", Name: "x"}); kind(err) != app.KindNotFound {
		t.Fatalf("missing item: %v", err)
	}
	if _, err := e.svc.SetActive(ctx, "not-a-uuid", false); kind(err) != app.KindNotFound {
		t.Fatalf("bad id: %v", err)
	}
}

func TestStock(t *testing.T) {
	e := setup(t)
	if _, err := e.svc.SetStock(context.Background(), roseID, -1); kind(err) != app.KindInvalid {
		t.Fatalf("negative stock: %v", err)
	}
	it, err := e.svc.SetStock(context.Background(), roseID, 0)
	if err != nil || it.Stock != 0 {
		t.Fatalf("zero stock: %+v %v", it, err)
	}
}

func TestPhotoUpload(t *testing.T) {
	e := setup(t)
	ctx := context.Background()

	for _, in := range []app.PhotoUploadInput{
		{ContentType: "image/png", Size: 1000},
		{ContentType: "image/webp", Size: 2 << 20},
		{ContentType: "image/webp", Size: 0},
	} {
		if _, err := e.svc.StartPhotoUpload(ctx, roseID, in); kind(err) != app.KindInvalid {
			t.Errorf("%+v: want invalid, got %v", in, err)
		}
	}
	up, err := e.svc.StartPhotoUpload(ctx, roseID, app.PhotoUploadInput{ContentType: "image/webp", Size: 1000})
	if err != nil || !strings.HasPrefix(up.Key, "items/"+roseID+"/") || !strings.HasPrefix(up.UploadURL, "/media/") {
		t.Fatalf("upload: %+v %v", up, err)
	}

	if _, err := e.svc.PhotoUploaded(ctx, roseID, up.Key); kind(err) != app.KindInvalid {
		t.Fatalf("nothing uploaded yet: %v", err)
	}
	if _, err := e.svc.PhotoUploaded(ctx, roseID, "items/other/x/photo.webp"); kind(err) != app.KindInvalid {
		t.Fatalf("foreign key: %v", err)
	}

	e.photos.Put(up.Key, []byte("\x89PNG not a webp"))
	if _, err := e.svc.PhotoUploaded(ctx, roseID, up.Key); kind(err) != app.KindInvalid {
		t.Fatalf("png: %v", err)
	}
	if e.photos.Exists(up.Key) {
		t.Fatal("a rejected file must be deleted")
	}

	e.photos.Put(up.Key, apptest.WebP(2500, 100))
	if _, err := e.svc.PhotoUploaded(ctx, roseID, up.Key); kind(err) != app.KindInvalid {
		t.Fatalf("too wide: %v", err)
	}

	e.photos.Put(up.Key, apptest.WebP(800, 800))
	it, err := e.svc.PhotoUploaded(ctx, roseID, up.Key)
	if err != nil || it.PhotoURL != "/media/bloomy-media/"+up.Key {
		t.Fatalf("good photo: %+v %v", it, err)
	}
	if len(e.store.Events) != 1 {
		t.Fatalf("photo change must send catalog.item_changed: %v", e.store.Events)
	}
}

// The admin picks the photo in the same form as the name and the price: the file
// is uploaded first, then the item is saved with its key in one request.
func TestCreateItemWithPhoto(t *testing.T) {
	e := setup(t)
	ctx := context.Background()
	in := app.ItemInput{Type: "flower", Name: "Пион", Price: 30000}

	if _, err := e.svc.StartNewPhotoUpload(ctx, app.PhotoUploadInput{ContentType: "image/png", Size: 10}); kind(err) != app.KindInvalid {
		t.Fatalf("png: %v", err)
	}
	up, err := e.svc.StartNewPhotoUpload(ctx, app.PhotoUploadInput{ContentType: "image/webp", Size: 1000})
	if err != nil || !strings.HasPrefix(up.Key, "items/new/") || !strings.HasPrefix(up.UploadURL, "/media/") {
		t.Fatalf("upload: %+v %v", up, err)
	}

	// Nothing uploaded, a foreign key and a bad file: no item is created.
	in.PhotoKey = up.Key
	if _, err := e.svc.CreateItem(ctx, in); kind(err) != app.KindInvalid {
		t.Fatalf("nothing uploaded: %v", err)
	}
	in.PhotoKey = "items/" + roseID + "/5f1c0000-0000-4000-8000-000000000001/photo.webp"
	if _, err := e.svc.CreateItem(ctx, in); kind(err) != app.KindInvalid {
		t.Fatalf("key of another item: %v", err)
	}
	in.PhotoKey = up.Key
	e.photos.Put(up.Key, []byte("not a webp"))
	if _, err := e.svc.CreateItem(ctx, in); kind(err) != app.KindInvalid {
		t.Fatalf("not a webp: %v", err)
	}
	if e.photos.Exists(up.Key) {
		t.Fatal("a rejected file must be deleted")
	}
	if len(e.store.Events) != 0 {
		t.Fatalf("a rejected photo must not create the item: %v", e.store.Events)
	}

	e.photos.Put(up.Key, apptest.WebP(800, 800))
	it, err := e.svc.CreateItem(ctx, in)
	if err != nil || it.PhotoURL != "/media/bloomy-media/"+up.Key || it.Name != "Пион" || it.Price != 30000 {
		t.Fatalf("item with a photo: %+v %v", it, err)
	}
	if len(e.store.Events) != 1 {
		t.Fatalf("one change, one catalog.item_changed: %v", e.store.Events)
	}
	// the shop window shows it with the photo right away
	list, err := e.svc.Items(ctx, "flower")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, x := range list {
		found = found || (x.ID == it.ID && x.PhotoURL == it.PhotoURL)
	}
	if !found {
		t.Fatalf("shop window: %+v", list)
	}

	// Editing: a new photo comes with the form, without a file the old one stays.
	up2, _ := e.svc.StartPhotoUpload(ctx, it.ID, app.PhotoUploadInput{ContentType: "image/webp", Size: 1000})
	e.photos.Put(up2.Key, apptest.WebP(400, 400))
	upd := app.ItemInput{Type: "flower", Name: "Пион розовый", Price: 31000, PhotoKey: up2.Key}
	got, err := e.svc.UpdateItem(ctx, it.ID, upd)
	if err != nil || got.PhotoURL != "/media/bloomy-media/"+up2.Key || got.Name != "Пион розовый" {
		t.Fatalf("update with a photo: %+v %v", got, err)
	}
	upd.PhotoKey = ""
	got, err = e.svc.UpdateItem(ctx, it.ID, upd)
	if err != nil || got.PhotoURL != "/media/bloomy-media/"+up2.Key {
		t.Fatalf("update without a photo must keep it: %+v %v", got, err)
	}
}
