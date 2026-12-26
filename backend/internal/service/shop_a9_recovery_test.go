package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
	_ "modernc.org/sqlite"
)

// Exercise the application's SQL predicates on synthetic rows. This adapter
// translates only dialect details; SQLite does not test PostgreSQL row locks.
func a9LocalSQL(query string) string {
	q := strings.NewReplacer(
		"UPDATE a9_payments a SET", "UPDATE a9_payments AS a SET",
		"$2::timestamptz - INTERVAL '24 hours'", "$2 - 86400",
		"NOW() - INTERVAL '15 seconds'", "100000 - 15",
		"NOW() - INTERVAL '1 minute'", "100000 - 60",
		"NOW()+INTERVAL '15 seconds'", "100000 + 15",
		"NOW()", "100000",
		"clock_timestamp()+INTERVAL '35 seconds'", "100000 + 35",
		"clock_timestamp()", "100000",
		"to_timestamp($3)", "$3",
		" FOR UPDATE OF a SKIP LOCKED", "", " FOR SHARE", "",
		"RETURNING a.id, a.next_reconcile_at", "RETURNING id",
	).Replace(query)
	return regexp.MustCompile(`\$([0-9]+)`).ReplaceAllString(q, "?$1")
}

func a9LocalLedger(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	require.NoError(t, err)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
CREATE TABLE a9_payments (
 id INTEGER PRIMARY KEY, tenant_id INTEGER DEFAULT 1, user_id INTEGER DEFAULT 5,
 network TEXT DEFAULT 'testnet', payer_wallet TEXT DEFAULT 'payer', jetton_master TEXT DEFAULT 'master',
 merchant_wallet TEXT DEFAULT 'merchant', amount_a9_raw INTEGER DEFAULT 31, payment_memo TEXT DEFAULT 'memo',
 created_at INTEGER DEFAULT 100, expires_at INTEGER DEFAULT 100300, updated_at INTEGER,
 order_type TEXT DEFAULT 'shop', order_no TEXT DEFAULT 'order', shop_order_id INTEGER, payment_order_id INTEGER,
 status TEXT DEFAULT 'pending', wallet_attempted BOOLEAN NOT NULL DEFAULT TRUE,
 tx_hash TEXT, tx_lt TEXT, recipient_tx_hash TEXT, message_hash TEXT, trace_id TEXT, mc_block_seqno INTEGER,
 paid_at INTEGER, verification_version INTEGER DEFAULT 0, last_checked_at INTEGER, next_reconcile_at INTEGER,
 quote_cny_minor INTEGER DEFAULT 100, quote_a9_raw INTEGER DEFAULT 31,last_error TEXT DEFAULT ''
);
CREATE TABLE shop_orders (id INTEGER PRIMARY KEY, tenant_id INTEGER DEFAULT 1, user_id INTEGER DEFAULT 5,
 snapshot_price_cny_minor INTEGER DEFAULT 100, order_no TEXT DEFAULT 'order', payment_order_id INTEGER, status TEXT DEFAULT 'pending',
 fulfillment_status TEXT DEFAULT 'pending', updated_at INTEGER);
CREATE TABLE payment_orders (id INTEGER PRIMARY KEY, user_id INTEGER DEFAULT 5, out_trade_no TEXT DEFAULT 'order',
 pay_amount INTEGER DEFAULT 1,payment_type TEXT DEFAULT 'a9', order_type TEXT, status TEXT DEFAULT 'PENDING', payment_trade_no TEXT DEFAULT '', updated_at INTEGER);
CREATE TABLE a9_payment_settings (tenant_id INTEGER, enabled BOOLEAN); INSERT INTO a9_payment_settings VALUES(1,TRUE);
CREATE TABLE a9_wallet_bindings (user_id INTEGER, network TEXT, wallet_address TEXT);
INSERT INTO a9_wallet_bindings VALUES(5,'testnet','payer');
INSERT INTO shop_orders(id) VALUES (42);
INSERT INTO a9_payments(id,shop_order_id,wallet_attempted) VALUES(7,42,FALSE);`)
	require.NoError(t, err)
	return db
}

func a9ExecRows(t *testing.T, db *sql.DB, q string, args ...any) int64 {
	t.Helper()
	r, err := db.Exec(a9LocalSQL(q), args...)
	require.NoError(t, err)
	n, err := r.RowsAffected()
	require.NoError(t, err)
	return n
}

func a9LocalReceipt(t *testing.T, db *sql.DB) string {
	t.Helper()
	var status string
	err := db.QueryRow(a9LocalSQL(strings.Split(a9SettleSQL, "RETURNING")[0]+" RETURNING status"),
		7, "sender", "lt", 97, 100000, "recipient", "message", "trace", 8, 2).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "unchanged"
	}
	require.NoError(t, err)
	return status
}

func a9QueuedIDs(t *testing.T, db *sql.DB) []int {
	t.Helper()
	rows, err := db.Query(a9LocalSQL(a9ReconcileBatchSQL))
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var ids []int
	for rows.Next() {
		var id int
		require.NoError(t, rows.Scan(&id))
		ids = append(ids, id)
	}
	require.NoError(t, rows.Err())
	return ids
}

func TestA9R1AttemptIsOneWay(t *testing.T) {
	db := a9LocalLedger(t)
	q := a9LocalSQL(a9ConsumeAttemptSQL)
	attempt := func(id, owner, until int64) (int64, error) {
		r, err := db.Exec(q, id, owner, until, "testnet", "payer", "master", "merchant", 31, "memo")
		if err != nil {
			return 0, err
		}
		return r.RowsAffected()
	}
	a9ExecRows(t, db, "INSERT INTO a9_payments(id, shop_order_id) VALUES (8,42)")
	for _, a := range [][3]int64{{8, 5, 100200}, {7, 6, 100200}, {7, 5, 100000}, {7, 5, 100301}} {
		n, err := attempt(a[0], a[1], a[2])
		require.NoError(t, err)
		require.Zero(t, n)
	}
	a9ExecRows(t, db, `UPDATE a9_wallet_bindings SET wallet_address='changed'`)
	n, err := attempt(7, 5, 100200)
	require.NoError(t, err)
	require.Zero(t, n)
	a9ExecRows(t, db, `UPDATE a9_wallet_bindings SET wallet_address='payer'`)

	var wg sync.WaitGroup
	results := make([]int64, 20)
	errs := make([]error, len(results))
	for i := range results {
		wg.Add(1)
		go func() { defer wg.Done(); results[i], errs[i] = attempt(7, 5, 100200) }()
	}
	wg.Wait()
	var total int64
	for i, n := range results {
		require.NoError(t, errs[i])
		total += n
	}
	require.Equal(t, int64(1), total)
	a9ExecRows(t, db, `UPDATE a9_payments SET last_checked_at=100101,last_error='' WHERE id=7`)
	n, err = attempt(7, 5, 100200)
	require.NoError(t, err)
	require.Zero(t, n)
	for _, attempted := range []bool{true, false} {
		r := a9PaymentRecord{WalletAttempted: attempted}
		data, err := json.Marshal(r.view())
		require.NoError(t, err)
		require.Contains(t, string(data), fmt.Sprintf(`"wallet_attempted":%v`, attempted))
	}
}

func TestA9R1InterruptedFulfillment(t *testing.T) {
	for _, kind := range []string{"shop", "balance", "subscription"} {
		t.Run(kind, func(t *testing.T) {
			db := a9LocalLedger(t)
			if kind != "shop" {
				a9ExecRows(t, db, `INSERT INTO payment_orders(id,order_type) VALUES (43,$1)`, kind)
				a9ExecRows(t, db, `UPDATE a9_payments SET shop_order_id=NULL,payment_order_id=43,order_type=$1`, kind)
			}
			require.Equal(t, "paid", a9LocalReceipt(t, db))
			require.Equal(t, "unchanged", a9LocalReceipt(t, db))
			// Crash after the durable receipt and before last_error is populated.
			require.Equal(t, []int{7}, a9QueuedIDs(t, db))
			claim := func() bool {
				var stamp int
				err := db.QueryRow(a9LocalSQL(a9ClaimPaidSQL), 7, "sender").Scan(&stamp)
				if errors.Is(err, sql.ErrNoRows) {
					return false
				}
				require.NoError(t, err)
				return true
			}
			require.True(t, claim())
			require.False(t, claim())
			// An interrupted dispatch can be reclaimed after cooldown.
			a9ExecRows(t, db, "UPDATE a9_payments SET last_checked_at=99900,next_reconcile_at=99900")
			require.True(t, claim())
			a9ExecRows(t, db, "UPDATE a9_payments SET last_checked_at=99900")
			if kind == "shop" {
				a9ExecRows(t, db, "UPDATE shop_orders SET status='paid'")
				require.False(t, claim(), "virtual manual-delivery handoff")
				a9ExecRows(t, db, "UPDATE shop_orders SET status='fulfilled', fulfillment_status='fulfilled'")
			} else {
				for _, status := range []string{"PAID", "RECHARGING", "FAILED"} {
					a9ExecRows(t, db, "UPDATE payment_orders SET status=$1,payment_trade_no='other'", status)
					require.False(t, claim())
					a9ExecRows(t, db, "UPDATE payment_orders SET payment_trade_no='sender'")
					require.True(t, claim())
					a9ExecRows(t, db, "UPDATE a9_payments SET last_checked_at=99900")
				}
				for _, status := range []string{"REFUND_REQUESTED", "REFUNDING", "REFUNDED", "CANCELLED", "COMPLETED"} {
					a9ExecRows(t, db, "UPDATE payment_orders SET status=$1", status)
					require.False(t, claim())
				}
			}
			a9ExecRows(t, db, "UPDATE a9_payments SET last_error='stale'")
			require.False(t, claim())
			require.Empty(t, a9QueuedIDs(t, db))
		})
	}
}

func TestA9R1NoGrantWithoutMatchingProofAndTarget(t *testing.T) {
	for name, sqlChange := range map[string]string{
		"legacy receipt": "UPDATE a9_payments SET verification_version=0",
		"no recipient":   "UPDATE a9_payments SET recipient_tx_hash=NULL",
		"no block":       "UPDATE a9_payments SET mc_block_seqno=0",
		"wrong owner":    "UPDATE shop_orders SET user_id=6",
		"wrong tenant":   "UPDATE shop_orders SET tenant_id=2",
		"other order":    "UPDATE shop_orders SET order_no='other'",
		"cancelled":      "UPDATE shop_orders SET status='cancelled'",
	} {
		t.Run(name, func(t *testing.T) {
			db := a9LocalLedger(t)
			require.Equal(t, "paid", a9LocalReceipt(t, db))
			a9ExecRows(t, db, sqlChange)
			require.Empty(t, a9QueuedIDs(t, db))
		})
	}
}

func TestA9R1CancelAndSettlementBothOrders(t *testing.T) {
	for _, first := range []string{"cancel", "settle"} {
		t.Run(first, func(t *testing.T) {
			db := a9LocalLedger(t)
			a9ExecRows(t, db, "UPDATE a9_payments SET status='expired', expires_at=1000")
			require.Zero(t, a9ExecRows(t, db, a9CancelInvoiceSQL, 7, 87400))
			if first == "cancel" {
				require.Equal(t, int64(1), a9ExecRows(t, db, a9CancelInvoiceSQL, 7, 100000))
				require.Equal(t, int64(1), a9ExecRows(t, db, a9CancelShopSQL, 42, 100000, 5, "order"))
				require.Equal(t, "review", a9LocalReceipt(t, db))
				require.Empty(t, a9QueuedIDs(t, db))
				var reason, hash, status string
				require.NoError(t, db.QueryRow(`SELECT a.last_error,a.tx_hash,s.status FROM a9_payments a JOIN shop_orders s ON s.id=a.shop_order_id`).Scan(&reason, &hash, &status))
				require.Equal(t, "A9_VERIFIED_AFTER_CANCELLATION", reason)
				require.Equal(t, "sender", hash)
				require.Equal(t, "cancelled", status)
			} else {
				require.Equal(t, "paid", a9LocalReceipt(t, db))
				require.Zero(t, a9ExecRows(t, db, a9CancelInvoiceSQL, 7, 100000))
				require.Equal(t, []int{7}, a9QueuedIDs(t, db))
			}
		})
	}
}

func TestA9R1CancelRollback(t *testing.T) {
	for _, tc := range []struct {
		name        string
		invoiceRows int64
		kind        string
	}{
		{"settled by concurrent verifier", 0, "shop"},
		{"shop order changed", 1, "shop"},
		{"refund in progress", 1, "balance"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherEqual))
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			s := ShopService{db: db}
			r := a9PaymentRecord{ID: 7, UserID: 5, OrderNo: "order", OrderType: tc.kind, Status: "expired"}
			now := time.Now()
			mock.ExpectBegin()
			mock.ExpectExec(a9CancelInvoiceSQL).WithArgs(7, now).WillReturnResult(sqlmock.NewResult(0, tc.invoiceRows))
			if tc.kind == "shop" {
				r.ShopOrderID = sql.NullInt64{Int64: 42, Valid: true}
				if tc.invoiceRows > 0 {
					mock.ExpectExec(a9CancelShopSQL).WithArgs(42, now, 5, "order").WillReturnResult(sqlmock.NewResult(0, 0))
				}
			} else {
				r.PaymentOrderID = sql.NullInt64{Int64: 43, Valid: true}
				mock.ExpectExec(a9ExpireOrderSQL).WithArgs(43, now, 5, "order", tc.kind).WillReturnResult(sqlmock.NewResult(0, 0))
			}
			mock.ExpectRollback()
			if tc.invoiceRows == 0 {
				mock.ExpectQuery("SELECT " + a9PaymentSelectColumns + " FROM a9_payments WHERE id = $1").WithArgs(7).WillReturnError(errors.New("original record read"))
			}
			_, err = s.cancelExpiredA9Payment(context.Background(), &r, now)
			require.Error(t, err)
			if tc.invoiceRows == 0 {
				require.ErrorContains(t, err, "original record read")
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestA9R1QueueRotation(t *testing.T) {
	for _, size := range []int{26, 51, 501} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			db := a9LocalLedger(t)
			for id := 1; id <= size; id++ {
				if id != 7 {
					a9ExecRows(t, db, "INSERT INTO a9_payments(id) VALUES ($1)", id)
				}
			}
			seen := map[int]bool{}
			for batch := 0; batch < (size+24)/25; batch++ {
				ids := a9QueuedIDs(t, db)
				require.NotEmpty(t, ids)
				require.LessOrEqual(t, len(ids), 25)
				// A final partial batch may already revisit cooled-down rows. Every
				// batch must first include all outstanding IDs up to its capacity.
				remaining := min(25, size-len(seen))
				fresh := 0
				for _, id := range ids {
					if !seen[id] {
						fresh++
					}
					seen[id] = true
				}
				require.Equal(t, remaining, fresh)
				// No successful scan is recorded; the reservation alone rotates the queue.
				a9ExecRows(t, db, "UPDATE a9_payments SET next_reconcile_at=99999 WHERE next_reconcile_at IS NOT NULL")
			}
			require.Len(t, seen, size)
		})
	}
}

func a9ReceiptRowsForTest(state string, when time.Time) *sqlmock.Rows {
	return sqlmock.NewRows(strings.Fields("id tenant_id shop_order_id order_no user_id network jetton_master merchant_wallet payer_wallet payment_memo amount_a9_raw status tx_hash tx_lt paid_at expires_at last_checked_at last_error created_at payment_order_id order_type wallet_attempted")).
		AddRow(7, 1, 42, "order", 5, "testnet", "master", "merchant", "payer", "memo", 31, state, "sender", "lt", when, when.Add(time.Hour), nil, "", when, nil, "shop", true)
}

func TestA9R1RecheckNeverReissuesPayload(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	s := ShopService{db: db}
	for range 2 {
		mock.ExpectQuery("SELECT .* FROM a9_payments WHERE id").WithArgs(7, 5).WillReturnRows(a9ReceiptRowsForTest("pending", time.Now()))
	}
	paid, err := s.GetA9Payment(context.Background(), 5, 7)
	require.NoError(t, err)
	require.True(t, paid.WalletAttempted)
	payload, err := s.PrepareA9Payment(context.Background(), 5, 7)
	require.Nil(t, payload)
	require.ErrorContains(t, err, "wallet attempt unavailable")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestA9R1ShopGetsOneStockMutationAfterCrash(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	s := ShopService{db: db}
	stamp := time.Now().UTC().Truncate(time.Microsecond)
	r := a9PaymentRecord{ID: 7, UserID: 5, OrderNo: "order", OrderType: "shop", Status: "paid", TxHash: "sender", ShopOrderID: sql.NullInt64{Int64: 42, Valid: true}}
	// The strict receipt was committed before process exit. There is no last_error.
	mock.ExpectQuery(regexp.QuoteMeta(a9ClaimPaidSQL)).WithArgs(7, "sender").
		WillReturnRows(sqlmock.NewRows([]string{"last_checked_at"}).AddRow(stamp))
	mock.ExpectBegin()
	mock.ExpectQuery("SELECT id, user_id, product_id, payment_order_id, status, .* FOR UPDATE").WithArgs(42).
		WillReturnRows(sqlmock.NewRows(strings.Fields("id user_id product_id payment_order_id status fulfillment_status commission_status snapshot_name snapshot_description snapshot_image_url snapshot_product_type snapshot_price_cny_minor wallet_applied_cny_minor payable_cny_minor snapshot_grant_usd_amount snapshot_commission_bps fulfillment_note paid_at")).
			AddRow(42, 5, 71, nil, "pending", "pending", "none", "demo", "demo", "", ShopProductTypeVirtual, 100, 0, 100, "0", 0, "", nil))
	mock.ExpectQuery("SELECT a.id FROM a9_payments a JOIN shop_orders s .* FOR SHARE OF a").WithArgs(7, "sender", 42).
		WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(7))
	mock.ExpectExec("UPDATE shop_orders SET commission_status").WithArgs(42).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE shop_products SET stock_quantity").WithArgs(71).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec("UPDATE shop_orders SET status = 'paid'").WithArgs(42, sqlmock.AnyArg()).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()
	mock.ExpectExec("UPDATE a9_payments SET last_error").WithArgs(7, "sender", stamp, "").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery("SELECT .* FROM a9_payments WHERE id").WithArgs(7).WillReturnRows(a9ReceiptRowsForTest("paid", stamp))
	// A second verify cannot claim the now handed-off order.
	mock.ExpectQuery(regexp.QuoteMeta(a9ClaimPaidSQL)).WithArgs(7, "sender").
		WillReturnRows(sqlmock.NewRows([]string{"last_checked_at"}))
	mock.ExpectQuery("SELECT .* FROM a9_payments WHERE id").WithArgs(7).WillReturnRows(a9ReceiptRowsForTest("paid", stamp))
	for range 2 {
		rec, err := s.reconcileA9Payment(context.Background(), &r, stamp)
		require.NoError(t, err)
		require.Equal(t, "paid", rec.Status)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestA9R1ScanReservationFencing(t *testing.T) {
	db := a9LocalLedger(t)
	require.Equal(t, []int{7}, a9QueuedIDs(t, db))
	q := a9LocalSQL(a9BeginScanSQL)
	var until int
	require.ErrorIs(t, db.QueryRow(q, 7, 99999).Scan(&until), sql.ErrNoRows)
	require.NoError(t, db.QueryRow(q, 7, 100015).Scan(&until))
	require.Equal(t, 100035, until)
	require.ErrorIs(t, db.QueryRow(q, 7, 100015).Scan(&until), sql.ErrNoRows)
	require.Empty(t, a9QueuedIDs(t, db))
}
