package data

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

// 回归：「今日首次异动股票」在真实数据分布下恒为空的问题。
// 真实分布：老股当日异动次数高（Top 200 门槛 ≥20 次），首次异动股次数普遍偏低（均值约 2 次）。
// 旧实现先按今日次数取 Top 200 再过滤历史出现过，导致首次异动股全部被截断、结果恒为空。
func TestTdxUnusualDashboardNewActiveRepro(t *testing.T) {
	dao, err := gorm.Open(sqlite.New(sqlite.Config{
		DriverName: "sqlite", DSN: filepath.Join(t.TempDir(), "stats.db"),
	}), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	old := db.Dao
	db.Dao = dao
	sqlDB, err := dao.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		db.Dao = old
		_ = sqlDB.Close()
	})
	if err := dao.AutoMigrate(&models.TdxUnusualEvent{}); err != nil {
		t.Fatal(err)
	}

	today := time.Now().In(TdxShanghaiTimezone).Format("2006-01-02")
	yesterday := time.Now().In(TdxShanghaiTimezone).AddDate(0, 0, -1).Format("2006-01-02")

	events := make([]models.TdxUnusualEvent, 0, 1024)
	// 历史出现过：210 只老股，昨日各 1 次 + 今日各 25 次（全部进入今日 Top 200）
	for i := 0; i < 210; i++ {
		code := fmt.Sprintf("%06d", 600000+i)
		events = append(events, models.TdxUnusualEvent{
			ChangeDate: yesterday, ChangeTime: "09:35:00", Market: 1,
			StockCode: code, StockName: "老股" + code, TypeName: "主力买入",
		})
		for j := 0; j < 25; j++ {
			events = append(events, models.TdxUnusualEvent{
				ChangeDate: today, ChangeTime: fmt.Sprintf("09:%02d:00", 30+j), Market: 1,
				StockCode: code, StockName: "老股" + code, TypeName: "主力买入",
			})
		}
	}
	// 今日首次异动：3 只新股，各 1~2 次（按旧实现会被 Top 200 截掉）
	newStocks := []string{"600900", "300750", "688981"}
	for i, code := range newStocks {
		for j := 0; j <= i%2; j++ {
			events = append(events, models.TdxUnusualEvent{
				ChangeDate: today, ChangeTime: fmt.Sprintf("09:%02d:00", 30+j), Market: 0,
				StockCode: code, StockName: "新股" + code, TypeName: "急速拉升",
			})
		}
	}
	if err := dao.CreateInBatches(&events, 500).Error; err != nil {
		t.Fatal(err)
	}

	d := GetTdxUnusualDashboard(10, 30)
	if len(d.NewActive) != len(newStocks) {
		t.Fatalf("expected %d new active stocks, got %d", len(newStocks), len(d.NewActive))
	}
	got := map[string]bool{}
	for _, item := range d.NewActive {
		got[item["stockCode"].(string)] = true
		if item["firstSeen"] == "" || item["types"] == "" {
			t.Fatalf("incomplete row: %+v", item)
		}
	}
	for _, code := range newStocks {
		if !got[code] {
			t.Fatalf("new stock %s missing from newActive: %+v", code, d.NewActive)
		}
	}
}
