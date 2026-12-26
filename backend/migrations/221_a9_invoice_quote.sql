-- No inferred backfill: the current product price cannot prove an old quote.
ALTER TABLE a9_payments
    ADD COLUMN IF NOT EXISTS quote_cny_minor BIGINT,
    ADD COLUMN IF NOT EXISTS quote_a9_raw BIGINT;
DO $$
BEGIN
    IF NOT EXISTS (SELECT FROM pg_constraint WHERE conrelid='a9_payments'::regclass
                   AND conname='a9_quote_pair') THEN
        ALTER TABLE a9_payments ADD CONSTRAINT a9_quote_pair CHECK (
            (quote_cny_minor IS NULL AND quote_a9_raw IS NULL)
            OR (quote_cny_minor IS NOT NULL AND quote_cny_minor>0 AND quote_a9_raw IS NOT NULL
                AND quote_a9_raw=amount_a9_raw AND quote_a9_raw BETWEEN 1 AND 9000000000000000)
        );
    END IF;
END $$;
CREATE INDEX IF NOT EXISTS idx_a9_late_receipts ON a9_payments
    (COALESCE(next_reconcile_at,created_at),id) WHERE status='cancelled' AND tx_hash IS NULL;
