package a9

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tonaddress "github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

const (
	opJettonTransfer         uint64 = 0x0f8a7ea5
	opJettonInternalTransfer uint64 = 0x178d4519
)

// StrictVerificationError separates three cases for the reconciler:
//   - Transient: RPC/indexer unavailable, retry later and surface unavailable.
//   - Pending: evidence is not present/final yet, leave the invoice pending.
//   - neither: contradictory or failed on-chain evidence; manual review.
type StrictVerificationError struct {
	Code      string
	Detail    string
	Pending   bool
	Transient bool
}

func (e *StrictVerificationError) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail != "" {
		return e.Code + ": " + e.Detail
	}
	return e.Code
}

func strictErr(code, detail string, pending, transient bool) *StrictVerificationError {
	return &StrictVerificationError{Code: code, Detail: detail, Pending: pending, Transient: transient}
}

// StrictPaymentRequest describes a buyer→merchant A9 payment candidate found by
// the indexer. VerifyStrictPayment does not trust the indexer row; it proves the
// transfer again from finalized sender/receiver transactions on both jetton wallets.
type StrictPaymentRequest struct {
	ChainID       int64
	PaymentID     uint64
	PayerOwner    string
	MerchantOwner string
	JettonMaster  string
	AmountRaw     uint64
	Memo          string
	Since         int64
	Candidate     JettonTransfer
}

// StrictReceipt is durable evidence from the pinned sender and receiver wallet
// transactions. It is stored with the paid invoice for later reconciliation.
type StrictReceipt struct {
	ChainID         int64
	Master          string
	PayerOwner      string
	MerchantOwner   string
	SenderWallet    string
	RecipientWallet string
	AmountRaw       uint64
	QueryID         uint64
	Memo            string
	MessageHash     string
	SenderTxHash    string
	RecipientTxHash string
	TraceID         string
	SenderLT        string
	RecipientLT     string
	MCBlockSeqno    uint64
	VerifiedAt      time.Time
	VerificationVer int
}

type v2MasterchainResponse struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error"`
	Result struct {
		Last struct {
			Workchain int    `json:"workchain"`
			Seqno     uint64 `json:"seqno"`
			RootHash  string `json:"root_hash"`
		} `json:"last"`
	} `json:"result"`
}

type v3MasterchainResponse struct {
	Last struct {
		Workchain int    `json:"workchain"`
		Seqno     uint64 `json:"seqno"`
		RootHash  string `json:"root_hash"`
		GlobalID  int64  `json:"global_id"`
	} `json:"last"`
	Error json.RawMessage `json:"error"`
}

// VerifiedMasterchainHead returns a conservative block bound confirmed by both
// TonCenter v2 and v3. A transaction is not final for 3API unless its
// mc_block_seqno is no greater than this head and it satisfies transaction proof checks.
func (c *TonCenterClient) VerifiedMasterchainHead(ctx context.Context, expectedChainID int64) (uint64, error) {
	if c == nil || c.V2BaseURL == "" {
		return 0, errors.New("TonCenter v2 URL is not configured")
	}
	var direct v2MasterchainResponse
	if err := c.doJSON(ctx, http.MethodGet, c.V2BaseURL+"/getMasterchainInfo", nil, &direct); err != nil {
		return 0, err
	}
	if !direct.OK || direct.Error != "" {
		return 0, fmt.Errorf("TonCenter v2 getMasterchainInfo failed: %s", direct.Error)
	}
	var indexed v3MasterchainResponse
	if err := c.doJSON(ctx, http.MethodGet, c.BaseURL+"/masterchainInfo", nil, &indexed); err != nil {
		return 0, err
	}
	if rawJSONHasValue(indexed.Error) {
		return 0, errors.New("TonCenter v3 masterchainInfo returned an error")
	}
	if direct.Result.Last.Workchain != -1 || indexed.Last.Workchain != -1 {
		return 0, errors.New("masterchain head is not workchain -1")
	}
	if indexed.Last.GlobalID != expectedChainID {
		return 0, fmt.Errorf("masterchain global_id %d does not match expected network %d", indexed.Last.GlobalID, expectedChainID)
	}
	if direct.Result.Last.Seqno == 0 || direct.Result.Last.Seqno > math.MaxUint32 ||
		indexed.Last.Seqno == 0 || indexed.Last.Seqno > math.MaxUint32 {
		return 0, errors.New("invalid masterchain sequence number")
	}
	v2Root, err := normalizeTONHash(direct.Result.Last.RootHash)
	if err != nil {
		return 0, errors.New("invalid v2 masterchain root hash")
	}
	v3Root, err := normalizeTONHash(indexed.Last.RootHash)
	if err != nil {
		return 0, errors.New("invalid v3 masterchain root hash")
	}
	if direct.Result.Last.Seqno == indexed.Last.Seqno && v2Root != v3Root {
		return 0, errors.New("v2/v3 masterchain roots disagree at the same seqno")
	}
	if direct.Result.Last.Seqno < indexed.Last.Seqno {
		return direct.Result.Last.Seqno, nil
	}
	return indexed.Last.Seqno, nil
}

type v2RunGetMethodResponse struct {
	OK     bool   `json:"ok"`
	Error  string `json:"error"`
	Result struct {
		ExitCode int               `json:"exit_code"`
		Stack    []json.RawMessage `json:"stack"`
	} `json:"result"`
}

// getJettonWalletAddress asks the configured Jetton master for the canonical
// wallet of an owner via the v2 get-method, then validates the returned address
// against the owner and master passed into the proof.
func (c *TonCenterClient) getJettonWalletAddress(ctx context.Context, master, owner string) (string, error) {
	masterRaw, err := NormalizeAddress(master)
	if err != nil {
		return "", err
	}
	ownerParsed, err := ParseAddress(owner)
	if err != nil || ownerParsed.Workchain != 0 {
		return "", errors.New("owner is not a Basechain TON address")
	}
	ownerSlice := base64.StdEncoding.EncodeToString(
		cell.BeginCell().MustStoreAddr(tonaddress.NewAddress(0, 0, append([]byte(nil), ownerParsed.Hash[:]...))).EndCell().ToBOC(),
	)
	payload, err := json.Marshal(map[string]any{
		"address": masterRaw,
		"method":  "get_wallet_address",
		"stack":   []any{[]any{"tvm.Slice", ownerSlice}},
	})
	if err != nil {
		return "", err
	}
	var response v2RunGetMethodResponse
	if err := c.doJSON(ctx, http.MethodPost, c.V2BaseURL+"/runGetMethod", payload, &response); err != nil {
		return "", err
	}
	if !response.OK || response.Error != "" || response.Result.ExitCode != 0 || len(response.Result.Stack) != 1 {
		return "", fmt.Errorf("get_wallet_address failed (ok=%t exit=%d error=%s)", response.OK, response.Result.ExitCode, response.Error)
	}
	wallet, err := decodeStackAddress(response.Result.Stack[0])
	if err != nil {
		return "", fmt.Errorf("decode get_wallet_address: %w", err)
	}
	if wallet == "" {
		return "", errors.New("empty jetton wallet address")
	}
	return wallet, nil
}

func decodeStackAddress(item json.RawMessage) (string, error) {
	var tuple []json.RawMessage
	if err := json.Unmarshal(item, &tuple); err != nil || len(tuple) < 2 {
		return "", errors.New("invalid stack tuple")
	}
	var kind string
	if err := json.Unmarshal(tuple[0], &kind); err != nil || (kind != "cell" && kind != "slice") {
		return "", errors.New("address stack item is not a cell/slice")
	}
	var payload struct {
		Bytes string `json:"bytes"`
	}
	if err := json.Unmarshal(tuple[1], &payload); err != nil || payload.Bytes == "" {
		return "", errors.New("address stack item has no bytes")
	}
	raw, err := base64.StdEncoding.DecodeString(payload.Bytes)
	if err != nil {
		return "", errors.New("address stack bytes are not base64")
	}
	root, err := parseSingleOrdinaryCell(raw)
	if err != nil {
		return "", err
	}
	s, err := root.BeginParse()
	if err != nil {
		return "", err
	}
	addr, err := s.LoadAddr()
	if err != nil || addr == nil || addr.IsAddrNone() {
		return "", errors.New("stack cell has no standard address")
	}
	return NormalizeAddress(addr.StringRaw())
}

func parseSingleOrdinaryCell(raw []byte) (*cell.Cell, error) {
	if len(raw) == 0 || len(raw) > 96*1024 {
		return nil, errors.New("cell BoC is empty or too large")
	}
	roots, err := cell.FromBOCMultiRoot(raw)
	if err != nil || len(roots) != 1 {
		return nil, errors.New("cell BoC must have exactly one root")
	}
	root := roots[0]
	if root.GetType() != cell.OrdinaryCellType {
		return nil, errors.New("cell is not ordinary")
	}
	return root, nil
}

func parseBodyCell(body string) (*cell.Cell, error) {
	body = strings.TrimSpace(body)
	if body == "" || len(body) > 128*1024 {
		return nil, errors.New("message body is empty or too large")
	}
	raw, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		raw, err = base64.RawStdEncoding.DecodeString(body)
	}
	if err != nil {
		return nil, errors.New("message body is not base64")
	}
	return parseSingleOrdinaryCell(raw)
}

type v3MessageContent struct {
	Body string `json:"body"`
	Hash string `json:"hash"`
}

type v3Message struct {
	Hash           string           `json:"hash"`
	Source         string           `json:"source"`
	Destination    string           `json:"destination"`
	Bounced        *bool            `json:"bounced"`
	Opcode         string           `json:"opcode"`
	Value          string           `json:"value"`
	CreatedLT      string           `json:"created_lt"`
	MessageContent v3MessageContent `json:"message_content"`
}

type v3Transaction struct {
	Hash               string         `json:"hash"`
	Account            string         `json:"account"`
	LT                 string         `json:"lt"`
	Now                int64          `json:"now"`
	MCBlockSeqno       uint64         `json:"mc_block_seqno"`
	Finality           string         `json:"finality"`
	Emulated           *bool          `json:"emulated"`
	TraceIncomplete    *bool          `json:"trace_incomplete"`
	Aborted            *bool          `json:"aborted"`
	Bounced            *bool          `json:"bounced"`
	TransactionAborted *bool          `json:"transaction_aborted"`
	TraceID            string         `json:"trace_id"`
	Description        *v3Description `json:"description"`
	InMsg              *v3Message     `json:"in_msg"`
	OutMsgs            []v3Message    `json:"out_msgs"`
}

type v3Description struct {
	Aborted   *bool        `json:"aborted"`
	ComputePH *v3ComputePH `json:"compute_ph"`
	Action    *v3Action    `json:"action"`
}

type v3ComputePH struct {
	Skipped  *bool `json:"skipped"`
	Success  bool  `json:"success"`
	ExitCode *int  `json:"exit_code"`
}

type v3Action struct {
	Success    bool `json:"success"`
	ResultCode *int `json:"result_code"`
}

// V3Transaction is exported for strict verification unit tests and chain
// evidence viewers. It is the subset of TonCenter v3 transaction evidence used here.
type V3Transaction = v3Transaction

type v3TransactionsEnvelope struct {
	Transactions []v3Transaction `json:"transactions"`
	Error        json.RawMessage `json:"error"`
	Errors       json.RawMessage `json:"errors"`
	OK           *bool           `json:"ok"`
	Success      *bool           `json:"success"`
	Code         int             `json:"code"`
}

func hasEnvelopeError(raw json.RawMessage) bool {
	value := strings.TrimSpace(string(raw))
	if value == "" || value == "null" || value == `""` || value == "[]" || value == "{}" || value == "false" {
		return false
	}
	return true
}

func (r *v3TransactionsEnvelope) validate() error {
	if r.Error != nil && rawJSONHasValue(r.Error) && hasEnvelopeError(r.Error) {
		return errors.New("indexer returned an error envelope")
	}
	if r.Errors != nil && rawJSONHasValue(r.Errors) && hasEnvelopeError(r.Errors) {
		return errors.New("indexer returned an errors envelope")
	}
	if r.OK != nil && !*r.OK {
		return errors.New("indexer returned ok=false")
	}
	if r.Success != nil && !*r.Success {
		return errors.New("indexer returned success=false")
	}
	if r.Code >= 400 {
		return fmt.Errorf("indexer returned code %d", r.Code)
	}
	return nil
}

func (c *TonCenterClient) fetchV3Transactions(ctx context.Context, path string, params url.Values) ([]v3Transaction, error) {
	if c.BaseURL == "" {
		return nil, errors.New("TonCenter v3 URL is not configured")
	}
	var envelope v3TransactionsEnvelope
	if err := c.doJSON(ctx, http.MethodGet, c.BaseURL+path+"?"+params.Encode(), nil, &envelope); err != nil {
		return nil, err
	}
	if err := envelope.validate(); err != nil {
		return nil, err
	}
	return envelope.Transactions, nil
}

func (c *TonCenterClient) fetchTransactionByAccountHash(ctx context.Context, accountRaw, hashHex string) ([]v3Transaction, error) {
	params := url.Values{}
	params.Set("account", accountRaw)
	params.Set("hash", hashHex)
	params.Set("limit", "2")
	return c.fetchV3Transactions(ctx, "/transactions", params)
}

func (c *TonCenterClient) fetchTransactionByMessage(ctx context.Context, messageHashHex string) ([]v3Transaction, error) {
	params := url.Values{}
	params.Set("msg_hash", messageHashHex)
	params.Set("direction", "in")
	params.Set("limit", "2")
	return c.fetchV3Transactions(ctx, "/transactionsByMessage", params)
}

func validPositiveUintText(value string) bool {
	if value == "" || strings.HasPrefix(value, "+") {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(value, 10, 64)
	return err == nil && n > 0
}

func opcodeEquals(value string, expected uint64) bool {
	value = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(value), "0x"))
	if value == "" {
		return false
	}
	n, err := strconv.ParseUint(value, 16, 64)
	return err == nil && n == expected
}

// validateFinalizedWalletTransaction mirrors A9's finalized wallet evidence
// checks, including successful compute/action phases and a masterchain block.
func validateFinalizedWalletTransaction(tx *v3Transaction, expectedAccount string, fromTime int64, throughBlock uint64) (string, *StrictVerificationError) {
	if tx == nil {
		return "", strictErr("A9_FINALITY_TX_NOT_INDEXED", "transaction is not indexed yet", true, false)
	}
	txHash, err := normalizeTONHash(tx.Hash)
	if err != nil {
		return "", strictErr("A9_FINALITY_BAD_TX_HASH", err.Error(), false, false)
	}
	account, err := NormalizeAddress(expectedAccount)
	if err != nil || !SameAddress(tx.Account, account) {
		return "", strictErr("A9_FINALITY_TX_ACCOUNT_MISMATCH", "transaction account does not match required wallet", false, false)
	}
	if tx.Finality == "" {
		return "", strictErr("A9_FINALITY_TX_PENDING", "transaction has no finality marker", true, false)
	}
	if tx.Finality != "finalized" {
		return "", strictErr("A9_FINALITY_TX_PENDING", "transaction is not finalized", true, false)
	}
	if tx.Emulated == nil || *tx.Emulated {
		return "", strictErr("A9_FINALITY_EMULATED", "transaction must be a non-emulated on-chain transaction", false, false)
	}
	if (tx.TraceIncomplete != nil && *tx.TraceIncomplete) ||
		(tx.Aborted != nil && *tx.Aborted) || (tx.Bounced != nil && *tx.Bounced) ||
		(tx.TransactionAborted != nil && *tx.TransactionAborted) {
		return "", strictErr("A9_FINALITY_TX_FAILED", "transaction is aborted, bounced or incomplete", false, false)
	}
	if tx.Description == nil || tx.Description.Aborted == nil || *tx.Description.Aborted {
		return "", strictErr("A9_FINALITY_TX_ABORTED", "transaction description is aborted or missing", false, false)
	}
	if tx.Description.ComputePH == nil || !tx.Description.ComputePH.Success ||
		(tx.Description.ComputePH.Skipped != nil && *tx.Description.ComputePH.Skipped) ||
		(tx.Description.ComputePH.ExitCode != nil && *tx.Description.ComputePH.ExitCode != 0) {
		return "", strictErr("A9_FINALITY_COMPUTE_FAILED", "transaction compute phase did not succeed", false, false)
	}
	if tx.Description.Action == nil || !tx.Description.Action.Success ||
		(tx.Description.Action.ResultCode != nil && *tx.Description.Action.ResultCode != 0) {
		return "", strictErr("A9_FINALITY_ACTION_FAILED", "transaction action phase did not succeed", false, false)
	}
	if tx.MCBlockSeqno == 0 {
		return "", strictErr("A9_FINALITY_TX_PENDING", "transaction has no masterchain block", true, false)
	}
	if throughBlock == 0 || tx.MCBlockSeqno > throughBlock {
		return "", strictErr("A9_FINALITY_BLOCK_PENDING", "transaction masterchain block is beyond verified head", true, false)
	}
	if tx.Now <= 0 || tx.Now < fromTime {
		return "", strictErr("A9_FINALITY_TX_TIME", "transaction timestamp is before proof window", false, false)
	}
	if !validPositiveUintText(tx.LT) {
		return "", strictErr("A9_FINALITY_BAD_LT", "transaction lt is invalid", false, false)
	}
	if _, err := normalizeTONHash(tx.TraceID); err != nil {
		return "", strictErr("A9_FINALITY_BAD_TRACE", "transaction trace_id is invalid", false, false)
	}
	return txHash, nil
}

// validateInternalTransfer mirrors A9's matchesA9InternalTransfer and reads the
// complete TEP-74 InternalTransfer body rather than trusting decoded indexer fields.
func validateInternalTransfer(msg *v3Message, sourceWallet, destinationWallet, owner string, queryID, amount uint64) error {
	if msg == nil {
		return errors.New("message is missing")
	}
	if !SameAddress(msg.Source, sourceWallet) || !SameAddress(msg.Destination, destinationWallet) {
		return errors.New("internal transfer source/destination wallet mismatch")
	}
	if msg.Bounced == nil || *msg.Bounced {
		return errors.New("internal transfer message bounced")
	}
	if strings.TrimSpace(msg.Opcode) != "" && !opcodeEquals(msg.Opcode, opJettonInternalTransfer) {
		return errors.New("message opcode is not jetton internal transfer")
	}
	body, err := parseBodyCell(msg.MessageContent.Body)
	if err != nil {
		return err
	}
	s, err := body.BeginParse()
	if err != nil {
		return err
	}
	op, err := s.LoadUInt(32)
	if err != nil || op != opJettonInternalTransfer {
		return errors.New("body opcode is not jetton internal transfer")
	}
	gotQuery, err := s.LoadUInt(64)
	if err != nil || gotQuery != queryID {
		return errors.New("internal transfer query_id mismatch")
	}
	gotAmount, err := s.LoadCoins()
	if err != nil || gotAmount != amount {
		return errors.New("internal transfer amount mismatch")
	}
	from, err := s.LoadAddr()
	if err != nil || from == nil || from.IsAddrNone() {
		return errors.New("internal transfer initiator is missing")
	}
	fromRaw, err := NormalizeAddress(from.StringRaw())
	if err != nil || !SameAddress(fromRaw, owner) {
		return errors.New("internal transfer initiator owner mismatch")
	}
	return nil
}

func transferBodyHash(msg *v3Message) (string, error) {
	if msg == nil {
		return "", errors.New("message is missing")
	}
	body, err := parseBodyCell(msg.MessageContent.Body)
	if err != nil {
		return "", err
	}
	hash := hex.EncodeToString(body.Hash())
	if msg.MessageContent.Hash != "" {
		provided, err := normalizeTONHash(msg.MessageContent.Hash)
		if err != nil || provided != hash {
			return "", errors.New("message_content.hash does not match message body")
		}
	}
	return hash, nil
}

func readUTF8Text(s *cell.Slice) (string, error) {
	if _, err := s.LoadUInt(32); err != nil {
		return "", errors.New("text comment opcode is missing")
	}
	remaining := s.BitsLeft()
	if remaining == 0 || remaining%8 != 0 {
		return "", errors.New("text comment is not byte-aligned or is empty")
	}
	raw, err := s.LoadSlice(remaining)
	if err != nil || !utf8.Valid(raw) {
		return "", errors.New("text comment is not valid UTF-8")
	}
	return string(raw), nil
}

// internalTransferMemo decodes the forwarded text comment directly from the
// received InternalTransfer body, including the Either inline/ref encoding.
func internalTransferMemo(msg *v3Message) (string, error) {
	if msg == nil {
		return "", errors.New("message is missing")
	}
	body, err := parseBodyCell(msg.MessageContent.Body)
	if err != nil {
		return "", err
	}
	s, err := body.BeginParse()
	if err != nil {
		return "", err
	}
	if op, err := s.LoadUInt(32); err != nil || op != opJettonInternalTransfer {
		return "", errors.New("not an internal transfer body")
	}
	if _, err := s.LoadUInt(64); err != nil {
		return "", errors.New("internal transfer has no query_id")
	}
	if _, err := s.LoadCoins(); err != nil {
		return "", errors.New("internal transfer amount is unreadable")
	}
	if _, err := s.LoadAddr(); err != nil {
		return "", errors.New("internal transfer initiator is unreadable")
	}
	next, err := s.PreloadUInt(2)
	if err != nil {
		return "", errors.New("internal transfer response address is missing")
	}
	if next == 0 {
		if _, err := s.LoadUInt(2); err != nil {
			return "", err
		}
	} else if next != 2 {
		return "", errors.New("internal transfer response address is invalid")
	} else if _, err := s.LoadAddr(); err != nil {
		return "", errors.New("internal transfer response address is invalid")
	}
	if _, err := s.LoadCoins(); err != nil {
		return "", errors.New("internal transfer forward_ton_amount is unreadable")
	}
	referenced, err := s.LoadBoolBit()
	if err != nil {
		return "", errors.New("internal transfer forward_payload flag is missing")
	}
	if referenced {
		if s.RefsNum() != 1 || s.BitsLeft() != 0 {
			return "", errors.New("internal transfer payload ref shape is invalid")
		}
		textCell, err := s.LoadRefCell()
		if err != nil || textCell == nil || textCell.GetType() != cell.OrdinaryCellType || textCell.RefsNum() != 0 {
			return "", errors.New("internal transfer payload ref is invalid")
		}
		text, err := textCell.BeginParse()
		if err != nil {
			return "", err
		}
		return readUTF8Text(text)
	}
	if s.RefsNum() != 0 {
		return "", errors.New("inline internal transfer payload cannot have refs")
	}
	return readUTF8Text(s)
}

// VerifyStrictPayment proves a buyer→merchant A9 payment candidate. Callers must
// only settle the invoice when err == nil.
func (c *TonCenterClient) VerifyStrictPayment(ctx context.Context, req StrictPaymentRequest) (*StrictReceipt, error) {
	return c.verifyStrictPayment(ctx, req, true)
}

func (c *TonCenterClient) verifyStrictPayment(ctx context.Context, req StrictPaymentRequest, requireMemo bool) (*StrictReceipt, error) {
	wrap := func(code, detail string, pending, transient bool) (*StrictReceipt, error) {
		return nil, strictErr(code, detail, pending, transient)
	}
	if req.ChainID == 0 || req.ChainID != -239 {
		return wrap("A9_FINALITY_UNSUPPORTED_NETWORK", "strict finality supports TON mainnet only", false, false)
	}
	payer, err := NormalizeAddress(req.PayerOwner)
	if err != nil {
		return wrap("A9_FINALITY_BAD_REQUEST", "invalid payer owner", false, false)
	}
	merchant, err := NormalizeAddress(req.MerchantOwner)
	if err != nil {
		return wrap("A9_FINALITY_BAD_REQUEST", "invalid merchant owner", false, false)
	}
	master, err := NormalizeAddress(req.JettonMaster)
	if err != nil {
		return wrap("A9_FINALITY_BAD_REQUEST", "invalid jetton master", false, false)
	}
	if req.PaymentID == 0 || req.AmountRaw == 0 || req.Since <= 0 {
		return wrap("A9_FINALITY_BAD_REQUEST", "incomplete strict payment request", false, false)
	}
	candidate := req.Candidate
	candidateHash, err := normalizeTONHash(candidate.TransactionHash)
	if err != nil {
		return wrap("A9_FINALITY_BAD_CANDIDATE", "candidate transaction_hash is invalid", false, false)
	}
	if !SameAddress(candidate.Source, payer) || !SameAddress(candidate.Destination, merchant) ||
		!SameAddress(candidate.JettonMaster, master) {
		return wrap("A9_FINALITY_CANDIDATE_MISMATCH", "candidate transfer addresses/master mismatch", false, false)
	}
	candidateAmount, err := strconv.ParseUint(candidate.Amount, 10, 64)
	if err != nil || candidateAmount != req.AmountRaw {
		return wrap("A9_FINALITY_CANDIDATE_MISMATCH", "candidate amount mismatch", false, false)
	}
	candidateQID, err := strconv.ParseUint(candidate.QueryID, 10, 64)
	if err != nil || candidateQID != req.PaymentID {
		return wrap("A9_FINALITY_CANDIDATE_MISMATCH", "candidate query_id mismatch", false, false)
	}
	candidateTrace, err := normalizeTONHash(candidate.TraceID)
	if err != nil {
		return wrap("A9_FINALITY_BAD_CANDIDATE", "candidate trace_id is invalid", false, false)
	}
	if !validPositiveUintText(candidate.TransactionLT) || candidate.TransactionNow <= 0 {
		return wrap("A9_FINALITY_BAD_CANDIDATE", "candidate lt/time is invalid", false, false)
	}

	top, err := c.VerifiedMasterchainHead(ctx, req.ChainID)
	if err != nil {
		return wrap("A9_FINALITY_HEAD_UNAVAILABLE", err.Error(), false, true)
	}

	senderWallet, err := c.getJettonWalletAddress(ctx, master, payer)
	if err != nil {
		return wrap("A9_FINALITY_WALLET_RESOLVE_FAILED", "resolve sender jetton wallet: "+err.Error(), false, true)
	}
	recipientWallet, err := c.getJettonWalletAddress(ctx, master, merchant)
	if err != nil {
		return wrap("A9_FINALITY_WALLET_RESOLVE_FAILED", "resolve recipient jetton wallet: "+err.Error(), false, true)
	}
	if SameAddress(senderWallet, recipientWallet) {
		return wrap("A9_FINALITY_WALLET_MISMATCH", "sender and recipient jetton wallets are identical", false, false)
	}
	if candidate.SourceWallet != "" && !SameAddress(candidate.SourceWallet, senderWallet) {
		return wrap("A9_FINALITY_WALLET_MISMATCH", "candidate source_wallet does not match master getter", false, false)
	}
	if candidate.DestinationWallet != "" && !SameAddress(candidate.DestinationWallet, recipientWallet) {
		return wrap("A9_FINALITY_WALLET_MISMATCH", "candidate destination_wallet does not match master getter", false, false)
	}

	sentList, err := c.fetchTransactionByAccountHash(ctx, senderWallet, candidateHash)
	if err != nil {
		return wrap("A9_FINALITY_SENDER_QUERY_FAILED", err.Error(), false, true)
	}
	if len(sentList) == 0 {
		return wrap("A9_FINALITY_SENDER_TX_PENDING", "sender wallet transaction is not indexed yet", true, false)
	}
	if len(sentList) != 1 {
		return wrap("A9_FINALITY_SENDER_QUERY_AMBIGUOUS", "sender query did not return exactly one transaction", false, true)
	}
	sent := &sentList[0]
	sentHash, serr := validateFinalizedWalletTransaction(sent, senderWallet, req.Since, top)
	if serr != nil {
		return nil, serr
	}
	if sentHash != candidateHash {
		return wrap("A9_FINALITY_SENDER_HASH_MISMATCH", "returned sender transaction hash differs from candidate", false, false)
	}
	if sent.LT != candidate.TransactionLT {
		return wrap("A9_FINALITY_CANDIDATE_MISMATCH", "candidate lt differs from finalized sender tx", true, false)
	}
	if sent.Now != candidate.TransactionNow {
		return wrap("A9_FINALITY_CANDIDATE_MISMATCH", "candidate time differs from finalized sender tx", true, false)
	}
	sentTrace, _ := normalizeTONHash(sent.TraceID)
	if sentTrace != candidateTrace {
		return wrap("A9_FINALITY_TRACE_MISMATCH", "candidate trace_id differs from sender tx", false, false)
	}
	if sent.InMsg == nil || sent.InMsg.Bounced == nil || *sent.InMsg.Bounced ||
		!SameAddress(sent.InMsg.Source, payer) || !SameAddress(sent.InMsg.Destination, senderWallet) ||
		(strings.TrimSpace(sent.InMsg.Opcode) != "" && !opcodeEquals(sent.InMsg.Opcode, opJettonTransfer)) {
		return wrap("A9_FINALITY_SENDER_INMSG_INVALID", "sender tx in_msg is not the payer's jetton transfer request", false, false)
	}

	var matchedOut *v3Message
	for i := range sent.OutMsgs {
		msg := &sent.OutMsgs[i]
		if !SameAddress(msg.Source, senderWallet) || !SameAddress(msg.Destination, recipientWallet) {
			continue
		}
		if matchedOut != nil {
			return wrap("A9_FINALITY_OUTMSG_AMBIGUOUS", "multiple source wallet out_msgs target the recipient wallet", false, false)
		}
		matchedOut = msg
	}
	if matchedOut == nil {
		return wrap("A9_FINALITY_OUTMSG_PENDING", "sender tx has no internal transfer to the recipient wallet", true, false)
	}
	if err := validateInternalTransfer(matchedOut, senderWallet, recipientWallet, payer, req.PaymentID, req.AmountRaw); err != nil {
		return wrap("A9_FINALITY_OUTMSG_INVALID", err.Error(), false, false)
	}
	messageHash, err := normalizeTONHash(matchedOut.Hash)
	if err != nil {
		return wrap("A9_FINALITY_BAD_MESSAGE_HASH", "out_msg hash is invalid", false, false)
	}
	sentBodyHash, err := transferBodyHash(matchedOut)
	if err != nil {
		return wrap("A9_FINALITY_BODY_HASH_INVALID", "sender out_msg body: "+err.Error(), false, false)
	}

	receivedList, err := c.fetchTransactionByMessage(ctx, messageHash)
	if err != nil {
		return wrap("A9_FINALITY_RECEIVER_QUERY_FAILED", err.Error(), false, true)
	}
	if len(receivedList) == 0 {
		return wrap("A9_FINALITY_RECEIVER_TX_PENDING", "recipient wallet transaction is not indexed yet", true, false)
	}
	if len(receivedList) != 1 {
		return wrap("A9_FINALITY_RECEIVER_QUERY_AMBIGUOUS", "receiver query did not return exactly one transaction", false, true)
	}
	received := &receivedList[0]
	receivedHash, serr := validateFinalizedWalletTransaction(received, recipientWallet, sent.Now, top)
	if serr != nil {
		return nil, serr
	}
	if received.MCBlockSeqno < sent.MCBlockSeqno {
		return wrap("A9_FINALITY_BLOCK_ORDER", "recipient transaction is in an earlier masterchain block than sender", true, false)
	}
	receivedTrace, err := normalizeTONHash(received.TraceID)
	if err != nil || receivedTrace != candidateTrace {
		return wrap("A9_FINALITY_TRACE_MISMATCH", "recipient trace_id differs from candidate", false, false)
	}
	if received.InMsg == nil || received.InMsg.Hash == "" {
		return wrap("A9_FINALITY_RECEIVER_INMSG_INVALID", "recipient transaction has no in_msg hash", false, false)
	}
	inMsgHash, err := normalizeTONHash(received.InMsg.Hash)
	if err != nil || inMsgHash != messageHash {
		return wrap("A9_FINALITY_MESSAGE_HASH_MISMATCH", "recipient in_msg hash does not match sender out_msg hash", false, false)
	}
	if err := validateInternalTransfer(received.InMsg, senderWallet, recipientWallet, payer, req.PaymentID, req.AmountRaw); err != nil {
		return wrap("A9_FINALITY_RECEIVER_INMSG_INVALID", err.Error(), false, false)
	}
	receivedBodyHash, err := transferBodyHash(received.InMsg)
	if err != nil || receivedBodyHash != sentBodyHash {
		return wrap("A9_FINALITY_BODY_HASH_MISMATCH", "recipient in_msg body differs from sender out_msg body", false, false)
	}
	memo, err := internalTransferMemo(received.InMsg)
	if requireMemo && (err != nil || memo != req.Memo) {
		return wrap("A9_FINALITY_MEMO_MISMATCH", "on-chain forwarded memo does not match the invoice memo", false, false)
	}
	sentLT, err1 := strconv.ParseUint(sent.LT, 10, 64)
	receivedLT, err2 := strconv.ParseUint(received.LT, 10, 64)
	if err1 != nil || err2 != nil || sentLT >= receivedLT {
		return wrap("A9_FINALITY_LT_ORDER", "sender/receiver logical time order is invalid", false, false)
	}
	if sentHash == receivedHash || sentHash == messageHash || receivedHash == messageHash {
		return wrap("A9_FINALITY_HASH_ALIAS", "sender tx hash, receiver tx hash and message hash are not distinct", false, false)
	}
	return &StrictReceipt{
		ChainID: req.ChainID, Master: master, PayerOwner: payer, MerchantOwner: merchant,
		SenderWallet: senderWallet, RecipientWallet: recipientWallet,
		AmountRaw: req.AmountRaw, QueryID: req.PaymentID, Memo: req.Memo,
		MessageHash: messageHash, SenderTxHash: sentHash, RecipientTxHash: receivedHash,
		TraceID: candidateTrace, SenderLT: sent.LT, RecipientLT: received.LT,
		MCBlockSeqno: received.MCBlockSeqno, VerifiedAt: time.Now().UTC(), VerificationVer: 2,
	}, nil
}
