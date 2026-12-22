//go:build !cgo || (windows && arm64)

package db

import (
	"go-stock/backend/models"
)

// 通达信异动事件 DuckDB 存根：未启用平台明细分页/画像走 SQLite，行为与迁移前一致。

func TdxUnusualDuckReady() bool {
	return false
}

func SaveTdxUnusualEventsBatch(items []models.TdxUnusualEvent) error {
	return errDuckDBUnavailable
}

func MigrateTdxUnusualEventsToDuck() {}

func GetTdxUnusualProfileRows(stockCode, startDate, endDate string) ([]TdxUnusualProfileRow, error) {
	return nil, errDuckDBUnavailable
}

func QueryTdxUnusualEventsPageDuck(page, pageSize int, stockCode, stockName string, typeNames []string, market int, startDate, endDate string) ([]TdxUnusualEventRow, int64, error) {
	return nil, 0, errDuckDBUnavailable
}
