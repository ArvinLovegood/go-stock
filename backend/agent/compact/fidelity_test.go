package compact

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// 这一组用例守的是「压缩不静默改数」：
// 聚合/抽样/去重/剪枝都可能让模型读到与真实数据不一致的数字，
// 每条用例对应一种曾经会出错的形态。

// tradingDays 生成从 start 开始的 n 个连续交易日（跳过周六周日）。
func tradingDays(start time.Time, n int) []time.Time {
	out := make([]time.Time, 0, n)
	for d := start; len(out) < n; d = d.AddDate(0, 0, 1) {
		if wd := d.Weekday(); wd == time.Saturday || wd == time.Sunday {
			continue
		}
		out = append(out, d)
	}
	return out
}

func csvRow(out, firstCell string) []string {
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, firstCell+",") {
			return splitCSV(line)
		}
	}
	return nil
}

// TestMergeBarsRecomputesDerivedColumns 周合并后，涨跌幅/振幅必须是「整周相对前收」的值。
// 旧实现对这些列一律 setLast，于是同一行里 OHLC 显示涨 5%，涨跌幅列却写着末日的 0.97%——
// 模型按该列读会把整周涨幅低估五倍。
func TestMergeBarsRecomputesDerivedColumns(t *testing.T) {
	const header = "date,open,high,low,close,volume,涨跌幅(%),振幅(%),换手率(%)"
	// 2025-01-06 是周一，保证第一个周桶正好是 5 个交易日。
	days := tradingDays(time.Date(2025, 1, 6, 0, 0, 0, 0, time.Local), 250)
	var b strings.Builder
	b.WriteString(header)
	prev := 99.0
	for i, d := range days {
		c := 100 + float64(i)
		b.WriteString("\n")
		b.WriteString(d.Format("2006-01-02"))
		fmt.Fprintf(&b, ",%.2f,%.2f,%.2f,%.2f,100,%.2f,%.2f,1.50",
			c-0.5, c+1, c-1, c, (c/prev-1)*100, 2/prev*100)
		prev = c
	}
	out := FitBody(b.String(), 6000)
	if !strings.Contains(out, "agg=week") {
		t.Fatalf("预期发生周合并: %s", out)
	}
	if !strings.Contains(out, "按前收重算") {
		t.Fatalf("note 必须声明派生列被重算: %s", out)
	}

	row := csvRow(out, "2025-01-06")
	if row == nil {
		t.Fatalf("缺少首周合并行: %s", out)
	}
	// 首周：前收 99，末日收盘 104 → 涨跌幅 (104/99-1)*100 = 5.05
	// 周内高 105、低 99 → 振幅 (105-99)/99*100 = 6.06；换手率 5 天各 1.5 → 7.5
	if close, ok := parseNum(row[4]); !ok || close != 104 {
		t.Fatalf("末日收盘应为 104，实际 %q，行: %v", row[4], row)
	}
	if row[6] != "5.05" {
		t.Fatalf("涨跌幅应为整周 5.05，实际 %q（末行日值 0.97 属错误）", row[6])
	}
	if row[7] != "6.06" {
		t.Fatalf("振幅应为整周 6.06，实际 %q", row[7])
	}
	if row[8] != "7.5" {
		t.Fatalf("换手率应为各日之和 7.5，实际 %q", row[8])
	}
}

// TestMergeBarsBlanksDerivedWithoutPrevClose 推不出前收时把派生列置空，
// 而不是留一个看起来像周涨幅的日值。
func TestMergeBarsBlanksDerivedWithoutPrevClose(t *testing.T) {
	const header = "date,open,high,low,close,振幅(%)"
	days := tradingDays(time.Date(2025, 1, 6, 0, 0, 0, 0, time.Local), 150)
	var b strings.Builder
	b.WriteString(header)
	for i, d := range days {
		c := 100 + float64(i)
		fmt.Fprintf(&b, "\n%s,%.2f,%.2f,%.2f,%.2f,2.00",
			d.Format("2006-01-02"), c-0.5, c+1, c-1, c)
	}
	out := FitBody(b.String(), 4000)
	row := csvRow(out, "2025-01-06")
	if row == nil {
		t.Fatalf("缺少首周合并行: %s", out)
	}
	if row[5] != "" {
		t.Fatalf("没有涨跌幅/涨跌额可反推前收时，振幅必须置空，实际 %q", row[5])
	}
}

// TestMergeBarsBlanksAmplitudeWithoutHighLow 有振幅列但没有最高/最低列时算不出来，
// 必须置空——不能把首行的日振幅留在合并行里冒充当周振幅。
func TestMergeBarsBlanksAmplitudeWithoutHighLow(t *testing.T) {
	days := tradingDays(time.Date(2025, 1, 6, 0, 0, 0, 0, time.Local), 150)
	var b strings.Builder
	b.WriteString("date,open,close,振幅(%)")
	for i, d := range days {
		c := 100 + float64(i)
		fmt.Fprintf(&b, "\n%s,%.2f,%.2f,2.35", d.Format("2006-01-02"), c-0.5, c)
	}
	out := FitBody(b.String(), 4000)
	row := csvRow(out, "2025-01-06")
	if row == nil {
		t.Fatalf("缺少首周合并行: %s", out)
	}
	if row[3] != "" {
		t.Fatalf("无法按 OHLC 重算时振幅必须置空，实际残留 %q", row[3])
	}
}

// TestPickEvenIncludesExtremeRows 等距抽样必须强制带上最高/最低所在行。
// keep=10、n=100 时等距下标为 0,11,22,…,99，第 37 行不可能被抽到。
func TestPickEvenIncludesExtremeRows(t *testing.T) {
	rows := make([]string, 100)
	for i := range rows {
		high := 10 + float64(i)
		if i == 37 {
			high = 999
		}
		// 最高价最高的行同时带上一个更高的 high，最低价最低的是第 0 行。
		rows[i] = fmt.Sprintf("2024-01-%02d,1.00,%.2f,%.2f,%.2f,100", i%28+1, high, high-1, high-0.5)
	}
	picked := pickEven("date,open,high,low,close,volume", rows, 10)
	joined := strings.Join(picked, "\n")
	if !strings.Contains(joined, ",999.00,") {
		t.Fatalf("极值行未被强制保留: %s", joined)
	}
	// 10 个等距点 + 1 个额外极值点（第 37 行）＝11；若等距本来就命中它，只有 10 条。
	if len(picked) != 11 {
		t.Fatalf("应保留 10 个等距点 + 1 个极值点，实际 %d 条: %v", len(picked), picked)
	}
}

// TestFitBodyKeepsExtremeAfterSampling 极值落在被折叠的早期区间、且抽样本来会跳过它时，
// 仍然要出现在结果里，否则「过去一年最高价」会给出偏低的数字。
func TestFitBodyKeepsExtremeAfterSampling(t *testing.T) {
	days := tradingDays(time.Date(2025, 1, 6, 0, 0, 0, 0, time.Local), 250)
	var b strings.Builder
	b.WriteString("date,open,high,low,close,volume")
	for i, d := range days {
		c := 10 + float64(i)*0.1
		high := c + 0.5
		if i == 12 {
			high = 987.65
		}
		fmt.Fprintf(&b, "\n%s,%.2f,%.2f,%.2f,%.2f,100", d.Format("2006-01-02"), c-0.1, high, c-0.3, c)
	}
	out := FitBody(b.String(), 400)
	if !strings.Contains(out, "sample=even") {
		t.Fatalf("预期走到抽样路径: %s", out)
	}
	if !strings.Contains(out, "987.65") {
		t.Fatalf("最高价所在行必须被保留: %s", out)
	}
}

// TestDuplicateDataRowsSurvive 停牌/一字板/无成交会产生完全相同的连续数据行，
// 这些行不能被当成「重复噪声」静默合并——否则模型会以为那段时间只有一个数据点。
func TestDuplicateDataRowsSurvive(t *testing.T) {
	var b strings.Builder
	b.WriteString("时间,价格,成交量")
	for i := 0; i < 40; i++ {
		b.WriteString("\n09:31,10.00,0")
	}
	b.WriteString("\n14:59,10.01,500")
	out := CompressText(b.String(), 4000)
	if got := strings.Count(out, "09:31,10.00,0"); got != 40 {
		t.Fatalf("40 条相同的数据行必须全部保留，实际 %d 条: %s", got, out)
	}
	if !strings.Contains(out, "14:59,10.01,500") {
		t.Fatalf("尾行丢失: %s", out)
	}
}

// TestNormalizeKeepsFreeTextDedupe 自由文本的连续重复行仍然去重（与数据行区分对待）。
func TestNormalizeKeepsFreeTextDedupe(t *testing.T) {
	lines := normalizeCompressLines("重复提示\n重复提示\n重复提示\n结论：持有")
	if len(lines) != 2 || lines[1] != "结论：持有" {
		t.Fatalf("自由文本重复行应折叠: %v", lines)
	}
}

// TestPruneJSONKeepsNullMeaning null 本身是信息：pe=null 常表示亏损（PE 不适用）。
// 剪掉之后模型无法区分「指标不适用」和「接口不提供该字段」。
func TestPruneJSONKeepsNullMeaning(t *testing.T) {
	raw := `{"code":"600519","pe":null,"pb":8.1,"industry":"","news":[]}`
	out, ok := compactJSONText(raw)
	if !ok {
		t.Fatalf("预期压缩成功: %s", raw)
	}
	if !strings.Contains(out, `"pe":null`) {
		t.Fatalf("null 字段必须保留: %s", out)
	}
	if strings.Contains(out, "industry") {
		t.Fatalf("空字符串仍应剪掉: %s", out)
	}

	// CSV 形态下 null 渲染成 <nil>，与「空单元格」区分开。
	csvForm, ok := compactJSONText(`{"total":2,"list":[{"a":1,"b":null},{"a":2,"b":null}]}`)
	if !ok || !strings.Contains(csvForm, "<nil>") {
		t.Fatalf("CSV 单元格里的 null 应写为 <nil>: ok=%v out=%s", ok, csvForm)
	}
}
