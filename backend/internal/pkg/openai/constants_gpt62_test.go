package openai

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGPT62ModelCatalog 验证 6.2 进入默认模型清单，供 /v1/models 与账号同步使用。
func TestGPT62ModelCatalog(t *testing.T) {
	t.Parallel()

	ids := DefaultModelIDs()
	require.Contains(t, ids, "gpt-6.2-sol")
	require.Contains(t, ids, "gpt-6.2-astra")
}

// TestGPT62ModelSpelling 验证 GPT-6.2 系列模型名的识别规则。
func TestGPT62ModelSpelling(t *testing.T) {
	t.Parallel()

	require.Equal(t, "gpt-6.2-sol", GPT62ModelID("gpt-6.2-sol"))
	require.Equal(t, "gpt-6.2-sol", GPT62ModelID("gpt-6.2-sol-none"))
	require.Equal(t, "gpt-6.2-sol", GPT62ModelID("gpt-6.2-sol-max"))
	require.Equal(t, "gpt-6.2-sol", GPT62ModelID("gpt-6.2-sol-openai-compact"))
	require.Equal(t, "gpt-6.2-astra", GPT62ModelID("openai/gpt-6.2-astra"))
	require.Equal(t, "gpt-6.2-astra", GPT62ModelID("GPT-6.2-ASTRA-HIGH"))

	require.Empty(t, GPT62ModelID("gpt-6.2"))
	require.Empty(t, GPT62ModelID("gpt-6.2-foo"))
	require.Empty(t, GPT62ModelID("gpt-6.1-sol"))
}

// TestGPT62InstructionsFromOfficialDescriptor 验证 6.2 使用官方描述符中的 instructions 模板。
func TestGPT62InstructionsFromOfficialDescriptor(t *testing.T) {
	t.Parallel()

	for _, model := range []string{"gpt-6.2-sol", "gpt-6.2-astra"} {
		instructions := CodexBaseInstructionsForModel(model)
		require.NotEmpty(t, instructions, model)
		require.Contains(t, instructions, "Codex", model)
	}
}
