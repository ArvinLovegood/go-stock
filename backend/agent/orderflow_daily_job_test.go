package agent

import (
	"testing"

	stockdata "go-stock/backend/data"
)

// TestIsDailyJobStock 验证盘后采集的标的过滤：仅 A 股正股，
// 排除指数（sh000xxx）、ETF/基金（sh5/sz15）、债券等非正股代码段。
func TestIsDailyJobStock(t *testing.T) {
	cases := []struct {
		code, market string
		want         bool
	}{
		{"600519", "SH", true},   // 贵州茅台
		{"688981", "SH", true},   // 科创板
		{"000001", "SZ", true},   // 平安银行
		{"300750", "SZ", true},   // 创业板
		{"430047", "BJ", true},   // 北交所
		{"920002", "BJ", true},   // 北交所新代码段
		{"000001", "SH", false},  // 上证指数
		{"399001", "SZ", false},  // 深证成指（SZ 市场但 39 开头）
		{"510300", "SH", false},  // ETF
		{"513100", "SH", false},  // 纳指 ETF
		{"110059", "SZ", false},  // 可转债
		{"204001", "SH", false},  // 国债回购
		{"00700", "HK", false},   // 港股（市场前缀不在白名单）
		{"AAPL", "US", false},    // 美股
		{"", "", false},          // 空值
	}
	for _, c := range cases {
		b := stockdata.TdxStockBasic{Code: c.code, Market: c.market}
		if got := isDailyJobStock(b); got != c.want {
			t.Errorf("isDailyJobStock(%s, %s) = %v, want %v", c.code, c.market, got, c.want)
		}
	}
}

// TestOrderFlowCodeKey 验证代码归一化与订单流缓存口径一致。
func TestOrderFlowCodeKey(t *testing.T) {
	cases := map[string]string{
		"sh600519":  "600519",
		"600519.SH": "600519",
		"600519":    "600519",
		"sz000001":  "000001",
	}
	for in, want := range cases {
		if got := orderFlowCodeKey(in); got != want {
			t.Errorf("orderFlowCodeKey(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestStockBoardOfCode 验证板块归类口径（沪60/深00=主板，深30=创业板，沪68=科创板，北交所=43/83/87/88/92）。
func TestStockBoardOfCode(t *testing.T) {
	cases := map[string]string{
		"600519": "主板",   // 贵州茅台
		"000001": "主板",   // 平安银行
		"002594": "主板",   // 比亚迪（中小板并入主板）
		"300750": "创业板", // 宁德时代
		"688981": "科创板", // 中芯国际
		"430047": "北交所",
		"830799": "北交所",
		"920002": "北交所",
	}
	for code, want := range cases {
		if got := stockBoardOfCode(code); got != want {
			t.Errorf("stockBoardOfCode(%q) = %q, want %q", code, got, want)
		}
	}
}

// TestOrderFlowBoardsMatch 验证板块过滤匹配（market 精确判定 + 空列表=全部 + 代码前缀回退）。
func TestOrderFlowBoardsMatch(t *testing.T) {
	if !orderFlowBoardsMatch("SH", "600519", nil) {
		t.Fatal("空板块列表应匹配全部")
	}
	if !orderFlowBoardsMatch("SH", "600519", []string{"主板"}) ||
		orderFlowBoardsMatch("SH", "600519", []string{"创业板"}) {
		t.Fatal("主板过滤结果错误")
	}
	if !orderFlowBoardsMatch("SZ", "300750", []string{"创业板"}) ||
		!orderFlowBoardsMatch("SH", "688981", []string{"科创板"}) ||
		!orderFlowBoardsMatch("BJ", "430047", []string{"北交所"}) {
		t.Fatal("板块过滤（market 判定）错误")
	}
	// 无 market 时回退 6 位代码前缀判定
	if !orderFlowBoardsMatch("", "600519", []string{"主板"}) ||
		!orderFlowBoardsMatch("", "300750", []string{"创业板"}) ||
		!orderFlowBoardsMatch("", "688981", []string{"科创板"}) ||
		!orderFlowBoardsMatch("", "920002", []string{"北交所"}) {
		t.Fatal("板块过滤（代码前缀回退）错误")
	}
}

// TestNormalizeOrderFlowBoards 验证非法板块剔除与全选归一。
func TestNormalizeOrderFlowBoards(t *testing.T) {
	if normalizeOrderFlowBoards(nil) != nil {
		t.Fatal("空入参应为 nil（全部板块）")
	}
	if got := normalizeOrderFlowBoards([]string{"主板", "乱写的", "创业板"}); len(got) != 2 {
		t.Fatalf("非法板块应被剔除, got %v", got)
	}
	if got := normalizeOrderFlowBoards([]string{"主板", "创业板", "科创板", "北交所"}); got != nil {
		t.Fatalf("全选应归一为 nil（全部板块）, got %v", got)
	}
}
