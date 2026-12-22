package db

import (
	"go-stock/backend/models"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetStockOrderFlowCache 查询某只股票某交易日的订单流明细缓存。
// 返回按分钟升序的明细行与元数据；未命中时 rows/meta 均为 nil。
func GetStockOrderFlowCache(stockCode, tradeDate string) ([]models.StockOrderFlowCache, *models.StockOrderFlowCacheMeta, error) {
	var rows []models.StockOrderFlowCache
	err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
		Order("minute ASC").
		Find(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		// 无明细行时查元数据：可能是空结果负缓存
		var meta models.StockOrderFlowCacheMeta
		if err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).First(&meta).Error; err != nil {
			return nil, nil, nil
		}
		return nil, &meta, nil
	}
	var meta models.StockOrderFlowCacheMeta
	if err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).First(&meta).Error; err != nil {
		return nil, nil, nil
	}
	return rows, &meta, nil
}

// GetStockOrderFlowCacheAuto 统一读取入口：DuckDB 激活时优先读（未命中/失败回退 SQLite），
// 覆盖存根平台、启用前存量数据与双写失败场景。返回语义与 GetStockOrderFlowCache 一致。
func GetStockOrderFlowCacheAuto(stockCode, tradeDate string) ([]models.StockOrderFlowCache, *models.StockOrderFlowCacheMeta, error) {
	if duckActive() {
		rows, meta, err := GetOrderFlowMinuteCache(stockCode, tradeDate)
		if err == nil && (rows != nil || meta != nil) {
			return rows, meta, nil
		}
	}
	return GetStockOrderFlowCache(stockCode, tradeDate)
}

// GetStockOrderFlowTickStatsAuto 动态大单阈值统计的统一入口：DuckDB 列存聚合
// （较 SQLite 快一个数量级），未激活或失败时回退 SQLite。
func GetStockOrderFlowTickStatsAuto(stockCode, beforeDate string, days int) (float64, int64, int, error) {
	if duckActive() {
		amount, ticks, dayCount, err := GetOrderFlowTickStats(stockCode, beforeDate, days)
		if err == nil && dayCount > 0 {
			return amount, ticks, dayCount, nil
		}
		// DuckDB 无历史数据（新装/刚启用）：回退 SQLite（存量数据仍在）
	}
	return GetStockOrderFlowTickStats(stockCode, beforeDate, days)
}

// GetStockOrderFlowTickStats 统计某只股票在 beforeDate 之前最近 N 个有数据交易日的
// 总成交额与总成交笔数（用于动态大单阈值：近20日均单笔成交额 = Σamount / ΣtickCount）。
// 返回值：总金额（元）、总笔数、参与统计的交易日天数。无数据时返回 0,0,0。
func GetStockOrderFlowTickStats(stockCode, beforeDate string, days int) (float64, int64, int, error) {
	var dates []string
	err := Dao.Model(&models.StockOrderFlowCacheMeta{}).
		Where("stock_code = ? AND trade_date < ? AND total_count > 0", stockCode, beforeDate).
		Order("trade_date DESC").
		Limit(days).
		Pluck("trade_date", &dates).Error
	if err != nil || len(dates) == 0 {
		return 0, 0, 0, err
	}
	var agg struct {
		Amount float64
		Ticks  int64
	}
	err = Dao.Model(&models.StockOrderFlowCache{}).
		Select("COALESCE(SUM(amount), 0) AS amount, COALESCE(SUM(tick_count), 0) AS ticks").
		Where("stock_code = ? AND trade_date IN ?", stockCode, dates).
		Scan(&agg).Error
	if err != nil {
		return 0, 0, 0, err
	}
	return agg.Amount, agg.Ticks, len(dates), nil
}

// SaveStockOrderFlowCache 写入/更新订单流明细缓存：先删旧行，再批量插入，最后 upsert 元数据。
// isEmpty=true 表示该股票该日无数据（负缓存，只有元数据没有明细行）。
// SQLite 主路径成功后同步双写 DuckDB（失败仅记日志，不影响主路径）。
func SaveStockOrderFlowCache(stockCode, tradeDate string, items []models.StockOrderFlowCache, isEmpty bool) error {
	err := Dao.Transaction(func(tx *gorm.DB) error {
		// 删除旧明细
		if err := tx.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
			Delete(&models.StockOrderFlowCache{}).Error; err != nil {
			return err
		}
		// 批量插入新明细（每批 1000 条）
		if len(items) > 0 {
			if err := tx.CreateInBatches(items, 1000).Error; err != nil {
				return err
			}
		}
		// upsert 元数据：利用 SQLite 的 ON CONFLICT DO UPDATE（uniqueIndex 命中时更新）
		meta := models.StockOrderFlowCacheMeta{
			StockCode:    stockCode,
			TradeDate:    tradeDate,
			LastSyncTime: time.Now(),
			TotalCount:   len(items),
			IsEmpty:      isEmpty,
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "stock_code"}, {Name: "trade_date"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"last_sync_time", "total_count", "is_empty", "updated_at",
			}),
		}).Create(&meta).Error
	})
	if err != nil {
		return err
	}
	// 双写 DuckDB（长期保留库；失败不影响 SQLite 主路径）
	if duckErr := SaveOrderFlowMinuteCache(stockCode, tradeDate, items, isEmpty); duckErr != nil {
		log.Printf("save orderflow minute cache to duckdb: %s %s %v", stockCode, tradeDate, duckErr)
	}
	return nil
}

// ClearExpiredStockOrderFlowCachesBatched 分批清理 SQLite 侧过期的订单流明细与
// 价位档缓存（明细+元数据）。DuckDB 为长期保留库不受影响；SQLite 侧保留天数与
// 逐笔缓存一致（1 天），历史读取由 GetXXXAuto 从 DuckDB 命中，无需重拉网络。
// 按行分批独立事务，避免大表 DELETE 长事务锁（模式同逐笔缓存清理）。
func ClearExpiredStockOrderFlowCachesBatched(keepDays, batchSize int) (int64, error) {
	if keepDays < 1 {
		keepDays = 1
	}
	if batchSize <= 0 {
		batchSize = 20000
	}
	threshold := time.Now().AddDate(0, 0, -keepDays).Format("2006-01-02")
	var total int64
	type entry struct {
		table string
		model any
	}
	for _, e := range []entry{
		{"stock_order_flow_cache", &models.StockOrderFlowCache{}},
		{"stock_order_flow_price_dist", &models.StockOrderFlowPriceDist{}},
	} {
		for {
			res := Dao.Where("trade_date < ?", threshold).
				Where("rowid IN (SELECT rowid FROM "+e.table+" WHERE trade_date < ? LIMIT ?)", threshold, batchSize).
				Delete(e.model)
			if res.Error != nil {
				return total, res.Error
			}
			total += res.RowsAffected
			if res.RowsAffected < int64(batchSize) {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
	}
	// 两类元数据表行数少，单事务直接清
	if err := Dao.Where("trade_date < ?", threshold).
		Delete(&models.StockOrderFlowCacheMeta{}).Error; err != nil {
		return total, err
	}
	if err := Dao.Where("trade_date < ?", threshold).
		Delete(&models.StockOrderFlowPriceDistMeta{}).Error; err != nil {
		return total, err
	}
	return total, nil
}
