//go:build !cgo || (windows && arm64)

package db

import (
	"errors"
	"go-stock/backend/models"
)

// 非 windows/amd64 构建或 CGO 禁用时的存根实现：duckdb-go 驱动依赖 CGO 且
// 预编译静态库当前仅可靠覆盖 windows/amd64（DuckDB 官方 MinGW 构建产物为
// Rtools42 GCC 10.x ABI：UCRT 运行时 + emutls libstdc++；其它平台/工具链组合
// 未经本地链接验证）。此时订单流双写降级为仅 SQLite 主路径，所有 DuckDB
// 操作返回统一错误并仅记日志。后续平台验证通过后逐步放开。

var errDuckDBUnavailable = errors.New("duckdb unavailable: built without cgo")

// duckActive 存根平台永远未激活：统一读取入口直接走 SQLite 回退。
func duckActive() bool {
	return false
}

func SaveOrderFlowTransactionCache(stockCode, tradeDate string, items []models.StockTransactionCache) error {
	return errDuckDBUnavailable
}

func GetOrderFlowTransactionCache(stockCode, tradeDate string) ([]models.StockTransactionCache, error) {
	return nil, errDuckDBUnavailable
}

func DeleteOrderFlowTransactionCache(stockCode, tradeDate string) error {
	return errDuckDBUnavailable
}

// HasOrderFlowTransactionCache 存根平台永远返回 false：历史日期缓存命中判断
// 直接走 SQLite meta / 网络重拉，行为与引入 DuckDB 之前一致。
func HasOrderFlowTransactionCache(stockCode, tradeDate string) bool {
	return false
}

func SaveOrderFlowMinuteCache(stockCode, tradeDate string, items []models.StockOrderFlowCache, isEmpty bool) error {
	return errDuckDBUnavailable
}

func GetOrderFlowMinuteCache(stockCode, tradeDate string) ([]models.StockOrderFlowCache, *models.StockOrderFlowCacheMeta, error) {
	return nil, nil, nil
}

func GetOrderFlowTickStats(stockCode, beforeDate string, days int) (float64, int64, int, error) {
	return 0, 0, 0, errDuckDBUnavailable
}

func SaveOrderFlowPriceDistCache(stockCode, tradeDate string, items []models.StockOrderFlowPriceDist, isEmpty bool) error {
	return errDuckDBUnavailable
}

func GetOrderFlowPriceDistCache(stockCode, tradeDate string) ([]models.StockOrderFlowPriceDist, *models.StockOrderFlowPriceDistMeta, error) {
	return nil, nil, nil
}

// ClearExpiredOrderFlowTransactionCache/CheckpointOrderFlowDB 返回 nil：
// 未启用 DuckDB 是预期状态而非错误，避免维护任务每小时间隔刷错误日志。
// （ClearExpiredOrderFlowTransactionCache 已随"长期保留不清空"策略移除）
func CheckpointOrderFlowDB() error {
	return nil
}

// StartupDuckWALReclaim 存根平台无 DuckDB 文件，无需回收。
func StartupDuckWALReclaim() {}

func CloseOrderFlowDB() {}
