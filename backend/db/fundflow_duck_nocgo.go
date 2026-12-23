//go:build !cgo || (windows && arm64)

package db

// 板块/概念资金流快照 DuckDB 存根：未启用平台读取走 SQLite，行为与迁移前一致。

func FundFlowDuckReady() bool {
	return false
}

func SaveFundFlowSnapshots(kind string, items []FundFlowSnapshot) error {
	return errDuckDBUnavailable
}

func MigrateFundFlowToDuck() {}

func GetFundFlowCurve(kind, code string, limit int) ([]FundFlowPoint, error) {
	return nil, errDuckDBUnavailable
}

func GetFundFlowCurveByDate(kind, code, date string) ([]FundFlowPoint, error) {
	return nil, errDuckDBUnavailable
}

func GetFundFlowLatestRank(kind, direction string, topN int) ([]FundFlowSnapshot, error) {
	return nil, errDuckDBUnavailable
}

func GetFundFlowRankByDate(kind, date, direction string, topN int) ([]FundFlowSnapshot, error) {
	return nil, errDuckDBUnavailable
}
