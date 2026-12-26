-- Isolated candidate 220. Stop all older /prepare handlers before cutover.
-- Existing invoices and writes by older binaries have no proof of non-issuance.
-- Only the two new invoice creators explicitly opt in to one wallet attempt.
ALTER TABLE a9_payments
    ADD COLUMN IF NOT EXISTS wallet_attempted BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS next_reconcile_at TIMESTAMPTZ;

-- A failed attempt to inspect an invoice still moves it behind waiting invoices.
CREATE INDEX IF NOT EXISTS idx_a9_payments_reconcile_due
    ON a9_payments (COALESCE(next_reconcile_at, created_at), id)
    WHERE status IN ('pending', 'expired', 'paid');
