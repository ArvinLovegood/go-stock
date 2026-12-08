package localapi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"go-stock/backend/agent"
)

// 域订阅是这个模块里唯一"按能力面收缩接口"的机制：
// 分类错一个工具，用户关掉某个域时就会连带失去本不想关的能力。
// 所以这里对分类做覆盖性断言，而不是只抽查几个。
func TestEveryStaticToolHasKnownDomain(t *testing.T) {
	for _, tl := range staticTools() {
		d := domainOfTool(tl.Name, tierOf(tl))
		if !IsKnownDomain(d) {
			t.Fatalf("工具 %q 的域 %q 不在已知列表里", tl.Name, d)
		}
	}
}

// 名单里的 key 必须都能被 IsKnownDomain 认出来，否则配置写错域名会静默失效。
func TestToolDomainTableUsesKnownKeys(t *testing.T) {
	for name, d := range toolDomains {
		if !IsKnownDomain(d) {
			t.Fatalf("工具 %q 映射到未知域 %q", name, d)
		}
	}
}

func TestDomainClassificationSpotChecks(t *testing.T) {
	cases := []struct {
		name string
		tier string
		want string
	}{
		// 手写便捷接口与桥接工具同名同域：关掉 quote 时两者应该一起消失。
		{"stock_quote", TierRead, DomainQuote},
		{"GetStockKLine", TierRead, DomainQuote},
		{"market_overview", TierRead, DomainMarket},
		{"GetLongTigerList", TierRead, DomainMarket},
		{"iwencai_query", TierRead, DomainSelect},
		{"GetStockResearchReport", TierRead, DomainResearch},
		{"market_news", TierRead, DomainNews},
		{"GetFundKLine", TierRead, DomainVariety},
		{"ai_reports_list", TierRead, DomainAI},
		{"SearchKnowledgeBase", TierRead, DomainKnowledge},
		{"prompt_templates_list", TierRead, DomainConfig},
		{"GetCurrentTime", TierRead, DomainSystem},
		// 写工具默认归配置域，推送与数字货币例外。
		{"CreateStockGroup", TierWrite, DomainConfig},
		{"SavePromptTemplate", TierWrite, DomainConfig},
		{"SendToFeishu", TierWrite, DomainNotify},
		{"SendDingDingMessage", TierWrite, DomainNotify},
		{"CreateAiRecommendStocks", TierWrite, DomainAI},
		// 高危工具：下单归数字货币，MCP 服务管理归配置，导出图片归系统。
		{"PlaceBinanceOrder", TierDanger, DomainCrypto},
		{"CancelOKXOrder", TierDanger, DomainCrypto},
		{"CreateMCPServer", TierDanger, DomainConfig},
		{"MarkdownToImage", TierDanger, DomainSystem},
		// 未进名单的新工具按词干兜底，不能掉进"未知"。
		{"GetSomethingKLine", TierRead, DomainQuote},
		{"QuerySomeNewsFeed", TierRead, DomainNews},
		{"BrandNewTodo", TierRead, DomainSystem},
	}
	for _, c := range cases {
		if got := domainOfTool(c.name, c.tier); got != c.want {
			t.Errorf("domainOfTool(%q,%q) = %q, want %q", c.name, c.tier, got, c.want)
		}
	}
}

func TestNormalizeDomainsCleansInput(t *testing.T) {
	got := normalizeDomains([]string{" QUOTE ", "quote", "", "not-a-domain", "market", "MARKET"})
	want := []string{DomainQuote, DomainMarket}
	if len(got) != len(want) {
		t.Fatalf("normalizeDomains = %#v, want %#v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("normalizeDomains[%d] = %q, want %q", i, got[i], want[i])
		}
	}
	if normalizeDomains(nil) != nil {
		t.Fatal("空输入应返回 nil（表示全部启用）")
	}
}

// newDomainTestServer 提供一个只含三个工具的最小服务：
// quote / market 只读各一个，CreateStockGroup 属配置域的写工具。
func newDomainTestServer(t *testing.T, allowWrite bool) (*Server, *httptest.Server) {
	t.Helper()
	reg := NewRegistry()
	reg.Add(&Tool{
		Name:   "stock_quote",
		Title:  "实时行情",
		Tier:   TierRead,
		Schema: objectSchema(map[string]any{"codes": propString("股票代码")}, "codes"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			return map[string]any{"codes": argString(args, "codes")}, nil
		},
	})
	reg.Add(&Tool{
		Name:   "market_overview",
		Title:  "市场概览",
		Tier:   TierRead,
		Schema: objectSchema(nil),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			return map[string]any{"ok": true}, nil
		},
	})
	writeReg := NewRegistry()
	writeReg.Add(&Tool{
		Name:     "CreateStockGroup",
		Title:    "新建自选分组",
		Tier:     TierWrite,
		Mutating: true,
		Schema:   objectSchema(map[string]any{"name": propString("分组名")}, "name"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			return map[string]any{"created": argString(args, "name")}, nil
		},
	})
	s := &Server{
		registry:       reg,
		writeRegistry:  writeReg,
		dangerRegistry: NewRegistry(),
		version:        "test-version",
		token:          testToken,
		statePath:      filepath.Join(t.TempDir(), "local-api.json"),
		addr:           "127.0.0.1:0",
		startedAt:      time.Now(),
		sem:            make(chan struct{}, 4),
	}
	s.SetWriteEnabled(allowWrite)
	ts := httptest.NewServer(s.middleware(s.routes()))
	t.Cleanup(ts.Close)
	return s, ts
}

func toolNameSet(t *testing.T, payload map[string]any) map[string]bool {
	t.Helper()
	raw, ok := payload["data"].([]any)
	if !ok {
		t.Fatalf("payload has no data array: %#v", payload)
	}
	out := make(map[string]bool, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			if name, ok := m["name"].(string); ok {
				out[name] = true
			}
		}
	}
	return out
}

func TestDisabledDomainHidesToolsAndRejectsCalls(t *testing.T) {
	s, ts := newDomainTestServer(t, true)

	_, payload := doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", testToken)
	names := toolNameSet(t, payload)
	for _, want := range []string{"stock_quote", "market_overview", "CreateStockGroup"} {
		if !names[want] {
			t.Fatalf("初始状态下工具 %q 应在列表里: %#v", want, names)
		}
	}

	s.SetDisabledDomains([]string{DomainQuote})

	_, payload = doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", testToken)
	names = toolNameSet(t, payload)
	if names["stock_quote"] {
		t.Fatalf("关闭 quote 域后 stock_quote 不应出现在列表: %#v", names)
	}
	if !names["market_overview"] || !names["CreateStockGroup"] {
		t.Fatalf("关闭 quote 不应影响其它域: %#v", names)
	}
	if got := payload["disabledDomains"]; got == nil {
		t.Fatal("tools 响应应包含 disabledDomains")
	}

	// 直接调用已关域的工具：403 + domain_disabled，而不是 404。
	// 404 会让调用方以为"工具名写错了"，403 才能指向真正的原因（设置页里关掉了）。
	resp, body := doRequest(t, ts, http.MethodPost, "/api/v1/tools/stock_quote", `{"codes":"sh600519"}`, testToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	errObj, _ := body["error"].(map[string]any)
	if errObj == nil || errObj["code"] != "domain_disabled" {
		t.Fatalf("error = %#v, want domain_disabled", body["error"])
	}

	// 恢复订阅后立刻可用，不需要重启。
	s.SetDisabledDomains(nil)
	_, payload = doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", testToken)
	if !toolNameSet(t, payload)["stock_quote"] {
		t.Fatal("恢复订阅后 stock_quote 应重新出现")
	}
	resp, _ = doRequest(t, ts, http.MethodPost, "/api/v1/tools/stock_quote", `{"codes":"sh600519"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("恢复后调用 status = %d, want 200", resp.StatusCode)
	}
}

// 域关闭时即使写权限没开，也应该报 domain_disabled：用户最后一次操作是关域，
// 提示"写工具默认关闭"会让人误以为开写就能用。
func TestDomainDenialTakesPrecedenceOverWriteDenial(t *testing.T) {
	s, ts := newDomainTestServer(t, false)
	s.SetDisabledDomains([]string{DomainConfig})

	resp, body := doRequest(t, ts, http.MethodPost, "/api/v1/tools/CreateStockGroup", `{"name":"x"}`, testToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	errObj, _ := body["error"].(map[string]any)
	if errObj == nil || errObj["code"] != "domain_disabled" {
		t.Fatalf("error = %#v, want domain_disabled", body["error"])
	}

	// 域打开但写权限关闭时，回到 write_disabled 语义。
	s.SetDisabledDomains(nil)
	resp, body = doRequest(t, ts, http.MethodPost, "/api/v1/tools/CreateStockGroup", `{"name":"x"}`, testToken)
	errObj, _ = body["error"].(map[string]any)
	if resp.StatusCode != http.StatusForbidden || errObj == nil || errObj["code"] != "write_disabled" {
		t.Fatalf("status=%d error=%#v, want 403 write_disabled", resp.StatusCode, body["error"])
	}
}

func TestDomainsEndpointReportsCounts(t *testing.T) {
	s, ts := newDomainTestServer(t, false)
	s.SetDisabledDomains([]string{DomainMarket})

	resp, payload := doRequest(t, ts, http.MethodGet, "/api/v1/domains", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	raw, _ := payload["data"].([]any)
	if len(raw) != len(allDomains) {
		t.Fatalf("domains = %d, want %d", len(raw), len(allDomains))
	}
	byKey := make(map[string]map[string]any, len(raw))
	for _, item := range raw {
		if m, ok := item.(map[string]any); ok {
			if k, ok := m["key"].(string); ok {
				byKey[k] = m
			}
		}
	}
	quote := byKey[DomainQuote]
	if quote == nil || quote["enabled"] != true {
		t.Fatalf("quote 域应为启用: %#v", quote)
	}
	market := byKey[DomainMarket]
	if market == nil || market["enabled"] != false {
		t.Fatalf("market 域应为关闭: %#v", market)
	}
}

// MCP 客户端的 tools/list 来自注册快照，域切换必须整体重建工具表，
// 否则会出现"REST 已经看不到，客户端却还在列表里"的不一致。
func TestMCPToolsFollowDomainSwitch(t *testing.T) {
	s, ts := newTestServer(t)
	cli := newMCPClient(t, ts.URL+"/mcp", map[string]string{"Authorization": "Bearer " + testToken})
	initialize(t, cli)

	listNames := func() map[string]bool {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := cli.ListTools(ctx, mcp.ListToolsRequest{})
		if err != nil {
			t.Fatalf("list tools: %v", err)
		}
		names := make(map[string]bool, len(res.Tools))
		for _, tl := range res.Tools {
			names[tl.Name] = true
		}
		return names
	}

	// echo 没有业务关键词，落在 system 域；prompt_templates_list 属 config 域。
	names := listNames()
	if !names["echo"] || !names["prompt_templates_list"] {
		t.Fatalf("初始工具表不完整: %#v", names)
	}

	s.SetDisabledDomains([]string{DomainSystem})
	names = listNames()
	if names["echo"] {
		t.Fatalf("关闭 system 域后 MCP 仍能看到 echo: %#v", names)
	}
	if !names["prompt_templates_list"] {
		t.Fatalf("关闭 system 域不应影响 config 域: %#v", names)
	}

	s.SetDisabledDomains(nil)
	names = listNames()
	if !names["echo"] {
		t.Fatalf("恢复订阅后 MCP 应重新看到 echo: %#v", names)
	}
}

// 桥接自 agent 的工具占总数的大头。这里用真实工具源检查分类覆盖面：
// 兜底规则必须接住每一个新工具，且不能把绝大多数工具全堆到 system 域。
func TestEveryBridgedToolHasKnownDomain(t *testing.T) {
	ensureTestDB(t)
	SetToolSource(agent.BuiltinToolsForBridge)
	t.Cleanup(func() { SetToolSource(nil) })

	read, write, danger := bridgeTools()
	total := len(read) + len(write) + len(danger)
	if total < 50 {
		t.Fatalf("真实工具源只桥接出 %d 个工具，工具源可能没注入成功", total)
	}

	counts := map[string]int{}
	for _, group := range [][]*Tool{read, write, danger} {
		for _, tl := range group {
			d := domainOfTool(tl.Name, tierOf(tl))
			if !IsKnownDomain(d) {
				t.Fatalf("工具 %q 的域 %q 不在已知列表里", tl.Name, d)
			}
			counts[d]++
		}
	}
	if counts[DomainSystem] > total/2 {
		t.Fatalf("超过一半工具落进 system 域，兜底分类失效: %v", counts)
	}
	t.Logf("真实工具 %d 个，域分布: %v", total, counts)
}
