package db

import (
	"go-stock/backend/models"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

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
func SaveStockOrderFlowPriceDist(stockCode, tradeDate string, items []models.StockOrderFlowPriceDist, isEmpty bool) error {
	return Dao.Transaction(func(tx *gorm.DB) error {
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
}
