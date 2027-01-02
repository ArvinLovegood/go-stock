package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestResolveAIConfigFetchProxy(t *testing.T) {
	if got := resolveAIConfigFetchProxy(false, "http://127.0.0.1:7890"); got != "" {
		t.Fatalf("proxy disabled should be direct, got %q", got)
	}
	if got := resolveAIConfigFetchProxy(true, "  http://127.0.0.1:7890  "); got != "http://127.0.0.1:7890" {
		t.Fatalf("enabled proxy should use trimmed address, got %q", got)
	}
	if got := resolveAIConfigFetchProxy(true, "  "); got != "" {
		t.Fatalf("enabled but empty proxy should be direct, got %q", got)
	}
}

func TestTestAiAPIRequiresProxyAddress(t *testing.T) {
	svc := &AgentService{}
	got := svc.TestAiAPI("https://api.x.ai/v1", "sk-test", "", true, "")
	if got != "已启用 HTTP 代理，请填写代理地址" {
		t.Fatalf("unexpected result: %s", got)
	}
}

// newVoightProxy 以本地 HTTP 代理的形式模拟 Voight，测试不访问外网。
// /models 是公开接口，/key 仅接受 vk_valid。
func newVoightProxy(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/v1/models":
			_, _ = w.Write([]byte(`{"data":[{"id":"qwen/qwen4-35b-a3b"},{"id":"z-ai/glm-5.4"}]}`))
		case "/v1/key":
			if r.Header.Get("Authorization") != "Bearer vk_valid" {
				w.WriteHeader(http.StatusUnauthorized)
			}
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func TestTestAiAPIVoightChecksKey(t *testing.T) {
	proxy := newVoightProxy(t)
	svc := &AgentService{}
	const baseURL = "http://gateway.voight.xyz/v1"

	if got := svc.TestAiAPI(baseURL, "vk_valid", "", true, proxy); !strings.Contains(got, "测试成功") || !strings.Contains(got, "2 个模型") {
		t.Fatalf("valid key: unexpected result: %s", got)
	}
	if got := svc.TestAiAPI(baseURL, "vk_wrong", "", true, proxy); !strings.Contains(got, "测试失败") || !strings.Contains(got, "apiKey 无效") {
		t.Fatalf("wrong key: unexpected result: %s", got)
	}
}

func TestIsVoightBaseURL(t *testing.T) {
	cases := map[string]bool{
		"https://gateway.voight.xyz/v1":             true,
		" https://GATEWAY.voight.xyz/v1/ ":          true,
		"https://openrouter.ai/api/v1":              false,
		"https://example.com/?u=gateway.voight.xyz": false,
		"": false,
	}
	for base, want := range cases {
		if got := isVoightBaseURL(base); got != want {
			t.Errorf("isVoightBaseURL(%q) = %v, want %v", base, got, want)
		}
	}
}
