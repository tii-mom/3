//go:build unit

package service

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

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

// Exercise preparation and pending verification without any network access.
type a9CheckoutTransport struct{}

func (a9CheckoutTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	var body string
	switch req.URL.Path {
	case "/jetton/wallets":
		body = fmt.Sprintf(`{"jetton_wallets":[{"address":"0:%064x"}]}`, 1)
	case "/jetton/transfers":
		body = `{"jetton_transfers":[]}`
	default:
		return nil, fmt.Errorf("unexpected A9 request %s", req.URL.Path)
	}
	return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
}

// Called from the external test package so the real repository/migrator can be used.
func CheckA9Checkout(t *testing.T, db *sql.DB, shop *ShopService, pay *PaymentService) {
	ctx, cancel := context.WithTimeout(context.Background(), 70*time.Second)
	defer cancel()
	shop.a9.client = a9.NewTonCenterClient("https://checkout.invalid", "")
	shop.a9.client.HTTP.Transport = a9CheckoutTransport{}
	shop.a9.cfg = A9RuntimeConfig{PaymentEnabled: true, Network: "testnet", ChainID: "-3", MerchantWalletRaw: "0:" + strings.Repeat("a", 64), JettonMasterRaw: "0:" + strings.Repeat("b", 64)}
	pay.configService = &PaymentConfigService{entClient: pay.entClient}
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
	// Both users are active and bound. A hidden option must also reject direct
	// creation, even with the feature enabled and a valid subscription plan.
	denyNew := func(uid int64) {
		t.Helper()
		require.False(t, pay.A9CheckoutInfo(ctx, cfg, uid).Enabled)
		for _, kind := range []string{"balance", "subscription"} {
			order, err := pay.CreateA9Order(ctx, CreateOrderRequest{UserID: uid, OrderType: kind, PlanID: 502, Amount: 9.99}, cfg)
			require.Nil(t, order)
			require.ErrorContains(t, err, "A9_UNIFIED_PAUSED")
		}
		check("SELECT count(*)=0 FROM payment_orders")
		check("SELECT count(*)=3 AND bool_and(order_type='shop' AND NOT wallet_attempted) FROM a9_payments")
	}
	shop.a9.cfg.unifiedCheckoutUserIDs = parseA9UnifiedCheckoutUserIDs("601")
	denyNew(601) // Main switch off.
	shop.a9.cfg.UnifiedCheckoutEnabled = true
	for _, list := range []string{"", "601,*", "602"} {
		shop.a9.cfg.unifiedCheckoutUserIDs = parseA9UnifiedCheckoutUserIDs(list)
		denyNew(601)
	}
	shop.a9.cfg.unifiedCheckoutUserIDs = parseA9UnifiedCheckoutUserIDs("601")
	denyNew(602)
	require.True(t, pay.A9CheckoutInfo(ctx, cfg, 601).Enabled)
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
	var second int64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT id FROM a9_payments WHERE order_type='subscription'").Scan(&second))
	denyPrepare := func() {
		t.Helper()
		for _, invoiceID := range []int64{id, second} {
			invoice, err := shop.loadA9Payment(ctx, invoiceID, 601)
			require.NoError(t, err)
			payload, err := shop.PrepareA9Payment(ctx, 601, invoiceID)
			require.Nil(t, payload)
			require.ErrorContains(t, err, "A9_UNIFIED_PAUSED")
			require.ErrorContains(t, shop.consumeA9WalletAttempt(ctx, 601, invoice, time.Now().Unix()+30), "A9_UNIFIED_PAUSED")
			view, err := shop.GetA9Payment(ctx, 601, invoiceID)
			require.NoError(t, err)
			require.False(t, view.WalletAttempted)
		}
		check("SELECT count(*)=2 AND bool_and(status='pending' AND NOT wallet_attempted) FROM a9_payments WHERE payment_order_id IS NOT NULL")
	}
	shop.a9.cfg.UnifiedCheckoutEnabled = false
	denyPrepare()
	shop.a9.cfg.UnifiedCheckoutEnabled = true
	shop.a9.cfg.unifiedCheckoutUserIDs = parseA9UnifiedCheckoutUserIDs("602")
	denyPrepare()
	// The original shop is outside the new rollout and must remain available.
	var shopInvoice int64
	require.NoError(t, db.QueryRowContext(ctx, "SELECT id FROM a9_payments WHERE shop_order_id=$1", so).Scan(&shopInvoice))
	prepared, e := shop.PrepareA9Payment(ctx, 601, shopInvoice)
	require.NoError(t, e)
	require.Equal(t, shopInvoice, prepared.InvoiceID)
	shop.a9.cfg.unifiedCheckoutUserIDs = parseA9UnifiedCheckoutUserIDs("601")
	run("UPDATE a9_payment_settings SET enabled=FALSE")
	require.Error(t, shop.consumeA9WalletAttempt(ctx, 601, rec, time.Now().Unix()+30))
	_, e = shop.GetA9Payment(ctx, 601, id)
	require.NoError(t, e)
	require.Error(t, create(22, "balance"))
	check("SELECT NOT wallet_attempted FROM a9_payments WHERE order_type='balance'")
	run("UPDATE a9_payment_settings SET enabled=TRUE")
	prepared, e = shop.PrepareA9Payment(ctx, 601, id)
	require.NoError(t, e)
	require.Equal(t, id, prepared.InvoiceID)
	run("UPDATE a9_payment_settings SET enabled=FALSE")
	require.Error(t, shop.consumeA9WalletAttempt(ctx, 601, rec, time.Now().Unix()+30))
	check("SELECT wallet_attempted FROM a9_payments WHERE order_type='balance'")
	// Removing a user after signing must not strand the outstanding payment.
	shop.a9.cfg.unifiedCheckoutUserIDs = parseA9UnifiedCheckoutUserIDs("602")
	view, e := shop.VerifyA9Payment(ctx, 601, id)
	require.NoError(t, e)
	require.True(t, view.WalletAttempted)
	require.Equal(t, "pending", view.Status)
	// Duplicate evidence cannot fund a second target.
	settle := func(id int64, k int) error {
		key := func(n int) string { return fmt.Sprintf("%064x", n) }
		_, e := scanA9Payment(db.QueryRowContext(ctx, a9SettleSQL, id, key(k), "90", time.Now(), time.Now(), key(2), key(3), key(4), 7, 2))
		return e
	}
	require.NoError(t, settle(id, 1))
	require.Error(t, settle(second, 7))
	check("SELECT count(*)=1 FROM a9_payments WHERE status='paid'")
	var claim time.Time
	require.NoError(t, db.QueryRowContext(ctx, a9ClaimPaidSQL, id, fmt.Sprintf("%064x", 1)).Scan(&claim))
	// Simulate recovery of an already recorded synthetic receipt. A retry after
	// the claim expires must credit the balance exactly once.
	run("UPDATE a9_payments SET last_checked_at=NOW()-interval '2 minutes' WHERE id=$1", id)
	verifyPaid := func(uid, invoiceID int64) {
		t.Helper()
		for range 2 {
			paid, err := shop.VerifyA9Payment(ctx, uid, invoiceID)
			require.NoError(t, err)
			require.Equal(t, "paid", paid.Status)
		}
	}
	verifyPaid(601, id)
	check("SELECT status='COMPLETED' FROM payment_orders WHERE user_id=601 AND order_type='balance'")
	check("SELECT balance=9.99 AND total_recharged=9.99 FROM users WHERE id=601")
	check("SELECT count(*)=1 AND sum(transferable_delta)=9.99 FROM user_credit_ledger WHERE user_id=601 AND entry_type='paid_recharge'")
	// Historic v2, no trusted snapshot. No new permission, no auto-fulfillment.
	run("UPDATE a9_payments SET quote_a9_raw=NULL,quote_cny_minor=NULL WHERE id=$1", second)
	review, e := scanA9Payment(db.QueryRowContext(ctx, a9SettleSQL, second, fmt.Sprintf("%064x", 9), "90", time.Now(), time.Now(), fmt.Sprintf("%064x", 11), fmt.Sprintf("%064x", 12), fmt.Sprintf("%064x", 13), 7, 2))
	require.NoError(t, e)
	require.Equal(t, "review", review.Status)
	check("SELECT status='review' AND last_error='A9_QUOTE_REVIEW' FROM a9_payments WHERE order_type='subscription'")
	// Account 602 can now prepare a subscription. Pause before its receipt
	// arrives and make sure repeated verification grants just one term.
	run("UPDATE a9_payment_settings SET enabled=TRUE")
	sub, e := pay.CreateA9Order(ctx, CreateOrderRequest{UserID: 602, OrderType: "subscription", PlanID: 502, Amount: 19.99}, cfg)
	require.NoError(t, e)
	require.NotNil(t, sub.A9Payment)
	subID := sub.A9Payment.ID
	prepared, e = shop.PrepareA9Payment(ctx, 602, subID)
	require.NoError(t, e)
	require.Equal(t, subID, prepared.InvoiceID)
	shop.a9.cfg.UnifiedCheckoutEnabled = false
	require.False(t, pay.A9CheckoutInfo(ctx, cfg, 602).Enabled)
	_, e = scanA9Payment(db.QueryRowContext(ctx, a9SettleSQL, subID, fmt.Sprintf("%064x", 21), "91", time.Now(), time.Now(), fmt.Sprintf("%064x", 22), fmt.Sprintf("%064x", 23), fmt.Sprintf("%064x", 24), 8, 2))
	require.NoError(t, e)
	verifyPaid(602, subID)
	check("SELECT status='COMPLETED' FROM payment_orders WHERE user_id=602 AND order_type='subscription'")
	check("SELECT count(*)=1 AND bool_and(status='active' AND expires_at=starts_at+interval '30 days') FROM user_subscriptions WHERE user_id=602 AND group_id=501")
	check("SELECT count(*)=0 FROM user_subscriptions WHERE user_id=601")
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
