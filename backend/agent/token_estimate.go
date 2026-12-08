package agent

import (
	"unicode"

	"github.com/bytedance/sonic"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

const (
	// chineseCharsPerToken 中文 token 估算系数。
	// 实测 GPT-4o (o200k_base) / Claude 3.x / DeepSeek / Qwen 对常见汉字约 1 字 = 1 token。
	// 取 1.3 而非 1.0 是为保留安全边际（避免低估导致上下文超限），
	// 相比原值 1.5 减少约 13% 的低估，提升 historyBudget 利用率。
	chineseCharsPerToken = 1.3
	englishCharsPerToken = 4.0
	// 以下预留用于 estimateMessagesTokens 之外的系统/工具/ReAct 开销，过大会过早压缩用户上下文。
	// PlanExecute 中「已完成步骤」另见 agent.go 的 compact.StepResult。
	toolsTokenReserve  = 8000
	skillPromptReserve = 4000
	reactLoopReserve   = 8000
	safetyMargin       = 0.85
)

func estimateTokens(text string) int {
	if text == "" {
		return 0
	}
	chineseCount := 0
	nonChineseCount := 0
	for _, r := range text {
		if unicode.Is(unicode.Han, r) {
			chineseCount++
		} else {
			nonChineseCount++
		}
	}
	tokens := float64(chineseCount)/chineseCharsPerToken + float64(nonChineseCount)/englishCharsPerToken
	return int(tokens) + 1
}

func estimateMessagesTokens(messages []*schema.Message) int {
	total := 0
	for _, msg := range messages {
		if msg == nil {
			continue
		}
		total += estimateTokens(msg.Content)
		for _, tc := range msg.ToolCalls {
			total += estimateTokens(tc.Function.Name)
			total += estimateTokens(tc.Function.Arguments)
		}
		total += 4
	}
	return total
}

// estimateToolsTokens 估算一批工具 schema 的输入 token 占用。
// 工具 schema 由 eino 注入到每次模型请求（DeepAgents 的主 Agent 与 general-purpose
// 子 Agent 都会携带整套工具），必须在上下文预算中扣除，否则系统会高估可用空间，
// 导致 DeepAgents/React 长工具链在真正溢出前得不到正确裁剪。
func estimateToolsTokens(ts []tool.BaseTool) int {
	total := 0
	for _, t := range ts {
		total += toolSchemaTokens(t)
	}
	return total
}

// toolSchemaTokens 估算单个工具 schema 的 token 占用；nil 或 Info 失败时返回 0。
func toolSchemaTokens(t tool.BaseTool) int {
	if t == nil {
		return 0
	}
	info, err := t.Info(nil)
	if err != nil || info == nil {
		return 0
	}
	return toolInfoTokens(info)
}

// toolInfoTokens 估算已解析工具 schema（*schema.ToolInfo）的 token 占用。
func toolInfoTokens(info *schema.ToolInfo) int {
	var n int
	if data, err := sonic.Marshal(info); err == nil {
		n = estimateTokens(string(data))
	} else {
		// Marshal 失败时的保守估算：工具名 + 描述 + 参数 schema 大致开销
		n = estimateTokens(info.Name) + estimateTokens(info.Desc) + 50
	}
	return n + 16 // 每个工具的 JSON 包装/分隔开销
}

// estimateToolInfosTokens 估算已解析的工具 schema（[]*schema.ToolInfo）的 token 占用。
// 用于 summarization 中间件的自定义 TokenCounter：比 eino 默认估算（增量消息按
// ~4 字符/token）对中文更准确，避免低估导致摘要触发过晚、上下文溢出。
func estimateToolInfosTokens(infos []*schema.ToolInfo) int {
	if len(infos) == 0 {
		return 0
	}
	total := 0
	for _, info := range infos {
		if info == nil {
			continue
		}
		if data, err := sonic.Marshal(info); err == nil {
			total += estimateTokens(string(data))
		} else {
			// Marshal 失败时的保守估算：工具名 + 描述 + 参数 schema 大致开销
			total += estimateTokens(info.Name) + estimateTokens(info.Desc) + 50
		}
		total += 16 // 每个工具的 JSON 包装/分隔开销
	}
	return total
}
