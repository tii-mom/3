package service

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// This display-only setting never participates in a payment quote. Keep it
// independent of a9_payment_settings, including when an admin clears it.
const shopA9ReferenceKey = "shop_a9_usdt_per_a9"

type ShopA9Reference struct {
	USDTPerA9 string `json:"usdt_per_a9"`
}

var usdtRatePattern = regexp.MustCompile(`^(0|[1-9][0-9]{0,6})(\.[0-9]{1,12})?$`)

func normalizeShopA9Rate(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if !usdtRatePattern.MatchString(value) || strings.Trim(value, "0.") == "" {
		return "", infraerrors.BadRequest("A9_REFERENCE_INVALID", "请输入大于 0 的 USDT 单价，最多 7 位整数和 12 位小数")
	}
	if strings.Contains(value, ".") {
		value = strings.TrimSuffix(strings.TrimRight(value, "0"), ".")
	}
	return value, nil
}

func (s *ShopService) GetA9Reference(ctx context.Context) (ShopA9Reference, error) {
	var value string
	err := s.db.QueryRowContext(ctx, "SELECT value FROM settings WHERE key = $1", shopA9ReferenceKey).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return ShopA9Reference{}, nil
	}
	if err != nil {
		return ShopA9Reference{}, err
	}
	rate, err := normalizeShopA9Rate(value)
	if err != nil {
		return ShopA9Reference{}, errors.New("invalid stored A9 reference")
	}
	return ShopA9Reference{USDTPerA9: rate}, nil
}

func (s *ShopService) SetA9Reference(ctx context.Context, value string) (ShopA9Reference, error) {
	rate, err := normalizeShopA9Rate(value)
	if err != nil {
		return ShopA9Reference{}, err
	}
	_, err = s.db.ExecContext(ctx, `
INSERT INTO settings (key, value, updated_at) VALUES ($1, $2, NOW())
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value, updated_at = NOW()`, shopA9ReferenceKey, rate)
	if err != nil {
		return ShopA9Reference{}, err
	}
	return ShopA9Reference{USDTPerA9: rate}, nil
}
