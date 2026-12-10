-- Account: tables of account_db (board, section 6 "Data model").
-- If the old placeholder of this migration already ran on your machine, run
-- `make reset` (it deletes local data) so this version applies.

CREATE TABLE users (
    id            uuid        PRIMARY KEY,
    name          text        NOT NULL,
    phone         text        UNIQUE,                 -- +7XXXXXXXXXX; staff may have none
    email         text        NOT NULL UNIQUE,        -- always lower case
    password_hash text        NOT NULL,               -- bcrypt
    role          text        NOT NULL CHECK (role IN ('buyer', 'florist', 'admin')),
    status        text        NOT NULL CHECK (status IN ('pending', 'active')),
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- 6-digit codes sent by email. Only the hash is stored; a code lives 10 minutes
-- and allows a few attempts. A new code of the same purpose replaces the old one.
CREATE TABLE email_codes (
    id         uuid        PRIMARY KEY,
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    purpose    text        NOT NULL CHECK (purpose IN ('register', 'reset', 'email_change')),
    code_hash  text        NOT NULL,                  -- sha256, hex
    new_email  text,                                  -- only for email_change
    attempts   int         NOT NULL DEFAULT 0,
    expires_at timestamptz NOT NULL,
    used_at    timestamptz
);
CREATE INDEX email_codes_user_purpose ON email_codes (user_id, purpose);

CREATE TABLE addresses (
    id              uuid PRIMARY KEY,
    user_id         uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    label           text NOT NULL DEFAULT '',
    address_text    text NOT NULL,
    recipient_name  text NOT NULL DEFAULT '',
    recipient_phone text NOT NULL DEFAULT '',
    comment         text NOT NULL DEFAULT ''
);
CREATE INDEX addresses_user ON addresses (user_id);
