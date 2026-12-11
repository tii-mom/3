//go:build embed

package web

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestEmbeddedFrontendBypassesBareOpenAIRootAliases 覆盖 2026-12-12 的实际故障：
// Codex 自定义供应商把 base_url 当作根（不带 /v1），模型清单请求 /models，
// 被 SPA 中间件当成深路由返回 index.html。客户端解析失败后一直用本地缓存，
// 新模型（GPT-6.3 Astra）就不会出现在选择器里。
func TestEmbeddedFrontendBypassesBareOpenAIRootAliases(t *testing.T) {
	for _, path := range []string{
		"/models",
		"/chat/completions",
		"/embeddings",
	} {
		require.True(t, shouldBypassEmbeddedFrontend(path), "path=%s", path)
	}

	// 名字相近的 SPA 深路由必须保持原样，不能被放行。
	for _, path := range []string{
		"/models-detail",
		"/chat",
		"/embeddings-guide",
	} {
		require.False(t, shouldBypassEmbeddedFrontend(path), "path=%s", path)
	}
}
