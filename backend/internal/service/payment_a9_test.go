package service

import (
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestCalculateA9OrderCNY(t *testing.T) {
	_, amount, minor, err := calculateA9OrderCNY(100, "balance", 0)
	require.NoError(t, err)
	require.Equal(t, 100.0, amount)
	require.Equal(t, int64(10000), minor)

	_, amount, minor, err = calculateA9OrderCNY(399, "subscription", 0)
	require.NoError(t, err)
	require.Equal(t, 399.0, amount)
	require.Equal(t, int64(39900), minor)

	// Subscription USD→CNY conversion is opt-in, matching CNY gateways.
	_, amount, minor, err = calculateA9OrderCNY(10, "subscription", 7.2)
	require.NoError(t, err)
	require.Equal(t, 72.0, amount)
	require.Equal(t, int64(7200), minor)

	_, _, minor, err = calculateA9OrderCNY(19.99, "balance", 0)
	require.NoError(t, err)
	require.Equal(t, int64(1999), minor)

	for _, bad := range []float64{0, -1} {
		_, _, _, err = calculateA9OrderCNY(bad, "balance", 0)
		require.Error(t, err)
	}
}

func TestA9UniversalCheckoutUsesSamePriceAnchor(t *testing.T) {
	raw, _, minor, err := calculateA9OrderCNY(100, "balance", 0)
	require.NoError(t, err)
	require.Equal(t, "100.00", raw)
	priceRaw, err := computeA9PriceRaw(minor, decimal.RequireFromString("0.10"), 10_000_000)
	require.NoError(t, err)
	require.Equal(t, int64(1_000_000_000_000), priceRaw) // 1000 A9

	// The same canonical CNY amount maps to the same A9 price for subscriptions.
	_, _, subMinor, err := calculateA9OrderCNY(100, "subscription", 0)
	require.NoError(t, err)
	subRaw, err := computeA9PriceRaw(subMinor, decimal.RequireFromString("0.10"), 10_000_000)
	require.NoError(t, err)
	require.Equal(t, priceRaw, subRaw)
}
