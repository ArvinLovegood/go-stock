//go:build cgo && !(windows && arm64)

package db

import (
	"fmt"
	"log"
	"strings"
	"sync/atomic"
)

// 板块/概念资金流快照（fund_flow_snapshots）DuckDB 迁移：追加型分钟级时序数据，
// 只增不改、按 (kind, code, snap_time) 查曲线/排名、随时间增长——与异动历史同模式。
// SQLite 侧保留 3 天（cleanHistoricalData 每日清理），DuckDB 长期保留全量历史，
// 曲线与"指定日期排名"可回看任意历史日期（AI 推荐回测归因依赖历史资金排名，
// 3 天保留窗口外的日期此前查不到数据）。

// fundFlowDuckReady 存量迁移完成标记：完成前读取接口回退 SQLite
// （避免升级当天 DuckDB 只有零星数据、读取切过去反而变空）。
var fundFlowDuckReady atomic.Bool

// FundFlowDuckReady 资金流存量迁移是否已完成（DuckDB 读取的前置条件）。
func FundFlowDuckReady() bool {
	return fundFlowDuckReady.Load()
}

// SaveFundFlowSnapshots 批量写入资金流快照到 DuckDB（NOT EXISTS 按 kind+code+snap_time
// 去重，防止同分钟重复快照；与存量迁移幂等重跑语义一致）。
func SaveFundFlowSnapshots(kind string, items []FundFlowSnapshot) error {
	if len(items) == 0 {
		return nil
	}
	conn, err := duckInstance()
	if err != nil {
		return err
	}
	duckWriteMu.Lock()
	defer duckWriteMu.Unlock()

	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("duckdb begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// VALUES 派生表 + NOT EXISTS 关联子查询去重（子查询走 (kind, code, snap_time) 索引）
	const batch = 500
	const insertPrefix = `INSERT INTO fund_flow_snapshots (kind, code, name, net_inflow, snap_time)
		SELECT v.c1, v.c2, v.c3, v.c4, v.c5 FROM (VALUES `
	const notExistsSuffix = `) AS v(c1,c2,c3,c4,c5)
		WHERE NOT EXISTS (SELECT 1 FROM fund_flow_snapshots t
			WHERE t.kind = v.c1 AND t.code = v.c2 AND t.snap_time = v.c5)`
	for start := 0; start < len(items); start += batch {
		end := min(start+batch, len(items))
		var sb strings.Builder
		sb.WriteString(insertPrefix)
		args := make([]any, 0, (end-start)*5)
		for i := start; i < end; i++ {
			if i > start {
				sb.WriteByte(',')
			}
			sb.WriteString("(?,?,?,?,?)")
			it := &items[i]
			args = append(args, kind, it.Code, it.Name, it.NetInflow, it.SnapTime)
		}
		sb.WriteString(notExistsSuffix)
		if _, err = tx.Exec(sb.String(), args...); err != nil {
			return fmt.Errorf("duckdb insert fund_flow batch [%d,%d): %w", start, end, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("duckdb commit: %w", err)
	}
	return nil
}

// MigrateFundFlowToDuck 存量迁移：把 SQLite 中未被清理的资金流快照分批迁入 DuckDB
// （NOT EXISTS 去重，可安全重复执行）。启动时后台执行，完成后置 ready 标记。
func MigrateFundFlowToDuck() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("fund flow migrate panic: %v", r)
		}
	}()
	if !duckActive() {
		return // 从未写入订单流数据 → DuckDB 未启用，读取继续走 SQLite
	}
	migrateOne := func(kind, table string) bool {
		var total int64
		const pageSize = 10000
		// SQLite 侧每日凌晨清理 3 天前数据，迁移期间（分钟级）不会删到在读窗口，
		// 按 id 顺序 Offset 稳定前进
		for offset := 0; ; offset += pageSize {
			var rows []FundFlowSnapshot
			err := Dao.Raw(`SELECT code, name, net_inflow, snap_time FROM `+table+
				` ORDER BY id ASC LIMIT ? OFFSET ?`, pageSize, offset).
				Scan(&rows).Error
			if err != nil {
				log.Printf("fund flow migrate read error (%s, offset=%d): %v", kind, offset, err)
				return false
			}
			if len(rows) == 0 {
				break
			}
			if err = SaveFundFlowSnapshots(kind, rows); err != nil {
				log.Printf("fund flow migrate write error (%s, offset=%d): %v", kind, offset, err)
				return false
			}
			total += int64(len(rows))
			log.Printf("fund flow migrate (%s): %d rows done", kind, total)
		}
		if total > 0 {
			log.Printf("fund flow migrate (%s) completed: %d rows total", kind, total)
		}
		return true
	}
	okBK := migrateOne("bk", "bk_fund_flow")
	okConcept := migrateOne("concept", "concept_fund_flow")
	if okBK && okConcept {
		fundFlowDuckReady.Store(true)
	}
}

// ===== 读取（DuckDB 版，返回行结构见 fundflow_rows.go，eastmoney 层转换到模型） =====

// GetFundFlowCurve 查询某板块/概念最近 limit 条快照（按时间升序返回）。
// 注意：SQLite 版实现为 ASC+LIMIT（3 天窗口下取到的是最旧一天的数据，与
// "默认最近240条（4小时）"的接口意图不符）；本函数修正为取最近 limit 条。
func GetFundFlowCurve(kind, code string, limit int) ([]FundFlowPoint, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	if limit <= 0 {
		limit = 240
	}
	rows, err := duckDB.Query(`SELECT snap_time, net_inflow FROM (
			SELECT snap_time, net_inflow FROM fund_flow_snapshots
			WHERE kind = ? AND code = ?
			ORDER BY snap_time DESC LIMIT ?) ORDER BY snap_time ASC`, kind, code, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []FundFlowPoint
	for rows.Next() {
		var p FundFlowPoint
		if err = rows.Scan(&p.SnapTime, &p.NetInflow); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// GetFundFlowCurveByDate 查询某板块/概念指定日期的快照（按时间升序）。
func GetFundFlowCurveByDate(kind, code, date string) ([]FundFlowPoint, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	rows, err := duckDB.Query(`SELECT snap_time, net_inflow FROM fund_flow_snapshots
		WHERE kind = ? AND code = ? AND snap_time LIKE ?||'%'
		ORDER BY snap_time ASC`, kind, code, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []FundFlowPoint
	for rows.Next() {
		var p FundFlowPoint
		if err = rows.Scan(&p.SnapTime, &p.NetInflow); err != nil {
			return nil, err
		}
		list = append(list, p)
	}
	return list, rows.Err()
}

// GetFundFlowLatestRank 最新一次快照的板块/概念资金排名。
// direction: "inflow" 净流入降序（仅>0）；"outflow" 净流入升序（仅<0）；"" 不过滤（按降序）。
func GetFundFlowLatestRank(kind, direction string, topN int) ([]FundFlowSnapshot, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	if topN <= 0 {
		topN = 20
	}
	order, cond := rankOrderCond(direction)
	var latest string
	if err := duckDB.QueryRow(`SELECT MAX(snap_time) FROM fund_flow_snapshots WHERE kind = ?`, kind).
		Scan(&latest); err != nil || latest == "" {
		return nil, err
	}
	return queryFundFlowRank(kind, latest, order, cond, topN)
}

// GetFundFlowRankByDate 指定日期最新快照的资金排名（direction 语义同上）。
func GetFundFlowRankByDate(kind, date, direction string, topN int) ([]FundFlowSnapshot, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	if topN <= 0 {
		topN = 20
	}
	order, cond := rankOrderCond(direction)
	var latest string
	if err := duckDB.QueryRow(`SELECT MAX(snap_time) FROM fund_flow_snapshots
		WHERE kind = ? AND snap_time LIKE ?||'%'`, kind, date).Scan(&latest); err != nil || latest == "" {
		return nil, err
	}
	return queryFundFlowRank(kind, latest, order, cond, topN)
}

func rankOrderCond(direction string) (order, cond string) {
	switch direction {
	case "inflow":
		return "net_inflow DESC", "net_inflow > 0"
	case "outflow":
		return "net_inflow ASC", "net_inflow < 0"
	default:
		return "net_inflow DESC", ""
	}
}

func queryFundFlowRank(kind, latestTime, order, cond string, topN int) ([]FundFlowSnapshot, error) {
	query := `SELECT code, name, net_inflow, snap_time FROM fund_flow_snapshots
		WHERE kind = ? AND snap_time = ?` + condPart(cond) +
		` ORDER BY ` + order + ` LIMIT ?`
	rows, err := duckDB.Query(query, kind, latestTime, topN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []FundFlowSnapshot
	for rows.Next() {
		var r FundFlowSnapshot
		if err = rows.Scan(&r.Code, &r.Name, &r.NetInflow, &r.SnapTime); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

func condPart(cond string) string {
	if cond == "" {
		return ""
	}
	return " AND " + cond
}
