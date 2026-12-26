//go:build unit

package service

import (
	"context"
	"database/sql"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/a9"
	"github.com/stretchr/testify/require"
)

// Keep the repository import in service_test. This helper shares the disposable
// DB harness and starts after proof verification, with synthetic wallets only.
func CheckA9AuthPostgres(t *testing.T, open func(*sql.DB) UserRepository) {
	db := a9IsolatedPG18(t)
	repo := open(db)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	count := func(sql string) int {
		var n int
		require.NoError(t, db.QueryRowContext(ctx, sql).Scan(&n))
		return n
	}
	exec := func(stmt string, args ...any) {
		_, err := db.ExecContext(ctx, stmt, args...)
		require.NoError(t, err)
	}
	auth := newAuthService(nil, map[string]string{
		SettingKeyRegistrationEnabled:                 "true",
		SettingKeyDefaultBalance:                      "3.5",
		SettingKeyAuthSourceDefaultEmailGrantOnSignup: "false",
		SettingKeyDefaultSubscriptions:                `[{"group_id":12,"validity_days":7}]`,
	}, nil, nil)
	cache, grants := &a9ProvisionCache{}, &defaultSubscriptionAssignerStub{}
	auth.userRepo, auth.refreshTokenCache, auth.defaultSubAssigner = repo, cache, grants
	cfg := A9RuntimeConfig{Network: "testnet", ChainID: a9.Testnet, DappDomain: "local.invalid"}
	a, b := NewA9AuthServiceWithConfig(db, auth, cfg), NewA9AuthServiceWithConfig(db, auth, cfg)
	wallet := func(digit string) *a9.VerifyResult {
		return &a9.VerifyResult{WalletRaw: "0:" + strings.Repeat(digit, 64), PublicKeyHex: strings.Repeat("b", 64), WalletVersion: "v4r2"}
	}
	first, other := wallet("1"), wallet("2")
	// Force an instant that PostgreSQL would otherwise round up.
	now := time.Now().Truncate(time.Second).Add(999 * time.Nanosecond)
	// Migration 206 seeds a guest user. Preserve it and measure only the
	// delta of each table across rollback, creation and repeat login.
	initial := make(map[string]int)
	for _, table := range []string{"users", "auth_identities", "a9_wallet_bindings", "user_credit_accounts", "user_credit_ledger"} {
		initial[table] = count("SELECT count(*) FROM " + table)
	}
	guest := "SELECT count(*) FROM users WHERE email='guest@internal.3api.invalid' AND deleted_at IS NULL"
	require.Equal(t, 1, count(guest))
	// Fail the last SQL statement after the user, identity and ledger inserts.
	exec("ALTER TABLE a9_wallet_bindings ADD CONSTRAINT synthetic_failure CHECK(false)")
	result, err := a.loginVerifiedWallet(ctx, first, now)
	require.Error(t, err)
	require.Nil(t, result)
	for table, before := range initial {
		require.Equal(t, before, count("SELECT count(*) FROM "+table), table)
	}
	require.Equal(t, 1, count(guest))
	require.Empty(t, grants.calls)
	require.Zero(t, cache.writes)
	exec("ALTER TABLE a9_wallet_bindings DROP CONSTRAINT synthetic_failure")
	result, err = a.loginVerifiedWallet(ctx, first, now)
	require.NoError(t, err)
	require.True(t, result.NewAccount)
	require.Equal(t, result.User.ID, result.Binding.UserID)
	repeat, err := b.loginVerifiedWallet(ctx, first, now)
	require.NoError(t, err)
	require.False(t, repeat.NewAccount)
	require.Equal(t, result.User.ID, repeat.User.ID)
	require.Len(t, grants.calls, 1)
	require.Zero(t, cache.writes)
	require.Equal(t, 1, count("SELECT count(*) FROM users WHERE balance=3.5"))
	require.Equal(t, 1, count("SELECT count(*) FROM user_credit_accounts WHERE non_transferable_credit=3.5"))
	require.Equal(t, 1, count("SELECT count(*) FROM user_credit_ledger WHERE balance_after=3.5"))
	_, err = a.bindVerifiedWallet(ctx, result.User.ID, other, now)
	require.Error(t, err)

	var ids [2]int64
	for i, mail := range []string{"one@example.invalid", "two@example.invalid"} {
		u := &User{Email: mail, Username: "synthetic", PasswordHash: "unused", Role: RoleUser, Status: StatusActive, Concurrency: 1}
		require.NoError(t, repo.Create(ctx, u))
		ids[i] = u.ID
	}
	ch, err := a.IssueChallenge(ctx, "bind", ids[0], now)
	require.NoError(t, err)
	req := A9WalletVerifyRequest{Proof: a9.Proof{Payload: ch.Payload}}
	_, err = b.BindWallet(ctx, ids[1], ch.AttemptToken, req, now)
	require.ErrorContains(t, err, "another user")
	_, err = a.BindWallet(ctx, ids[0], ch.AttemptToken, req, now.Add(A9ChallengeTTL-time.Microsecond))
	require.ErrorContains(t, err, "wallet network") // Still live, invalid proof.
	_, err = a.BindWallet(ctx, ids[0], ch.AttemptToken, req, now.Add(A9ChallengeTTL))
	require.ErrorContains(t, err, "expired")
	_, err = a.BindWallet(ctx, ids[0], "other", req, now)
	require.ErrorContains(t, err, "does not match")
	require.Zero(t, count("SELECT count(*) FROM a9_auth_challenges WHERE used_at IS NOT NULL"))

	var wg sync.WaitGroup
	var failures [2]error
	start := make(chan struct{})
	for i, svc := range []*A9AuthService{a, b} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, failures[i] = svc.bindVerifiedWallet(ctx, ids[i], other, now)
		}()
	}
	close(start)
	wg.Wait()
	winner := 0
	if failures[0] != nil {
		winner = 1
	}
	require.NoError(t, failures[winner])
	require.Error(t, failures[1-winner])
	for range 2 {
		_, err = a.bindVerifiedWallet(ctx, ids[winner], other, now)
		require.NoError(t, err)
	}
	require.Equal(t, initial["a9_wallet_bindings"]+2, count("SELECT count(*) FROM a9_wallet_bindings"))
	got, err := b.loginVerifiedWallet(ctx, other, now)
	require.NoError(t, err)
	require.Equal(t, ids[winner], got.User.ID)
	// No public unlink API exists. Simulate a reviewed administrative removal.
	exec("DELETE FROM a9_wallet_bindings WHERE user_id=$1", ids[winner])
	missing, err := a.GetWallet(ctx, ids[winner])
	require.NoError(t, err)
	require.Nil(t, missing)
	_, err = b.bindVerifiedWallet(ctx, ids[1-winner], other, now)
	require.NoError(t, err)
	got, err = a.loginVerifiedWallet(ctx, other, now)
	require.NoError(t, err)
	require.Equal(t, ids[1-winner], got.User.ID)
	require.Len(t, grants.calls, 1)
	require.Equal(t, initial["users"]+3, count("SELECT count(*) FROM users"))
	require.Equal(t, 1, count(guest))
}
