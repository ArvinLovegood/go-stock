package agent

import (
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

// fitOptions 控制 fitMessages 的保留策略。
type fitOptions struct {
	// pinPrompt 把「系统提示 + 首个用户提问」钉在结果最前面，只裁其后不断累积的工具轮次。
	//
	// ReAct 循环内必须开启：工具链一路压缩到超预算时，一旦把用户原始诉求裁掉，
	// 模型就失去了目标（更糟的是丢系统提示会连带丢掉角色设定与工具使用规则）。
	// 入口级历史不开启：那里的第一个 user 是最早的一轮对话，本就该先被裁掉。
	pinPrompt bool
}

// fitMessages 是上下文裁剪的唯一实现：把消息列表压进 maxTokens 预算，返回结构合法的序列。
//
// 入口级（组装请求前裁 DB 历史）与循环级（ReAct 每步 MessageRewriter）都走这里，
// 两者只差 fitOptions.pinPrompt —— 一套代码、一条策略，不再有两份各自演化的裁剪逻辑。
//
// 四级策略，代价从低到高，够用即停：
//  0. 预算内：原样返回（同一底层数组，零拷贝）
//  1. 压正文：渐进压缩工具结果，保留结构只换文字，代价最低
//  2. 丢整组：从最旧端丢弃，保留一段连续的最新后缀，不在中间挖洞
//  3. 兜底：一条组都放不下时，只留一条可独立成立的消息，必要时截断其正文
//
// 组是裁剪的最小单位（见 buildMessageGroups），所以输出天然不会出现孤立的 tool 消息
// 或缺响应的 tool_calls；最后再过一遍 validateAndFixMessages 兜住输入本身就不合法的情况。
func fitMessages(messages []*schema.Message, maxTokens int, opt fitOptions) []*schema.Message {
	if len(messages) == 0 || maxTokens <= 0 {
		return messages
	}
	if estimateMessagesTokens(messages) <= maxTokens {
		return messages
	}

	head, body := splitPinnedPrefix(messages, opt.pinPrompt)
	budget := maxTokens - estimateMessagesTokens(head)
	if budget <= 0 {
		// 提示本身已吃满预算：没有空间留给工具轮次，只能保提示。
		return validateAndFixMessages(head)
	}

	groups := keepNewestGroups(compressGroups(buildMessageGroups(body), budget), budget)
	kept := alignToUserStart(flattenGroups(groups))
	if len(kept) == 0 {
		kept = lastStandaloneMessage(body, budget)
	}

	result := make([]*schema.Message, 0, len(head)+len(kept))
	result = append(result, head...)
	result = append(result, kept...)
	return validateAndFixMessages(result)
}

// trimHistoryMessages 入口级裁剪：组装请求前把 DB 历史裁进 historyBudget。
//
// 历史里没有 system（system 与当前问题由调用方另行拼装），也不钉首个 user
// ——那是最早的一轮对话，正是该被裁掉的部分。
func trimHistoryMessages(historyMessages []*schema.Message, maxTokens int) []*schema.Message {
	return fitMessages(historyMessages, maxTokens, fitOptions{})
}

// compressMessages 循环级裁剪：ReAct 每步拿到的完整消息列表（system + user + 工具轮次）。
// 钉住「system + 首个 user」，只裁其后不断累积的工具轮次。
func compressMessages(messages []*schema.Message, maxTokens int) []*schema.Message {
	return fitMessages(messages, maxTokens, fitOptions{pinPrompt: true})
}

// splitPinnedPrefix 拆出必须原样保留的前缀与可裁剪的剩余部分。
//
// 前缀 = 开头的连续 system 消息；pinPrompt 为真时再加上紧随其后的首个 user 消息
// （ReAct 循环里的用户原始诉求）。两者共享原底层数组，不复制消息。
func splitPinnedPrefix(messages []*schema.Message, pinPrompt bool) (head, body []*schema.Message) {
	i := 0
	for i < len(messages) && messages[i] != nil && messages[i].Role == schema.System {
		i++
	}
	if pinPrompt {
		for j := i; j < len(messages); j++ {
			if messages[j] != nil && messages[j].Role == schema.User {
				i = j + 1
				break
			}
		}
	}
	return messages[:i], messages[i:]
}

// alignToUserStart 把起点后移到最近的 user 消息。
//
// 多数 OpenAI 兼容端点容忍 assistant 打头，但不少网关只认「user 起头」；
// 后移的代价只是少留半轮，换来的是整个请求不被拒。
// 裁剪后已无 user 时原样返回——此时序列必然从 assistant(tool_calls) 起，本身合法。
func alignToUserStart(messages []*schema.Message) []*schema.Message {
	for i, msg := range messages {
		if msg != nil && msg.Role == schema.User {
			return messages[i:]
		}
	}
	return messages
}

// lastStandaloneMessage 是最后一级兜底：一整组都放不下时，只留一条能独立成立的消息。
//
// tool 缺前置 tool_calls、带 tool_calls 的 assistant 缺后续响应，单独出现都会被 API 拒绝，
// 所以只能往前找 user 或纯文本 assistant；正文超过预算时按字节保尾截断。
func lastStandaloneMessage(messages []*schema.Message, budget int) []*schema.Message {
	for i := len(messages) - 1; i >= 0; i-- {
		msg := messages[i]
		if msg == nil {
			continue
		}
		if msg.Role != schema.User && !(msg.Role == schema.Assistant && len(msg.ToolCalls) == 0) {
			continue
		}
		if content := msg.Content; content != "" {
			if maxBytes := budget * 2; len(content) > maxBytes {
				cp := *msg
				cp.Content = safeTruncateTail(content, maxBytes) + "\n...(更早的内容已省略)"
				return []*schema.Message{&cp}
			}
		}
		return []*schema.Message{msg}
	}
	return nil
}

// safeTruncateTail 保留字符串尾部至多 maxBytes 字节，且不切断多字节字符。
//
// 与 compact 里的 safeTruncateString 互补：那个保前缀（工具输出「结论在后」，按分类保头）；
// 这个保后缀（对话历史越近越相关，裁剪只该丢早期内容）。
// 直接按字节下标切片会把中文切成半个字符（U+FFFD），模型侧看到的是乱码。
func safeTruncateTail(s string, maxBytes int) string {
	if maxBytes <= 0 || s == "" {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	start := len(s) - maxBytes
	for start < len(s) && !utf8.RuneStart(s[start]) {
		start++
	}
	return s[start:]
}
