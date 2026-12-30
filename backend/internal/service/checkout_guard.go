package service

import (
	"context"
	"fmt"
	"strconv"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	checkoutCancelMax    = 3
	checkoutCancelWindow = 5 * time.Minute
	checkoutBurstMax     = 6
	checkoutBurstWindow  = time.Minute
)

// A short, always-on guard complements the configurable longer cancellation
// policy. Scope it to the authenticated buyer, never to a shared IP or guest.
// All admissions use the same transaction lock, including A9 shop orders that
// do not have a payment_orders row. A new statement gets a fresh snapshot.
func guardCheckout(ctx context.Context, tx a9CheckoutTx, userID int64) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('checkout.guard.' || $1::bigint::text,0))", userID); err != nil {
		return fmt.Errorf("lock checkout guard: %w", err)
	}
	now := time.Now()
	rows, err := tx.QueryContext(ctx, `
 SELECT
 (SELECT count(*) FROM (
    SELECT 1 FROM payment_orders p
    JOIN payment_audit_logs l ON l.order_id=p.id::text
    WHERE p.user_id=$1 AND l.operator=$2 AND l.action='ORDER_CANCELLED'
      AND l.created_at > $3
    LIMIT $5
 ) recent_cancels),
 (SELECT count(*) FROM (
    SELECT 1 FROM payment_orders WHERE user_id=$1 AND status='PENDING' AND created_at > $4
    UNION ALL
    SELECT 1 FROM a9_payments WHERE user_id=$1 AND order_type='shop' AND status='pending' AND created_at > $4
    LIMIT $6
 ) recent_pending)`, userID, fmt.Sprintf("user:%d", userID), now.Add(-checkoutCancelWindow), now.Add(-checkoutBurstWindow), checkoutCancelMax, checkoutBurstMax)
	if err != nil {
		return fmt.Errorf("check checkout guard: %w", err)
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err = rows.Err(); err != nil {
			return err
		}
		return fmt.Errorf("checkout counters unavailable")
	}
	var cancelled, pending int
	if err = rows.Scan(&cancelled, &pending); err != nil {
		return err
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close checkout counters: %w", err)
	}
	if cancelled >= checkoutCancelMax {
		return infraerrors.TooManyRequests("CHECKOUT_CANCEL_COOLDOWN", "Too many cancelled orders. Please check existing orders or wait five minutes.").WithMetadata(map[string]string{"max": strconv.Itoa(checkoutCancelMax), "window": "5", "unit": "minute"})
	}
	if pending >= checkoutBurstMax {
		return infraerrors.TooManyRequests("CHECKOUT_BURST_LIMITED", "Too many recent pending orders. Check existing orders or wait a minute.").WithMetadata(map[string]string{"max": strconv.Itoa(checkoutBurstMax), "window": "1", "unit": "minute"})
	}
	return nil
}
