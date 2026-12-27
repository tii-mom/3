package service

import (
	"context"
	"database/sql"
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/stretchr/testify/require"
)

// Export only in tests so the external test package can inject the real
// repositories without creating an import cycle or reading runtime secrets.
func A9LedgerCluster(t *testing.T) *sql.DB { return a9IsolatedPG18(t) }

func A9LedgerServices(db *sql.DB, ent *dbent.Client, users UserRepository, groups GroupRepository, subscriptions UserSubscriptionRepository, codes RedeemCodeRepository) (*ShopService, *PaymentService, *RedeemService) {
	sub := &SubscriptionService{groupRepo: groups, userSubRepo: subscriptions, entClient: ent}
	pay := &PaymentService{entClient: ent, userRepo: users, groupRepo: groups, subscriptionSvc: sub,
		redeemService: NewRedeemService(codes, users, sub, nil, nil, ent, nil, nil)}
	shop := &ShopService{db: db, paymentService: pay}
	pay.SetShopService(shop)
	return shop, pay, pay.redeemService
}

// Exercise the existing deduction leg only after a synthetic successful
// refund response. This is not a provider implementation or a public route.
func A9LedgerCheckLegacyReversal(t *testing.T, ctx context.Context, s *PaymentService, id int64) {
	t.Helper()
	o, err := s.entClient.PaymentOrder.Get(ctx, id)
	require.NoError(t, err)
	require.Equal(t, OrderStatusRefundPending, o.Status)
	require.NotEqual(t, a9PaymentType, o.PaymentType)
	plan := s.refundFinalizePlan(o)
	if o.OrderType == "subscription" {
		require.Nil(t, s.prepDeduct(ctx, o, plan, false))
	}
	require.NoError(t, s.applyRefundFinalDeduction(ctx, plan))
	result, err := s.markRefundOk(ctx, plan)
	require.NoError(t, err)
	require.True(t, result.Success)
	require.NoError(t, s.applyRefundFinalDeduction(ctx, plan))
}
