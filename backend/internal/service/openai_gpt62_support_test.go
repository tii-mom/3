package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

func TestGPT62ModelRecognition(t *testing.T) {
	for _, model := range []string{
		"gpt-6.2-sol", "gpt-6.2-sol-low", "gpt-6.2-sol-openai-compact",
		"gpt-6.2-astra", "gpt-6.2-astra-max", "openai/gpt-6.2-sol",
	} {
		require.NotEmpty(t, openai.GPT62ModelID(model), model)
	}
	for _, model := range []string{"gpt-6.2", "gpt-6.2-foo", "gpt-6.1-sol", "gpt-5.6-sol"} {
		require.Empty(t, openai.GPT62ModelID(model), model)
	}
	require.Equal(t, "gpt-6.2-sol", normalizeKnownOpenAICodexModel("gpt-6.2-sol-high"))
	require.Equal(t, "gpt-6.2-astra", normalizeKnownOpenAICodexModel("gpt-6.2-astra-max"))
}

func TestGPT62EffortValidation(t *testing.T) {
	for _, model := range []string{"gpt-6.2-sol", "gpt-6.2-astra"} {
		require.Error(t, openai.ValidateGPT62ReasoningEffort(model, "none"))
		require.Error(t, openai.ValidateGPT62ReasoningEffort(model, "minimal"))
		require.NoError(t, openai.ValidateGPT62ReasoningEffort(model, "low"))
		require.NoError(t, openai.ValidateGPT62ReasoningEffort(model, "xhigh"))
	}
	require.NoError(t, openai.ValidateGPT62ReasoningEffort("gpt-5.6-sol", "none"))
}

func TestGPT62InstructionsUseOfficialDescriptor(t *testing.T) {
	for _, model := range []string{"gpt-6.2-sol", "gpt-6.2-astra"} {
		instructions := openai.CodexBaseInstructionsForModel(model)
		require.NotEmpty(t, instructions, model)
		require.Greater(t, len(instructions), 1000, model)
	}
}

func TestGPT62FallbackPricing(t *testing.T) {
	s := NewBillingService(nil, nil)
	require.NotNil(t, s)

	sol := s.getFallbackPricing("gpt-6.2-sol")
	require.NotNil(t, sol)
	require.InDelta(t, 2e-6, sol.InputPricePerToken, 1e-12)
	require.InDelta(t, 10e-6, sol.OutputPricePerToken, 1e-12)

	astra := s.getFallbackPricing("gpt-6.2-astra")
	require.NotNil(t, astra)
	require.InDelta(t, 8e-6, astra.InputPricePerToken, 1e-12)
	require.InDelta(t, 40e-6, astra.OutputPricePerToken, 1e-12)

	// effort 后缀不应影响计价
	require.InDelta(t, sol.InputPricePerToken, s.getFallbackPricing("gpt-6.2-sol-high").InputPricePerToken, 1e-12)
}
