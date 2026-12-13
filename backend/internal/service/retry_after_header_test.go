package service

import (
	"net/http"
	"testing"
	"time"
)

func TestParseRetryAfterHeader(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  time.Duration
	}{
		{name: "seconds", value: "30", want: 30 * time.Second},
		{name: "zero", value: "0", want: 0},
		{name: "negative", value: "-5", want: 0},
		{name: "invalid", value: "not-a-number", want: 0},
		{name: "empty", value: "", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := http.Header{}
			if tt.value != "" {
				h.Set("Retry-After", tt.value)
			}
			if got := parseRetryAfterHeader(h); got != tt.want {
				t.Fatalf("parseRetryAfterHeader(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestParseRetryAfterHeaderHTTPDate(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", time.Now().Add(40*time.Second).UTC().Format(http.TimeFormat))
	got := parseRetryAfterHeader(h)
	if got < 30*time.Second || got > 45*time.Second {
		t.Fatalf("HTTP date parsed to %v, want about 40s", got)
	}
}

func TestParseRetryAfterHeaderCapsAtOneHour(t *testing.T) {
	h := http.Header{}
	h.Set("Retry-After", "86400")
	if got := parseRetryAfterHeader(h); got != time.Hour {
		t.Fatalf("cap = %v, want 1h", got)
	}
}
