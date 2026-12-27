//go:build unit

package service

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/a9"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestA9UnifiedOptIn(t *testing.T) {
	for _, tc := range []struct {
		value   string
		enabled bool
	}{
		{"", false}, {"false", false}, {"tru", false}, {"1", false}, {"true", true},
	} {
		t.Setenv("A9_UNIFIED_CHECKOUT_ENABLED", tc.value)
		require.Equal(t, tc.enabled, loadA9RuntimeConfig().UnifiedCheckoutEnabled)
	}
}

func TestA9R2ExactCeiling(t *testing.T) {
	// 1e7 / (0.009999999999 * 1e9) crosses one increment.
	n, e := computeA9PriceRaw(1, decimal.RequireFromString("0.009999999999"), 1e9)
	require.NoError(t, e)
	require.Equal(t, int64(2e9), n)
	_, e = computeA9PriceRaw(9000000000000000, decimal.NewFromInt(1), 1)
	require.Error(t, e)
}

// Called from the external test package so the real repository/migrator can be used.
func CheckA9Checkout(t *testing.T, db *sql.DB, client *dbent.Client, users UserRepository, groups GroupRepository) {
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	shop := &ShopService{db: db}
	shop.a9.cfg = A9RuntimeConfig{PaymentEnabled: true, Network: "testnet", ChainID: "-3", MerchantWalletRaw: "0:" + strings.Repeat("a", 64), JettonMasterRaw: "0:" + strings.Repeat("b", 64)}
	pay := &PaymentService{entClient: client, userRepo: users, groupRepo: groups, shopService: shop, configService: &PaymentConfigService{entClient: client}}
	run := func(q string, args ...any) {
		t.Helper()
		_, e := db.ExecContext(ctx, q, args...)
		require.NoError(t, e)
	}
	check := func(q string) {
		t.Helper()
		var ok bool
		require.NoError(t, db.QueryRowContext(ctx, q).Scan(&ok))
		require.True(t, ok, q)
	}
	run(`
INSERT INTO users(id,email,password_hash) VALUES (601,'one@example.invalid','disabled'),(602,'two@example.invalid','disabled');
INSERT INTO a9_wallet_bindings(user_id,wallet_address,network,public_key_hex)
SELECT i,'0:'||lpad(to_hex(i),64,'0'),'testnet',repeat('a',64) FROM generate_series(601,602)i;
INSERT INTO shop_products(id,name,product_type,price_cny_minor,stock_quantity,status)
SELECT i,'Item','virtual',100,CASE WHEN i=401 THEN 1 ELSE 100 END,'published' FROM generate_series(401,404)i;
INSERT INTO groups(id,name,subscription_type,status) VALUES(501,'Lab','subscription','active');
INSERT INTO subscription_plans(id,name,group_id,price,validity_days,for_sale) VALUES(502,'Lab',501,19.99,30,true);`)
	race := func(n int, fn func(int) error) {
		t.Helper()
		ch := make(chan struct{})
		errs := make([]error, n)
		var wg sync.WaitGroup
		for i := range n {
			wg.Add(1)
			go func() { defer wg.Done(); <-ch; errs[i] = fn(i) }()
		}
		close(ch)
		wg.Wait()
		wins := 0
		for _, e := range errs {
			if e == nil {
				wins++
			} else if !strings.Contains(e.Error(), "A9_ORDER_PENDING") && !strings.Contains(e.Error(), "SHOP_PRODUCT_SOLD_OUT") {
				t.Log(e)
			}
		}
		require.Equal(t, 1, wins)
	}
	race(2, func(i int) error { _, e := shop.createA9PaymentOrder(ctx, int64(601+i), 401, false); return e })
	race(12, func(i int) error { _, e := shop.createA9PaymentOrder(ctx, 601, 402, false); return e })
	check("SELECT count(*)=2 FROM shop_orders")
	// A concurrent catalog change wins the product lock first.
	change, e := db.BeginTx(ctx, nil)
	require.NoError(t, e)
	defer func() { _ = change.Rollback() }()
	_, e = change.ExecContext(ctx, "UPDATE shop_products SET price_cny_minor=234,price_a9_override_raw=4321 WHERE id=403")
	require.NoError(t, e)
	result := make(chan error, 1)
	go func() { _, err := shop.createA9PaymentOrder(ctx, 601, 403, false); result <- err }()
	require.Eventually(t, func() bool {
		var waiting bool
		return db.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM pg_stat_activity WHERE wait_event_type='Lock' AND query LIKE '%FROM shop_products%FOR UPDATE%')").Scan(&waiting) == nil && waiting
	}, 6*time.Second, 25*time.Millisecond)
	require.NoError(t, change.Commit())
	require.NoError(t, <-result)
	run("UPDATE shop_products SET price_cny_minor=12345,status='archived' WHERE id=403")
	check("SELECT quote_cny_minor=snapshot_price_cny_minor AND quote_cny_minor=234 AND amount_a9_raw=4321 FROM shop_orders s JOIN a9_payments a ON a.shop_order_id=s.id WHERE product_id=403")
	cfg := &PaymentConfig{Enabled: true, MaxPendingOrders: 15, BalanceRechargeMultiplier: 1}
	create := func(amount float64, kind string) error {
		_, e := pay.CreateA9Order(ctx, CreateOrderRequest{UserID: 601, OrderType: kind, PlanID: 502, Amount: amount}, cfg)
		return e
	}
	// The previous shop races ran with the new feature off.
	require.False(t, pay.A9CheckoutInfo(ctx, cfg).Enabled)
	require.ErrorContains(t, create(9.99, "balance"), "A9_UNIFIED_PAUSED")
	require.ErrorContains(t, create(19.99, "subscription"), "A9_UNIFIED_PAUSED")
	check("SELECT count(*)=0 FROM payment_orders")
	shop.a9.cfg.UnifiedCheckoutEnabled = true
	require.True(t, pay.A9CheckoutInfo(ctx, cfg).Enabled)
	require.Error(t, create(1.004, "balance"))
	race(12, func(int) error { return create(9.99, "balance") })
	race(2, func(int) error { return create(19.99, "subscription") })
	check("SELECT count(*)=2 AND bool_and(a.quote_cny_minor=p.pay_amount*100 AND a.quote_a9_raw=a.amount_a9_raw) FROM payment_orders p JOIN a9_payments a ON p.id=a.payment_order_id")
	// Simulate invoice insertion failure after business creation. No orphan.
	run("ALTER TABLE a9_payments ADD CONSTRAINT lab_reject CHECK(false) NOT VALID")
	_, e = shop.createA9PaymentOrder(ctx, 601, 404, false)
	require.Error(t, e)
	require.Error(t, create(12.01, "balance"))
	check("SELECT (SELECT count(*) FROM payment_orders)=2 AND (SELECT count(*) FROM shop_orders)=3")
	run("ALTER TABLE a9_payments DROP CONSTRAINT lab_reject")
	var id int64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT id FROM a9_payments WHERE order_type='balance'").Scan(&id))
	var so int64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT id FROM shop_orders WHERE product_id=402").Scan(&so))
	_, e = shop.ValidatePendingOrderForPayment(ctx, so, 601)
	require.Error(t, e)
	require.Error(t, shop.AttachPaymentOrder(ctx, so, 601, 42))
	rec, e := shop.loadA9Payment(ctx, id, 601)
	require.NoError(t, e)
	_, e = pay.VerifyOrderPublic(ctx, rec.OrderNo)
	require.Error(t, e)
	for _, u := range []int64{0, 602} {
		_, e = shop.GetA9Payment(ctx, u, id)
		require.Error(t, e)
		_, e = shop.VerifyA9Payment(ctx, u, id)
		require.Error(t, e)
	}
	shop.a9.cfg.UnifiedCheckoutEnabled = false
	_, e = shop.PrepareA9Payment(ctx, 601, id)
	require.ErrorContains(t, e, "A9_UNIFIED_PAUSED")
	require.ErrorContains(t, shop.consumeA9WalletAttempt(ctx, 601, rec, time.Now().Unix()+30), "A9_UNIFIED_PAUSED")
	_, e = shop.GetA9Payment(ctx, 601, id)
	require.NoError(t, e)
	check("SELECT NOT wallet_attempted FROM a9_payments WHERE order_type='balance'")
	shop.a9.cfg.UnifiedCheckoutEnabled = true
	run("UPDATE a9_payment_settings SET enabled=FALSE")
	require.Error(t, shop.consumeA9WalletAttempt(ctx, 601, rec, time.Now().Unix()+30))
	_, e = shop.GetA9Payment(ctx, 601, id)
	require.NoError(t, e)
	require.Error(t, create(22, "balance"))
	check("SELECT NOT wallet_attempted FROM a9_payments WHERE order_type='balance'")
	run("UPDATE a9_payment_settings SET enabled=TRUE")
	require.NoError(t, shop.consumeA9WalletAttempt(ctx, 601, rec, time.Now().Unix()+30))
	run("UPDATE a9_payment_settings SET enabled=FALSE")
	require.Error(t, shop.consumeA9WalletAttempt(ctx, 601, rec, time.Now().Unix()+30))
	check("SELECT wallet_attempted FROM a9_payments WHERE order_type='balance'")
	shop.a9.cfg.UnifiedCheckoutEnabled = false
	// Duplicate evidence cannot fund a second target.
	settle := func(id int64, k int) error {
		key := func(n int) string { return fmt.Sprintf("%064x", n) }
		_, e := scanA9Payment(db.QueryRowContext(ctx, a9SettleSQL, id, key(k), "90", time.Now(), time.Now(), key(2), key(3), key(4), 7, 2))
		return e
	}
	require.NoError(t, settle(id, 1))
	var second int64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT id FROM a9_payments WHERE order_type='subscription'").Scan(&second))
	require.Error(t, settle(second, 7))
	check("SELECT count(*)=1 FROM a9_payments WHERE status='paid'")
	var claim time.Time
	require.NoError(t, db.QueryRowContext(ctx, a9ClaimPaidSQL, id, fmt.Sprintf("%064x", 1)).Scan(&claim))
	// Historic v2, no trusted snapshot. No new permission, no auto-fulfillment.
	run("UPDATE a9_payments SET quote_a9_raw=NULL,quote_cny_minor=NULL WHERE id=$1", second)
	review, e := scanA9Payment(db.QueryRowContext(ctx, a9SettleSQL, second, fmt.Sprintf("%064x", 9), "90", time.Now(), time.Now(), fmt.Sprintf("%064x", 11), fmt.Sprintf("%064x", 12), fmt.Sprintf("%064x", 13), 7, 2))
	require.NoError(t, e)
	require.Equal(t, "review", review.Status)
	check("SELECT status='review' AND last_error='A9_QUOTE_REVIEW' FROM a9_payments WHERE order_type='subscription'")
}

func TestA9R2CancelledStillChecksStrictReceipt(t *testing.T) {
	now := time.Now()
	r := &a9PaymentRecord{ID: 123, Status: "cancelled", PayerWallet: "0:" + strings.Repeat("a", 64), MerchantWallet: "0:" + strings.Repeat("b", 64), JettonMaster: "0:" + strings.Repeat("c", 64), CreatedAt: now.Add(-time.Hour), ExpiresAt: now, AmountA9Raw: 31}
	tr := a9.JettonTransfer{Source: r.PayerWallet, Destination: r.MerchantWallet, JettonMaster: r.JettonMaster, QueryID: "123", Amount: "31", TransactionLT: "111", TransactionNow: now.Unix(), TransactionHash: strings.Repeat("d", 64)}
	require.True(t, matchA9Transfer(r, tr).Matched)
	tr.TransactionNow += 121
	out := matchA9Transfer(r, tr)
	require.True(t, out.Matched)
	require.Equal(t, "A9_PAYMENT_LATE", out.ReviewReason)
	tr.Source = r.MerchantWallet
	require.False(t, matchA9Transfer(r, tr).Matched)
}
