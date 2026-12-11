package openai

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGPT63ModelCatalog 验证 6.3 进入默认模型清单，供 /v1/models 与账号同步使用。
func TestGPT63ModelCatalog(t *testing.T) {
	t.Parallel()

	ids := DefaultModelIDs()
	require.Contains(t, ids, "gpt-6.3-astra")
}

// TestGPT63ModelSpelling 验证 GPT-6.3 模型名的识别规则。
func TestGPT63ModelSpelling(t *testing.T) {
	t.Parallel()

	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("gpt-6.3-astra"))
	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("gpt-6.3-astra-max"))
	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("gpt-6.3-astra-ultra"))
	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("gpt-6.3-astra-persistent"))
	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("gpt-6.3-astra-openai-compact"))
	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("openai/gpt-6.3-astra"))
	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("GPT-6.3-ASTRA-HIGH"))

	require.Empty(t, GPT63ModelID("gpt-6.3"))
	require.Empty(t, GPT63ModelID("gpt-6.3-sol"))
	require.Empty(t, GPT63ModelID("gpt-6.3-foo"))
	require.Empty(t, GPT63ModelID("gpt-6.2-astra"))
}

// TestGPT63InstructionsFromOfficialDescriptor 验证 6.3 使用官方描述符中的 instructions 模板。
func TestGPT63InstructionsFromOfficialDescriptor(t *testing.T) {
	t.Parallel()

	instructions := CodexBaseInstructionsForModel("gpt-6.3-astra")
	require.NotEmpty(t, instructions)
	require.Contains(t, instructions, "Codex")
	require.Greater(t, len(instructions), 1000)
}

// TestGPT63DescriptorMetadata 验证嵌入的官方描述符关键字段与发布公告一致。
func TestGPT63DescriptorMetadata(t *testing.T) {
	t.Parallel()

	require.NotEmpty(t, CodexGPT63AstraMetadata)
	require.Equal(t, "gpt-6.3-astra", GPT63ModelID("gpt-6.3-astra"))
	// 6.3 仅发布 Astra 一个变体（清单中无 sol）。
	require.Empty(t, GPT62ModelID("gpt-6.3-astra"))
}

// TestGPT63ReasoningEffort 验证 persistent / ultra 被接受，none / minimal 被拒绝。
func TestGPT63ReasoningEffort(t *testing.T) {
	t.Parallel()

	require.Error(t, ValidateGPT63ReasoningEffort("gpt-6.3-astra", "none"))
	require.Error(t, ValidateGPT63ReasoningEffort("gpt-6.3-astra", "minimal"))
	for _, effort := range []string{"low", "medium", "high", "xhigh", "max", "ultra", "persistent"} {
		require.NoError(t, ValidateGPT63ReasoningEffort("gpt-6.3-astra", effort), effort)
	}
	require.NoError(t, ValidateGPT63ReasoningEffort("gpt-5.6-sol", "none"))
}
