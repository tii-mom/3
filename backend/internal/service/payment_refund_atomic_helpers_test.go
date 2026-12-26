//go:build unit

package service

import (
	"context"
	"github.com/stretchr/testify/require"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/payment"
)

// Expose the in-process test double only to repository-backed unit tests.
type refundQueryBarrier struct {
	refundProviderTestDouble
	queries chan chan string
}

func (q refundQueryBarrier) QueryRefund(ctx context.Context, in payment.RefundQueryRequest) (*payment.RefundResponse, error) {
	answer := make(chan string, 1)
	select {
	case q.queries <- answer:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case status := <-answer:
		return &payment.RefundResponse{RefundID: in.RefundID, Status: status}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func InstallRefundQueryBarrier(t *testing.T, workers ...*PaymentService) <-chan chan string {
	t.Helper()
	for _, worker := range workers {
		worker.loadBalancer = &captureLoadBalancer{}
	}
	gate := refundQueryBarrier{queries: make(chan chan string, 2)}
	t.Cleanup(replacePaymentProviderFactoryForTest(t, gate))
	return gate.queries
}

type revisionProvider struct {
	refundProviderTestDouble
	calls int
}

func (p *revisionProvider) Refund(context.Context, payment.RefundRequest) (*payment.RefundResponse, error) {
	p.calls++
	return &payment.RefundResponse{Status: payment.ProviderStatusSuccess, RefundID: "lab"}, nil
}
func TestRefundRevisionSQLite(t *testing.T) {
	ctx := context.Background()
	c := newPaymentConfigServiceTestClient(t)
	o := createPendingRefundOrderForTest(t, ctx, c, "recheck")
	_, err := c.PaymentOrder.UpdateOneID(o.ID).SetStatus(OrderStatusCompleted).Save(ctx)
	require.NoError(t, err)
	stale, err := c.PaymentOrder.Get(ctx, o.ID)
	require.NoError(t, err)
	_, err = c.PaymentOrder.UpdateOneID(o.ID).SetRefundReason("another review").Save(ctx)
	require.NoError(t, err)
	current, err := c.PaymentOrder.Get(ctx, o.ID)
	require.NoError(t, err)
	provider := &revisionProvider{}
	t.Cleanup(replacePaymentProviderFactoryForTest(t, provider))
	svc := &PaymentService{entClient: c, loadBalancer: &captureLoadBalancer{}}
	p := &RefundPlan{OrderID: o.ID, Order: stale, RefundAmount: 100, GatewayAmount: 100}
	_, err = svc.ExecuteRefund(ctx, p)
	require.Error(t, err)
	require.Zero(t, provider.calls)
	p.Order = current
	r, err := svc.ExecuteRefund(ctx, p)
	require.NoError(t, err)
	require.True(t, r.Success)
	_, err = svc.ExecuteRefund(ctx, p)
	require.Error(t, err)
	require.Equal(t, 1, provider.calls)
}
