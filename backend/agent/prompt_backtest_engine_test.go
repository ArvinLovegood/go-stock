package agent

// prompt_backtest_engine_test.go — 主动回测引擎纯函数守护测试（不依赖 DB）。

import (
	"testing"
	"time"

	"go-stock/backend/data"
	"go-stock/backend/models"
)

func TestExtractPicksJSON(t *testing.T) {
	cases := []struct {
		name, in string
		want     int
	}{
		{"裸JSON数组", `[{"code":"600000","name":"浦发银行","rating":"看好","reason":"r"}]`, 1},
		{"代码块包裹", "```json\n[{\"code\":\"000001\",\"name\":\"平安银行\",\"rating\":\"强烈看好\"}]\n```", 1},
		{"前后杂文", "以下是分析：\n[{\"code\":\"600000\"},{\"code\":\"000001\"}]\n以上。",
			2},
		{"空数组", "[]", 0},
		{"无JSON", "抱歉，我无法完成。", 0},
	}
	for _, c := range cases {
		got := extractPicksJSON(c.in)
		if len(got) != c.want {
			t.Errorf("%s：解析出 %d 条，want %d", c.name, len(got), c.want)
		}
	}
	// 字段解析
	picks := extractPicksJSON(`[{"code":"600000","name":"浦发银行","rating":"看好","reason":"r"}]`)
	if len(picks) != 1 || picks[0].Code != "600000" || picks[0].Name != "浦发银行" {
		t.Errorf("字段解析错误：%+v", picks)
	}
}

func TestNormalizePickCode(t *testing.T) {
	cases := map[string]string{
		"600000":    "600000",
		"sh600000":  "600000",
		"sz000001":  "000001",
		"600000.SH": "600000",
		"000001.SZ": "000001",
		" 600519 ":  "600519",
		"bk0475":    "", // 非纯数字长度不对
		"60000":     "",
		"abc":       "",
		"":          "",
	}
	for in, want := range cases {
		if got := normalizePickCode(in); got != want {
			t.Errorf("normalizePickCode(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestBuildPickEquityCurve(t *testing.T) {
	picks := []models.PromptBacktestPick{
		{TradeDate: "2026-01-05", ReturnPct: 10},
		{TradeDate: "2026-01-05", ReturnPct: -6}, // 同日等权 → 2%
		{TradeDate: "2026-01-06", ReturnPct: -20},
	}
	curve := buildPickEquityCurve(picks)
	if len(curve) != 2 {
		t.Fatalf("曲线点数 = %d, want 2", len(curve))
	}
	if curve[0].DailyPct != 2 {
		t.Errorf("首日组合收益 = %v, want 2", curve[0].DailyPct)
	}
	if curve[1].Equity < 0.815 || curve[1].Equity > 0.817 {
		t.Errorf("次日净值 = %v, want ≈0.816", curve[1].Equity)
	}
	if buildPickEquityCurve(nil) != nil {
		t.Errorf("空入参应返回 nil")
	}
}

func TestComputePickJaccard(t *testing.T) {
	picks := []models.PromptBacktestPick{
		// 同日 run1 与 run2 完全一致 → Jaccard=1
		{TradeDate: "2026-01-05", RunIndex: 1, StockCode: "600000"},
		{TradeDate: "2026-01-05", RunIndex: 1, StockCode: "000001"},
		{TradeDate: "2026-01-05", RunIndex: 2, StockCode: "600000"},
		{TradeDate: "2026-01-05", RunIndex: 2, StockCode: "000001"},
		// 次日 run1 与 run2 无重合 → Jaccard=0
		{TradeDate: "2026-01-06", RunIndex: 1, StockCode: "600519"},
		{TradeDate: "2026-01-06", RunIndex: 2, StockCode: "300750"},
	}
	j := computePickJaccard(picks)
	if j != 0.5 { // (1 + 0) / 2
		t.Errorf("Jaccard = %v, want 0.5", j)
	}
	// 无重复跑 → -1
	if j := computePickJaccard(picks[:2]); j != -1 {
		t.Errorf("单 run 应返回 -1，实际 %v", j)
	}
	// 一半重合：{A,B} vs {B,C} → 1/3
	mixed := []models.PromptBacktestPick{
		{TradeDate: "2026-01-05", RunIndex: 1, StockCode: "A"},
		{TradeDate: "2026-01-05", RunIndex: 1, StockCode: "B"},
		{TradeDate: "2026-01-05", RunIndex: 2, StockCode: "B"},
		{TradeDate: "2026-01-05", RunIndex: 2, StockCode: "C"},
	}
	if j := computePickJaccard(mixed); j != 0.33 {
		t.Errorf("Jaccard = %v, want 0.33", j)
	}
}

func TestParseTemplateIds(t *testing.T) {
	got := parseTemplateIds("1, 3,5,,x,0,-7")
	if len(got) != 3 || got[0] != 1 || got[1] != 3 || got[2] != 5 {
		t.Errorf("parseTemplateIds = %v, want [1 3 5]", got)
	}
	if got := parseTemplateIds("1, 3, 5, 7"); len(got) != 4 || got[3] != 7 {
		t.Errorf("parseTemplateIds = %v, want [1 3 5 7]", got)
	}
}

// 提示词回测口径：信号日 D 盘后选股，T+1（D 后首个交易日）开盘买入，
// 持有 periodDays 个交易日后收盘卖出；不得按 D 当日收盘价（涨停价）买入。
func TestCalcPromptBacktestPickTPlusOneOpen(t *testing.T) {
	bars := []data.KLineData{
		{Day: "2026-01-02", Open: "10.00", Close: "10.20"},
		{Day: "2026-01-05", Open: "10.50", Close: "11.55"}, // 信号日 D（收盘涨停）
		{Day: "2026-01-06", Open: "12.00", Close: "12.50"}, // T+1 开盘买入
		{Day: "2026-01-07", Open: "12.60", Close: "12.80"}, // T+2 卖出（periodDays=2）
		{Day: "2026-01-08", Open: "12.70", Close: "13.00"},
	}
	recDate := time.Date(2026, 1, 5, 0, 0, 0, 0, time.Local)

	// periodDays=2：1/6 开盘 12.00 买 → 1/7 收盘 12.80 卖，收益 6.67%
	buy, sell, ret, buyDate, sellDate, ok := calcPromptBacktestPick(bars, recDate, 2)
	if !ok {
		t.Fatal("应能计算出有效收益")
	}
	if buy != 12.00 || sell != 12.80 {
		t.Errorf("买入/卖出价 = %v/%v, want 12.00/12.80（T+1 开盘/收盘）", buy, sell)
	}
	if buyDate != "2026-01-06" || sellDate != "2026-01-07" {
		t.Errorf("买入/卖出日 = %s/%s, want 2026-01-06/2026-01-07", buyDate, sellDate)
	}
	if want := (12.80 - 12.00) / 12.00 * 100; ret < want-0.01 || ret > want+0.01 {
		t.Errorf("收益率 = %v, want %.2f", ret, want)
	}

	// periodDays=1：T+1 当日开盘买、收盘卖
	buy1, sell1, _, buyDate1, sellDate1, ok1 := calcPromptBacktestPick(bars, recDate, 1)
	if !ok1 || buy1 != 12.00 || sell1 != 12.50 || buyDate1 != "2026-01-06" || sellDate1 != "2026-01-06" {
		t.Errorf("periodDays=1 口径错误: buy=%v sell=%v dates=%s/%s ok=%v", buy1, sell1, buyDate1, sellDate1, ok1)
	}

	// 数据不足（需要 D 后第 4 个交易日收盘，超出样本）→ 跳过
	if _, _, _, _, _, ok := calcPromptBacktestPick(bars, recDate, 4); ok {
		t.Error("样本不足时应返回 ok=false")
	}
	// 信号日无 K 线（停牌/非交易日）→ 跳过，不能用更早/更晚 K 线冒充
	if _, _, _, _, _, ok := calcPromptBacktestPick(bars, time.Date(2026, 1, 3, 0, 0, 0, 0, time.Local), 1); ok {
		t.Error("信号日无 K 线时应返回 ok=false")
	}
	// 开盘价无效 → 跳过
	bad := append([]data.KLineData{}, bars...)
	bad[2].Open = ""
	if _, _, _, _, _, ok := calcPromptBacktestPick(bad, recDate, 1); ok {
		t.Error("T+1 开盘价无效时应返回 ok=false")
	}
}

func TestPromptBacktestBenchmarkPct(t *testing.T) {
	bench := []data.KLineData{
		{Day: "2026-01-05", Open: "99.00", Close: "100.00"},
		{Day: "2026-01-06", Open: "101.00", Close: "102.00"},
		{Day: "2026-01-07", Open: "103.00", Close: "105.00"},
	}
	// 与个股同区间：1/6 开盘 101 买 → 1/7 收盘 105 卖
	got := promptBacktestBenchmarkPct(bench, "2026-01-06", "2026-01-07")
	want := (105.0 - 101.0) / 101.0 * 100
	if got < want-0.001 || got > want+0.001 {
		t.Errorf("基准收益 = %v, want %.4f", got, want)
	}
	if got := promptBacktestBenchmarkPct(bench, "2026-01-06", "2026-01-08"); got != 0 {
		t.Errorf("卖出日缺失时应返回 0，实际 %v", got)
	}
	if got := promptBacktestBenchmarkPct(nil, "2026-01-06", "2026-01-07"); got != 0 {
		t.Errorf("空基准 K 线应返回 0，实际 %v", got)
	}
}
