package agent

// tool_budget_test.go — 工具 schema token 预算裁剪的守护测试。
//
// 覆盖三点：裁剪顺序（低层级先裁、同层内低相关度/大 schema 先裁、必保不裁）、
// 预算取值、以及把真实静态工具列表喂进 getToolsByQuestionWithinBudget 的端到端行为。

import (
	"context"
	"strings"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"go-stock/backend/agent/tools"
	"go-stock/backend/data"
)

// fakeSizedTool 可控 schema 体积的工具：pad 越大，估算 token 越多。
type fakeSizedTool struct {
	name string
	desc string
	pad  int
}

func (f fakeSizedTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return &schema.ToolInfo{
		Name: f.name,
		Desc: f.desc,
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"arg": {Type: "string", Desc: f.desc + strings.Repeat("x", f.pad)},
		}),
	}, nil
}

// sizedTokens 该工具在预算裁剪口径下的 token 数。
func sizedTokens(t tool.BaseTool) int {
	return toolSchemaTokens(t)
}

func hasTool(ts []tool.BaseTool, name string) bool {
	for _, t := range ts {
		if toolName(t) == name {
			return true
		}
	}
	return false
}

func TestFitToolsToTokenBudget_NoTrimWithinBudget(t *testing.T) {
	ts := []tool.BaseTool{fakeSizedTool{name: "a", pad: 50}, fakeSizedTool{name: "b", pad: 50}}
	classify := func(info *schema.ToolInfo, _ bool) (toolBudgetTier, int) {
		return tierMCPServerNamed, 0
	}
	got, stats := fitToolsToTokenBudget(ts, 1_000_000, classify)
	if len(got) != 2 || got[0] != ts[0] || got[1] != ts[1] {
		t.Fatalf("未超预算时应原样返回，got=%v", got)
	}
	if stats.Dropped != nil || stats.TokensAfter != stats.TokensBefore {
		t.Fatalf("未超预算不应有裁剪统计: %+v", stats)
	}
}

func TestFitToolsToTokenBudget_DropsLowestTierFirstAndKeepsPinned(t *testing.T) {
	namedBig := tool.BaseTool(fakeSizedTool{name: "named_big", pad: 400})
	namedSmall := tool.BaseTool(fakeSizedTool{name: "named_small", pad: 100})
	static := tool.BaseTool(fakeSizedTool{name: "static_unmatched", pad: 300})
	skill := tool.BaseTool(fakeSizedTool{name: "skill", pad: 300})
	pinned := tool.BaseTool(fakeSizedTool{name: "pinned", pad: 300})
	ts := []tool.BaseTool{pinned, namedBig, static, skill, namedSmall}
	classify := func(info *schema.ToolInfo, _ bool) (toolBudgetTier, int) {
		switch info.Name {
		case "named_big", "named_small":
			return tierMCPServerNamed, 0
		case "static_unmatched":
			return tierStaticUnmatched, 0
		case "skill":
			return tierMCPSkillDeclared, 0
		}
		return tierPinned, 0
	}
	total := sizedTokens(pinned) + sizedTokens(namedBig) + sizedTokens(static) + sizedTokens(skill) + sizedTokens(namedSmall)

	// 预算恰好容不下 named_big：同层内 schema 大的先裁，其余全部保留
	got, stats := fitToolsToTokenBudget(ts, total-sizedTokens(namedBig), classify)
	if hasTool(got, "named_big") {
		t.Fatalf("同层内 schema 最大的工具应最先被裁")
	}
	for _, name := range []string{"named_small", "static_unmatched", "skill", "pinned"} {
		if !hasTool(got, name) {
			t.Fatalf("%s 不应被裁: got=%v", name, got)
		}
	}
	if stats.Dropped[tierMCPServerNamed] != 1 || len(stats.Dropped) != 1 {
		t.Fatalf("只应裁掉最低层级的 1 个: %+v", stats.Dropped)
	}
	if got[0] != pinned {
		t.Fatalf("保留工具应保持原顺序，首元素应为 pinned")
	}

	// 预算更紧：最低层级裁光后，接着裁内置未命中层，必保与技能声明层不动
	got, stats = fitToolsToTokenBudget(ts, total-sizedTokens(namedBig)-sizedTokens(namedSmall)-sizedTokens(static), classify)
	for _, name := range []string{"pinned", "skill"} {
		if !hasTool(got, name) {
			t.Fatalf("%s 不应被裁: got=%v", name, got)
		}
	}
	for _, name := range []string{"named_big", "named_small", "static_unmatched"} {
		if hasTool(got, name) {
			t.Fatalf("%s 应被裁: got=%v", name, got)
		}
	}
	if stats.Dropped[tierMCPServerNamed] != 2 || stats.Dropped[tierStaticUnmatched] != 1 || stats.Dropped[tierMCPSkillDeclared] != 0 {
		t.Fatalf("层级裁剪统计不符: %+v", stats.Dropped)
	}
	if stats.TokensAfter != total-sizedTokens(namedBig)-sizedTokens(namedSmall)-sizedTokens(static) {
		t.Fatalf("裁剪后 token 数不符: after=%d", stats.TokensAfter)
	}
}

func TestFitToolsToTokenBudget_LowRelevanceDroppedFirstWithinTier(t *testing.T) {
	weak := tool.BaseTool(fakeSizedTool{name: "weak", pad: 100})     // 与问题无关
	strong := tool.BaseTool(fakeSizedTool{name: "strong", pad: 100}) // 同服务器有命中工具
	ts := []tool.BaseTool{weak, strong}
	classify := func(info *schema.ToolInfo, _ bool) (toolBudgetTier, int) {
		if info.Name == "strong" {
			return tierMCPServerNamed, 3
		}
		return tierMCPServerNamed, 0
	}
	// 预算只容得下一个：相关度低的先裁
	got, _ := fitToolsToTokenBudget(ts, sizedTokens(strong), classify)
	if hasTool(got, "weak") || !hasTool(got, "strong") {
		t.Fatalf("同层级内相关度低的应先被裁: got=%v", got)
	}
}

func TestFitToolsToTokenBudget_PinnedOverBudgetKeptAsIs(t *testing.T) {
	p1 := tool.BaseTool(fakeSizedTool{name: "p1", pad: 500})
	p2 := tool.BaseTool(fakeSizedTool{name: "p2", pad: 500})
	ts := []tool.BaseTool{p1, p2}
	classify := func(_ *schema.ToolInfo, _ bool) (toolBudgetTier, int) { return tierPinned, 0 }
	got, stats := fitToolsToTokenBudget(ts, 10, classify)
	if len(got) != 2 || stats.droppedTotal() != 0 {
		t.Fatalf("必保工具超出预算也不能裁: got=%v stats=%+v", got, stats)
	}
}

func TestFitToolsToTokenBudget_InfoFailureTreatedAsPinned(t *testing.T) {
	bad := &fakeBrokenTool{}
	good := tool.BaseTool(fakeSizedTool{name: "named", pad: 100})
	ts := []tool.BaseTool{bad, good}
	classify := func(info *schema.ToolInfo, _ bool) (toolBudgetTier, int) {
		return tierMCPServerNamed, 0
	}
	got, _ := fitToolsToTokenBudget(ts, 1, classify)
	// 预算为 1：可裁的正常工具被裁掉，Info 解析失败的工具按必保留下
	if len(got) != 1 || got[0] != tool.BaseTool(bad) {
		t.Fatalf("Info 解析失败的工具应按必保保留: got=%v", got)
	}
}

type fakeBrokenTool struct{}

func (f *fakeBrokenTool) Info(_ context.Context) (*schema.ToolInfo, error) {
	return nil, context.DeadlineExceeded
}

func TestGetToolsTokenBudget(t *testing.T) {
	cases := []struct {
		name          string
		contextWindow int
		maxTokens     int
		want          int
	}{
		{"64k 上下文 / 8192 输出", 65536, 8192, 33609},
		{"32k 上下文 / 8192 输出", 32768, 8192, 4118},
		{"16k 上下文：扣完预留已为负，取下限", 16384, 8192, 4000},
	}
	for _, c := range cases {
		got := getToolsTokenBudget(data.AIConfig{ContextWindow: c.contextWindow, MaxTokens: c.maxTokens})
		if got != c.want {
			t.Errorf("%s: budget=%d, want %d", c.name, got, c.want)
		}
	}
}

// TestToolBudgetClassifierFor 分级规则：内置工具看分组是否被关键词命中，
// MCP 工具看是内容命中、技能声明整台注入，还是仅服务器被点名。
func TestToolBudgetClassifierFor(t *testing.T) {
	const question = "分析一下贵州茅台的研报"
	// 内置工具用真实工具名，分组判定依赖 tools.toolGroupMap
	static := []tool.BaseTool{
		fakeSizedTool{name: "GetFollowedStocks"},   // base 组
		fakeSizedTool{name: "GetStockInfo"},        // stock_analysis（问题含「分析」→ 命中）
		fakeSizedTool{name: "GetMarketData"},       // market（核心常驻组，但问题未命中）
		fakeSizedTool{name: "SearchKnowledgeBase"}, // 常驻白名单（未登记分组）
	}
	mcpMatched := tools.MarkMCPTools([]tool.BaseTool{fakeSizedTool{name: "mcp_content", desc: "无关描述"}})[0]
	mcpDesc := tools.MarkMCPTools([]tool.BaseTool{fakeSizedTool{name: "mcp_desc", desc: "获取个股研报列表"}})[0]
	mcpSkill := tools.MarkMCPTools([]tool.BaseTool{fakeSizedTool{name: "mcp_skill", desc: "无关描述"}})[0]
	mcpNamed := tools.MarkMCPTools([]tool.BaseTool{fakeSizedTool{name: "mcp_named", desc: "无关描述"}})[0]
	mcpHint := tools.MarkMCPTools([]tool.BaseTool{fakeSizedTool{name: "mcp_hint", desc: "无关描述"}})[0]
	all := append(append([]tool.BaseTool(nil), static...), mcpMatched, mcpDesc, mcpSkill, mcpNamed, mcpHint)

	sel := &mcpSelection{
		serverOf:       map[string]uint{"mcp_content": 1, "mcp_skill": 2, "mcp_named": 2},
		serverDesc:     map[uint]string{2: "研报"},
		contentMatched: map[string]bool{"mcp_content": true},
		skillWholesale: map[string]bool{"mcp_skill": true},
	}
	classify := toolBudgetClassifierFor(all, question, "系统提示里点名了 mcp_hint 这个工具", sel)

	want := map[string]toolBudgetTier{
		"GetFollowedStocks":   tierPinned,
		"GetStockInfo":        tierPinned,
		"SearchKnowledgeBase": tierPinned,
		"GetMarketData":       tierStaticUnmatched,
		"mcp_content":         tierPinned,
		"mcp_desc":            tierPinned, // 描述与问题共享关键词「研报」
		"mcp_hint":            tierPinned, // 提示词里写了工具全名
		"mcp_skill":           tierMCPSkillDeclared,
		"mcp_named":           tierMCPServerNamed,
	}
	for _, tl := range []tool.BaseTool{static[0], static[1], static[2], static[3], mcpMatched, mcpDesc, mcpSkill, mcpNamed, mcpHint} {
		info, err := tl.Info(nil)
		if err != nil || info == nil {
			t.Fatalf("Info(%s) 失败: %v", toolName(tl), err)
		}
		got, _ := classify(info, tools.IsDynamicTool(tl))
		if got != want[info.Name] {
			t.Errorf("%s: tier=%v, want %v", info.Name, got, want[info.Name])
		}
	}
}

// TestSelectMCPToolsDetailedRecordsProvenance 来源信息与注入结果一致，供预算裁剪分级。
func TestSelectMCPToolsDetailedRecordsProvenance(t *testing.T) {
	groups := []mcpServerTools{
		{serverID: 7, serverName: "skill-srv", serverDesc: "技能服务器", tools: []tool.BaseTool{
			fakeMCPTool{name: "sk_a", desc: "无关"}, fakeMCPTool{name: "sk_b", desc: "无关"},
		}},
		{serverID: 8, serverName: "named-srv", tools: []tool.BaseTool{fakeMCPTool{name: "nm_a", desc: "无关"}}},
		{serverID: 9, serverName: "other-srv", tools: []tool.BaseTool{
			fakeMCPTool{name: "ct_match", desc: "查询天气"}, fakeMCPTool{name: "ct_skip", desc: "无关"},
		}},
		{serverID: 10, serverName: "idle-srv", tools: []tool.BaseTool{fakeMCPTool{name: "idle", desc: "无关"}}},
	}
	d := selectMCPToolsDetailed("查一下天气，用 named-srv", mcpInjectContext{skillServerIDs: []uint{7}}, groups)

	if len(d.injected) != 4 { // sk_a, sk_b, nm_a, ct_match
		t.Fatalf("注入工具数=%d, want 4: %v", len(d.injected), mcpTestToolNames(d.injected))
	}
	if !d.skillWholesale["sk_a"] || !d.skillWholesale["sk_b"] {
		t.Errorf("技能声明服务器的工具应记为 skillWholesale: %v", d.skillWholesale)
	}
	if d.skillWholesale["nm_a"] {
		t.Errorf("仅被点名的服务器不应记为 skillWholesale")
	}
	if !d.contentMatched["ct_match"] || d.contentMatched["ct_skip"] {
		t.Errorf("仅内容命中的工具应记为 contentMatched: %v", d.contentMatched)
	}
	if d.serverOf["sk_a"] != 7 || d.serverOf["nm_a"] != 8 || d.serverOf["ct_match"] != 9 {
		t.Errorf("工具所属服务器记录不符: %v", d.serverOf)
	}
	if d.serverDesc[7] != "技能服务器" {
		t.Errorf("服务器描述未记录: %v", d.serverDesc)
	}
	// 行为保持：旧签名只是薄封装
	injected, hit, total := selectMCPToolsForQuestion("查一下天气，用 named-srv", mcpInjectContext{skillServerIDs: []uint{7}}, groups)
	if len(injected) != len(d.injected) || total != d.total || len(hit) != len(d.hitServers) {
		t.Fatalf("selectMCPToolsForQuestion 与 detailed 结果不一致")
	}
}

// TestGetToolsByQuestionWithinBudget_StaticToolsOnly 真实静态工具列表：
// 预算关闭时与原 getToolsByQuestion 完全一致；预算极小时只剩必保工具。
func TestGetToolsByQuestionWithinBudget_StaticToolsOnly(t *testing.T) {
	initStaticToolsTestDB(t)
	const question = "分析一下贵州茅台的行情和资金流向"
	baseline := getToolsByQuestion(question, mcpInjectContext{}, false)

	same := getToolsByQuestionWithinBudget(question, mcpInjectContext{}, false, 0)
	if len(same) != len(baseline) {
		t.Fatalf("budget=0 应与原逻辑一致: %d vs %d", len(same), len(baseline))
	}
	for i := range baseline {
		if baseline[i] != same[i] {
			t.Fatalf("budget=0 时第 %d 个工具应与原逻辑相同", i)
		}
	}

	trimmed := getToolsByQuestionWithinBudget(question, mcpInjectContext{}, false, 1)
	if len(trimmed) == 0 || len(trimmed) >= len(baseline) {
		t.Fatalf("极小预算下应只剩必保工具且必有剩余: %d -> %d", len(baseline), len(trimmed))
	}
	pinned := make(map[string]bool)
	for _, t := range tools.FilterToolsByGroups(baseline, tools.MatchedToolGroups(question)) {
		pinned[toolName(t)] = true
	}
	for _, tl := range trimmed {
		if !pinned[toolName(tl)] {
			t.Fatalf("非必保工具不应保留: %s", toolName(tl))
		}
	}
	if estimateToolsTokens(trimmed) >= estimateToolsTokens(baseline) {
		t.Fatalf("裁剪后工具 schema token 应减少")
	}
}
