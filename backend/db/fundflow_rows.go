package db

// FundFlowSnapshot 板块/概念资金流快照行（DuckDB fund_flow_snapshots 的写入与读取结构）。
// models.BKFundFlow 与 models.ConceptFundFlow 字段完全相同但类型不同，db 层用统一结构承载，
// kind（"bk"/"concept"）作为函数参数区分，service/API 层负责转换回各自模型。
type FundFlowSnapshot struct {
	Code      string
	Name      string
	NetInflow int64
	SnapTime  string // "YYYY-MM-DD HH:MM:SS"，与 SQLite 侧 gorm 列 snap_time 一致
}

// FundFlowPoint 资金流曲线数据点（与 models.BKFundFlowPoint / models.ConceptFundFlowPoint 字段一致）。
type FundFlowPoint struct {
	SnapTime  string
	NetInflow int64
}
