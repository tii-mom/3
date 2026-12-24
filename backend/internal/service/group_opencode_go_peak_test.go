package service

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestOpenCodeGoPeakFactor(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		utc  string
		want float64
	}{
		{"Monday 00:59 normal", "2026-12-21T00:59:00Z", 1.0},
		{"Monday 01:00 peak", "2026-12-21T01:00:00Z", 2.0},
		{"Monday 03:59 peak", "2026-12-21T03:59:00Z", 2.0},
		{"Monday 04:00 normal", "2026-12-21T04:00:00Z", 1.0},
		{"Monday 05:59 normal", "2026-12-21T05:59:00Z", 1.0},
		{"Monday 06:00 peak", "2026-12-21T06:00:00Z", 2.0},
		{"Monday 09:59 peak", "2026-12-21T09:59:00Z", 2.0},
		{"Monday 10:00 normal", "2026-12-21T10:00:00Z", 1.0},
		{"Saturday 02:00 normal", "2026-12-26T02:00:00Z", 1.0},
		{"Sunday 07:00 normal", "2026-12-27T07:00:00Z", 1.0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ts, err := time.Parse(time.RFC3339, tc.utc)
			require.NoError(t, err)
			require.Equal(t, tc.want, openCodeGoPeakFactor(ts))
		})
	}
}

func TestIsOpenCodeGoAccount(t *testing.T) {
	t.Parallel()
	require.True(t, isOpenCodeGoAccount(&Account{
		Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": "https://opencode.ai/zen/go/v1"},
	}))
	require.False(t, isOpenCodeGoAccount(&Account{
		Platform: PlatformOpenAI, Type: AccountTypeAPIKey,
		Credentials: map[string]any{"base_url": "https://api.openai.com"},
	}))
	require.False(t, isOpenCodeGoAccount(&Account{
		Platform: PlatformOpenAI, Type: AccountTypeOAuth,
		Credentials: map[string]any{"base_url": "https://opencode.ai/zen/go/v1"},
	}))
	require.False(t, isOpenCodeGoAccount(nil))
}
