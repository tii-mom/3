package admin

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

func TestShopA9ReferenceMissingFieldCannotClear(t *testing.T) {
	for _, body := range []string{`{}`, `{"usdt_per_a9":null}`, `{"usdt_per_a9":1}`, `{"cny_per_a9":"1"}`, "{"} {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPut, "/admin/shop/a9-usdt-reference", strings.NewReader(body))
		NewShopHandler(nil).SetA9Reference(c)
		require.Equal(t, http.StatusBadRequest, rec.Code)
	}
}
