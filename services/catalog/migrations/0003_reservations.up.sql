-- Reservations of an order (board, section 6; scenarios 4, 5, 7).
-- Available = items.stock minus active, unexpired reservations. A reservation
-- lives 15 minutes; order.paid confirms it and writes the stock off,
-- order.cancelled releases it (and returns the stock if it was written off).

CREATE TABLE reservations (
    order_id   uuid        PRIMARY KEY,
    status     text        NOT NULL CHECK (status IN ('active', 'confirmed', 'released', 'expired')),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX reservations_active ON reservations (expires_at) WHERE status = 'active';

-- name and price are a snapshot at the moment of reservation: Order keeps them.
CREATE TABLE reservation_items (
    order_id uuid   NOT NULL REFERENCES reservations (order_id) ON DELETE CASCADE,
    item_id  uuid   NOT NULL REFERENCES items (id),
    qty      int    NOT NULL CHECK (qty > 0),
    price    bigint NOT NULL,
    name     text   NOT NULL,
    PRIMARY KEY (order_id, item_id)
);
CREATE INDEX reservation_items_item ON reservation_items (item_id);
