package service

// Optional integration test. Run as a non-root user with PostgreSQL 18's
// initdb/pg_ctl on PATH, using the repository toolchain and no application
// credentials. Example: A9_R1_EPHEMERAL_PG18=1 go test -count=1 -run
// '^TestA9R1Postgres18$' ./internal/service
// Never accepts a server URL or DSN. It creates a private cluster listening
// only on a fresh Unix socket, a disposable database and synthetic orders.

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func a9IsolatedPG18(t *testing.T) *sql.DB {
	t.Helper()
	if os.Getenv("A9_R1_EPHEMERAL_PG18") != "1" {
		t.Skip("requires an explicitly enabled, disposable PostgreSQL 18 cluster")
	}
	dir, err := os.MkdirTemp("", "paypg-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	require.Regexp(t, "^/[a-zA-Z0-9._/-]+$", dir)
	require.Less(t, len(dir), 83)
	data := filepath.Join(dir, "data")
	run := func(program string, args ...string) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, program, args...)
		cmd.Dir = dir
		cmd.Env = []string{"HOME=" + dir, "LC_ALL=C", "PATH=" + os.Getenv("PATH")}
		out, err := cmd.CombinedOutput()
		require.NoError(t, err, "%s: %s", program, out)
		if len(args) == 1 && args[0] == "--version" {
			require.Contains(t, string(out), "PostgreSQL) 18.")
		}
	}
	run("initdb", "--version")
	run("pg_ctl", "--version")
	run("initdb", "-D", data, "--no-locale", "--encoding=UTF8", "--auth-host=reject", "--auth-local=trust", "-U", "lab")
	run("pg_ctl", "-w", "-D", data, "-l", filepath.Join(dir, "server.log"), "-o", "-c listen_addresses='' -c unix_socket_directories="+dir, "start")
	t.Cleanup(func() { run("pg_ctl", "-w", "-D", data, "-m", "fast", "stop") })
	connect := func(database string) *sql.DB {
		db, err := sql.Open("postgres", "host="+dir+" port=5432 dbname="+database+" user=lab sslmode=disable connect_timeout=3")
		require.NoError(t, err)
		t.Cleanup(func() { _ = db.Close() })
		var socket string
		require.NoError(t, db.QueryRow("SHOW unix_socket_directories").Scan(&socket))
		require.Equal(t, dir, socket)
		var listen string
		require.NoError(t, db.QueryRow("SHOW listen_addresses").Scan(&listen))
		require.Empty(t, listen)
		return db
	}
	_, err = connect("postgres").Exec("CREATE DATABASE a9_r1_only")
	require.NoError(t, err)
	return connect("a9_r1_only")
}

func TestA9R1Postgres18(t *testing.T) {
	db := a9IsolatedPG18(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	execSQL := func(query string, args ...any) {
		_, err := db.ExecContext(ctx, query, args...)
		require.NoError(t, err)
	}
	execSQL(`
CREATE TABLE users (id BIGINT PRIMARY KEY);
CREATE TABLE saas_tenants (id BIGINT PRIMARY KEY);
CREATE TABLE shop_products (id BIGINT PRIMARY KEY);
CREATE TABLE shop_orders (id BIGINT PRIMARY KEY, user_id BIGINT, tenant_id BIGINT,
  order_no TEXT, snapshot_price_cny_minor BIGINT DEFAULT 100, payment_order_id BIGINT, status TEXT DEFAULT 'pending',
  fulfillment_status TEXT DEFAULT 'pending', updated_at TIMESTAMPTZ);
CREATE TABLE payment_orders (id BIGINT PRIMARY KEY, user_id BIGINT, payment_type TEXT,
  pay_amount NUMERIC DEFAULT 1,order_type TEXT, out_trade_no TEXT, status TEXT, payment_trade_no TEXT, updated_at TIMESTAMPTZ);
INSERT INTO users VALUES(5);
INSERT INTO saas_tenants VALUES(1);
INSERT INTO shop_orders(id,user_id,tenant_id,order_no)
  SELECT id,5,1,'order-'||id FROM generate_series(1,100) id;`)
	migrate := func(name string) {
		buf, err := migrations.FS.ReadFile(name + ".sql")
		require.NoError(t, err)
		execSQL(string(buf))
	}
	migrate("217_a9_wallet_token_payment")
	migrate("218_a9_strict_finality_evidence")
	migrate("219_a9_universal_payment_invoices")
	execSQL(`INSERT INTO a9_wallet_bindings(user_id,wallet_address,network,public_key_hex)
VALUES(5,repeat('p',66),'testnet',repeat('k',64));
INSERT INTO a9_payments(id,shop_order_id,order_no,user_id,network,jetton_master,merchant_wallet,payer_wallet,
payment_memo,amount_a9_raw,expires_at)
SELECT id,id,order_no,5,'testnet',repeat('j',66),repeat('m',66),repeat('p',66),
'memo-'||id,31,NOW()+INTERVAL '10 minutes' FROM shop_orders WHERE id=1;`)
	for range 2 {
		migrate("220_a9_once_and_reconcile")
	}
	execSQL(`INSERT INTO a9_payments(id,shop_order_id,order_no,user_id,network,jetton_master,merchant_wallet,payer_wallet,
payment_memo,amount_a9_raw,expires_at,wallet_attempted)
SELECT id,id,order_no,5,'testnet',repeat('j',66),repeat('m',66),repeat('p',66),
'memo-'||id,31,NOW()+INTERVAL '10 minutes',FALSE FROM shop_orders WHERE id>1;`)
	migrate("221_a9_invoice_quote")
	execSQL("UPDATE a9_payments SET quote_a9_raw=31,quote_cny_minor=100 WHERE id>1")
	s := ShopService{db: db}
	invoice := func(id int64) *a9PaymentRecord {
		r, err := s.loadA9Payment(ctx, id, 5)
		require.NoError(t, err)
		return r
	}
	require.True(t, invoice(1).WalletAttempted)
	r := invoice(2)
	require.False(t, r.WalletAttempted)
	const n = 12
	var wg sync.WaitGroup
	results := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = s.consumeA9WalletAttempt(ctx, 5, r, time.Now().Add(time.Minute).Unix())
		}()
	}
	wg.Wait()
	issued := 0
	for _, err := range results {
		if err == nil {
			issued++
		} else {
			require.ErrorContains(t, err, "wallet attempt unavailable")
		}
	}
	require.Equal(t, 1, issued)
	require.True(t, invoice(2).WalletAttempted)
	// Independent connections compete for the same 50 oldest eligible rows.
	var batches [2][]int64
	var failures [2]error
	for i := range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rows, err := db.QueryContext(ctx, a9ReconcileBatchSQL)
			if err != nil {
				failures[i] = err
				return
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var id int64
				var due time.Time
				if err := rows.Scan(&id, &due); err != nil {
					failures[i] = err
					return
				}
				batches[i] = append(batches[i], id)
			}
			failures[i] = rows.Err()
		}()
	}
	wg.Wait()
	seen := map[int64]bool{}
	for i, batch := range batches {
		require.NoError(t, failures[i])
		require.Len(t, batch, 25)
		for _, id := range batch {
			require.False(t, seen[id])
			seen[id] = true
		}
	}
	// Use unique synthetic proof fields, with strict version and both hashes.
	settle := func(id int64) error {
		key := func(kind int) string { return fmt.Sprintf("%064x", id*10+int64(kind)) }
		_, err := scanA9Payment(db.QueryRowContext(ctx, a9SettleSQL, id, key(1), "100", time.Now(), time.Now(), key(2), key(3), key(4), 8, 2))
		return err
	}
	require.NoError(t, settle(2))
	paid := invoice(2)
	require.Equal(t, "paid", paid.Status)
	require.Empty(t, paid.LastError)
	require.ErrorIs(t, settle(2), sql.ErrNoRows)
	// One claim across simultaneous recoveries. Do not synthesize real credits.
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var stamp time.Time
			results[i] = db.QueryRowContext(ctx, a9ClaimPaidSQL, 2, paid.TxHash).Scan(&stamp)
		}()
	}
	wg.Wait()
	winners := 0
	for _, err := range results {
		if err == nil {
			winners++
		} else {
			require.ErrorIs(t, err, sql.ErrNoRows)
		}
	}
	require.Equal(t, 1, winners)
	execSQL("UPDATE a9_payments SET last_checked_at=NOW()-INTERVAL '2 minutes' WHERE id=2")
	var stamp time.Time
	require.NoError(t, db.QueryRowContext(ctx, a9ClaimPaidSQL, 2, paid.TxHash).Scan(&stamp))
	execSQL("UPDATE shop_orders SET status='paid' WHERE id=2")
	execSQL("UPDATE a9_payments SET last_checked_at=NOW()-INTERVAL '2 minutes' WHERE id=2")
	require.ErrorIs(t, db.QueryRowContext(ctx, a9ClaimPaidSQL, 2, paid.TxHash).Scan(&stamp), sql.ErrNoRows)

	// Settlement first, cancellation first, and a concurrent attempt.
	execSQL("UPDATE a9_payments SET status='expired',expires_at=NOW()-INTERVAL '25 hours' WHERE id IN (3,4,5,6)")
	stale := invoice(3)
	require.NoError(t, settle(3))
	got, err := s.cancelExpiredA9Payment(ctx, stale, time.Now())
	require.NoError(t, err)
	require.Equal(t, "paid", got.Status)
	got, err = s.cancelExpiredA9Payment(ctx, invoice(4), time.Now())
	require.NoError(t, err)
	require.Equal(t, "cancelled", got.Status)
	require.NoError(t, settle(4))
	require.Equal(t, "review", invoice(4).Status)
	require.NotEmpty(t, invoice(4).TxHash)
	execSQL("UPDATE shop_orders SET status='fulfilled',fulfillment_status='fulfilled' WHERE id=5")
	_, err = s.cancelExpiredA9Payment(ctx, invoice(5), time.Now())
	require.Error(t, err)
	require.Equal(t, "expired", invoice(5).Status)
	race := invoice(6)
	wg.Add(2)
	go func() { defer wg.Done(); results[0] = settle(6) }()
	go func() { defer wg.Done(); _, results[1] = s.cancelExpiredA9Payment(ctx, race, time.Now()) }()
	wg.Wait()
	require.NoError(t, results[0])
	require.NoError(t, results[1])
	for _, id := range []int64{3, 4, 6} {
		var target string
		require.NoError(t, db.QueryRowContext(ctx, "SELECT status FROM shop_orders WHERE id=$1", id).Scan(&target))
		after := invoice(id)
		require.NotEmpty(t, after.TxHash)
		require.Contains(t, []string{"paid/pending", "review/cancelled"}, after.Status+"/"+target)
	}

	// A unified target already expired by the ordinary order worker may be
	// reconciled, but a refund or completed order is never reactivated.
	for k, kind := range []string{"balance", "subscription"} {
		id := int64(101 + k)
		number := fmt.Sprintf("order-%d", id)
		execSQL("INSERT INTO payment_orders(id,user_id,payment_type,order_type,out_trade_no,status) VALUES($1,5,'a9',$2,$3,'EXPIRED')", id, kind, number)
		execSQL(`INSERT INTO a9_payments(id,payment_order_id,order_no,user_id,network,jetton_master,merchant_wallet,payer_wallet,
payment_memo,amount_a9_raw,expires_at,wallet_attempted,order_type,status)
VALUES($1,$1,$2,5,'testnet',repeat('j',66),repeat('m',66),repeat('p',66),$2,31,NOW()-INTERVAL '25 hours',TRUE,$3,'expired')`, id, number, kind)
		execSQL("UPDATE a9_payments SET quote_a9_raw=31,quote_cny_minor=100 WHERE id=$1", id)
		if kind == "subscription" {
			status, err := s.cancelExpiredA9Payment(ctx, invoice(id), time.Now())
			require.NoError(t, err)
			require.Equal(t, "cancelled", status.Status)
			continue
		}
		require.NoError(t, settle(id))
		hash := invoice(id).TxHash
		require.NoError(t, db.QueryRowContext(ctx, a9ClaimPaidSQL, id, hash).Scan(&stamp))
		execSQL("UPDATE a9_payments SET last_checked_at=NOW()-INTERVAL '2 minutes' WHERE id=$1", id)
		for _, stage := range []string{"REFUNDING", "REFUNDED", "COMPLETED"} {
			execSQL("UPDATE payment_orders SET status=$2 WHERE id=$1", id, stage)
			require.ErrorIs(t, db.QueryRowContext(ctx, a9ClaimPaidSQL, id, hash).Scan(&stamp), sql.ErrNoRows)
		}
	}
	t.Run("USDT reference preserves product and invoice amounts", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `
CREATE TABLE settings (key VARCHAR(100) NOT NULL UNIQUE, value TEXT NOT NULL, updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW());
UPDATE a9_payment_settings SET cny_per_a9 = 0.03 WHERE tenant_id = 1;`)
		require.NoError(t, err)
		svc := &ShopService{db: db}
		r, err := svc.GetA9Reference(ctx)
		require.NoError(t, err)
		require.Empty(t, r.USDTPerA9)
		override := int64(550000000000)
		for _, value := range []string{"0.000001234567", "0.1", ""} {
			_, err := svc.SetA9Reference(ctx, value)
			require.NoError(t, err)
			got, err := svc.GetA9Reference(ctx)
			require.NoError(t, err)
			require.Equal(t, value, got.USDTPerA9)
			products := []ShopProduct{{PriceCNYMinor: 100}, {PriceCNYMinor: 100, PriceA9OverrideRaw: &override}}
			require.NoError(t, svc.decorateShopProductsA9(ctx, products))
			require.Equal(t, int64(33340000000), products[0].PriceA9Raw)
			require.Equal(t, override, products[1].PriceA9Raw)
			var unchanged bool
			require.NoError(t, db.QueryRowContext(ctx, `
SELECT amount_a9_raw=31 AND quote_a9_raw=31 AND quote_cny_minor=100 FROM a9_payments WHERE id=99`).Scan(&unchanged))
			require.True(t, unchanged)
		}
	})
}

func TestA9R2RealQueuePostgres18(t *testing.T) {
	db := a9IsolatedPG18(t)
	exec := func(q string, args ...any) { t.Helper(); _, err := db.Exec(q, args...); require.NoError(t, err) }
	exec(`CREATE TABLE a9_payments(id bigint primary key,tenant_id bigint,user_id bigint,order_type text,order_no text,shop_order_id bigint,payment_order_id bigint,
 status text,verification_version int,tx_hash text,tx_lt text,paid_at timestamptz,recipient_tx_hash text,message_hash text,trace_id text,mc_block_seqno bigint,amount_a9_raw bigint,quote_a9_raw bigint,quote_cny_minor bigint,last_checked_at timestamptz,
 next_reconcile_at timestamptz,created_at timestamptz,last_error text);
 CREATE TABLE shop_orders(id bigint,tenant_id bigint,user_id bigint,order_no text,status text,payment_order_id bigint,fulfillment_status text);
 CREATE TABLE payment_orders(id bigint,user_id bigint,out_trade_no text,payment_type text,order_type text,status text,payment_trade_no text);`)
	t.Run("late-receipts-and-current-payments", func(t *testing.T) {
		exec(`INSERT INTO a9_payments(id,created_at,status)
              SELECT i,now()-interval '2 hours', 'cancelled' FROM generate_series(1,4999)i;
              INSERT INTO a9_payments(id,created_at,status)
              SELECT i,now()-interval '1 minute','pending' FROM generate_series(5000,5020)i;`)
		svc := &ShopService{db: db}
		ctx := context.Background()
		var live, late int64
		for slot := range 25 {
			id, _, err := svc.reserveA9Job(ctx, slot)
			require.NoError(t, err)
			if slot%5 == 4 {
				late++
				require.Equal(t, late, id)
			} else {
				live++
				require.Equal(t, 4999+live, id)
			}
		}
		require.Equal(t, int64(20), live)
		require.Equal(t, int64(5), late)
		id, _, err := svc.reserveA9Job(ctx, 0)
		require.NoError(t, err)
		require.Equal(t, int64(5020), id)
		id, _, err = svc.reserveA9Job(ctx, 1)
		require.NoError(t, err)
		require.Equal(t, int64(6), id)
		t.Log("4999 older cancellations, 21 current: first 25 served 20 current and 5 late, then fallback")
	})
	for _, n := range []int{26, 51, 501} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			exec("TRUNCATE a9_payments")
			exec(`INSERT INTO a9_payments(id,created_at,status,last_error)
 SELECT i,now()-interval '2 hours',CASE WHEN i%3=0 THEN 'expired' ELSE 'pending' END,
 CASE WHEN i%2=0 THEN 'RPC unavailable' ELSE '' END FROM generate_series(1,$1::integer)i`, n)
			start := time.Now()
			var old time.Time
			var first int64
			require.NoError(t, db.QueryRow(a9NextJobSQL).Scan(&first, &old))
			require.Equal(t, int64(1), first)
			// Lost worker before active claim. Advance time for the abandoned lease.
			exec("UPDATE a9_payments SET next_reconcile_at=now()-interval '3 hours' WHERE id=1")
			type result struct {
				id  int64
				err error
			}
			out := make(chan result, n+2)
			var wg sync.WaitGroup
			for range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range n {
						var id int64
						var stamp, active time.Time
						err := db.QueryRow(a9NextJobSQL).Scan(&id, &stamp)
						if err == sql.ErrNoRows {
							return
						}
						if err == nil {
							err = db.QueryRow(a9BeginScanSQL, id, stamp).Scan(&active)
						}
						out <- result{id, err}
						if err != nil {
							return
						}
					}
				}()
			}
			wg.Wait()
			close(out)
			seen := map[int64]bool{}
			for v := range out {
				require.NoError(t, v.err)
				require.False(t, seen[v.id])
				seen[v.id] = true
			}
			require.Len(t, seen, n)
			var dummy time.Time
			require.ErrorIs(t, db.QueryRow(a9BeginScanSQL, first, old).Scan(&dummy), sql.ErrNoRows)
			t.Logf("rows=%d two-worker active claims all reached within %v; no RPC delay", n, time.Since(start))
		})
	}
}
