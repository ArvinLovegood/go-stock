package localapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// bridgeFakeTool 是最小可用的 eino 工具实现，用来替代真实 agent 工具：
// 真实工具依赖数据库设置与上游网络，单测只需要验证「桥接」这一层的行为。
type bridgeFakeTool struct {
	name   string
	desc   string
	params map[string]*schema.ParameterInfo
	run    func(ctx context.Context, args string) (string, error)
}

func (f *bridgeFakeTool) Info(ctx context.Context) (*schema.ToolInfo, error) {
	params := f.params
	if params == nil {
		params = map[string]*schema.ParameterInfo{}
	}
	return &schema.ToolInfo{
		Name:        f.name,
		Desc:        f.desc,
		ParamsOneOf: schema.NewParamsOneOfByParams(params),
	}, nil
}

func (f *bridgeFakeTool) InvokableRun(ctx context.Context, args string, opts ...tool.Option) (string, error) {
	if f.run != nil {
		return f.run(ctx, args)
	}
	return `{"ok":true}`, nil
}

// useFakeToolSource 注入固定工具源，并在测试结束后清空，避免用例之间互相污染。
func useFakeToolSource(t *testing.T, tools ...tool.BaseTool) {
	t.Helper()
	SetToolSource(func() []tool.BaseTool { return tools })
	t.Cleanup(func() { SetToolSource(nil) })
}

func newBridgeServer(t *testing.T, danger bool) (*Server, *httptest.Server) {
	t.Helper()
	read, write, dangerTools := bridgeTools()
	s := &Server{
		registry:       NewRegistry(),
		writeRegistry:  NewRegistry(),
		dangerRegistry: NewRegistry(),
		version:        "test-version",
		token:          testToken,
		statePath:      filepath.Join(t.TempDir(), "local-api.json"),
		addr:           "127.0.0.1:0",
		startedAt:      time.Now(),
		sem:            make(chan struct{}, 4),
		dangerEnabled:  danger,
	}
	for _, item := range read {
		s.registry.Add(item)
	}
	for _, item := range write {
		s.writeRegistry.Add(item)
	}
	for _, item := range dangerTools {
		s.dangerRegistry.Add(item)
	}
	ts := httptest.NewServer(s.middleware(s.routes()))
	t.Cleanup(ts.Close)
	return s, ts
}

func TestBridgeSplitsToolsByTier(t *testing.T) {
	useFakeToolSource(t,
		&bridgeFakeTool{name: "GetCurrentTime", desc: "当前时间"},
		&bridgeFakeTool{name: "CreateStockGroup", desc: "新建分组"},
		&bridgeFakeTool{name: "PlaceBinanceOrder", desc: "下单"},
	)
	read, write, danger := bridgeTools()

	if len(read) != 1 || read[0].Name != "GetCurrentTime" {
		t.Fatalf("read tier = %v, want [GetCurrentTime]", bridgeToolNames(read))
	}
	if len(write) != 1 || write[0].Name != "CreateStockGroup" {
		t.Fatalf("write tier = %v, want [CreateStockGroup]", bridgeToolNames(write))
	}
	if len(danger) != 1 || danger[0].Name != "PlaceBinanceOrder" {
		t.Fatalf("danger tier = %v, want [PlaceBinanceOrder]", bridgeToolNames(danger))
	}
	if read[0].Mutating || !write[0].Mutating || !danger[0].Mutating {
		t.Fatalf("mutating flags mismatch: read=%v write=%v danger=%v",
			read[0].Mutating, write[0].Mutating, danger[0].Mutating)
	}
	if danger[0].RiskNote == "" {
		t.Fatal("danger tool should carry a risk note")
	}
}

func TestBridgeClassifyPrefixRules(t *testing.T) {
	cases := map[string]string{
		"GetStockKLine":          TierRead,
		"SelectAStock":           TierRead,
		"QueryIwencai":           TierRead,
		"AiRecommendStocks":      TierRead,
		"AddStockToGroup":        TierWrite,
		"BatchMoveStocksToGroup": TierWrite,
		"SendToFeishu":           TierWrite,
		"SetTradingPrice":        TierWrite,
		"CleanupStockCodes":      TierWrite,
		"MarkdownToImage":        TierDanger,
		"CancelOKXOrder":         TierDanger,
		"CreateMCPServer":        TierDanger,
	}
	for name, want := range cases {
		if got := classifyBridgeTool(name); got != want {
			t.Errorf("classifyBridgeTool(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestBridgeBuildsObjectSchema(t *testing.T) {
	useFakeToolSource(t, &bridgeFakeTool{
		name: "GetStockKLine",
		desc: "查询K线",
		params: map[string]*schema.ParameterInfo{
			"code":  {Type: "string", Desc: "股票代码", Required: true},
			"limit": {Type: "integer", Desc: "条数"},
		},
	})
	read, _, _ := bridgeTools()
	if len(read) != 1 {
		t.Fatalf("read tier count = %d, want 1", len(read))
	}
	sch := read[0].Schema
	if sch["type"] != "object" {
		t.Fatalf("schema type = %v, want object", sch["type"])
	}
	props, ok := sch["properties"].(map[string]any)
	if !ok {
		t.Fatalf("schema has no properties: %#v", sch)
	}
	if _, ok := props["code"]; !ok {
		t.Fatalf("schema missing code property: %#v", props)
	}
	required, _ := sch["required"].([]any)
	if len(required) != 1 || required[0] != "code" {
		t.Fatalf("schema required = %#v, want [code]", sch["required"])
	}
}

func TestBridgeToolCallReturnsJSON(t *testing.T) {
	useFakeToolSource(t, &bridgeFakeTool{
		name: "GetStockInfo",
		desc: "股票信息",
		params: map[string]*schema.ParameterInfo{
			"code": {Type: "string", Desc: "股票代码", Required: true},
		},
		run: func(ctx context.Context, args string) (string, error) {
			if !strings.Contains(args, "600519") {
				return "", nil
			}
			return `{"code":"600519","name":"贵州茅台"}`, nil
		},
	})
	_, ts := newBridgeServer(t, false)

	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/GetStockInfo", `{"code":"600519"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: %#v", resp.StatusCode, payload)
	}
	data, ok := payload["data"].(map[string]any)
	if !ok || data["name"] != "贵州茅台" {
		t.Fatalf("unexpected data: %#v", payload["data"])
	}
}

func TestBridgePlainTextWrappedAsText(t *testing.T) {
	useFakeToolSource(t, &bridgeFakeTool{
		name: "GetCurrentTime",
		desc: "当前时间",
		run: func(ctx context.Context, args string) (string, error) {
			return "当前本地时间是：2026-12-08 16:00:00 星期二", nil
		},
	})
	_, ts := newBridgeServer(t, false)

	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/GetCurrentTime", `{}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200: %#v", resp.StatusCode, payload)
	}
	data, ok := payload["data"].(map[string]any)
	if !ok {
		t.Fatalf("data = %#v, want object", payload["data"])
	}
	if !strings.Contains(data["text"].(string), "2026-12-08") {
		t.Fatalf("text = %v", data["text"])
	}
}

func TestBridgeWriteToolFollowsSwitch(t *testing.T) {
	useFakeToolSource(t, &bridgeFakeTool{
		name: "CreateStockGroup",
		desc: "新建分组",
		run:  func(ctx context.Context, args string) (string, error) { return `{"id":1}`, nil },
	})
	s, ts := newBridgeServer(t, false)

	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/CreateStockGroup", `{"name":"测试"}`, testToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	if code := errorCode(t, payload); code != "write_disabled" {
		t.Fatalf("error code = %q, want write_disabled", code)
	}

	s.SetWriteEnabled(true)
	resp, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/CreateStockGroup", `{"name":"测试"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status after enabling write = %d, want 200: %#v", resp.StatusCode, payload)
	}
}

func TestBridgeDangerToolNeedsExplicitOptIn(t *testing.T) {
	useFakeToolSource(t, &bridgeFakeTool{
		name: "PlaceBinanceOrder",
		desc: "币安下单",
		run:  func(ctx context.Context, args string) (string, error) { return `{"orderId":9}`, nil },
	})
	// 写权限开着也不应该放行下单：高危是独立的一道闸门。
	s, ts := newBridgeServer(t, false)
	s.SetWriteEnabled(true)

	if names := bridgeToolNames(s.enabledTools()); contains(names, "PlaceBinanceOrder") {
		t.Fatalf("danger tool leaked into enabled list: %v", names)
	}
	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/PlaceBinanceOrder", `{}`, testToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	if code := errorCode(t, payload); code != "danger_disabled" {
		t.Fatalf("error code = %q, want danger_disabled", code)
	}

	s.dangerEnabled = true
	if names := bridgeToolNames(s.enabledTools()); !contains(names, "PlaceBinanceOrder") {
		t.Fatalf("danger tool missing after opt-in: %v", names)
	}
	resp, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/PlaceBinanceOrder", `{}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status after opt-in = %d, want 200: %#v", resp.StatusCode, payload)
	}
}

func TestBridgeToolTimeoutHonoured(t *testing.T) {
	// 工具忽略 ctx 也要能被超时切断：这是桥接层最关键的一处收敛。
	useFakeToolSource(t, &bridgeFakeTool{
		name: "GetSlowData",
		desc: "很慢的查询",
		run: func(ctx context.Context, args string) (string, error) {
			time.Sleep(1500 * time.Millisecond)
			return `{"ok":true}`, nil
		},
	})
	read, _, _ := bridgeTools()
	if len(read) != 1 {
		t.Fatalf("read tier count = %d, want 1", len(read))
	}
	read[0].Timeout = 50 * time.Millisecond

	s := &Server{
		registry:       NewRegistry(),
		writeRegistry:  NewRegistry(),
		dangerRegistry: NewRegistry(),
		version:        "test",
		token:          testToken,
		statePath:      filepath.Join(t.TempDir(), "local-api.json"),
		addr:           "127.0.0.1:0",
		startedAt:      time.Now(),
		sem:            make(chan struct{}, 2),
	}
	s.registry.Add(read[0])
	ts := httptest.NewServer(s.middleware(s.routes()))
	t.Cleanup(ts.Close)

	start := time.Now()
	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/GetSlowData", `{}`, testToken)
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("call took %v, timeout not enforced", elapsed)
	}
	if resp.StatusCode != http.StatusGatewayTimeout {
		t.Fatalf("status = %d, want 504: %#v", resp.StatusCode, payload)
	}
}

func TestBridgeToolPanicIsolated(t *testing.T) {
	useFakeToolSource(t, &bridgeFakeTool{
		name: "GetBoom",
		desc: "会崩的查询",
		run: func(ctx context.Context, args string) (string, error) {
			panic("boom")
		},
	})
	_, ts := newBridgeServer(t, false)

	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/GetBoom", `{}`, testToken)
	if resp.StatusCode != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502: %#v", resp.StatusCode, payload)
	}
}

func TestBridgeMetaExposesTiers(t *testing.T) {
	useFakeToolSource(t,
		&bridgeFakeTool{name: "GetCurrentTime", desc: "当前时间"},
		&bridgeFakeTool{name: "CreateStockGroup", desc: "新建分组"},
		&bridgeFakeTool{name: "PlaceBinanceOrder", desc: "下单"},
	)
	_, ts := newBridgeServer(t, false)

	resp, payload := doRequest(t, ts, http.MethodGet, "/api/v1/meta", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	data := dataOf(t, payload)
	counts, ok := data["counts"].(map[string]any)
	if !ok {
		t.Fatalf("counts missing: %#v", data)
	}
	if counts["read"] != float64(1) || counts["write"] != float64(0) || counts["danger"] != float64(0) {
		t.Fatalf("counts = %#v, want read=1 write=0 danger=0", counts)
	}
	disabled, _ := data["disabledDangerTools"].([]any)
	if len(disabled) != 1 || disabled[0] != "PlaceBinanceOrder" {
		t.Fatalf("disabledDangerTools = %#v", data["disabledDangerTools"])
	}
}

func TestNormalizeBridgeResult(t *testing.T) {
	if got, ok := normalizeBridgeResult(`{"a":1}`).(map[string]any); !ok || got["a"] != float64(1) {
		t.Fatalf("object result = %#v", normalizeBridgeResult(`{"a":1}`))
	}
	if got, ok := normalizeBridgeResult(`[1,2]`).([]any); !ok || len(got) != 2 {
		t.Fatalf("array result = %#v", normalizeBridgeResult(`[1,2]`))
	}
	if got, ok := normalizeBridgeResult("  ").(map[string]any); !ok || got["text"] != "" {
		t.Fatalf("empty result = %#v", normalizeBridgeResult("  "))
	}
	if got, ok := normalizeBridgeResult("# 标题").(map[string]any); !ok || got["text"] != "# 标题" {
		t.Fatalf("markdown result = %#v", normalizeBridgeResult("# 标题"))
	}
}

func TestBridgeNoSourceIsEmpty(t *testing.T) {
	SetToolSource(nil)
	read, write, danger := bridgeTools()
	if len(read)+len(write)+len(danger) != 0 {
		t.Fatalf("expected no bridge tools, got %d/%d/%d", len(read), len(write), len(danger))
	}
}

func TestParamsSchemaAlwaysObject(t *testing.T) {
	if got := paramsSchema(nil); got["type"] != "object" {
		t.Fatalf("nil params schema = %#v", got)
	}
	got := paramsSchema(schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{}))
	if got["type"] != "object" {
		t.Fatalf("empty params schema = %#v", got)
	}
	if _, ok := got["properties"].(map[string]any); !ok {
		t.Fatalf("empty params schema missing properties: %#v", got)
	}
}

// ---------------------------------------------------------------------------
// helpers
// ---------------------------------------------------------------------------

func bridgeToolNames(tools []*Tool) []string {
	out := make([]string, 0, len(tools))
	for _, t := range tools {
		out = append(out, t.Name)
	}
	return out
}

func contains(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func errorCode(t *testing.T, payload map[string]any) string {
	t.Helper()
	errObj, ok := payload["error"].(map[string]any)
	if !ok {
		raw, _ := json.Marshal(payload)
		t.Fatalf("payload has no error object: %s", raw)
	}
	code, _ := errObj["code"].(string)
	return code
}
