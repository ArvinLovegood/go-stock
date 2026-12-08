package agent

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cloudwego/eino/schema"
)

// buildToolLoopHistory 构造 1 条 user + turns 组 assistant(tool_calls) → tool 的历史。
// 长度为 1+2*turns，任意下标切都可能落在 assistant 与 tool 之间，
// 正是裁剪最容易切碎配对结构的形态。
func buildToolLoopHistory(turns int) []*schema.Message {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "第一轮：帮我看看这只票的日线"},
	}
	for i := 0; i < turns; i++ {
		id := fmt.Sprintf("call_%d", i)
		msgs = append(msgs,
			&schema.Message{
				Role:    schema.Assistant,
				Content: fmt.Sprintf("第%d步，先取K线", i),
				ToolCalls: []schema.ToolCall{{
					ID:       id,
					Type:     "function",
					Function: schema.FunctionCall{Name: "GetStockKLine", Arguments: `{"code":"600000"}`},
				}},
			},
			&schema.Message{Role: schema.Tool, ToolCallID: id, Content: "日期,开盘,收盘\n2026-12-01,10.1,10.5"},
		)
	}
	return msgs
}

// checkHistoryLegal 断言消息序列满足模型 API 的结构约束：
//   - 首条不能是 tool（缺前置 tool_calls 会被拒绝）
//   - 每条 tool 必须有前置的 assistant tool_calls
//   - 每个 tool_call 必须有对应的 tool 响应
//
// 这三条任一不满足，OpenAI 兼容接口会返回 400，整轮对话直接失败。
func checkHistoryLegal(t *testing.T, label string, msgs []*schema.Message) {
	t.Helper()
	if len(msgs) == 0 {
		return
	}
	if msgs[0].Role == schema.Tool {
		t.Fatalf("%s: 首条是 tool 消息（API 会 400），实际序列首条=%+v", label, msgs[0])
	}
	produced := map[string]bool{}
	answered := map[string]bool{}
	for i, m := range msgs {
		switch m.Role {
		case schema.Assistant:
			for _, tc := range m.ToolCalls {
				produced[tc.ID] = true
			}
		case schema.Tool:
			if !produced[m.ToolCallID] {
				t.Fatalf("%s: 第 %d 条 tool(id=%s) 没有前置 assistant tool_calls", label, i, m.ToolCallID)
			}
			answered[m.ToolCallID] = true
		}
	}
	for id := range produced {
		if !answered[id] {
			t.Fatalf("%s: tool_call %s 缺少对应的 tool 响应", label, id)
		}
	}
}

func roleSummary(msgs []*schema.Message) string {
	if len(msgs) == 0 {
		return "(空)"
	}
	return string(msgs[0].Role)
}

// TestTrimHistoryNeverStartsWithTool 是本次修复的核心回归。
// 修复前：13 条历史在 budget=1/5/60 三档都返回以 tool 开头的序列。
func TestTrimHistoryNeverStartsWithTool(t *testing.T) {
	for _, turns := range []int{1, 3, 6, 10} {
		for _, budget := range []int{1, 5, 20, 40, 60, 120, 400} {
			out := trimHistoryMessages(buildToolLoopHistory(turns), budget)
			label := fmt.Sprintf("turns=%d budget=%d", turns, budget)
			checkHistoryLegal(t, label, out)
		}
	}
}

// TestTrimHistoryCutsAtGroupBoundary 验证裁剪落点始终落在组边界上。
// 13 条历史在 index 6 处正好是 tool，逐条切会切出孤立 tool；按组切只能落在组首。
func TestTrimHistoryCutsAtGroupBoundary(t *testing.T) {
	msgs := buildToolLoopHistory(6)
	if len(msgs) != 13 {
		t.Fatalf("构造异常：期望 13 条，实际 %d", len(msgs))
	}
	if msgs[6].Role != schema.Tool {
		t.Fatalf("构造异常：index 6 应为 tool，实际 %s", msgs[6].Role)
	}

	out := trimHistoryMessages(msgs, 40)
	checkHistoryLegal(t, "落点落在 tool", out)
	if len(out) == 0 {
		t.Fatal("budget=40 不应裁到空")
	}
	// 保留的最新后缀应从 assistant(tool_calls) 起，保证 tool 有前置调用。
	if out[0].Role != schema.Assistant || len(out[0].ToolCalls) == 0 {
		t.Fatalf("期望从带 tool_calls 的 assistant 开始，实际 %s", roleSummary(out))
	}
}

// TestTrimHistoryPrefersUserBoundary 验证存在多轮 user 时，起点优先对齐到 user，
// 这样保留的是完整轮次，而不是从某个 assistant 的半轮开始。
func TestTrimHistoryPrefersUserBoundary(t *testing.T) {
	var msgs []*schema.Message
	for turn := 0; turn < 4; turn++ {
		id := fmt.Sprintf("c%d", turn)
		msgs = append(msgs,
			&schema.Message{Role: schema.User, Content: fmt.Sprintf("第%d个问题，内容稍长一些以便累计 token 开销", turn)},
			&schema.Message{
				Role:      schema.Assistant,
				Content:   "",
				ToolCalls: []schema.ToolCall{{ID: id, Type: "function", Function: schema.FunctionCall{Name: "GetStockInfo"}}},
			},
			&schema.Message{Role: schema.Tool, ToolCallID: id, Content: "工具结果"},
		)
	}
	if len(msgs) != 12 || msgs[6].Role != schema.User {
		t.Fatalf("构造异常：len=%d, index6=%s", len(msgs), msgs[6].Role)
	}

	out := trimHistoryMessages(msgs, 80)
	checkHistoryLegal(t, "多轮 user", out)
	if len(out) == 0 {
		t.Fatal("budget=80 不应裁到空")
	}
	if out[0].Role != schema.User {
		t.Fatalf("期望起点对齐到 user，实际 %s", roleSummary(out))
	}
	if !strings.Contains(out[0].Content, "第2个问题") {
		t.Fatalf("期望保留第 2 轮起的历史，实际首条=%q", out[0].Content)
	}
}

// TestTrimHistoryFallbackPicksStandaloneMessage 验证极小预算兜底只挑「可独立成立」的消息：
// tool 缺前置调用、带 tool_calls 的 assistant 缺后续 tool，两者都不能单独出现。
func TestTrimHistoryFallbackPicksStandaloneMessage(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "问题"},
		{Role: schema.Assistant, ToolCalls: []schema.ToolCall{{ID: "c1", Type: "function", Function: schema.FunctionCall{Name: "X"}}}},
		{Role: schema.Tool, ToolCallID: "c1", Content: "结果"},
	}

	for _, budget := range []int{1, 2, 3, 5} {
		out := trimHistoryMessages(msgs, budget)
		checkHistoryLegal(t, fmt.Sprintf("budget=%d", budget), out)
		if len(out) != 1 {
			t.Fatalf("budget=%d 期望兜底保留 1 条，实际 %d 条", budget, len(out))
		}
		if out[0].Role != schema.User {
			t.Fatalf("budget=%d 期望兜底选中 user，实际 %s", budget, out[0].Role)
		}
	}
}

// TestTrimHistoryAllToolReturnsEmpty 验证整段历史都是 tool 时返回空历史，
// 而不是构造一段必然被 API 拒绝的序列。
func TestTrimHistoryAllToolReturnsEmpty(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.Tool, ToolCallID: "c1", Content: "孤立结果一"},
		{Role: schema.Tool, ToolCallID: "c2", Content: "孤立结果二"},
	}
	out := trimHistoryMessages(msgs, 1)
	checkHistoryLegal(t, "全 tool", out)
	if len(out) != 0 {
		t.Fatalf("期望返回空历史，实际 %d 条，首条=%s", len(out), roleSummary(out))
	}
}

// TestTrimHistoryNoOpWhenWithinBudget 验证未超预算时原样返回同一底层数组。
func TestTrimHistoryNoOpWhenWithinBudget(t *testing.T) {
	msgs := buildToolLoopHistory(1)
	out := trimHistoryMessages(msgs, 100000)
	if len(out) != len(msgs) {
		t.Fatalf("未超预算不应裁剪：期望 %d 条，实际 %d", len(msgs), len(out))
	}
	if &out[0] != &msgs[0] {
		t.Fatal("未超预算时应返回原切片")
	}
}

// TestTrimHistoryKeepsRecentMessages 验证裁剪丢的是早期内容，最近的保留下来。
func TestTrimHistoryKeepsRecentMessages(t *testing.T) {
	msgs := buildToolLoopHistory(6)
	out := trimHistoryMessages(msgs, 40)
	checkHistoryLegal(t, "budget=40", out)
	if len(out) == 0 {
		t.Fatal("budget=40 不应裁到空")
	}
	if out[len(out)-1].Content != msgs[len(msgs)-1].Content {
		t.Fatal("应保留最后一条消息")
	}
}

// TestSafeTruncateTailUTF8 验证按字节预算保尾时不会切断多字节字符。
// 修复前 trimHistoryMessages 兜底用 content[len-maxChars:] 直接按字节切，
// 中文（3 字节/字）在多数偏移下会产生 U+FFFD 乱码。
func TestSafeTruncateTailUTF8(t *testing.T) {
	s := "沪电股份今日涨停，主力资金净流入1.2亿元"
	for maxBytes := 1; maxBytes <= 40; maxBytes++ {
		got := safeTruncateTail(s, maxBytes)
		if !utf8.ValidString(got) {
			t.Fatalf("maxBytes=%d 产生非法 UTF-8: %q", maxBytes, got)
		}
		if !strings.HasSuffix(s, got) {
			t.Fatalf("maxBytes=%d 结果不是原串后缀: %q", maxBytes, got)
		}
		if len(got) > maxBytes {
			t.Fatalf("maxBytes=%d 结果 %d 字节超限", maxBytes, len(got))
		}
	}
	if got := safeTruncateTail(s, 0); got != "" {
		t.Fatalf("maxBytes=0 应返回空串，实际 %q", got)
	}
	if got := safeTruncateTail(s, 1000); got != s {
		t.Fatal("maxBytes 超过长度时应原样返回")
	}
}

// TestTrimHistoryTruncatedBodyStaysValidUTF8 验证兜底截断后的内容仍是合法 UTF-8。
func TestTrimHistoryTruncatedBodyStaysValidUTF8(t *testing.T) {
	long := strings.Repeat("沪电股份主力资金持续净流入，", 200)
	msgs := []*schema.Message{{Role: schema.User, Content: long}}

	out := trimHistoryMessages(msgs, 1)
	checkHistoryLegal(t, "长中文兜底", out)
	if len(out) != 1 {
		t.Fatalf("期望保留 1 条，实际 %d", len(out))
	}
	if !utf8.ValidString(out[0].Content) {
		t.Fatalf("截断后不是合法 UTF-8: %q", out[0].Content)
	}
	if !strings.HasSuffix(out[0].Content, "...(更早的内容已省略)") {
		t.Fatalf("截断应带省略标记，实际结尾=%q", out[0].Content[max(0, len(out[0].Content)-40):])
	}
}
