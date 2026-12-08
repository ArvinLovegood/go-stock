package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-stock/backend/data/toolkit"
)

func TestTrimToolResultKeepsSeriesWithoutLLM(t *testing.T) {
	called := 0
	m := &fakeSummaryModel{resp: "LLM摘要：不应被使用"}
	ctx := WithSummaryModel(context.Background(), &countingSummaryModel{inner: m, called: &called})

	var b strings.Builder
	b.WriteString("| date | open | high | low | close | volume |\n| --- | --- | --- | --- | --- | --- |\n")
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local)
	for i := 0; i < 400; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		fmt.Fprintf(&b, "| %s | 10.00 | 12.50 | 9.25 | 11.00 | 100 |\n", d)
	}
	out := trimToolResult(ctx, b.String(), 4000)
	if called != 0 {
		t.Fatalf("tabular series must not call LLM summary, called=%d", called)
	}
	if strings.Contains(out, "LLM摘要") {
		t.Fatalf("series must stay numeric, got summary: %.200q", out)
	}
	last := start.AddDate(0, 0, 399).Format("2006-01-02")
	if !strings.Contains(out, last) || !strings.Contains(out, "2024-01-01") {
		t.Fatalf("expected both ends of the series: %s", out[:min(400, len(out))])
	}
	if !strings.Contains(out, "agg=week") && !strings.Contains(out, "date,open,high,low,close,volume") {
		t.Fatalf("expected structured series, got: %.300q", out)
	}
	if estimateTokens(out) > 4000 {
		t.Fatalf("result should fit token budget, tokens=%d bytes=%d", estimateTokens(out), len(out))
	}
}

func TestLegacyToolMessageCompact(t *testing.T) {
	raw := `[{"a":"1","b":"2"},{"a":"3","b":"4"}]`
	var msgs []map[string]any
	toolkit.AppendToolMessages(&msgs, "", "", "call-1", "Query", "{}", raw)
	if len(msgs) != 2 {
		t.Fatalf("expected assistant+tool messages, got %d", len(msgs))
	}
	content, _ := msgs[1]["content"].(string)
	if strings.Contains(content, "{") || !strings.Contains(content, "a,b\n1,2\n3,4") {
		t.Fatalf("legacy tool content should be lossless csv: %q", content)
	}
}
