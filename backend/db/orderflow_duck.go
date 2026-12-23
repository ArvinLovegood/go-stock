//go:build cgo && !(windows && arm64)

package db

import (
	"database/sql"
	"fmt"
	"go-stock/backend/apppath"
	"go-stock/backend/models"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	// DuckDB 分析型数据库驱动（CGO，链接预编译静态库）。
	// 仅承载订单流逐笔成交大数据（Phase 2 双写），业务数据仍走 SQLite（gorm/Dao）。
	// CGO 禁用构建（如 windows/arm64 无预编译库）时由 orderflow_duck_nocgo.go 提供存根实现。
	_ "github.com/duckdb/duckdb-go/v2"
)

// duckDBFilePath DuckDB 订单流库文件路径：跟随 SQLite 库所在目录（orderflow.duckdb 与 stock.db 同目录），
// 未初始化 SQLite 时回退 apppath 默认数据目录。
func duckDBFilePath() string {
	if dbFilePath != "" {
		return filepath.ToSlash(filepath.Join(filepath.Dir(dbFilePath), "orderflow.duckdb"))
	}
	return filepath.ToSlash(apppath.File("orderflow.duckdb"))
}

// duckActivated 是否已成功激活 DuckDB（首次打开成功后置位）。
// 维护任务用此判断：未激活时跳过清理/checkpoint，避免为空操作触发懒加载、
// 在用户从未写入订单流数据的情况下创建出空库文件。
// 打开失败后 duckInstance 永远返回同一错误（duckOnce 保证只打开一次），
// 双写自动降级为仅 SQLite + 日志记录。
var duckActivated atomic.Bool

var (
	duckOnce sync.Once
	duckDB   *sql.DB
	duckErr  error
)

// duckActive 仅在 DuckDB 已初始化成功时返回 true（不触发懒加载）。
func duckActive() bool {
	return duckActivated.Load() && duckDB != nil
}

// duckWriteMu DuckDB 为单写者模型，两个连接并发写事务会直接冲突报错；
// 写路径（Save/Delete/清理）统一串行化，读路径不受影响。
var duckWriteMu sync.Mutex

// duckInstance 懒加载 DuckDB 连接（首次双写时才打开，不阻塞启动）。
// 打开失败后 duckErr 永久保留（duckOnce 保证只打开一次），
// 双写自动降级为仅 SQLite + 日志记录。
func duckInstance() (*sql.DB, error) {
	duckOnce.Do(func() {
		path := duckDBFilePath()
		// 兜底确保目录存在（db.Init 已建过 data 目录，独立防御 macOS 等极端时序）
		if dir := filepath.Dir(path); dir != "" && dir != "." && !strings.Contains(dir, ":") {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				duckErr = fmt.Errorf("create duckdb dir %s: %w", dir, err)
				return
			}
		}
		dbConn, err := sql.Open("duckdb", path)
		if err != nil {
			duckErr = fmt.Errorf("open duckdb %s: %w", path, err)
			return
		}
		// 单进程内共享同一 DuckDB 实例；读写可并发，写路径由 duckWriteMu 串行化
		dbConn.SetMaxOpenConns(2)
		dbConn.SetMaxIdleConns(2)
		dbConn.SetConnMaxLifetime(0)
		if err := duckInitSchema(dbConn); err != nil {
			_ = dbConn.Close()
			duckErr = fmt.Errorf("init duckdb schema: %w", err)
			return
		}
		duckDB = dbConn
		duckActivated.Store(true)
	})
	if duckErr != nil {
		return nil, duckErr
	}
	return duckDB, nil
}

// duckInitSchema 建表（幂等）。列名与 SQLite 侧 gorm 规范化列名保持一致，
// 便于 Phase 3 读取切换后查询语句可迁移复用。
func duckInitSchema(dbConn *sql.DB) error {
	_, err := dbConn.Exec(`
		CREATE TABLE IF NOT EXISTS orderflow_transaction_cache (
			stock_code  VARCHAR   NOT NULL,
			trade_date  VARCHAR   NOT NULL,
			trade_time  VARCHAR   NOT NULL,
			seq         INTEGER   NOT NULL,
			price       DOUBLE,
			vol         BIGINT,
			num         INTEGER,
			buy_or_sell INTEGER,
			action      VARCHAR
		)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_orderflow_stock_date
		ON orderflow_transaction_cache (stock_code, trade_date)`)
	if err != nil {
		return err
	}
	// 订单流分钟聚合明细（历史日期永久缓存，对应 SQLite stock_order_flow_cache）
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS orderflow_minute_cache (
		stock_code      VARCHAR NOT NULL,
		trade_date      VARCHAR NOT NULL,
		minute          VARCHAR NOT NULL,
		buy_vol         BIGINT,
		sell_vol        BIGINT,
		delta           BIGINT,
		cum_delta       BIGINT,
		amount          DOUBLE,
		tick_count      INTEGER,
		big_buy_count   INTEGER,
		big_sell_count  INTEGER,
		big_buy_amount  DOUBLE,
		big_sell_amount DOUBLE
	)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_orderflow_minute_stock_date
		ON orderflow_minute_cache (stock_code, trade_date)`)
	if err != nil {
		return err
	}
	// 价位档分布（筹码分布数据源，对应 SQLite stock_order_flow_price_dist）
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS orderflow_price_dist (
		stock_code VARCHAR NOT NULL,
		trade_date VARCHAR NOT NULL,
		price      DOUBLE,
		buy_vol    BIGINT,
		sell_vol   BIGINT,
		amount     DOUBLE,
		tick_count INTEGER
	)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_orderflow_pd_stock_date
		ON orderflow_price_dist (stock_code, trade_date)`)
	if err != nil {
		return err
	}
	// 缓存元数据（kind 区分分钟/价位档，承载负缓存 is_empty 语义）
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS orderflow_cache_meta (
		stock_code     VARCHAR NOT NULL,
		trade_date     VARCHAR NOT NULL,
		kind           VARCHAR NOT NULL,
		last_sync_time TIMESTAMP,
		total_count    INTEGER,
		is_empty       BOOLEAN
	)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_orderflow_meta_key
		ON orderflow_cache_meta (stock_code, trade_date, kind)`)
	if err != nil {
		return err
	}
	// 股票异动历史（追加型时序事实表，对应 SQLite stock_change_history；长期保留）
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS stock_change_history (
		change_date VARCHAR NOT NULL,
		change_time VARCHAR NOT NULL,
		stock_code  VARCHAR NOT NULL,
		stock_name  VARCHAR,
		market      INTEGER,
		change_type INTEGER,
		type_name   VARCHAR,
		volume      BIGINT,
		price       DOUBLE,
		change_rate DOUBLE,
		amount      DOUBLE,
		industry    VARCHAR,
		concept     VARCHAR
	)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_chg_date
		ON stock_change_history (change_date)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_chg_code_date
		ON stock_change_history (stock_code, change_date)`)
	if err != nil {
		return err
	}
	// 通达信异动事件（追加型事实表，对应 SQLite tdx_unusual_events；长期保留）
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS tdx_unusual_events (
		change_date VARCHAR NOT NULL,
		change_time VARCHAR NOT NULL,
		market      INTEGER,
		stock_code  VARCHAR NOT NULL,
		stock_name  VARCHAR,
		type_name   VARCHAR,
		value       VARCHAR
	)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_tdx_ue_date
		ON tdx_unusual_events (change_date)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_tdx_ue_code_date
		ON tdx_unusual_events (stock_code, change_date)`)
	if err != nil {
		return err
	}
	// 板块/概念资金流快照（kind 区分 bk/concept，对应 SQLite bk_fund_flow /
	// concept_fund_flow；追加型分钟级时序，长期保留，曲线与历史排名可回看任意日期）
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS fund_flow_snapshots (
		kind       VARCHAR NOT NULL,
		code       VARCHAR NOT NULL,
		name       VARCHAR,
		net_inflow BIGINT,
		snap_time  VARCHAR NOT NULL
	)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_ff_kind_code_time
		ON fund_flow_snapshots (kind, code, snap_time)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_ff_kind_time
		ON fund_flow_snapshots (kind, snap_time)`)
	return err
}

// duckCacheMetaDeleteUpsert 删除并重写一条缓存元数据（DELETE+INSERT 模式，避免依赖
// DuckDB 各版本的 ON CONFLICT 语法差异）。调用方需持有 duckWriteMu（事务内）。
// lastSync 必须传 UTC：DuckDB TIMESTAMP 不带时区，读回时一律标 UTC——
// 若写本地时间，读出会被"多加"时区偏移，time.Since 算出负值/偏差（实测 -8h），
// 导致空结果负缓存的 24h 重试判断失真。
func duckCacheMetaDeleteUpsert(tx *sql.Tx, stockCode, tradeDate, kind string, lastSync time.Time, totalCount int, isEmpty bool) error {
	if _, err := tx.Exec(`DELETE FROM orderflow_cache_meta
		WHERE stock_code = ? AND trade_date = ? AND kind = ?`, stockCode, tradeDate, kind); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO orderflow_cache_meta
		(stock_code, trade_date, kind, last_sync_time, total_count, is_empty) VALUES (?,?,?,?,?,?)`,
		stockCode, tradeDate, kind, lastSync, totalCount, isEmpty)
	return err
}

// SaveOrderFlowTransactionCache 批量写入逐笔成交缓存到 DuckDB（先 DELETE 后 INSERT，与 SQLite 主路径语义一致）。
func SaveOrderFlowTransactionCache(stockCode, tradeDate string, items []models.StockTransactionCache) error {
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

	if _, err = tx.Exec(`DELETE FROM orderflow_transaction_cache
		WHERE stock_code = ? AND trade_date = ?`, stockCode, tradeDate); err != nil {
		return fmt.Errorf("duckdb delete old rows: %w", err)
	}

	// 多行 VALUES 批量插入，单语句 500 行（4500 个参数，DuckDB 预编译参数上限内）
	const batch = 500
	const insertPrefix = `INSERT INTO orderflow_transaction_cache
		(stock_code, trade_date, trade_time, seq, price, vol, num, buy_or_sell, action) VALUES `
	for start := 0; start < len(items); start += batch {
		end := min(start+batch, len(items))
		var sb strings.Builder
		sb.WriteString(insertPrefix)
		args := make([]any, 0, (end-start)*9)
		for i := start; i < end; i++ {
			if i > start {
				sb.WriteByte(',')
			}
			sb.WriteString("(?,?,?,?,?,?,?,?,?)")
			it := &items[i]
			args = append(args,
				stockCode, tradeDate, it.TradeTime, it.Seq,
				it.Price, it.Vol, it.Num, it.BuyOrSell, it.Action,
			)
		}
		if _, err = tx.Exec(sb.String(), args...); err != nil {
			return fmt.Errorf("duckdb insert batch [%d,%d): %w", start, end, err)
		}
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("duckdb commit: %w", err)
	}
	return nil
}

// GetOrderFlowTransactionCache 查询某股票某日的逐笔成交缓存（按时间、序号升序）。
// Phase 2 期间读取仍走 SQLite，本函数为 Phase 3 读取切换预留。
func GetOrderFlowTransactionCache(stockCode, tradeDate string) ([]models.StockTransactionCache, error) {
	conn, err := duckInstance()
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(`SELECT stock_code, trade_date, trade_time, seq, price, vol, num, buy_or_sell, action
		FROM orderflow_transaction_cache
		WHERE stock_code = ? AND trade_date = ?
		ORDER BY trade_time ASC, seq ASC`, stockCode, tradeDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]models.StockTransactionCache, 0, 4096)
	for rows.Next() {
		var it models.StockTransactionCache
		if err = rows.Scan(&it.StockCode, &it.TradeDate, &it.TradeTime, &it.Seq,
			&it.Price, &it.Vol, &it.Num, &it.BuyOrSell, &it.Action); err != nil {
			return nil, err
		}
		list = append(list, it)
	}
	return list, rows.Err()
}

// DeleteOrderFlowTransactionCache 删除某股票某日的逐笔成交缓存。
func DeleteOrderFlowTransactionCache(stockCode, tradeDate string) error {
	conn, err := duckInstance()
	if err != nil {
		return err
	}
	duckWriteMu.Lock()
	defer duckWriteMu.Unlock()
	_, err = conn.Exec(`DELETE FROM orderflow_transaction_cache
		WHERE stock_code = ? AND trade_date = ?`, stockCode, tradeDate)
	return err
}

// HasOrderFlowTransactionCache 探测 DuckDB 长期保留库中是否存在某股票某日的逐笔数据。
// 用于历史日期读取：SQLite 侧缓存被保留期清理后，若 DuckDB 中仍有数据则视为缓存命中，
// 避免重新发起网络拉取（DuckDB 定位为长期数据仓库，数据全保留不清空）。
// (stock_code, trade_date) 联合索引命中，毫秒级。
func HasOrderFlowTransactionCache(stockCode, tradeDate string) bool {
	if !duckActive() {
		return false
	}
	var exists bool
	err := duckDB.QueryRow(`SELECT EXISTS(SELECT 1 FROM orderflow_transaction_cache
		WHERE stock_code = ? AND trade_date = ?)`, stockCode, tradeDate).Scan(&exists)
	return err == nil && exists
}

// SaveOrderFlowMinuteCache 批量写入订单流分钟聚合缓存到 DuckDB（先 DELETE 后 INSERT）。
// isEmpty=true 表示该股票该日无数据（负缓存，仅写元数据）。
func SaveOrderFlowMinuteCache(stockCode, tradeDate string, items []models.StockOrderFlowCache, isEmpty bool) error {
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

	if _, err = tx.Exec(`DELETE FROM orderflow_minute_cache
		WHERE stock_code = ? AND trade_date = ?`, stockCode, tradeDate); err != nil {
		return fmt.Errorf("duckdb delete old minute rows: %w", err)
	}
	const batch = 500
	const insertPrefix = `INSERT INTO orderflow_minute_cache
		(stock_code, trade_date, minute, buy_vol, sell_vol, delta, cum_delta, amount,
		 tick_count, big_buy_count, big_sell_count, big_buy_amount, big_sell_amount) VALUES `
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
				stockCode, tradeDate, it.Minute, it.BuyVol, it.SellVol, it.Delta, it.CumDelta,
				it.Amount, it.TickCount, it.BigBuyCount, it.BigSellCount, it.BigBuyAmount, it.BigSellAmount,
			)
		}
		if _, err = tx.Exec(sb.String(), args...); err != nil {
			return fmt.Errorf("duckdb insert minute batch [%d,%d): %w", start, end, err)
		}
	}
	if err = duckCacheMetaDeleteUpsert(tx, stockCode, tradeDate, "minute", time.Now().UTC(), len(items), isEmpty); err != nil {
		return fmt.Errorf("duckdb upsert minute meta: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("duckdb commit: %w", err)
	}
	return nil
}

// GetOrderFlowMinuteCache 查询订单流分钟聚合缓存（按分钟升序）。
// 返回语义与 SQLite 版 GetStockOrderFlowCache 一致：rows/meta 均为 nil 表示未命中。
func GetOrderFlowMinuteCache(stockCode, tradeDate string) ([]models.StockOrderFlowCache, *models.StockOrderFlowCacheMeta, error) {
	if !duckActive() {
		return nil, nil, nil
	}
	rows, err := duckDB.Query(`SELECT minute, buy_vol, sell_vol, delta, cum_delta, amount,
		tick_count, big_buy_count, big_sell_count, big_buy_amount, big_sell_amount
		FROM orderflow_minute_cache
		WHERE stock_code = ? AND trade_date = ?
		ORDER BY minute ASC`, stockCode, tradeDate)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	list := make([]models.StockOrderFlowCache, 0, 256)
	for rows.Next() {
		var it models.StockOrderFlowCache
		if err = rows.Scan(&it.Minute, &it.BuyVol, &it.SellVol, &it.Delta, &it.CumDelta,
			&it.Amount, &it.TickCount, &it.BigBuyCount, &it.BigSellCount, &it.BigBuyAmount, &it.BigSellAmount); err != nil {
			return nil, nil, err
		}
		it.StockCode = stockCode
		it.TradeDate = tradeDate
		list = append(list, it)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	// 与 SQLite 版语义对齐：无明细行时返回 nil 而非空切片（负缓存场景）
	if len(list) == 0 {
		list = nil
	}

	var meta models.StockOrderFlowCacheMeta
	var lastSync time.Time
	err = duckDB.QueryRow(`SELECT last_sync_time, total_count, is_empty FROM orderflow_cache_meta
		WHERE stock_code = ? AND trade_date = ? AND kind = 'minute'`, stockCode, tradeDate).
		Scan(&lastSync, &meta.TotalCount, &meta.IsEmpty)
	if err != nil {
		if len(list) == 0 {
			return nil, nil, nil // 无明细也无元数据 = 未命中
		}
		// 有明细但元数据缺失（异常场景）：返回明细、无元数据，与 SQLite 版语义一致
		return list, nil, nil
	}
	meta.StockCode = stockCode
	meta.TradeDate = tradeDate
	meta.LastSyncTime = lastSync
	return list, &meta, nil
}

// GetOrderFlowTickStats 统计某股票在 beforeDate 之前最近 N 个有数据交易日的
// 总成交额与总成交笔数（动态大单阈值数据源，DuckDB 列存聚合）。
// 返回值：总金额（元）、总笔数、参与统计的交易日天数。无数据时返回 0,0,0。
func GetOrderFlowTickStats(stockCode, beforeDate string, days int) (float64, int64, int, error) {
	if !duckActive() {
		return 0, 0, 0, fmt.Errorf("duckdb not active")
	}
	var dates []string
	rows, err := duckDB.Query(`SELECT trade_date FROM orderflow_cache_meta
		WHERE stock_code = ? AND kind = 'minute' AND trade_date < ? AND total_count > 0
		ORDER BY trade_date DESC LIMIT ?`, stockCode, beforeDate, days)
	if err != nil {
		return 0, 0, 0, err
	}
	for rows.Next() {
		var d string
		if err = rows.Scan(&d); err != nil {
			rows.Close()
			return 0, 0, 0, err
		}
		dates = append(dates, d)
	}
	rows.Close()
	if err = rows.Err(); err != nil {
		return 0, 0, 0, err
	}
	if len(dates) == 0 {
		return 0, 0, 0, nil
	}
	// IN 列表参数化
	placeholders := make([]string, len(dates))
	args := make([]any, 0, len(dates)+1)
	args = append(args, stockCode)
	for i, d := range dates {
		placeholders[i] = "?"
		args = append(args, d)
	}
	var amount float64
	var ticks int64
	err = duckDB.QueryRow(`SELECT COALESCE(SUM(amount),0), COALESCE(SUM(tick_count),0)
		FROM orderflow_minute_cache WHERE stock_code = ? AND trade_date IN (`+strings.Join(placeholders, ",")+`)`,
		args...).Scan(&amount, &ticks)
	if err != nil {
		return 0, 0, 0, err
	}
	return amount, ticks, len(dates), nil
}

// SaveOrderFlowPriceDistCache 批量写入价位档分布缓存到 DuckDB（先 DELETE 后 INSERT）。
func SaveOrderFlowPriceDistCache(stockCode, tradeDate string, items []models.StockOrderFlowPriceDist, isEmpty bool) error {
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

	if _, err = tx.Exec(`DELETE FROM orderflow_price_dist
		WHERE stock_code = ? AND trade_date = ?`, stockCode, tradeDate); err != nil {
		return fmt.Errorf("duckdb delete old price_dist rows: %w", err)
	}
	const batch = 500
	const insertPrefix = `INSERT INTO orderflow_price_dist
		(stock_code, trade_date, price, buy_vol, sell_vol, amount, tick_count) VALUES `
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
				stockCode, tradeDate, it.Price, it.BuyVol, it.SellVol, it.Amount, it.TickCount,
			)
		}
		if _, err = tx.Exec(sb.String(), args...); err != nil {
			return fmt.Errorf("duckdb insert price_dist batch [%d,%d): %w", start, end, err)
		}
	}
	if err = duckCacheMetaDeleteUpsert(tx, stockCode, tradeDate, "price_dist", time.Now().UTC(), len(items), isEmpty); err != nil {
		return fmt.Errorf("duckdb upsert price_dist meta: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("duckdb commit: %w", err)
	}
	return nil
}

// GetOrderFlowPriceDistCache 查询价位档分布缓存（按价格升序）。
// 返回语义与 SQLite 版 GetStockOrderFlowPriceDist 一致。
func GetOrderFlowPriceDistCache(stockCode, tradeDate string) ([]models.StockOrderFlowPriceDist, *models.StockOrderFlowPriceDistMeta, error) {
	if !duckActive() {
		return nil, nil, nil
	}
	rows, err := duckDB.Query(`SELECT price, buy_vol, sell_vol, amount, tick_count
		FROM orderflow_price_dist
		WHERE stock_code = ? AND trade_date = ?
		ORDER BY price ASC`, stockCode, tradeDate)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	list := make([]models.StockOrderFlowPriceDist, 0, 512)
	for rows.Next() {
		var it models.StockOrderFlowPriceDist
		if err = rows.Scan(&it.Price, &it.BuyVol, &it.SellVol, &it.Amount, &it.TickCount); err != nil {
			return nil, nil, err
		}
		it.StockCode = stockCode
		it.TradeDate = tradeDate
		list = append(list, it)
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	if len(list) == 0 {
		list = nil
	}

	var meta models.StockOrderFlowPriceDistMeta
	var lastSync time.Time
	err = duckDB.QueryRow(`SELECT last_sync_time, total_count, is_empty FROM orderflow_cache_meta
		WHERE stock_code = ? AND trade_date = ? AND kind = 'price_dist'`, stockCode, tradeDate).
		Scan(&lastSync, &meta.TotalCount, &meta.IsEmpty)
	if err != nil {
		if len(list) == 0 {
			return nil, nil, nil
		}
		return list, nil, nil
	}
	meta.StockCode = stockCode
	meta.TradeDate = tradeDate
	meta.LastSyncTime = lastSync
	return list, &meta, nil
}

// StartupDuckWALReclaim 启动时 DuckDB WAL 回收：上一进程异常退出（崩溃/强杀）时
// Close 的 checkpoint 未执行，可能留下大体积 WAL。先探测 WAL 文件——不存在或
// 低于阈值直接返回（不触发懒加载，避免在从未使用订单流的机器上创建空库）；
// 超过阈值才打开 DuckDB 并 checkpoint。启动阶段无并发写事务，checkpoint 必然成功。
func StartupDuckWALReclaim() {
	const threshold = 16 << 20 // 16MB
	walPath := duckDBFilePath() + ".wal"
	fi, err := os.Stat(walPath)
	if err != nil || fi.Size() < threshold {
		return
	}
	if _, err = duckInstance(); err != nil {
		log.Printf("startup duckdb wal reclaim: open %v", err)
		return
	}
	before := fi.Size()
	if err = CheckpointOrderFlowDB(); err != nil {
		log.Printf("startup duckdb wal reclaim: checkpoint %v", err)
		return
	}
	if fi2, err := os.Stat(walPath); err == nil {
		log.Printf("startup duckdb wal reclaim: %d MB -> %d MB", before>>20, fi2.Size()>>20)
	}
}

// CheckpointOrderFlowDB 手动触发 DuckDB checkpoint：把 WAL 合并回主库并截断，
// 控制订单流库的 .wal 体积。与 SQLite 侧 PASSIVE checkpoint 同一维护周期执行。
// 未激活时跳过，避免维护任务触发懒加载创建空库文件。
func CheckpointOrderFlowDB() error {
	if !duckActive() {
		return nil
	}
	conn, err := duckInstance()
	if err != nil {
		return err
	}
	duckWriteMu.Lock()
	defer duckWriteMu.Unlock()
	// 普通 CHECKPOINT 有活跃事务时可能失败，退回 FORCE（等待/强制合并）
	if _, err = conn.Exec("CHECKPOINT"); err != nil {
		if _, err = conn.Exec("FORCE CHECKPOINT"); err != nil {
			return err
		}
	}
	return nil
}

// CloseOrderFlowDB 优雅关闭 DuckDB 连接（进程退出/升级重启前调用，收尾 WAL）。
// 关闭后置 duckErr，后续误用操作返回错误而非空指针。
func CloseOrderFlowDB() {
	if duckDB == nil {
		return
	}
	if err := duckDB.Close(); err != nil {
		log.Printf("duckdb close: %v", err)
	}
	duckDB = nil
	duckErr = fmt.Errorf("duckdb closed")
}
