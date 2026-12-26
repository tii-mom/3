//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type a9ProvisionCache struct {
	refreshTokenCacheStub
	writes int
}

func (c *a9ProvisionCache) StoreRefreshToken(context.Context, string, *RefreshTokenData, time.Duration) error {
	c.writes++
	return nil
}

func TestA9ProvisioningDefersSessionUntilBound(t *testing.T) {
	repo := &userRepoStub{nextID: 90}
	auth := newAuthService(repo, map[string]string{SettingKeyRegistrationEnabled: "true"}, nil, nil)
	cache := &a9ProvisionCache{}
	auth.refreshTokenCache = cache
	pair, user, err := auth.provisionOAuthAccount(context.Background(), "new@a9-wallet.invalid", "wallet", "", "", "", "email", repo.Create)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.Equal(t, int64(90), user.ID)
	require.Nil(t, pair)
	require.Zero(t, cache.writes)
	require.Len(t, repo.created, 1)
}

func TestA9ProvisioningRejectsCoincidentIdentity(t *testing.T) {
	existing := &User{ID: 8, Email: "existing@a9-wallet.invalid", Username: "existing", Role: RoleUser, Status: StatusActive, TotpEnabled: true}
	repo := &userRepoStub{user: existing}
	auth := newAuthService(repo, map[string]string{SettingKeyRegistrationEnabled: "true"}, nil, nil)
	cache := &a9ProvisionCache{}
	auth.refreshTokenCache = cache
	pair, user, err := auth.provisionOAuthAccount(context.Background(), existing.Email, "wallet", "", "", "", "email", repo.Create)
	require.ErrorIs(t, err, ErrEmailExists)
	require.Nil(t, user)
	require.Nil(t, pair)
	require.Zero(t, cache.writes)
	require.Empty(t, repo.created)
}

func TestA9ProvisioningPreservesRegistrationPolicy(t *testing.T) {
	for _, tc := range []struct {
		name     string
		settings map[string]string
		want     error
	}{
		{"registration disabled", map[string]string{SettingKeyRegistrationEnabled: "false"}, ErrRegDisabled},
		{"invitation required", map[string]string{SettingKeyRegistrationEnabled: "true", SettingKeyInvitationCodeEnabled: "true"}, ErrOAuthInvitationRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &userRepoStub{}
			auth := newAuthService(repo, tc.settings, nil, nil)
			cache := &a9ProvisionCache{}
			auth.refreshTokenCache = cache
			pair, user, err := auth.provisionOAuthAccount(context.Background(), "new@a9-wallet.invalid", "wallet", "", "", "", "email", repo.Create)
			require.ErrorIs(t, err, tc.want)
			require.Nil(t, user)
			require.Nil(t, pair)
			require.Zero(t, cache.writes)
			require.Empty(t, repo.created)
		})
	}
}
