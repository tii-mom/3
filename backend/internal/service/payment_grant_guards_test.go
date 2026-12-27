//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/stretchr/testify/require"
)

// This regression can be copied independently onto the pinned main branch.
func TestPaymentRecoveryRejectsDifferentRedeemer(t *testing.T) {
	ctx := context.Background()
	client := newPaymentConfigServiceTestClient(t)
	order := createPaymentFulfillmentSubscriptionOrder(t, ctx, client, OrderStatusPaid, time.Now())
	order, err := client.PaymentOrder.UpdateOneID(order.ID).SetOrderType(payment.OrderTypeBalance).
		ClearPlanID().ClearSubscriptionGroupID().ClearSubscriptionDays().Save(ctx)
	require.NoError(t, err)
	other := order.UserID + 1
	code := &RedeemCode{ID: 72, Code: order.RechargeCode, Type: RedeemTypeBalance, Value: order.Amount, Status: StatusUsed, UsedBy: &other}
	repo := &redeemCodeRepoStub{codesByCode: map[string]*RedeemCode{order.RechargeCode: code}}
	svc := &PaymentService{entClient: client, redeemService: &RedeemService{redeemRepo: repo}}
	require.Equal(t, "RECHARGE_TARGET_MISMATCH", infraerrors.Reason(svc.ExecuteBalanceFulfillment(ctx, order.ID)))
	current, err := client.PaymentOrder.Get(ctx, order.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusFailed, current.Status)
	require.Empty(t, repo.useCalls)
	require.False(t, svc.hasAuditLog(ctx, order.ID, "RECHARGE_SUCCESS"))
}
