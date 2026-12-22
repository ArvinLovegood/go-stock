package db

// 股票异动历史 DuckDB 统计查询的行结构（跨构建变体共享：
// service 层引用的函数签名在 cgo/nocgo 两个变体中都必须可编译）。

// ChangeHistoryDailyStatRow 日维度聚合统计行
type ChangeHistoryDailyStatRow struct {
	ChangeDate string
	TotalCount int64
	UpCount    int64
	DownCount  int64
}

// ChangeHistoryTypeStatRow 类型维度统计行（含按日+类型聚合的日期字段）
type ChangeHistoryTypeStatRow struct {
	ChangeDate string
	TypeName   string
	Count      int64
	UpCount    int64
	DownCount  int64
}

// ChangeHistoryRankRow 排行聚合行（个股/行业共用）
type ChangeHistoryRankRow struct {
	Name     string
	Code     string
	TotalCnt int64
	UpCnt    int64
	DownCnt  int64
}

// ChangeHistoryConceptAggRow 概念聚合行（concept 字段为多值串，Go 侧拆分累加）
type ChangeHistoryConceptAggRow struct {
	Concept   string
	Count     int64
	UpCount   int64
	DownCount int64
}
