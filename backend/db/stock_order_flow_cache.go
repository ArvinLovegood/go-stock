package db

import (
	"go-stock/backend/models"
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
func SaveStockOrderFlowCache(stockCode, tradeDate string, items []models.StockOrderFlowCache, isEmpty bool) error {
	return Dao.Transaction(func(tx *gorm.DB) error {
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
}
