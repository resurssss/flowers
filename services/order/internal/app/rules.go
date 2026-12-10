package app

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"bloomy.local/pkg/domain"
)

// Limits and prices (board, section 2: O1, O2, O3).
const (
	MaxFlowers    = 121
	MaxCardRunes  = 200
	MaxAddonQty   = 20
	DeliveryPrice = 30000 // kopecks, courier delivery; pickup is free
	MinLead       = 2 * time.Hour
	MaxDaysAhead  = 7
)

// Wrap sizes and how many flowers they fit.
const (
	WrapS = "S" // 1-15
	WrapM = "M" // 16-50
	WrapL = "L" // 51+
)

// WrapSizeFor is the size of wrapping that fits the number of flowers.
func WrapSizeFor(flowers int) string {
	switch {
	case flowers <= 15:
		return WrapS
	case flowers <= 50:
		return WrapM
	}
	return WrapL
}

// ValidationError is a 400: the request breaks a rule.
type ValidationError struct {
	Code    string
	Message string
}

func (e *ValidationError) Error() string { return e.Message }

func invalid(code, format string, args ...any) *ValidationError {
	return &ValidationError{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Line is an item and how many of it.
type Line struct {
	ItemID string
	Qty    int
}

// Wrapping is the chosen wrapping and its size.
type Wrapping struct {
	ItemID string
	Size   string
}

// CreateInput is the request to place an order.
type CreateInput struct {
	UserID         string
	IdempotencyKey string

	Flowers        []Line
	Wrapping       *Wrapping
	RibbonID       string
	Addons         []Line
	CardText       string
	Fulfillment    string
	AddressText    string
	RecipientName  string
	RecipientPhone string
	DeliveryDate   string // YYYY-MM-DD in the time zone of the store
	Slot           string
	PromoCode      string
}

// position is an item of the order with its role, which decides its type.
type position struct {
	ItemID string
	Type   string
	Qty    int
}

// request is a checked CreateInput.
type request struct {
	CreateInput
	Positions   []position
	FlowerCount int
	Date        time.Time // the delivery date, UTC midnight
	PromoCode   string    // normalised, empty when none
}

// validate checks everything that does not need the other services.
func (in CreateInput) validate(now time.Time, loc *time.Location) (*request, error) {
	r := &request{CreateInput: in}

	seen := map[string]bool{}
	add := func(id, typ string, qty int) error {
		if _, err := uuid.Parse(id); err != nil {
			return invalid("bad_item", "item_id %q is not a UUID", id)
		}
		if seen[id] {
			return invalid("duplicate_item", "item %s is listed twice", id)
		}
		seen[id] = true
		r.Positions = append(r.Positions, position{ItemID: id, Type: typ, Qty: qty})
		return nil
	}

	if len(in.Flowers) == 0 {
		return nil, invalid("no_flowers", "choose at least one flower")
	}
	for _, l := range in.Flowers {
		if l.Qty < 1 {
			return nil, invalid("bad_qty", "quantity of a flower must be at least 1")
		}
		r.FlowerCount += l.Qty
		if r.FlowerCount > MaxFlowers {
			return nil, invalid("too_many_flowers", "no more than %d flowers in a bouquet", MaxFlowers)
		}
		if err := add(l.ItemID, domain.ItemFlower, l.Qty); err != nil {
			return nil, err
		}
	}
	if w := in.Wrapping; w != nil {
		switch w.Size {
		case WrapS, WrapM, WrapL:
		default:
			return nil, invalid("bad_wrap_size", "wrapping size must be S, M or L")
		}
		if want := WrapSizeFor(r.FlowerCount); w.Size != want {
			return nil, invalid("wrap_size_mismatch", "%d flowers need wrapping of size %s, not %s", r.FlowerCount, want, w.Size)
		}
		if err := add(w.ItemID, domain.ItemWrapping, 1); err != nil {
			return nil, err
		}
	}
	if in.RibbonID != "" {
		if err := add(in.RibbonID, domain.ItemRibbon, 1); err != nil {
			return nil, err
		}
	}
	for _, l := range in.Addons {
		if l.Qty < 1 || l.Qty > MaxAddonQty {
			return nil, invalid("bad_qty", "quantity of an addition must be from 1 to %d", MaxAddonQty)
		}
		if err := add(l.ItemID, domain.ItemAddon, l.Qty); err != nil {
			return nil, err
		}
	}

	if utf8.RuneCountInString(in.CardText) > MaxCardRunes {
		return nil, invalid("card_too_long", "the card text is limited to %d characters", MaxCardRunes)
	}

	switch in.Fulfillment {
	case domain.FulfillmentDelivery:
		if a := strings.TrimSpace(in.AddressText); a == "" || utf8.RuneCountInString(a) > 300 {
			return nil, invalid("bad_address", "the delivery address is required, up to 300 characters")
		}
	case domain.FulfillmentPickup:
		r.AddressText = ""
	default:
		return nil, invalid("bad_fulfillment", "fulfillment must be delivery or pickup")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(in.RecipientName)); n < 1 || n > 100 {
		return nil, invalid("bad_recipient", "the recipient name is required, up to 100 characters")
	}
	if d := digits(in.RecipientPhone); d < 10 || d > 15 || utf8.RuneCountInString(in.RecipientPhone) > 32 {
		return nil, invalid("bad_phone", "the recipient phone must have 10 to 15 digits")
	}

	date, err := time.ParseInLocation(time.DateOnly, in.DeliveryDate, loc)
	if err != nil {
		return nil, invalid("bad_date", "delivery_date must look like 2026-12-31")
	}
	start, ok := slotStart(date, in.Slot)
	if !ok {
		return nil, invalid("bad_slot", "slot must be one of %s", strings.Join(domain.Slots, ", "))
	}
	if start.Before(now.Add(MinLead)) {
		return nil, invalid("slot_too_soon", "the slot must start at least %d hours from now", int(MinLead.Hours()))
	}
	if last := dayStart(now.In(loc)).AddDate(0, 0, MaxDaysAhead+1); !start.Before(last) {
		return nil, invalid("date_too_far", "orders are taken up to %d days ahead", MaxDaysAhead)
	}
	r.Date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, time.UTC)
	r.PromoCode = NormalizePromo(in.PromoCode)
	r.RecipientName = strings.TrimSpace(in.RecipientName)
	r.AddressText = strings.TrimSpace(r.AddressText)
	return r, nil
}

// NormalizePromo makes "love10 " equal to "LOVE10".
func NormalizePromo(code string) string { return strings.ToUpper(strings.TrimSpace(code)) }

func digits(s string) int {
	n := 0
	for _, c := range s {
		if c >= '0' && c <= '9' {
			n++
		}
	}
	return n
}

func dayStart(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

// slotStart is the moment the slot "10-13" of the given day begins.
func slotStart(day time.Time, slot string) (time.Time, bool) {
	var from, to int
	if _, err := fmt.Sscanf(slot, "%d-%d", &from, &to); err != nil {
		return time.Time{}, false
	}
	for _, s := range domain.Slots {
		if s == slot {
			return time.Date(day.Year(), day.Month(), day.Day(), from, 0, 0, 0, day.Location()), true
		}
	}
	return time.Time{}, false
}

// SlotInfo is a delivery slot of a day and whether it can still be chosen.
type SlotInfo struct {
	Slot      string
	Available bool
}

// Slots lists the slots of a day. A slot is available when it starts at least
// MinLead from now and the day is within MaxDaysAhead. Slots have no capacity
// (trade-off 14 of the board): the store controls how many deliveries it takes.
func Slots(date string, now time.Time, loc *time.Location) ([]SlotInfo, error) {
	day, err := time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return nil, invalid("bad_date", "date must look like 2026-12-31")
	}
	out := make([]SlotInfo, 0, len(domain.Slots))
	for _, s := range domain.Slots {
		start, _ := slotStart(day, s)
		ok := !start.Before(now.Add(MinLead)) && start.Before(dayStart(now.In(loc)).AddDate(0, 0, MaxDaysAhead+1))
		out = append(out, SlotInfo{Slot: s, Available: ok})
	}
	return out, nil
}

// DiscountFor is the discount in kopecks: the percent of the items total,
// rounded down.
func DiscountFor(itemsTotal int64, percent int) int64 { return itemsTotal * int64(percent) / 100 }
