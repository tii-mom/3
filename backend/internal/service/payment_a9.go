package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/subscriptionplan"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const a9PaymentType = "a9"

// A9CheckoutInfo describes the A9 payment option for the unified checkout.
// Amounts in A9 raw units are calculated and stored authoritatively by the backend.
type A9CheckoutInfo struct {
	Enabled             bool    `json:"enabled"`
	Network             string  `json:"network,omitempty"`
	TokenSymbol         string  `json:"token_symbol,omitempty"`
	TokenDecimals       int     `json:"token_decimals,omitempty"`
	CNYPerA9            string  `json:"cny_per_a9,omitempty"`
	RoundIncrement      int64   `json:"round_increment_raw,omitempty"`
	MinAmount           float64 `json:"min_amount,omitempty"`
	MaxAmount           float64 `json:"max_amount,omitempty"`
	DailyLimit          float64 `json:"daily_limit,omitempty"`
	RequiresBoundWallet bool    `json:"requires_bound_wallet"`
}

// A9CheckoutInfo computes the available A9 option from the same runtime config
// and admin pricing settings used by the existing shop A9 checkout.
func (s *PaymentService) A9CheckoutInfo(ctx context.Context, cfg *PaymentConfig, userID int64) *A9CheckoutInfo {
	info := &A9CheckoutInfo{RequiresBoundWallet: true}
	if s == nil || s.shopService == nil || cfg == nil || !cfg.Enabled {
		return info
	}
	if !s.shopService.a9.cfg.unifiedCheckoutAllowed(userID) || !s.shopService.a9.cfg.PaymentReady() {
		return info
	}
	settings, err := s.shopService.loadA9PricingSettings(ctx)
	if err != nil || !settings.Enabled {
		return info
	}
	info.Enabled = true
	info.Network = s.shopService.a9.cfg.Network
	info.TokenSymbol = "A9"
	info.TokenDecimals = a9JettonDecimals
	info.CNYPerA9 = settings.CNYPerA9.String()
	info.RoundIncrement = settings.RoundIncrementRaw
	info.MinAmount = cfg.MinAmount
	info.MaxAmount = cfg.MaxAmount
	info.DailyLimit = cfg.DailyLimit
	return info
}

func (s *PaymentService) CreateA9Order(ctx context.Context, req CreateOrderRequest, cfg *PaymentConfig) (*CreateOrderResponse, error) {
	if req.OrderType != payment.OrderTypeBalance && req.OrderType != payment.OrderTypeSubscription {
		return nil, infraerrors.BadRequest("A9_ORDER_TYPE_UNSUPPORTED", "A9 checkout is available for balance recharge and subscription orders")
	}
	if s.shopService == nil || cfg == nil {
		return nil, infraerrors.ServiceUnavailable("A9_PAYMENT_UNAVAILABLE", "A9 payment is not configured")
	}
	if !s.shopService.a9.cfg.unifiedCheckoutAllowed(req.UserID) {
		return nil, infraerrors.ServiceUnavailable("A9_UNIFIED_PAUSED", "A9 recharge and subscription checkout is paused")
	}
	plan, err := s.validateOrderInput(ctx, req, cfg)
	if err != nil {
		return nil, err
	}
	user, err := s.userRepo.GetByID(ctx, req.UserID)
	if err != nil {
		return nil, fmt.Errorf("get user: %w", err)
	}
	if user.Status != payment.EntityStatusActive {
		return nil, infraerrors.Forbidden("USER_INACTIVE", "user account is disabled")
	}
	if err := s.checkCancelRateLimit(ctx, req.UserID, cfg); err != nil {
		return nil, err
	}
	if s.notificationEmailService != nil {
		s.notificationEmailService.RememberRecipientLocale(ctx, req.UserID, user.Email, req.Locale)
	}

	orderAmount := req.Amount
	limitAmount := req.Amount
	if plan != nil {
		orderAmount = plan.Price
		limitAmount = plan.Price
	} else if req.OrderType == payment.OrderTypeBalance {
		orderAmount = calculateCreditedBalance(req.Amount, cfg.BalanceRechargeMultiplier)
	}
	// A9 has no fiat gateway fee: price the canonical CNY amount of the order at
	// the same configured CNY-per-A9 anchor used by shop products.
	cnyPayStr, payAmount, cnyMinor, err := calculateA9OrderCNY(limitAmount, req.OrderType, cfg.SubscriptionUSDToCNYRate)
	if err != nil {
		return nil, err
	}
	if cnyMinor <= 0 || cnyPayStr == "" || (plan == nil && req.Amount != payAmount) {
		return nil, infraerrors.BadRequest("INVALID_AMOUNT", "amount must be a positive number")
	}
	payerWallet, err := s.shopService.a9PayerWallet(ctx, req.UserID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	expiresAt := now.Add(s.shopService.a9.cfg.PaymentTTL())
	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := guardCheckout(ctx, tx, req.UserID); err != nil {
		return nil, err
	}
	target := cnyMinor
	if plan != nil {
		target = plan.ID
		locked, err := tx.SubscriptionPlan.Query().Where(subscriptionplan.IDEQ(plan.ID)).ForShare().Only(ctx)
		if err != nil {
			return nil, err
		}
		if !locked.ForSale || locked.GroupID != plan.GroupID || locked.Price != plan.Price || locked.ValidityDays != plan.ValidityDays || locked.ValidityUnit != plan.ValidityUnit || locked.Currency != plan.Currency {
			return nil, infraerrors.Conflict("A9_PLAN_CHANGED", "Subscription plan changed. Review the updated plan")
		}
	}
	if err = lockA9Intent(ctx, tx, req.UserID, req.OrderType, target); err != nil {
		return nil, err
	}
	priceA9Raw, err := lockedA9Quote(ctx, tx, cnyMinor, sql.NullInt64{})
	if err != nil {
		return nil, err
	}
	order, err := s.createA9OrderRow(ctx, tx, req, user, plan, cfg, orderAmount, limitAmount, payAmount, expiresAt)
	if err != nil {
		return nil, err
	}
	invoice, err := s.shopService.createA9PaymentForPaymentOrder(
		ctx, tx, cnyMinor, order.ID, order.OutTradeNo, req.UserID, req.OrderType, payerWallet, priceA9Raw, now, expiresAt,
	)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return &CreateOrderResponse{
		OrderID: order.ID, Amount: order.Amount, PayAmount: order.PayAmount, FeeRate: 0,
		Status: OrderStatusPending, PaymentType: a9PaymentType, OutTradeNo: order.OutTradeNo,
		ExpiresAt: order.ExpiresAt, OrderType: order.OrderType, A9Payment: invoice,
	}, nil
}

// calculateA9OrderCNY returns the canonical CNY checkout amount for a balance
// recharge or subscription. A9 has no fiat gateway fee; subscription USD→CNY
// conversion follows the same opt-in rate as CNY gateways.
func calculateA9OrderCNY(limitAmount float64, orderType string, usdToCnyRate float64) (string, float64, int64, error) {
	if math.IsNaN(limitAmount) || math.IsInf(limitAmount, 0) || limitAmount <= 0 {
		return "", 0, 0, infraerrors.BadRequest("INVALID_AMOUNT", "amount must be a positive number")
	}
	cnyPayStr, payAmount, err := calculateCreateOrderPayAmountForOrderType(limitAmount, 0, payment.DefaultPaymentCurrency, orderType, usdToCnyRate)
	if err != nil {
		return "", 0, 0, err
	}
	if err := validateCreateOrderAmountCurrency(payAmount, payment.DefaultPaymentCurrency); err != nil {
		return "", 0, 0, err
	}
	return cnyPayStr, payAmount, int64(math.Round(payAmount * 100)), nil
}

func (s *PaymentService) createA9OrderRow(
	ctx context.Context, tx *dbent.Tx,
	req CreateOrderRequest,
	user *User,
	plan *dbent.SubscriptionPlan,
	cfg *PaymentConfig,
	orderAmount, limitAmount, payAmount float64,
	expiresAt time.Time,
) (*dbent.PaymentOrder, error) {
	if err := s.checkPendingLimit(ctx, tx, req.UserID, cfg.MaxPendingOrders); err != nil {
		return nil, err
	}
	if err := s.checkDailyLimit(ctx, tx, req.UserID, limitAmount, cfg.DailyLimit); err != nil {
		return nil, err
	}
	outTradeNo, err := s.allocateOutTradeNo(ctx, tx)
	if err != nil {
		return nil, err
	}
	b := tx.PaymentOrder.Create().
		SetUserID(req.UserID).
		SetUserEmail(user.Email).
		SetUserName(user.Username).
		SetNillableUserNotes(psNilIfEmpty(user.Notes)).
		SetAmount(orderAmount).
		SetPayAmount(payAmount).
		SetFeeRate(0).
		SetRechargeCode("").
		SetOutTradeNo(outTradeNo).
		SetPaymentType(a9PaymentType).
		SetPaymentTradeNo("").
		SetOrderType(req.OrderType).
		SetStatus(OrderStatusPending).
		SetExpiresAt(expiresAt).
		SetClientIP(req.ClientIP).
		SetSrcHost(req.SrcHost)
	if req.SrcURL != "" {
		b.SetSrcURL(req.SrcURL)
	}
	if plan != nil {
		b.SetPlanID(plan.ID).SetSubscriptionGroupID(plan.GroupID).SetSubscriptionDays(psComputeValidityDays(plan.ValidityDays, plan.ValidityUnit))
	}
	order, err := b.Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("create A9 payment order: %w", err)
	}
	code := fmt.Sprintf("PAY-%d-%d", order.ID, time.Now().UnixNano()%100000)
	order, err = tx.PaymentOrder.UpdateOneID(order.ID).SetRechargeCode(code).Save(ctx)
	if err != nil {
		return nil, fmt.Errorf("set recharge code: %w", err)
	}
	return order, nil
}

// CompleteA9Payment marks a verified A9 payment order as paid and executes the
// ordinary idempotent balance/subscription fulfillment. It is called only after
// the A9 reconciler has written strict-finality evidence and status=paid.
func (s *PaymentService) CompleteA9Payment(ctx context.Context, paymentOrderID, a9PaymentID int64, txHash string) error {
	if s == nil || s.entClient == nil || s.shopService == nil || s.shopService.db == nil {
		return infraerrors.ServiceUnavailable("A9_PAYMENT_UNAVAILABLE", "A9 payment service is unavailable")
	}
	// Lock the same receipt and target as cancellation before transitioning
	// the business order. Never replace a conflicting provider reference.
	tx, err := s.shopService.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var previousStatus, previousHash string
	var invoiceAmount int64
	var payAmount float64
	err = tx.QueryRowContext(ctx, `
SELECT p.status, p.payment_trade_no, a.amount_a9_raw, p.pay_amount
FROM a9_payments a JOIN payment_orders p ON `+a9GrantPaymentJoinSQL+`
WHERE p.id=$1 AND a.id=$2 AND a.tx_hash=$3 FOR UPDATE OF a,p`,
		paymentOrderID, a9PaymentID, txHash).Scan(&previousStatus, &previousHash, &invoiceAmount, &payAmount)
	if errors.Is(err, sql.ErrNoRows) {
		return infraerrors.Conflict("A9_PAYMENT_NOT_VERIFIED", "no matching paid receipt and order quote")
	}
	if err != nil {
		return fmt.Errorf("load A9 payment: %w", err)
	}
	switch previousStatus {
	case OrderStatusPending, OrderStatusExpired:
		if previousHash != "" {
			return infraerrors.Conflict("A9_PAYMENT_TARGET_MISMATCH", "payment order already has a reference")
		}
	case OrderStatusPaid, OrderStatusRecharging, OrderStatusFailed, OrderStatusCompleted:
		if previousHash != txHash {
			return infraerrors.Conflict("A9_PAYMENT_TARGET_MISMATCH", "payment reference mismatch")
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		if previousStatus == OrderStatusCompleted {
			return nil
		}
		return s.executeFulfillment(ctx, paymentOrderID)
	default:
		return infraerrors.Conflict("A9_ORDER_NOT_PAYABLE", "A9 payment order is not in a payable state")
	}
	result, err := tx.ExecContext(ctx, `
UPDATE payment_orders SET status='PAID', payment_trade_no=$2::text, paid_at=NOW(), updated_at=NOW(),
    failed_at=NULL, failed_reason=NULL,
    provider_snapshot=jsonb_build_object('payment_method','a9','a9_payment_id',$3::bigint,
        'a9_tx_hash',$2::text,'a9_amount_raw',$4::bigint,'a9_order_type',order_type)
WHERE id=$1 AND status IN ('PENDING','EXPIRED') AND payment_trade_no=''`,
		paymentOrderID, txHash, a9PaymentID, invoiceAmount)
	if err != nil {
		return fmt.Errorf("mark A9 order paid: %w", err)
	}
	if affected, err := result.RowsAffected(); err != nil || affected != 1 {
		return infraerrors.Conflict("A9_ORDER_NOT_PAYABLE", "payment order changed during confirmation")
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if previousStatus == OrderStatusExpired {
		s.writeAuditLog(ctx, paymentOrderID, "ORDER_RECOVERED", a9PaymentType, map[string]any{
			"previousStatus": previousStatus,
			"tradeNo":        txHash,
			"a9PaymentID":    a9PaymentID,
			"a9AmountRaw":    invoiceAmount,
		})
	}
	s.writeAuditLog(ctx, paymentOrderID, "ORDER_PAID", a9PaymentType, map[string]any{
		"tradeNo":     txHash,
		"payAmount":   payAmount,
		"a9PaymentID": a9PaymentID,
		"a9AmountRaw": invoiceAmount,
	})
	return s.executeFulfillment(ctx, paymentOrderID)
}

// GetA9PaymentForOrder returns the A9 invoice attached to an owned payment
// order. It is intentionally separate from order responses so A9 proof state
// stays authoritative in a9_payments and can be resumed safely after reload.
func (s *PaymentService) GetA9PaymentForOrder(ctx context.Context, userID, paymentOrderID int64) (*A9PaymentView, error) {
	if s == nil || s.entClient == nil || s.shopService == nil || s.shopService.db == nil {
		return nil, infraerrors.ServiceUnavailable("A9_PAYMENT_UNAVAILABLE", "A9 payment service is unavailable")
	}
	order, err := s.entClient.PaymentOrder.Get(ctx, paymentOrderID)
	if err != nil {
		if dbent.IsNotFound(err) {
			return nil, infraerrors.NotFound("NOT_FOUND", "order not found")
		}
		return nil, err
	}
	if order.UserID != userID {
		return nil, infraerrors.Forbidden("FORBIDDEN", "no permission for this order")
	}
	if order.PaymentType != a9PaymentType {
		return nil, infraerrors.BadRequest("A9_PAYMENT_NOT_APPLICABLE", "order is not an A9 payment")
	}
	return s.shopService.a9PaymentForPaymentOrder(ctx, userID, paymentOrderID)
}
