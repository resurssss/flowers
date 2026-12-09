-- Catalog: items of the shop window (board, section 6 "Data model").
-- Reservations are added by a later migration together with their API.
-- If the old placeholder of this migration already ran on your machine, run
-- `make reset` (it deletes local data) so this version applies.

CREATE TABLE items (
    id          uuid        PRIMARY KEY,
    type        text        NOT NULL CHECK (type IN ('flower', 'wrapping', 'ribbon', 'addon')),
    name        text        NOT NULL,
    description text        NOT NULL DEFAULT '',
    price       bigint      NOT NULL CHECK (price >= 0),            -- kopecks
    stock       int         NOT NULL DEFAULT 0 CHECK (stock >= 0),  -- set by the florist
    attributes  jsonb       NOT NULL DEFAULT '{}',                  -- code, color, tags...
    photo_key   text        NOT NULL DEFAULT '',                    -- items/{id}/{upload_id}/photo.webp
    is_active   boolean     NOT NULL DEFAULT true,                  -- false: taken off sale, old orders keep a snapshot
    version     bigint      NOT NULL DEFAULT 1,                     -- grows on every change
    updated_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX items_type ON items (type, name);
