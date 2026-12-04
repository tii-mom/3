package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestIsOpenAIStreamOverloadError 锁定流式过载识别规则：
// OpenAI 在 200 SSE 流内用 error event 返回过载，而非 HTTP 529。
func TestIsOpenAIStreamOverloadError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name    string
		message string
		payload string
		want    bool
	}{
		{
			name:    "real production overload message",
			message: "Our servers are currently overloaded. Please try again later.",
			want:    true,
		},
		{
			name:    "server is overloaded",
			message: "server is overloaded",
			want:    true,
		},
		{
			name:    "code in payload",
			payload: `{"error":{"code":"server_is_overloaded"}}`,
			want:    true,
		},
		{
			name:    "case insensitive",
			message: "OUR SERVERS ARE CURRENTLY OVERLOADED",
			want:    true,
		},
		{
			name:    "ordinary error is not overload",
			message: "invalid_api_key",
			want:    false,
		},
		{
			name:    "rate limit is not overload",
			message: "rate_limit_exceeded",
			want:    false,
		},
		{
			name:    "empty",
			want:    false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, isOpenAIStreamOverloadError(tc.message, []byte(tc.payload)))
		})
	}
}
