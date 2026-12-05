package tools

// tool_budget.go — 老链路（OpenAI 兼容接口直连工具调用）的工具筛选与 token 预算。
//
// 背景：老链路把工具全集的 schema 随每次请求下发。配置了较多 API Key 依赖的工具后，
// 工具 schema 可达数万 token，小上下文模型（如本地 Ollama 32k）光工具就占满上下文，
// 请求 400 后降级为「去掉工具重试」，模型只能回答没有可用工具。
//
// 做法（FitToolsForQuestion）分两步：
//  1. 分组筛选（无条件）：基础组、核心研究组与跨场景常驻工具保留，其余分组仅在
//     「问题 + 系统提示词」命中关键词时保留；
//  2. token 预算（仅超限时）：仍超出上下文能给的预算时，从核心研究组里未被关键词
//     命中的工具开始，按 schema 从大到小裁剪，直到落入预算。

import (
	"sort"
	"strings"
	"unicode"

	toolkit "go-stock/backend/data/toolkit"

	"github.com/bytedance/sonic"
)

// legacyAlwaysKeepTools 老链路无条件保留的跨场景工具：其使用由系统提示词而非问题措辞决定，
// 按关键词裁剪会让模型想调却调不到。
//   - 推荐记录落库：老链路系统提示词固定追加「最后必须调用 CreateAiRecommendStocks 保存推荐记录」
//   - 消息推送：提示词模板常要求「分析完推送到钉钉/飞书」
var legacyAlwaysKeepTools = map[string]bool{
	"CreateAiRecommendStocks":      true,
	"BatchCreateAiRecommendStocks": true,
	"SendDingDingMessage":          true,
	"SendToDingDing":               true,
	"SendFeishuMessage":            true,
	"SendToFeishu":                 true,
}

// legacyCoreToolGroups 老链路常驻的核心研究组，与 Agent 链路的常驻组（coreResearchGroups）对齐。
// 新闻/资金流等是 AI 总结的基础能力，不能因为问题命中了别的分组就丢掉。
var legacyCoreToolGroups = []dataToolGroup{
	dataToolGroupStockAnalysis,
	dataToolGroupMarket,
	dataToolGroupNewsResearch,
	dataToolGroupScreening,
	dataToolGroupMoneyFlow,
}

const (
	// toolBudgetSysPromptReserve 给系统提示（模板 + 强制规则）预留的 token。
	toolBudgetSysPromptReserve = 8000
	// toolBudgetConversationReserve 给对话历史、预置的宏观数据问答与工具结果预留的 token。
	toolBudgetConversationReserve = 12000
	// toolBudgetSafetyRatio 安全系数：token 估算有偏差（实测约为真实值的 93%），留边际防止裁剪后仍超限。
	toolBudgetSafetyRatio = 0.9
	// toolBudgetFloor 预算下限：再小的上下文也要给必保工具留出位置（必保工具本身不参与裁剪）。
	toolBudgetFloor = 4000
)

// ToolTokenBudget 计算单轮请求中工具 schema 可占用的 token 上限（估算口径，见 EstimateToolsTokens）。
//
// contextWindow 为输入 + 输出的总容量：先扣减输出预留（API 约束 input + max_tokens ≤ 上下文），
// 再为系统提示与对话内容留出空间，最后乘安全系数。
// contextWindow <= 0 表示上下文窗口未知，返回 0 表示不做预算裁剪。
func ToolTokenBudget(contextWindow, outputMaxTokens int) int {
	if contextWindow <= 0 {
		return 0
	}
	if outputMaxTokens <= 0 || outputMaxTokens >= contextWindow {
		outputMaxTokens = contextWindow / 2
	}
	budget := int(float64(contextWindow-outputMaxTokens-toolBudgetSysPromptReserve-toolBudgetConversationReserve) * toolBudgetSafetyRatio)
	if budget < toolBudgetFloor {
		budget = toolBudgetFloor
	}
	return budget
}

// estimateTextTokens 文本 token 估算，与 Agent 链路 agent.estimateTokens 同一启发式
// （汉字约 1.3 字/token，其余约 4 字/token）。
func estimateTextTokens(text string) int {
	if text == "" {
		return 0
	}
	chinese, other := 0, 0
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			chinese++
		} else {
			other++
		}
	}
	return int(float64(chinese)/1.3+float64(other)/4.0) + 1
}

// EstimateToolsTokens 估算一批工具 schema 的 token 占用（按请求体 tools 字段的 JSON 估算）。
func EstimateToolsTokens(ts []toolkit.Tool) int {
	total := 0
	for _, t := range ts {
		if data, err := sonic.Marshal(t); err == nil {
			total += estimateTextTokens(string(data))
		} else {
			total += estimateTextTokens(t.Function.Name) + estimateTextTokens(t.Function.Description) + 50
		}
		total += 16 // 每个工具的 JSON 包装/分隔开销
	}
	return total
}

// ToolFitStats FitToolsForQuestion 的筛选统计，供日志与测试断言。
type ToolFitStats struct {
	ToolsBefore int
	ToolsAfter  int
	// GroupFiltered 被分组筛选剔除的工具数。
	GroupFiltered int
	// Budget token 预算（估算口径）；0 表示上下文窗口未知，未启用预算裁剪。
	Budget int
	// TokensBefore / TokensAfter 预算裁剪前后的工具 schema token 估算（Budget=0 时均为 0）。
	TokensBefore int
	TokensAfter  int
	// BudgetDropped 因超出预算被剔除的工具数。
	BudgetDropped int
}

// FitToolsForQuestion 老链路调用模型前的工具筛选，返回可直接下发的工具列表。
//
// all 为工具全集（已剔除临时屏蔽的慢工具）；question 为用户问题；promptText 为最终下发的
// 系统提示词；contextWindow / outputMaxTokens 为模型上下文窗口与输出上限（contextWindow
// 传 0 表示未知，跳过预算裁剪）。
//
// 与 ToolsForQuestion 的区别：核心研究组常驻（不因命中多个分组而丢掉资讯/资金流工具），
// 且关键词同时匹配系统提示词——老链路要用哪些工具常由提示词模板决定（如推送、落库），
// 只看问题会把提示词点名的能力筛掉。
func FitToolsForQuestion(all []toolkit.Tool, question, promptText string, contextWindow, outputMaxTokens int) ([]toolkit.Tool, ToolFitStats) {
	var stats ToolFitStats
	stats.ToolsBefore = len(all)
	stats.ToolsAfter = len(all)
	if len(all) == 0 {
		return all, stats
	}

	kwMatched, namedInPrompt := matchLegacyToolGroups(question, promptText)

	// 第一步：分组筛选。
	// droppable 记录「核心研究组里未被关键词命中」的工具在 kept 中的下标，
	// 供第二步预算裁剪；其余保留下来的工具一律不参与裁剪。
	var droppable []int
	kept := make([]toolkit.Tool, 0, len(all))
	for _, t := range all {
		if legacyAlwaysKeepTools[t.Function.Name] || namedInPrompt[t.Function.Name] {
			kept = append(kept, t)
			continue
		}
		group, grouped := dataToolGroupMap[t.Function.Name]
		// 未登记分组的工具一律保留（向后兼容，与 filterDataToolsByGroups 一致）
		if !grouped {
			kept = append(kept, t)
			continue
		}
		// 问题或系统提示词命中该分组的关键词
		if kwMatched[group] {
			kept = append(kept, t)
			continue
		}
		// 核心研究组常驻保留，但记为可裁；其余分组未命中即剔除
		if !isLegacyCoreGroup(group) {
			stats.GroupFiltered++
			continue
		}
		droppable = append(droppable, len(kept))
		kept = append(kept, t)
	}
	stats.ToolsAfter = len(kept)

	// 第二步：token 预算（仅超限时裁剪）。
	budget := ToolTokenBudget(contextWindow, outputMaxTokens)
	if budget <= 0 {
		return kept, stats
	}
	stats.Budget = budget
	tokensOf := make([]int, len(kept))
	tokens := 0
	for i := range kept {
		tokensOf[i] = EstimateToolsTokens([]toolkit.Tool{kept[i]})
		tokens += tokensOf[i]
	}
	stats.TokensBefore = tokens
	stats.TokensAfter = tokens
	if tokens <= budget || len(droppable) == 0 {
		return kept, stats
	}
	// schema 从大到小裁：每裁一个腾出的预算最多，裁掉的参数信息反而最少。
	sort.SliceStable(droppable, func(i, j int) bool {
		return tokensOf[droppable[i]] > tokensOf[droppable[j]]
	})
	drop := make(map[int]bool)
	for _, idx := range droppable {
		if tokens <= budget {
			break
		}
		drop[idx] = true
		tokens -= tokensOf[idx]
		stats.BudgetDropped++
	}
	if stats.BudgetDropped == 0 {
		return kept, stats
	}
	fitted := make([]toolkit.Tool, 0, len(kept)-len(drop))
	for i, t := range kept {
		if !drop[i] {
			fitted = append(fitted, t)
		}
	}
	kept = fitted
	stats.TokensAfter = tokens
	stats.ToolsAfter = len(kept)
	return kept, stats
}

func isLegacyCoreGroup(group dataToolGroup) bool {
	for _, g := range legacyCoreToolGroups {
		if g == group {
			return true
		}
	}
	return false
}

// matchLegacyToolGroups 找出问题与系统提示词命中了哪些工具分组关键词（含恒视为命中的基础组），
// 并找出提示词里点了名的工具。
//
// 核心研究组不在这里标为命中：它们在分组筛选阶段常驻保留，但仍属预算紧张时可裁的部分。
func matchLegacyToolGroups(question, promptText string) (kwMatched map[dataToolGroup]bool, namedInPrompt map[string]bool) {
	lowerText := strings.ToLower(strings.TrimSpace(question) + "\n" + promptText)
	kwMatched = map[dataToolGroup]bool{dataToolGroupBase: true}
	for _, gk := range dataToolGroupKeywordsList {
		for _, kw := range gk.keywords {
			if strings.Contains(lowerText, strings.ToLower(kw)) {
				kwMatched[gk.group] = true
				break
			}
		}
	}

	// 提示词里出现工具全名＝明确指定该工具，无条件保留
	namedInPrompt = make(map[string]bool)
	lowerPrompt := strings.ToLower(promptText)
	if lowerPrompt == "" {
		return kwMatched, namedInPrompt
	}
	for name := range dataToolGroupMap {
		if strings.Contains(lowerPrompt, strings.ToLower(name)) {
			namedInPrompt[name] = true
		}
	}
	return kwMatched, namedInPrompt
}
