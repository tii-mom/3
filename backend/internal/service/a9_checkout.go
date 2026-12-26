package service

import (
	"context"
	"database/sql"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

// Both *sql.Tx and Ent's transactional client implement this interface.
type a9CheckoutTx interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

// Serialize A9 decisions for one buyer. A separate statement after lock
// acquisition observes the previous committer at READ COMMITTED.
func lockA9Intent(ctx context.Context, tx a9CheckoutTx, userID int64, kind string, target int64) error {
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended('a9.checkout.' || $1::bigint::text,0))", userID); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `
 SELECT 1 FROM a9_payments a
 LEFT JOIN shop_orders s ON s.id=a.shop_order_id
 LEFT JOIN payment_orders p ON p.id=a.payment_order_id
 WHERE a.user_id=$1 AND a.order_type=$2
   AND (a.status IN ('pending','expired','review')
        OR (a.status='cancelled' AND a.wallet_attempted)
        OR (a.status='paid' AND (s.status='pending' OR p.status IN ('PENDING','PAID','EXPIRED','RECHARGING','FAILED'))))
   AND ((a.order_type='shop' AND s.product_id=$3)
     OR (a.order_type='balance' AND ROUND(p.pay_amount*100)=$3)
     OR (a.order_type='subscription' AND p.plan_id=$3))
 LIMIT 1`, userID, kind, target)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	if rows.Next() {
		return infraerrors.Conflict("A9_ORDER_PENDING", "Check your original A9 order or contact support before paying again")
	}
	return rows.Err()
}

// Read the actual price while holding the settings row through invoice commit.
func lockedA9Quote(ctx context.Context, tx a9CheckoutTx, minor int64, override sql.NullInt64) (int64, error) {
	rows, err := tx.QueryContext(ctx, `SELECT cny_per_a9::text, round_increment_raw FROM a9_payment_settings
 WHERE tenant_id=1 AND enabled FOR SHARE`)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return 0, err
		}
		return 0, infraerrors.ServiceUnavailable("A9_PAYMENT_DISABLED", "A9 payment is disabled")
	}
	var rate decimal.Decimal
	var step int64
	if err = rows.Scan(&rate, &step); err != nil {
		return 0, err
	}
	if override.Valid && override.Int64 > 0 && override.Int64 <= a9MaxRaw && minor > 0 {
		return override.Int64, nil
	}
	return computeA9PriceRaw(minor, rate, step)
}
