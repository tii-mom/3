//go:build unit

package service_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

// All payment proofs are synthetic. The test drives the real SQL migrations,
// service methods, repositories, order leases, credit ledger and subscriptions.
// No wallet, provider, DSN, runtime configuration or credentials are accepted.
func TestA9R2PaidLedgerPostgres18(t *testing.T) {
	db := service.A9LedgerCluster(t)
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Second)
	defer cancel()
	for range 2 {
		require.NoError(t, repository.ApplyMigrations(ctx, db))
	}
	db.SetMaxOpenConns(10)
	var redeem [2]*service.RedeemService
	var shop [2]*service.ShopService
	var pay [2]*service.PaymentService
	for i := range 2 {
		c := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
		shop[i], pay[i], redeem[i] = service.A9LedgerServices(db, c, repository.NewUserRepository(c, db), repository.NewGroupRepository(c, db),
			repository.NewUserSubscriptionRepository(c), repository.NewRedeemCodeRepository(c))
	}
	exec := func(q string, args ...any) {
		t.Helper()
		_, err := db.ExecContext(ctx, q, args...)
		require.NoError(t, err)
	}
	check := func(q string) {
		t.Helper()
		var ok bool
		require.NoError(t, db.QueryRowContext(ctx, q).Scan(&ok), q)
		require.True(t, ok, q)
	}
	exec(`
INSERT INTO users (id,email,password_hash) VALUES
 (8451,'holder@example.invalid','disabled'),(8452,'other@example.invalid','disabled');
INSERT INTO groups(id,name,subscription_type,status) VALUES(8411,'Synthetic-Test','subscription','active');
INSERT INTO shop_products(id,name,product_type,price_cny_minor,grant_usd_amount,stock_quantity,status)
VALUES(8431,'Synthetic item','platform_usd_balance',1250,3.25,1,'published');
INSERT INTO shop_orders(id,user_id,order_no,product_id,snapshot_name,snapshot_product_type,
    snapshot_price_cny_minor,snapshot_grant_usd_amount,payable_cny_minor)
SELECT i,8451,'S'||i,8431,'Synthetic item','platform_usd_balance',1250,3.25,1250 FROM generate_series(21,23) i;
INSERT INTO payment_orders(id,user_id,amount,pay_amount,recharge_code,out_trade_no,payment_type,
    order_type,subscription_group_id,subscription_days,expires_at)
SELECT i,8451,12.50,12.50,'PAY-'||i||'-7','P'||i,'a9',
    CASE WHEN i IN (31,32,33,34,35) THEN 'balance' ELSE 'subscription' END,
    CASE WHEN i>35 THEN 8411 END,CASE WHEN i>35 THEN 30 END,now()+interval '10 minutes'
FROM generate_series(31,39) i;
INSERT INTO a9_payments(id,user_id,shop_order_id,payment_order_id,order_no,order_type,network,jetton_master,merchant_wallet,
payer_wallet,payment_memo,amount_a9_raw,quote_a9_raw,quote_cny_minor,expires_at,status,verification_version,
tx_hash,recipient_tx_hash,message_hash,trace_id,tx_lt,mc_block_seqno,paid_at)
SELECT i,8451,sid,pid,n,k,'testnet',repeat('a',66),repeat('b',66),repeat('c',66),'memo-'||i,
125000000000,125000000000,1250,now()+interval '10 minutes','paid',2,lpad(to_hex(1000+i),64,'0'),
lpad(to_hex(2000+i),64,'0'),lpad(to_hex(3000+i),64,'0'),lpad(to_hex(4000+i),64,'0'),'90',17,now()
FROM (SELECT id i,id sid,NULL::bigint pid,order_no n,'shop' k FROM shop_orders WHERE id BETWEEN 21 AND 23
UNION ALL SELECT id,NULL,id,out_trade_no,order_type FROM payment_orders WHERE id BETWEEN 31 AND 39) f;
-- A catalog edit or discontinuation must not change the accepted order.
UPDATE shop_products SET price_cny_minor=9999,grant_usd_amount=99,status='archived' WHERE id=8431;
UPDATE shop_orders SET status='refunded' WHERE id=23;
UPDATE payment_orders SET status='EXPIRED' WHERE id=31;
UPDATE payment_orders SET status='REFUNDED',refund_amount=12.50 WHERE id=32;
UPDATE payment_orders SET pay_amount=0.01 WHERE id=33;
UPDATE payment_orders SET user_id=8452 WHERE id=34;
UPDATE a9_payments SET quote_a9_raw=NULL,quote_cny_minor=NULL WHERE id=35;
UPDATE a9_payments SET verification_version=0 WHERE id=39;`)
	hash := func(id int64) string { return fmt.Sprintf("%064x", id+1000) }
	verify := func(instance int, id int64) error {
		_, err := shop[instance].VerifyA9Payment(ctx, 8451, id)
		return err
	}
	race := func(first, second int64) {
		t.Helper()
		gate := make(chan struct{})
		var wg sync.WaitGroup
		var result [2]error
		for i, id := range []int64{first, second} {
			wg.Add(1)
			go func() { defer wg.Done(); <-gate; result[i] = verify(i, id) }()
		}
		close(gate)
		wg.Wait()
		for _, err := range result {
			require.NoError(t, err)
		}
	}
	// A status alone, arbitrary callback or manual confirmation is not proof.
	for _, id := range []int64{32, 33, 34, 35, 39} {
		require.Error(t, pay[0].CompleteA9Payment(ctx, id, id, hash(id)))
		require.NoError(t, verify(1, id))
	}
	require.Error(t, pay[0].CompleteA9Payment(ctx, 36, 31, hash(31)))
	require.Error(t, pay[0].CompleteA9Payment(ctx, 31, 31, hash(36)))
	require.Error(t, pay[0].AdminConfirmSubscriptionPayment(ctx, 39, "test"))
	require.Error(t, pay[0].HandlePaymentNotification(ctx, &payment.PaymentNotification{OrderID: "P39", TradeNo: "test", Amount: 12.50, Status: payment.NotificationStatusSuccess}, "a9"))
	exec("UPDATE payment_orders SET status='FAILED',paid_at=NOW(),payment_trade_no=$1 WHERE id=39", hash(39))
	require.Error(t, pay[0].RetryFulfillment(ctx, 39))
	require.Error(t, pay[0].ExecuteBalanceFulfillment(ctx, 39))
	require.Error(t, shop[0].FulfillWalletPaidOrder(ctx, 21))
	require.NoError(t, verify(0, 23))
	_, err := shop[0].VerifyA9Payment(ctx, 8452, 21)
	require.Error(t, err)
	check("SELECT balance=0 FROM users WHERE id=8451")
	check("SELECT count(*)=0 FROM user_subscriptions WHERE user_id=8451")
	check("SELECT count(*)=0 FROM user_credit_ledger WHERE user_id IN(8451,8452)")
	// The same last physical unit can go to only one order. The losing
	// transaction must roll back both its provisional grant and ledger row.
	race(21, 22)
	check("SELECT sold_count=1 AND stock_quantity=0 FROM shop_products WHERE id=8431")
	check("SELECT count(*)=1 FROM shop_orders WHERE id IN(21,22) AND status='fulfilled'")
	check("SELECT count(*)=1 FROM a9_payments WHERE id IN(21,22) AND status='paid' AND last_error<>''")
	check("SELECT count(*)=1 AND sum(non_transferable_delta)=3.25 FROM user_credit_ledger WHERE user_id=8451")
	// Simulate a restart after inventory is restored, without a prior error marker.
	exec("UPDATE shop_products SET stock_quantity=1 WHERE id=8431; UPDATE a9_payments SET last_checked_at=NULL,last_error='' WHERE id IN(21,22)")
	race(21, 22)
	race(21, 21)
	check("SELECT stock_quantity=0 AND sold_count=2 FROM shop_products WHERE id=8431")
	check("SELECT count(*)=2 FROM shop_orders WHERE id IN (21,22) AND status='fulfilled'")
	check("SELECT status='refunded' FROM shop_orders WHERE id=23")
	check("SELECT balance=6.50 FROM users WHERE id=8451")
	// The durable recharge code survives a crash between create and redeem.
	require.NoError(t, redeem[0].CreateCode(ctx, &service.RedeemCode{Code: "PAY-31-7", Type: service.RedeemTypeBalance, Status: service.StatusUnused, Value: 12.50}))
	for _, uid := range []int64{8451, 8452} {
		_, err := redeem[1].Redeem(ctx, uid, "PAY-31-7")
		require.ErrorIs(t, err, service.ErrRedeemCodeNotFound)
	}
	check("SELECT status='unused' FROM redeem_codes WHERE code='PAY-31-7'")
	// Inject real SQL failures after credit/assignment commit and before
	// COMPLETED. Then recover via a second service with a stale lease.
	exec(`
CREATE FUNCTION reject_completion() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.status='COMPLETED' AND NEW.id IN (31,36) THEN
        RAISE EXCEPTION 'synthetic process boundary';
    END IF;
    RETURN NEW;
END $$;
CREATE TRIGGER synthetic_completion BEFORE UPDATE ON payment_orders FOR EACH ROW EXECUTE FUNCTION reject_completion();`)
	race(31, 31)
	race(36, 36)
	check("SELECT count(*)=2 FROM payment_orders WHERE id IN (31,36) AND status='FAILED' AND failed_reason LIKE '%synthetic process boundary%'")
	check("SELECT balance=19.00 AND total_recharged=12.50 FROM users WHERE id=8451")
	check("SELECT count(*)=1 AND sum(transferable_delta)=12.50 FROM user_credit_ledger WHERE user_id=8451 AND entry_type='paid_recharge' AND source_id='31'")
	var first time.Time
	require.NoError(t, db.QueryRowContext(ctx, "SELECT expires_at FROM user_subscriptions WHERE user_id=8451 AND group_id=8411").Scan(&first))
	check("SELECT status='active' AND expires_at=starts_at+interval '30 days' FROM user_subscriptions WHERE user_id=8451 AND group_id=8411")
	exec(`
ALTER TABLE payment_orders DISABLE TRIGGER synthetic_completion;
UPDATE payment_orders SET status='RECHARGING',updated_at=NOW()-interval '10 minutes',failed_reason=NULL WHERE id IN (31,36);
UPDATE a9_payments SET last_checked_at=NULL,last_error='' WHERE id IN (31,36);`)
	race(31, 36)
	race(31, 31)
	race(36, 36)
	check("SELECT count(*)=2 FROM payment_orders WHERE id IN (31,36) AND status='COMPLETED'")
	check("SELECT balance=19.00 AND total_recharged=12.50 FROM users WHERE id=8451")
	var expiry time.Time
	readExpiry := func() {
		t.Helper()
		require.NoError(t, db.QueryRowContext(ctx, "SELECT expires_at FROM user_subscriptions WHERE user_id=8451 AND group_id=8411").Scan(&expiry))
	}
	readExpiry()
	require.True(t, expiry.Equal(first))
	// Different orders for one subscription must add two terms, not one.
	race(37, 38)
	readExpiry()
	require.True(t, expiry.Equal(first.AddDate(0, 0, 60)))
	check("SELECT count(*)=3 FROM payment_audit_logs WHERE action='SUBSCRIPTION_ASSIGNED' AND order_id IN ('36','37','38')")
	check("SELECT count(*)=4 FROM payment_orders WHERE status='COMPLETED' AND id IN (31,36,37,38)")
	check("SELECT count(*)=3 AND sum(transferable_delta+non_transferable_delta-debt_delta)=19 FROM user_credit_ledger WHERE user_id=8451")
	check("SELECT count(*)=0 FROM financial_reconciliation_issues WHERE user_id=8451")
	// No refund provider exists. Never silently reverse credit or rights.
	require.Error(t, pay[1].RequestRefund(ctx, 31, 8451, "synthetic"))
	for _, id := range []int64{31, 36} {
		_, _, err = pay[1].PrepareRefund(ctx, id, 12.50, "synthetic", true, true)
		require.Error(t, err)
		require.NoError(t, pay[1].CompleteA9Payment(ctx, id, id, hash(id)))
	}
	check("SELECT sum(refund_amount)=0 FROM payment_orders WHERE id IN(31,36,37,38)")
	check("SELECT status='REFUNDED' AND refund_amount=12.50 FROM payment_orders WHERE id=32")
	check("SELECT balance=19 AND total_recharged=12.50 FROM users WHERE id=8451")
	readExpiry()
	require.True(t, expiry.Equal(first.AddDate(0, 0, 60)))
	// Normal channel, guest claim before notification, manual handoff, refund
	// race and ordinary account history remain independent of A9 invoices.
	exec(`
INSERT INTO shop_products(id,name,product_type,price_cny_minor,stock_quantity,status)
VALUES (8432,'Synthetic delivery','virtual',450,2,'published');
INSERT INTO payment_orders(id,user_id,amount,pay_amount,recharge_code,out_trade_no,payment_type,
 order_type,expires_at)
SELECT i,id,4.50,4.50,'PAY-'||i||'-19','LEGACY-'||i,'alipay','shop',now()+interval '1 hour'
FROM users CROSS JOIN generate_series(41,42) i WHERE email='guest@internal.3api.invalid';
INSERT INTO shop_orders(id,user_id,payment_order_id,order_no,product_id,snapshot_name,
 snapshot_product_type,snapshot_price_cny_minor,payable_cny_minor,guest_contact,guest_token)
SELECT id,user_id,id,out_trade_no,8432,'Synthetic delivery','virtual',450,450,'contact@example.invalid','fixture-'||id
FROM payment_orders WHERE id IN(41,42);
UPDATE payment_orders SET status='REFUNDED',paid_at=NOW(),refund_amount=4.50 WHERE id=42;
INSERT INTO payment_orders(id,user_id,amount,pay_amount,recharge_code,out_trade_no,payment_type,
 order_type,subscription_group_id,subscription_days,expires_at)
VALUES
 (43,8452,4.50,4.50,'PAY-43-17','LEGACY-43','alipay','balance',NULL,NULL,now()+interval '1 hour'),
 (44,8452,4.50,4.50,'PAY-44-17','LEGACY-44','alipay','subscription',8411,30,now()+interval '1 hour');`)
	_, err = shop[0].LookupGuestOrder(ctx, "LEGACY-41", "wrong@example.invalid")
	require.Error(t, err)
	_, err = shop[0].LookupGuestOrder(ctx, "LEGACY-41", "contact@example.invalid")
	require.NoError(t, err)
	require.NoError(t, shop[0].ClaimGuestOrder(ctx, 8452, "LEGACY-41", "contact@example.invalid"))
	require.Error(t, shop[1].ClaimGuestOrder(ctx, 8451, "LEGACY-41", "contact@example.invalid"))
	for _, id := range []int{41, 43, 44} {
		n := &payment.PaymentNotification{OrderID: fmt.Sprintf("LEGACY-%d", id), TradeNo: fmt.Sprintf("TX-%d", id), Amount: 4.50, Status: payment.NotificationStatusSuccess}
		require.Error(t, pay[0].HandlePaymentNotification(ctx, n, "wxpay"))
		for i := range 2 {
			require.NoError(t, pay[i].HandlePaymentNotification(ctx, n, "alipay"))
		}
	}
	require.Error(t, shop[0].FulfillPaidPaymentOrder(ctx, 42))
	require.NoError(t, shop[1].AdminFulfillOrder(ctx, 41, "synthetic handoff"))
	require.Error(t, shop[0].AdminFulfillOrder(ctx, 41, "second"))
	check("SELECT sold_count=1 AND stock_quantity=1 FROM shop_products WHERE id=8432")
	check("SELECT status='REFUNDED' AND refund_amount=4.50 FROM payment_orders WHERE id=42")
	check("SELECT status='pending' FROM shop_orders WHERE id=42")
	orders, n, err := shop[0].ListMyOrders(ctx, 8452, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.EqualValues(t, 41, orders[0].ID)
	items, n, err := shop[1].AdminListOrders(ctx, 1, 20, "LEGACY-41")
	require.NoError(t, err)
	require.EqualValues(t, 1, n)
	require.Equal(t, "fulfilled", items[0].Status)
	_, err = pay[0].GetOrder(ctx, 43, 8451)
	require.Error(t, err)
	_, err = pay[0].GetOrder(ctx, 43, 8452)
	require.NoError(t, err)
	check("SELECT balance=4.50 AND total_recharged=4.50 FROM users WHERE id=8452")
	check("SELECT count(*)=1 FROM user_subscriptions WHERE user_id=8452 AND deleted_at IS NULL")
	exec("UPDATE payment_orders SET status='REFUND_PENDING',refund_amount=4.50 WHERE id IN(43,44) AND status='COMPLETED'")
	for _, id := range []int64{43, 44} {
		service.A9LedgerCheckLegacyReversal(t, ctx, pay[1], id)
		require.Error(t, pay[0].RetryFulfillment(ctx, id))
	}
	check("SELECT balance=0 FROM users WHERE id=8452")
	check("SELECT count(*)=0 FROM user_subscriptions WHERE user_id=8452 AND deleted_at IS NULL")
	check("SELECT count(*)=2 AND sum(refund_amount)=9 FROM payment_orders WHERE status='REFUNDED' AND id IN(43,44)")
	check("SELECT count(*)=2 AND sum(transferable_delta+non_transferable_delta-debt_delta)=0 FROM user_credit_ledger WHERE user_id=8452")
	check("SELECT count(*)=0 FROM financial_reconciliation_issues WHERE user_id IN(8451,8452)")
	t.Log("synthetic legacy ledger: claimed guest 41 delivered once, 42 refunded untouched, 43 +4.50 -4.50=0, 44 +30 days revoked, confirmed reversals 9.00")
	t.Logf("synthetic ledger: shop 21/22 (1250 fen, 125000000000 raw each): stock 1+1-2=0, credit +6.50; balance 31 +12.50 once, final 19.00; subscriptions 36/37/38 30+30+30 days; refunds newly applied 0; 23/32 pre-refunded untouched; initial expiry %s final %s", first.UTC(), expiry.UTC())
}
