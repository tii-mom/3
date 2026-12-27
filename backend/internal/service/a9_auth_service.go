package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/a9"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

const (
	A9ChallengeTTL         = 15 * time.Minute
	a9SyntheticEmailDomain = "a9-wallet.invalid"
)

type A9AuthService struct {
	db   *sql.DB
	auth *AuthService
	cfg  A9RuntimeConfig
}

type A9WalletBinding struct {
	UserID        int64  `json:"-"`
	WalletRaw     string `json:"wallet_raw"`
	WalletAddress string `json:"wallet_address"`
	Network       string `json:"network"`
	PublicKeyHex  string `json:"-"`
	WalletVersion string `json:"wallet_version"`
}

type A9Challenge struct {
	Payload      string `json:"payload"`
	ExpiresAt    int64  `json:"expires_at"`
	Network      string `json:"network"`
	Domain       string `json:"domain"`
	Purpose      string `json:"purpose"`
	AttemptToken string `json:"-"`
}

type A9WalletVerifyRequest struct {
	Address         string   `json:"address"`
	Network         string   `json:"network"`
	PublicKey       string   `json:"publicKey"`
	WalletStateInit string   `json:"walletStateInit"`
	Proof           a9.Proof `json:"proof"`
}

// A9AccountWriter must persist the user, opening credits, identity and wallet
// binding in one transaction. Post-signup hooks only run after this commits.
type A9AccountWriter interface {
	CreateA9WalletAccount(context.Context, *User, A9WalletBinding, time.Time) error
}

type A9LoginResult struct {
	User       *User
	Binding    *A9WalletBinding
	NewAccount bool
}

func NewA9AuthService(db *sql.DB, auth *AuthService) *A9AuthService {
	return NewA9AuthServiceWithConfig(db, auth, loadA9RuntimeConfig())
}

func NewA9AuthServiceWithConfig(db *sql.DB, auth *AuthService, cfg A9RuntimeConfig) *A9AuthService {
	return &A9AuthService{db: db, auth: auth, cfg: cfg}
}

func (s *A9AuthService) RuntimeConfig() A9RuntimeConfig {
	return s.cfg
}

func randomHexBytes(n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func (s *A9AuthService) IssueChallenge(ctx context.Context, purpose string, userID int64, now time.Time) (*A9Challenge, error) {
	if !s.cfg.WalletLoginReady() {
		return nil, infraerrors.ServiceUnavailable("A9_WALLET_LOGIN_NOT_CONFIGURED", "A9 wallet login is not configured")
	}
	if purpose != "login" && purpose != "bind" {
		return nil, infraerrors.BadRequest("A9_CHALLENGE_PURPOSE_INVALID", "invalid A9 challenge purpose")
	}
	if purpose == "bind" && userID <= 0 {
		return nil, infraerrors.Unauthorized("AUTH_REQUIRED", "authentication is required for wallet binding")
	}
	payload, err := randomHexBytes(32)
	if err != nil {
		return nil, err
	}
	attempt, err := randomHexBytes(32)
	if err != nil {
		return nil, err
	}
	// PostgreSQL timestamps use microseconds. Round down explicitly so
	// storage cannot extend a challenge past its original deadline.
	expiresAt := now.Add(A9ChallengeTTL).Truncate(time.Microsecond)
	var owner any
	if userID > 0 {
		owner = userID
	}
	if _, err := s.db.ExecContext(ctx, `
INSERT INTO a9_auth_challenges (payload, attempt_hash, purpose, user_id, domain, network, expires_at, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		payload, sha256Hex(attempt), purpose, owner, s.cfg.DappDomain, s.cfg.ChainID, expiresAt, now); err != nil {
		return nil, fmt.Errorf("create A9 challenge: %w", err)
	}
	// Best effort cleanup; no correctness depends on it because rows are checked by expiry.
	_, _ = s.db.ExecContext(ctx, `DELETE FROM a9_auth_challenges WHERE expires_at < $1`, now.Add(-24*time.Hour))
	return &A9Challenge{
		Payload: payload, ExpiresAt: expiresAt.Unix(), Network: s.cfg.ChainID,
		Domain: s.cfg.DappDomain, Purpose: purpose, AttemptToken: attempt,
	}, nil
}

type a9ChallengeRow struct {
	id          int64
	purpose     string
	userID      sql.NullInt64
	attemptHash string
	domain      string
	network     string
	expiresAt   time.Time
	usedAt      sql.NullTime
}

func (s *A9AuthService) verifyProofAndConsume(ctx context.Context, purpose string, userID int64, attempt string, req A9WalletVerifyRequest, now time.Time) (*a9.VerifyResult, error) {
	if !s.cfg.WalletLoginReady() {
		return nil, infraerrors.ServiceUnavailable("A9_WALLET_LOGIN_NOT_CONFIGURED", "A9 wallet login is not configured")
	}
	if strings.TrimSpace(attempt) == "" {
		return nil, infraerrors.BadRequest("A9_ATTEMPT_REQUIRED", "wallet login attempt cookie is required")
	}
	var row a9ChallengeRow
	err := s.db.QueryRowContext(ctx, `
SELECT id, purpose, user_id, attempt_hash, domain, network, expires_at, used_at
FROM a9_auth_challenges WHERE payload = $1`, req.Proof.Payload).Scan(
		&row.id, &row.purpose, &row.userID, &row.attemptHash, &row.domain, &row.network, &row.expiresAt, &row.usedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, infraerrors.BadRequest("A9_CHALLENGE_INVALID", "wallet login challenge is invalid")
	}
	if err != nil {
		return nil, fmt.Errorf("load A9 challenge: %w", err)
	}
	if row.purpose != purpose || row.usedAt.Valid || !row.expiresAt.After(now) {
		return nil, infraerrors.BadRequest("A9_CHALLENGE_INVALID", "wallet login challenge is expired or already used")
	}
	if subtle.ConstantTimeCompare([]byte(row.attemptHash), []byte(sha256Hex(attempt))) != 1 {
		return nil, infraerrors.BadRequest("A9_CHALLENGE_INVALID", "wallet login attempt does not match")
	}
	if row.domain != s.cfg.DappDomain || row.network != s.cfg.ChainID {
		return nil, infraerrors.BadRequest("A9_CHALLENGE_INVALID", "wallet login challenge configuration mismatch")
	}
	if purpose == "bind" && (!row.userID.Valid || row.userID.Int64 != userID) {
		return nil, infraerrors.Forbidden("A9_BIND_FORBIDDEN", "wallet binding challenge belongs to another user")
	}
	verified, err := a9.VerifyTonProof(a9.VerifyInput{
		Address: req.Address, Network: req.Network, PublicKey: req.PublicKey,
		WalletStateInit: req.WalletStateInit, Proof: req.Proof,
		ExpectedNetwork: s.cfg.ChainID, AllowedDomain: s.cfg.DappDomain,
		ExpectedPayload: req.Proof.Payload, Now: now,
	})
	if err != nil {
		return nil, infraerrors.BadRequest("A9_PROOF_INVALID", err.Error())
	}
	result, err := s.db.ExecContext(ctx, `
UPDATE a9_auth_challenges SET used_at = $1
WHERE id = $2 AND used_at IS NULL AND expires_at > $1`, now, row.id)
	if err != nil {
		return nil, fmt.Errorf("consume A9 challenge: %w", err)
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return nil, infraerrors.Conflict("A9_CHALLENGE_USED", "wallet login challenge has already been used")
	}
	return verified, nil
}

func (s *A9AuthService) VerifyLogin(ctx context.Context, attempt string, req A9WalletVerifyRequest, now time.Time) (*A9LoginResult, error) {
	verified, err := s.verifyProofAndConsume(ctx, "login", 0, attempt, req, now)
	if err != nil {
		return nil, err
	}
	return s.loginVerifiedWallet(ctx, verified, now)
}

func (s *A9AuthService) loginVerifiedWallet(ctx context.Context, verified *a9.VerifyResult, now time.Time) (*A9LoginResult, error) {
	if s.auth == nil || s.auth.userRepo == nil || s.auth.settingService == nil {
		return nil, ErrServiceUnavailable
	}
	backendMode := s.auth.settingService.IsBackendModeEnabled(ctx)
	var result *A9LoginResult
	err := s.withWalletLock(ctx, verified.WalletRaw, func() error {
		binding, err := s.loadBindingByWallet(ctx, verified.WalletRaw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if binding != nil {
			if binding.Network != s.cfg.Network {
				return infraerrors.Conflict("A9_WALLET_NETWORK_MISMATCH", "wallet binding belongs to another network")
			}
			user, err := s.auth.userRepo.GetByID(ctx, binding.UserID)
			if err != nil {
				return err
			}
			if !user.IsActive() {
				return infraerrors.Forbidden("USER_INACTIVE", "user account is disabled")
			}
			if backendMode && !user.IsAdmin() {
				return infraerrors.Forbidden("BACKEND_MODE_ADMIN_ONLY", "backend mode allows administrator login only")
			}
			result = &A9LoginResult{User: user, Binding: binding}
			return nil
		}
		if backendMode {
			return infraerrors.Forbidden("BACKEND_MODE_ADMIN_ONLY", "backend mode allows administrator login only")
		}

		nonce, err := randomHexBytes(12)
		if err != nil {
			return err
		}
		email := "wallet-" + nonce + "@" + a9SyntheticEmailDomain
		username := "A9 Wallet " + verified.WalletRaw[len(verified.WalletRaw)-6:]
		writer, ok := s.auth.userRepo.(A9AccountWriter)
		if !ok {
			return ErrServiceUnavailable
		}
		binding = &A9WalletBinding{
			WalletRaw: verified.WalletRaw, WalletAddress: verified.WalletFriendly,
			Network: s.cfg.Network, PublicKeyHex: verified.PublicKeyHex, WalletVersion: verified.WalletVersion,
		}
		_, user, err := s.auth.provisionOAuthAccount(ctx, email, username, "", "", "", "email", func(ctx context.Context, u *User) error {
			return writer.CreateA9WalletAccount(ctx, u, *binding, now)
		})
		if err != nil {
			return err
		}
		binding.UserID = user.ID
		result = &A9LoginResult{User: user, Binding: binding, NewAccount: true}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *A9AuthService) BindWallet(ctx context.Context, userID int64, attempt string, req A9WalletVerifyRequest, now time.Time) (*A9WalletBinding, error) {
	if userID <= 0 {
		return nil, infraerrors.Unauthorized("AUTH_REQUIRED", "authentication is required")
	}
	verified, err := s.verifyProofAndConsume(ctx, "bind", userID, attempt, req, now)
	if err != nil {
		return nil, err
	}
	return s.bindVerifiedWallet(ctx, userID, verified, now)
}

func (s *A9AuthService) bindVerifiedWallet(ctx context.Context, userID int64, verified *a9.VerifyResult, now time.Time) (*A9WalletBinding, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	// FOR UPDATE cannot lock a missing row. Serialize with first login for this
	// wallet before testing ownership. Commit or rollback releases this lock.
	if _, err := tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", a9WalletLockID(verified.WalletRaw)); err != nil {
		return nil, err
	}
	var existingUser int64
	var existingWallet string
	err = tx.QueryRowContext(ctx, `SELECT user_id, wallet_address FROM a9_wallet_bindings WHERE wallet_address = $1 FOR UPDATE`, verified.WalletRaw).Scan(&existingUser, &existingWallet)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil && existingUser != userID {
		return nil, infraerrors.Conflict("A9_WALLET_BOUND_ELSEWHERE", "this wallet is already bound to another account")
	}
	var ownedWallet string
	err = tx.QueryRowContext(ctx, `SELECT wallet_address FROM a9_wallet_bindings WHERE user_id = $1 FOR UPDATE`, userID).Scan(&ownedWallet)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if err == nil && existingUser != userID && ownedWallet != verified.WalletRaw {
		return nil, infraerrors.Conflict("A9_WALLET_ALREADY_BOUND", "this account is already bound to another wallet")
	}
	if err == nil && existingUser == userID {
		_, err = tx.ExecContext(ctx, `UPDATE a9_wallet_bindings SET public_key_hex=$2, wallet_version=$3, network=$4, updated_at=$5 WHERE user_id=$1`,
			userID, verified.PublicKeyHex, verified.WalletVersion, s.cfg.Network, now)
	} else {
		_, err = tx.ExecContext(ctx, `
INSERT INTO a9_wallet_bindings (user_id, wallet_address, network, public_key_hex, wallet_version, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $6)`, userID, verified.WalletRaw, s.cfg.Network, verified.PublicKeyHex, verified.WalletVersion, now)
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return &A9WalletBinding{
		UserID: userID, WalletRaw: verified.WalletRaw, WalletAddress: verified.WalletFriendly,
		Network: s.cfg.Network, PublicKeyHex: verified.PublicKeyHex, WalletVersion: verified.WalletVersion,
	}, nil
}

func (s *A9AuthService) GetWallet(ctx context.Context, userID int64) (*A9WalletBinding, error) {
	var item A9WalletBinding
	item.UserID = userID
	err := s.db.QueryRowContext(ctx, `
SELECT wallet_address, network, public_key_hex, wallet_version
FROM a9_wallet_bindings WHERE user_id = $1`, userID).Scan(&item.WalletRaw, &item.Network, &item.PublicKeyHex, &item.WalletVersion)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	addr, err := a9.ParseAddress(item.WalletRaw)
	if err != nil {
		return nil, err
	}
	item.WalletAddress = addr.String()
	return &item, nil
}

func (s *A9AuthService) loadBindingByWallet(ctx context.Context, walletRaw string) (*A9WalletBinding, error) {
	var item A9WalletBinding
	err := s.db.QueryRowContext(ctx, `
SELECT user_id, wallet_address, network, public_key_hex, wallet_version
FROM a9_wallet_bindings WHERE wallet_address = $1`, walletRaw).Scan(
		&item.UserID, &item.WalletRaw, &item.Network, &item.PublicKeyHex, &item.WalletVersion)
	if err != nil {
		return nil, err
	}
	addr, err := a9.ParseAddress(item.WalletRaw)
	if err != nil {
		return nil, err
	}
	item.WalletAddress = addr.String()
	return &item, nil
}

func a9WalletLockID(walletRaw string) int64 {
	hash := sha256.Sum256([]byte("a9-wallet-login:" + walletRaw))
	return int64(uint64(hash[0])<<56 | uint64(hash[1])<<48 | uint64(hash[2])<<40 | uint64(hash[3])<<32 |
		uint64(hash[4])<<24 | uint64(hash[5])<<16 | uint64(hash[6])<<8 | uint64(hash[7]))
}

// withWalletLock serializes first-time account provisioning for one wallet.
func (s *A9AuthService) withWalletLock(ctx context.Context, walletRaw string, fn func() error) error {
	// A transaction lock cannot leak back into the connection pool if the
	// request is cancelled. Do not exhaust the pool waiting on a busy wallet.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var acquired bool
	if err := tx.QueryRowContext(ctx, "SELECT pg_try_advisory_xact_lock($1)", a9WalletLockID(walletRaw)).Scan(&acquired); err != nil {
		return err
	}
	if !acquired {
		return infraerrors.Conflict("A9_WALLET_BUSY", "wallet binding or login is already in progress")
	}
	return fn()
}

func (s *A9AuthService) PublicConfig() map[string]any {
	return map[string]any{
		"wallet_login_enabled": s.cfg.WalletLoginReady(),
		"payment_enabled":      s.cfg.PaymentReady(),
		"network":              s.cfg.Network,
		"chain_id":             s.cfg.ChainID,
		"token_symbol":         "A9",
		"token_decimals":       a9JettonDecimals,
		"jetton_master":        s.cfg.JettonMasterFriendly,
		"merchant_wallet":      s.cfg.MerchantWalletFriendly,
		"dapp_origin":          s.cfg.DappOrigin,
	}
}

func (s *A9AuthService) Manifest() map[string]any {
	return map[string]any{
		"url":     s.cfg.DappOrigin,
		"name":    "3API",
		"iconUrl": s.cfg.ManifestIconURL(),
	}
}
