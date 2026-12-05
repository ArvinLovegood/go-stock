package agent

// tool_budget.go — 工具 schema 的 token 预算裁剪（React / PlanExecute 链路）。
//
// 背景：这两条链路每轮都把全部工具 schema 注入提示词。配置了多台 MCP 服务器后，
// 「服务器被点名即整台注入」会让单轮工具 schema 达到数万 token，小上下文模型
// （如本地 Ollama 32k/64k）光工具就超出上下文，请求直接 400。
//
// 做法：在「按问题分组筛选」之后，按工具与问题的相关程度分级，从最低一级开始裁剪，
// 直到工具 schema 落入 token 预算（见 getToolsTokenBudget）。必保工具任何情况下都不裁。
//
// DeepAgents 不走这里：其 MCP 工具由 ToolSearch 延迟加载，提示词里只有工具名清单。

import (
	"sort"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"go-stock/backend/agent/tools"
	"go-stock/backend/logger"
)

// toolBudgetTier 工具在预算裁剪中的层级：数值越小越先被裁。
type toolBudgetTier uint8

const (
	// tierMCPServerNamed 仅因所属服务器被点名（问题/系统提示词出现服务器名）而整台注入、
	// 工具自身与问题没有内容命中的 MCP 工具。
	tierMCPServerNamed toolBudgetTier = iota
	// tierStaticUnmatched 所在分组未被问题关键词命中的内置工具（coreResearchGroups 的「能力上限」部分）。
	tierStaticUnmatched
	// tierMCPSkillDeclared 因本轮技能声明依赖该服务器而整台注入、工具自身与问题没有内容命中的 MCP 工具。
	// 排在内置工具之后：技能声明是用户在技能配置里点名依赖，强于常驻兜底。
	tierMCPSkillDeclared
	// tierPinned 必保，任何情况下不裁：基础组/常驻白名单/关键词命中分组的内置工具，
	// 以及工具名或描述命中问题（或提示词里写了工具全名）的 MCP 工具。
	tierPinned
	tierCount
)

func (t toolBudgetTier) String() string {
	switch t {
	case tierMCPServerNamed:
		return "MCP(服务器点名整台注入)"
	case tierStaticUnmatched:
		return "内置(分组未命中)"
	case tierMCPSkillDeclared:
		return "MCP(技能声明整台注入)"
	case tierPinned:
		return "必保"
	}
	return "unknown"
}

// toolBudgetStats fitToolsToTokenBudget 的裁剪统计，供日志与测试断言。
type toolBudgetStats struct {
	ToolsBefore  int
	ToolsAfter   int
	TokensBefore int
	TokensAfter  int
	// Dropped 各层级被裁掉的工具数（只包含实际发生裁剪的层级）。
	Dropped map[toolBudgetTier]int
}

func (s toolBudgetStats) droppedTotal() int {
	n := 0
	for _, c := range s.Dropped {
		n += c
	}
	return n
}

func (s toolBudgetStats) droppedSummary() string {
	parts := make([]string, 0, len(s.Dropped))
	for tier := toolBudgetTier(0); tier < tierCount; tier++ {
		if c := s.Dropped[tier]; c > 0 {
			parts = append(parts, tier.String()+"="+strconv.Itoa(c))
		}
	}
	if len(parts) == 0 {
		return "无"
	}
	return strings.Join(parts, ", ")
}

// toolBudgetClassifier 为单个工具定层级与同层级内的相关度（越大越晚被裁）。
// dynamic 为 true 表示外部 MCP 工具（经 MarkMCPTools 标记）。
type toolBudgetClassifier func(info *schema.ToolInfo, dynamic bool) (tier toolBudgetTier, relevance int)

type toolBudgetCandidate struct {
	t      tool.BaseTool
	tokens int
	tier   toolBudgetTier
	relev  int
}

// fitToolsToTokenBudget 把工具清单裁剪到 token 预算以内，返回保留下来的工具（保持原顺序）。
//
// 总量未超预算时原样返回；超限时从最低层级开始，逐层裁到落入预算为止：
// 同层级内先裁相关度低的，相关度相同先裁 schema 大的（腾出的预算更多）。
// tierPinned 不参与裁剪——必保工具本身就超预算时保持原样返回，由调用方记日志。
// budget <= 0 表示不做预算裁剪。
func fitToolsToTokenBudget(ts []tool.BaseTool, budget int, classify toolBudgetClassifier) ([]tool.BaseTool, toolBudgetStats) {
	var stats toolBudgetStats
	if budget <= 0 || len(ts) == 0 {
		return ts, stats
	}

	cands := make([]toolBudgetCandidate, 0, len(ts))
	for _, t := range ts {
		// Info 解析失败的工具无法分级与计量，默认按必保处理（宁多留，不误裁）
		c := toolBudgetCandidate{t: t, tier: tierPinned}
		if t != nil {
			// 只解析一次 Info：既算 token，也用于分级
			if info, err := t.Info(nil); err == nil && info != nil {
				c.tokens = toolInfoTokens(info)
				if classify != nil {
					c.tier, c.relev = classify(info, tools.IsDynamicTool(t))
				}
			}
		}
		cands = append(cands, c)
		stats.TokensBefore += c.tokens
	}
	stats.ToolsBefore = len(ts)
	if stats.TokensBefore <= budget {
		stats.TokensAfter = stats.TokensBefore
		return ts, stats
	}

	dropped := make([]bool, len(cands))
	stats.Dropped = make(map[toolBudgetTier]int)
	remaining := stats.TokensBefore
	for tier := toolBudgetTier(0); tier < tierPinned && remaining > budget; tier++ {
		idx := make([]int, 0, len(cands))
		for i := range cands {
			if cands[i].tier == tier {
				idx = append(idx, i)
			}
		}
		sort.SliceStable(idx, func(a, b int) bool {
			ca, cb := cands[idx[a]], cands[idx[b]]
			if ca.relev != cb.relev {
				return ca.relev < cb.relev
			}
			return ca.tokens > cb.tokens
		})
		for _, i := range idx {
			if remaining <= budget {
				break
			}
			dropped[i] = true
			remaining -= cands[i].tokens
			stats.Dropped[tier]++
		}
	}

	kept := make([]tool.BaseTool, 0, len(ts))
	for i, c := range cands {
		if !dropped[i] {
			kept = append(kept, c.t)
		}
	}
	stats.TokensAfter = remaining
	stats.ToolsAfter = len(kept)
	return kept, stats
}

// trimToolsToBudget 对分组筛选后的工具清单做预算裁剪；未超预算时原样返回。
//
// all 传入裁剪前的完整清单（含 MCP 工具），用于判定哪些内置工具属于必保。
func trimToolsToBudget(all []tool.BaseTool, question, promptHint string, sel *mcpSelection, toolBudget int) []tool.BaseTool {
	if toolBudget <= 0 || len(all) == 0 {
		return all
	}
	kept, stats := fitToolsToTokenBudget(all, toolBudget, toolBudgetClassifierFor(all, question, promptHint, sel))
	if stats.droppedTotal() == 0 {
		if stats.TokensBefore > toolBudget {
			logger.SugaredLogger.Warnf("tool budget: 必保工具已超出预算，无法继续裁剪: budget=%d tokens=%d tools=%d",
				toolBudget, stats.TokensBefore, len(all))
		}
		return all
	}
	logger.SugaredLogger.Infof("tool budget: budget=%d, tokens %d -> %d, tools %d -> %d, 已裁剪: %s",
		toolBudget, stats.TokensBefore, stats.TokensAfter, stats.ToolsBefore, stats.ToolsAfter, stats.droppedSummary())
	return kept
}

// toolBudgetClassifierFor 构造预算裁剪用的工具分级器。
//
// pinnedStatic（基础组/常驻白名单/关键词命中分组的内置工具）用与分组筛选同一套规则判定：
// 对完整清单再跑一次 FilterToolsByGroups，但只喂「问题显式命中的分组」（MatchedToolGroups，
// 不含 coreResearchGroups 的常驻兜底）——留下的内置工具即必保，其余即 tierStaticUnmatched。
func toolBudgetClassifierFor(all []tool.BaseTool, question, promptHint string, sel *mcpSelection) toolBudgetClassifier {
	lowerQ := strings.ToLower(strings.TrimSpace(question))
	lowerHint := strings.ToLower(promptHint)

	// 服务器亲和度：同服务器工具常需配合使用，被内容命中过的服务器，其余工具更可能被用到，
	// 在同层级内更晚被裁。
	serverAffinity := make(map[uint]int)
	if sel != nil {
		for name := range sel.contentMatched {
			serverAffinity[sel.serverOf[name]]++
		}
	}

	var pinnedStatic map[string]bool
	resolvePinned := func() {
		pinnedStatic = make(map[string]bool)
		matched := tools.MatchedToolGroups(question)
		for _, t := range tools.FilterToolsByGroups(all, matched) {
			if tools.IsDynamicTool(t) {
				continue
			}
			if info, err := t.Info(nil); err == nil && info != nil {
				pinnedStatic[info.Name] = true
			}
		}
	}

	return func(info *schema.ToolInfo, dynamic bool) (toolBudgetTier, int) {
		if dynamic {
			affinity := 0
			desc := info.Desc
			if sel != nil {
				affinity = serverAffinity[sel.serverOf[info.Name]]
				if strings.TrimSpace(desc) == "" {
					desc = sel.serverDesc[sel.serverOf[info.Name]]
				}
			}
			if (sel != nil && sel.contentMatched[info.Name]) ||
				mcpToolMatchesQuestion(lowerQ, info.Name, desc) ||
				mcpToolNamedInText(lowerHint, info.Name) {
				return tierPinned, 0
			}
			if sel != nil && sel.skillWholesale[info.Name] {
				return tierMCPSkillDeclared, affinity
			}
			return tierMCPServerNamed, affinity
		}
		if pinnedStatic == nil {
			resolvePinned()
		}
		if pinnedStatic[info.Name] {
			return tierPinned, 0
		}
		return tierStaticUnmatched, 0
	}
}
