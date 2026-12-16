-- Token credits + interactive M-Pesa recharge for kiki2.

CREATE TABLE IF NOT EXISTS token_credits (
    user_id     UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    balance     BIGINT NOT NULL DEFAULT 0 CHECK (balance >= 0),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS recharge_sessions (
    user_id         UUID PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    state           TEXT NOT NULL DEFAULT 'idle'
        CHECK (state IN ('idle', 'await_amount', 'await_phone', 'await_stk')),
    amount_kes      INT NOT NULL DEFAULT 0,
    charge_phone    TEXT NOT NULL DEFAULT '',
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS mpesa_payments (
    checkout_request_id   TEXT PRIMARY KEY,
    merchant_request_id   TEXT NOT NULL DEFAULT '',
    user_id               UUID NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    chat_phone            TEXT NOT NULL,
    charge_phone          TEXT NOT NULL,
    amount_kes            INT NOT NULL,
    tokens                BIGINT NOT NULL DEFAULT 0,
    status                TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'success', 'failed', 'cancelled')),
    result_code           INT,
    result_desc           TEXT NOT NULL DEFAULT '',
    mpesa_receipt         TEXT NOT NULL DEFAULT '',
    created_at            TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS mpesa_payments_user_idx
    ON mpesa_payments (user_id, created_at DESC);
CREATE INDEX IF NOT EXISTS mpesa_payments_pending_idx
    ON mpesa_payments (status, created_at)
    WHERE status = 'pending';
