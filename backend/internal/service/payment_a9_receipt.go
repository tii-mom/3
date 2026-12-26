package service

import (
	"context"
	"database/sql"
	"errors"

	entsql "entgo.io/ent/dialect/sql"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// A queue claim is not a payment authorization. Check the immutable v2
// receipt and both quote dimensions again when taking the business lock.
// A historical v2 receipt without the original quote needs manual review.
const a9GrantProofSQL = `
a.status='paid' AND a.tenant_id=1 AND a.verification_version=2
AND a.tx_hash ~ '^[a-f0-9]{64}$' AND a.tx_lt ~ '^[0-9]+$' AND a.paid_at IS NOT NULL
AND a.recipient_tx_hash ~ '^[a-f0-9]{64}$' AND a.message_hash ~ '^[a-f0-9]{64}$'
AND a.trace_id ~ '^[a-f0-9]{64}$' AND a.mc_block_seqno>0
AND a.quote_a9_raw=a.amount_a9_raw AND a.amount_a9_raw>0 AND a.quote_cny_minor>0`

const a9GrantPaymentJoinSQL = `
a.payment_order_id=p.id AND a.shop_order_id IS NULL AND a.order_type=p.order_type
AND a.order_type IN ('balance','subscription') AND a.user_id=p.user_id
AND a.order_no=p.out_trade_no AND p.payment_type='a9' AND p.pay_amount*100=a.quote_cny_minor
AND p.amount>0 AND p.refund_amount=0 AND ` + a9GrantProofSQL

// Also fence retries arriving through ordinary admin/recovery entry points.
func guardA9FulfillmentLease(update *dbent.PaymentOrderUpdate, o *dbent.PaymentOrder) {
	if o.PaymentType != a9PaymentType {
		return
	}
	update.Where(
		paymentorder.UserIDEQ(o.UserID), paymentorder.OrderTypeEQ(o.OrderType),
		paymentorder.AmountEQ(o.Amount), paymentorder.PaymentTradeNoEQ(o.PaymentTradeNo),
		func(sel *entsql.Selector) {
			sel.Where(entsql.ExprP(`id IN (
				SELECT p.id FROM payment_orders p JOIN a9_payments a ON ` + a9GrantPaymentJoinSQL + `
				WHERE p.payment_trade_no=a.tx_hash AND p.paid_at IS NOT NULL)`))
		})
}

func (s *ShopService) fulfillVerifiedA9ShopOrder(ctx context.Context, record *a9PaymentRecord, txHash string) error {
	return s.fulfillShopOrder(ctx, 0, record.ShopOrderID.Int64, func(tx *sql.Tx, order *ShopOrder) error {
		if order.UserID != record.UserID || order.WalletAppliedCNYMinor != 0 || order.PayableCNYMinor != order.SnapshotPriceCNYMinor {
			return infraerrors.Conflict("A9_PAYMENT_TARGET_MISMATCH", "shop order no longer matches A9 payment")
		}
		var id int64
		err := tx.QueryRowContext(ctx, `
SELECT a.id FROM a9_payments a JOIN shop_orders s ON s.id=a.shop_order_id
WHERE a.id=$1 AND a.tx_hash=$2 AND s.id=$3 AND s.user_id=a.user_id
AND s.tenant_id=a.tenant_id AND s.order_no=a.order_no AND s.payment_order_id IS NULL
AND a.order_type='shop' AND a.payment_order_id IS NULL
AND s.snapshot_price_cny_minor=a.quote_cny_minor AND `+a9GrantProofSQL+`
FOR SHARE OF a`, record.ID, txHash, order.ID).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return infraerrors.Conflict("A9_PAYMENT_NOT_VERIFIED", "no matching paid receipt and shop quote")
		}
		return err
	})
}
