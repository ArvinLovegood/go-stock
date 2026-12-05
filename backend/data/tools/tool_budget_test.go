package tools

// tool_budget_test.go — 老链路工具筛选（FitToolsForQuestion）与 token 预算的守护测试。

import (
	"strings"
	"testing"

	"go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/db"
)

// initToolsTestDB Tools() 会读取设置（GetAllDataTools → GetSettingConfig），需要 db.Dao
// 且有 settings/ai_config 表。用共享内存 SQLite，不落盘。
func initToolsTestDB(t *testing.T) {
	t.Helper()
	db.Init("file:tools_budget_test?mode=memory&cache=shared&_pragma=busy_timeout(10000)")
	if err := db.Dao.AutoMigrate(&data.Settings{}, &data.AIConfig{}); err != nil {
		t.Fatalf("迁移 settings/ai_config 表失败: %v", err)
	}
}

func mkTool(name string) toolkit.Tool {
	return toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        name,
			Description: name + " 的描述",
			Parameters:  &toolkit.FunctionParameters{Type: "object", Properties: map[string]any{}},
		},
	}
}

func toolNames(ts []toolkit.Tool) map[string]bool {
	out := make(map[string]bool, len(ts))
	for _, t := range ts {
		out[t.Function.Name] = true
	}
	return out
}

func TestToolTokenBudget(t *testing.T) {
	cases := []struct {
		name          string
		contextWindow int
		outputTokens  int
		want          int
	}{
		{"上下文未知：不设预算", 0, 8192, 0},
		{"64k 上下文 / 8192 输出", 65536, 8192, 33609},
		{"32k 上下文 / 8192 输出", 32768, 8192, 4118},
		{"16k 上下文：扣完预留已为负，取下限", 16384, 8192, 4000},
		{"输出上限未知：按上下文的一半预留", 65536, 0, 11491},
	}
	for _, c := range cases {
		if got := ToolTokenBudget(c.contextWindow, c.outputTokens); got != c.want {
			t.Errorf("%s: budget=%d, want %d", c.name, got, c.want)
		}
	}
}

func TestFitToolsForQuestion_KeepsCoreGroupsAndAlwaysKeepTools(t *testing.T) {
	all := []toolkit.Tool{
		mkTool("GetCurrentTime"),            // base
		mkTool("GetStockInfo"),              // stock_analysis
		mkTool("SearchNews"),                // news_research（问题未命中，但属常驻核心组）
		mkTool("GetStockMoneyData"),         // money_flow
		mkTool("CreateAiRecommendStocks"),   // ai_analysis：无条件保留
		mkTool("SendDingDingMessage"),       // operations：无条件保留
		mkTool("GetStockGroups"),            // operations：未命中 → 剔除
		mkTool("MergeStockConcepts"),        // operations：未命中 → 剔除
		mkTool("GetAIAnalysisHistory"),      // ai_analysis：未命中 → 剔除
		mkTool("UnregisteredAlwaysVisible"), // 未登记分组 → 保留
	}
	// 问题命中个股分析 + 资金流两个分组：资讯工具不能像 ToolsForQuestion 那样被筛掉
	kept, stats := FitToolsForQuestion(all, "分析一下贵州茅台的资金流向", "", 0, 0)
	got := toolNames(kept)
	for _, name := range []string{"GetCurrentTime", "GetStockInfo", "SearchNews", "GetStockMoneyData",
		"CreateAiRecommendStocks", "SendDingDingMessage", "UnregisteredAlwaysVisible"} {
		if !got[name] {
			t.Errorf("%s 应保留", name)
		}
	}
	for _, name := range []string{"GetStockGroups", "MergeStockConcepts", "GetAIAnalysisHistory"} {
		if got[name] {
			t.Errorf("%s 未被问题命中，应剔除", name)
		}
	}
	if stats.GroupFiltered != 3 || stats.ToolsAfter != len(kept) || stats.ToolsBefore != len(all) {
		t.Errorf("统计不符: %+v", stats)
	}
	if stats.Budget != 0 || stats.BudgetDropped != 0 {
		t.Errorf("上下文未知时不应启用预算裁剪: %+v", stats)
	}
	// 保留工具应保持原相对顺序
	var order []string
	for _, tl := range kept {
		order = append(order, tl.Function.Name)
	}
	if strings.Join(order, ",") != "GetCurrentTime,GetStockInfo,SearchNews,GetStockMoneyData,CreateAiRecommendStocks,SendDingDingMessage,UnregisteredAlwaysVisible" {
		t.Errorf("保留工具顺序不符: %v", order)
	}
}

func TestFitToolsForQuestion_MatchesPromptKeywordsAndNamedTools(t *testing.T) {
	all := []toolkit.Tool{
		mkTool("FollowStock"),         // operations
		mkTool("GetStockGroups"),      // operations
		mkTool("SetTradingPrice"),     // operations
		mkTool("GetAIAnalysisDetail"), // ai_analysis
	}

	// 提示词里写了工具全名：无条件保留，哪怕分组未被命中
	kept, _ := FitToolsForQuestion(all, "分析一下贵州茅台", "分析完请调用 GetStockGroups 保存分组", 0, 0)
	got := toolNames(kept)
	if !got["GetStockGroups"] {
		t.Errorf("提示词点名的工具应保留")
	}
	if got["FollowStock"] || got["SetTradingPrice"] || got["GetAIAnalysisDetail"] {
		t.Errorf("未命中也未点名的工具应剔除: %v", got)
	}

	// 提示词命中分组关键词：该分组保留（工具要用什么常由提示词模板决定）
	kept, _ = FitToolsForQuestion(all, "分析一下贵州茅台", "分析完把它们加入自选股，并设置预警价位", 0, 0)
	got = toolNames(kept)
	if !got["FollowStock"] || !got["SetTradingPrice"] {
		t.Errorf("提示词命中运营组关键词，运营工具应保留: %v", got)
	}
	if got["GetAIAnalysisDetail"] {
		t.Errorf("AI 分析组未命中应剔除: %v", got)
	}
}

func TestFitToolsForQuestion_BudgetTrimsLargestUnmatchedCoreFirst(t *testing.T) {
	// 必保工具（base / 问题命中分组）描述很长，单它们就远超预算下限（4000）
	heavy := strings.Repeat("长", 6000)
	matched := mkTool("GetStockInfo") // stock_analysis：问题命中 → 不裁
	matched.Function.Description = heavy
	base := mkTool("GetCurrentTime") // base → 不裁
	base.Function.Description = heavy
	big := mkTool("SearchNews") // news_research：核心组，问题未命中 → 可裁
	big.Function.Description = strings.Repeat("很长", 200)
	small := mkTool("GetMarketData") // market：核心组，问题未命中 → 可裁
	all := []toolkit.Tool{big, matched, base, small}
	total := EstimateToolsTokens(all)

	// 预算恰好容不下 big：只裁 big（核心组未命中里 schema 最大的），其余不动。
	// 上下文窗口按预算反推：budget = (cw - 8192 - 20000) * 0.9。
	budget := total - EstimateToolsTokens([]toolkit.Tool{big}) + 10
	contextWindow := int(float64(budget)/toolBudgetSafetyRatio) + 8192 + toolBudgetSysPromptReserve + toolBudgetConversationReserve
	kept, stats := FitToolsForQuestion(all, "分析一下贵州茅台", "", contextWindow, 8192)
	got := toolNames(kept)
	if got["SearchNews"] {
		t.Errorf("schema 最大的未命中核心工具应先被裁: %v", got)
	}
	for _, name := range []string{"GetStockInfo", "GetCurrentTime", "GetMarketData"} {
		if !got[name] {
			t.Errorf("%s 不应被裁: %v", name, got)
		}
	}
	if stats.BudgetDropped != 1 || stats.TokensAfter > stats.Budget {
		t.Errorf("预算裁剪统计不符: %+v", stats)
	}

	// 预算极小（16k 上下文 → 取下限）：可裁的都裁光后，剩下必保工具即使仍超预算也原样保留
	kept, stats = FitToolsForQuestion(all, "分析一下贵州茅台", "", 16384, 8192)
	got = toolNames(kept)
	if len(kept) != 2 || !got["GetStockInfo"] || !got["GetCurrentTime"] {
		t.Errorf("只应剩下必保工具: %v", got)
	}
	if stats.BudgetDropped != 2 || stats.TokensAfter != EstimateToolsTokens(kept) || stats.Budget != toolBudgetFloor {
		t.Errorf("预算裁剪统计不符: %+v", stats)
	}
}

func TestFitToolsForQuestion_EmptyAndZeroTokens(t *testing.T) {
	if got, stats := FitToolsForQuestion(nil, "问题", "", 65536, 8192); got != nil || stats.ToolsBefore != 0 {
		t.Errorf("空输入应原样返回: %v %+v", got, stats)
	}
	all := []toolkit.Tool{mkTool("GetStockInfo"), mkTool("SearchNews")}
	kept, stats := FitToolsForQuestion(all, "", "", 65536, 8192)
	if len(kept) != 2 || stats.TokensBefore != EstimateToolsTokens(all) || stats.BudgetDropped != 0 {
		t.Errorf("64k 下两个工具应全部保留: %v %+v", kept, stats)
	}
}

// TestFitToolsForQuestion_RealToolList 真实工具全集上的回归：
// 荐股落库 / 推送 / 资讯工具必须在场，运营管理类工具在未命中时剔除。
func TestFitToolsForQuestion_RealToolList(t *testing.T) {
	initToolsTestDB(t)
	all := FilterTempDisabledTools(Tools(nil))
	if len(all) < 100 {
		t.Fatalf("工具全集过少（%d），设置未就绪", len(all))
	}

	mustKeepIfPresent := func(kept []toolkit.Tool, names ...string) {
		t.Helper()
		have := toolNames(kept)
		for _, name := range names {
			if toolNames(all)[name] && !have[name] {
				t.Errorf("%s 在全集中存在，筛选后必须保留", name)
			}
		}
	}

	// 场景 1：问题只命中个股分析 + 资金流
	kept, stats := FitToolsForQuestion(all, "分析一下贵州茅台的资金流向", "", 0, 0)
	mustKeepIfPresent(kept, "GetCurrentTime", "GetStockInfo", "SearchNews", "GetStockMoneyData",
		"CreateAiRecommendStocks", "BatchCreateAiRecommendStocks",
		"SendDingDingMessage", "SendToDingDing", "SendFeishuMessage", "SendToFeishu")
	if have := toolNames(kept); have["GetStockGroups"] || have["MergeStockConcepts"] {
		t.Errorf("未被命中的运营管理工具应剔除")
	}
	if stats.GroupFiltered == 0 || len(kept) >= len(all) {
		t.Errorf("分组筛选应剔除一部分工具: %d -> %d", len(all), len(kept))
	}

	// 场景 2：系统提示词要求推送与加自选（问题里没提）
	prompt := "分析完把结论推送给我，并把它们加入自选股。"
	kept, _ = FitToolsForQuestion(all, "分析一下贵州茅台", prompt, 0, 0)
	mustKeepIfPresent(kept, "FollowStock", "SendDingDingMessage", "SendFeishuMessage")

	// 场景 3：64k 预算充足，不触发预算裁剪；32k 预算紧张，只裁未命中的核心工具
	_, stats64 := FitToolsForQuestion(all, "分析一下贵州茅台的资金流向", "", 65536, 8192)
	if stats64.BudgetDropped != 0 {
		t.Errorf("64k 预算下不应触发预算裁剪: %+v", stats64)
	}
	kept32, stats32 := FitToolsForQuestion(all, "分析一下贵州茅台的资金流向", "", 32768, 8192)
	if stats32.BudgetDropped == 0 || stats32.TokensAfter >= stats32.TokensBefore {
		t.Errorf("32k 预算下应裁剪: %+v", stats32)
	}
	mustKeepIfPresent(kept32, "CreateAiRecommendStocks", "GetCurrentTime", "GetStockInfo", "GetStockMoneyData")
}
