package a9

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestTonCenterClientReadsOutgoingTransfersAndWallet(t *testing.T) {
	var paths []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path+"?"+r.URL.RawQuery)
		require.Equal(t, "test-key", r.Header.Get("X-API-Key"))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/jetton/transfers":
			_, _ = w.Write([]byte(`{"jetton_transfers":[{"query_id":"77","source":"0:0522952c6d0846ad7f93dfb7987e5f77f02ee53290a26f9be85a50c689085932","destination":"0:7ff3530540031ce49a4f6d57aa8a56425de79ef5e54f793a29454d11fee9e4f6","amount":"1470000000000","jetton_master":"0:f9111a278b78af87534434838507b2eabe4099c42ba41c49ccc43250bc669b80","transaction_hash":"9IKErPxR08xz6vM3QniHv7JYQAiQk53chRfoIwuUTc0=","transaction_lt":"125179507000010","transaction_now":1798083488,"transaction_aborted":false}]}`))
		case "/jetton/wallets":
			_, _ = w.Write([]byte(`{"jetton_wallets":[{"address":"0:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","owner":"0:0522952c6d0846ad7f93dfb7987e5f77f02ee53290a26f9be85a50c689085932","jetton":"0:f9111a278b78af87534434838507b2eabe4099c42ba41c49ccc43250bc669b80"}]}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	client := NewTonCenterClient(server.URL, "test-key")
	rows, err := client.ListOutgoingJettonTransfers(context.Background(), "UQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9tRu", DefaultMasterForTest(), 100, 100, 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	out := matchOutcomeForTest(rows[0])
	require.True(t, out.Matched)
	require.Len(t, out.TxHash, 64)
	require.Contains(t, paths[0], "owner_address=0%3A7ff3530540031ce49a4f6d57aa8a56425de79ef5e54f793a29454d11fee9e4f6")
	require.Contains(t, paths[0], "direction=out")
	require.Contains(t, paths[0], "jetton_master=0%3Af9111a278b78af87534434838507b2eabe4099c42ba41c49ccc43250bc669b80")
	wallet, err := client.JettonWalletAddress(context.Background(), "0:0522952c6d0846ad7f93dfb7987e5f77f02ee53290a26f9be85a50c689085932", DefaultMasterForTest())
	require.NoError(t, err)
	require.Equal(t, "0:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", wallet)
}

func DefaultMasterForTest() string {
	return "0:f9111a278b78af87534434838507b2eabe4099c42ba41c49ccc43250bc669b80"
}

type a9MatchForTest struct {
	Matched bool
	TxHash  string
}

func matchOutcomeForTest(row JettonTransfer) a9MatchForTest {
	hash, err := row.HashHex()
	if err != nil || row.QueryID != "77" || !row.UsableForPayment() {
		return a9MatchForTest{}
	}
	return a9MatchForTest{Matched: true, TxHash: hash}
}

func TestTonCenterClientHonorsRateLimitAndErrors(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"ok":false,"result":"Ratelimit exceed"}`, http.StatusTooManyRequests)
	}))
	defer server.Close()
	client := NewTonCenterClient(server.URL, "")
	_, err := client.ListOutgoingJettonTransfers(context.Background(), "UQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9tRu", DefaultMasterForTest(), 100, 100, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "429")
}
