package agent

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"go-stock/backend/data/toolkit"
)

func TestCompactMarkdownTableToCSV(t *testing.T) {
	md := "| stockCode | date | open | close | extra |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| sh600519 | 2024-01-02 | 12.3400 | 13 | <nil> |\n" +
		"| 000001 | 2024-01-03 | 10 | 11 |  |\n"
	out := compactToolResultBody(md)
	if strings.Contains(out, "|") || strings.Contains(out, "---") {
		t.Fatalf("markdown pipes and separator should be removed: %q", out)
	}
	if !strings.Contains(out, "stockCode,date,open,close") {
		t.Fatalf("expected compact header without empty column: %q", out)
	}
	if !strings.Contains(out, "sh600519,2024-01-02,12.34,13") {
		t.Fatalf("expected tidy numbers and full rows: %q", out)
	}
	if !strings.Contains(out, "000001,2024-01-03,10,11") {
		t.Fatalf("leading zeros must be preserved: %q", out)
	}
	if len(out) >= len(md) {
		t.Fatalf("csv should be smaller: csv=%d md=%d", len(out), len(md))
	}
}

func TestJSONArrayBecomesCSV(t *testing.T) {
	raw := `[{"stockCode":"sh600519","date":"2024-01-02","open":10.5,"close":11},{"stockCode":"sz000001","date":"2024-01-03","open":12,"close":13.25}]`
	out := compactToolResultBody(raw)
	if strings.Contains(out, "{") || strings.Contains(out, "stockCode\":") {
		t.Fatalf("object array should not stay json: %q", out)
	}
	if !strings.Contains(out, "close,date,open,stockCode\n") {
		t.Fatalf("expected header once: %q", out)
	}
	if !strings.Contains(out, "11,2024-01-02,10.5,sh600519") || !strings.Contains(out, "13.25,2024-01-03,12,sz000001") {
		t.Fatalf("row values mismatch: %q", out)
	}
	if len(out) >= len(raw) {
		t.Fatalf("csv should be smaller than json: csv=%d json=%d", len(out), len(raw))
	}

	// 包装对象：标量留在首行，列表收成 CSV，有意义的字段名保留。
	wrapped := `{"total":2,"source":"eastmoney","kline":` + raw + `}`
	wout := compactToolResultBody(wrapped)
	if !strings.HasPrefix(wout, "table=kline ") || !strings.Contains(wout, "source=eastmoney") || !strings.Contains(wout, "total=2") {
		t.Fatalf("wrapper scalars missing: %q", wout)
	}
	if !strings.Contains(wout, "close,date,open,stockCode\n") {
		t.Fatalf("wrapper list should be csv: %q", wout)
	}

	// 单条嵌套对象保持 JSON，CSV 省不下字段名，还会损失结构。
	single := "{\n  \"code\": \"sh600519\",\n  \"quote\": {\"price\": 10}\n}"
	sout := compactToolResultBody(single)
	if !strings.Contains(sout, `"quote"`) || strings.Contains(sout, "\n") {
		t.Fatalf("single nested object should stay compact json: %q", sout)
	}

	// 列表套在对象里时，旁边的嵌套字段必须留下，列表仍收成 CSV。
	nested := `{"page":1,"data":{"total":2,"list":` + raw + `}}`
	nout := compactToolResultBody(nested)
	if !strings.Contains(nout, "page=1") || !strings.Contains(nout, "total=2") {
		t.Fatalf("sibling fields dropped: %q", nout)
	}
	if !strings.Contains(nout, "close,date,open,stockCode\n") || !strings.Contains(nout, "11,2024-01-02,10.5,sh600519") {
		t.Fatalf("nested list should stay complete csv: %q", nout)
	}
	if len(nout) >= len(nested) {
		t.Fatalf("nested form should be smaller: out=%d raw=%d", len(nout), len(nested))
	}
}

func TestTidyNumberKeepsPrecision(t *testing.T) {
	md := "| price |\n| --- |\n| 12.3400 |\n| 12.3456789 |\n| -0.0012300 |\n| 000001 |\n"
	out := compactToolResultBody(md)
	if !strings.Contains(out, "12.34\n") || !strings.Contains(out, "12.3456789") {
		t.Fatalf("trailing zeros trimmed but extra digits must stay: %q", out)
	}
	if !strings.Contains(out, "-0.00123") || !strings.Contains(out, "000001") {
		t.Fatalf("sign and leading zeros must stay: %q", out)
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

func TestSparseJSONArrayStaysJSON(t *testing.T) {
	// 每行键几乎不重叠。CSV 会补出大量空列，省略空键的 JSON 更短。
	var b strings.Builder
	b.WriteByte('[')
	for i := 0; i < 8; i++ {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, `{"id":%d,"f%d":"v"}`, i, i)
	}
	b.WriteByte(']')
	out := compactToolResultBody(b.String())
	if !strings.Contains(out, `"f0"`) || strings.Contains(out, "\n") {
		t.Fatalf("sparse rows should stay compact json: %q", out)
	}
}

func TestCompactJSONDropsEmpty(t *testing.T) {
	raw := "{\n  \"name\": \"茅台\",\n  \"note\": \"\",\n  \"id\": 9007199254740993,\n  \"n\": 0,\n  \"ok\": false,\n  \"skip\": null\n}"
	out, ok := compactJSONText(raw)
	if !ok {
		t.Fatal("expected json to compact")
	}
	if strings.Contains(out, "\n") || strings.Contains(out, "note") || strings.Contains(out, "skip") {
		t.Fatalf("empty fields and whitespace should be gone: %q", out)
	}
	if !strings.Contains(out, "9007199254740993") || !strings.Contains(out, `"n":0`) || !strings.Contains(out, `"ok":false`) {
		t.Fatalf("numbers and false must stay exact: %q", out)
	}
}

func TestFitKLineAggregatesOlderWeeks(t *testing.T) {
	var b strings.Builder
	b.WriteString("| date | open | high | low | close | volume |\n")
	b.WriteString("| --- | --- | --- | --- | --- | --- |\n")
	start := time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local)
	const n = 120
	for i := 0; i < n; i++ {
		d := start.AddDate(0, 0, i).Format("2006-01-02")
		fmt.Fprintf(&b, "| %s | %d | %d | %d | %d | 100 |\n", d, 10+i, 20+i, 5+i, 15+i)
	}
	raw := b.String()
	out := fitToolResultBody(raw, 2200)
	if len(out) > 2200 {
		t.Fatalf("fitted result exceeds budget: %d\n%s", len(out), out)
	}
	if len(out) >= len(raw)/2 {
		t.Fatalf("expected substantial shrink: out=%d raw=%d", len(out), len(raw))
	}
	if !strings.Contains(out, "agg=week") {
		t.Fatalf("expected weekly aggregation note: %q", out)
	}
	last := start.AddDate(0, 0, n-1).Format("2006-01-02")
	if !strings.Contains(out, last) {
		t.Fatalf("newest bar must be kept: %s\n%s", last, out)
	}
	// 2024-01-01 是周一，当周 7 天量价应合成一根，量 = 700。
	if !strings.Contains(out, "2024-01-01,10,26,5,21,700") {
		t.Fatalf("first week should merge O/H/L/C/V: %s", out)
	}
	if strings.Contains(out, "2024-01-03") {
		t.Fatalf("early daily bars should be folded into the week: %s", out)
	}
}

func TestFitNonSeriesSamplesEnds(t *testing.T) {
	var b strings.Builder
	b.WriteString("name,score\n")
	for i := 0; i < 80; i++ {
		fmt.Fprintf(&b, "item-%02d,%d\n", i, i)
	}
	out := fitToolResultBody(b.String(), 400)
	if len(out) > 400 {
		t.Fatalf("sample exceeds budget: %d\n%s", len(out), out)
	}
	if !strings.Contains(out, "sample=even") {
		t.Fatalf("expected even sample note: %q", out)
	}
	if !strings.Contains(out, "item-00,0") || !strings.Contains(out, "item-79,79") {
		t.Fatalf("sample must keep first and last rows: %q", out)
	}
}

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

func TestCompactToolResultPreservesMetadata(t *testing.T) {
	raw := "[as_of=2024-01-02] [tool=GetStockKLine] [status=ok]\n| a | b |\n| --- | --- |\n| 1 | 2 |\n"
	out := compactToolResult(raw)
	if !strings.HasPrefix(out, "[as_of=2024-01-02]") {
		t.Fatalf("metadata dropped: %q", out)
	}
	if !strings.Contains(out, "a,b\n1,2") {
		t.Fatalf("body not compacted: %q", out)
	}
}
