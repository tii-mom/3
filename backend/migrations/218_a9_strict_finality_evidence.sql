-- 218: durable strict-finality evidence for A9 (TON Jetton) payments.
-- Additive only. Existing rows keep verification_version=0 until newly verified.

ALTER TABLE a9_payments
    ADD COLUMN IF NOT EXISTS verification_version SMALLINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS recipient_tx_hash CHAR(64),
    ADD COLUMN IF NOT EXISTS message_hash CHAR(64),
    ADD COLUMN IF NOT EXISTS trace_id CHAR(64),
    ADD COLUMN IF NOT EXISTS mc_block_seqno BIGINT;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1 FROM pg_constraint
        WHERE conname = 'a9_payments_strict_evidence_shape'
    ) THEN
        ALTER TABLE a9_payments
            ADD CONSTRAINT a9_payments_strict_evidence_shape
            CHECK (
                verification_version = 0
                OR (
                    verification_version = 2
                    AND tx_hash IS NOT NULL
                    AND recipient_tx_hash IS NOT NULL
                    AND message_hash IS NOT NULL
                    AND trace_id IS NOT NULL
                    AND mc_block_seqno IS NOT NULL
                    AND mc_block_seqno > 0
                )
            );
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS uq_a9_payments_recipient_tx_hash
    ON a9_payments(recipient_tx_hash)
    WHERE recipient_tx_hash IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS uq_a9_payments_message_hash
    ON a9_payments(message_hash)
    WHERE message_hash IS NOT NULL;
