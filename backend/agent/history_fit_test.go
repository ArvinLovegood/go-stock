package agent

import (
	"fmt"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// countRole 统计序列中某角色的条数。
func countRole(msgs []*schema.Message, role schema.RoleType) int {
	n := 0
	for _, m := range msgs {
		if m != nil && m.Role == role {
			n++
		}
	}
	return n
}

// TestFitKeepsSystemAndUserPrompt 是「两套合并成一条」的核心回归：
// 旧循环级实现先定位首个 user，再返回「user + 其后所有内容」——**system 提示被整段丢掉**，
// 长工具链一旦超预算，模型就失去了角色设定与工具使用规则。
// 新实现把「开头 system + 首个 user」钉死，只裁其后的工具轮次。
func TestFitKeepsSystemAndUserPrompt(t *testing.T) {
	sys := &schema.Message{Role: schema.System, Content: strings.Repeat("你是A股分析师，必须先取数再下结论。", 20)}
	msgs := append([]*schema.Message{sys}, buildToolLoopHistory(8)...)

	for _, budget := range []int{100, 300, 800, 2000, 6000} {
		out := compressMessages(msgs, budget)
		label := fmt.Sprintf("budget=%d", budget)
		checkHistoryLegal(t, label, out)

		if len(out) == 0 || out[0].Role != schema.System {
			t.Fatalf("%s: 首条必须是 system 提示，实际 %s", label, historyRoles(out))
		}
		if countRole(out, schema.User) == 0 {
			t.Fatalf("%s: 用户原始诉求不能被裁掉: %s", label, historyRoles(out))
		}
		// 提示本身放得下的档位必须严格落在预算内：旧实现在压不动时会强留最后一组，
		// 反而超预算（startIdx 兜到 n-1 就算完）。
		if budget >= 800 {
			if got := estimateMessagesTokens(out); got > budget {
				t.Fatalf("%s: 裁剪后仍超预算 %d > %d: %s", label, got, budget, historyRoles(out))
			}
		}
	}
}

// TestFitEntryKeepsNoSystemByDefault 验证入口级不会自作主张钉住最早的 user：
// 历史里的第一个 user 是最早的一轮对话，正是该被裁掉的部分。
func TestFitEntryKeepsNoSystemByDefault(t *testing.T) {
	var msgs []*schema.Message
	for turn := 0; turn < 8; turn++ {
		msgs = append(msgs, &schema.Message{
			Role:    schema.User,
			Content: fmt.Sprintf("第%d轮提问，这里是足够长的内容以便产生可观的 token 开销", turn),
		})
	}

	out := trimHistoryMessages(msgs, 40)
	checkHistoryLegal(t, "entry", out)
	if len(out) == 0 {
		t.Fatal("预算 40 不应裁到空")
	}
	if out[0].Role != schema.User {
		t.Fatalf("起点应对齐到 user，实际 %s", historyRoles(out))
	}
	if strings.Contains(out[0].Content, "第0轮") {
		t.Fatalf("最早的一轮应被裁掉，实际首条=%q", out[0].Content)
	}
}

// TestFitCompressesOversizedGroupInsteadOfDropping 验证「先压正文、再丢整组」的次序：
// 单个工具结果远超预算时，旧逻辑只能把它整组丢掉（退化到兜底单条），
// 新逻辑先压缩正文，把「调用 → 结果」这一对完整保留下来。
func TestFitCompressesOversizedGroupInsteadOfDropping(t *testing.T) {
	body := strings.Repeat("日期,开盘,收盘,成交量\n2026-12-01,10.10,10.52,1234567\n", 3000)
	msgs := []*schema.Message{
		{Role: schema.User, Content: "看下 600000 的日线"},
		{Role: schema.Assistant, Content: "先取K线", ToolCalls: []schema.ToolCall{{
			ID: "c1", Type: "function",
			Function: schema.FunctionCall{Name: "GetStockKLine", Arguments: `{"code":"600000"}`},
		}}},
		{Role: schema.Tool, ToolCallID: "c1", Content: body},
	}

	out := trimHistoryMessages(msgs, 3000)
	checkHistoryLegal(t, "oversized", out)
	if len(out) < 3 {
		t.Fatalf("工具结果应被压缩后保留「提问+调用+结果」，实际只剩 %d 条: %s", len(out), historyRoles(out))
	}
	if tail := out[len(out)-2:]; tail[0].Role != schema.Assistant || len(tail[0].ToolCalls) != 1 {
		t.Fatalf("应保留 assistant(tool_calls)+tool 这一对，实际: %s", historyRoles(out))
	}
	if got := estimateMessagesTokens(out); got > 3000 {
		t.Fatalf("压缩后仍超预算：%d > 3000", got)
	}
}

// TestFitBothEntriesShareOnePath 验证两个入口共用同一套策略：
// 输入既没有 system 也没有 user 时（纯工具轮次，pinPrompt 无从生效），
// 循环级与入口级的结果必须逐条一致——同一套代码，没有第二份实现。
func TestFitBothEntriesShareOnePath(t *testing.T) {
	for _, turns := range []int{2, 5, 9} {
		for _, budget := range []int{20, 60, 150, 400} {
			msgs := buildToolOnlyHistory(turns)
			a := trimHistoryMessages(msgs, budget)
			b := compressMessages(msgs, budget)
			if historyRoles(a) != historyRoles(b) {
				t.Fatalf("turns=%d budget=%d: 两个入口策略不一致\n入口级: %s\n循环级: %s",
					turns, budget, historyRoles(a), historyRoles(b))
			}
		}
	}
}

// TestFitKeepsTaskPromptEvenWhenHuge 验证极端预算下也不会把「system + 首个 user」拆开或丢掉。
func TestFitKeepsTaskPromptEvenWhenHuge(t *testing.T) {
	sys := &schema.Message{Role: schema.System, Content: strings.Repeat("规则", 5000)}
	msgs := append([]*schema.Message{sys}, buildToolLoopHistory(4)...)
	out := compressMessages(msgs, 100)
	if len(out) < 2 || out[0].Role != schema.System || out[1].Role != schema.User {
		t.Fatalf("提示本身超预算时也只该保 system+user，实际: %s", historyRoles(out))
	}
}
