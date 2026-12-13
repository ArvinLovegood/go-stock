package agent

import (
	"strings"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

// 工具调用信号时，视为正式回答刷到回答区并转直通。用于平衡流式体验与串扰：
// 工具前评论通常远短于该阈值，可被完整拦进思考区；代价是超长评论的前缀会先进入
// 回答区（工具调用信号之后到达的评论仍会进思考区）。
const optimisticFlushThreshold = 300

// reactTurnRouter 将 React 流式输出中的 Assistant Content 按「轮次」路由到
// 回答区（Content）或思考区（ReasoningContent），并剥离 <think> 内嵌思考。
//
// 背景：React 一次运行 = 多次 LLM 调用。工具轮的 Assistant Content 是「工具前评论」
// （如"我先行：..."），并非正式回答；此前所有轮次的 Content 都被直接发到回答区，
// 而前端收到首个 content 分片就会收起思考区，导致思考内容与正式输出视觉串扰。
//
// 路由依据（OpenAI 风格流中单轮内分片顺序固定：reasoning → content → tool_calls/finish）：
//   - 本轮出现 ToolCalls 或 Tool 结果消息 → 工具轮：缓冲 Content 刷为 ReasoningContent；
//   - finish_reason=stop/length 或流结束且未见工具信号 → 终轮：缓冲 Content 刷为
//     Content 并累积到 fullResponse（chat_memory/归档/事实核查等下游只拿正式回答）；
//   - 缓冲超过 optimisticFlushThreshold 且未见工具调用 → 乐观刷为回答并本轮直通，
//     保障长回答的流式体验。
//
// <think> 剥离：部分 OpenAI 兼容中转会把思考内容以 <think>...</think> 内嵌在 Content
// 返回（而非独立 reasoning_content 字段）。状态机跨分片剥离，内文一律作为
// ReasoningContent 即时发送；流结束时仍未闭合的按思考处理。
type reactTurnRouter struct {
	send     func(*schema.Message) // 输出回调（生产为 safeSend(ch, m)，测试收集到切片）
	fullResp *strings.Builder      // 正式回答累积（chat_memory 等下游使用）

	buf      strings.Builder // 当前轮未定性 Content 缓冲（已过 <think> 剥离）
	bufRunes int
	// inToolTurn：本轮已出现工具调用信号，后续 Content 直接进思考区
	inToolTurn bool
	// direct：本轮已乐观转直通，后续 Content 直接进回答区
	direct bool
	// sawToolMsg：上一段 Assistant Content 之后出现过 Tool 结果消息（用于识别新一轮开始）
	sawToolMsg bool
	// inThink：<think> 剥离状态机（思考块可能被切成多个分片）
	inThink bool
	// sentAnswer：已发送到回答区的分片数（统计用）
	sentAnswer int
}

func newReactTurnRouter(send func(*schema.Message), fullResp *strings.Builder) *reactTurnRouter {
	return &reactTurnRouter{send: send, fullResp: fullResp}
}

// emitThinking 将思考类文本（reasoning_content / <think> 内文 / 工具轮评论）即时发送到思考区。
func (r *reactTurnRouter) emitThinking(text string) {
	if text == "" {
		return
	}
	r.send(&schema.Message{Role: schema.Assistant, ReasoningContent: text})
}

// emitAnswer 将正式回答发送到回答区并累积到 fullResponse。
func (r *reactTurnRouter) emitAnswer(text string) {
	if text == "" {
		return
	}
	r.sentAnswer++
	r.fullResp.WriteString(text)
	r.send(&schema.Message{Role: schema.Assistant, Content: text})
}

// handleContentChunk 处理一条 Assistant 角色的 Content 分片：先剥离 <think>，再按轮次路由。
func (r *reactTurnRouter) handleContentChunk(text string) {
	thinking, outside := r.stripThink(text)
	r.emitThinking(thinking)
	r.routeOutsideThink(outside)
}

func (r *reactTurnRouter) routeOutsideThink(text string) {
	if text == "" {
		return
	}
	if r.sawToolMsg {
		// Tool 结果之后的新 Assistant Content：新一轮开始，重置轮次状态
		r.sawToolMsg = false
		r.inToolTurn = false
		r.direct = false
	}
	if r.inToolTurn {
		r.emitThinking(text)
		return
	}
	if r.direct {
		r.emitAnswer(text)
		return
	}
	r.buf.WriteString(text)
	r.bufRunes += utf8.RuneCountInString(text)
	if r.bufRunes >= optimisticFlushThreshold {
		r.flushAnswer()
	}
}

// onToolCalls 本轮出现工具调用：缓冲中的评论属于工具轮，刷到思考区。
func (r *reactTurnRouter) onToolCalls() {
	r.flushBufferAsThinking()
	r.inToolTurn = true
}

// onToolResult 出现 Tool 角色消息（工具结果）：同为工具轮边界信号。
func (r *reactTurnRouter) onToolResult() {
	r.flushBufferAsThinking()
	r.inToolTurn = true
	r.sawToolMsg = true
}

// onFinishReason 依据 finish_reason 给缓冲定性：stop/length 视为终轮回答，其余视为工具轮评论。
func (r *reactTurnRouter) onFinishReason(reason string) {
	switch reason {
	case "stop", "length":
		r.flushAnswer()
	default:
		r.flushBufferAsThinking()
	}
}

// flushEOF 流结束时刷出残留缓冲：未见工具信号时按终轮回答处理（部分中转不回传
// finish_reason），否则按工具轮评论处理。
func (r *reactTurnRouter) flushEOF() {
	if r.inToolTurn || r.sawToolMsg {
		r.flushBufferAsThinking()
		return
	}
	r.flushAnswer()
}

func (r *reactTurnRouter) flushAnswer() {
	if r.buf.Len() == 0 {
		return
	}
	text := r.buf.String()
	r.buf.Reset()
	r.bufRunes = 0
	r.direct = true
	r.emitAnswer(text)
}

func (r *reactTurnRouter) flushBufferAsThinking() {
	if r.buf.Len() == 0 {
		return
	}
	text := r.buf.String()
	r.buf.Reset()
	r.bufRunes = 0
	r.emitThinking(text)
}

// stripThink 剥离 <think>...</think> 内嵌思考，返回 (思考内文, 思考区外文本)。
// 状态跨分片保持（思考块开启/闭合标签可能分属不同分片）。
func (r *reactTurnRouter) stripThink(text string) (thinking, outside string) {
	var tBuf, oBuf strings.Builder
	for text != "" {
		if r.inThink {
			idx := strings.Index(text, "</think>")
			if idx < 0 {
				tBuf.WriteString(text)
				text = ""
			} else {
				tBuf.WriteString(text[:idx])
				text = text[idx+len("</think>"):]
				r.inThink = false
			}
		} else {
			idx := strings.Index(text, "<think>")
			if idx < 0 {
				oBuf.WriteString(text)
				text = ""
			} else {
				oBuf.WriteString(text[:idx])
				text = text[idx+len("<think>"):]
				r.inThink = true
			}
		}
	}
	return tBuf.String(), oBuf.String()
}
