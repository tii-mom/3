package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/authidentity"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/pquerna/otp/totp"
	"github.com/stretchr/testify/require"
)

func TestOAuthLoginDefersBindingAndTokensUntilTOTP(t *testing.T) {
	for _, provider := range []string{"google", "github", "oidc", "linuxdo"} {
		t.Run(provider, func(t *testing.T) {
			cache := &oauthPendingFlowTotpCacheStub{}
			h, db := newOAuthPendingFlowTestHandlerWithDependencies(t, oauthPendingFlowTestHandlerOptions{
				settingValues: map[string]string{service.SettingKeyTotpEnabled: "true"}, totpCache: cache,
			})
			ctx := context.Background()
			email := provider + "@example.invalid"
			key, err := totp.Generate(totp.GenerateOpts{Issuer: "local", AccountName: email})
			require.NoError(t, err)
			u, err := db.User.Create().SetEmail(email).SetUsername("synthetic").SetPasswordHash("unused").
				SetRole(service.RoleUser).SetStatus(service.StatusActive).SetTotpEnabled(true).
				SetTotpSecretEncrypted(key.Secret()).SetTotpEnabledAt(time.Now().Add(-time.Hour)).Save(ctx)
			require.NoError(t, err)
			identity := service.PendingAuthIdentityKey{ProviderType: provider, ProviderKey: provider, ProviderSubject: provider + "-synthetic"}
			callback, stub := walletLoginContext("/api/v1/auth/oauth/"+provider+"/callback", nil)
			callback.Request.Method = http.MethodGet
			switch provider {
			case "google", "github":
				h.emailOAuthCallbackWithProfile(callback, provider, config.EmailOAuthProviderConfig{}, "/auth/oauth/callback", "/dashboard", &emailOAuthProfile{
					Subject: identity.ProviderSubject, Email: email, EmailVerified: true, Username: "example",
				})
			case "oidc":
				identity.ProviderKey = "https://issuer.invalid"
				require.True(t, h.tryOIDCVerifiedEmailFastPath(callback, "/auth/oidc/callback", "/dashboard", identity, email, "example", map[string]any{"email": email}))
			default:
				_, err := db.AuthIdentity.Create().SetUserID(u.ID).SetProviderType(provider).SetProviderKey(provider).SetProviderSubject(identity.ProviderSubject).Save(ctx)
				require.NoError(t, err)
				setOAuthPendingBrowserCookie(callback, "synthetic-browser", false)
				require.NoError(t, h.createOAuthPendingSession(callback, oauthPendingSessionPayload{
					Intent: oauthIntentLogin, Identity: identity, TargetUserID: &u.ID, ResolvedEmail: email, RedirectTo: "/dashboard",
					BrowserSessionKey: "synthetic-browser", CompletionResponse: map[string]any{"redirect": "/dashboard"},
				}))
				redirectToFrontendCallback(callback, "/auth/linuxdo/callback")
			}
			require.Equal(t, http.StatusFound, stub.Code)
			for _, field := range []string{"access_token", "refresh_token", "temp_token"} {
				require.NotContains(t, stub.Header().Get("Location"), field)
			}
			exchange, r := walletLoginContext("/api/v1/auth/oauth/pending/exchange", []byte("{}"))
			for _, cookie := range stub.Result().Cookies() {
				if cookie.Name == oauthPendingSessionCookieName || cookie.Name == oauthPendingBrowserCookieName {
					exchange.Request.AddCookie(cookie)
				}
			}
			h.ExchangePendingOAuthCompletion(exchange)
			require.Equal(t, http.StatusOK, r.Code)
			data := decodeJSONResponseData(t, r)
			require.Equal(t, true, data["requires_2fa"])
			require.Equal(t, "/dashboard", data["redirect"])
			require.NotContains(t, data, "access_token")
			require.NotContains(t, data, "refresh_token")
			temp, valid := data["temp_token"].(string)
			require.True(t, valid)
			require.NotEmpty(t, temp)
			require.NotNil(t, cache.loginSessions[temp].PendingOAuthBind)
			count := func() int {
				n, err := db.AuthIdentity.Query().Where(authidentity.ProviderTypeEQ(provider), authidentity.UserIDEQ(u.ID)).Count(ctx)
				require.NoError(t, err)
				return n
			}
			if provider != "linuxdo" {
				require.Zero(t, count())
			}
			finish := func(code string) int {
				body, err := json.Marshal(Login2FARequest{TempToken: temp, TotpCode: code})
				require.NoError(t, err)
				c, response := walletLoginContext("/api/v1/auth/login/2fa", body)
				h.Login2FA(c)
				if response.Code == http.StatusOK {
					require.NotEmpty(t, decodeJSONResponseData(t, response)["access_token"])
				} else {
					require.NotContains(t, response.Body.String(), "access_token")
				}
				return response.Code
			}
			require.Equal(t, http.StatusBadRequest, finish("xxxxxx"))
			if provider != "linuxdo" {
				require.Zero(t, count())
			}
			code, err := totp.GenerateCode(key.Secret(), time.Now())
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, finish(code))
			require.Equal(t, 1, count())
			require.Equal(t, http.StatusBadRequest, finish(code))
			pending, err := db.PendingAuthSession.Query().Only(ctx)
			require.NoError(t, err)
			require.NotNil(t, pending.ConsumedAt)
		})
	}
}
