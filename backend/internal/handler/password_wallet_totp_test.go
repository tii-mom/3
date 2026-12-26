package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
)

func TestA9PasswordAndWalletShareSecondFactor(t *testing.T) {
	cache := &oauthPendingFlowTotpCacheStub{}
	h, db := newOAuthPendingFlowTestHandlerWithDependencies(t, oauthPendingFlowTestHandlerOptions{
		settingValues: map[string]string{service.SettingKeyTotpEnabled: "true"}, totpCache: cache,
	})
	ctx := context.Background()
	mail := "both@example.invalid"
	k, err := totp.Generate(totp.GenerateOpts{Issuer: "local", AccountName: mail})
	require.NoError(t, err)
	hash, err := h.authService.HashPassword("sample-pass")
	require.NoError(t, err)
	u, err := db.User.Create().SetEmail(mail).SetUsername("synthetic").SetPasswordHash(hash).
		SetRole(service.RoleUser).SetStatus(service.StatusActive).SetTotpEnabled(true).
		SetTotpSecretEncrypted(k.Secret()).SetTotpEnabledAt(time.Now().Add(-time.Hour)).Save(ctx)
	require.NoError(t, err)
	password := func() *httptest.ResponseRecorder {
		body, err := json.Marshal(LoginRequest{Email: mail, Password: "sample-pass"})
		require.NoError(t, err)
		c, r := walletLoginContext("/api/v1/auth/login", body)
		h.Login(c)
		return r
	}
	finish := func(temp, code string) *httptest.ResponseRecorder {
		body, err := json.Marshal(Login2FARequest{TempToken: temp, TotpCode: code})
		require.NoError(t, err)
		c, r := walletLoginContext("/api/v1/auth/login/2fa", body)
		h.Login2FA(c)
		return r
	}
	assertNoSession := func(r *httptest.ResponseRecorder) {
		require.Empty(t, r.Result().Cookies())
		require.NotContains(t, r.Body.String(), "access_token")
		require.NotContains(t, r.Body.String(), "refresh_token")
	}
	// Blocking new enrollments must not disable protection for an
	// already-enrolled password user.
	enabled := h.settingSvc
	h.settingSvc = service.NewSettingService(&oauthPendingFlowSettingRepoStub{values: map[string]string{service.SettingKeyTotpEnabled: "false"}}, h.cfg)
	closed := password()
	assertNoSession(closed)
	require.Equal(t, http.StatusOK, closed.Code)
	require.Equal(t, true, decodeJSONResponseData(t, closed)["requires_2fa"])
	h.settingSvc = enabled
	direct, _, err := h.authService.Login(ctx, mail, "sample-pass")
	require.Error(t, err)
	require.Empty(t, direct)
	pw := password()
	require.Equal(t, http.StatusOK, pw.Code)
	assertNoSession(pw)
	pwToken, valid := decodeJSONResponseData(t, pw)["temp_token"].(string)
	require.True(t, valid)
	require.NotEmpty(t, pwToken)
	wc, wallet := walletLoginContext("/api/v1/auth/a9/verify", nil)
	h.completeA9Login(wc, oauthPendingFlowServiceUser(u))
	require.Equal(t, http.StatusOK, wallet.Code)
	assertNoSession(wallet)
	walletToken, valid := decodeJSONResponseData(t, wallet)["temp_token"].(string)
	require.True(t, valid)
	require.NotEmpty(t, walletToken)
	require.NotEqual(t, pwToken, walletToken)
	// Select an old code that does not accidentally collide with a valid slot.
	var old string
	for n := 5; n < 20; n++ {
		old, err = totp.GenerateCode(k.Secret(), time.Now().Add(-time.Duration(n)*time.Minute))
		require.NoError(t, err)
		if !totp.Validate(old, k.Secret()) {
			break
		}
	}
	expired := finish(pwToken, old)
	require.Equal(t, http.StatusBadRequest, expired.Code)
	assertNoSession(expired)
	code, err := totp.GenerateCode(k.Secret(), time.Now())
	require.NoError(t, err)
	success := finish(pwToken, code)
	require.Equal(t, http.StatusOK, success.Code)
	require.NotEmpty(t, decodeJSONResponseData(t, success)["access_token"])
	require.NotEmpty(t, success.Result().Cookies())
	replayed := finish(walletToken, code)
	require.Equal(t, http.StatusBadRequest, replayed.Code)
	assertNoSession(replayed)
	cache.loginSessions[walletToken].TokenExpiry = time.Now().Add(-time.Minute)
	expired = finish(walletToken, code)
	require.Equal(t, http.StatusBadRequest, expired.Code)
	require.Contains(t, expired.Body.String(), "expired")
	assertNoSession(expired)

	h.settingSvc = service.NewSettingService(&oauthPendingFlowSettingRepoStub{values: map[string]string{}}, h.cfg)
	unavailable := password()
	require.Equal(t, http.StatusServiceUnavailable, unavailable.Code)
	assertNoSession(unavailable)
}
