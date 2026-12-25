package a9

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
	tonaddress "github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

func strictFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile("testdata/strict/" + name)
	require.NoError(t, err)
	return data
}

func strictJSONArray(t *testing.T, value any) []any {
	t.Helper()
	items, ok := value.([]any)
	require.True(t, ok, "expected JSON array, got %T", value)
	return items
}

func strictJSONObject(t *testing.T, value any) map[string]any {
	t.Helper()
	item, ok := value.(map[string]any)
	require.True(t, ok, "expected JSON object, got %T", value)
	return item
}

// newStrictFixtureServer serves a captured real A9 mainnet transfer and its
// finalized sender/receiver transactions. Tests may replace any route's body.
func newStrictFixtureServer(t *testing.T, mutate func(path string, data []byte) ([]byte, int)) (*httptest.Server, *int32) {
	t.Helper()
	fixtures := map[string][]byte{
		"/v2/getMasterchainInfo":    strictFixture(t, "v2-head.json"),
		"/v2/runGetMethod":          strictFixture(t, "get-wallet-sender.json"),
		"/v3/masterchainInfo":       strictFixture(t, "v3-head.json"),
		"/v3/transactions":          strictFixture(t, "sender-tx.json"),
		"/v3/transactionsByMessage": strictFixture(t, "receiver-tx.json"),
	}
	walletCalls := int32(0)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "fixture-key", r.Header.Get("X-API-Key"))
		path := r.URL.Path
		data, ok := fixtures[path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		if path == "/v2/runGetMethod" {
			require.Equal(t, http.MethodPost, r.Method)
			call := atomic.AddInt32(&walletCalls, 1)
			require.LessOrEqual(t, call, int32(2))
			if call == 2 {
				data = strictFixture(t, "get-wallet-recipient.json")
			}
		}
		if path == "/v3/transactions" {
			require.Equal(t, "0:faafab42db3361546da2e91eaa408e6bbdff379548efc60cf7cb0b11513347a0", r.URL.Query().Get("account"))
			require.Equal(t, "f48284acfc51d3cc73eaf337427887bfb258400890939ddc8517e8230b944dcd", r.URL.Query().Get("hash"))
		}
		if path == "/v3/transactionsByMessage" {
			require.Equal(t, "b3bd771d50eac2790db8fb07d75010606d9b3f1816878afd49f2a2a4ef853948", r.URL.Query().Get("msg_hash"))
		}
		status := http.StatusOK
		if mutate != nil {
			if changed, changedStatus := mutate(path, data); changed != nil {
				data = changed
				if changedStatus != 0 {
					status = changedStatus
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	return server, &walletCalls
}

func strictClient(server *httptest.Server) *TonCenterClient {
	client := NewTonCenterClient(server.URL+"/v3", "fixture-key")
	client.V2BaseURL = server.URL + "/v2"
	client.HTTP = server.Client()
	return client
}

func strictFixtureRequest(t *testing.T) StrictPaymentRequest {
	t.Helper()
	var transfer struct {
		JettonTransfers []JettonTransfer `json:"jetton_transfers"`
	}
	require.NoError(t, json.Unmarshal(strictFixture(t, "transfer.json"), &transfer))
	require.Len(t, transfer.JettonTransfers, 1)
	candidate := transfer.JettonTransfers[0]
	amount, err := strconv.ParseUint(candidate.Amount, 10, 64)
	require.NoError(t, err)
	return StrictPaymentRequest{
		ChainID: -239, PaymentID: 4801814484970854203,
		PayerOwner: candidate.Source, MerchantOwner: candidate.Destination, JettonMaster: candidate.JettonMaster,
		AmountRaw: amount, Since: candidate.TransactionNow - 60, Candidate: candidate,
	}
}

func requireStrictFailure(t *testing.T, err error, code string, pending, transient bool) {
	t.Helper()
	require.Error(t, err)
	var se *StrictVerificationError
	require.True(t, errors.As(err, &se), "expected StrictVerificationError, got %T: %v", err, err)
	require.Equal(t, code, se.Code, se.Error())
	require.Equal(t, pending, se.Pending, se.Error())
	require.Equal(t, transient, se.Transient, se.Error())
}

func TestStrictMainnetRealTransferFixture(t *testing.T) {
	server, _ := newStrictFixtureServer(t, nil)
	client := strictClient(server)
	request := strictFixtureRequest(t)
	receipt, err := client.verifyStrictPayment(context.Background(), request, false)
	require.NoError(t, err)
	require.NotNil(t, receipt)
	require.Equal(t, "0:faafab42db3361546da2e91eaa408e6bbdff379548efc60cf7cb0b11513347a0", receipt.SenderWallet)
	require.Equal(t, "0:b1308bc85d0eb7e60e3f08591200f9792e9e1cb831e696a95d893ec7ae7467f9", receipt.RecipientWallet)
	require.Equal(t, request.AmountRaw, receipt.AmountRaw)
	require.Equal(t, request.PaymentID, receipt.QueryID)
	require.Equal(t, 2, receipt.VerificationVer)
	require.Equal(t, "125179507000010", receipt.SenderLT)
	require.Equal(t, "125179507000012", receipt.RecipientLT)
	require.Len(t, receipt.MessageHash, 64)
	require.Len(t, receipt.SenderTxHash, 64)
	require.Len(t, receipt.RecipientTxHash, 64)
	require.NotEqual(t, receipt.SenderTxHash, receipt.RecipientTxHash)
	require.NotEqual(t, receipt.SenderTxHash, receipt.MessageHash)
	require.NotEqual(t, receipt.RecipientTxHash, receipt.MessageHash)
}

func TestStrictProductionEntryRequiresMemo(t *testing.T) {
	server, _ := newStrictFixtureServer(t, nil)
	client := strictClient(server)
	request := strictFixtureRequest(t)
	// Production entry requires a text memo; this captured A9 payout had no payload.
	requireStrictFailure(t, func() error {
		_, err := client.VerifyStrictPayment(context.Background(), request)
		return err
	}(), "A9_FINALITY_MEMO_MISMATCH", false, false)
}

func TestStrictTransferMemoAndInternalTransferBody(t *testing.T) {
	const (
		owner           = "0:FAC1E0B90577E8526FE5A92E0F94314452C8EECEA51AD5D5402679C21C91AAD1"
		senderWallet    = "0:FAAFAB42DB3361546DA2E91EAA408E6BBDFF379548EFC60CF7CB0B11513347A0"
		recipientWallet = "0:B1308BC85D0EB7E60E3F08591200F9792E9E1CB831E696A95D893EC7AE7467F9"
		memo            = "3API:A9:C20261224TEST"
	)
	const queryID uint64 = 4242
	const amount uint64 = 1_234_000_000_000
	ownerAddr := tonaddress.MustParseRawAddr(owner)
	comment := cell.BeginCell().MustStoreUInt(0, 32).MustStoreStringSnake(memo).EndCell()
	body := cell.BeginCell().
		MustStoreUInt(opJettonInternalTransfer, 32).
		MustStoreUInt(queryID, 64).
		MustStoreCoins(amount).
		MustStoreAddr(ownerAddr).
		MustStoreAddr(ownerAddr).
		MustStoreCoins(1).
		MustStoreBoolBit(true).
		MustStoreRef(comment).
		EndCell()
	no := false
	msg := &v3Message{
		Source: senderWallet, Destination: recipientWallet, Bounced: &no, Opcode: "0x178d4519",
		MessageContent: v3MessageContent{
			Body: base64.StdEncoding.EncodeToString(body.ToBOC()),
			Hash: base64.StdEncoding.EncodeToString(body.Hash()),
		},
	}
	require.NoError(t, validateInternalTransfer(msg, senderWallet, recipientWallet, owner, queryID, amount))
	gotMemo, err := internalTransferMemo(msg)
	require.NoError(t, err)
	require.Equal(t, memo, gotMemo)
	hash, err := transferBodyHash(msg)
	require.NoError(t, err)
	require.Len(t, hash, 64)

	require.Error(t, validateInternalTransfer(msg, senderWallet, recipientWallet, owner, queryID+1, amount))
	require.Error(t, validateInternalTransfer(msg, senderWallet, recipientWallet, owner, queryID, amount+1))
	yes := true
	bounced := *msg
	bounced.Bounced = &yes
	require.Error(t, validateInternalTransfer(&bounced, senderWallet, recipientWallet, owner, queryID, amount))
}

func TestStrictRejectsAbortedSenderWithoutSettling(t *testing.T) {
	server, _ := newStrictFixtureServer(t, func(path string, data []byte) ([]byte, int) {
		if path != "/v3/transactions" {
			return nil, 0
		}
		var envelope map[string]any
		require.NoError(t, json.Unmarshal(data, &envelope))
		transactions := strictJSONArray(t, envelope["transactions"])
		require.NotEmpty(t, transactions)
		tx := strictJSONObject(t, transactions[0])
		description := strictJSONObject(t, tx["description"])
		description["aborted"] = true
		changed, err := json.Marshal(envelope)
		require.NoError(t, err)
		return changed, 200
	})
	_, err := strictClient(server).verifyStrictPayment(context.Background(), strictFixtureRequest(t), false)
	requireStrictFailure(t, err, "A9_FINALITY_TX_ABORTED", false, false)
}

func TestStrictTreatsUnfinalizedOrAheadBlockAsPending(t *testing.T) {
	t.Run("sender finality pending", func(t *testing.T) {
		server, _ := newStrictFixtureServer(t, func(path string, data []byte) ([]byte, int) {
			if path != "/v3/transactions" {
				return nil, 0
			}
			var envelope map[string]any
			require.NoError(t, json.Unmarshal(data, &envelope))
			transactions := strictJSONArray(t, envelope["transactions"])
			require.NotEmpty(t, transactions)
			tx := strictJSONObject(t, transactions[0])
			tx["finality"] = "pending"
			changed, err := json.Marshal(envelope)
			require.NoError(t, err)
			return changed, 200
		})
		_, err := strictClient(server).verifyStrictPayment(context.Background(), strictFixtureRequest(t), false)
		requireStrictFailure(t, err, "A9_FINALITY_TX_PENDING", true, false)
	})

	t.Run("tx block beyond current verified head", func(t *testing.T) {
		zeroRoot := base64.StdEncoding.EncodeToString(make([]byte, 32))
		server, _ := newStrictFixtureServer(t, func(path string, data []byte) ([]byte, int) {
			switch path {
			case "/v2/getMasterchainInfo":
				return []byte(`{"ok":true,"result":{"last":{"workchain":-1,"seqno":100,"root_hash":"` + zeroRoot + `"}}}`), 200
			case "/v3/masterchainInfo":
				return []byte(`{"last":{"workchain":-1,"seqno":101,"root_hash":"` + zeroRoot + `","global_id":-239}}`), 200
			}
			return nil, 0
		})
		_, err := strictClient(server).verifyStrictPayment(context.Background(), strictFixtureRequest(t), false)
		requireStrictFailure(t, err, "A9_FINALITY_BLOCK_PENDING", true, false)
	})

	t.Run("sender transaction not indexed yet", func(t *testing.T) {
		server, _ := newStrictFixtureServer(t, func(path string, data []byte) ([]byte, int) {
			if path == "/v3/transactions" {
				return []byte(`{"transactions":[]}`), 200
			}
			return nil, 0
		})
		_, err := strictClient(server).verifyStrictPayment(context.Background(), strictFixtureRequest(t), false)
		requireStrictFailure(t, err, "A9_FINALITY_SENDER_TX_PENDING", true, false)
	})
}

func TestStrictFailClosedOnRPCAndContradictoryEvidence(t *testing.T) {
	t.Run("RPC 503 is transient and never settles", func(t *testing.T) {
		server, _ := newStrictFixtureServer(t, func(path string, data []byte) ([]byte, int) {
			if path == "/v3/transactions" {
				return []byte(`{"error":"backend unavailable"}`), http.StatusServiceUnavailable
			}
			return nil, 0
		})
		_, err := strictClient(server).verifyStrictPayment(context.Background(), strictFixtureRequest(t), false)
		requireStrictFailure(t, err, "A9_FINALITY_SENDER_QUERY_FAILED", false, true)
	})

	t.Run("receiver account mismatch is rejected", func(t *testing.T) {
		server, _ := newStrictFixtureServer(t, func(path string, data []byte) ([]byte, int) {
			if path != "/v3/transactionsByMessage" {
				return nil, 0
			}
			var envelope map[string]any
			require.NoError(t, json.Unmarshal(data, &envelope))
			transactions := strictJSONArray(t, envelope["transactions"])
			require.NotEmpty(t, transactions)
			tx := strictJSONObject(t, transactions[0])
			tx["account"] = "0:" + strings.Repeat("1", 64)
			changed, err := json.Marshal(envelope)
			require.NoError(t, err)
			return changed, 200
		})
		_, err := strictClient(server).verifyStrictPayment(context.Background(), strictFixtureRequest(t), false)
		requireStrictFailure(t, err, "A9_FINALITY_TX_ACCOUNT_MISMATCH", false, false)
	})

	t.Run("candidate trace mismatch is rejected", func(t *testing.T) {
		server, _ := newStrictFixtureServer(t, nil)
		request := strictFixtureRequest(t)
		request.Candidate.TraceID = base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32)))
		_, err := strictClient(server).verifyStrictPayment(context.Background(), request, false)
		requireStrictFailure(t, err, "A9_FINALITY_TRACE_MISMATCH", false, false)
	})
}
