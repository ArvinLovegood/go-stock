package compact

import (
	"fmt"
	"strings"
	"testing"
)

func TestCollapseLongMarkdownTableRunsIsolation(t *testing.T) {
	run := make([]string, 0, 22)
	for i := 0; i < 22; i++ {
		run = append(run, fmt.Sprintf("| col | %02d |", i))
	}
	out := collapseLongMarkdownTableRuns(run)
	if !strings.Contains(strings.Join(out, "\n"), "省略") {
		t.Fatalf("isolated collapse failed: %q", strings.Join(out, "\n"))
	}
}

func TestCollapseLongMarkdownTableRuns(t *testing.T) {
	var b strings.Builder
	_, _ = b.WriteString("前言\n")
	for i := 0; i < 22; i++ {
		_, _ = fmt.Fprintf(&b, "| col | %02d |\n", i)
	}
	_, _ = b.WriteString("后记\n")
	content := b.String()
	// 未超预算时只做无损压缩：Markdown 表变成 CSV，22 行全部保留。
	out := CompressText(content, 900)
	if strings.Contains(out, "省略") || strings.Contains(out, "sample=") {
		t.Fatalf("table fits in budget and must not drop rows: %q", out)
	}
	if !strings.Contains(out, "col,00") || !strings.Contains(out, "col,21") {
		t.Fatalf("expected csv head and tail preserved: %q", out)
	}
	if len(out) >= len(content) {
		t.Fatalf("csv should be smaller than markdown: csv=%d md=%d", len(out), len(content))
	}
}

func TestSupplementaryFactLineKeepsStockDigits(t *testing.T) {
	var parts []string
	for i := 0; i < 18; i++ {
		parts = append(parts, "叙述性占位句子不含百分号。")
	}
	parts = append(parts, "重点观测标的代码 600519 仅供单元测试")
	for i := 0; i < 18; i++ {
		parts = append(parts, "叙述性占位句子不含百分号。")
	}
	content := strings.Join(parts, "\n")
	out := CompressText(content, 420)
	if !strings.Contains(out, "600519") {
		t.Fatalf("expected supplementary fact line retained under tight budget: %q", out)
	}
}

func TestSmartContentCompressDedupeAndTail(t *testing.T) {
	repeat := strings.Repeat("重复行\n", 24)
	tail := "尾部结论：综上所述建议持有\n"
	data := "成交额 123.45 亿元\n"
	content := repeat + data + tail
	out := CompressText(content, 120)
	if strings.Count(out, "重复行") > 1 {
		t.Fatalf("expected consecutive duplicate lines collapsed: %q", out)
	}
	if !strings.Contains(out, "综上所述") {
		t.Fatalf("expected tail summary kept: %q", out)
	}
}

func TestCompressExecutedStepResult(t *testing.T) {
	var b strings.Builder
	for i := 0; i < 100; i++ {
		_, _ = fmt.Fprintf(&b, "第%03d段 ROE=%.1f%% 营收同比说明文字占位\n", i, float64(i%13)+0.5)
	}
	line := b.String()
	old := StepResult(line, 0, 8, false)
	recent := StepResult(line, 7, 8, false)
	if len(old) >= len(recent) {
		t.Fatalf("expected older step (smaller byte budget) more compressed: old=%d recent=%d", len(old), len(recent))
	}
	if len(recent) < 200 {
		t.Fatalf("expected recent step to retain meaningful content: len=%d", len(recent))
	}
}
