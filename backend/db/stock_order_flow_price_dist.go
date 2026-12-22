package db

import (
	"go-stock/backend/models"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// GetStockOrderFlowPriceDistAuto 统一读取入口：DuckDB 激活时优先读（未命中/失败回退
// SQLite），返回语义与 GetStockOrderFlowPriceDist 一致。
func GetStockOrderFlowPriceDistAuto(stockCode, tradeDate string) ([]models.StockOrderFlowPriceDist, *models.StockOrderFlowPriceDistMeta, error) {
	if duckActive() {
		rows, meta, err := GetOrderFlowPriceDistCache(stockCode, tradeDate)
		if err == nil && (rows != nil || meta != nil) {
			return rows, meta, nil
		}
	}
	return GetStockOrderFlowPriceDist(stockCode, tradeDate)
}

// GetStockOrderFlowPriceDist 查询某股票某交易日的价位档分布缓存行（未命中返回 nil, nil）。
func GetStockOrderFlowPriceDist(stockCode, tradeDate string) ([]models.StockOrderFlowPriceDist, *models.StockOrderFlowPriceDistMeta, error) {
	var rows []models.StockOrderFlowPriceDist
	err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
		Order("price ASC").
		Find(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	if len(rows) == 0 {
		var meta models.StockOrderFlowPriceDistMeta
		if err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).First(&meta).Error; err != nil {
			return nil, nil, nil
		}
		return nil, &meta, nil
	}
	var meta models.StockOrderFlowPriceDistMeta
	if err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).First(&meta).Error; err != nil {
		return nil, nil, nil
	}
	return rows, &meta, nil
}

// SaveStockOrderFlowPriceDist 写入/更新价位档分布缓存：事务内删旧插新 + 元数据 upsert。
// isEmpty=true 表示该股票该日无逐笔数据（负缓存，只有元数据没有明细行）。
// SQLite 主路径成功后同步双写 DuckDB（失败仅记日志，不影响主路径）。
func SaveStockOrderFlowPriceDist(stockCode, tradeDate string, items []models.StockOrderFlowPriceDist, isEmpty bool) error {
	err := Dao.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
			Delete(&models.StockOrderFlowPriceDist{}).Error; err != nil {
			return err
		}
		if len(items) > 0 {
			if err := tx.CreateInBatches(items, 1000).Error; err != nil {
				return err
			}
		}
		meta := models.StockOrderFlowPriceDistMeta{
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
	if duckErr := SaveOrderFlowPriceDistCache(stockCode, tradeDate, items, isEmpty); duckErr != nil {
		log.Printf("save orderflow price dist to duckdb: %s %s %v", stockCode, tradeDate, duckErr)
	}
	return nil
}
