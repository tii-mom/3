package service

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/lib/pq"
)

// Admin-only snapshot of the two short checkout windows. A read never
// acquires the checkout lock or changes admission. Oldest of the newest N
// events determines when a sliding window drops below the threshold.
type CheckoutWindow struct {
	Count   int        `json:"count"`
	Limit   int        `json:"limit"`
	Seconds int        `json:"seconds"`
	Until   *time.Time `json:"until,omitempty"`
}
type CheckoutInsight struct {
	At      time.Time      `json:"at"`
	Cancel  CheckoutWindow `json:"cancel"`
	Pending CheckoutWindow `json:"pending"`
}

func (s *PaymentService) AdminCheckoutInsight(ctx context.Context, order *dbent.PaymentOrder) *CheckoutInsight {
	if s == nil || s.shopService == nil || s.shopService.db == nil || order == nil || order.UserID <= 0 || order.UserEmail == shopGuestUserEmail {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	return readCheckoutInsight(ctx, s.shopService.db, order.UserID, time.Now())
}

func readCheckoutInsight(ctx context.Context, db *sql.DB, id int64, now time.Time) *CheckoutInsight {
	result := CheckoutInsight{At: now, Cancel: CheckoutWindow{Limit: checkoutCancelMax, Seconds: int(checkoutCancelWindow.Seconds())}, Pending: CheckoutWindow{Limit: checkoutBurstMax, Seconds: int(checkoutBurstWindow.Seconds())}}
	var cancelled, pending sql.NullTime
	err := db.QueryRowContext(ctx, `
WITH cancelled AS (
 SELECT l.created_at FROM payment_orders p JOIN payment_audit_logs l ON l.order_id=p.id::text
 WHERE p.user_id=$1 AND l.operator=$2 AND l.action='ORDER_CANCELLED' AND l.created_at>$3
), pending AS (
 SELECT created_at FROM payment_orders WHERE user_id=$1 AND status='PENDING' AND created_at>$4
 UNION ALL
 SELECT created_at FROM a9_payments WHERE user_id=$1 AND order_type='shop' AND status='pending' AND created_at>$4
)
SELECT (SELECT count(*) FROM cancelled),
 (SELECT created_at FROM cancelled ORDER BY created_at DESC OFFSET $5 LIMIT 1),
 (SELECT count(*) FROM pending),
 (SELECT created_at FROM pending ORDER BY created_at DESC OFFSET $6 LIMIT 1)`,
		id, fmt.Sprintf("user:%d", id), now.Add(-checkoutCancelWindow), now.Add(-checkoutBurstWindow), checkoutCancelMax-1, checkoutBurstMax-1).Scan(&result.Cancel.Count, &cancelled, &result.Pending.Count, &pending)
	if err != nil {
		return nil
	}
	if cancelled.Valid {
		end := cancelled.Time.Add(checkoutCancelWindow)
		result.Cancel.Until = &end
	}
	if pending.Valid {
		end := pending.Time.Add(checkoutBurstWindow)
		result.Pending.Until = &end
	}
	return &result
}

// Only expose the immutable amount of already authorized list rows.
// Never recompute old token amounts from the current shop rate.
func (s *PaymentService) A9OrderAmounts(ctx context.Context, orders []*dbent.PaymentOrder) map[int64]int64 {
	if s == nil || s.shopService == nil || s.shopService.db == nil {
		return nil
	}
	var ids []int64
	for _, order := range orders {
		if order != nil && order.PaymentType == a9PaymentType {
			ids = append(ids, order.ID)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	rows, err := s.shopService.db.QueryContext(ctx, `
 SELECT p.id,a.amount_a9_raw FROM payment_orders p JOIN a9_payments a ON p.id=a.payment_order_id
 AND p.user_id=a.user_id AND p.out_trade_no=a.order_no AND p.order_type=a.order_type
 WHERE p.id=ANY($1) AND p.payment_type='a9' AND a.amount_a9_raw>0`, pq.Array(ids))
	if err != nil {
		return nil
	}
	defer func() { _ = rows.Close() }()
	result := make(map[int64]int64, len(ids))
	for rows.Next() {
		var id, amount int64
		if rows.Scan(&id, &amount) != nil {
			return nil
		}
		result[id] = amount
	}
	if rows.Err() != nil {
		return nil
	}
	return result
}
