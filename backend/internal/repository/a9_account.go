package repository

import (
	"context"
	"fmt"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

var _ service.A9AccountWriter = (*userRepository)(nil)

func (r *userRepository) CreateA9WalletAccount(ctx context.Context, user *service.User, wallet service.A9WalletBinding, now time.Time) error {
	tx, err := r.client.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	txCtx := dbent.NewTxContext(ctx, tx)
	// Create starts its own transaction on a root client. Use the transaction
	// client as well as the context so all identity and credit writes join us.
	scoped := &userRepository{client: tx.Client(), sql: r.sql}
	if err := scoped.Create(txCtx, user); err != nil {
		return err
	}
	result, err := tx.Client().ExecContext(txCtx, `
INSERT INTO a9_wallet_bindings (user_id, wallet_address, network, public_key_hex, wallet_version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $6)`, user.ID, wallet.WalletRaw, wallet.Network, wallet.PublicKeyHex, wallet.WalletVersion, now)
	if err != nil {
		return fmt.Errorf("bind new A9 wallet account: %w", err)
	}
	if n, err := result.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("new wallet account binding was not inserted")
	}
	return tx.Commit()
}
