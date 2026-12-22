package db

import (
	"go-stock/backend/models"
	"log"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// 缓存有效期：交易时段内 5 分钟，避免频繁请求 gotdx 接口
const TransactionCacheTTL = 5 * time.Minute

// GetStockTransactionCacheMeta 查询某只股票某日的缓存元数据。
func GetStockTransactionCacheMeta(stockCode, tradeDate string) (*models.StockTransactionCacheMeta, error) {
	var meta models.StockTransactionCacheMeta
	err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).First(&meta).Error
	if err != nil {
		return nil, err
	}
	return &meta, nil
}

// IsTransactionCacheExpired 判断缓存是否过期。
// 历史日期（早于今天）的逐笔成交是不可变数据，一旦写入永不过期——旧逻辑对历史日期
// 也按 5 分钟 TTL 过期重拉，每次过期触发 delete+insert 全量重写数万笔，是逐笔缓存
// rowid 暴涨（实测 2.3 亿）与 WAL 膨胀的主要推手之一。历史缓存由清理任务按保留期删除。
// 当日数据仍在变化，维持 TTL 过期以保订单流/价格分布的时效。
func IsTransactionCacheExpired(meta *models.StockTransactionCacheMeta) bool {
	if meta == nil {
		return true
	}
	if meta.TradeDate != "" && meta.TradeDate < time.Now().Format("2006-01-02") {
		return false
	}
	return time.Since(meta.LastSyncTime) > TransactionCacheTTL
}

// GetStockTransactionCache 查询某只股票某日的全部分笔成交缓存（按时间、序号升序）。
func GetStockTransactionCache(stockCode, tradeDate string) ([]models.StockTransactionCache, error) {
	var list []models.StockTransactionCache
	err := Dao.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
		Order("trade_time ASC, seq ASC").
		Find(&list).Error
	if err != nil {
		return nil, err
	}
	return list, nil
}

// GetStockTransactionCacheAuto 统一读取入口（Phase 3 读取切换）：
// DuckDB 已激活时优先读 DuckDB（列存聚合性能 15-21x），未命中或读取失败时
// 回退 SQLite——覆盖未启用 DuckDB 的平台（存根构建）、启用前写入的存量数据、
// 以及个别双写失败场景。调用方无感知，读取永远可用。
func GetStockTransactionCacheAuto(stockCode, tradeDate string) ([]models.StockTransactionCache, error) {
	if duckActive() {
		items, err := GetOrderFlowTransactionCache(stockCode, tradeDate)
		if err == nil && len(items) > 0 {
			log.Printf("orderflow duckdb cache hit: %s %s, count=%d", stockCode, tradeDate, len(items))
			return items, nil
		}
		// 未命中/失败不视为错误：静默回退 SQLite，保证读取高可用
	}
	return GetStockTransactionCache(stockCode, tradeDate)
}

// SaveStockTransactionCache 批量写入分笔成交缓存，并更新元数据。
// 先删除该股票当日旧缓存，再批量插入新数据，最后 upsert 元数据。
// Phase 2 双写：SQLite 成功后异步补写 DuckDB 订单流库（Phase 3 切换读取），
// DuckDB 失败仅记日志不阻断主路径。
func SaveStockTransactionCache(stockCode, tradeDate string, items []models.StockTransactionCache) error {
	if len(items) == 0 {
		return nil
	}
	err := Dao.Transaction(func(tx *gorm.DB) error {
		// 删除旧缓存
		if err := tx.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
			Delete(&models.StockTransactionCache{}).Error; err != nil {
			return err
		}
		// 批量插入（每批 1000 条）
		if err := tx.CreateInBatches(items, 1000).Error; err != nil {
			return err
		}
		// upsert 元数据：利用 SQLite 的 ON CONFLICT DO UPDATE（uniqueIndex 命中时更新）
		meta := models.StockTransactionCacheMeta{
			StockCode:    stockCode,
			TradeDate:    tradeDate,
			LastSyncTime: time.Now(),
			TotalCount:   len(items),
		}
		return tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "stock_code"}, {Name: "trade_date"}},
			DoUpdates: clause.AssignmentColumns([]string{
				"last_sync_time", "total_count", "updated_at",
			}),
		}).Create(&meta).Error
	})
	if err != nil {
		return err
	}
	// 双写 DuckDB：失败仅记日志，下次 TTL 过期重拉时会整体重写补齐
	if duckErr := SaveOrderFlowTransactionCache(stockCode, tradeDate, items); duckErr != nil {
		log.Printf("save orderflow duckdb cache %s %s: %v", stockCode, tradeDate, duckErr)
	}
	return nil
}

// ClearStockTransactionCache 清除某只股票某日的缓存（含明细和元数据），并同步清除 DuckDB 侧。
func ClearStockTransactionCache(stockCode, tradeDate string) error {
	if err := Dao.Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
			Delete(&models.StockTransactionCache{}).Error; err != nil {
			return err
		}
		return tx.Where("stock_code = ? AND trade_date = ?", stockCode, tradeDate).
			Delete(&models.StockTransactionCacheMeta{}).Error
	}); err != nil {
		return err
	}
	// 双写同步删除：失败仅记日志，不阻断 SQLite 主路径
	if err := DeleteOrderFlowTransactionCache(stockCode, tradeDate); err != nil {
		log.Printf("delete orderflow duckdb cache %s %s: %v", stockCode, tradeDate, err)
	}
	return nil
}

// ClearExpiredStockTransactionCache 清理过期缓存（保留最近 1 天，避免数据库无限增长）。
// 兼容保留：内部已改走分批实现，避免亿级行表上的单事务长锁。
func ClearExpiredStockTransactionCache() error {
	_, err := ClearExpiredStockTransactionCacheBatched(1, 50000)
	return err
}

// ClearExpiredStockTransactionCacheBatched 分批清理过期逐笔成交缓存。
//
// 背景：stock_transaction_cache 运行数月可达亿级行（实测 2.3 亿行、库 19.7GB），
// 旧实现把全量 DELETE 放在单事务里，一次要重建数千万条索引并长期独占写锁，
// 造成交易时段其它写入连锁 SQLITE_BUSY，且 WAL 无法 checkpoint（实测膨胀到 7GB+）。
// 故按 trade_date 索引 + rowid 分页，每批独立提交，批间主动让出写锁窗口；
// 各批失败不影响已完成批次，下次周期任务继续清理。
func ClearExpiredStockTransactionCacheBatched(keepDays, batchSize int) (int64, error) {
	if keepDays < 1 {
		keepDays = 1
	}
	if batchSize <= 0 {
		batchSize = 50000
	}
	threshold := time.Now().AddDate(0, 0, -keepDays).Format("2006-01-02")
	var total int64
	for {
		// rowid 分页子查询走 trade_date 索引，每批独立事务，锁持有时间毫秒级
		res := Dao.Where("trade_date < ?", threshold).
			Where("rowid IN (SELECT rowid FROM stock_transaction_cache WHERE trade_date < ? LIMIT ?)", threshold, batchSize).
			Delete(&models.StockTransactionCache{})
		if res.Error != nil {
			return total, res.Error
		}
		total += res.RowsAffected
		if res.RowsAffected < int64(batchSize) {
			break
		}
		// 让出写锁窗口：其它写入者（行情快照、资金流、任务状态）得以穿插提交
		time.Sleep(200 * time.Millisecond)
	}
	if err := Dao.Where("trade_date < ?", threshold).
		Delete(&models.StockTransactionCacheMeta{}).Error; err != nil {
		return total, err
	}
	return total, nil
}
