-- Payment: tables of payment_db (board, section 6).
-- outbox_events and inbox_events are created by pkg/outbox and pkg/inbox.

-- One payment per order (order_id is the idempotency key). Amounts in kopecks.
-- A void of an order that never reached us is stored as a "voided" row, so a
-- late POST /payments for it cannot take money.
CREATE TABLE payments (
    order_id     uuid        PRIMARY KEY,
    amount       bigint      NOT NULL CHECK (amount >= 0),
    status       text        NOT NULL CHECK (status IN ('pending', 'succeeded', 'failed', 'voided', 'refunded')),
    provider_ref text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX payments_pending_idx ON payments (created_at) WHERE status = 'pending';

-- Demo flags, switched by the admin.
CREATE TABLE payment_flags (
    name    text    PRIMARY KEY CHECK (name IN ('payment_fail', 'payment_slow')),
    enabled boolean NOT NULL DEFAULT false
);

INSERT INTO payment_flags (name) VALUES ('payment_fail'), ('payment_slow');
