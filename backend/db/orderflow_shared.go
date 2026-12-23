package db

// orderflow_shared.go — 无构建标签约束的订单流共享助手（cgo/nocgo 两侧共用）。

import (
	"path/filepath"

	"go-stock/backend/apppath"
)

// OrderFlowDataDir 返回订单流数据根目录（orderflow.duckdb 所在目录，
// 与 SQLite 库同目录；未初始化 SQLite 时回退 apppath 默认数据目录）。
// 供订单流日报报告等派生产物落盘使用。
func OrderFlowDataDir() string {
	if dbFilePath != "" {
		return filepath.ToSlash(filepath.Dir(dbFilePath))
	}
	return filepath.ToSlash(filepath.Dir(apppath.File("orderflow.duckdb")))
}
