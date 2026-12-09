package api

import (
	"time"

	"bloomy.local/services/order/internal/app"
	"bloomy.local/services/order/internal/store"
)

// ItemRef is an item without a quantity.
type ItemRef struct {
	ItemID string `json:"item_id" example:"6f1d2f0a-0a5e-4f0e-9d0f-1d3a8b8a7c11"`
}

// Line is an item and how many of it.
type Line struct {
	ItemID string `json:"item_id" example:"6f1d2f0a-0a5e-4f0e-9d0f-1d3a8b8a7c11"`
	Qty    int    `json:"qty" example:"5"`
}

// WrappingRef is the chosen wrapping with its size.
type WrappingRef struct {
	ItemID string `json:"item_id" example:"2c4b0b6e-61a5-4d1f-b0a5-6a4a7a1b9c22"`
	Size   string `json:"size" enums:"S,M,L" example:"S"` // S: 1-15 flowers, M: 16-50, L: 51 and more
}

// CreateOrderRequest is the body of POST /orders.
type CreateOrderRequest struct {
	Flowers        []Line       `json:"flowers"`            // at least one, no more than 121 flowers in total
	Wrapping       *WrappingRef `json:"wrapping,omitempty"` // its size must fit the number of flowers
	Ribbon         *ItemRef     `json:"ribbon,omitempty"`
	Addons         []Line       `json:"addons,omitempty"`
	CardText       string       `json:"card_text"` // up to 200 characters
	Fulfillment    string       `json:"fulfillment" enums:"delivery,pickup"`
	AddressText    string       `json:"address_text"` // required for delivery
	RecipientName  string       `json:"recipient_name"`
	RecipientPhone string       `json:"recipient_phone" example:"+7 921 000-00-00"`
	DeliveryDate   string       `json:"delivery_date" example:"2026-12-12"` // today to +7 days, store time zone
	Slot           string       `json:"slot" enums:"10-13,13-16,16-19,19-22"`
	PromoCode      string       `json:"promo_code,omitempty" example:"LOVE10"`
}

func (r CreateOrderRequest) input(userID, key string) app.CreateInput {
	in := app.CreateInput{
		UserID: userID, IdempotencyKey: key, CardText: r.CardText, Fulfillment: r.Fulfillment,
		AddressText: r.AddressText, RecipientName: r.RecipientName, RecipientPhone: r.RecipientPhone,
		DeliveryDate: r.DeliveryDate, Slot: r.Slot, PromoCode: r.PromoCode,
	}
	for _, l := range r.Flowers {
		in.Flowers = append(in.Flowers, app.Line{ItemID: l.ItemID, Qty: l.Qty})
	}
	for _, l := range r.Addons {
		in.Addons = append(in.Addons, app.Line{ItemID: l.ItemID, Qty: l.Qty})
	}
	if r.Wrapping != nil {
		in.Wrapping = &app.Wrapping{ItemID: r.Wrapping.ItemID, Size: r.Wrapping.Size}
	}
	if r.Ribbon != nil {
		in.RibbonID = r.Ribbon.ItemID
	}
	return in
}

// ItemBody is a position of an order: a snapshot, later changes in the catalog do not touch it.
type ItemBody struct {
	ItemID string `json:"item_id"`
	Type   string `json:"type" enums:"flower,wrapping,ribbon,addon"`
	Name   string `json:"name"`
	Price  int64  `json:"price"` // kopecks per piece
	Qty    int    `json:"qty"`
}

// HistoryBody is a status change.
type HistoryBody struct {
	From  string    `json:"from"` // empty for the first one
	To    string    `json:"to"`
	Actor string    `json:"actor" enums:"buyer,florist,system"`
	At    time.Time `json:"at"`
}

// OrderBody is an order. All amounts are in kopecks.
type OrderBody struct {
	ID             string        `json:"id"`
	Status         string        `json:"status" enums:"reserving,awaiting_payment,payment_timeout,paid,assembling,assembled,handed_over,delivered,picked_up,cancelled"`
	RefundStatus   string        `json:"refund_status" enums:"none,pending,refunded"`
	Fulfillment    string        `json:"fulfillment" enums:"delivery,pickup"`
	Items          []ItemBody    `json:"items"`
	ItemsTotal     int64         `json:"items_total"`
	Discount       int64         `json:"discount"`
	DeliveryPrice  int64         `json:"delivery_price"`
	Total          int64         `json:"total"`
	PromoCode      string        `json:"promo_code"`
	AddressText    string        `json:"address_text"`
	RecipientName  string        `json:"recipient_name"`
	RecipientPhone string        `json:"recipient_phone"`
	DeliveryDate   string        `json:"delivery_date" example:"2026-12-12"`
	Slot           string        `json:"slot"`
	CardText       string        `json:"card_text"`
	CancelReason   string        `json:"cancel_reason"`
	Version        int64         `json:"version"`
	CreatedAt      time.Time     `json:"created_at"`
	UpdatedAt      time.Time     `json:"updated_at"`
	History        []HistoryBody `json:"history,omitempty"` // only in GET /orders/{id}
}

func orderBody(o store.Order) OrderBody {
	b := OrderBody{
		ID: o.ID, Status: o.Status, RefundStatus: o.RefundStatus, Fulfillment: o.Fulfillment,
		Items: make([]ItemBody, 0, len(o.Items)), ItemsTotal: o.ItemsTotal, Discount: o.Discount,
		DeliveryPrice: o.DeliveryPrice, Total: o.Total, PromoCode: o.PromoCode, AddressText: o.AddressText,
		RecipientName: o.RecipientName, RecipientPhone: o.RecipientPhone,
		DeliveryDate: o.DeliveryDate.Format(time.DateOnly), Slot: o.Slot, CardText: o.CardText,
		CancelReason: o.CancelReason, Version: o.Version, CreatedAt: o.CreatedAt, UpdatedAt: o.UpdatedAt,
	}
	for _, it := range o.Items {
		b.Items = append(b.Items, ItemBody{ItemID: it.ItemID, Type: it.Type, Name: it.Name, Price: it.Price, Qty: it.Qty})
	}
	return b
}

func detailBody(d app.Detail) OrderBody {
	b := orderBody(d.Order)
	for _, h := range d.History {
		b.History = append(b.History, HistoryBody{From: h.From, To: h.To, Actor: h.Actor, At: h.At})
	}
	return b
}

// PromoCheckRequest is the body of POST /orders/promo/check.
type PromoCheckRequest struct {
	Code string `json:"code" example:"LOVE10"`
}

// PromoCheckBody is the discount of a promo code.
type PromoCheckBody struct {
	Percent int `json:"percent" example:"10"` // of the price of the flowers and additions, delivery is not discounted
}

// SlotBody is a delivery slot of a day.
type SlotBody struct {
	Slot      string `json:"slot" example:"10-13"`
	Available bool   `json:"available"` // false: it starts in less than two hours or the day is out of the range
}
