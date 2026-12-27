package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
)

func walletLoginContext(path string, body []byte) (*gin.Context, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("X-Auth-Transport", "cookie")
	return c, rec
}

// Start at the verified identity boundary; never use a real wallet or network.
func TestA9WalletLoginRequiresTOTPBeforeSession(t *testing.T) {
	cache := &oauthPendingFlowTotpCacheStub{}
	h, db := newOAuthPendingFlowTestHandlerWithDependencies(t, oauthPendingFlowTestHandlerOptions{
		settingValues: map[string]string{service.SettingKeyTotpEnabled: "true"}, totpCache: cache,
	})
	k, err := totp.Generate(totp.GenerateOpts{Issuer: "local", AccountName: "test@example.invalid"})
	require.NoError(t, err)
	u, err := db.User.Create().SetEmail("test@example.invalid").SetUsername("local").SetPasswordHash("unused").
		SetRole(service.RoleUser).SetStatus(service.StatusActive).SetTotpEnabled(true).
		SetTotpSecretEncrypted(k.Secret()).SetTotpEnabledAt(time.Now().Add(-time.Hour)).Save(context.Background())
	require.NoError(t, err)
	c, rec := walletLoginContext("/api/v1/auth/a9/verify", nil)
	h.completeA9Login(c, oauthPendingFlowServiceUser(u))
	require.Equal(t, http.StatusOK, rec.Code)
	d := decodeJSONResponseData(t, rec)
	require.Equal(t, true, d["requires_2fa"])
	for _, field := range []string{"access_token", "refresh_token", "user", "csrf_token"} {
		require.NotContains(t, d, field)
	}
	require.Empty(t, rec.Result().Cookies())
	temp, _ := d["temp_token"].(string)
	require.NotEmpty(t, temp)
	require.Len(t, cache.loginSessions, 1)
	require.Equal(t, u.ID, cache.loginSessions[temp].UserID)
	require.Nil(t, cache.loginSessions[temp].PendingOAuthBind)
	finish := func(code string) *httptest.ResponseRecorder {
		body, e := json.Marshal(Login2FARequest{TempToken: temp, TotpCode: code})
		require.NoError(t, e)
		c, r := walletLoginContext("/api/v1/auth/login/2fa", body)
		h.Login2FA(c)
		return r
	}
	wrong := finish("xxxxxx")
	require.GreaterOrEqual(t, wrong.Code, 400)
	require.Empty(t, wrong.Result().Cookies())
	require.Len(t, cache.loginSessions, 1)
	code, err := totp.GenerateCode(k.Secret(), time.Now())
	require.NoError(t, err)
	success := finish(code)
	require.Equal(t, http.StatusOK, success.Code)
	d = decodeJSONResponseData(t, success)
	require.NotEmpty(t, d["access_token"])
	require.Empty(t, d["refresh_token"])
	require.NotEmpty(t, success.Result().Cookies())
	require.Empty(t, cache.loginSessions)
	replay := finish(code)
	require.GreaterOrEqual(t, replay.Code, 400)
	require.Empty(t, replay.Result().Cookies())
}

func TestA9WalletLoginPolicyAndServiceState(t *testing.T) {
	for _, tc := range []struct {
		name, feature               string
		enrolled, provider, success bool
	}{
		{"not enrolled", "true", false, true, true},
		{"not enrolled and disabled", "false", false, true, true},
		{"disabled and unavailable", "false", true, false, false},
		{"explicitly disabled", "false", true, true, true},
		{"missing setting", "", true, true, false},
		{"bad setting", "invalid", true, true, false},
		{"unavailable provider", "true", true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opt := oauthPendingFlowTestHandlerOptions{settingValues: map[string]string{}}
			if tc.feature != "" {
				opt.settingValues[service.SettingKeyTotpEnabled] = tc.feature
			}
			if tc.provider {
				opt.totpCache = &oauthPendingFlowTotpCacheStub{}
			}
			h, db := newOAuthPendingFlowTestHandlerWithDependencies(t, opt)
			k, err := totp.Generate(totp.GenerateOpts{Issuer: "local", AccountName: "test@example.invalid"})
			require.NoError(t, err)
			u, err := db.User.Create().SetEmail("test@example.invalid").SetUsername("local").SetPasswordHash("unused").
				SetRole(service.RoleUser).SetStatus(service.StatusActive).SetTotpEnabled(tc.enrolled).
				SetTotpSecretEncrypted(k.Secret()).Save(context.Background())
			require.NoError(t, err)
			c, r := walletLoginContext("/api/v1/auth/a9/verify", nil)
			h.completeA9Login(c, oauthPendingFlowServiceUser(u))
			if tc.success && tc.enrolled {
				// Even if new enrollments have been turned off, an existing
				// factor must still protect this account before login succeeds.
				require.Equal(t, http.StatusOK, r.Code)
				data := decodeJSONResponseData(t, r)
				require.Equal(t, true, data["requires_2fa"])
				require.NotContains(t, data, "access_token")
				require.NotContains(t, data, "refresh_token")
				require.Empty(t, r.Result().Cookies())
				code, err := totp.GenerateCode(k.Secret(), time.Now())
				require.NoError(t, err)
				tempToken, valid := data["temp_token"].(string)
				require.True(t, valid)
				require.NotEmpty(t, tempToken)
				body, err := json.Marshal(Login2FARequest{TempToken: tempToken, TotpCode: code})
				require.NoError(t, err)
				c, r = walletLoginContext("/api/v1/auth/login/2fa", body)
				h.Login2FA(c)
			}
			if tc.success {
				require.Equal(t, http.StatusOK, r.Code)
				require.NotEmpty(t, decodeJSONResponseData(t, r)["access_token"])
			} else {
				require.GreaterOrEqual(t, r.Code, 500)
				require.Empty(t, r.Result().Cookies())
				require.NotContains(t, r.Body.String(), "access_token")
			}
		})
	}
}
