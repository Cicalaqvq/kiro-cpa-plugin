package modelcapabilities

import "testing"

func TestHyphenatedClaudeAlias(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input  string
		want   string
		wantOK bool
	}{
		{"claude-sonnet-5.6", "claude-sonnet-5-6", true},
		{"claude-opus-5.5", "claude-opus-5-5", true},
		{"claude-haiku-5.5", "claude-haiku-5-5", true},
		{"claude-opus-4.6", "claude-opus-4-6", true},
		{"Claude-Sonnet-4.5", "claude-sonnet-4-5", true},
		{"claude-opus-5", "", false},
		{"claude-sonnet-5-6", "", false},
		{"gpt-5.6-sol", "", false},
		{"minimax-m2.5", "", false},
		{"deepseek-3.2", "", false},
		{"auto", "", false},
		{"future-model", "", false},
	}
	for _, tc := range tests {
		got, ok := HyphenatedClaudeAlias(tc.input)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("HyphenatedClaudeAlias(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestCanonicalizeClaudeAlias(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input  string
		want   string
		wantOK bool
	}{
		{"claude-sonnet-5-6", "claude-sonnet-5.6", true},
		{"claude-opus-5-5", "claude-opus-5.5", true},
		{"claude-haiku-5-5", "claude-haiku-5.5", true},
		{"claude-opus-4-6", "claude-opus-4.6", true},
		{"Claude-Opus-4-8", "claude-opus-4.8", true},
		{"claude-sonnet-5.6", "", false},
		{"claude-opus-5", "", false},
		{"claude-sonnet-4-20250514", "", false},
		{"claude-opus-4-5-20251101", "", false},
		{"gpt-5.6-sol", "", false},
		{"future-model", "", false},
	}
	for _, tc := range tests {
		got, ok := CanonicalizeClaudeAlias(tc.input)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("CanonicalizeClaudeAlias(%q) = (%q, %v), want (%q, %v)", tc.input, got, ok, tc.want, tc.wantOK)
		}
	}
}
