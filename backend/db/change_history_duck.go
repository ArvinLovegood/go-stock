//go:build cgo && !(windows && arm64)

package db

import (
	"fmt"
	"go-stock/backend/models"
	"log"
	"strings"
	"sync/atomic"
)

// 股票异动历史（stock_change_history）DuckDB 迁移：追加型时序事实表，
// 只增不改、按 change_date 聚合统计、随时间无限增长——与逐笔/订单流缓存同模式，
// SQLite 侧维持用户配置的保留期，DuckDB 长期保留全量历史（统计可回看任意时段）。
//
// 写入去重口径与 SQLite 侧 SaveStockChangesWithDedup 的唯一索引一致（8 列）：
// change_date + stock_code + change_time + change_type + price + change_rate + amount + volume。
// up/down 异动类型常量与 backend/data/stock 包的 upChangeTypes/downChangeTypes 保持一致
// （db 包 import stock 会循环依赖，故在此复制，修改时两处同步）。

const changeHistoryUpTypes = "4,8201,8202,8193,64,8207,8209,8211,8213,8215"
const changeHistoryDownTypes = "8,8203,8204,8194,128,8208,8210,8212,8214,8216"

// changeHistoryDuckReady 存量迁移完成标记：完成前统计接口回退 SQLite
//（避免升级当天 DuckDB 只有零星数据、统计接口切过去反而变空）。
var changeHistoryDuckReady atomic.Bool

// ChangeHistoryDuckReady 异动历史存量迁移是否已完成（DuckDB 统计读取的前置条件）。
func ChangeHistoryDuckReady() bool {
	return changeHistoryDuckReady.Load()
}

// CountChangeHistoryDuck 统计 DuckDB 侧异动历史总行数（SQLite 侧清理防呆用：
// 迁移完成且 DuckDB 行数不少于 SQLite 时，超期数据才可安全清理）。
// 调用方需先确认 ChangeHistoryDuckReady()（ready 蕴含连接已激活，不会误触发懒加载）。
func CountChangeHistoryDuck() (int64, error) {
	conn, err := duckInstance()
	if err != nil {
		return 0, err
	}
	var n int64
	if err = conn.QueryRow("SELECT count(*) FROM stock_change_history").Scan(&n); err != nil {
		return 0, err
	}
	return n, nil
}

// SaveChangeHistoryBatch 批量写入异动历史到 DuckDB（NOT EXISTS 按唯一键去重，
// 与 SQLite 侧 OnConflict DoNothing 语义一致）。
func SaveChangeHistoryBatch(items []models.StockChangeHistory) error {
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

	// VALUES 派生表 + NOT EXISTS 关联子查询去重（子查询走 (stock_code, change_date) 索引）
	const batch = 100
	const insertPrefix = `INSERT INTO stock_change_history
		(change_date, change_time, stock_code, stock_name, market, change_type, type_name,
		 volume, price, change_rate, amount, industry, concept)
		SELECT v.c1, v.c2, v.c3, v.c4, v.c5, v.c6, v.c7, v.c8, v.c9, v.c10, v.c11, v.c12, v.c13
		FROM (VALUES `
	const notExistsSuffix = `) AS v(c1,c2,c3,c4,c5,c6,c7,c8,c9,c10,c11,c12,c13)
		WHERE NOT EXISTS (SELECT 1 FROM stock_change_history t
			WHERE t.change_date = v.c1 AND t.stock_code = v.c3 AND t.change_time = v.c2
			  AND t.change_type = v.c6 AND t.price = v.c9 AND t.change_rate = v.c10
			  AND t.amount = v.c11 AND t.volume = v.c8)`
	for start := 0; start < len(items); start += batch {
		end := min(start+batch, len(items))
		var sb strings.Builder
		sb.WriteString(insertPrefix)
		args := make([]any, 0, (end-start)*13)
		for i := start; i < end; i++ {
			if i > start {
				sb.WriteByte(',')
			}
			sb.WriteString("(?,?,?,?,?,?,?,?,?,?,?,?,?)")
			it := &items[i]
			args = append(args,
				it.ChangeDate, it.ChangeTime, it.StockCode, it.StockName, it.Market,
				it.ChangeType, it.TypeName, it.Volume, it.Price, it.ChangeRate,
				it.Amount, it.Industry, it.Concept,
			)
		}
		sb.WriteString(notExistsSuffix)
		if _, err = tx.Exec(sb.String(), args...); err != nil {
			return fmt.Errorf("duckdb insert change_history batch [%d,%d): %w", start, end, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("duckdb commit: %w", err)
	}
	return nil
}

// MigrateChangeHistoryToDuck 存量迁移：把 SQLite 中未被清理的异动历史分批迁入 DuckDB
// （NOT EXISTS 去重，可安全重复执行）。启动时后台执行，完成后置 ready 标记。
func MigrateChangeHistoryToDuck() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("change history migrate panic: %v", r)
		}
	}()
	if !duckActive() {
		return // 从未写入订单流数据 → DuckDB 未启用，统计继续走 SQLite
	}
	var total int64
	const pageSize = 10000
	for offset := 0; ; offset += pageSize {
		var rows []models.StockChangeHistory
		err := Dao.Model(&models.StockChangeHistory{}).
			Order("id ASC").Offset(offset).Limit(pageSize).Find(&rows).Error
		if err != nil {
			log.Printf("change history migrate read error (offset=%d): %v", offset, err)
			return
		}
		if len(rows) == 0 {
			break
		}
		if err = SaveChangeHistoryBatch(rows); err != nil {
			log.Printf("change history migrate write error (offset=%d): %v", offset, err)
			return
		}
		total += int64(len(rows))
		log.Printf("change history migrate: %d rows done", total)
		// 读取窗口随写入推进：每批完成后回到 offset 0 重读会导致死循环，
		// 但 SQLite 侧只增不删（迁移期间无清理），按 id 顺序 Offset 稳定前进
	}
	if total > 0 {
		log.Printf("change history migrate completed: %d rows total", total)
	}
	changeHistoryDuckReady.Store(true)
}

// ===== 统计查询（DuckDB 版，返回行结构见 change_history_rows.go，service 层转换到 API 结构） =====

// GetChangeHistoryDailyStats 日聚合统计（含涨/跌/涨跌停计数）
func GetChangeHistoryDailyStats(startDate string) ([]ChangeHistoryDailyStatRow, error) {
	rows, err := duckDB.Query(`SELECT change_date, COUNT(*),
		SUM(CASE WHEN change_type IN (`+changeHistoryUpTypes+`) THEN 1 ELSE 0 END),
		SUM(CASE WHEN change_type IN (`+changeHistoryDownTypes+`) THEN 1 ELSE 0 END)
		FROM stock_change_history WHERE change_date >= ?
		GROUP BY change_date ORDER BY change_date ASC`, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryDailyStatRow
	for rows.Next() {
		var r ChangeHistoryDailyStatRow
		if err = rows.Scan(&r.ChangeDate, &r.TotalCount, &r.UpCount, &r.DownCount); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetChangeHistoryLimitDaily 涨跌停日统计（change_type 4=涨停 8=跌停）
func GetChangeHistoryLimitDaily(startDate string) ([]ChangeHistoryDailyStatRow, error) {
	rows, err := duckDB.Query(`SELECT change_date,
		SUM(CASE WHEN change_type = 4 THEN 1 ELSE 0 END),
		SUM(CASE WHEN change_type = 8 THEN 1 ELSE 0 END), 0
		FROM stock_change_history
		WHERE change_date >= ? AND change_type IN (4, 8)
		GROUP BY change_date ORDER BY change_date ASC`, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryDailyStatRow
	for rows.Next() {
		var r ChangeHistoryDailyStatRow
		if err = rows.Scan(&r.ChangeDate, &r.UpCount, &r.DownCount, &r.TotalCount); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetChangeHistoryTypeDailyStats 按日+异动类型聚合
func GetChangeHistoryTypeDailyStats(startDate string) ([]ChangeHistoryTypeStatRow, error) {
	rows, err := duckDB.Query(`SELECT change_date, type_name, COUNT(*)
		FROM stock_change_history WHERE change_date >= ?
		GROUP BY change_date, type_name ORDER BY change_date ASC, COUNT(*) DESC`, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryTypeStatRow
	for rows.Next() {
		var r ChangeHistoryTypeStatRow
		if err = rows.Scan(&r.ChangeDate, &r.TypeName, &r.Count); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetChangeHistoryRank 按维度排行聚合（groupCol: stock_code/stock_name/industry/concept）
func GetChangeHistoryRank(startDate, groupCol string, topN int) ([]ChangeHistoryRankRow, error) {
	// groupCol 来自固定调用点白名单，非用户输入，无注入风险
	rows, err := duckDB.Query(`SELECT `+groupCol+` AS name, '' AS code, COUNT(*) AS total_cnt,
		SUM(CASE WHEN change_type IN (`+changeHistoryUpTypes+`) THEN 1 ELSE 0 END),
		SUM(CASE WHEN change_type IN (`+changeHistoryDownTypes+`) THEN 1 ELSE 0 END)
		FROM stock_change_history WHERE change_date >= ?
		GROUP BY `+groupCol+` ORDER BY total_cnt DESC LIMIT ?`, startDate, topN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryRankRow
	for rows.Next() {
		var r ChangeHistoryRankRow
		if err = rows.Scan(&r.Name, &r.Code, &r.TotalCnt, &r.UpCnt, &r.DownCnt); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetChangeHistoryStockRank 个股排行聚合（GROUP BY 股票代码+名称，name 取股票名）
func GetChangeHistoryStockRank(startDate string, topN int) ([]ChangeHistoryRankRow, error) {
	rows, err := duckDB.Query(`SELECT stock_name AS name, stock_code AS code, COUNT(*) AS total_cnt,
		SUM(CASE WHEN change_type IN (`+changeHistoryUpTypes+`) THEN 1 ELSE 0 END),
		SUM(CASE WHEN change_type IN (`+changeHistoryDownTypes+`) THEN 1 ELSE 0 END)
		FROM stock_change_history WHERE change_date >= ?
		GROUP BY stock_code, stock_name ORDER BY total_cnt DESC LIMIT ?`, startDate, topN)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryRankRow
	for rows.Next() {
		var r ChangeHistoryRankRow
		if err = rows.Scan(&r.Name, &r.Code, &r.TotalCnt, &r.UpCnt, &r.DownCnt); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetChangeHistoryConceptAgg 概念聚合（多值串按行返回，Go 侧拆分累加）
func GetChangeHistoryConceptAgg(startDate string) ([]ChangeHistoryConceptAggRow, error) {
	rows, err := duckDB.Query(`SELECT concept, COUNT(*),
		SUM(CASE WHEN change_type IN (`+changeHistoryUpTypes+`) THEN 1 ELSE 0 END),
		SUM(CASE WHEN change_type IN (`+changeHistoryDownTypes+`) THEN 1 ELSE 0 END)
		FROM stock_change_history
		WHERE change_date >= ? AND concept != '' AND concept IS NOT NULL
		GROUP BY concept`, startDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryConceptAggRow
	for rows.Next() {
		var r ChangeHistoryConceptAggRow
		if err = rows.Scan(&r.Concept, &r.Count, &r.UpCount, &r.DownCount); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetChangeHistoryDimensionDaily 按日聚合 + 维度过滤（dimension: stock/industry/concept/type）
func GetChangeHistoryDimensionDaily(dimension, name, startDate string) ([]ChangeHistoryDailyStatRow, error) {
	var cond string
	var condArgs []any
	switch dimension {
	case "stock":
		cond = "stock_code = ? OR stock_name = ?"
		condArgs = []any{name, name}
	case "industry":
		cond = "industry = ?"
		condArgs = []any{name}
	case "concept":
		cond = "concept LIKE ?"
		condArgs = []any{"%" + name + "%"}
	case "type":
		cond = "type_name = ?"
		condArgs = []any{name}
	default:
		return nil, fmt.Errorf("unsupported dimension: %s", dimension)
	}
	// 参数按 SQL 占位符出现顺序排列：change_date 在前、维度条件在后
	args := append([]any{startDate}, condArgs...)
	rows, err := duckDB.Query(`SELECT change_date, COUNT(*),
		SUM(CASE WHEN change_type IN (`+changeHistoryUpTypes+`) THEN 1 ELSE 0 END),
		SUM(CASE WHEN change_type IN (`+changeHistoryDownTypes+`) THEN 1 ELSE 0 END)
		FROM stock_change_history
		WHERE change_date >= ? AND (`+cond+`)
		GROUP BY change_date ORDER BY change_date ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryDailyStatRow
	for rows.Next() {
		var r ChangeHistoryDailyStatRow
		if err = rows.Scan(&r.ChangeDate, &r.TotalCount, &r.UpCount, &r.DownCount); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// GetChangeHistoryTypeStatsByDate 单日按类型统计
func GetChangeHistoryTypeStatsByDate(date string) ([]ChangeHistoryTypeStatRow, error) {
	rows, err := duckDB.Query(`SELECT type_name, COUNT(*),
		SUM(CASE WHEN change_type IN (`+changeHistoryUpTypes+`) THEN 1 ELSE 0 END),
		SUM(CASE WHEN change_type IN (`+changeHistoryDownTypes+`) THEN 1 ELSE 0 END)
		FROM stock_change_history WHERE change_date = ?
		GROUP BY type_name ORDER BY COUNT(*) DESC`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []ChangeHistoryTypeStatRow
	for rows.Next() {
		var r ChangeHistoryTypeStatRow
		if err = rows.Scan(&r.TypeName, &r.Count, &r.UpCount, &r.DownCount); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}
