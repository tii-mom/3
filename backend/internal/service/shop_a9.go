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
	rawExact := decimal.NewFromInt(priceCNYMinor).Mul(decimal.NewFromInt(10_000_000)).Div(cnyPerA9)
	increment := decimal.NewFromInt(roundIncrementRaw)
	units := rawExact.Div(increment).Ceil()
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
	ID             int64
	TenantID       int64
	ShopOrderID    sql.NullInt64
	PaymentOrderID sql.NullInt64
	OrderType      string
	OrderNo        string
	UserID         int64
	Network        string
	JettonMaster   string
	MerchantWallet string
	PayerWallet    string
	PaymentMemo    string
	AmountA9Raw    int64
	Status         string
	TxHash         string
	TxLT           string
	PaidAt         sql.NullTime
	ExpiresAt      time.Time
	LastCheckedAt  sql.NullTime
	LastError      string
	CreatedAt      time.Time
}

func (r *a9PaymentRecord) view() *A9PaymentView {
	if r == nil {
		return nil
	}
	v := &A9PaymentView{
		ID: r.ID, OrderType: r.OrderType, OrderNo: r.OrderNo, Status: r.Status,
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
payer_wallet, payment_memo, amount_a9_raw, status, COALESCE(tx_hash, ''), COALESCE(tx_lt, ''),
paid_at, expires_at, last_checked_at, last_error, created_at, payment_order_id, order_type`

func scanA9Payment(row interface{ Scan(...any) error }) (*a9PaymentRecord, error) {
	var r a9PaymentRecord
	err := row.Scan(&r.ID, &r.TenantID, &r.ShopOrderID, &r.OrderNo, &r.UserID, &r.Network,
		&r.JettonMaster, &r.MerchantWallet, &r.PayerWallet, &r.PaymentMemo, &r.AmountA9Raw,
		&r.Status, &r.TxHash, &r.TxLT, &r.PaidAt, &r.ExpiresAt, &r.LastCheckedAt, &r.LastError, &r.CreatedAt,
		&r.PaymentOrderID, &r.OrderType)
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
	settings, err := s.loadA9PricingSettings(ctx)
	if err != nil {
		return nil, err
	}
	if !settings.Enabled {
		return nil, infraerrors.ServiceUnavailable("A9_PAYMENT_DISABLED", "A9 payment is disabled")
	}
	var priceMinor int64
	var override sql.NullInt64
	var status string
	err = s.db.QueryRowContext(ctx, `
SELECT price_cny_minor, price_a9_override_raw, status
FROM shop_products WHERE tenant_id = 1 AND id = $1 AND deleted_at IS NULL`, productID).Scan(&priceMinor, &override, &status)
	if errors.Is(err, sql.ErrNoRows) || status != "published" {
		return nil, infraerrors.NotFound("SHOP_PRODUCT_NOT_AVAILABLE", "product is not available")
	}
	if err != nil {
		return nil, err
	}
	priceA9Raw, err := computeA9PriceRaw(priceMinor, settings.CNYPerA9, settings.RoundIncrementRaw)
	if override.Valid {
		priceA9Raw = override.Int64
	}
	if err != nil || priceA9Raw <= 0 || priceA9Raw > a9MaxRaw {
		return nil, infraerrors.ServiceUnavailable("A9_PRICE_UNAVAILABLE", "A9 price is unavailable for this product")
	}
	var payerWallet, bindingNetwork string
	err = s.db.QueryRowContext(ctx, `SELECT wallet_address, network FROM a9_wallet_bindings WHERE user_id = $1`, userID).Scan(&payerWallet, &bindingNetwork)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.Conflict("A9_WALLET_NOT_BOUND", "connect an A9 wallet before paying with A9")
	}
	if err != nil {
		return nil, err
	}
	if bindingNetwork != s.a9.cfg.Network || !a9.SameAddress(payerWallet, payerWallet) {
		return nil, infraerrors.Conflict("A9_WALLET_NETWORK_MISMATCH", "wallet binding belongs to another network")
	}
	shopOrderID, orderNo, _, _, err := s.createPendingShopOrder(ctx, userID, productID, false)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	expiresAt := now.Add(s.a9.cfg.PaymentTTL())
	memo := "3API:A9:" + orderNo
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		s.abortPendingShopOrder(ctx, shopOrderID, "failed")
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `UPDATE shop_orders SET snapshot_commission_bps = 0, updated_at = NOW() WHERE id = $1`, shopOrderID); err != nil {
		s.abortPendingShopOrder(ctx, shopOrderID, "failed")
		return nil, err
	}
	record, err := scanA9Payment(tx.QueryRowContext(ctx, `
INSERT INTO a9_payments (tenant_id, shop_order_id, order_no, user_id, network, jetton_master,
    merchant_wallet, payer_wallet, payment_memo, amount_a9_raw, expires_at, created_at, updated_at)
VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11)
RETURNING `+a9PaymentSelectColumns,
		shopOrderID, orderNo, userID, s.a9.cfg.Network, s.a9.cfg.JettonMasterRaw,
		s.a9.cfg.MerchantWalletRaw, payerWallet, memo, priceA9Raw, expiresAt, now))
	if err != nil {
		_ = tx.Rollback()
		s.abortPendingShopOrder(ctx, shopOrderID, "failed")
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		s.abortPendingShopOrder(ctx, shopOrderID, "failed")
		return nil, err
	}
	return &CreateShopOrderResult{
		ShopOrderID: shopOrderID, OrderNo: orderNo, A9Payment: record.view(),
	}, nil
}

// a9PriceForCNY converts a canonical CNY-minor price into A9 raw units using
// the same pricing anchor and rounding rule as shop products.
func (s *ShopService) a9PriceForCNY(ctx context.Context, cnyMinor int64) (int64, error) {
	if !s.a9.cfg.PaymentReady() {
		return 0, infraerrors.ServiceUnavailable("A9_PAYMENT_UNAVAILABLE", "A9 payment is not configured")
	}
	settings, err := s.loadA9PricingSettings(ctx)
	if err != nil {
		return 0, err
	}
	if !settings.Enabled {
		return 0, infraerrors.ServiceUnavailable("A9_PAYMENT_DISABLED", "A9 payment is disabled")
	}
	raw, err := computeA9PriceRaw(cnyMinor, settings.CNYPerA9, settings.RoundIncrementRaw)
	if err != nil || raw <= 0 || raw > a9MaxRaw {
		return 0, infraerrors.ServiceUnavailable("A9_PRICE_UNAVAILABLE", "A9 price is unavailable for this amount")
	}
	return raw, nil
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
	paymentOrderID int64,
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
	record, err := scanA9Payment(s.db.QueryRowContext(ctx, `
INSERT INTO a9_payments (tenant_id, payment_order_id, order_no, user_id, network,
    jetton_master, merchant_wallet, payer_wallet, payment_memo, amount_a9_raw,
    order_type, expires_at, created_at, updated_at)
VALUES (1, $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
RETURNING `+a9PaymentSelectColumns,
		paymentOrderID, orderNo, userID, s.a9.cfg.Network, s.a9.cfg.JettonMasterRaw,
		s.a9.cfg.MerchantWalletRaw, payerWallet, memo, amountA9Raw, orderType, expiresAt, now))
	if err != nil {
		return nil, err
	}
	return record.view(), nil
}

func (s *ShopService) GetA9Payment(ctx context.Context, userID, paymentID int64) (*A9PaymentView, error) {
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

func (s *ShopService) PrepareA9Payment(ctx context.Context, userID, paymentID int64) (*A9PreparedPayment, error) {
	if s.a9.client == nil {
		return nil, infraerrors.ServiceUnavailable("A9_CHAIN_UNAVAILABLE", "TON chain service is not configured")
	}
	record, err := s.loadA9Payment(ctx, paymentID, userID)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	if record.Status != "pending" || !record.ExpiresAt.After(now) {
		return nil, infraerrors.Conflict("A9_PAYMENT_EXPIRED", "A9 payment is no longer payable")
	}
	if record.Network != s.a9.cfg.Network ||
		!a9.SameAddress(record.JettonMaster, s.a9.cfg.JettonMasterRaw) ||
		!a9.SameAddress(record.MerchantWallet, s.a9.cfg.MerchantWalletRaw) {
		return nil, infraerrors.Conflict("A9_PAYMENT_CONFIG_MISMATCH", "A9 payment configuration changed; create a new order")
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
	if tr.TransactionNow > record.ExpiresAt.Unix()+120 {
		return a9TransferOutcome{ReviewReason: "A9_PAYMENT_LATE"}
	}
	if record.Status != "pending" && record.Status != "expired" {
		return a9TransferOutcome{}
	}
	hash, err := tr.HashHex()
	if err != nil || len(hash) != 64 {
		return a9TransferOutcome{}
	}
	if _, err := strconv.ParseUint(tr.TransactionLT, 10, 64); err != nil {
		return a9TransferOutcome{}
	}
	return a9TransferOutcome{Matched: true, TxHash: hash, TxLT: tr.TransactionLT, TxTime: tr.TransactionNow}
}

func (s *ShopService) VerifyA9Payment(ctx context.Context, userID, paymentID int64) (*A9PaymentView, error) {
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

func (s *ShopService) reconcileA9Payment(ctx context.Context, record *a9PaymentRecord, now time.Time) (*a9PaymentRecord, error) {
	if record.Status == "paid" {
		if record.OrderType != payment.OrderTypeShop && record.LastError != "" {
			return s.retryPaidA9Payment(ctx, record, now)
		}
		return record, nil
	}
	if record.Status == "review" || record.Status == "cancelled" {
		return record, nil
	}
	if record.Status == "expired" && now.After(record.ExpiresAt.Add(a9PaymentExpiredGrace)) {
		return s.cancelExpiredA9Payment(ctx, record, now)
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
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		paidAt := time.Unix(receipt.VerifiedAt.Unix(), 0)
		if candidateTime := matched.TxTime; candidateTime > 0 {
			paidAt = time.Unix(candidateTime, 0)
		}
		result, err := tx.ExecContext(ctx, `
UPDATE a9_payments SET status='paid', tx_hash=$2, tx_lt=$3, paid_at=$4,
    recipient_tx_hash=$6, message_hash=$7, trace_id=$8, mc_block_seqno=$9,
    verification_version=$10, last_checked_at=$5, last_error='', updated_at=$5
WHERE id=$1 AND status IN ('pending','expired') AND tx_hash IS NULL`,
			record.ID, receipt.SenderTxHash, receipt.SenderLT, paidAt, now,
			receipt.RecipientTxHash, receipt.MessageHash, receipt.TraceID, receipt.MCBlockSeqno, receipt.VerificationVer)
		if err != nil {
			_ = tx.Rollback()
			slog.Error("A9 payment settlement update failed", "payment_id", record.ID, "tx_hash", receipt.SenderTxHash, "error", err)
			return nil, err
		}
		if affected, _ := result.RowsAffected(); affected != 1 {
			_ = tx.Rollback()
			return s.loadA9Payment(ctx, record.ID, 0)
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		// Fulfilment is an idempotent transaction. If it fails (for example stock
		// raced out or a balance credit error), the receipt stays paid and is
		// retried by the A9 reconciler for unified payment orders.
		if err := s.fulfillPaidA9Payment(ctx, record, receipt.SenderTxHash); err != nil {
			slog.Error("A9 paid order fulfilment failed", "payment_id", record.ID, "order_type", record.OrderType, "error", err)
			_, _ = s.db.ExecContext(ctx, `UPDATE a9_payments SET last_error=$2, last_checked_at=$3, updated_at=$3 WHERE id=$1`, record.ID, a9FulfillmentErrorPrefix+err.Error(), now)
		}
		return s.loadA9Payment(ctx, record.ID, 0)
	}
	if reviewReason != "" {
		s.markA9Checked(ctx, record.ID, "review", reviewReason, now)
		return s.loadA9Payment(ctx, record.ID, 0)
	}
	if now.After(record.ExpiresAt) && scanComplete {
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
		return s.FulfillWalletPaidOrder(ctx, record.ShopOrderID.Int64)
	}
	if !record.PaymentOrderID.Valid || s.paymentService == nil {
		return errors.New("A9 payment order fulfilment is unavailable")
	}
	return s.paymentService.CompleteA9Payment(ctx, record.PaymentOrderID.Int64, record.ID, txHash)
}

func (s *ShopService) retryPaidA9Payment(ctx context.Context, record *a9PaymentRecord, now time.Time) (*a9PaymentRecord, error) {
	if err := s.fulfillPaidA9Payment(ctx, record, record.TxHash); err != nil {
		slog.Error("A9 paid payment-order retry failed", "payment_id", record.ID, "order_type", record.OrderType, "error", err)
		_, _ = s.db.ExecContext(ctx, `UPDATE a9_payments SET last_error=$2, last_checked_at=$3, updated_at=$3 WHERE id=$1 AND status='paid'`, record.ID, a9FulfillmentErrorPrefix+err.Error(), now)
		return s.loadA9Payment(ctx, record.ID, 0)
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE a9_payments SET last_error='', last_checked_at=$2, updated_at=$2 WHERE id=$1 AND status='paid'`, record.ID, now)
	return s.loadA9Payment(ctx, record.ID, 0)
}

// cancelExpiredA9Payment closes the shop order after the late-payment grace
// window. No wallet balance was reserved for A9 orders, so there is no refund.
func (s *ShopService) cancelExpiredA9Payment(ctx context.Context, record *a9PaymentRecord, now time.Time) (*a9PaymentRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `
UPDATE a9_payments SET status='cancelled', last_checked_at=$2, last_error='',
    updated_at=$2 WHERE id=$1 AND status='expired'`, record.ID, now); err != nil {
		return nil, err
	}
	if record.OrderType == payment.OrderTypeShop {
		if !record.ShopOrderID.Valid {
			return nil, errors.New("A9 shop invoice has no shop_order_id")
		}
		if _, err := tx.ExecContext(ctx, `
UPDATE shop_orders SET status='cancelled', updated_at=$2
WHERE id=$1 AND status='pending'`, record.ShopOrderID.Int64, now); err != nil {
			return nil, err
		}
	} else if record.PaymentOrderID.Valid {
		if _, err := tx.ExecContext(ctx, `
UPDATE payment_orders SET status=$3, updated_at=$2
WHERE id=$1 AND status=$4`, record.PaymentOrderID.Int64, now, payment.OrderStatusExpired, payment.OrderStatusPending); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.loadA9Payment(ctx, record.ID, 0)
}

func (s *ShopService) reconcileA9Payments(ctx context.Context) {
	rows, err := s.db.QueryContext(ctx, `
SELECT id FROM a9_payments
WHERE status = 'pending'
   OR (status = 'expired' AND expires_at > NOW() - INTERVAL '24 hours'
       AND (last_checked_at IS NULL OR last_checked_at < NOW() - INTERVAL '1 minute'))
   OR (status = 'expired' AND expires_at <= NOW() - INTERVAL '24 hours')
   OR (status = 'paid' AND order_type <> 'shop' AND last_error <> ''
       AND (last_checked_at IS NULL OR last_checked_at < NOW() - INTERVAL '15 seconds'))
ORDER BY id LIMIT 25`)
	if err != nil {
		slog.Warn("A9 payment reconciliation query failed", "error", err)
		return
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err == nil {
			ids = append(ids, id)
		}
	}
	_ = rows.Close()
	for _, id := range ids {
		record, err := s.loadA9Payment(ctx, id, 0)
		if err != nil {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
		_, _ = s.reconcileA9Payment(callCtx, record, time.Now())
		cancel()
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
