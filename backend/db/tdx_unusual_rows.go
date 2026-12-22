package db

import (
	"go-stock/backend/models"
	"time"
)

// 通达信异动事件：跨构建变体共享的结构体与 SQLite 侧维护函数。

// TdxUnusualProfileRow 个股画像窗口查询行（Go 侧聚合所需最小列集）
type TdxUnusualProfileRow struct {
	ChangeDate string
	ChangeTime string
	StockName  string
	TypeName   string
}

// TdxUnusualEventRow 明细分页查询行
type TdxUnusualEventRow struct {
	ChangeDate string
	ChangeTime string
	Market     int
	StockCode  string
	StockName  string
	TypeName   string
	Value      string
}

// ClearExpiredTdxUnusualEventsBatched 分批清理 SQLite 侧过期的异动事件（按行分批独立事务）。
// DuckDB 长期保留库不受影响；明细分页与个股画像在迁移就绪后从 DuckDB 回查任意历史。
// 保留 30 天：覆盖看板近 N 日窗口与多数回看需求，控制 SQLite 体积（实测日均约 7.5 万行）。
func ClearExpiredTdxUnusualEventsBatched(keepDays, batchSize int) (int64, error) {
	if keepDays < 1 {
		keepDays = 1
	}
	if batchSize <= 0 {
		batchSize = 20000
	}
	threshold := time.Now().AddDate(0, 0, -keepDays).Format("2006-01-02")
	var total int64
	for {
		res := Dao.Where("change_date < ?", threshold).
			Where("rowid IN (SELECT rowid FROM tdx_unusual_events WHERE change_date < ? LIMIT ?)", threshold, batchSize).
			Delete(&models.TdxUnusualEvent{})
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		if res.RowsAffected < int64(batchSize) {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	return total, nil
}
