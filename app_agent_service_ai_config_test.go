package main

import "testing"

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
