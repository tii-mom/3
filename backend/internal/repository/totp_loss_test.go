//go:build unit

package repository

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

// Run in the isolated, network-disabled Redis test container only. Start a
// brand-new server without persistence, never use a caller-supplied address.
func TestTotpFullLossRedis84(t *testing.T) {
	if os.Getenv("A9_DISPOSABLE_REDIS84") != "1" {
		t.Skip("requires the disposable Redis 8.4 test image")
	}
	ctx := context.Background()
	dir := t.TempDir()
	socket := filepath.Join(dir, "r")
	start := func() func() {
		cmd := exec.Command("redis-server", "--port", "0", "--unixsocket", socket, "--unixsocketperm", "700", "--save", "", "--appendonly", "no", "--dir", dir)
		require.NoError(t, cmd.Start())
		stopped := false
		stop := func() {
			if !stopped {
				_ = cmd.Process.Signal(os.Interrupt)
				_ = cmd.Wait()
				stopped = true
			}
		}
		t.Cleanup(stop)
		return stop
	}
	stop := start()
	connect := func() *redis.Client {
		db := redis.NewClient(&redis.Options{Network: "unix", Addr: socket, MaxRetries: -1})
		t.Cleanup(func() { _ = db.Close() })
		require.Eventually(t, func() bool { return db.Ping(ctx).Err() == nil }, 5*time.Second, 50*time.Millisecond)
		return db
	}
	db := connect()
	info, err := db.Info(ctx, "server").Result()
	require.NoError(t, err)
	require.Contains(t, info, "redis_version:8.4.")
	require.NoError(t, db.Set(ctx, totpEpochKey, time.Now().Unix()-300, 0).Err())
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "fixture", AccountName: "test@example.invalid"})
	require.NoError(t, err)
	secret := key.Secret()
	repo := syntheticTotpUser{user: service.User{ID: 19, TotpEnabled: true, TotpSecretEncrypted: &secret}}
	newService := func() *service.TotpService {
		return service.NewTotpService(repo, syntheticTotpEncryptor{}, NewTotpCache(connect()), nil, nil, nil)
	}
	a, b := newService(), newService()
	login := func(s *service.TotpService) string {
		token, err := s.CreateLoginSession(ctx, 19, "test@example.invalid")
		require.NoError(t, err)
		return token
	}
	used, old := login(a), login(b)
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	_, err = a.VerifyLoginCode(ctx, used, code)
	require.NoError(t, err)
	_, err = b.VerifyLoginCode(ctx, old, code)
	require.ErrorIs(t, err, service.ErrTotpInvalidCode)
	stop()
	require.ErrorIs(t, a.VerifyCode(ctx, 19, code), service.ErrServiceUnavailable)
	start()
	fresh := connect()
	size, err := fresh.DBSize(ctx).Result()
	require.NoError(t, err)
	require.Zero(t, size)
	require.ErrorIs(t, b.VerifyCode(ctx, 19, code), service.ErrServiceUnavailable)
	_, err = a.CreateLoginSession(ctx, 19, "test@example.invalid")
	require.Error(t, err)
	_, err = b.VerifyLoginCode(ctx, old, code)
	require.ErrorIs(t, err, service.ErrServiceUnavailable)
	// Wait out the complete window on the actual Redis server clock.
	time.Sleep(122 * time.Second)
	_, err = a.VerifyLoginCode(ctx, old, code)
	require.Error(t, err)
	next := login(b)
	nextCode, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	_, err = a.VerifyLoginCode(ctx, next, nextCode)
	require.NoError(t, err)
	require.ErrorIs(t, b.VerifyCode(ctx, 19, nextCode), service.ErrTotpInvalidCode)
}
