package service

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/a9"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/shopspring/decimal"
)

const (
	a9MaxRaw                 int64 = 9_000_000_000_000_000
	a9DefaultCNYPerA9              = "0.10"
	a9DefaultRoundIncrement  int64 = 10_000_000  // 0.01 A9
	a9TransferMessageTON           = "120000000" // 0.12 TON attached, matching A9 P2P jetton transfers
	a9PaymentExpiredGrace          = 24 * time.Hour
	a9FulfillmentErrorPrefix       = "A9_FULFILLMENT_FAILED: "
)

type shopA9Runtime struct {
	cfg    A9RuntimeConfig
	client *a9.TonCenterClient
	once   sync.Once
}

func (s *ShopService) initA9Runtime() {
	cfg := loadA9RuntimeConfig()
	s.a9 = shopA9Runtime{cfg: cfg}
	if cfg.TonCenterV3URL != "" {
		client := a9.NewTonCenterClient(cfg.TonCenterV3URL, cfg.TonCenterAPIKey)
		if cfg.TonCenterV2URL != "" {
			client.V2BaseURL = strings.TrimRight(cfg.TonCenterV2URL, "/")
		}
		s.a9.client = client
	}
}

type a9PricingSettings struct {
	Enabled           bool
	CNYPerA9          decimal.Decimal
	RoundIncrementRaw int64
}

func defaultA9PricingSettings() a9PricingSettings {
	return a9PricingSettings{
		Enabled: true, CNYPerA9: decimal.RequireFromString(a9DefaultCNYPerA9),
		RoundIncrementRaw: a9DefaultRoundIncrement,
	}
}

func (s *ShopService) loadA9PricingSettings(ctx context.Context) (a9PricingSettings, error) {
	settings := defaultA9PricingSettings()
	var rateRaw string
	err := s.db.QueryRowContext(ctx, `
SELECT enabled, cny_per_a9::text, round_increment_raw
FROM a9_payment_settings WHERE tenant_id = 1`).Scan(&settings.Enabled, &rateRaw, &settings.RoundIncrementRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return settings, nil
	}
	if err != nil {
		return settings, err
	}
	rate, err := decimal.NewFromString(strings.TrimSpace(rateRaw))
	if err != nil || !rate.IsPositive() || rate.GreaterThan(decimal.NewFromInt(1_000_000)) || settings.RoundIncrementRaw <= 0 || settings.RoundIncrementRaw > 1_000_000_000_000_000 {
		return settings, errors.New("stored A9 pricing settings are invalid")
	}
	settings.CNYPerA9 = rate
	return settings, nil
}

func computeA9PriceRaw(priceCNYMinor int64, cnyPerA9 decimal.Decimal, roundIncrementRaw int64) (int64, error) {
	if priceCNYMinor <= 0 || !cnyPerA9.IsPositive() || roundIncrementRaw <= 0 {
		return 0, errors.New("invalid A9 pricing inputs")
	}
	// priceCNYMinor is CNY fen: raw = fen / 100 / (CNY per A9) * 1e9 = fen * 1e7 / rate.
	numerator := decimal.NewFromInt(priceCNYMinor).Mul(decimal.NewFromInt(10_000_000))
	increment := decimal.NewFromInt(roundIncrementRaw)
	units, remainder := numerator.QuoRem(cnyPerA9.Mul(increment), 0)
	if !remainder.IsZero() {
		units = units.Add(decimal.NewFromInt(1))
	}
	raw := units.Mul(increment)
	if !raw.IsInteger() || !raw.IsPositive() || raw.GreaterThan(decimal.NewFromInt(a9MaxRaw)) {
		return 0, errors.New("A9 price is outside supported range")
	}
	return raw.IntPart(), nil
}

func formatA9Raw(raw int64) string {
	return decimal.NewFromInt(raw).Div(decimal.NewFromInt(1_000_000_000)).String()
}

func friendlyA9Address(raw string) string {
	parsed, err := a9.ParseAddress(raw)
	if err != nil {
		return raw
	}
	return parsed.String()
}

func (s *ShopService) decorateShopProductsA9(ctx context.Context, items []ShopProduct) error {
	if len(items) == 0 {
		return nil
	}
	settings, err := s.loadA9PricingSettings(ctx)
	if err != nil {
		return err
	}
	available := s.a9.cfg.PaymentReady() && settings.Enabled
	for i := range items {
		item := &items[i]
		raw, err := computeA9PriceRaw(item.PriceCNYMinor, settings.CNYPerA9, settings.RoundIncrementRaw)
		if err != nil {
			item.PriceA9Raw = 0
			item.PriceA9Source = "unavailable"
			item.PriceA9Available = false
			continue
		}
		source := "auto"
		if item.PriceA9OverrideRaw != nil {
			raw = *item.PriceA9OverrideRaw
			source = "override"
		}
		item.PriceA9Raw = raw
		item.PriceA9Source = source
		item.PriceA9Available = available && raw > 0
	}
	return nil
}

type A9PaymentSettings struct {
	Enabled           bool   `json:"enabled"`
	EffectiveEnabled  bool   `json:"effective_enabled"`
	CNYPerA9          string `json:"cny_per_a9"`
	RoundIncrementRaw int64  `json:"round_increment_raw"`
	RoundIncrementA9  string `json:"round_increment_a9"`
	Network           string `json:"network"`
	ChainID           string `json:"chain_id"`
	JettonMaster      string `json:"jetton_master"`
	MerchantWallet    string `json:"merchant_wallet"`
	PaymentReady      bool   `json:"payment_ready"`
	ConfigError       string `json:"config_error,omitempty"`
}

type UpdateA9PaymentSettingsInput struct {
	Enabled           *bool  `json:"enabled"`
	CNYPerA9          string `json:"cny_per_a9"`
	RoundIncrementRaw *int64 `json:"round_increment_raw"`
}

func (s *ShopService) buildA9PaymentSettings(stored a9PricingSettings) A9PaymentSettings {
	return A9PaymentSettings{
		Enabled: stored.Enabled, EffectiveEnabled: s.a9.cfg.PaymentReady() && stored.Enabled,
		CNYPerA9: stored.CNYPerA9.String(), RoundIncrementRaw: stored.RoundIncrementRaw,
		RoundIncrementA9: formatA9Raw(stored.RoundIncrementRaw), Network: s.a9.cfg.Network,
		ChainID: s.a9.cfg.ChainID, JettonMaster: s.a9.cfg.JettonMasterFriendly,
		MerchantWallet: s.a9.cfg.MerchantWalletFriendly, PaymentReady: s.a9.cfg.PaymentReady(),
		ConfigError: s.a9.cfg.ConfigError,
	}
}

func (s *ShopService) GetA9PaymentSettings(ctx context.Context) (*A9PaymentSettings, error) {
	stored, err := s.loadA9PricingSettings(ctx)
	if err != nil {
		return nil, err
	}
	result := s.buildA9PaymentSettings(stored)
	return &result, nil
}

func (s *ShopService) UpdateA9PaymentSettings(ctx context.Context, userID int64, in UpdateA9PaymentSettingsInput) (*A9PaymentSettings, error) {
	stored, err := s.loadA9PricingSettings(ctx)
	if err != nil {
		return nil, err
	}
	if in.Enabled != nil {
		stored.Enabled = *in.Enabled
	}
	if value := strings.TrimSpace(in.CNYPerA9); value != "" {
		if len(value) > 64 {
			return nil, infraerrors.BadRequest("A9_RATE_INVALID", "A9 exchange anchor is invalid")
		}
		rate, err := decimal.NewFromString(value)
		if err != nil || !rate.IsPositive() || rate.GreaterThan(decimal.NewFromInt(1_000_000)) || rate.Exponent() < -12 {
			return nil, infraerrors.BadRequest("A9_RATE_INVALID", "A9 exchange anchor must be positive with at most 12 decimals")
		}
		stored.CNYPerA9 = rate
	}
	if in.RoundIncrementRaw != nil {
		if *in.RoundIncrementRaw <= 0 || *in.RoundIncrementRaw > 1_000_000_000_000_000 {
			return nil, infraerrors.BadRequest("A9_ROUNDING_INVALID", "A9 rounding increment is invalid")
		}
		stored.RoundIncrementRaw = *in.RoundIncrementRaw
	}
	if _, err := s.db.ExecContext(ctx, `
INSERT INTO a9_payment_settings (tenant_id, enabled, cny_per_a9, round_increment_raw, updated_by, updated_at)
VALUES (1, $1, $2::numeric, $3, $4, NOW())
ON CONFLICT (tenant_id) DO UPDATE SET
    enabled = EXCLUDED.enabled, cny_per_a9 = EXCLUDED.cny_per_a9,
    round_increment_raw = EXCLUDED.round_increment_raw, updated_by = EXCLUDED.updated_by,
    updated_at = NOW()`,
		stored.Enabled, stored.CNYPerA9.String(), stored.RoundIncrementRaw, sql.NullInt64{Int64: userID, Valid: userID > 0}); err != nil {
		return nil, err
	}
	result := s.buildA9PaymentSettings(stored)
	return &result, nil
}

type A9PaymentView struct {
	WalletAttempted   bool    `json:"wallet_attempted"`
	ID                int64   `json:"id"`
	ShopOrderID       int64   `json:"shop_order_id,omitempty"`
	PaymentOrderID    int64   `json:"payment_order_id,omitempty"`
	OrderType         string  `json:"order_type,omitempty"`
	OrderNo           string  `json:"order_no"`
	Status            string  `json:"status"`
	AmountA9Raw       int64   `json:"amount_a9_raw"`
	AmountA9          string  `json:"amount_a9"`
	Network           string  `json:"network"`
	JettonMasterRaw   string  `json:"jetton_master_raw"`
	JettonMaster      string  `json:"jetton_master"`
	MerchantWalletRaw string  `json:"merchant_wallet_raw"`
	MerchantWallet    string  `json:"merchant_wallet"`
	PayerWalletRaw    string  `json:"payer_wallet_raw"`
	PayerWallet       string  `json:"payer_wallet"`
	PaymentMemo       string  `json:"payment_memo"`
	TxHash            string  `json:"tx_hash,omitempty"`
	ExpiresAt         string  `json:"expires_at"`
	CreatedAt         string  `json:"created_at"`
	PaidAt            *string `json:"paid_at,omitempty"`
}

type A9PreparedPaymentMessage struct {
	Address string `json:"address"`
	Amount  string `json:"amount"`
	Payload string `json:"payload"`
}

type A9PreparedPayment struct {
	InvoiceID    int64                      `json:"invoice_id"`
	ValidUntil   int64                      `json:"valid_until"`
	ChainID      string                     `json:"chain_id"`
	PayerWallet  string                     `json:"payer_wallet"`
	JettonWallet string                     `json:"jetton_wallet"`
	Messages     []A9PreparedPaymentMessage `json:"messages"`
}

type a9PaymentRecord struct {
	WalletAttempted bool
	ID              int64
	TenantID        int64
	ShopOrderID     sql.NullInt64
	PaymentOrderID  sql.NullInt64
	OrderType       string
	OrderNo         string
	UserID          int64
	Network         string
	JettonMaster    string
	MerchantWallet  string
	PayerWallet     string
	PaymentMemo     string
	AmountA9Raw     int64
	Status          string
	TxHash          string
	TxLT            string
	PaidAt          sql.NullTime
	ExpiresAt       time.Time
	LastCheckedAt   sql.NullTime
	LastError       string
	CreatedAt       time.Time
}

func (r *a9PaymentRecord) view() *A9PaymentView {
	if r == nil {
		return nil
	}
	v := &A9PaymentView{
		WalletAttempted: r.WalletAttempted,
		ID:              r.ID, OrderType: r.OrderType, OrderNo: r.OrderNo, Status: r.Status,
		AmountA9Raw: r.AmountA9Raw, AmountA9: formatA9Raw(r.AmountA9Raw), Network: r.Network,
		JettonMasterRaw: r.JettonMaster, JettonMaster: friendlyA9Address(r.JettonMaster),
		MerchantWalletRaw: r.MerchantWallet, MerchantWallet: friendlyA9Address(r.MerchantWallet),
		PayerWalletRaw: r.PayerWallet, PayerWallet: friendlyA9Address(r.PayerWallet),
		PaymentMemo: r.PaymentMemo, TxHash: r.TxHash,
		ExpiresAt: r.ExpiresAt.UTC().Format(time.RFC3339), CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
	}
	if r.ShopOrderID.Valid {
		v.ShopOrderID = r.ShopOrderID.Int64
	}
	if r.PaymentOrderID.Valid {
		v.PaymentOrderID = r.PaymentOrderID.Int64
	}
	if r.PaidAt.Valid {
		s := r.PaidAt.Time.UTC().Format(time.RFC3339)
		v.PaidAt = &s
	}
	return v
}

const a9PaymentSelectColumns = `
id, tenant_id, shop_order_id, order_no, user_id, network, jetton_master, merchant_wallet,
payer_wallet, payment_memo, amount_a9_raw,
CASE WHEN status='paid' AND quote_cny_minor IS NULL AND (
 EXISTS(SELECT 1 FROM shop_orders s WHERE s.id=a9_payments.shop_order_id AND s.status='pending')
 OR EXISTS(SELECT 1 FROM payment_orders p WHERE p.id=a9_payments.payment_order_id AND p.status IN ('PENDING','EXPIRED','PAID','RECHARGING','FAILED'))
) THEN 'review' ELSE status END, COALESCE(tx_hash, ''), COALESCE(tx_lt, ''),
paid_at, expires_at, last_checked_at, last_error, created_at, payment_order_id, order_type, (wallet_attempted OR quote_cny_minor IS NULL)`

func scanA9Payment(row interface{ Scan(...any) error }) (*a9PaymentRecord, error) {
	var r a9PaymentRecord
	err := row.Scan(&r.ID, &r.TenantID, &r.ShopOrderID, &r.OrderNo, &r.UserID, &r.Network,
		&r.JettonMaster, &r.MerchantWallet, &r.PayerWallet, &r.PaymentMemo, &r.AmountA9Raw,
		&r.Status, &r.TxHash, &r.TxLT, &r.PaidAt, &r.ExpiresAt, &r.LastCheckedAt, &r.LastError, &r.CreatedAt,
		&r.PaymentOrderID, &r.OrderType, &r.WalletAttempted)
	if err != nil {
		return nil, err
	}
	return &r, nil
}

func (s *ShopService) loadA9Payment(ctx context.Context, id, userID int64) (*a9PaymentRecord, error) {
	query := `SELECT ` + a9PaymentSelectColumns + ` FROM a9_payments WHERE id = $1`
	args := []any{id}
	if userID > 0 {
		query += ` AND user_id = $2`
		args = append(args, userID)
	}
	r, err := scanA9Payment(s.db.QueryRowContext(ctx, query, args...))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("A9_PAYMENT_NOT_FOUND", "A9 payment not found")
	}
	return r, err
}

func (s *ShopService) attachA9PaymentsToOrders(ctx context.Context, orders []ShopOrder) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]int64, 0, len(orders))
	for _, order := range orders {
		ids = append(ids, order.ID)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	args := make([]any, len(ids))
	marks := make([]string, len(ids))
	for i, id := range ids {
		args[i] = id
		marks[i] = "$" + strconv.Itoa(i+1)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+a9PaymentSelectColumns+` FROM a9_payments WHERE shop_order_id IN (`+strings.Join(marks, ",")+`)`, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	byOrder := map[int64]*A9PaymentView{}
	for rows.Next() {
		record, err := scanA9Payment(rows)
		if err != nil {
			return err
		}
		if record.ShopOrderID.Valid {
			byOrder[record.ShopOrderID.Int64] = record.view()
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for i := range orders {
		if payment, ok := byOrder[orders[i].ID]; ok {
			orders[i].A9Payment = payment
		}
	}
	return nil
}

func (s *ShopService) createA9PaymentOrder(ctx context.Context, userID, productID int64, useWallet bool) (*CreateShopOrderResult, error) {
	if useWallet {
		return nil, infraerrors.BadRequest("A9_WALLET_DEDUCTION_UNSUPPORTED", "A9 payments cannot be combined with CNY rebate balance")
	}
	if !s.a9.cfg.PaymentReady() {
		return nil, infraerrors.ServiceUnavailable("A9_PAYMENT_UNAVAILABLE", "A9 payment is not configured")
	}
	payerWallet, err := s.a9PayerWallet(ctx, userID)
	if err != nil {
		return nil, err
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := guardCheckout(ctx, tx, userID); err != nil {
		return nil, err
	}
	if err = lockA9Intent(ctx, tx, userID, "shop", productID); err != nil {
		return nil, err
	}
	shopOrderID, orderNo, priceMinor, _, err := createPendingShopOrderTx(ctx, tx, userID, productID, false)
	if err != nil {
		return nil, err
	}
	// createPendingShopOrderTx already owns the product lock. Count other
	// reserved A9 units before admitting a new buyer for a finite stock item.
	var override sql.NullInt64
	var available bool
	err = tx.QueryRowContext(ctx, `SELECT price_a9_override_raw,stock_quantity IS NULL OR stock_quantity>(
   SELECT count(*) FROM shop_orders s JOIN a9_payments a ON a.shop_order_id=s.id
   WHERE s.tenant_id=1 AND s.product_id=$1 AND s.status='pending' AND a.status<>'cancelled')
 FROM shop_products WHERE id=$1 AND tenant_id=1`, productID).Scan(&override, &available)
	if err != nil {
		return nil, err
	}
	if !available {
		return nil, infraerrors.Conflict("SHOP_PRODUCT_SOLD_OUT", "product is sold out")
	}
	priceA9Raw, err := lockedA9Quote(ctx, tx, priceMinor, override)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	expiresAt := now.Add(s.a9.cfg.PaymentTTL())
	memo := "3API:A9:" + orderNo
	if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET snapshot_commission_bps=0 WHERE id=$1`, shopOrderID); err != nil {
		return nil, err
	}
	record, err := scanA9Payment(tx.QueryRowContext(ctx, `
INSERT INTO a9_payments (tenant_id, wallet_attempted, shop_order_id, order_no, user_id, network, jetton_master,
    merchant_wallet, payer_wallet, payment_memo, amount_a9_raw, expires_at, created_at, updated_at, quote_cny_minor, quote_a9_raw)
VALUES (1, FALSE, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11, $12, $9)
RETURNING `+a9PaymentSelectColumns,
		shopOrderID, orderNo, userID, s.a9.cfg.Network, s.a9.cfg.JettonMasterRaw,
		s.a9.cfg.MerchantWalletRaw, payerWallet, memo, priceA9Raw, expiresAt, now, priceMinor))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &CreateShopOrderResult{
		ShopOrderID: shopOrderID, OrderNo: orderNo, A9Payment: record.view(),
	}, nil
}

func (s *ShopService) a9PayerWallet(ctx context.Context, userID int64) (string, error) {
	var payerWallet, bindingNetwork string
	err := s.db.QueryRowContext(ctx, `SELECT wallet_address, network FROM a9_wallet_bindings WHERE user_id = $1`, userID).Scan(&payerWallet, &bindingNetwork)
	if errors.Is(err, sql.ErrNoRows) {
		return "", infraerrors.Conflict("A9_WALLET_NOT_BOUND", "connect and bind an A9 wallet before paying with A9")
	}
	if err != nil {
		return "", err
	}
	if bindingNetwork != s.a9.cfg.Network || !a9.SameAddress(payerWallet, payerWallet) {
		return "", infraerrors.Conflict("A9_WALLET_NETWORK_MISMATCH", "wallet binding belongs to another network")
	}
	return payerWallet, nil
}

// createA9PaymentForPaymentOrder issues one A9 invoice for a unified balance
// or subscription payment order. Verification and delivery reuse the same
// strict-finality reconciler as shop A9 payments.
func (s *ShopService) createA9PaymentForPaymentOrder(
	ctx context.Context,
	tx a9CheckoutTx, cnyMinor int64, paymentOrderID int64,
	orderNo string,
	userID int64,
	orderType string,
	payerWallet string,
	amountA9Raw int64,
	now, expiresAt time.Time,
) (*A9PaymentView, error) {
	if orderType != payment.OrderTypeBalance && orderType != payment.OrderTypeSubscription {
		return nil, infraerrors.BadRequest("INVALID_A9_ORDER_TYPE", "A9 invoice supports balance or subscription payment orders")
	}
	if paymentOrderID <= 0 || orderNo == "" || userID <= 0 || payerWallet == "" || amountA9Raw <= 0 {
		return nil, infraerrors.BadRequest("INVALID_A9_INVOICE", "invalid A9 invoice input")
	}
	if !s.a9.cfg.PaymentReady() {
		return nil, infraerrors.ServiceUnavailable("A9_PAYMENT_UNAVAILABLE", "A9 payment is not configured")
	}
	memo := "3API:A9:" + orderNo
	rows, err := tx.QueryContext(ctx, `
INSERT INTO a9_payments (tenant_id, wallet_attempted, payment_order_id, order_no, user_id, network,
    jetton_master, merchant_wallet, payer_wallet, payment_memo, amount_a9_raw,
    order_type, expires_at, created_at, updated_at,quote_cny_minor,quote_a9_raw)
VALUES (1, FALSE, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12,$13,$9)
RETURNING `+a9PaymentSelectColumns,
		paymentOrderID, orderNo, userID, s.a9.cfg.Network, s.a9.cfg.JettonMasterRaw,
		s.a9.cfg.MerchantWalletRaw, payerWallet, memo, amountA9Raw, orderType, expiresAt, now, cnyMinor)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		if rows.Err() != nil {
			return nil, rows.Err()
		}
		return nil, sql.ErrNoRows
	}
	record, err := scanA9Payment(rows)
	if err != nil {
		return nil, err
	}
	return record.view(), nil
}

func (s *ShopService) GetA9Payment(ctx context.Context, userID, paymentID int64) (*A9PaymentView, error) {
	if userID <= 0 {
		return nil, infraerrors.Forbidden("FORBIDDEN", "owner required")
	}
	record, err := s.loadA9Payment(ctx, paymentID, userID)
	if err != nil {
		return nil, err
	}
	return record.view(), nil
}

// a9PaymentForPaymentOrder returns the invoice for a unified payment order so
// the user can resume an interrupted A9 checkout from My Orders.
func (s *ShopService) a9PaymentForPaymentOrder(ctx context.Context, userID, paymentOrderID int64) (*A9PaymentView, error) {
	record, err := scanA9Payment(s.db.QueryRowContext(ctx, `
SELECT `+a9PaymentSelectColumns+` FROM a9_payments
WHERE payment_order_id = $1 AND user_id = $2`, paymentOrderID, userID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.NotFound("A9_PAYMENT_NOT_FOUND", "A9 payment not found for this order")
	}
	if err != nil {
		return nil, err
	}
	return record.view(), nil
}

// Consume the single wallet attempt after all external lookups and before
// returning any payload. A lost response is ambiguous and never frees the slot.
// The binding and the entire immutable payment instruction must still match.
const a9ConsumeAttemptSQL = `
UPDATE a9_payments a SET wallet_attempted=TRUE, updated_at=clock_timestamp()
WHERE a.id=$1 AND a.user_id=$2 AND a.tenant_id=1 AND a.status='pending'
  AND NOT a.wallet_attempted AND a.tx_hash IS NULL
  AND a.quote_a9_raw=a.amount_a9_raw AND a.quote_cny_minor>0
  AND EXISTS (SELECT 1 FROM a9_payment_settings WHERE tenant_id=1 AND enabled FOR SHARE)
  AND a.expires_at>clock_timestamp() AND to_timestamp($3)>clock_timestamp()
  AND a.expires_at>=to_timestamp($3)
  AND a.network=$4 AND a.payer_wallet=$5 AND a.jetton_master=$6
  AND a.merchant_wallet=$7 AND a.amount_a9_raw=$8 AND a.payment_memo=$9
  AND EXISTS (
      SELECT 1 FROM a9_wallet_bindings b
      WHERE b.user_id=a.user_id AND b.network=a.network AND b.wallet_address=a.payer_wallet
  )
  AND (
      (a.order_type='shop' AND EXISTS (
          SELECT 1 FROM shop_orders s
          WHERE s.id=a.shop_order_id AND s.tenant_id=a.tenant_id
            AND s.user_id=a.user_id AND s.order_no=a.order_no
            AND s.snapshot_price_cny_minor=a.quote_cny_minor AND s.status='pending' AND s.payment_order_id IS NULL
      ))
      OR (a.order_type IN ('balance','subscription') AND EXISTS (
          SELECT 1 FROM payment_orders p
          WHERE p.id=a.payment_order_id AND p.payment_type='a9' AND p.order_type=a.order_type
            AND p.user_id=a.user_id AND p.out_trade_no=a.order_no AND p.status='PENDING' AND p.pay_amount*100=a.quote_cny_minor
      ))
  )`

func (s *ShopService) consumeA9WalletAttempt(ctx context.Context, userID int64, r *a9PaymentRecord, validUntil int64) error {
	if r.OrderType != payment.OrderTypeShop && !s.a9.cfg.unifiedCheckoutAllowed(userID) {
		return infraerrors.ServiceUnavailable("A9_UNIFIED_PAUSED", "A9 recharge and subscription checkout is paused")
	}
	result, err := s.db.ExecContext(ctx, a9ConsumeAttemptSQL, r.ID, userID, validUntil,
		r.Network, r.PayerWallet, r.JettonMaster, r.MerchantWallet, r.AmountA9Raw, r.PaymentMemo)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return infraerrors.Conflict("A9_PAYMENT_ALREADY_PREPARED", "wallet attempt unavailable; check the original payment")
	}
	return nil
}

func (s *ShopService) PrepareA9Payment(ctx context.Context, userID, paymentID int64) (*A9PreparedPayment, error) {
	if userID <= 0 {
		return nil, infraerrors.Forbidden("FORBIDDEN", "an authenticated wallet owner is required")
	}
	record, err := s.loadA9Payment(ctx, paymentID, userID)
	if err != nil {
		return nil, err
	}
	// Existing receipts, status queries, and settlement must still work while paused.
	if record.OrderType != payment.OrderTypeShop && !s.a9.cfg.unifiedCheckoutAllowed(userID) {
		return nil, infraerrors.ServiceUnavailable("A9_UNIFIED_PAUSED", "A9 recharge and subscription checkout is paused")
	}
	if record.WalletAttempted {
		return nil, infraerrors.Conflict("A9_PAYMENT_ALREADY_PREPARED", "wallet attempt unavailable; check the original payment")
	}
	if !s.a9.cfg.PaymentReady() {
		return nil, infraerrors.ServiceUnavailable("A9_PAYMENT_DISABLED", "A9 payment is disabled")
	}
	if s.a9.client == nil {
		return nil, infraerrors.ServiceUnavailable("A9_CHAIN_UNAVAILABLE", "TON chain service is not configured")
	}
	now := time.Now()
	if record.Status != "pending" || !record.ExpiresAt.After(now) {
		return nil, infraerrors.Conflict("A9_PAYMENT_EXPIRED", "A9 payment is no longer payable")
	}
	if record.Network != s.a9.cfg.Network ||
		!a9.SameAddress(record.JettonMaster, s.a9.cfg.JettonMasterRaw) ||
		!a9.SameAddress(record.MerchantWallet, s.a9.cfg.MerchantWalletRaw) {
		return nil, infraerrors.Conflict("A9_PAYMENT_CONFIG_MISMATCH", "A9 payment configuration changed; check the original order with support")
	}
	wallet, err := s.a9.client.JettonWalletAddress(ctx, record.PayerWallet, record.JettonMaster)
	if errors.Is(err, a9.ErrJettonWalletNotFound) {
		return nil, infraerrors.Conflict("A9_JETTON_WALLET_NOT_FOUND", "wallet has no A9 balance or is not activated")
	}
	if err != nil {
		slog.Warn("A9 jetton wallet lookup failed", "payment_id", record.ID, "error", err)
		return nil, infraerrors.ServiceUnavailable("A9_CHAIN_UNAVAILABLE", "TON chain service is temporarily unavailable")
	}
	payload, err := a9.BuildJettonTransferPayload(uint64(record.AmountA9Raw), uint64(record.ID),
		record.MerchantWallet, record.PayerWallet, record.PaymentMemo)
	if err != nil {
		return nil, err
	}
	validUntil := now.Add(5 * time.Minute)
	if record.ExpiresAt.Before(validUntil) {
		validUntil = record.ExpiresAt
	}
	if validUntil.Unix() <= now.Unix() {
		return nil, infraerrors.Conflict("A9_PAYMENT_EXPIRED", "A9 payment is no longer payable")
	}
	if err := s.consumeA9WalletAttempt(ctx, userID, record, validUntil.Unix()); err != nil {
		return nil, err
	}
	transferWallet := friendlyA9Address(wallet)
	return &A9PreparedPayment{
		InvoiceID: record.ID, ValidUntil: validUntil.Unix(), ChainID: s.a9.cfg.ChainID,
		PayerWallet: friendlyA9Address(record.PayerWallet), JettonWallet: transferWallet,
		Messages: []A9PreparedPaymentMessage{{
			Address: transferWallet, Amount: a9TransferMessageTON, Payload: payload,
		}},
	}, nil
}

type a9TransferOutcome struct {
	Matched      bool
	TxHash       string
	TxLT         string
	TxTime       int64
	ReviewReason string
}

// matchA9Transfer only returns a payment candidate when the transfer carries this
// invoice's unique query_id, exact amount, configured master and exact destination.
func matchA9Transfer(record *a9PaymentRecord, tr a9.JettonTransfer) a9TransferOutcome {
	if tr.ContradictsStatus() {
		return a9TransferOutcome{}
	}
	queryID, err := strconv.ParseUint(tr.QueryID, 10, 64)
	if err != nil || queryID != uint64(record.ID) {
		return a9TransferOutcome{}
	}
	if !a9.SameAddress(tr.Source, record.PayerWallet) || !a9.SameAddress(tr.Destination, record.MerchantWallet) ||
		!a9.SameAddress(tr.JettonMaster, record.JettonMaster) {
		return a9TransferOutcome{}
	}
	if !tr.UsableForPayment() || tr.TransactionNow <= 0 || tr.TransactionNow < record.CreatedAt.Add(-2*time.Minute).Unix() {
		return a9TransferOutcome{}
	}
	amount, err := strconv.ParseUint(tr.Amount, 10, 64)
	if err != nil || amount != uint64(record.AmountA9Raw) {
		return a9TransferOutcome{ReviewReason: "A9_AMOUNT_MISMATCH"}
	}

	if record.Status != "pending" && record.Status != "expired" && record.Status != "cancelled" {
		return a9TransferOutcome{}
	}
	hash, err := tr.HashHex()
	if err != nil || len(hash) != 64 {
		return a9TransferOutcome{}
	}
	if _, err := strconv.ParseUint(tr.TransactionLT, 10, 64); err != nil {
		return a9TransferOutcome{}
	}
	out := a9TransferOutcome{Matched: true, TxHash: hash, TxLT: tr.TransactionLT, TxTime: tr.TransactionNow}
	if tr.TransactionNow > record.ExpiresAt.Unix()+120 {
		out.ReviewReason = "A9_PAYMENT_LATE"
	}
	return out
}

func (s *ShopService) VerifyA9Payment(ctx context.Context, userID, paymentID int64) (*A9PaymentView, error) {
	if userID <= 0 {
		return nil, infraerrors.Forbidden("FORBIDDEN", "owner required")
	}
	record, err := s.loadA9Payment(ctx, paymentID, userID)
	if err != nil {
		return nil, err
	}
	record, err = s.reconcileA9Payment(ctx, record, time.Now())
	if err != nil {
		return nil, err
	}
	return record.view(), nil
}

func (s *ShopService) markA9Checked(ctx context.Context, id int64, status, lastError string, now time.Time) {
	if status == "" {
		_, _ = s.db.ExecContext(ctx, `UPDATE a9_payments SET last_checked_at=$2, last_error=$3, updated_at=$2 WHERE id=$1 AND status IN ('pending','expired')`, id, now, lastError)
		return
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE a9_payments SET status=$2, last_checked_at=$3, last_error=$4, updated_at=$3 WHERE id=$1 AND status IN ('pending','expired')`, id, status, now, lastError)
}

// If cancellation won the race, retain the verified receipt for manual
// reconciliation. Never reactivate or deliver a cancelled order automatically.
const a9SettleSQL = `
UPDATE a9_payments SET
    status=CASE WHEN status='cancelled' OR quote_cny_minor IS NULL THEN 'review' ELSE 'paid' END,
    tx_hash=$2, tx_lt=$3, paid_at=$4,
    recipient_tx_hash=$6, message_hash=$7, trace_id=$8, mc_block_seqno=$9,
    verification_version=$10, last_checked_at=NULL, next_reconcile_at=NULL,
    last_error=CASE WHEN status='cancelled' THEN 'A9_VERIFIED_AFTER_CANCELLATION' WHEN quote_cny_minor IS NULL THEN 'A9_QUOTE_REVIEW' ELSE '' END,
    updated_at=$5
WHERE id=$1 AND status IN ('pending','expired','cancelled') AND tx_hash IS NULL
RETURNING ` + a9PaymentSelectColumns

// Late transfers still need strict proof. Keep the complete receipt for
// manual review without making it eligible for automatic fulfillment.
const a9SettleLateSQL = `
UPDATE a9_payments SET status='review', tx_hash=$2, tx_lt=$3, paid_at=$4,
    recipient_tx_hash=$6, message_hash=$7, trace_id=$8, mc_block_seqno=$9,
    verification_version=$10, last_checked_at=$5,
    last_error='A9_PAYMENT_LATE', updated_at=$5
WHERE id=$1 AND status IN ('pending','expired','cancelled') AND tx_hash IS NULL
RETURNING ` + a9PaymentSelectColumns

func (s *ShopService) reconcileA9Payment(ctx context.Context, record *a9PaymentRecord, now time.Time) (*a9PaymentRecord, error) {
	if record.Status == "paid" {
		return s.retryPaidA9Payment(ctx, record)
	}
	if record.Status == "review" {
		return record, nil
	}
	if s.a9.client == nil {
		return nil, infraerrors.ServiceUnavailable("A9_CHAIN_UNAVAILABLE", "TON chain service is not configured")
	}
	start := record.CreatedAt.Add(-2 * time.Minute).Unix()
	const pageSize = 100
	var matched *a9TransferOutcome
	var matchedCandidate *a9.JettonTransfer
	reviewReason := ""
	scanComplete := false
	for page := 0; page < 10; page++ {
		rows, err := s.a9.client.ListOutgoingJettonTransfers(ctx, record.PayerWallet, record.JettonMaster, start, pageSize, page*pageSize)
		if err != nil {
			slog.Warn("A9 payment chain lookup failed", "payment_id", record.ID, "error", err)
			s.markA9Checked(ctx, record.ID, "", "A9_CHAIN_UNAVAILABLE", now)
			return nil, infraerrors.ServiceUnavailable("A9_CHAIN_UNAVAILABLE", "TON chain service is temporarily unavailable")
		}
		for _, tr := range rows {
			outcome := matchA9Transfer(record, tr)
			if outcome.Matched {
				copyOutcome := outcome
				matched = &copyOutcome
				candidateCopy := tr
				matchedCandidate = &candidateCopy
				break
			}
			if outcome.ReviewReason != "" && reviewReason == "" {
				reviewReason = outcome.ReviewReason
			}
		}
		if matched != nil {
			break
		}
		if len(rows) < pageSize {
			scanComplete = true
			break
		}
	}
	if matched != nil {
		if matchedCandidate == nil {
			return nil, infraerrors.ServiceUnavailable("A9_FINALITY_UNAVAILABLE", "A9 finality proof is unavailable")
		}
		chainID, err := strconv.ParseInt(s.a9.cfg.ChainID, 10, 64)
		if err != nil {
			return nil, infraerrors.ServiceUnavailable("A9_FINALITY_UNAVAILABLE", "A9 chain identifier is not configured")
		}
		receipt, strictErr := s.a9.client.VerifyStrictPayment(ctx, a9.StrictPaymentRequest{
			ChainID: chainID, PaymentID: uint64(record.ID), PayerOwner: record.PayerWallet,
			MerchantOwner: record.MerchantWallet, JettonMaster: record.JettonMaster,
			AmountRaw: uint64(record.AmountA9Raw), Memo: record.PaymentMemo,
			Since: start, Candidate: *matchedCandidate,
		})
		if strictErr != nil {
			var se *a9.StrictVerificationError
			if errors.As(strictErr, &se) {
				if se.Transient {
					slog.Warn("A9 strict finality service unavailable", "payment_id", record.ID, "code", se.Code, "error", se.Detail)
					s.markA9Checked(ctx, record.ID, "", "A9_FINALITY_UNAVAILABLE", now)
					return nil, infraerrors.ServiceUnavailable("A9_CHAIN_UNAVAILABLE", "TON chain finality service is temporarily unavailable")
				}
				if se.Pending {
					slog.Info("A9 strict finality not ready", "payment_id", record.ID, "code", se.Code, "detail", se.Detail)
					s.markA9Checked(ctx, record.ID, "", se.Code, now)
					return s.loadA9Payment(ctx, record.ID, 0)
				}
				slog.Error("A9 strict finality rejected evidence", "payment_id", record.ID, "code", se.Code, "detail", se.Detail)
				s.markA9Checked(ctx, record.ID, "review", se.Code, now)
				return s.loadA9Payment(ctx, record.ID, 0)
			}
			slog.Warn("A9 strict finality failed", "payment_id", record.ID, "error", strictErr)
			s.markA9Checked(ctx, record.ID, "", "A9_FINALITY_UNAVAILABLE", now)
			return nil, infraerrors.ServiceUnavailable("A9_CHAIN_UNAVAILABLE", "TON chain finality service is temporarily unavailable")
		}
		paidAt := time.Unix(receipt.VerifiedAt.Unix(), 0)
		if candidateTime := matched.TxTime; candidateTime > 0 {
			paidAt = time.Unix(candidateTime, 0)
		}
		// A single autocommitted receipt update is the durable handoff.
		// If the response is lost, the reconciler finds the unfinished target.
		settlement := a9SettleSQL
		if matched.ReviewReason == "A9_PAYMENT_LATE" {
			settlement = a9SettleLateSQL
		}
		settled, err := scanA9Payment(s.db.QueryRowContext(ctx, settlement,
			record.ID, receipt.SenderTxHash, receipt.SenderLT, paidAt, now,
			receipt.RecipientTxHash, receipt.MessageHash, receipt.TraceID, receipt.MCBlockSeqno, receipt.VerificationVer))
		if errors.Is(err, sql.ErrNoRows) {
			return s.loadA9Payment(ctx, record.ID, 0)
		}
		if err != nil {
			slog.Error("A9 payment settlement update failed", "payment_id", record.ID, "error", err)
			return nil, err
		}
		if settled.Status != "paid" {
			return settled, nil
		}
		return s.retryPaidA9Payment(ctx, settled)
	}
	if record.Status == "cancelled" {
		return record, nil
	}
	if reviewReason != "" {
		s.markA9Checked(ctx, record.ID, "review", reviewReason, now)
		return s.loadA9Payment(ctx, record.ID, 0)
	}
	if now.After(record.ExpiresAt) && scanComplete {
		// A grace deadline alone is not evidence of a complete final scan.
		if record.Status == "expired" && now.After(record.ExpiresAt.Add(a9PaymentExpiredGrace)) {
			return s.cancelExpiredA9Payment(ctx, record, now)
		}
		s.markA9Checked(ctx, record.ID, "expired", "", now)
		return s.loadA9Payment(ctx, record.ID, 0)
	}
	s.markA9Checked(ctx, record.ID, "", "", now)
	return s.loadA9Payment(ctx, record.ID, 0)
}

func (s *ShopService) fulfillPaidA9Payment(ctx context.Context, record *a9PaymentRecord, txHash string) error {
	if record.OrderType == payment.OrderTypeShop {
		if !record.ShopOrderID.Valid {
			return errors.New("A9 shop invoice has no shop_order_id")
		}
		return s.fulfillVerifiedA9ShopOrder(ctx, record, txHash)
	}
	if !record.PaymentOrderID.Valid || s.paymentService == nil {
		return errors.New("A9 payment order fulfilment is unavailable")
	}
	return s.paymentService.CompleteA9Payment(ctx, record.PaymentOrderID.Int64, record.ID, txHash)
}

// A strict receipt plus an unfinished, matching business order is the work
// item. last_error is diagnostic only: a crash can occur before writing it.
// For a virtual good, status='paid' is the handoff to manual delivery and
// must never reapply commission or inventory changes.
const a9PaidDueSQL = `
a.status='paid' AND a.tenant_id=1 AND a.verification_version=2
AND a.tx_hash IS NOT NULL AND a.tx_lt IS NOT NULL AND a.paid_at IS NOT NULL
AND a.recipient_tx_hash IS NOT NULL AND a.message_hash IS NOT NULL
AND a.trace_id IS NOT NULL AND a.mc_block_seqno>0 AND a.amount_a9_raw>0
AND a.quote_a9_raw=a.amount_a9_raw AND a.quote_cny_minor>0
AND (a.last_checked_at IS NULL OR a.last_checked_at < NOW() - INTERVAL '1 minute')
AND (
    (a.order_type='shop' AND EXISTS (
        SELECT 1 FROM shop_orders s
        WHERE s.id=a.shop_order_id AND s.tenant_id=a.tenant_id AND s.user_id=a.user_id
          AND s.order_no=a.order_no AND s.payment_order_id IS NULL
          AND s.status='pending' AND s.fulfillment_status='pending'
    ))
    OR (a.order_type IN ('balance','subscription') AND EXISTS (
        SELECT 1 FROM payment_orders p
        WHERE p.id=a.payment_order_id AND p.user_id=a.user_id AND p.out_trade_no=a.order_no
          AND p.payment_type='a9' AND p.order_type=a.order_type
          AND ((p.status IN ('PENDING','EXPIRED') AND COALESCE(p.payment_trade_no,'')='')
              OR (p.status IN ('PAID','RECHARGING','FAILED') AND p.payment_trade_no=a.tx_hash))
    ))
)`

const a9ClaimPaidSQL = `
UPDATE a9_payments a SET last_checked_at=clock_timestamp()
WHERE a.id=$1 AND a.tx_hash=$2 AND ` + a9PaidDueSQL + `
RETURNING last_checked_at`

func (s *ShopService) retryPaidA9Payment(ctx context.Context, record *a9PaymentRecord) (*a9PaymentRecord, error) {
	// Throttle concurrent verify calls. The downstream transaction/lease is
	// still the final authority for granting stock, credit or a subscription.
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var claim time.Time
	err := s.db.QueryRowContext(ctx, a9ClaimPaidSQL, record.ID, record.TxHash).Scan(&claim)
	if errors.Is(err, sql.ErrNoRows) {
		return s.loadA9Payment(ctx, record.ID, 0)
	}
	if err != nil {
		return nil, err
	}
	lastError := ""
	if err := s.fulfillPaidA9Payment(ctx, record, record.TxHash); err != nil {
		slog.Error("A9 paid order fulfilment failed", "payment_id", record.ID, "order_type", record.OrderType, "error", err)
		lastError = a9FulfillmentErrorPrefix + err.Error()
	}
	if _, err := s.db.ExecContext(ctx, `
UPDATE a9_payments SET last_error=$4, updated_at=clock_timestamp()
WHERE id=$1 AND tx_hash=$2 AND last_checked_at=$3 AND status='paid'`,
		record.ID, record.TxHash, claim, lastError); err != nil {
		return nil, err
	}
	return s.loadA9Payment(ctx, record.ID, 0)
}

const a9CancelInvoiceSQL = `
UPDATE a9_payments SET status='cancelled', last_checked_at=$2, last_error='', updated_at=$2
WHERE id=$1 AND tenant_id=1 AND status='expired' AND tx_hash IS NULL
  AND expires_at < $2::timestamptz - INTERVAL '24 hours'`

const a9CancelShopSQL = `
UPDATE shop_orders SET status='cancelled', updated_at=$2
WHERE id=$1 AND tenant_id=1 AND status='pending' AND user_id=$3 AND order_no=$4
  AND fulfillment_status='pending' AND payment_order_id IS NULL`

// The ordinary payment expiry worker can already have made this transition.
const a9ExpireOrderSQL = `
UPDATE payment_orders SET status='EXPIRED', updated_at=$2
WHERE id=$1 AND user_id=$3 AND out_trade_no=$4 AND order_type=$5 AND payment_type='a9'
  AND status IN ('PENDING','EXPIRED') AND COALESCE(payment_trade_no,'')=''`

// Close both records or neither. Never close a business order when a
// concurrent verifier already settled its A9 invoice.
func (s *ShopService) cancelExpiredA9Payment(ctx context.Context, record *a9PaymentRecord, now time.Time) (*a9PaymentRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, a9CancelInvoiceSQL, record.ID, now)
	if err != nil {
		return nil, err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected != 1 {
		if err := tx.Rollback(); err != nil {
			return nil, err
		}
		return s.loadA9Payment(ctx, record.ID, 0)
	}
	switch {
	case record.OrderType == payment.OrderTypeShop && record.ShopOrderID.Valid && !record.PaymentOrderID.Valid:
		result, err = tx.ExecContext(ctx, a9CancelShopSQL, record.ShopOrderID.Int64, now, record.UserID, record.OrderNo)
	case (record.OrderType == payment.OrderTypeBalance || record.OrderType == payment.OrderTypeSubscription) &&
		record.PaymentOrderID.Valid && !record.ShopOrderID.Valid:
		result, err = tx.ExecContext(ctx, a9ExpireOrderSQL, record.PaymentOrderID.Int64, now, record.UserID, record.OrderNo, record.OrderType)
	default:
		return nil, errors.New("A9 invoice target mismatch")
	}
	if err != nil {
		return nil, err
	}
	affected, err = result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected != 1 {
		return nil, infraerrors.Conflict("A9_TARGET_STATUS_CONFLICT", "order cannot be closed with this invoice")
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.loadA9Payment(ctx, record.ID, 0)
}

// Reserve the next scan in the same statement that selects the batch.
// A failed or interrupted lookup cannot permanently pin the first 25 IDs.
// This is a scheduling hint only; receipt CAS and order locks guard effects.
const a9ReconcileBatchSQL = `
WITH due AS (
    SELECT a.id FROM a9_payments a
    WHERE a.status IN ('pending','expired','paid','cancelled')
      AND COALESCE(a.next_reconcile_at,a.created_at) <= NOW()
      AND ((a.status='cancelled' AND a.tx_hash IS NULL) OR a.status='pending'
          OR (a.status='expired' AND (a.last_checked_at IS NULL
              OR a.last_checked_at < NOW() - INTERVAL '1 minute'))
          OR (` + a9PaidDueSQL + `))
    ORDER BY COALESCE(a.next_reconcile_at,a.created_at), a.id
    LIMIT 25 FOR UPDATE OF a SKIP LOCKED
)
UPDATE a9_payments a SET next_reconcile_at=NOW()+INTERVAL '15 seconds'
FROM due WHERE a.id=due.id RETURNING a.id, a.next_reconcile_at`

// Lease only the next job, not 25 slow lookups in advance. A second
// instance cannot rotate a long tail without ever starting that work.
var a9NextJobSQL = strings.Replace(a9ReconcileBatchSQL, "LIMIT 25", "LIMIT 1", 1)

// Keep four out of every five slots available to open payments and paid
// handoffs. The fifth always uses the original oldest-first queue so late
// receipts are not starved. A vacant priority slot is never wasted.
var a9CurrentJobSQL = strings.Replace(a9NextJobSQL,
	"WHERE a.status IN ('pending','expired','paid','cancelled')",
	"WHERE a.status IN ('pending','paid')", 1)

func (s *ShopService) reserveA9Job(ctx context.Context, slot int) (id int64, due time.Time, err error) {
	if slot%5 != 4 {
		err = s.db.QueryRowContext(ctx, a9CurrentJobSQL).Scan(&id, &due)
		if !errors.Is(err, sql.ErrNoRows) {
			return
		}
	}
	err = s.db.QueryRowContext(ctx, a9NextJobSQL).Scan(&id, &due)
	return
}

func (s *ShopService) reconcileA9Payments(ctx context.Context) {
	for slot := range 25 {
		if ctx.Err() != nil {
			return
		}
		id, due, err := s.reserveA9Job(ctx, slot)
		if errors.Is(err, sql.ErrNoRows) {
			return
		}
		if err != nil {
			slog.Warn("A9 payment reconciliation query failed", "error", err)
			return
		}
		s.reconcileScheduledA9Payment(ctx, id, due)
	}
}

// Each reservation must win a second compare-and-swap immediately before
// work starts. Slow earlier items must not let a stale batch steal a later
// pick from a new worker. The active window outlasts the per-item timeout.
const a9BeginScanSQL = `
UPDATE a9_payments SET next_reconcile_at=clock_timestamp()+INTERVAL '35 seconds'
WHERE id=$1 AND next_reconcile_at=$2 AND status IN ('pending','expired','paid','cancelled')
RETURNING next_reconcile_at`

func (s *ShopService) reconcileScheduledA9Payment(ctx context.Context, id int64, reservation time.Time) {
	callCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var activeUntil time.Time
	err := s.db.QueryRowContext(callCtx, a9BeginScanSQL, id, reservation).Scan(&activeUntil)
	if errors.Is(err, sql.ErrNoRows) {
		return
	}
	if err != nil {
		slog.Warn("A9 scan claim failed", "payment_id", id, "error", err)
		return
	}
	record, err := s.loadA9Payment(callCtx, id, 0)
	if err == nil {
		_, err = s.reconcileA9Payment(callCtx, record, time.Now())
	}
	if err != nil {
		slog.Warn("A9 scan failed", "payment_id", id, "error", err)
		return
	}
	// Never release a later worker's reservation. A timeout needs no cleanup.
	if _, err := s.db.ExecContext(callCtx, `
UPDATE a9_payments SET next_reconcile_at=CASE WHEN status='cancelled' THEN NOW()+INTERVAL '1 hour' ELSE LEAST(next_reconcile_at,NOW()+INTERVAL '15 seconds') END
WHERE id=$1 AND next_reconcile_at=$2`, id, activeUntil); err != nil {
		slog.Warn("A9 scan reschedule failed", "payment_id", id, "error", err)
	}
}

// StartA9Reconciler polls pending/retryable A9 invoices and settles verified ones.
func (s *ShopService) StartA9Reconciler(ctx context.Context) {
	if s == nil || s.db == nil || s.a9.cfg.ConfigError != "" || ctx == nil {
		return
	}
	s.a9.once.Do(func() {
		go func() {
			timer := time.NewTimer(5 * time.Second)
			defer timer.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				case <-timer.C:
					s.reconcileA9Payments(ctx)
					timer.Reset(15 * time.Second)
				}
			}
		}()
	})
}
