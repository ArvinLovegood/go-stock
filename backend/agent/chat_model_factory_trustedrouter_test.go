package agent

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/cloudwego/eino/schema"

	"go-stock/backend/data"
)

// TestDetectChatModelProvider_TrustedRouter 验证按主机名识别，且不受模型名前缀影响
func TestDetectChatModelProvider_TrustedRouter(t *testing.T) {
	cases := []struct {
		base, model string
		want        chatModelProvider
	}{
		{"https://api.trustedrouter.com/v1", "deepseek/deepseek-v4-flash", providerOpenRouter},
		{"https://api.trustedrouter.com/v1", "anthropic/claude-sonnet-5.5", providerOpenRouter},
		{"https://trustedrouter.com.example.org/v1", "gpt-4o", providerOpenAICompatible},
		{"https://api.deepseek.com", "deepseek-chat", providerDeepSeek},
	}
	for _, c := range cases {
		if got := detectChatModelProvider(c.base, c.model); got != c.want {
			t.Errorf("detectChatModelProvider(%q, %q) = %v, want %v", c.base, c.model, got, c.want)
		}
	}
}

// TestCreateChatModel_TrustedRouter 以本地 HTTP 代理模拟 TrustedRouter，检查实际发出的请求
func TestCreateChatModel_TrustedRouter(t *testing.T) {
	newFactoryTestDB(t)
	var header http.Header
	var requestURL string
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header, requestURL = r.Header.Clone(), r.URL.String()
		_ = json.NewDecoder(r.Body).Decode(&body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"c1","object":"chat.completion","model":"m","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()

	newModel := func(extraHeaders string) data.AIConfig {
		return data.AIConfig{
			BaseUrl:          "http://api.trustedrouter.com/v1",
			ApiKey:           "sk-test",
			ModelName:        "deepseek/deepseek-v4-flash",
			MaxTokens:        4096,
			ContextWindow:    128000,
			TimeOut:          30,
			Thinking:         true,
			HttpProxyEnabled: true,
			HttpProxy:        srv.URL,
			ExtraHeaders:     extraHeaders,
		}
	}
	generate := func(cfg data.AIConfig) {
		t.Helper()
		cm, err := createChatModel(context.Background(), cfg)
		if err != nil {
			t.Fatalf("createChatModel failed: %v", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if _, err = cm.Generate(ctx, []*schema.Message{schema.UserMessage("你好")}); err != nil {
			t.Fatalf("Generate failed: %v", err)
		}
	}

	generate(newModel(""))
	if requestURL != "http://api.trustedrouter.com/v1/chat/completions" {
		t.Errorf("unexpected url: %s", requestURL)
	}
	if got := header.Get("Authorization"); got != "Bearer sk-test" {
		t.Errorf("Authorization = %q", got)
	}
	if got := header.Get("X-Title"); got != "go-stock" {
		t.Errorf("X-Title = %q, want go-stock", got)
	}
	reasoning, _ := body["reasoning"].(map[string]any)
	if body["model"] != "deepseek/deepseek-v4-flash" || reasoning["enabled"] != true {
		t.Errorf("深度思考应以 reasoning.enabled 下发: %v", body)
	}
	for _, field := range []string{"provider", "models", "plugins", "transforms", "usage"} {
		if _, ok := body[field]; ok {
			t.Errorf("不应下发 %s 字段: %v", field, body)
		}
	}

	generate(newModel(`{"x-title":"自定义"}`))
	if got := header.Values("X-Title"); len(got) != 1 || got[0] != "自定义" {
		t.Errorf("应保留用户自定义的 X-Title, got %v", got)
	}

	other := newModel("")
	other.BaseUrl = "http://openrouter.ai/api/v1"
	generate(other)
	if got := header.Get("X-Title"); got != "" {
		t.Errorf("其他平台不应携带 X-Title, got %q", got)
	}
}

// TestBuildEmbeddingHTTPClient_TrustedRouterTitle 向量接口只对 TrustedRouter 附带 X-Title
func TestBuildEmbeddingHTTPClient_TrustedRouterTitle(t *testing.T) {
	var header http.Header
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header = r.Header.Clone()
		_, _ = w.Write([]byte(`{"data":[{"embedding":[1,0]}]}`))
	}))
	defer srv.Close()

	for base, want := range map[string]string{
		"http://api.trustedrouter.com/v1": "go-stock",
		"http://openrouter.ai/api/v1":     "",
	} {
		client := buildEmbeddingHTTPClient(&data.AIConfig{BaseUrl: base, HttpProxyEnabled: true, HttpProxy: srv.URL})
		if _, err := newOpenAICompatEmbeddingFunc(base, "sk-test", "openai/text-embedding-3-small", client)(context.Background(), "文本"); err != nil {
			t.Fatalf("embedding failed: %v", err)
		}
		if got := header.Get("X-Title"); got != want {
			t.Errorf("%s: X-Title = %q, want %q", base, got, want)
		}
	}
}
