//go:build unit

package handler

import (
	"context"
	"errors"
	"github.com/stretchr/testify/require"
	"strings"
	"testing"
	"time"
)

func TestShopUSDReference(t *testing.T) {
	now := time.Date(2026, 12, 30, 7, 0, 0, 0, time.UTC)
	doc := `<gesmes:Envelope xmlns:gesmes="example"><Cube><Cube time="2026-12-29"><Cube currency="CNY" rate="7.5"/><Cube currency="USD" rate="1.05"/></Cube></Cube></gesmes:Envelope>`
	r, err := parseShopReference([]byte(doc), now)
	require.NoError(t, err)
	require.InDelta(t, 0.14, r.USDPerCNY, 1e-12)
	for _, bad := range []string{"", strings.ReplaceAll(doc, "7.5", "0"), strings.ReplaceAll(doc, "USD", "CNY"), strings.ReplaceAll(doc, "1.05", "NaN"), strings.ReplaceAll(doc, "12-29", "12-31"), strings.ReplaceAll(doc, "12-29", "12-25")} {
		_, err = parseShopReference([]byte(bad), now)
		require.Error(t, err)
	}
	var c shopFXCache
	calls := 0
	fetch := func(context.Context) (shopUSDReference, error) {
		calls++
		if calls > 1 {
			return shopUSDReference{}, errors.New("offline")
		}
		return r, nil
	}
	for _, d := range []time.Duration{0, time.Minute, time.Hour, time.Hour + time.Minute} {
		require.Equal(t, &r, c.read(t.Context(), now.Add(d), fetch))
	}
	require.Equal(t, 2, calls)
	require.Nil(t, c.read(t.Context(), now.Add(5*24*time.Hour), fetch))
}
