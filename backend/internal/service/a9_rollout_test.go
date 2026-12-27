package service

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestA9UnifiedCheckoutUserIDs(t *testing.T) {
	const maxID = "9223372036854775807"
	require.Equal(t, map[int64]struct{}{1: {}, 23: {}, math.MaxInt64: {}},
		parseA9UnifiedCheckoutUserIDs(" 1, 23 , "+maxID+" "))

	for _, raw := range []string{
		"", " ", ",1", "1,", "1,,2", "1, ,2", "1,2,1", "1, 1 ",
		"1,0", "1,-2", "1,+2", "1,02", "1,1.5", "1,1e2", "1,0x10", "1,2_3",
		"1,9223372036854775808", "1,*", "1,all", "1,ALL", "1,２", "1，2",
		"1,2\n", "1,\t2", "1,2\r", "1,\x002", "1,\u00a02", "1,2 3",
	} {
		require.Nil(t, parseA9UnifiedCheckoutUserIDs(raw), "%q", raw)
	}

	ids := make([]string, 100)
	for i := range ids {
		ids[i] = strconv.Itoa(i + 1)
	}
	raw := strings.Join(ids, ",")
	require.Len(t, parseA9UnifiedCheckoutUserIDs(raw), 100)
	require.Nil(t, parseA9UnifiedCheckoutUserIDs(raw+",101"))
}

func TestA9UnifiedCheckoutAllowed(t *testing.T) {
	t.Setenv("A9_UNIFIED_CHECKOUT_ALL_USERS", "")
	t.Setenv("A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS", "741852963, 12")
	for _, off := range []string{"", "false", "TRUE", "true ", "yes", "1"} {
		t.Setenv("A9_UNIFIED_CHECKOUT_ENABLED", off)
		require.False(t, loadA9RuntimeConfig().unifiedCheckoutAllowed(12))
	}
	t.Setenv("A9_UNIFIED_CHECKOUT_ENABLED", "true")
	cfg := loadA9RuntimeConfig()
	require.True(t, cfg.unifiedCheckoutAllowed(741852963))
	require.True(t, cfg.unifiedCheckoutAllowed(12))
	for _, id := range []int64{-1, 0, 1, 2, 123} {
		require.False(t, cfg.unifiedCheckoutAllowed(id))
	}
	data, err := json.Marshal(A9RuntimeConfig{unifiedCheckoutUserIDs: cfg.unifiedCheckoutUserIDs})
	require.NoError(t, err)
	require.NotContains(t, string(data), "741852963")

	for _, invalid := range []string{"", "12,all", "12,12"} {
		t.Setenv("A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS", invalid)
		blocked := loadA9RuntimeConfig()
		require.False(t, blocked.unifiedCheckoutAllowed(12))
		require.Equal(t, cfg.PaymentReady(), blocked.PaymentReady())
		require.Equal(t, cfg.WalletLoginReady(), blocked.WalletLoginReady())
	}
	require.True(t, cfg.unifiedCheckoutAllowed(12), "a later config load must not mutate an existing snapshot")
}

func TestA9UnifiedCheckoutAllUsers(t *testing.T) {
	t.Setenv("A9_UNIFIED_CHECKOUT_ENABLED", "true")
	t.Setenv("A9_UNIFIED_CHECKOUT_ALL_USERS", "true")
	t.Setenv("A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS", "")
	all := loadA9RuntimeConfig()
	for _, id := range []int64{-1, 0, 1, 12, math.MaxInt64} {
		require.Equal(t, id > 0, all.unifiedCheckoutAllowed(id))
	}

	for _, tc := range []struct {
		mode, ids     string
		listed, other bool
	}{
		{"", "12", true, false},
		{"false", "12", true, false},
		{"false", "", false, false},
		{"true", "", true, true},
		{"true", "12", false, false},
		{"true", " ", false, false},
		{"true", "12,*", false, false},
		{"true", "12,12", false, false},
		{"TRUE", "", false, false},
		{" true", "", false, false},
		{"true ", "12", false, false},
		{"FALSE", "12", false, false},
		{"1", "12", false, false},
		{"yes", "12", false, false},
		{" ", "12", false, false},
	} {
		t.Setenv("A9_UNIFIED_CHECKOUT_ALL_USERS", tc.mode)
		t.Setenv("A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS", tc.ids)
		cfg := loadA9RuntimeConfig()
		require.Equal(t, tc.listed, cfg.unifiedCheckoutAllowed(12), "%+v", tc)
		require.Equal(t, tc.other, cfg.unifiedCheckoutAllowed(13), "%+v", tc)
		require.Equal(t, all.PaymentReady(), cfg.PaymentReady())
		require.Equal(t, all.WalletLoginReady(), cfg.WalletLoginReady())
	}

	t.Setenv("A9_UNIFIED_CHECKOUT_ALL_USERS", "true")
	t.Setenv("A9_UNIFIED_CHECKOUT_ALLOWED_USER_IDS", "")
	for _, off := range []string{"", "false", "TRUE", "true ", "1"} {
		t.Setenv("A9_UNIFIED_CHECKOUT_ENABLED", off)
		require.False(t, loadA9RuntimeConfig().unifiedCheckoutAllowed(12))
	}
	require.True(t, all.unifiedCheckoutAllowed(12), "an existing snapshot is immutable")
}
