package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

// TestGPT61SolRecognitionAndPricing 覆盖 GPT-6.1 系列的识别、归一化与计费策略。
//
// 这三条链路必须同时成立：识别决定后续所有 6.1 专属行为是否触发，
// 归一化决定带 effort 后缀的模型名能否落到正确基名，
// 计费决定最终扣费金额。任一环节缺失都会表现为静默的额度错账。
func TestGPT61SolRecognitionAndPricing(t *testing.T) {
	t.Parallel()

	// 1. 模型识别：合法后缀命中，非法后缀不命中（但仍需可被请求校验捕获）
	require.True(t, openai.IsGPT61SolModelSpelling("gpt-6.1-sol"))
	require.True(t, openai.IsGPT61SolModelSpelling("gpt-6.1-sol-high"))
	require.True(t, openai.IsGPT61SolModelSpelling("gpt-6.1-sol-openai-compact"))
	require.False(t, openai.IsGPT61SolModelSpelling("gpt-6.1-sol-bogus"))
	require.False(t, openai.IsGPT61SolModelSpelling("gpt-6.1-terra"))
	require.True(t, openai.IsGPT61TerraModelSpelling("gpt-6.1-terra"))

	// 2. 归一化：供应商前缀与 effort 后缀都应落到基名
	require.Equal(t, "gpt-6.1-sol", normalizeKnownOpenAICodexModel("gpt-6.1-sol"))
	require.Equal(t, "gpt-6.1-sol", normalizeKnownOpenAICodexModel("gpt-6.1-sol-high"))
	require.Equal(t, "gpt-6.1-sol", normalizeKnownOpenAICodexModel("openai/gpt-6.1-sol"))
	require.Equal(t, "gpt-6.1-terra", normalizeKnownOpenAICodexModel("gpt-6.1-terra"))
	require.Equal(t, "gpt-6-astra", normalizeKnownOpenAICodexModel("gpt-6"))

	// 3. GPT-6 家族判定：决定缓存写入溢价与长上下文策略是否生效
	require.True(t, isOpenAIGPT6Model("gpt-6.1-sol"))
	require.True(t, isOpenAIGPT6Model("gpt-6.1-terra"))
	require.True(t, isOpenAIGPT6Model("gpt-6-astra"))
	require.False(t, isOpenAIGPT6Model("gpt-5.6-sol"))

	// 4. 计费：官方定价与长上下文阈值
	svc := NewBillingService(nil, nil)
	require.NotNil(t, svc)

	p := svc.getFallbackPricing("gpt-6.1-sol")
	require.NotNil(t, p, "gpt-6.1-sol 应有 fallback 定价")
	require.Equal(t, 2e-6, p.InputPricePerToken)
	require.Equal(t, 10e-6, p.OutputPricePerToken)
	require.Equal(t, 2.5e-6, p.CacheCreationPricePerToken)
	require.Equal(t, 0.1e-6, p.CacheReadPricePerToken)
	require.Equal(t, 272000, p.LongContextInputThreshold)

	pTerra := svc.getFallbackPricing("gpt-6.1-terra")
	require.NotNil(t, pTerra)
	require.Equal(t, 1e-6, pTerra.InputPricePerToken)

	// 5. reasoning effort：6.1 不支持 none / minimal，其它模型不受影响
	require.Error(t, openai.ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "none"))
	require.Error(t, openai.ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "minimal"))
	require.NoError(t, openai.ValidateGPT61SolReasoningEffort("gpt-6.1-sol", "low"))
	require.NoError(t, openai.ValidateGPT61SolReasoningEffort("gpt-5.6-sol", "none"))

	// 6. instructions：6.1 使用官方描述符内的模板，与 5.6 不同
	inst := openai.CodexBaseInstructionsForModel("gpt-6.1-sol")
	require.Contains(t, inst, "GPT-6")
	require.NotEqual(t, openai.CodexBaseInstructionsForModel("gpt-5.6-sol"), inst)
}
