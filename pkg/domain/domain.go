// Package domain holds the names every service must agree on: roles, statuses
// and fulfillment types. The values are the codes from sections 1, 5b and 6 of
// the Miro board; the buyer sees Russian names, the API and the databases use
// these English codes.
package domain

// User roles (claim "role" of the JWT issued by Account).
const (
	RoleBuyer   = "buyer"
	RoleFlorist = "florist"
	RoleAdmin   = "admin"
)

// User statuses. Owner: Account.
const (
	UserPending = "pending" // registered, the email code is not confirmed yet
	UserActive  = "active"
)

// Order statuses (state machine, section 5b). Owner: Order service.
// reserving, awaiting_payment and payment_timeout are set by the saga; paid ...
// handed_over are moved by the florist; delivered, picked_up and cancelled are final.
const (
	OrderReserving       = "reserving"        // Резервируем
	OrderAwaitingPayment = "awaiting_payment" // Ожидает оплаты
	OrderPaymentTimeout  = "payment_timeout"  // Проверяем платёж (pending дольше 5 минут)
	OrderPaid            = "paid"             // Принят
	OrderAssembling      = "assembling"       // Собирается
	OrderAssembled       = "assembled"        // Собран
	OrderHandedOver      = "handed_over"      // Передан в доставку
	OrderDelivered       = "delivered"        // Доставлен
	OrderPickedUp        = "picked_up"        // Выдан (самовывоз)
	OrderCancelled       = "cancelled"        // Отменён
)

// Refund statuses of an order (separate field refund_status): none, pending, refunded.
const (
	RefundNone     = "none"
	RefundPending  = "pending"
	RefundRefunded = "refunded"
)

// Who changed the status (order_status_history.actor).
const (
	ActorBuyer   = "buyer"
	ActorFlorist = "florist"
	ActorSystem  = "system"
)

// Fulfillment: how the buyer gets the order (orders.fulfillment).
const (
	FulfillmentDelivery = "delivery"
	FulfillmentPickup   = "pickup"
)

// Delivery slots (orders.slot).
var Slots = []string{"10-13", "13-16", "16-19", "19-22"}

// Catalog item types (items.type).
const (
	ItemFlower   = "flower"
	ItemWrapping = "wrapping"
	ItemRibbon   = "ribbon"
	ItemAddon    = "addon"
)

// Reservation statuses. Owner: Catalog. A reservation lives 15 minutes.
const (
	ReservationActive    = "active"
	ReservationConfirmed = "confirmed"
	ReservationReleased  = "released"
	ReservationExpired   = "expired"
)

// Payment statuses. Owner: Payment service.
const (
	PaymentPending   = "pending"
	PaymentSucceeded = "succeeded"
	PaymentFailed    = "failed"
	PaymentVoided    = "voided"
	PaymentRefunded  = "refunded"
)

// Demo flags of Payment (table payment_flags), switched by the admin.
const (
	FlagPaymentFail = "payment_fail" // the payment is declined
	FlagPaymentSlow = "payment_slow" // the payment hangs in pending
)
