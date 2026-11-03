package openai

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestGPT61ModelSpelling 验证 GPT-6.1 系列模型名的识别规则。
func TestGPT61ModelSpelling(t *testing.T) {
	t.Parallel()

	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-none"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-minimal"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-low"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-medium"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-high"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-xhigh"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-max"))
	require.True(t, IsGPT61SolModelSpelling("gpt-6.1-sol-openai-compact"))
	// 供应商前缀与大小写变体
	require.True(t, IsGPT61SolModelSpelling("openai/gpt-6.1-sol"))
	require.True(t, IsGPT61SolModelSpelling("GPT-6.1-SOL"))
	// 非法 effort 后缀不识别，但仍会被请求校验捕获
	require.False(t, IsGPT61SolModelSpelling("gpt-6.1-sol-bogus"))
	require.False(t, IsGPT61SolModelSpelling("gpt-6.1-terra"))
	require.False(t, IsGPT61SolModelSpelling("gpt-6.1"))

	require.True(t, IsGPT61TerraModelSpelling("gpt-6.1-terra"))
	require.False(t, IsGPT61TerraModelSpelling("gpt-6.1-sol"))

	require.True(t, RequiresResponsesForToolCalls("gpt-6.1-sol"))
	require.True(t, RequiresResponsesForToolCalls("gpt-6.1-terra"))
	require.False(t, RequiresResponsesForToolCalls("gpt-5.6-sol"))
}

// TestGPT61ReasoningEffortValidation 验证 6.1 Sol 拒绝关闭推理的档位。
func TestGPT61ReasoningEffortValidation(t *testing.T) {
	t.Parallel()

	require.Error(t, ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "none"))
	require.Error(t, ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "NONE"))
	require.Error(t, ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "minimal"))
	require.NoError(t, ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "low"))
	require.NoError(t, ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "max"))
	// 非 6.1 模型不受该限制影响
	require.NoError(t, ValidateGPT61SolReasoningEffort("gpt-5.6-sol", "none"))
	require.NoError(t, ValidateGPT61SolReasoningEffort("gpt-5.4", "none"))
}

// TestGPT61InstructionsSelection 验证 6.1 使用官方描述符内的 instructions 模板。
func TestGPT61InstructionsSelection(t *testing.T) {
	t.Parallel()

	sol := CodexBaseInstructionsForModel("gpt-6.1-sol")
	require.NotEmpty(t, sol)
	require.Contains(t, sol, "GPT-6")

	astra := CodexBaseInstructionsForModel("gpt-6-astra")
	require.NotEmpty(t, astra)

	// 6.1 与 5.6 必须使用不同的 instructions，否则模型会以错误身份运行
	require.NotEqual(t, CodexBaseInstructionsForModel("gpt-5.6-sol"), sol)

	// 未知模型回退到最新版本的 prompt，保证非空
	require.NotEmpty(t, CodexBaseInstructionsForModel("gpt-unknown-model"))
}

// TestDefaultModelsIncludeGPT61 验证默认模型表已包含 GPT-6.1 系列。
func TestDefaultModelsIncludeGPT61(t *testing.T) {
	t.Parallel()

	ids := DefaultModelIDs()
	for _, want := range []string{"gpt-6.1-sol", "gpt-6.1-terra", "gpt-6-astra"} {
		require.Contains(t, ids, want)
	}
}
