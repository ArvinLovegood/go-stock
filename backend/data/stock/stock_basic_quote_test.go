package stock

import "testing"

func TestNormalizeUSInternalCode(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"usAAPL", "gb_aapl"},
		{"usaapl", "gb_aapl"},
		{"gb_AAPL", "gb_aapl"},
		{"gb_aapl", "gb_aapl"},
		{" GB_TSLA ", "gb_tsla"},
		{"sh600519", "sh600519"},
		{"hk00700", "hk00700"},
	}
	for _, c := range cases {
		if got := normalizeUSInternalCode(c.in); got != c.want {
			t.Errorf("normalizeUSInternalCode(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestIsUSInternalCode(t *testing.T) {
	yes := []string{"usAAPL", "gb_aapl", "GB_TSLA", "usaapl"}
	no := []string{"sh600519", "hk00700", "sz000001", "us", "gb_"}
	for _, code := range yes {
		if !isUSInternalCode(code) {
			t.Errorf("isUSInternalCode(%q) = false, want true", code)
		}
	}
	for _, code := range no {
		if isUSInternalCode(code) {
			t.Errorf("isUSInternalCode(%q) = true, want false", code)
		}
	}
}
