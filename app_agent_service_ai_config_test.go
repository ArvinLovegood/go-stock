package main

import (
	"net/http"
	"net/http/httptest"
	"slices"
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

// newTrustedRouterProxy 以本地 HTTP 代理的形式模拟 TrustedRouter，测试不访问外网。
func newTrustedRouterProxy(t *testing.T) (*httptest.Server, *[]*http.Request) {
	t.Helper()
	requests := &[]*http.Request{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[
			{"id":"anthropic/claude-sonnet-5.5","context_length":1000000,"architecture":{"output_modalities":["text"]}},
			{"id":"openai/text-embedding-3-small","context_length":8191,"architecture":{"output_modalities":["embeddings"]}},
			{"id":"black-forest-labs/flux.2-pro","context_length":0,"architecture":{"output_modalities":["image"]}}
		]}`))
	}))
	t.Cleanup(srv.Close)
	return srv, requests
}

func TestFetchAiModelsTrustedRouter(t *testing.T) {
	srv, requests := newTrustedRouterProxy(t)
	got, err := fetchAiModels("http://api.trustedrouter.com/v1", "sk-test", "", true, srv.URL)
	if err != nil {
		t.Fatalf("fetchAiModels failed: %v", err)
	}
	want := []string{"anthropic/claude-sonnet-5.5", "openai/text-embedding-3-small"}
	if !slices.Equal(got, want) {
		t.Fatalf("models = %v, want %v", got, want)
	}
	req := (*requests)[0]
	if req.URL.String() != "http://api.trustedrouter.com/v1/models?view=compact" {
		t.Errorf("unexpected url: %s", req.URL)
	}
	if auth := req.Header.Get("Authorization"); auth != "" {
		t.Errorf("公开的模型列表接口不应携带 apiKey, got %q", auth)
	}
	if title := req.Header.Get("X-Title"); title != "go-stock" {
		t.Errorf("X-Title = %q, want go-stock", title)
	}
}

func TestFetchAiModelsOtherProviderUnchanged(t *testing.T) {
	srv, requests := newTrustedRouterProxy(t)
	got, err := fetchAiModels("http://openrouter.ai/api/v1", "sk-test", "", true, srv.URL)
	if err != nil {
		t.Fatalf("fetchAiModels failed: %v", err)
	}
	if len(got) != 3 {
		t.Errorf("其他平台不应过滤模型: %v", got)
	}
	req := (*requests)[0]
	if req.URL.RawQuery != "" || req.Header.Get("X-Title") != "" || req.Header.Get("Authorization") != "Bearer sk-test" {
		t.Errorf("其他平台的请求不应改变: %s %v", req.URL, req.Header)
	}
}

func TestFetchAiModelInfoTrustedRouterContextWindow(t *testing.T) {
	srv, _ := newTrustedRouterProxy(t)
	svc := &AgentService{}
	info := svc.FetchAiModelInfo("http://api.trustedrouter.com/v1", "sk-test", "anthropic/claude-sonnet-5.5", "", true, srv.URL)
	if info == nil || info.ContextWindow != 1000000 || info.Source != "api" {
		t.Fatalf("unexpected info: %+v", info)
	}
}
