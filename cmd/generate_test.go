package cmd

import "testing"

func TestReplaceEmoji(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{"circle with selector", "⭕️ 正しい", "○ 正しい"},
		{"circle without selector", "⭕ 正しい", "○ 正しい"},
		{"cross with selector", "❌️ 違う", "× 違う"},
		{"cross without selector", "❌ 違う", "× 違う"},
		{"stray selector", "a️b", "ab"},
		{"arrows unchanged", "← → ↑ ↓", "← → ↑ ↓"},
		{"plain text unchanged", "食べる", "食べる"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := replaceEmoji(tt.input); got != tt.want {
				t.Errorf("replaceEmoji(%q) = %q, want %q", tt.input, got, tt.want)
			}
		})
	}
}
