package service

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
	"github.com/stretchr/testify/require"
)

// TestOpenAISubscriptionLongContextExempt 验证 6.1 Sol 订阅长上下文豁免的判定。
//
// 官方对订阅（OAuth）账号的 GPT-6.1 Sol 不按长上下文加价；不豁免会让同一模型
// 在订阅与 API 两条路上出现双重口径的计费偏差。
func TestOpenAISubscriptionLongContextExempt(t *testing.T) {
	t.Parallel()

	oauthAccount := &Account{Platform: PlatformOpenAI, Type: AccountTypeOAuth}
	apiKeyAccount := &Account{Platform: PlatformOpenAI, Type: AccountTypeAPIKey}

	// OAuth + 6.1 Sol（含 effort 后缀）→ 豁免
	require.True(t, openAISubscriptionLongContextExempt(oauthAccount, &OpenAIForwardResult{UpstreamModel: "gpt-6.1-sol"}))
	require.True(t, openAISubscriptionLongContextExempt(oauthAccount, &OpenAIForwardResult{UpstreamModel: "gpt-6.1-sol-high"}))

	// UpstreamModel 为空时回退到 Model
	require.True(t, openAISubscriptionLongContextExempt(oauthAccount, &OpenAIForwardResult{Model: "gpt-6.1-sol"}))

	// API Key 账号不豁免（API 计费账号按价卡收附加费）
	require.False(t, openAISubscriptionLongContextExempt(apiKeyAccount, &OpenAIForwardResult{UpstreamModel: "gpt-6.1-sol"}))

	// OAuth 但非 6.1 Sol 模型不豁免
	require.False(t, openAISubscriptionLongContextExempt(oauthAccount, &OpenAIForwardResult{UpstreamModel: "gpt-5.6-sol"}))
	require.False(t, openAISubscriptionLongContextExempt(oauthAccount, &OpenAIForwardResult{UpstreamModel: "gpt-6.1-terra"}))

	// 空账号 / 空结果不豁免
	require.False(t, openAISubscriptionLongContextExempt(nil, &OpenAIForwardResult{UpstreamModel: "gpt-6.1-sol"}))
	require.False(t, openAISubscriptionLongContextExempt(oauthAccount, nil))
}

// TestGPT61SolSubscriptionLongContextCost 对比豁免前后 6.1 Sol 超长上下文的计费差异，
// 锁定「订阅账号不收附加费」的计费口径。
func TestGPT61SolSubscriptionLongContextCost(t *testing.T) {
	t.Parallel()

	svc := NewBillingService(nil, nil)
	require.NotNil(t, svc)

	// 超过 272k 阈值的上下文（输入 300k tokens）
	tokens := UsageTokens{InputTokens: 300_000}
	baseModel := "gpt-6.1-sol"

	pricing := svc.getFallbackPricing(baseModel)
	require.NotNil(t, pricing)
	require.Equal(t, 272000, pricing.LongContextInputThreshold)

	// 豁免路径：长上下文计费被关闭 → 输入按基准价
	exemptCost, err := svc.calculateCostWithServiceTierPolicy(baseModel, tokens, 1.0, "", false)
	require.NoError(t, err)
	require.NotNil(t, exemptCost)

	// 非豁免路径：长上下文计费开启 → 输入按 2 倍
	nonExemptCost, err := svc.calculateCostWithServiceTierPolicy(baseModel, tokens, 1.0, "", true)
	require.NoError(t, err)
	require.NotNil(t, nonExemptCost)

	// 附加费生效时费用应更高（输入 2 倍）
	require.Greater(t, nonExemptCost.TotalCost, exemptCost.TotalCost,
		"长上下文附加费路径的总费用必须高于豁免路径")

	// 豁免路径的输入费用 = 300k * 基准输入价
	expectedExemptInput := 300_000 * 2e-6
	require.InDelta(t, expectedExemptInput, exemptCost.InputCost, expectedExemptInput*1e-9,
		"豁免路径输入费用应等于基准价")
}

// TestGPT61SolModelRequiresResponsesForTools 锁定 6.1 的工具调用协议约束。
func TestGPT61SolModelRequiresResponsesForTools(t *testing.T) {
	t.Parallel()

	require.True(t, openai.RequiresResponsesForToolCalls("gpt-6.1-sol"))
	require.True(t, openai.RequiresResponsesForToolCalls("gpt-6.1-terra"))
	require.False(t, openai.RequiresResponsesForToolCalls("gpt-5.6-sol"))
}
