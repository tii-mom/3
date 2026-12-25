-- 219: let one A9 invoice target every transaction kind that supports payment:
-- shop orders, balance recharges and subscription purchases.
-- Existing rows become order_type='shop' and keep their shop_order_id.

ALTER TABLE a9_payments
    ALTER COLUMN shop_order_id DROP NOT NULL;

ALTER TABLE a9_payments
    ADD COLUMN IF NOT EXISTS payment_order_id BIGINT
        REFERENCES payment_orders(id) ON DELETE RESTRICT,
    ADD COLUMN IF NOT EXISTS order_type VARCHAR(16) NOT NULL DEFAULT 'shop';

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'a9_payments_order_type_check'
    ) THEN
        ALTER TABLE a9_payments
            ADD CONSTRAINT a9_payments_order_type_check
            CHECK (order_type IN ('shop', 'balance', 'subscription'));
    END IF;

    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint WHERE conname = 'a9_payments_target_shape'
    ) THEN
        ALTER TABLE a9_payments
            ADD CONSTRAINT a9_payments_target_shape
            CHECK (
                (order_type = 'shop' AND shop_order_id IS NOT NULL AND payment_order_id IS NULL)
                OR
                (order_type IN ('balance', 'subscription') AND shop_order_id IS NULL AND payment_order_id IS NOT NULL)
            );
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_a9_payments_payment_order_id
    ON a9_payments(payment_order_id)
    WHERE payment_order_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_a9_payments_payment_order
    ON a9_payments(payment_order_id)
    WHERE payment_order_id IS NOT NULL;
