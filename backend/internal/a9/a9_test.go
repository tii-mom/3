package a9

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type proofFixtureVector struct {
	Name      string `json:"name"`
	Address   string `json:"address"`
	Network   string `json:"network"`
	PublicKey string `json:"publicKey"`
	Proof     struct {
		Timestamp int64       `json:"timestamp"`
		Domain    ProofDomain `json:"domain"`
		Signature string      `json:"signature"`
		Payload   string      `json:"payload"`
		StateInit string      `json:"state_init"`
	} `json:"proof"`
}

func loadProofFixtures(t *testing.T) []proofFixtureVector {
	t.Helper()
	raw, err := os.ReadFile("testdata/ton-proof-fixtures.json")
	require.NoError(t, err)
	var fixture struct {
		Vectors []proofFixtureVector `json:"vectors"`
	}
	require.NoError(t, json.Unmarshal(raw, &fixture))
	require.Len(t, fixture.Vectors, 4)
	return fixture.Vectors
}

func TestVerifyTonProofRealVectors(t *testing.T) {
	for _, vector := range loadProofFixtures(t) {
		t.Run(vector.Name, func(t *testing.T) {
			result, err := VerifyTonProof(VerifyInput{
				Address: vector.Address, Network: vector.Network, PublicKey: vector.PublicKey,
				WalletStateInit: vector.Proof.StateInit,
				Proof: Proof{Timestamp: vector.Proof.Timestamp, Domain: vector.Proof.Domain,
					Signature: vector.Proof.Signature, Payload: vector.Proof.Payload},
				ExpectedNetwork: vector.Network, AllowedDomain: vector.Proof.Domain.Value,
				ExpectedPayload: vector.Proof.Payload, Now: time.Unix(vector.Proof.Timestamp, 0),
			})
			require.NoError(t, err)
			require.Equal(t, vector.Address, result.WalletRaw)
			require.Equal(t, vector.PublicKey, result.PublicKeyHex)
			require.NotEmpty(t, result.WalletVersion)
		})
	}
}

func TestVerifyTonProofRejectsTampering(t *testing.T) {
	vector := loadProofFixtures(t)[0]
	base := VerifyInput{
		Address: vector.Address, Network: vector.Network, PublicKey: vector.PublicKey,
		WalletStateInit: vector.Proof.StateInit,
		Proof: Proof{Timestamp: vector.Proof.Timestamp, Domain: vector.Proof.Domain,
			Signature: vector.Proof.Signature, Payload: vector.Proof.Payload},
		ExpectedNetwork: vector.Network, AllowedDomain: vector.Proof.Domain.Value,
		ExpectedPayload: vector.Proof.Payload, Now: time.Unix(vector.Proof.Timestamp, 0),
	}
	cases := map[string]func(*VerifyInput){
		"wrong domain":    func(in *VerifyInput) { in.AllowedDomain = "evil.example" },
		"wrong payload":   func(in *VerifyInput) { in.ExpectedPayload = "replayed-payload" },
		"stale timestamp": func(in *VerifyInput) { in.Now = time.Unix(vector.Proof.Timestamp+601, 0) },
		"wrong network":   func(in *VerifyInput) { in.Network = "-3" },
		"swapped state init": func(in *VerifyInput) {
			in.WalletStateInit = loadProofFixtures(t)[1].Proof.StateInit
		},
		"wrong reported key": func(in *VerifyInput) {
			in.PublicKey = "00" + in.PublicKey[2:]
		},
		"tampered signature": func(in *VerifyInput) {
			raw, _ := base64.StdEncoding.DecodeString(in.Proof.Signature)
			raw[0] ^= 1
			in.Proof.Signature = base64.StdEncoding.EncodeToString(raw)
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			input := base
			mutate(&input)
			_, err := VerifyTonProof(input)
			require.Error(t, err)
		})
	}
}

func TestAddressParseAndRoundTrip(t *testing.T) {
	const given = "UQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9tRu"
	raw, err := NormalizeAddress(given)
	require.NoError(t, err)
	require.Equal(t, "0:7ff3530540031ce49a4f6d57aa8a56425de79ef5e54f793a29454d11fee9e4f6", raw)
	addr, err := ParseAddress(raw)
	require.NoError(t, err)
	require.Equal(t, "EQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9omr", addr.String())
	require.True(t, SameAddress(given, "EQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9omr"))
	_, err = ParseAddress("UQB_81MFQAMc5JpPbVeqilZCXeee9eVPeTopRU0R_unk9tRv")
	require.Error(t, err)
}

func TestBuildJettonTransferPayload(t *testing.T) {
	const (
		destination = "0:7ff3530540031ce49a4f6d57aa8a56425de79ef5e54f793a29454d11fee9e4f6"
		payer       = "0:0522952c6d0846ad7f93dfb7987e5f77f02ee53290a26f9be85a50c689085932"
		memo        = "3API:A9:C20261224ABC"
	)
	const amount uint64 = 1_470_000_000_000
	const queryID uint64 = 99
	encoded, err := BuildJettonTransferPayload(amount, queryID, destination, payer, memo)
	require.NoError(t, err)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err)
	roots, err := cellFromBOCForTest(raw)
	require.NoError(t, err)
	require.Len(t, roots, 1)
	s, err := roots[0].BeginParse()
	require.NoError(t, err)
	op, err := s.LoadUInt(32)
	require.NoError(t, err)
	require.Equal(t, uint64(0x0f8a7ea5), op)
	gotQuery, err := s.LoadUInt(64)
	require.NoError(t, err)
	require.Equal(t, queryID, gotQuery)
	gotAmount, err := s.LoadCoins()
	require.NoError(t, err)
	require.Equal(t, amount, gotAmount)
	dest, err := s.LoadAddr()
	require.NoError(t, err)
	require.Equal(t, destination, dest.StringRaw())
	resp, err := s.LoadAddr()
	require.NoError(t, err)
	require.Equal(t, payer, resp.StringRaw())
	custom, err := s.LoadBoolBit()
	require.NoError(t, err)
	require.False(t, custom)
	forwardAmount, err := s.LoadCoins()
	require.NoError(t, err)
	require.Equal(t, uint64(1), forwardAmount)
	hasRef, err := s.LoadBoolBit()
	require.NoError(t, err)
	require.True(t, hasRef)
	comment, err := s.LoadRefCell()
	require.NoError(t, err)
	cs, err := comment.BeginParse()
	require.NoError(t, err)
	_, err = cs.LoadUInt(32)
	require.NoError(t, err)
	gotMemo, err := cs.LoadStringSnake()
	require.NoError(t, err)
	require.Equal(t, memo, gotMemo)
	require.Equal(t, 0, s.RefsNum())
}

func TestA9FixtureCodeHashesMatch(t *testing.T) {
	// Ensure the proof test fixture is the A9-reviewed wallet code set referenced
	// by knownWallets. This catches accidental fixture/dependency drift.
	raw, err := os.ReadFile("testdata/ton-proof-fixtures.json")
	require.NoError(t, err)
	var fixture struct {
		WalletCodes        map[string]string `json:"walletCodes"`
		ExpectedCodeHashes map[string]string `json:"expectedCodeHashes"`
	}
	require.NoError(t, json.Unmarshal(raw, &fixture))
	for version, hash := range fixture.ExpectedCodeHashes {
		boc := fixture.WalletCodes[version]
		b, err := base64.StdEncoding.DecodeString(boc)
		require.NoError(t, err)
		roots, err := cellFromBOCForTest(b)
		require.NoError(t, err)
		require.Len(t, roots, 1)
		require.Equal(t, hash, hex.EncodeToString(roots[0].Hash()))
	}
}

func TestTransferUsableForPayment(t *testing.T) {
	require.True(t, JettonTransfer{}.UsableForPayment())
	require.False(t, JettonTransfer{TransactionAborted: json.RawMessage("true")}.UsableForPayment())
	require.False(t, JettonTransfer{Finality: "pending"}.UsableForPayment())
	require.False(t, JettonTransfer{Emulated: json.RawMessage("true")}.UsableForPayment())
	require.True(t, JettonTransfer{TransactionAborted: json.RawMessage("false"), Finality: "finalized"}.UsableForPayment())
}

func TestTransferHashNormalization(t *testing.T) {
	const encoded = "9IKErPxR08xz6vM3QniHv7JYQAiQk53chRfoIwuUTc0="
	got, err := normalizeTONHash(encoded)
	require.NoError(t, err)
	require.Len(t, got, 64)
	require.Equal(t, got, func() string {
		b, _ := base64.StdEncoding.DecodeString(encoded)
		return hex.EncodeToString(b)
	}())
	_, err = normalizeTONHash("not-a-hash")
	require.Error(t, err)
}

func TestParseProofForStorageStableNumbers(t *testing.T) {
	p, err := ParseProofForStorage([]byte(`{"timestamp":1721827476,"domain":{"lengthBytes":20,"value":"winogarcia.github.io"},"signature":"abc","payload":"p"}`))
	require.NoError(t, err)
	require.Equal(t, int64(1721827476), p.Timestamp)
	require.Equal(t, "winogarcia.github.io", p.Domain.Value)
}
