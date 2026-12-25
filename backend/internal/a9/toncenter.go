package a9

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var ErrJettonWalletNotFound = errors.New("A9 jetton wallet not found")

type TonCenterClient struct {
	BaseURL string
	// V2BaseURL is used for transaction proofs, masterchain heads and
	// get-methods. It is required by strict verification.
	V2BaseURL string
	APIKey    string
	HTTP      *http.Client
}

func NewTonCenterClient(baseURL, apiKey string) *TonCenterClient {
	baseURL = strings.TrimRight(baseURL, "/")
	v2 := baseURL
	if strings.HasSuffix(baseURL, "/api/v3") {
		v2 = strings.TrimSuffix(baseURL, "/api/v3") + "/api/v2"
	}
	return &TonCenterClient{
		BaseURL:   baseURL,
		V2BaseURL: v2,
		APIKey:    apiKey,
		HTTP:      &http.Client{Timeout: 15 * time.Second},
	}
}

type JettonWalletRecord struct {
	Address string `json:"address"`
	Owner   string `json:"owner"`
	Jetton  string `json:"jetton"`
	Balance string `json:"balance"`
}

type jettonWalletsResponse struct {
	JettonWallets []JettonWalletRecord `json:"jetton_wallets"`
}

func (c *TonCenterClient) JettonWalletAddress(ctx context.Context, owner, master string) (string, error) {
	normalizedOwner, err := NormalizeAddress(owner)
	if err != nil {
		return "", err
	}
	normalizedMaster, err := NormalizeAddress(master)
	if err != nil {
		return "", err
	}
	params := url.Values{}
	params.Set("owner_address", normalizedOwner)
	params.Set("jetton_address", normalizedMaster)
	params.Set("limit", "2")
	var body jettonWalletsResponse
	if err := c.get(ctx, "/jetton/wallets?"+params.Encode(), &body); err != nil {
		return "", err
	}
	if len(body.JettonWallets) == 0 {
		return "", ErrJettonWalletNotFound
	}
	if len(body.JettonWallets) != 1 {
		return "", errors.New("multiple A9 jetton wallets returned")
	}
	record := body.JettonWallets[0]
	addr, err := NormalizeAddress(record.Address)
	if err != nil || addr == "" {
		return "", errors.New("invalid A9 jetton wallet address")
	}
	if record.Owner != "" && !SameAddress(record.Owner, normalizedOwner) {
		return "", errors.New("A9 jetton wallet owner mismatch")
	}
	if record.Jetton != "" && !SameAddress(record.Jetton, normalizedMaster) {
		return "", errors.New("A9 jetton wallet master mismatch")
	}
	return addr, nil
}

type JettonTransfer struct {
	QueryID            string          `json:"query_id"`
	Source             string          `json:"source"`
	Destination        string          `json:"destination"`
	Amount             string          `json:"amount"`
	SourceWallet       string          `json:"source_wallet"`
	DestinationWallet  string          `json:"destination_wallet"`
	JettonMaster       string          `json:"jetton_master"`
	TransactionHash    string          `json:"transaction_hash"`
	TransactionLT      string          `json:"transaction_lt"`
	TransactionNow     int64           `json:"transaction_now"`
	TransactionAborted json.RawMessage `json:"transaction_aborted"`
	TraceIncomplete    json.RawMessage `json:"trace_incomplete"`
	Aborted            json.RawMessage `json:"aborted"`
	Bounced            json.RawMessage `json:"bounced"`
	Finality           string          `json:"finality"`
	Emulated           json.RawMessage `json:"emulated"`
	TraceID            string          `json:"trace_id"`
}

type jettonTransfersResponse struct {
	JettonTransfers []JettonTransfer `json:"jetton_transfers"`
}

func (c *TonCenterClient) ListOutgoingJettonTransfers(ctx context.Context, owner, master string, startUtime int64, limit, offset int) ([]JettonTransfer, error) {
	normalizedOwner, err := NormalizeAddress(owner)
	if err != nil {
		return nil, err
	}
	normalizedMaster, err := NormalizeAddress(master)
	if err != nil {
		return nil, err
	}
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	params := url.Values{}
	params.Set("owner_address", normalizedOwner)
	params.Set("direction", "out")
	params.Set("sort", "asc")
	params.Set("start_utime", strconv.FormatInt(startUtime, 10))
	params.Set("jetton_master", normalizedMaster)
	params.Set("limit", strconv.Itoa(limit))
	params.Set("offset", strconv.Itoa(offset))
	var body jettonTransfersResponse
	if err := c.get(ctx, "/jetton/transfers?"+params.Encode(), &body); err != nil {
		return nil, err
	}
	return body.JettonTransfers, nil
}

func (c *TonCenterClient) get(ctx context.Context, path string, out any) error {
	return c.doJSON(ctx, http.MethodGet, c.BaseURL+path, nil, out)
}

func (c *TonCenterClient) doJSON(ctx context.Context, method, fullURL string, body []byte, out any) error {
	var reader io.Reader
	if body != nil {
		reader = strings.NewReader(string(body))
	}
	req, err := http.NewRequestWithContext(ctx, method, fullURL, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "3API-A9/1.0")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.APIKey != "" {
		req.Header.Set("X-API-Key", c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("toncenter status %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode toncenter response: %w", err)
	}
	return nil
}

func (t JettonTransfer) HashHex() (string, error) {
	return normalizeTONHash(t.TransactionHash)
}

func normalizeTONHash(value string) (string, error) {
	value = strings.TrimSpace(value)
	if len(value) == 64 {
		if _, err := hex.DecodeString(value); err == nil {
			return strings.ToLower(value), nil
		}
	}
	if raw, err := base64.StdEncoding.DecodeString(value); err == nil && len(raw) == 32 {
		return hex.EncodeToString(raw), nil
	}
	if raw, err := base64.RawStdEncoding.DecodeString(value); err == nil && len(raw) == 32 {
		return hex.EncodeToString(raw), nil
	}
	if raw, err := base64.RawURLEncoding.DecodeString(value); err == nil && len(raw) == 32 {
		return hex.EncodeToString(raw), nil
	}
	return "", errors.New("invalid TON transaction hash")
}

func rawJSONTrue(value json.RawMessage) bool {
	if len(value) == 0 {
		return false
	}
	return strings.TrimSpace(string(value)) == "true"
}

func rawJSONHasValue(value json.RawMessage) bool {
	if len(value) == 0 {
		return false
	}
	s := strings.TrimSpace(string(value))
	return s != "" && s != "null"
}

func rawJSONFalse(value json.RawMessage) bool {
	return rawJSONHasValue(value) && strings.TrimSpace(string(value)) == "false"
}

// UsableForPayment rejects transfer rows that are aborted, bounced, incomplete,
// emulated or not finalized. Missing optional fields are treated as old indexer output.
func (t JettonTransfer) UsableForPayment() bool {
	if rawJSONTrue(t.TransactionAborted) || rawJSONTrue(t.TraceIncomplete) ||
		rawJSONTrue(t.Aborted) || rawJSONTrue(t.Bounced) || rawJSONTrue(t.Emulated) {
		return false
	}
	if t.Finality != "" && t.Finality != "finalized" {
		return false
	}
	return true
}

func (t JettonTransfer) ContradictsStatus() bool {
	// Typed booleans in the upstream JSON mean malformed values fail to decode.
	// A present field must be boolean false; a true or non-boolean is not usable.
	for _, raw := range []json.RawMessage{t.TransactionAborted, t.TraceIncomplete, t.Aborted, t.Bounced, t.Emulated} {
		if rawJSONHasValue(raw) && !rawJSONFalse(raw) {
			return true
		}
	}
	return false
}
