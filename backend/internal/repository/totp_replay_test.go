//go:build unit

package repository

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/alicebob/miniredis/v2"
	"github.com/pquerna/otp/totp"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

type syntheticTotpUser struct {
	service.UserRepository
	user service.User
}

func (s syntheticTotpUser) GetByID(context.Context, int64) (*service.User, error) {
	u := s.user
	return &u, nil
}

type syntheticTotpEncryptor struct{ service.SecretEncryptor }

func (syntheticTotpEncryptor) Decrypt(value string) (string, error) { return value, nil }

func TestTotpReplayAcrossTwoInstances(t *testing.T) {
	ctx := context.Background()
	mr := miniredis.RunT(t)
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "local", AccountName: "test@example.invalid"})
	require.NoError(t, err)
	secret := key.Secret()
	repo := syntheticTotpUser{user: service.User{ID: 19, TotpEnabled: true, TotpSecretEncrypted: &secret}}
	var caches [2]service.TotpCache
	var services [2]*service.TotpService
	for i := range services {
		rdb := redis.NewClient(&redis.Options{Addr: mr.Addr(), MaxRetries: -1})
		t.Cleanup(func() { _ = rdb.Close() })
		caches[i] = NewTotpCache(rdb)
		services[i] = service.NewTotpService(repo, syntheticTotpEncryptor{}, caches[i], nil, nil, nil)
	}
	var sessions [12]string
	for i := range sessions {
		sessions[i], err = services[i%2].CreateLoginSession(ctx, 19, "test@example.invalid")
		require.NoError(t, err)
	}
	code, err := totp.GenerateCode(secret, time.Now())
	require.NoError(t, err)
	var wg sync.WaitGroup
	start := make(chan struct{})
	var result [12]error
	for i, token := range sessions {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, result[i] = services[i%2].VerifyLoginCode(ctx, token, code)
		}()
	}
	close(start)
	wg.Wait()
	success := 0
	for i, e := range result {
		stored, err := caches[(i+1)%2].GetLoginSession(ctx, sessions[i])
		require.NoError(t, err)
		if e == nil {
			success++
			require.Nil(t, stored)
		} else {
			require.ErrorIs(t, e, service.ErrTotpInvalidCode)
			require.NotNil(t, stored)
		}
	}
	require.Equal(t, 1, success)
	require.ErrorIs(t, services[0].VerifyCode(ctx, 19, code), service.ErrTotpInvalidCode)
	// Two otherwise valid proofs must not consume one session twice.
	token, err := services[0].CreateLoginSession(ctx, 19, "test@example.invalid")
	require.NoError(t, err)
	for i, proof := range []string{"proof-a", "proof-b"} {
		ok, err := caches[i].ConsumeVerification(ctx, 19, proof, token)
		require.NoError(t, err)
		require.Equal(t, i == 0, ok)
	}
	mr.FastForward(6 * time.Minute)
	_, err = services[1].VerifyLoginCode(ctx, sessions[0], code)
	require.Error(t, err)
	mr.Close()
	require.ErrorIs(t, services[0].VerifyCode(ctx, 19, code), service.ErrServiceUnavailable)
}
