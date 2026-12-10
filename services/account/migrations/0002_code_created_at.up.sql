-- When a code was issued: a new code of the same purpose is refused for a minute
-- (board, A1: resend not more often than once a minute).
ALTER TABLE email_codes ADD COLUMN created_at timestamptz NOT NULL DEFAULT now();
