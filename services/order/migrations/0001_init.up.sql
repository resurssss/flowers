-- Order: tables of order_db (board, section 6).
-- outbox_events and inbox_events are created by pkg/outbox and pkg/inbox.
-- No foreign keys to other databases: item_id and user_id are plain values, the
-- composition and the prices are copied into order_items (a snapshot).

CREATE TABLE orders (
    id              uuid        PRIMARY KEY,
    user_id         uuid        NOT NULL,
    status          text        NOT NULL CHECK (status IN (
        'reserving', 'awaiting_payment', 'payment_timeout', 'paid', 'assembling',
        'assembled', 'handed_over', 'delivered', 'picked_up', 'cancelled')),
    refund_status   text        NOT NULL DEFAULT 'none' CHECK (refund_status IN ('none', 'pending', 'refunded')),
    fulfillment     text        NOT NULL CHECK (fulfillment IN ('delivery', 'pickup')),
    items_total     bigint      NOT NULL DEFAULT 0 CHECK (items_total >= 0),
    discount        bigint      NOT NULL DEFAULT 0 CHECK (discount >= 0),
    delivery_price  bigint      NOT NULL DEFAULT 0 CHECK (delivery_price >= 0),
    total           bigint      NOT NULL DEFAULT 0 CHECK (total >= 0),
    promo_code      text        NOT NULL DEFAULT '',
    address_text    text        NOT NULL DEFAULT '',
    recipient_name  text        NOT NULL,
    recipient_phone text        NOT NULL,
    delivery_date   date        NOT NULL,
    slot            text        NOT NULL CHECK (slot IN ('10-13', '13-16', '16-19', '19-22')),
    card_text       text        NOT NULL DEFAULT '' CHECK (char_length(card_text) <= 200),
    cancel_reason   text        NOT NULL DEFAULT '',
    version         bigint      NOT NULL DEFAULT 1,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now()
);

-- "My orders" and the florist's list (filter by status), newest first.
CREATE INDEX orders_user_idx   ON orders (user_id, created_at DESC);
CREATE INDEX orders_status_idx ON orders (status, created_at DESC);

CREATE TABLE order_items (
    order_id uuid   NOT NULL REFERENCES orders (id),
    item_id  uuid   NOT NULL,
    type     text   NOT NULL CHECK (type IN ('flower', 'wrapping', 'ribbon', 'addon')),
    name     text   NOT NULL,
    price    bigint NOT NULL CHECK (price >= 0),
    qty      int    NOT NULL CHECK (qty > 0),
    PRIMARY KEY (order_id, item_id)
);

CREATE TABLE order_status_history (
    id          bigserial   PRIMARY KEY,
    order_id    uuid        NOT NULL REFERENCES orders (id),
    from_status text,
    to_status   text        NOT NULL,
    actor       text        NOT NULL CHECK (actor IN ('buyer', 'florist', 'system')),
    at          timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX order_status_history_order_idx ON order_status_history (order_id, id);

-- Where the saga of an order stands. step: reserving, payment, payment_pending,
-- payment_timeout, done. The worker picks the rows whose deadline has passed.
CREATE TABLE saga_state (
    order_id   uuid        PRIMARY KEY REFERENCES orders (id),
    step       text        NOT NULL CHECK (step IN ('reserving', 'payment', 'payment_pending', 'payment_timeout', 'done')),
    attempts   int         NOT NULL DEFAULT 0,
    deadline   timestamptz NOT NULL,
    last_error text        NOT NULL DEFAULT ''
);

CREATE INDEX saga_state_due_idx ON saga_state (deadline) WHERE step <> 'done';

CREATE TABLE promo_codes (
    code        text        PRIMARY KEY,
    percent     int         NOT NULL CHECK (percent BETWEEN 1 AND 100),
    active      boolean     NOT NULL DEFAULT true,
    valid_until timestamptz -- null: no expiry
);

INSERT INTO promo_codes (code, percent) VALUES ('LOVE10', 10);

-- A repeated "Place order" with the same key returns the same order. The key is
-- unique per user, so users cannot see each other's orders by guessing keys.
CREATE TABLE idempotency_keys (
    user_id    uuid        NOT NULL,
    key        text        NOT NULL,
    order_id   uuid        NOT NULL REFERENCES orders (id),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, key)
);
