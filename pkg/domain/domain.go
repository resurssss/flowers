// Package domain holds the names every service must agree on: roles, statuses
// and delivery types. The values are the "statuses in code" from section 3.13
// of the Miro board (section 6).
package domain

// Keycloak realm roles (claim realm_access.roles).
const (
	RoleBuyer   = "buyer"
	RoleFlorist = "florist"
	RoleCourier = "courier"
	RoleAdmin   = "admin"
)

// Order statuses. Owner: Order service.
const (
	OrderCreated       = "created"        // Оформлен
	OrderPaid          = "paid"           // Оплачен
	OrderAssembling    = "assembling"     // Собирается
	OrderAssembled     = "assembled"      // Собран
	OrderInTransit     = "in_transit"     // В пути
	OrderDelivered     = "delivered"      // Доставлен
	OrderIssued        = "issued"         // Выдан (самовывоз)
	OrderCancelling    = "cancelling"     // Отменяется
	OrderCancelled     = "cancelled"      // Отменён
	OrderPaymentFailed = "payment_failed" // Не оплачен
	OrderRejected      = "rejected"       // Отклонён
)

// Refund statuses of an order.
const (
	RefundNone     = "none"
	RefundPending  = "pending"
	RefundRefunded = "refunded"
)

// Delivery statuses. Owner: Delivery service.
const (
	DeliveryReserved  = "reserved"
	DeliveryWaiting   = "waiting"
	DeliveryReady     = "ready"
	DeliveryInTransit = "in_transit"
	DeliveryDelivered = "delivered"
	DeliveryCancelled = "cancelled"
	DeliveryExpired   = "expired"
)

// Flower reservation statuses. Owner: Catalog service.
const (
	ReservationHeld      = "held"
	ReservationConfirmed = "confirmed"
	ReservationReleased  = "released"
	ReservationExpired   = "expired"
	ReservationClosed    = "closed"
)

// Payment statuses. Owner: Payment service.
const (
	PaymentPending   = "pending"
	PaymentSucceeded = "succeeded"
	PaymentFailed    = "failed"
	PaymentVoided    = "voided"
	PaymentRefunded  = "refunded"
)

// Delivery types (order.delivery_type) and slot types (slot.type).
const (
	TypeCourier = "courier"
	TypePickup  = "pickup"
)
