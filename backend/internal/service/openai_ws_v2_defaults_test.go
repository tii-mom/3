package service

import "testing"

func TestApplyOpenAIWSV2AccountDefaults(t *testing.T) {
	parentID := int64(1)
	tests := []struct {
		name          string
		account       *Account
		wantEnabled   any
		wantMode      any
		wantExtraKeys bool
	}{
		{
			name:        "nil account is ignored",
			account:     nil,
			wantEnabled: nil,
			wantMode:    nil,
		},
		{
			name: "oauth account without extra gets defaults",
			account: &Account{
				Platform: PlatformOpenAI,
				Type:     AccountTypeOAuth,
			},
			wantEnabled:   true,
			wantMode:      OpenAIWSIngressModeCtxPool,
			wantExtraKeys: true,
		},
		{
			name: "explicit opt-out is preserved",
			account: &Account{
				Platform: PlatformOpenAI,
				Type:     AccountTypeOAuth,
				Extra: map[string]any{
					"openai_oauth_responses_websockets_v2_enabled": false,
					"openai_oauth_responses_websockets_v2_mode":    OpenAIWSIngressModeOff,
				},
			},
			wantEnabled: false,
			wantMode:    OpenAIWSIngressModeOff,
		},
		{
			name: "api key account is untouched",
			account: &Account{
				Platform: PlatformOpenAI,
				Type:     AccountTypeAPIKey,
			},
			wantEnabled: nil,
			wantMode:    nil,
		},
		{
			name: "shadow account is untouched",
			account: &Account{
				Platform:        PlatformOpenAI,
				Type:            AccountTypeOAuth,
				ParentAccountID: &parentID,
			},
			wantEnabled: nil,
			wantMode:    nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ApplyOpenAIWSV2AccountDefaults(tt.account)
			if tt.account == nil {
				return
			}
			gotEnabled := tt.account.Extra["openai_oauth_responses_websockets_v2_enabled"]
			gotMode := tt.account.Extra["openai_oauth_responses_websockets_v2_mode"]
			if gotEnabled != tt.wantEnabled {
				t.Fatalf("enabled = %v, want %v", gotEnabled, tt.wantEnabled)
			}
			if gotMode != tt.wantMode {
				t.Fatalf("mode = %v, want %v", gotMode, tt.wantMode)
			}
		})
	}
}
