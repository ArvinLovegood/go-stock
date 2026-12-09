package tdx

import "testing"

// 锁定本次修正：这些类型早期被子串匹配误判/漏判，容易在后续维护中回归。
func TestTrendExactTableFixes(t *testing.T) {
	cases := []struct {
		name string
		want int
		why  string
	}{
		// 方向判反的修正
		{"打开涨停", -1, "封板被砸开，子串「涨停」会误判成利好"},
		{"封涨大减", -1, "封单锐减，封板将失守"},
		{"封跌大减", 1, "跌停封单锐减，抛压减弱"},
		// 漏判的修正
		{"盘中强势", 1, "value 均值 +6.23%，原判中性"},
		{"盘中弱势", -1, "value 均值 -5.66%，原判中性"},
		{"撑杆跳高", 1, "value 均值 +2.17%"},
		{"区间放量涨", 1, "子串「放量涨」不含「上涨」，原匹配不到"},
		{"区间放量跌", -1, "同上"},
		{"单笔冲涨", 1, "原判中性"},
		{"单笔冲跌", -1, "原判中性"},
		{"尾盘打压", -1, "原判中性"},
		// 应保持中性
		{"区间放量平", 0, "只有量能异动，无方向"},
		{"尾盘对倒", 0, "主力自买自卖"},
		{"竞价试买", 0, "竞价试单，方向取决于开盘后"},
		// 原本就正确，防止改坏
		{"主力买入", 1, ""},
		{"主力卖出", -1, ""},
		{"急速拉升", 1, ""},
		{"急速下跌", -1, ""},
		{"封涨停板", 1, ""},
		{"封跌停板", -1, ""},
		{"打开跌停", 1, ""},
		{"高位回落", -1, ""},
	}
	for _, c := range cases {
		if got := TdxUnusualTrend(c.name); got != c.want {
			t.Errorf("TdxUnusualTrend(%q) = %d, want %d  // %s", c.name, got, c.want, c.why)
		}
	}
}

// 未知类型走关键词兜底，不应全部掉进中性。
func TestTrendKeywordFallback(t *testing.T) {
	cases := map[string]int{
		"超大单净流入": 1,
		"超大单净流出": -1,
		"某新类型拉升": 1,
		"某新类型跳水": -1,
		"完全未知类型": 0,
	}
	for name, want := range cases {
		if got := TdxUnusualTrend(name); got != want {
			t.Errorf("TdxUnusualTrend(%q) = %d, want %d", name, got, want)
		}
	}
}

// 反转语义优先：字面含「涨停/跌停」但实际方向相反的新类型，不能被关键词规则判反。
func TestTrendReversalPhrases(t *testing.T) {
	cases := map[string]int{
		"涨停开板": -1, // 字面含涨停，实为封板被打开
		"打开涨停": -1,
		"某股炸板": -1,
		"跌停开板": 1, // 字面含跌停，实为抛压释放
		"跌停打开": 1,
		"跌停反弹": 1,
		"封涨大减": -1,
		"封跌大减": 1,
		// 下面这些是「真·方向词」，不能被反转规则误伤
		"涨停":   1,
		"跌停":   -1,
		"封涨停板": 1,
		"封跌停板": -1,
	}
	for name, want := range cases {
		if got := TdxUnusualTrend(name); got != want {
			t.Errorf("TdxUnusualTrend(%q) = %d, want %d", name, got, want)
		}
	}
}

// 长词优先：泛词不应抢在专指词前面命中。
func TestTrendLongestKeywordWins(t *testing.T) {
	// 「封涨停板」同时含「封涨停」「涨停」，应判利好（两者都是利好，此处验证不 panic 且方向正确）
	if got := TdxUnusualTrend("封涨停板"); got != 1 {
		t.Errorf("封涨停板 = %d, want 1", got)
	}
	// 「超大单净流入」含「净流入」，应利好
	if got := TdxUnusualTrend("超大单净流入"); got != 1 {
		t.Errorf("超大单净流入 = %d, want 1", got)
	}
}
