-- 217: A9 (TON Jetton) wallet account login and shop token payment.
-- Additive only. Existing shop/payment orders are not rewritten.

ALTER TABLE shop_products
    ADD COLUMN IF NOT EXISTS price_a9_override_raw BIGINT;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'shop_products_price_a9_override_positive'
    ) THEN
        ALTER TABLE shop_products
            ADD CONSTRAINT shop_products_price_a9_override_positive
            CHECK (price_a9_override_raw IS NULL OR (price_a9_override_raw > 0 AND price_a9_override_raw <= 9000000000000000));
    END IF;
END $$;

CREATE TABLE IF NOT EXISTS a9_payment_settings (
    tenant_id BIGINT PRIMARY KEY DEFAULT 1 CHECK (tenant_id = 1),
    enabled BOOLEAN NOT NULL DEFAULT TRUE,
    cny_per_a9 NUMERIC(30, 12) NOT NULL DEFAULT 0.10
        CHECK (cny_per_a9 > 0 AND cny_per_a9 <= 1000000),
    round_increment_raw BIGINT NOT NULL DEFAULT 10000000
        CHECK (round_increment_raw > 0 AND round_increment_raw <= 1000000000000000),
    updated_by BIGINT REFERENCES users(id) ON DELETE SET NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO a9_payment_settings (tenant_id, enabled, cny_per_a9, round_increment_raw)
VALUES (1, TRUE, 0.10, 10000000)
ON CONFLICT (tenant_id) DO NOTHING;

CREATE TABLE IF NOT EXISTS a9_wallet_bindings (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    wallet_address CHAR(66) NOT NULL UNIQUE,
    network VARCHAR(16) NOT NULL DEFAULT 'mainnet' CHECK (network IN ('mainnet', 'testnet')),
    public_key_hex CHAR(64) NOT NULL,
    wallet_version VARCHAR(16) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS a9_auth_challenges (
    id BIGSERIAL PRIMARY KEY,
    payload CHAR(64) NOT NULL UNIQUE,
    attempt_hash CHAR(64) NOT NULL,
    purpose VARCHAR(8) NOT NULL CHECK (purpose IN ('login', 'bind')),
    user_id BIGINT REFERENCES users(id) ON DELETE CASCADE,
    domain TEXT NOT NULL,
    network VARCHAR(16) NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL,
    used_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_a9_auth_challenges_expiry ON a9_auth_challenges(expires_at);

CREATE TABLE IF NOT EXISTS a9_payments (
    id BIGSERIAL PRIMARY KEY,
    tenant_id BIGINT NOT NULL DEFAULT 1 REFERENCES saas_tenants(id) ON DELETE RESTRICT,
    shop_order_id BIGINT NOT NULL UNIQUE REFERENCES shop_orders(id) ON DELETE RESTRICT,
    order_no VARCHAR(80) NOT NULL UNIQUE,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    network VARCHAR(16) NOT NULL DEFAULT 'mainnet',
    jetton_master CHAR(66) NOT NULL,
    merchant_wallet CHAR(66) NOT NULL,
    payer_wallet CHAR(66) NOT NULL,
    payment_memo VARCHAR(48) NOT NULL UNIQUE,
    amount_a9_raw BIGINT NOT NULL CHECK (amount_a9_raw > 0),
    status VARCHAR(16) NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'paid', 'expired', 'review', 'cancelled')),
    tx_hash CHAR(64) UNIQUE,
    tx_lt VARCHAR(32),
    paid_at TIMESTAMPTZ,
    expires_at TIMESTAMPTZ NOT NULL,
    last_checked_at TIMESTAMPTZ,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_a9_payments_status_expiry ON a9_payments(status, expires_at);
CREATE INDEX IF NOT EXISTS idx_a9_payments_user ON a9_payments(user_id, created_at DESC);
