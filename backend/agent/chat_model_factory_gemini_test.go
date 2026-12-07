package agent

import "testing"

func TestNormalizeGeminiBaseURL(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"empty", "", ""},
		{"root", "https://generativelanguage.googleapis.com", "https://generativelanguage.googleapis.com"},
		{"root with slash", "https://generativelanguage.googleapis.com/", "https://generativelanguage.googleapis.com"},
		{"old openai compatible preset", "https://generativelanguage.googleapis.com/v1beta/openai", "https://generativelanguage.googleapis.com"},
		{"old openai compatible preset with slash", "https://generativelanguage.googleapis.com/v1beta/openai/", "https://generativelanguage.googleapis.com"},
		{"custom proxy untouched", "https://gemini.proxy.local", "https://gemini.proxy.local"},
		{"custom proxy with compat suffix", "https://gemini.proxy.local/v1beta/openai", "https://gemini.proxy.local"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizeGeminiBaseURL(c.in)
			if got != c.want {
				t.Fatalf("normalizeGeminiBaseURL(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}
