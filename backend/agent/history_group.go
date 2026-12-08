package agent

import (
	"github.com/cloudwego/eino/schema"
)

// toolGroup 是裁剪时不可再分的最小单位：一次工具调用、它的响应，外加紧随其后的结论。
//
// 组内消息要么全留、要么全丢。拆开就会产生孤立的 tool 消息（缺前置 tool_calls，
// OpenAI 兼容接口直接 400）或缺失响应的 tool_calls；也会让「调用 → 结果 → 结论」
// 三段被裁到只剩其中一段，模型看到的是断掉的因果链。
type toolGroup struct {
	messages []*schema.Message
	tokens   int
}

// buildMessageGroups 把消息切成裁剪单位，规则见 toolGroup。
func buildMessageGroups(messages []*schema.Message) []toolGroup {
	groups := make([]toolGroup, 0, len(messages))
	for i := 0; i < len(messages); i++ {
		msg := messages[i]
		if msg == nil {
			continue
		}
		if msg.Role != schema.Assistant || len(msg.ToolCalls) == 0 {
			groups = append(groups, toolGroup{
				messages: []*schema.Message{msg},
				tokens:   estimateTokens(msg.Content) + 4,
			})
			continue
		}
		g := toolGroup{tokens: estimateTokens(msg.Content) + 4}
		for _, tc := range msg.ToolCalls {
			g.tokens += estimateTokens(tc.Function.Name) + estimateTokens(tc.Function.Arguments)
		}
		g.messages = append(g.messages, msg)

		j := i + 1
		for j < len(messages) && isToolResponseTo(messages[j], msg.ToolCalls) {
			g.messages = append(g.messages, messages[j])
			g.tokens += estimateTokens(messages[j].Content) + 4
			j++
		}
		if j < len(messages) && isTrailingConclusion(messages[j]) {
			g.messages = append(g.messages, messages[j])
			g.tokens += estimateTokens(messages[j].Content) + 4
			j++
		}
		groups = append(groups, g)
		i = j - 1
	}
	return groups
}

// isToolResponseTo 判断 msg 是否为 calls 中某个工具调用的响应。
func isToolResponseTo(msg *schema.Message, calls []schema.ToolCall) bool {
	if msg == nil || msg.Role != schema.Tool {
		return false
	}
	for _, tc := range calls {
		if msg.ToolCallID == tc.ID {
			return true
		}
	}
	return false
}

// isTrailingConclusion 判断是否为工具轮次后的纯文本结论（assistant、无 tool_calls、有内容）。
func isTrailingConclusion(msg *schema.Message) bool {
	return msg != nil && msg.Role == schema.Assistant && msg.Content != "" && len(msg.ToolCalls) == 0
}

// keepNewestGroups 从最新一组往前收，保留一段连续且放得下的后缀。
//
// 从最新端往回收：越近的上下文越相关，要丢就丢最早的。
// 连续保留而不是逐组挑拣：中间挖洞会让模型看到断裂的因果链，比少留几轮更糟。
func keepNewestGroups(groups []toolGroup, budget int) []toolGroup {
	kept := make([]toolGroup, 0, len(groups))
	used := 0
	for i := len(groups) - 1; i >= 0; i-- {
		if used+groups[i].tokens > budget {
			break
		}
		used += groups[i].tokens
		kept = append(kept, groups[i])
	}
	// 收集时是倒序，翻回时间顺序。
	for l, r := 0, len(kept)-1; l < r; l, r = l+1, r-1 {
		kept[l], kept[r] = kept[r], kept[l]
	}
	return kept
}

// flattenGroups 把组按时间顺序摊平成消息序列。
func flattenGroups(groups []toolGroup) []*schema.Message {
	n := 0
	for _, g := range groups {
		n += len(g.messages)
	}
	out := make([]*schema.Message, 0, n)
	for _, g := range groups {
		out = append(out, g.messages...)
	}
	return out
}
