//go:build unit

package service_test

import (
	"context"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestRefundPendingAtomicPostgres18(t *testing.T) {
	db := service.A9LedgerCluster(t)
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Second)
	defer cancel()
	require.NoError(t, repository.ApplyMigrations(ctx, db))
	var workers [2]*service.PaymentService
	var client *dbent.Client
	for i := range workers {
		c := dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
		client = c
		_, workers[i], _ = service.A9LedgerServices(db, c, repository.NewUserRepository(c, db), repository.NewGroupRepository(c, db), repository.NewUserSubscriptionRepository(c), repository.NewRedeemCodeRepository(c))
	}
	queries := service.InstallRefundQueryBarrier(t, workers[:]...)
	exec := func(q string) {
		t.Helper()
		_, err := db.ExecContext(ctx, q)
		require.NoError(t, err)
	}
	check := func(q string) {
		t.Helper()
		var ok bool
		require.NoError(t, db.QueryRowContext(ctx, q).Scan(&ok))
		require.True(t, ok, q)
	}
	exec(`
INSERT INTO users(id,email,password_hash,balance) VALUES(6801,'refund@example.invalid','disabled',100);
INSERT INTO groups(id,name,subscription_type) VALUES(6801,'Synthetic refund group','subscription');
INSERT INTO user_subscriptions(user_id,group_id,starts_at,expires_at) VALUES(6801,6801,NOW(),NOW()+interval '90 days');
INSERT INTO payment_provider_instances(id,provider_key,name,config,supported_types) VALUES(6801,'stripe','fixture','{}','stripe');
INSERT INTO payment_orders(id,user_id,amount,pay_amount,refund_amount,provider_instance_id,out_trade_no,
 payment_type,payment_trade_no,order_type,subscription_group_id,subscription_days,status,expires_at,paid_at)
SELECT i,6801,10,10,10,'6801','synthetic-'||i,'stripe','receipt-'||i,
 CASE WHEN i IN (51,53,54) THEN 'balance' ELSE 'subscription' END,
 CASE WHEN i IN (52,55,56) THEN 6801 END, CASE WHEN i IN (52,55,56) THEN 30 END,
 'REFUND_PENDING',NOW()+interval '1 hour',NOW()
FROM generate_series(51,57) i;
INSERT INTO payment_audit_logs(order_id,action,detail)
SELECT i::text,'REFUND_PENDING',json_build_object('refundID','sim-'||i,'deductionRollbackOK',true)::text
FROM generate_series(51,52) i;
INSERT INTO payment_audit_logs(order_id,action,detail)
SELECT i::text,'REFUND_PENDING',json_build_object('refundID','sim-'||i,'deductionRollbackOK',true,
 'balanceRolledBack',CASE WHEN i=54 THEN 3.5 ELSE 0 END,'subDaysRolledBack',CASE WHEN i=56 THEN 7 ELSE 0 END)::text
FROM generate_series(53,57) i;
CREATE FUNCTION block_final_audit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.action='REFUND_SUCCESS' THEN RAISE EXCEPTION 'synthetic audit interruption'; END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER interrupt_audit BEFORE INSERT ON payment_audit_logs FOR EACH ROW EXECUTE FUNCTION block_final_audit();`)
	_, _, err := workers[0].PrepareRefund(ctx, 51, 10, "", true, true)
	require.Error(t, err)
	pending, err := client.PaymentOrder.Get(ctx, 51)
	require.NoError(t, err)
	_, err = workers[0].ExecuteRefund(ctx, &service.RefundPlan{OrderID: 51, Order: pending})
	require.Equal(t, "CONFLICT", infraerrors.Reason(err))
	// Every worker has already read the same pending revision when it reaches
	// the barrier. Neither the provider nor a browser is contacted.
	type outcome struct {
		result *service.RefundResult
		err    error
	}
	start := func(worker int, id int64) (chan string, <-chan outcome) {
		t.Helper()
		result := make(chan outcome, 1)
		go func() {
			r, e := workers[worker].QueryAndFinalizeRefund(ctx, id)
			result <- outcome{r, e}
		}()
		select {
		case q := <-queries:
			return q, result
		case got := <-result:
			t.Fatalf("unexpected early return: %v", got.err)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
		return nil, nil
	}
	for _, id := range []int64{51, 52} {
		q, r := start(0, id)
		q <- payment.ProviderStatusSuccess
		require.ErrorContains(t, (<-r).err, "synthetic audit interruption")
	}
	check("SELECT count(*)=2 FROM payment_orders WHERE id IN(51,52) AND status='REFUND_PENDING'")
	check("SELECT balance=100 FROM users WHERE id=6801")
	check("SELECT expires_at=starts_at+interval '90 days' FROM user_subscriptions WHERE user_id=6801")
	check("SELECT count(*)=0 FROM user_credit_ledger WHERE user_id=6801")
	exec("ALTER TABLE payment_audit_logs DISABLE TRIGGER interrupt_audit")
	for _, id := range []int64{51, 52} {
		old, stale := start(1, id)
		q1, r1 := start(0, id)
		q2, r2 := start(1, id)
		q1 <- payment.ProviderStatusSuccess
		q2 <- payment.ProviderStatusSuccess
		a, b := <-r1, <-r2
		if a.err != nil {
			a, b = b, a
		}
		require.NoError(t, a.err)
		require.True(t, a.result.Success)
		require.Equal(t, "REFUND_CHANGED", infraerrors.Reason(b.err))
		old <- payment.ProviderStatusFailed
		require.Equal(t, "REFUND_CHANGED", infraerrors.Reason((<-stale).err))
	}
	check("SELECT count(*)=2 FROM payment_orders WHERE id IN(51,52) AND status='REFUNDED'")
	check("SELECT count(*)=2 FROM payment_audit_logs WHERE action='REFUND_SUCCESS' AND order_id IN ('51','52')")
	check("SELECT balance=90 FROM users WHERE id=6801")
	check("SELECT expires_at=starts_at+interval '60 days' FROM user_subscriptions WHERE user_id=6801")
	check("SELECT count(*)=1 AND sum(transferable_delta)=-10 FROM user_credit_ledger WHERE user_id=6801 AND source_id='51' AND entry_type='payment_refund'")
	for _, id := range []int64{53, 54, 55, 56} {
		q, r := start(0, id)
		q <- payment.ProviderStatusSuccess
		got := <-r
		require.NoError(t, got.err)
		require.True(t, got.result.Success)
	}
	check("SELECT balance=86.50 FROM users WHERE id=6801")
	check("SELECT expires_at=starts_at+interval '53 days' FROM user_subscriptions WHERE user_id=6801")

	q, r := start(0, 57)
	q <- payment.ProviderStatusFailed
	got := <-r
	require.NoError(t, got.err)
	require.False(t, got.result.Success)
	_, _, err = workers[0].PrepareRefund(ctx, 57, 10, "", true, true)
	require.Equal(t, "REFUND_REVIEW_REQUIRED", infraerrors.Reason(err))
	failed, err := client.PaymentOrder.Get(ctx, 57)
	require.NoError(t, err)
	_, err = workers[0].ExecuteRefund(ctx, &service.RefundPlan{OrderID: 57, Order: failed})
	require.Equal(t, "REFUND_REVIEW_REQUIRED", infraerrors.Reason(err))
}
