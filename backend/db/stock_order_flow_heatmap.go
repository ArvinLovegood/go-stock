package db

import (
	"go-stock/backend/models"
	"sort"
)

// GetStockOrderFlowRecentDays 查询某股票最近 N 个有数据交易日的订单流明细行（按日期+分钟升序）。
// 供 Agent 订单流时段热力图工具使用：直接读本地缓存，不触发行情请求。
// 返回：明细行 + 参与统计的交易日列表（升序）。无数据时返回 nil, nil, nil。
func GetStockOrderFlowRecentDays(stockCode string, days int) ([]models.StockOrderFlowCache, []string, error) {
	var dates []string
	err := Dao.Model(&models.StockOrderFlowCacheMeta{}).
		Where("stock_code = ? AND total_count > 0", stockCode).
		Order("trade_date DESC").
		Limit(days).
		Pluck("trade_date", &dates).Error
	if err != nil || len(dates) == 0 {
		return nil, nil, err
	}
	sort.Strings(dates)
	var rows []models.StockOrderFlowCache
	err = Dao.Where("stock_code = ? AND trade_date IN ?", stockCode, dates).
		Order("trade_date ASC, minute ASC").
		Find(&rows).Error
	if err != nil {
		return nil, nil, err
	}
	return rows, dates, nil
}
