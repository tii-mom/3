package service

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Wei-Shaw/sub2api/internal/pkg/openai"
)

func TestGPT63ModelRecognition(t *testing.T) {
	for _, model := range []string{
		"gpt-6.3-astra", "gpt-6.3-astra-low", "gpt-6.3-astra-persistent",
		"gpt-6.3-astra-ultra", "gpt-6.3-astra-openai-compact", "openai/gpt-6.3-astra",
	} {
		require.NotEmpty(t, openai.GPT63ModelID(model), model)
	}
	for _, model := range []string{"gpt-6.3", "gpt-6.3-sol", "gpt-6.3-foo", "gpt-6.2-astra"} {
		require.Empty(t, openai.GPT63ModelID(model), model)
	}
	require.Equal(t, "gpt-6.3-astra", normalizeKnownOpenAICodexModel("gpt-6.3-astra-max"))
	require.Equal(t, "gpt-6.3-astra", normalizeKnownOpenAICodexModel("gpt-6.3-astra-persistent"))
	require.Equal(t, "gpt-6.3-astra", NormalizeOpenAICompatRequestedModel("gpt-6.3-astra-high"))
}

func TestGPT63RegisteredInCodexAliasMap(t *testing.T) {
	require.Equal(t, "gpt-6.3-astra", codexModelMap["gpt-6.3-astra"])
	require.Equal(t, "gpt-6.3-astra", getNormalizedCodexModel("gpt-6.3-astra"))
	require.True(t, isOpenAIGPT6Model("gpt-6.3-astra"))
	require.True(t, openai.RequiresResponsesForToolCalls("gpt-6.3-astra"))
}

func TestGPT63InstructionsUseOfficialDescriptor(t *testing.T) {
	instructions := openai.CodexBaseInstructionsForModel("gpt-6.3-astra")
	require.NotEmpty(t, instructions)
	require.Greater(t, len(instructions), 1000)
}

func TestGPT63FallbackPricing(t *testing.T) {
	s := NewBillingService(nil, nil)
	require.NotNil(t, s)

	astra := s.getFallbackPricing("gpt-6.3-astra")
	require.NotNil(t, astra)
	require.InDelta(t, 8e-6, astra.InputPricePerToken, 1e-12)
	require.InDelta(t, 40e-6, astra.OutputPricePerToken, 1e-12)
	require.InDelta(t, 0.4e-6, astra.CacheReadPricePerToken, 1e-12)

	// effort 后缀不应影响计价
	require.InDelta(t, astra.InputPricePerToken, s.getFallbackPricing("gpt-6.3-astra-persistent").InputPricePerToken, 1e-12)
}
