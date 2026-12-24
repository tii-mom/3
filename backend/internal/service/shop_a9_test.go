package service

import (
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/a9"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
)

func TestComputeA9PriceRawUsesAnchorAndRoundsUp(t *testing.T) {
	rate := decimal.RequireFromString("0.10")
	raw, err := computeA9PriceRaw(14700, rate, 10_000_000) // ¥147
	require.NoError(t, err)
	require.Equal(t, int64(1_470_000_000_000), raw) // 1470 A9

	raw, err = computeA9PriceRaw(14700, decimal.RequireFromString("0.03"), 10_000_000)
	require.NoError(t, err)
	// 147 / 0.03 = 4900 A9 exactly.
	require.Equal(t, int64(4_900_000_000_000), raw)

	raw, err = computeA9PriceRaw(100, decimal.RequireFromString("0.03"), 10_000_000)
	require.NoError(t, err)
	// ¥1 / 0.03 = 33.333... -> ceil to 33.34 A9, never round down.
	require.Equal(t, int64(33_340_000_000), raw)

	_, err = computeA9PriceRaw(14700, decimal.Zero, 10_000_000)
	require.Error(t, err)
	_, err = computeA9PriceRaw(14700, rate, 0)
	require.Error(t, err)
}

func TestA9RuntimeConfigGivenWalletAndDefaults(t *testing.T) {
	t.Setenv("A9_MERCHANT_WALLET", "UQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9tRu")
	t.Setenv("A9_NETWORK", "mainnet")
	t.Setenv("A9_DAPP_ORIGIN", "https://3api.shop")
	t.Setenv("A9_TONCENTER_API_URL", "https://toncenter.com/api/v3")
	cfg := loadA9RuntimeConfig()
	require.Empty(t, cfg.ConfigError)
	require.True(t, cfg.PaymentReady())
	require.Equal(t, "0:7ff3530540031ce49a4f6d57aa8a56425de79ef5e54f793a29454d11fee9e4f6", cfg.MerchantWalletRaw)
	require.Equal(t, "EQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9omr", cfg.MerchantWalletFriendly)
	require.Equal(t, DefaultA9JettonMasterRaw, cfg.JettonMasterRaw)
	require.Equal(t, "3api.shop", cfg.DappDomain)
	require.Equal(t, "-239", cfg.ChainID)
}

func TestMatchA9TransferRequiresAllBindings(t *testing.T) {
	const (
		payer    = "0:0522952c6d0846ad7f93dfb7987e5f77f02ee53290a26f9be85a50c689085932"
		merchant = "0:7ff3530540031ce49a4f6d57aa8a56425de79ef5e54f793a29454d11fee9e4f6"
		master   = "0:f9111a278b78af87534434838507b2eabe4099c42ba41c49ccc43250bc669b80"
	)
	now := time.Now()
	record := &a9PaymentRecord{
		ID: 77, Status: "pending", PayerWallet: payer, MerchantWallet: merchant, JettonMaster: master,
		AmountA9Raw: 1_470_000_000_000, ExpiresAt: now.Add(30 * time.Minute), CreatedAt: now,
	}
	base := func() a9.JettonTransfer {
		return a9.JettonTransfer{
			QueryID: "77", Source: payer, Destination: merchant,
			JettonMaster: master, Amount: "1470000000000", TransactionNow: now.Unix(),
			TransactionHash: "9IKErPxR08xz6vM3QniHv7JYQAiQk53chRfoIwuUTc0=",
			TransactionLT:   "125179507000010",
		}
	}
	out := matchA9Transfer(record, base())
	require.True(t, out.Matched)
	require.Len(t, out.TxHash, 64)

	wrongQuery := base()
	wrongQuery.QueryID = "78"
	require.False(t, matchA9Transfer(record, wrongQuery).Matched)

	wrongAmount := base()
	wrongAmount.Amount = "1469999999999"
	require.Equal(t, "A9_AMOUNT_MISMATCH", matchA9Transfer(record, wrongAmount).ReviewReason)

	wrongDest := base()
	wrongDest.Destination = payer
	require.False(t, matchA9Transfer(record, wrongDest).Matched)

	aborted := base()
	aborted.TransactionAborted = []byte("true")
	require.False(t, matchA9Transfer(record, aborted).Matched)

	late := base()
	late.TransactionNow = record.ExpiresAt.Add(3 * time.Minute).Unix()
	require.Equal(t, "A9_PAYMENT_LATE", matchA9Transfer(record, late).ReviewReason)
}
