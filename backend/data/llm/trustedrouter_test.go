package llm

import (
	"maps"
	"testing"
)

func TestIsTrustedRouterBaseURL(t *testing.T) {
	cases := map[string]bool{
		"https://api.trustedrouter.com/v1":       true,
		" https://API.TrustedRouter.com/v1/ ":    true,
		"https://api.trustedrouter.com.evil.com": false,
		"https://nottrustedrouter.com/v1":        false,
		"https://openrouter.ai/api/v1":           false,
		"":                                       false,
	}
	for base, want := range cases {
		if got := IsTrustedRouterBaseURL(base); got != want {
			t.Errorf("IsTrustedRouterBaseURL(%q) = %v, want %v", base, got, want)
		}
	}
}

func TestBuildExtraHeadersTrustedRouterTitle(t *testing.T) {
	const tr, other = "https://api.trustedrouter.com/v1", "https://openrouter.ai/api/v1"
	cases := []struct {
		base, extra string
		want        map[string]string
	}{
		{tr, "", map[string]string{"X-Title": "go-stock"}},
		{tr, `{"x-team-id":"a"}`, map[string]string{"X-Title": "go-stock", "x-team-id": "a"}},
		{tr, `{"x-title":"mine"}`, map[string]string{"x-title": "mine"}},
		{other, "", nil},
		{other, `{"x-team-id":"a"}`, map[string]string{"x-team-id": "a"}},
	}
	for _, c := range cases {
		if got := BuildExtraHeaders(c.base, c.extra, "s1"); !maps.Equal(got, c.want) {
			t.Errorf("BuildExtraHeaders(%q, %q) = %v, want %v", c.base, c.extra, got, c.want)
		}
	}
}
