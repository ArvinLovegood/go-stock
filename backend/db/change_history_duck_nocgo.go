//go:build !cgo || (windows && arm64)

package db

import (
	"go-stock/backend/models"
)

// 股票异动历史 DuckDB 存根：未启用平台统计继续走 SQLite，行为与迁移前一致。
// 统计函数返回 errDuckDBUnavailable（service 层 ChangeHistoryDuckReady=false 不会走到，
// 定义仅为满足跨平台编译）。

func ChangeHistoryDuckReady() bool {
	return false
}

func CountChangeHistoryDuck() (int64, error) {
	return 0, errDuckDBUnavailable
}

func SaveChangeHistoryBatch(items []models.StockChangeHistory) error {
	return errDuckDBUnavailable
}

func MigrateChangeHistoryToDuck() {}

func GetChangeHistoryDailyStats(startDate string) ([]ChangeHistoryDailyStatRow, error) {
	return nil, errDuckDBUnavailable
}

func GetChangeHistoryLimitDaily(startDate string) ([]ChangeHistoryDailyStatRow, error) {
	return nil, errDuckDBUnavailable
}

func GetChangeHistoryTypeDailyStats(startDate string) ([]ChangeHistoryTypeStatRow, error) {
	return nil, errDuckDBUnavailable
}

func GetChangeHistoryStockRank(startDate string, topN int) ([]ChangeHistoryRankRow, error) {
	return nil, errDuckDBUnavailable
}

func GetChangeHistoryRank(startDate, groupCol string, topN int) ([]ChangeHistoryRankRow, error) {
	return nil, errDuckDBUnavailable
}

func GetChangeHistoryConceptAgg(startDate string) ([]ChangeHistoryConceptAggRow, error) {
	return nil, errDuckDBUnavailable
}

func GetChangeHistoryDimensionDaily(dimension, name, startDate string) ([]ChangeHistoryDailyStatRow, error) {
	return nil, errDuckDBUnavailable
}

func GetChangeHistoryTypeStatsByDate(date string) ([]ChangeHistoryTypeStatRow, error) {
	return nil, errDuckDBUnavailable
}
