package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestA9CheckoutInfoRequiresAuthenticatedSubject(t *testing.T) {
	for _, id := range []int64{-1, 0, 1} {
		recorder := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(recorder)
		c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/payment/checkout-info?user_id=18", nil)
		c.Request.Header.Set("X-User-ID", "18")
		if id <= 0 {
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: id})
		}
		// Nil services must not be reached without a valid middleware subject.
		(&PaymentHandler{}).GetCheckoutInfo(c)
		require.Equal(t, http.StatusUnauthorized, recorder.Code)
		require.Equal(t, "private, no-store", recorder.Header().Get("Cache-Control"))
		require.NotContains(t, recorder.Body.String(), "a9")
	}
}

func TestA9CheckoutMethodVisibilityIsPerAccount(t *testing.T) {
	base := &service.MethodLimitsResponse{
		Methods: map[string]service.MethodLimits{
			"alipay": {PaymentType: "alipay", SingleMin: 10, SingleMax: 30},
			"wxpay":  {PaymentType: "wxpay", SingleMin: 5, SingleMax: 50},
			"a9":     {PaymentType: "a9", SingleMin: 1, SingleMax: 9999},
			" A9 ":   {PaymentType: " A9 "},
		},
	}
	eligible := checkoutMethodLimits(base, &service.A9CheckoutInfo{Enabled: true, MinAmount: 3, MaxAmount: 100, DailyLimit: 400})
	require.Len(t, eligible.Methods, 3)
	require.Equal(t, 3.0, eligible.GlobalMin)
	require.Equal(t, 100.0, eligible.GlobalMax)
	require.Equal(t, 400.0, eligible.Methods["a9"].DailyLimit)
	for _, info := range []*service.A9CheckoutInfo{nil, {Enabled: false}} {
		other := checkoutMethodLimits(base, info)
		require.Equal(t, map[string]service.MethodLimits{"wxpay": base.Methods["wxpay"], "alipay": base.Methods["alipay"]}, other.Methods)
		require.Equal(t, 5.0, other.GlobalMin)
		require.Equal(t, 50.0, other.GlobalMax)
	}
	require.Equal(t, 9999.0, base.Methods["a9"].SingleMax)
	require.Equal(t, 100.0, eligible.Methods["a9"].SingleMax)
}
