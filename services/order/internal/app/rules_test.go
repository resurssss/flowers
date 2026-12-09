package app

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"bloomy.local/pkg/domain"
)

var now = time.Date(2026, 12, 10, 9, 0, 0, 0, moscow)

func code(err error) string {
	if v, ok := err.(*ValidationError); ok {
		return v.Code
	}
	if err == nil {
		return ""
	}
	return "NOT A VALIDATION ERROR: " + err.Error()
}

func TestValidate(t *testing.T) {
	flowers := func(n int) func(*CreateInput) {
		return func(in *CreateInput) { in.Flowers = []Line{{ItemID: uuid.NewString(), Qty: n}} }
	}
	wrap := func(n int, size string) func(*CreateInput) {
		return func(in *CreateInput) {
			flowers(n)(in)
			in.Wrapping = &Wrapping{ItemID: uuid.NewString(), Size: size}
		}
	}
	cases := []struct {
		name string
		mod  func(*CreateInput)
		want string // validation code, empty: valid
	}{
		{"valid", nil, ""},
		{"121 flowers is the limit", wrap(121, WrapL), ""},
		{"122 flowers", flowers(122), "too_many_flowers"},
		{"121 in two lines is fine", func(in *CreateInput) {
			in.Wrapping = &Wrapping{ItemID: uuid.NewString(), Size: WrapL}
			in.Flowers = []Line{{uuid.NewString(), 100}, {uuid.NewString(), 21}}
		}, ""},
		{"122 in two lines", func(in *CreateInput) {
			in.Flowers = []Line{{uuid.NewString(), 100}, {uuid.NewString(), 22}}
		}, "too_many_flowers"},
		{"no flowers", func(in *CreateInput) { in.Flowers = nil }, "no_flowers"},
		{"zero quantity", flowers(0), "bad_qty"},
		{"S fits 1", wrap(1, WrapS), ""},
		{"S fits 15", wrap(15, WrapS), ""},
		{"S does not fit 16", wrap(16, WrapS), "wrap_size_mismatch"},
		{"M fits 16", wrap(16, WrapM), ""},
		{"M fits 50", wrap(50, WrapM), ""},
		{"M does not fit 51", wrap(51, WrapM), "wrap_size_mismatch"},
		{"M does not fit 15", wrap(15, WrapM), "wrap_size_mismatch"},
		{"L fits 51", wrap(51, WrapL), ""},
		{"L does not fit 50", wrap(50, WrapL), "wrap_size_mismatch"},
		{"unknown size", wrap(5, "XL"), "bad_wrap_size"},
		{"no wrapping is allowed", func(in *CreateInput) { in.Wrapping = nil }, ""},
		{"card of 200 characters", func(in *CreateInput) { in.CardText = strings.Repeat("я", 200) }, ""},
		{"card of 201 characters", func(in *CreateInput) { in.CardText = strings.Repeat("я", 201) }, "card_too_long"},
		{"item is not a uuid", func(in *CreateInput) { in.RibbonID = "ribbon" }, "bad_item"},
		{"item twice", func(in *CreateInput) { in.Addons = []Line{{in.Flowers[0].ItemID, 1}} }, "duplicate_item"},
		{"addition quantity", func(in *CreateInput) { in.Addons = []Line{{uuid.NewString(), MaxAddonQty + 1}} }, "bad_qty"},
		{"unknown fulfillment", func(in *CreateInput) { in.Fulfillment = "courier" }, "bad_fulfillment"},
		{"delivery needs an address", func(in *CreateInput) { in.AddressText = "  " }, "bad_address"},
		{"pickup needs no address", func(in *CreateInput) { in.Fulfillment, in.AddressText = domain.FulfillmentPickup, "" }, ""},
		{"no recipient", func(in *CreateInput) { in.RecipientName = "" }, "bad_recipient"},
		{"short phone", func(in *CreateInput) { in.RecipientPhone = "12345" }, "bad_phone"},
		{"phone without punctuation", func(in *CreateInput) { in.RecipientPhone = "89210000000" }, ""},
		{"bad date", func(in *CreateInput) { in.DeliveryDate = "11.12.2026" }, "bad_date"},
		{"unknown slot", func(in *CreateInput) { in.Slot = "9-12" }, "bad_slot"},
		{"slot in an hour", func(in *CreateInput) { in.DeliveryDate, in.Slot = "2026-12-10", "10-13" }, "slot_too_soon"},
		{"past day", func(in *CreateInput) { in.DeliveryDate = "2026-12-09" }, "slot_too_soon"},
		{"seven days ahead", func(in *CreateInput) { in.DeliveryDate, in.Slot = "2026-12-17", "19-22" }, ""},
		{"eight days ahead", func(in *CreateInput) { in.DeliveryDate = "2026-12-18" }, "date_too_far"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := input(uuid.NewString())
			if c.mod != nil {
				c.mod(&in)
			}
			_, err := in.validate(now, moscow)
			if got := code(err); got != c.want {
				t.Fatalf("got %q, want %q (%v)", got, c.want, err)
			}
		})
	}
}

func TestSlotLeadTime(t *testing.T) {
	in := input(uuid.NewString())
	in.DeliveryDate = "2026-12-10"
	for slot, want := range map[string]string{
		"10-13": "slot_too_soon", // starts at 10:00, now 09:00: less than 2 hours
		"13-16": "",
		"16-19": "",
		"19-22": "",
	} {
		in.Slot = slot
		_, err := in.validate(now, moscow)
		if got := code(err); got != want {
			t.Errorf("slot %s at 09:00: got %q, want %q", slot, got, want)
		}
	}
	// exactly two hours: allowed
	in.Slot = "13-16"
	if _, err := in.validate(time.Date(2026, 12, 10, 11, 0, 0, 0, moscow), moscow); err != nil {
		t.Errorf("a slot that starts in exactly 2 hours must be allowed: %v", err)
	}
	if _, err := in.validate(time.Date(2026, 12, 10, 11, 0, 1, 0, moscow), moscow); code(err) != "slot_too_soon" {
		t.Errorf("a second later it is too soon: %v", err)
	}
}

func TestValidateUsesTheStoreTimeZone(t *testing.T) {
	// 23:30 UTC on the 9th is 02:30 on the 10th in Moscow: tomorrow in the store is the 11th.
	late := time.Date(2026, 12, 9, 23, 30, 0, 0, time.UTC)
	in := input(uuid.NewString())
	in.DeliveryDate, in.Slot = "2026-12-17", "10-13"
	if _, err := in.validate(late, moscow); err != nil {
		t.Fatalf("the 17th is 7 days ahead of the 10th in Moscow: %v", err)
	}
}

func TestSlots(t *testing.T) {
	list, err := Slots("2026-12-10", now, moscow)
	if err != nil || len(list) != 4 {
		t.Fatal(list, err)
	}
	got := map[string]bool{}
	for _, s := range list {
		got[s.Slot] = s.Available
	}
	if got["10-13"] || !got["13-16"] || !got["16-19"] || !got["19-22"] {
		t.Fatalf("slots at 09:00: %v", got)
	}
	if _, err := Slots("tomorrow", now, moscow); code(err) != "bad_date" {
		t.Fatal(err)
	}
	far, _ := Slots("2026-12-18", now, moscow)
	for _, s := range far {
		if s.Available {
			t.Fatal("8 days ahead is out of the range")
		}
	}
}

func TestWrapSizeFor(t *testing.T) {
	for n, want := range map[int]string{1: WrapS, 15: WrapS, 16: WrapM, 50: WrapM, 51: WrapL, 121: WrapL} {
		if got := WrapSizeFor(n); got != want {
			t.Errorf("%d flowers: %s, want %s", n, got, want)
		}
	}
}

func TestDiscountFor(t *testing.T) {
	for _, c := range []struct {
		total   int64
		percent int
		want    int64
	}{{80000, 10, 8000}, {99, 10, 9}, {5, 10, 0}, {100, 100, 100}, {12345, 0, 0}} {
		if got := DiscountFor(c.total, c.percent); got != c.want {
			t.Errorf("%d at %d%%: %d, want %d", c.total, c.percent, got, c.want)
		}
	}
}
