package agent

import (
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// buildToolOnlyHistory 构造没有 user 消息的纯工具轮次历史（assistant(tool_calls) → tool 重复），
// 用来单独考察「选组」这一步：fitMessages 里它对应 body 部分，不含 system/user。
func buildToolOnlyHistory(turns int) []*schema.Message {
	return buildToolLoopHistory(turns)[1:]
}

// selectNewest 是「丢整组」这一步的测试入口：分组 → 从最新端收到预算内 → 摊平。
func selectNewest(msgs []*schema.Message, budget int) []*schema.Message {
	return flattenGroups(keepNewestGroups(buildMessageGroups(msgs), budget))
}

func countToolResponses(msgs []*schema.Message) map[string]int {
	seen := map[string]int{}
	for _, m := range msgs {
		if m != nil && m.Role == schema.Tool {
			seen[m.ToolCallID]++
		}
	}
	return seen
}

// historyRoles 把消息序列压成 "assistant(tool_calls)>tool>assistant" 这样的短标签，失败信息里用。
func historyRoles(msgs []*schema.Message) string {
	var b strings.Builder
	for i, m := range msgs {
		if i > 0 {
			b.WriteString(">")
		}
		switch {
		case m == nil:
			b.WriteString("nil")
		case m.Role == schema.Assistant && len(m.ToolCalls) > 0:
			b.WriteString("assistant(tool_calls)")
		default:
			b.WriteString(string(m.Role))
		}
	}
	if b.Len() == 0 {
		return "(空)"
	}
	return b.String()
}

// TestSelectNewestNoDuplicateToolMessages 回归旧实现的重复追加：
// 旧代码在「保留 assistant 组」时已把它的 tool 响应一并塞进 kept，
// 循环随后走到这些 tool 消息时又无条件追加一次（还不看预算），
// 同一 tool_call_id 于是出现两条响应——OpenAI 兼容接口会以重复 tool 响应拒绝请求。
func TestSelectNewestNoDuplicateToolMessages(t *testing.T) {
	msgs := buildToolOnlyHistory(4)
	groups := buildMessageGroups(msgs)
	// 预算只够最后两组，逼出「先丢旧组、再逐组追加」的路径。
	budget := groups[len(groups)-1].tokens + groups[len(groups)-2].tokens + 2
	got := selectNewest(msgs, budget)

	for id, n := range countToolResponses(got) {
		if n > 1 {
			t.Fatalf("tool 响应重复 %d 次 (id=%s): %s", n, id, historyRoles(got))
		}
	}
	if len(got) != 4 {
		t.Fatalf("应保留最后两组共 4 条，实际 %d: %s", len(got), historyRoles(got))
	}
}

// TestSelectNewestKeepsNewestGroupOnly 验证裁剪丢的是最旧内容，且整组丢弃而不是留半组。
func TestSelectNewestKeepsNewestGroupOnly(t *testing.T) {
	msgs := buildToolOnlyHistory(5)
	groups := buildMessageGroups(msgs)
	got := selectNewest(msgs, groups[len(groups)-1].tokens)

	if len(got) != 2 {
		t.Fatalf("预算只够一组时应只剩 assistant+tool，实际 %d: %s", len(got), historyRoles(got))
	}
	if got[0].Role != schema.Assistant || len(got[0].ToolCalls) != 1 {
		t.Fatalf("首条应是带 tool_calls 的 assistant: %s", historyRoles(got))
	}
	if got[1].Role != schema.Tool || got[1].ToolCallID != got[0].ToolCalls[0].ID {
		t.Fatalf("tool 响应必须配对被保留的 assistant: %s", historyRoles(got))
	}
	// 保留的必须是最新那组，不是最旧那组。
	if id := got[0].ToolCalls[0].ID; id != "call_4" {
		t.Fatalf("保留的应是最新一组 call_4，实际 %s", id)
	}
}

// TestSelectNewestSkipsOversizedLeadingGroup 验证起点跳过：最旧一组超预算时跳过它，
// 继续往后找能放下的组，而不是直接终止（否则白丢整段历史）。
func TestSelectNewestSkipsOversizedLeadingGroup(t *testing.T) {
	big := &schema.Message{
		Role:    schema.Assistant,
		Content: "超长开场",
		ToolCalls: []schema.ToolCall{{
			ID: "big_call", Type: "function",
			Function: schema.FunctionCall{Name: "GetStockKLine", Arguments: `{"code":"600000","days":9999}`},
		}},
	}
	bigTool := &schema.Message{Role: schema.Tool, ToolCallID: "big_call", Content: strings.Repeat("巨额结果行\n", 400)}
	hist := append([]*schema.Message{big, bigTool}, buildToolOnlyHistory(2)...)

	groups := buildMessageGroups(hist)
	budget := groups[len(groups)-1].tokens + groups[len(groups)-2].tokens
	got := selectNewest(hist, budget)

	if len(got) == 0 {
		t.Fatal("不应返回空历史")
	}
	if got[0].Role == schema.Assistant && len(got[0].ToolCalls) == 1 && got[0].ToolCalls[0].ID == "big_call" {
		t.Fatalf("超预算的最旧组应被跳过: %s", historyRoles(got))
	}
	checkHistoryLegal(t, "oversized-leading", got)
}

// TestSelectNewestNeverStartsWithOrphanTool 验证孤立 tool 消息（前置 assistant 已丢）不会被保留。
func TestSelectNewestNeverStartsWithOrphanTool(t *testing.T) {
	orphan := &schema.Message{Role: schema.Tool, ToolCallID: "call_gone", Content: "无主结果"}
	hist := append([]*schema.Message{orphan}, buildToolOnlyHistory(3)...)
	groups := buildMessageGroups(hist)
	got := selectNewest(hist, groups[len(groups)-1].tokens+2)

	if len(got) > 0 && got[0].Role == schema.Tool {
		t.Fatalf("首条不能是孤立 tool 消息: %s", historyRoles(got))
	}
	for _, m := range got {
		if m.Role == schema.Tool && m.ToolCallID == "call_gone" {
			t.Fatalf("孤立 tool 消息不该被保留: %s", historyRoles(got))
		}
	}
}

// TestBuildMessageGroupsPairsCallResultAndConclusion 验证分组把
// assistant(tool_calls) + tool 响应 + 尾随纯文本结论 归为一组，
// 否则裁剪会把「调用→结果→结论」拆散。
func TestBuildMessageGroupsPairsCallResultAndConclusion(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "看看 600000"},
		{Role: schema.Assistant, Content: "取K线", ToolCalls: []schema.ToolCall{{
			ID: "c1", Type: "function",
			Function: schema.FunctionCall{Name: "GetStockKLine", Arguments: `{"code":"600000"}`},
		}}},
		{Role: schema.Tool, ToolCallID: "c1", Content: "日期,收盘\n2026-12-01,10.5"},
		{Role: schema.Assistant, Content: "结论：站上均线，可继续持有"},
		{Role: schema.User, Content: "那风险呢"},
	}
	groups := buildMessageGroups(msgs)
	if len(groups) != 3 {
		t.Fatalf("期望 3 组，实际 %d 组: %s", len(groups), historyRoles(msgs))
	}
	if n := len(groups[1].messages); n != 3 {
		t.Fatalf("中间的组应含 assistant+tool+结论 共 3 条，实际 %d", n)
	}
	if got := groups[1].messages[2].Content; !strings.Contains(got, "结论") {
		t.Fatalf("尾随结论应归入该组，实际第 3 条=%q", got)
	}
	// 组内 token 必须把三段都算进去，否则预算会低估。
	var manual int
	for _, m := range groups[1].messages {
		manual += estimateTokens(m.Content) + 4
	}
	if groups[1].tokens < manual {
		t.Fatalf("组 token 估算偏小: group=%d 逐条累加=%d", groups[1].tokens, manual)
	}
}

// TestCompressMessagesOnToolOnlyHistoryStaysLegal 走公共入口验证：
// 纯工具轮次超预算压缩后，序列结构仍满足 API 约束且无重复响应。
func TestCompressMessagesOnToolOnlyHistoryStaysLegal(t *testing.T) {
	msgs := buildToolOnlyHistory(8)
	got := compressMessages(msgs, 300)
	checkHistoryLegal(t, "compressMessages", got)
	for id, n := range countToolResponses(got) {
		if n > 1 {
			t.Fatalf("tool 响应重复 %d 次 (id=%s): %s", n, id, historyRoles(got))
		}
	}
}
