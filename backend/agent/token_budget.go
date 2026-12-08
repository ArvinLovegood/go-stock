package agent

import (
	"go-stock/backend/data"
	toolsapi "go-stock/backend/data/tools"
)

// defaultContextWindow 兜底上下文窗口，用于配置和内置表均未提供时的安全默认。
const defaultContextWindow = 64000

// resolveContextWindow 解析模型上下文窗口（输入+输出总容量），向后兼容旧配置。
//
// 优先级：
//  1. aiConfig.ContextWindow（由 FetchAiModelInfo 从模型 API 获取，或用户手动填写）
//  2. 内置模型表（GetBuiltinModelContextWindow）
//  3. aiConfig.MaxTokens（旧配置兜底：旧版本 MaxTokens 混装了上下文窗口值）
//  4. defaultContextWindow（64000，安全默认）
func resolveContextWindow(aiConfig data.AIConfig) int {
	if aiConfig.ContextWindow > 0 {
		return aiConfig.ContextWindow
	}
	if cw := GetBuiltinModelContextWindow(aiConfig.ModelName); cw > 0 {
		return cw
	}
	if aiConfig.MaxTokens > 0 {
		// 旧配置向后兼容：MaxTokens 可能来自旧的 FetchAiModelInfo（优先取
		// max_context_length）或内置表，作为上下文窗口兜底。
		return aiConfig.MaxTokens
	}
	return defaultContextWindow
}

// resolveOutputMaxTokens 解析模型输出上限（max_tokens API 参数），确保不超过上下文窗口。
//
// 优先级：
//  1. aiConfig.MaxTokens（若 > 0 且 < contextWindow，视为输出上限）
//  2. 内置模型表（GetBuiltinModelMaxOutput）
//  3. min(8000, contextWindow/2)（安全默认，留至少一半给输入）
func resolveOutputMaxTokens(aiConfig data.AIConfig, contextWindow int) int {
	if aiConfig.MaxTokens > 0 && aiConfig.MaxTokens < contextWindow {
		return aiConfig.MaxTokens
	}
	if mo := GetBuiltinModelMaxOutput(aiConfig.ModelName); mo > 0 && mo < contextWindow {
		return mo
	}
	defaultOut := 8000
	if half := contextWindow / 2; half < defaultOut {
		return half
	}
	return defaultOut
}

// getMaxInputTokens 计算对话历史可用的输入 token 预算（React 模式 MessageRewriter）。
//
// contextWindow 为模型上下文窗口，outputMaxTokens 为输出上限。
// API 强制约束 input + max_tokens ≤ context_window，故先扣减输出预留，
// 再乘以安全系数并扣除工具/技能/ReAct 循环的固定预留。
func getMaxInputTokens(contextWindow, outputMaxTokens int) int {
	if contextWindow <= 0 {
		contextWindow = defaultContextWindow
	}
	availableInput := contextWindow - outputMaxTokens
	if availableInput < 4000 {
		availableInput = 4000
	}
	result := int(float64(availableInput)*safetyMargin) -
		(toolsTokenReserve + skillPromptReserve + reactLoopReserve)
	if result < 4000 {
		result = 4000
	}
	return result
}

// getToolsTokenBudget 计算单轮请求中工具 schema 可占用的 token 上限（估算口径）。
//
// React/PlanExecute 每轮把全部工具 schema 注入提示词，预算 = 上下文窗口扣减输出预留
// （API 约束 input + max_tokens ≤ 上下文）、系统提示与对话内容预留后，再乘安全系数；
// 公式与预留值见 toolsapi.ToolTokenBudget（与老链路共用，避免两处口径漂移）。
func getToolsTokenBudget(aiConfig data.AIConfig) int {
	contextWindow := resolveContextWindow(aiConfig)
	if contextWindow <= 0 {
		contextWindow = defaultContextWindow
	}
	outputMaxTokens := resolveOutputMaxTokens(aiConfig, contextWindow)
	return toolsapi.ToolTokenBudget(contextWindow, outputMaxTokens)
}

// getChatHistoryBudget 计算对话历史可用的输入 token 预算。
// 相比 getMaxInputTokens（固定预留 toolsTokenReserve），这里显式按工具 schema 的
// 真实占用扣除，避免 DeepAgents 大量工具时预留不足导致上下文超限。
// maxInputTokens 为 getMaxInputTokens 的结果，其中已含 toolsTokenReserve，
// 因此这里加回该预留、改为扣减 estimateToolsTokens 的真实估算值。
func getChatHistoryBudget(maxInputTokens, sysPromptTokens, questionTokens, toolTokens int) int {
	budget := maxInputTokens + toolsTokenReserve - sysPromptTokens - questionTokens - toolTokens
	if budget < 0 {
		budget = 0
	}
	return budget
}
