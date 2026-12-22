//go:build cgo && !(windows && arm64)

package db

import (
	"fmt"
	"go-stock/backend/models"
	"log"
	"strings"
	"sync/atomic"
)

// 通达信异动事件（tdx_unusual_events）DuckDB 迁移：追加型事实表，只增不改、
// 无内置清理逻辑、持续增长——与异动历史同模式，SQLite 侧加保留期清理（30 天，
// 覆盖看板近 N 日窗口），DuckDB 长期保留全量历史（明细分页/个股画像任意回查）。
// 看板 dashboard 的 8 组聚合查询全部限定近 N 日窗口，SQLite 覆盖，不切换。
//
// 写入去重口径与 SQLite 唯一索引一致（5 列）：
// change_date + change_time + market + stock_code + type_name。

// tdxUnusualDuckReady 存量迁移完成标记：完成前明细分页/个股画像回退 SQLite。
var tdxUnusualDuckReady atomic.Bool

// TdxUnusualDuckReady 异动事件存量迁移是否已完成。
func TdxUnusualDuckReady() bool {
	return tdxUnusualDuckReady.Load()
}

// SaveTdxUnusualEventsBatch 批量写入异动事件到 DuckDB（NOT EXISTS 按唯一键去重，
// 与 SQLite 侧 OnConflict DoNothing 语义一致）。
func SaveTdxUnusualEventsBatch(items []models.TdxUnusualEvent) error {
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

	const batch = 100
	const insertPrefix = `INSERT INTO tdx_unusual_events
		(change_date, change_time, market, stock_code, stock_name, type_name, value)
		SELECT v.c1, v.c2, v.c3, v.c4, v.c5, v.c6, v.c7 FROM (VALUES `
	const notExistsSuffix = `) AS v(c1,c2,c3,c4,c5,c6,c7)
		WHERE NOT EXISTS (SELECT 1 FROM tdx_unusual_events t
			WHERE t.change_date = v.c1 AND t.change_time = v.c2 AND t.market = v.c3
			  AND t.stock_code = v.c4 AND t.type_name = v.c6)`
	for start := 0; start < len(items); start += batch {
		end := min(start+batch, len(items))
		var sb strings.Builder
		sb.WriteString(insertPrefix)
		args := make([]any, 0, (end-start)*7)
		for i := start; i < end; i++ {
			if i > start {
				sb.WriteByte(',')
			}
			sb.WriteString("(?,?,?,?,?,?,?)")
			it := &items[i]
			args = append(args,
				it.ChangeDate, it.ChangeTime, it.Market, it.StockCode, it.StockName, it.TypeName, it.Value,
			)
		}
		sb.WriteString(notExistsSuffix)
		if _, err = tx.Exec(sb.String(), args...); err != nil {
			return fmt.Errorf("duckdb insert tdx_unusual batch [%d,%d): %w", start, end, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("duckdb commit: %w", err)
	}
	return nil
}

// MigrateTdxUnusualEventsToDuck 存量迁移：SQLite 全量分批迁入 DuckDB（幂等）。
// 启动时后台执行，完成后置 ready 标记。
func MigrateTdxUnusualEventsToDuck() {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("tdx unusual migrate panic: %v", r)
		}
	}()
	if !duckActive() {
		return
	}
	var total int64
	const pageSize = 10000
	for offset := 0; ; offset += pageSize {
		var rows []models.TdxUnusualEvent
		err := Dao.Model(&models.TdxUnusualEvent{}).
			Order("id ASC").Offset(offset).Limit(pageSize).Find(&rows).Error
		if err != nil {
			log.Printf("tdx unusual migrate read error (offset=%d): %v", offset, err)
			return
		}
		if len(rows) == 0 {
			break
		}
		if err = SaveTdxUnusualEventsBatch(rows); err != nil {
			log.Printf("tdx unusual migrate write error (offset=%d): %v", offset, err)
			return
		}
		total += int64(len(rows))
		log.Printf("tdx unusual migrate: %d rows done", total)
	}
	if total > 0 {
		log.Printf("tdx unusual migrate completed: %d rows total", total)
	}
	tdxUnusualDuckReady.Store(true)
}

// 画像/分页查询的行结构见 tdx_unusual_rows.go（跨构建变体共享）

// GetTdxUnusualProfileRows 个股画像窗口数据（单股票日期范围，时间倒序）
func GetTdxUnusualProfileRows(stockCode, startDate, endDate string) ([]TdxUnusualProfileRow, error) {
	rows, err := duckDB.Query(`SELECT change_date, change_time, stock_name, type_name
		FROM tdx_unusual_events
		WHERE stock_code = ? AND change_date >= ? AND change_date <= ?
		ORDER BY change_date DESC, change_time DESC`, stockCode, startDate, endDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []TdxUnusualProfileRow
	for rows.Next() {
		var r TdxUnusualProfileRow
		if err = rows.Scan(&r.ChangeDate, &r.ChangeTime, &r.StockName, &r.TypeName); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

// buildTdxUnusualPageCond 明细分页多条件 WHERE 拼接（参数化，条件字段均为白名单）。
// 返回条件子串（不含 WHERE 关键字）与参数列表。
func buildTdxUnusualPageCond(stockCode, stockName string, typeNames []string, market int, startDate, endDate string) (string, []any) {
	var conds []string
	var args []any
	if code := strings.TrimSpace(stockCode); code != "" {
		conds = append(conds, "stock_code LIKE ?")
		args = append(args, "%"+code+"%")
	}
	if name := strings.TrimSpace(stockName); name != "" {
		conds = append(conds, "stock_name LIKE ?")
		args = append(args, "%"+name+"%")
	}
	types := make([]string, 0, len(typeNames))
	for _, tn := range typeNames {
		if t := strings.TrimSpace(tn); t != "" {
			types = append(types, t)
		}
	}
	if len(types) == 1 {
		conds = append(conds, "type_name = ?")
		args = append(args, types[0])
	} else if len(types) > 1 {
		ph := make([]string, len(types))
		for i, t := range types {
			ph[i] = "?"
			args = append(args, t)
		}
		conds = append(conds, "type_name IN ("+strings.Join(ph, ",")+")")
	}
	if market >= 0 {
		conds = append(conds, "market = ?")
		args = append(args, market)
	}
	// 日期+时间组合比较（与 SQLite 版口径一致）
	if sd := strings.TrimSpace(startDate); sd != "" {
		date, tm := splitDateTimeRange(sd, "00:00:00")
		conds = append(conds, "(change_date > ? OR (change_date = ? AND change_time >= ?))")
		args = append(args, date, date, tm)
	}
	if ed := strings.TrimSpace(endDate); ed != "" {
		date, tm := splitDateTimeRange(ed, "23:59:59")
		conds = append(conds, "(change_date < ? OR (change_date = ? AND change_time <= ?))")
		args = append(args, date, date, tm)
	}
	if len(conds) == 0 {
		return "1=1", args
	}
	return strings.Join(conds, " AND "), args
}

// splitDateTimeRange 拆分 "YYYY-MM-DD HH:mm:ss"（兼容仅有日期），时间缺省用 fallback。
func splitDateTimeRange(s, fallback string) (string, string) {
	s = strings.TrimSpace(s)
	date, tm := s, fallback
	if i := strings.IndexAny(s, " T"); i > 0 {
		date = s[:i]
		if t := strings.TrimSpace(s[i+1:]); t != "" {
			tm = t
		}
	}
	return date, tm
}

// QueryTdxUnusualEventsPageDuck 异动明细多条件分页（DuckDB 版）。
// market 传 -1 表示不过滤；返回明细行与总数。
func QueryTdxUnusualEventsPageDuck(page, pageSize int, stockCode, stockName string, typeNames []string, market int, startDate, endDate string) ([]TdxUnusualEventRow, int64, error) {
	cond, args := buildTdxUnusualPageCond(stockCode, stockName, typeNames, market, startDate, endDate)

	var total int64
	if err := duckDB.QueryRow(`SELECT COUNT(*) FROM tdx_unusual_events WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if total == 0 {
		return nil, 0, nil
	}

	offset := (page - 1) * pageSize
	qArgs := append(args, pageSize, offset)
	rows, err := duckDB.Query(`SELECT change_date, change_time, market, stock_code, stock_name, type_name, value
		FROM tdx_unusual_events WHERE `+cond+`
		ORDER BY change_date DESC, change_time DESC LIMIT ? OFFSET ?`, qArgs...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	var list []TdxUnusualEventRow
	for rows.Next() {
		var r TdxUnusualEventRow
		if err = rows.Scan(&r.ChangeDate, &r.ChangeTime, &r.Market, &r.StockCode, &r.StockName, &r.TypeName, &r.Value); err != nil {
			return nil, 0, err
		}
		list = append(list, r)
	}
	return list, total, rows.Err()
}
