package a9

import (
	"encoding/base64"
	"errors"
	"fmt"

	"github.com/xssnick/tonutils-go/address"
	"github.com/xssnick/tonutils-go/tvm/cell"
)

// BuildJettonTransferPayload creates the TEP-74 transfer body sent by a wallet to
// its own A9 JettonWallet. The returned value is a base64 BoC payload for TON Connect.
func BuildJettonTransferPayload(amountRaw, queryID uint64, destination, responseDestination, comment string) (string, error) {
	if amountRaw == 0 {
		return "", errors.New("A9 transfer amount must be positive")
	}
	if len(comment) > 90 {
		return "", errors.New("A9 payment memo is too long")
	}
	if queryID == 0 {
		return "", errors.New("A9 transfer query_id must be non-zero")
	}
	dest, err := ParseAddress(destination)
	if err != nil {
		return "", fmt.Errorf("invalid destination: %w", err)
	}
	resp, err := ParseAddress(responseDestination)
	if err != nil {
		return "", fmt.Errorf("invalid response destination: %w", err)
	}
	destAddr := address.NewAddress(0, 0, append([]byte(nil), dest.Hash[:]...))
	respAddr := address.NewAddress(0, 0, append([]byte(nil), resp.Hash[:]...))
	commentCell := cell.BeginCell().MustStoreUInt(0, 32).MustStoreStringSnake(comment).EndCell()
	body := cell.BeginCell().
		MustStoreUInt(0x0f8a7ea5, 32). // op::transfer
		MustStoreUInt(queryID, 64).    // query_id = 3API invoice id
		MustStoreCoins(amountRaw).     // amount in A9 raw units
		MustStoreAddr(destAddr).       // destination owner
		MustStoreAddr(respAddr).       // excess TON returns to payer
		MustStoreBoolBit(false).       // custom_payload: none
		MustStoreCoins(1).             // forward_ton_amount: A9 uses 1 nanoton
		MustStoreBoolBit(true).        // forward_payload: stored in ref
		MustStoreRef(commentCell).
		EndCell()
	return base64.StdEncoding.EncodeToString(body.ToBOC()), nil
}
