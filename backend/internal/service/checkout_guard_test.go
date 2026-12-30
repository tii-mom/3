package service

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

func TestCheckoutGuardPostgres18(t *testing.T) {
	db := a9IsolatedPG18(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	exec := func(q string) { _, err := db.ExecContext(ctx, q); require.NoError(t, err) }
	exec(`CREATE TABLE payment_orders(id bigserial PRIMARY KEY,user_id bigint,status text,created_at timestamptz DEFAULT now());
 CREATE TABLE payment_audit_logs(order_id varchar(64),operator text,action text,created_at timestamptz DEFAULT now(), UNIQUE(order_id,action));
 CREATE TABLE a9_payments(user_id bigint,order_type text,status text,created_at timestamptz DEFAULT now());
 INSERT INTO payment_orders(user_id,status) SELECT 1,'CANCELLED' FROM generate_series(1,6);
 INSERT INTO payment_audit_logs(order_id,operator,action) VALUES
 ('1','user:1','ORDER_CANCELLED'),('2','user:1','ORDER_CANCELLED'),('3','admin','ORDER_CANCELLED'),('4','system','ORDER_EXPIRED');
 INSERT INTO payment_audit_logs VALUES ('5','user:1','ORDER_CANCELLED',now()-interval '6 minutes');`)
	try := func(id int64, insert bool) error {
		tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback() }()
		if err = guardCheckout(ctx, tx, id); err != nil {
			return err
		}
		if insert {
			if _, err = tx.ExecContext(ctx, "INSERT INTO payment_orders(user_id,status) VALUES ($1,'PENDING')", id); err != nil {
				return err
			}
		}
		return tx.Commit()
	}
	require.NoError(t, try(1, false))
	exec("INSERT INTO payment_audit_logs(order_id,operator,action) VALUES ('6','user:1','ORDER_CANCELLED')")
	require.Equal(t, "CHECKOUT_CANCEL_COOLDOWN", infraerrors.Reason(try(1, false)))
	view := readCheckoutInsight(ctx, db, 1, time.Now())
	require.NotNil(t, view)
	require.Equal(t, 3, view.Cancel.Count)
	require.NotNil(t, view.Cancel.Until)
	require.WithinDuration(t, time.Now().Add(checkoutCancelWindow), *view.Cancel.Until, 10*time.Second)
	require.Nil(t, view.Pending.Until)
	require.NoError(t, try(2, false))
	exec("UPDATE payment_audit_logs SET created_at=now()-interval '301 seconds' WHERE order_id='1'")
	require.NoError(t, try(1, false))
	exec(`INSERT INTO a9_payments (user_id,order_type,status) VALUES (2,'shop','pending'),(2,'shop','paid'),(2,'balance','pending');`)
	var group sync.WaitGroup
	results := make(chan error, 12)
	for i := 0; i < 12; i++ {
		group.Add(1)
		go func() { defer group.Done(); results <- try(2, true) }()
	}
	group.Wait()
	close(results)
	admitted := 0
	for err := range results {
		if err == nil {
			admitted++
		} else {
			require.Equal(t, "CHECKOUT_BURST_LIMITED", infraerrors.Reason(err), fmt.Sprint(err))
		}
	}
	require.Equal(t, checkoutBurstMax-1, admitted)
	view = readCheckoutInsight(ctx, db, 2, time.Now())
	require.NotNil(t, view)
	require.Equal(t, 6, view.Pending.Count)
	require.NotNil(t, view.Pending.Until)
	require.Nil(t, view.Cancel.Until)
	require.Nil(t, readCheckoutInsight(ctx, db, 1, time.Now()).Cancel.Until)
	require.NoError(t, try(1, false))
	exec("UPDATE payment_orders SET created_at=now()-interval '61 seconds' WHERE user_id=2")
	require.NoError(t, try(2, false))

	// Only the matching order and buyer can contribute a recorded token amount.
	exec(`ALTER TABLE payment_orders ADD COLUMN order_type text, ADD COLUMN out_trade_no text, ADD COLUMN payment_type text;
 ALTER TABLE a9_payments ADD COLUMN payment_order_id bigint, ADD COLUMN order_no text, ADD COLUMN amount_a9_raw bigint;
 UPDATE payment_orders SET order_type='balance',payment_type='a9',out_trade_no='test' WHERE id IN (1,2);
 INSERT INTO a9_payments (user_id,order_type,status,payment_order_id,order_no,amount_a9_raw)
 VALUES (1,'balance','paid',1,'test',550000000000),(2,'balance','paid',2,'test',123);`)
	svc := &PaymentService{shopService: NewShopService(db)}
	got := svc.A9OrderAmounts(ctx, []*dbent.PaymentOrder{{ID: 1, PaymentType: "a9"}, {ID: 2, PaymentType: "a9"}})
	require.Equal(t, map[int64]int64{1: 550000000000}, got)
	require.Nil(t, svc.AdminCheckoutInsight(ctx, &dbent.PaymentOrder{UserID: 1, UserEmail: shopGuestUserEmail}))
}
