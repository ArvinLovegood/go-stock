package tdx

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/models"
)

// setupProfileDB 建一个临时库并只迁移 tdx_unusual_events，避免碰真实数据。
func setupProfileDB(t *testing.T) {
	t.Helper()
	dir, err := os.MkdirTemp("", "tdx-profile-test-")
	if err != nil {
		t.Fatalf("temp dir: %v", err)
	}
	db.Init(filepath.ToSlash(filepath.Join(dir, "test.db")))
	if err := db.Dao.AutoMigrate(&models.TdxUnusualEvent{}); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		db.Dao.Where("stock_code = ?", "603986").Delete(&models.TdxUnusualEvent{})
	})
}

// seedProfileEvents 造一组可控异动：3 天，含利好/利空/中性，且中间空一天用于验证补零。
func seedProfileEvents(t *testing.T) {
	t.Helper()
	today := time.Now().In(TdxShanghaiTimezone)
	rows := []models.TdxUnusualEvent{
		// 今天：2 利好 1 利空
		{ChangeDate: today.Format("2006-01-02"), ChangeTime: "09:35:00", Market: 1,
			StockCode: "603986", StockName: "兆易创新", TypeName: "大单托盘"},
		{ChangeDate: today.Format("2006-01-02"), ChangeTime: "10:12:00", Market: 1,
			StockCode: "603986", StockName: "兆易创新", TypeName: "加速拉升"},
		{ChangeDate: today.Format("2006-01-02"), ChangeTime: "14:20:00", Market: 1,
			StockCode: "603986", StockName: "兆易创新", TypeName: "高台跳水"},
		// 昨天：1 利空 1 中性
		{ChangeDate: today.AddDate(0, 0, -1).Format("2006-01-02"), ChangeTime: "10:00:00", Market: 1,
			StockCode: "603986", StockName: "兆易创新", TypeName: "大笔卖出"},
		{ChangeDate: today.AddDate(0, 0, -1).Format("2006-01-02"), ChangeTime: "13:30:00", Market: 1,
			StockCode: "603986", StockName: "兆易创新", TypeName: "区间放量"},
		// 三天前：1 利好（中间隔一天无数据，用于验证补零）
		{ChangeDate: today.AddDate(0, 0, -3).Format("2006-01-02"), ChangeTime: "11:00:00", Market: 1,
			StockCode: "603986", StockName: "兆易创新", TypeName: "封涨停"},
	}
	for i := range rows {
		if err := db.Dao.Create(&rows[i]).Error; err != nil {
			t.Fatalf("seed %d: %v", i, err)
		}
	}
}

func TestGetTdxUnusualStockProfile(t *testing.T) {
	setupProfileDB(t)
	seedProfileEvents(t)

	p := GetTdxUnusualStockProfile("603986", 5)
	if p == nil {
		t.Fatal("profile is nil")
	}
	// 2 利好(大单托盘+加速拉升) + 1 利空(高台跳水) + 1 利空(大笔卖出) + 1 中性 + 1 利好(封涨停)
	if p.Total != 6 {
		t.Fatalf("total = %d, want 6", p.Total)
	}
	if p.Bull != 3 {
		t.Fatalf("bull = %d, want 3", p.Bull)
	}
	if p.Bear != 2 {
		t.Fatalf("bear = %d, want 2", p.Bear)
	}
	if p.Neutral != 1 {
		t.Fatalf("neutral = %d, want 1", p.Neutral)
	}
	if p.StockName != "兆易创新" {
		t.Fatalf("stockName = %q", p.StockName)
	}
	// 净多空 = (3-2)/6 = 0.1667 → 多空均衡、弱
	if p.NetScore < 0.1 || p.NetScore > 0.25 {
		t.Fatalf("netScore = %v, want ~0.17", p.NetScore)
	}
	if p.Direction != "多空均衡" {
		t.Fatalf("direction = %q, want 多空均衡", p.Direction)
	}
	// 窗口 5 天必须补齐 5 个点（中间空的一天记 0）
	if len(p.Trend) != 5 {
		t.Fatalf("trend len = %d, want 5", len(p.Trend))
	}
	for _, d := range p.Trend {
		if d.Date == "" {
			t.Fatal("trend has empty date")
		}
	}
	// 今天有 3 条，昨天 2 条
	if p.Trend[4].Total != 3 {
		t.Fatalf("today total = %d, want 3", p.Trend[4].Total)
	}
	if p.Trend[3].Total != 2 {
		t.Fatalf("yesterday total = %d, want 2", p.Trend[3].Total)
	}
	// 类型分布降序：最高频应是各 1 次，故只验证数量与 TopType 非空
	if len(p.Types) != 6 {
		t.Fatalf("types len = %d, want 6", len(p.Types))
	}
	if p.TopType == "" {
		t.Fatal("topType empty")
	}
	// 连续天数：今天、昨天都有 → 2
	if p.ConsecutiveDays != 2 {
		t.Fatalf("consecutiveDays = %d, want 2", p.ConsecutiveDays)
	}
	if p.ActiveDays != 3 {
		t.Fatalf("activeDays = %d, want 3", p.ActiveDays)
	}
}

func TestGetTdxUnusualStockProfileEmpty(t *testing.T) {
	setupProfileDB(t)
	// 不造数据，应返回带方向=无异动的空画像而不是 nil
	p := GetTdxUnusualStockProfile("603986", 5)
	if p == nil {
		t.Fatal("profile should not be nil for known code with no events")
	}
	if p.Total != 0 {
		t.Fatalf("total = %d, want 0", p.Total)
	}
	if p.Direction != "无异动" {
		t.Fatalf("direction = %q, want 无异动", p.Direction)
	}
	if len(p.Trend) != 0 {
		t.Fatalf("trend should be empty, got %d", len(p.Trend))
	}
}

// 带市场前缀/后缀的代码应被归一化到 6 位裸码，否则查不到数据。
func TestGetTdxUnusualStockProfileCodeNormalize(t *testing.T) {
	setupProfileDB(t)
	seedProfileEvents(t)

	for _, in := range []string{"603986", "sh603986", "603986.SH"} {
		p := GetTdxUnusualStockProfile(in, 5)
		if p == nil {
			t.Fatalf("%s: nil profile", in)
		}
		if p.Total != 6 {
			t.Fatalf("%s: total = %d, want 6", in, p.Total)
		}
		if p.StockCode != "603986" {
			t.Fatalf("%s: stockCode = %q, want 603986", in, p.StockCode)
		}
	}
}

// days 越界应被夹到合法范围，避免一次拉全表。
func TestGetTdxUnusualStockProfileDaysClamp(t *testing.T) {
	setupProfileDB(t)
	seedProfileEvents(t)
	for _, d := range []int{0, -5, 999} {
		p := GetTdxUnusualStockProfile("603986", d)
		if p == nil {
			t.Fatalf("days=%d: nil", d)
		}
		if p.Days > 120 {
			t.Fatalf("days=%d not clamped, got Days=%d", d, p.Days)
		}
		if p.Days < 1 {
			t.Fatalf("days=%d not clamped, got Days=%d", d, p.Days)
		}
	}
}

// 防回归：个股画像与看板必须用同一套多空判定，否则数字对不上。
func TestTrendKeywordConsistency(t *testing.T) {
	cases := map[string]int{
		"大单托盘": 1, "加速拉升": 1, "封涨停": 1,
		"高台跳水": -1, "大笔卖出": -1, "封跌停": -1,
		"区间放量": 0, "": 0,
	}
	for name, want := range cases {
		if got := TdxUnusualTrend(name); got != want {
			t.Errorf("TdxUnusualTrend(%q) = %d, want %d", name, got, want)
		}
	}
	fmt.Fprintln(os.Stderr, "trend 判定口径一致")
}
