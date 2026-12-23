//go:build cgo && !(windows && arm64)

package db

import (
	"database/sql"
	"fmt"
	"go-stock/backend/apppath"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"log"
	"os"
	"path/filepath"
	"sort"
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
	if err != nil {
		return err
	}
	// 全市场订单流日报（盘后定时任务 orderflow_daily_job 落库，长期保留）：
	// 一交易日一行/股，承载全市场主力大单买卖聚合，供盘后机会挖掘 SQL 分析。
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS orderflow_market_daily (
		trade_date      VARCHAR NOT NULL,
		stock_code      VARCHAR NOT NULL,
		stock_name      VARCHAR,
		buy_vol         BIGINT,
		sell_vol        BIGINT,
		delta_vol       BIGINT,
		total_amount    DOUBLE,
		big_buy_amount  DOUBLE,
		big_sell_amount DOUBLE,
		big_net_amount  DOUBLE,
		big_net_ratio   DOUBLE,
		big_buy_count   BIGINT,
		big_sell_count  BIGINT,
		tick_count      BIGINT,
		-- 数据阶段：final=盘后完整口径（不再重复采集）；intraday=盘中滚动采集临时快照
		data_stage      VARCHAR DEFAULT 'final'
	)`)
	if err != nil {
		return err
	}
	// 存量库迁移：补 data_stage 列（老数据默认 final）
	if _, err = dbConn.Exec(`ALTER TABLE orderflow_market_daily ADD COLUMN IF NOT EXISTS data_stage VARCHAR DEFAULT 'final'`); err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_ofmd_date_code
		ON orderflow_market_daily (trade_date, stock_code)`)
	if err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_ofmd_date_net
		ON orderflow_market_daily (trade_date, big_net_amount)`)
	if err != nil {
		return err
	}
	// 日报完成标记：整日数据全部提交后写入；用于区分「部分落库（可重跑覆盖）」
	// 与「已完成（幂等跳过）」，避免分段提交中断后重试被误判为已落库。
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS orderflow_daily_meta (
		trade_date   VARCHAR PRIMARY KEY,
		row_count    BIGINT,
		completed_at TIMESTAMP,
		-- 完成口径：all=全市场；或逗号分隔的板块集合（如 主板,创业板）
		scope        VARCHAR DEFAULT 'all'
	)`)
	if err != nil {
		return err
	}
	// 存量库迁移：补 scope 列（老标记默认 all 全市场）
	_, err = dbConn.Exec(`ALTER TABLE orderflow_daily_meta ADD COLUMN IF NOT EXISTS scope VARCHAR DEFAULT 'all'`)
	if err != nil {
		return err
	}
	// 动态大单阈值日度统计（每股票每交易日一行：总成交额/总成交笔数）：
	// 全市场采集直取模式不写重型分钟/逐笔缓存，本表以极低成本承接阈值所需的
	// 「近 20 个交易日平均单笔成交额」统计，避免阈值退化为固定 50 万。
	_, err = dbConn.Exec(`CREATE TABLE IF NOT EXISTS orderflow_tick_stats (
		stock_code   VARCHAR NOT NULL,
		trade_date   VARCHAR NOT NULL,
		total_amount DOUBLE,
		tick_count   BIGINT
	)`)
	if err != nil {
		return err
	}
	// 清理旧版本唯一索引：单写者（duckWriteMu）+ 事务内先删后插已保证同键唯一，
	// 不再依赖唯一约束（避免与回填/并发残留数据交互时抛唯一约束错误导致整批落库失败）。
	if _, err = dbConn.Exec(`DROP INDEX IF EXISTS idx_orderflow_tick_stats_pk`); err != nil {
		return err
	}
	_, err = dbConn.Exec(`CREATE INDEX IF NOT EXISTS idx_orderflow_tick_stats_code_date
		ON orderflow_tick_stats (stock_code, trade_date)`)
	if err != nil {
		return err
	}
	// 首次迁移回填：表为空时用已有日报与分钟聚合缓存补齐历史统计（一次性）
	var statRows int64
	if err = dbConn.QueryRow(`SELECT COUNT(*) FROM orderflow_tick_stats`).Scan(&statRows); err == nil && statRows == 0 {
		if _, err = dbConn.Exec(`INSERT INTO orderflow_tick_stats (stock_code, trade_date, total_amount, tick_count)
			SELECT stock_code, trade_date, SUM(total_amount), SUM(tick_count)
			FROM orderflow_market_daily
			WHERE total_amount > 0 AND tick_count > 0
			GROUP BY stock_code, trade_date`); err != nil {
			return err
		}
		if _, err = dbConn.Exec(`INSERT INTO orderflow_tick_stats (stock_code, trade_date, total_amount, tick_count)
			SELECT m.stock_code, m.trade_date, SUM(m.amount), SUM(m.tick_count)
			FROM orderflow_minute_cache m
			LEFT JOIN orderflow_tick_stats s
				ON s.stock_code = m.stock_code AND s.trade_date = m.trade_date
			WHERE m.amount > 0 AND m.tick_count > 0 AND s.stock_code IS NULL
			GROUP BY m.stock_code, m.trade_date`); err != nil {
			return err
		}
	}
	return nil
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
	// 同步维护动态大单阈值的轻量日度统计（与分钟缓存同事务，保证口径一致）
	if !isEmpty {
		var totalAmount float64
		var totalTicks int64
		for i := range items {
			totalAmount += items[i].Amount
			totalTicks += int64(items[i].TickCount)
		}
		if totalAmount > 0 && totalTicks > 0 {
			if _, err = tx.Exec(`DELETE FROM orderflow_tick_stats WHERE stock_code = ? AND trade_date = ?`,
				stockCode, tradeDate); err != nil {
				return fmt.Errorf("duckdb delete tick stats: %w", err)
			}
			if _, err = tx.Exec(`INSERT INTO orderflow_tick_stats (stock_code, trade_date, total_amount, tick_count)
				VALUES (?,?,?,?)`,
				stockCode, tradeDate, totalAmount, totalTicks); err != nil {
				return fmt.Errorf("duckdb insert tick stats: %w", err)
			}
		}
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
	// 优先读轻量日度统计表（全市场采集直取模式也会持续写入，不依赖重型分钟缓存）
	var tsAmount float64
	var tsTicks int64
	var tsDays int
	tsErr := duckDB.QueryRow(`SELECT COALESCE(SUM(total_amount), 0), COALESCE(SUM(tick_count), 0), COUNT(*)
		FROM (
			SELECT total_amount, tick_count FROM orderflow_tick_stats
			WHERE stock_code = ? AND trade_date < ? AND total_amount > 0 AND tick_count > 0
			ORDER BY trade_date DESC LIMIT ?
		)`, stockCode, beforeDate, days).Scan(&tsAmount, &tsTicks, &tsDays)
	if tsErr == nil && tsDays > 0 {
		return tsAmount, tsTicks, tsDays, nil
	}
	// 回退旧路径：分钟聚合缓存（兼容迁移前仅有分钟缓存、无日度统计的历史标的）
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

// ===== 全市场订单流日报（盘后定时任务数据源）=====

// orderFlowDailySaveProgress 日报落库已写入行数（每批更新，供前端进度轮询）。
var orderFlowDailySaveProgress atomic.Int64

// GetOrderFlowDailySaveProgress 当前（最近一次）日报落库的已写入行数。
func GetOrderFlowDailySaveProgress() int64 {
	return orderFlowDailySaveProgress.Load()
}

// StartOrderFlowDailyWrite 开始流式落库某交易日：确保 DuckDB 可用并重置写入进度。
// 采集阶段即可分批追加写入，让前端报告随采集进度实时重算；
// 断点续采：不清空该日已落库数据，缺失个股按 (trade_date, stock_code) 幂等覆盖写入。
func StartOrderFlowDailyWrite(tradeDate string) error {
	if _, err := duckInstance(); err != nil {
		return err
	}
	orderFlowDailySaveProgress.Store(0)
	return nil
}

// LoadOrderFlowDailyStockCodes 某交易日已按完整口径（final）落库的股票代码集合：
// 盘后任务断点续采时这些个股不再重复采集；盘中滚动采集写入的 intraday 临时快照不计入。
func LoadOrderFlowDailyStockCodes(tradeDate string) (map[string]struct{}, error) {
	conn, err := duckInstance()
	if err != nil {
		return nil, err
	}
	rows, err := conn.Query(`SELECT stock_code FROM orderflow_market_daily
		WHERE trade_date = ? AND data_stage = 'final'`, tradeDate)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	codes := make(map[string]struct{}, 1024)
	for rows.Next() {
		var code string
		if err = rows.Scan(&code); err != nil {
			return nil, err
		}
		codes[code] = struct{}{}
	}
	return codes, rows.Err()
}

// upsertOrderFlowDailyBatch 单批事务写入：先按 (trade_date, stock_code) 清理旧行再插入，
// 保证异常中断重跑/补采后同一股票同一交易日只保留一条完整聚合行（不会重复累积）。
// stage 为数据阶段（final / intraday），随行写入 data_stage 列。
func upsertOrderFlowDailyBatch(conn *sql.DB, tradeDate string, rows []models.OrderFlowMarketDaily, stage string) error {
	// 按股票代码去重（保留最后一条）：同一批次内重复代码会触发唯一键/重复行问题
	uniq := make([]models.OrderFlowMarketDaily, 0, len(rows))
	idx := make(map[string]int, len(rows))
	for i := range rows {
		key := rows[i].StockCode
		if pos, ok := idx[key]; ok {
			uniq[pos] = rows[i]
			continue
		}
		idx[key] = len(uniq)
		uniq = append(uniq, rows[i])
	}
	rows = uniq
	var sb strings.Builder
	sb.WriteString(`INSERT INTO orderflow_market_daily
		(trade_date, stock_code, stock_name, buy_vol, sell_vol, delta_vol, total_amount,
		 big_buy_amount, big_sell_amount, big_net_amount, big_net_ratio,
		 big_buy_count, big_sell_count, tick_count, data_stage) VALUES `)
	args := make([]any, 0, len(rows)*15)
	placeholders := make([]string, len(rows))
	delArgs := make([]any, 0, len(rows)+1)
	delArgs = append(delArgs, tradeDate)
	for i := range rows {
		if i > 0 {
			sb.WriteByte(',')
		}
		sb.WriteString("(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)")
		it := &rows[i]
		args = append(args,
			tradeDate, it.StockCode, it.StockName, it.BuyVol, it.SellVol, it.DeltaVol, it.TotalAmount,
			it.BigBuyAmount, it.BigSellAmount, it.BigNetAmount, it.BigNetRatio,
			it.BigBuyCount, it.BigSellCount, it.TickCount, stage,
		)
		placeholders[i] = "?"
		delArgs = append(delArgs, it.StockCode)
	}
	duckWriteMu.Lock()
	defer duckWriteMu.Unlock()
	tx, err := conn.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	delSQL := `DELETE FROM orderflow_market_daily WHERE trade_date = ? AND stock_code IN (` +
		strings.Join(placeholders, ",") + `)`
	if _, err = tx.Exec(delSQL, delArgs...); err != nil {
		return err
	}
	if _, err = tx.Exec(sb.String(), args...); err != nil {
		return err
	}
	// 同步维护动态大单阈值日度统计（每只一行，同事务写入，采集直取模式不写重型缓存也能更新阈值数据）
	tickDelArgs := make([]any, 0, len(rows)+1)
	tickDelArgs = append(tickDelArgs, tradeDate)
	for i := range rows {
		tickDelArgs = append(tickDelArgs, rows[i].StockCode)
	}
	if _, err = tx.Exec(`DELETE FROM orderflow_tick_stats WHERE trade_date = ? AND stock_code IN (`+
		strings.Join(placeholders, ",")+`)`, tickDelArgs...); err != nil {
		return err
	}
	var tsb strings.Builder
	tsb.WriteString(`INSERT INTO orderflow_tick_stats (stock_code, trade_date, total_amount, tick_count) VALUES `)
	tsArgs := make([]any, 0, len(rows)*4)
	for i := range rows {
		if i > 0 {
			tsb.WriteByte(',')
		}
		tsb.WriteString("(?,?,?,?)")
		it := &rows[i]
		tsArgs = append(tsArgs, it.StockCode, tradeDate, it.TotalAmount, it.TickCount)
	}
	if _, err = tx.Exec(tsb.String(), tsArgs...); err != nil {
		return err
	}
	return tx.Commit()
}

// AppendOrderFlowDailyRows 增量追加一批日报行（独立短事务，每 500 行一批）。
// 每批先按 (trade_date, stock_code) 清理旧行再插入；stage 为数据阶段（final / intraday）。
// 慢批（>5s）告警；进度计数器累加供前端轮询。
func AppendOrderFlowDailyRows(tradeDate string, rows []models.OrderFlowMarketDaily, stage string) error {
	if len(rows) == 0 {
		return nil
	}
	if stage == "" {
		stage = "final"
	}
	conn, err := duckInstance()
	if err != nil {
		return err
	}
	const batch = 500
	for start := 0; start < len(rows); start += batch {
		end := min(start+batch, len(rows))
		batchStart := time.Now()
		if err = upsertOrderFlowDailyBatch(conn, tradeDate, rows[start:end], stage); err != nil {
			return fmt.Errorf("duckdb insert daily batch [%d,%d): %w", start, end, err)
		}
		cur := orderFlowDailySaveProgress.Add(int64(end - start))
		batchCost := time.Since(batchStart)
		if batchCost > 5*time.Second {
			logger.SugaredLogger.Warnf("订单流日报落库慢批次: %s [%d,%d) 耗时 %s（累计 %d）",
				tradeDate, start, end, batchCost.Round(time.Millisecond), cur)
		} else {
			logger.SugaredLogger.Debugf("订单流日报落库批次 [%d,%d) 耗时 %s", start, end, batchCost.Round(time.Millisecond))
		}
	}
	return nil
}

// CompleteOrderFlowDailyWrite 写入完成标记（流式落库收尾；无标记 = 不完整）。
// scope 为完成口径：""/"all" = 全市场；否则为逗号分隔板块名。与已有口径取并集，
// 四个板块齐全时归一为 all（例如先完成「主板」再补齐「创业板」，最终 scope=主板,创业板）。
func CompleteOrderFlowDailyWrite(tradeDate string, rowCount int, scope string) error {
	conn, err := duckInstance()
	if err != nil {
		return err
	}
	scope = strings.TrimSpace(scope)
	if scope == "" {
		scope = "all"
	}
	duckWriteMu.Lock()
	defer duckWriteMu.Unlock()
	tx, err := conn.Begin()
	if err != nil {
		return fmt.Errorf("duckdb begin daily meta tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	merged := scope
	var prev string
	if err := tx.QueryRow(`SELECT COALESCE(scope, 'all') FROM orderflow_daily_meta WHERE trade_date = ?`, tradeDate).Scan(&prev); err == nil {
		merged = mergeOrderFlowScope(prev, scope)
	} else if err != sql.ErrNoRows {
		return fmt.Errorf("duckdb read daily meta scope: %w", err)
	}
	_, err = tx.Exec(`INSERT INTO orderflow_daily_meta (trade_date, row_count, completed_at, scope)
		VALUES (?, ?, current_timestamp, ?)
		ON CONFLICT (trade_date) DO UPDATE SET row_count = excluded.row_count,
			completed_at = excluded.completed_at, scope = excluded.scope`, tradeDate, rowCount, merged)
	if err != nil {
		return fmt.Errorf("duckdb upsert daily meta: %w", err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("duckdb commit daily meta: %w", err)
	}
	return nil
}

// mergeOrderFlowScope 合并两个完成口径；全部 4 个板块齐全视为全市场 "all"。
func mergeOrderFlowScope(existing, incoming string) string {
	if existing == "all" || incoming == "all" {
		return "all"
	}
	set := make(map[string]struct{}, 4)
	for _, raw := range []string{existing, incoming} {
		for _, b := range strings.Split(raw, ",") {
			if b = strings.TrimSpace(b); b != "" {
				set[b] = struct{}{}
			}
		}
	}
	if len(set) == 0 {
		return "all"
	}
	if len(set) >= 4 {
		return "all"
	}
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return strings.Join(keys, ",")
}

// SaveOrderFlowMarketDaily 一次性写入某交易日订单流日报（按 (trade_date, stock_code) 幂等覆盖，
// 不清理该日其它已落库个股；全部成功后写完成标记）。
func SaveOrderFlowMarketDaily(tradeDate string, rows []models.OrderFlowMarketDaily) error {
	if len(rows) == 0 {
		return nil
	}
	saveStart := time.Now()
	logger.SugaredLogger.Infof("订单流日报落库开始: %s 共 %d 只", tradeDate, len(rows))
	if err := StartOrderFlowDailyWrite(tradeDate); err != nil {
		return err
	}
	if err := AppendOrderFlowDailyRows(tradeDate, rows, "final"); err != nil {
		return err
	}
	if err := CompleteOrderFlowDailyWrite(tradeDate, len(rows), "all"); err != nil {
		return err
	}
	logger.SugaredLogger.Infof("订单流日报落库完成: %s 共 %d 只，总耗时 %s", tradeDate, len(rows), time.Since(saveStart).Round(time.Second))
	return nil
}

// HasOrderFlowMarketDailyComplete 判断某交易日**全市场口径**数据是否完整落库（以完成标记为准）。
// 无标记 = 从未完成或中断（部分数据存在），再次执行按股票+日期断点续采；
// 懒加载打开 DuckDB：应用重启后已落库日期的完成标记依然生效（不会重复采集）。
func HasOrderFlowMarketDailyComplete(tradeDate string) bool {
	return HasOrderFlowMarketDailyCompleteForBoards(tradeDate, nil)
}

// HasOrderFlowMarketDailyCompleteForBoards 判断某交易日数据在指定板块口径下是否完整落库：
// boards 为空表示请求全市场（仅当完成标记为 all 时才算完成）；否则要求标记口径覆盖全部请求板块。
// 这样按「主板」完成的日期不会被误判为全市场完成而漏采其它板块。
func HasOrderFlowMarketDailyCompleteForBoards(tradeDate string, boards []string) bool {
	conn, err := duckInstance()
	if err != nil {
		return false
	}
	var rowCount int64
	var scope string
	err = conn.QueryRow(`SELECT row_count, COALESCE(scope, 'all') FROM orderflow_daily_meta WHERE trade_date = ?`,
		tradeDate).Scan(&rowCount, &scope)
	if err != nil || rowCount <= 0 {
		return false
	}
	if scope == "" || scope == "all" {
		return true
	}
	if len(boards) == 0 {
		return false // 库里只有部分板块口径，请求全市场不算完成
	}
	have := make(map[string]struct{}, 4)
	for _, b := range strings.Split(scope, ",") {
		if b = strings.TrimSpace(b); b != "" {
			have[b] = struct{}{}
		}
	}
	for _, b := range boards {
		if _, ok := have[strings.TrimSpace(b)]; !ok {
			return false
		}
	}
	return true
}

// LoadOrderFlowMarketDaily 读取某交易日全市场日报（按大单净买额降序）。
func LoadOrderFlowMarketDaily(tradeDate string) ([]models.OrderFlowMarketDaily, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	return queryOrderFlowMarketDaily(duckDB,
		`SELECT stock_code, stock_name, buy_vol, sell_vol, delta_vol, total_amount,
		 big_buy_amount, big_sell_amount, big_net_amount, big_net_ratio,
		 big_buy_count, big_sell_count, tick_count
		 FROM orderflow_market_daily WHERE trade_date = ?
		 ORDER BY big_net_amount DESC`, tradeDate)
}

// GetOrderFlowMarketDailyByStock 读取单股某交易日日报行（用于个股订单流报告补充股票名称等）。
// 无数据或 DuckDB 不可用时返回 nil, nil。
func GetOrderFlowMarketDailyByStock(tradeDate, stockCode string) (*models.OrderFlowMarketDaily, error) {
	if !duckActive() {
		return nil, nil
	}
	code := strings.TrimSpace(stockCode)
	if idx := strings.Index(code, "."); idx > 0 {
		code = code[:idx]
	}
	if len(code) > 6 {
		code = code[len(code)-6:]
	}
	rows, err := queryOrderFlowMarketDaily(duckDB,
		`SELECT stock_code, stock_name, buy_vol, sell_vol, delta_vol, total_amount,
		 big_buy_amount, big_sell_amount, big_net_amount, big_net_ratio,
		 big_buy_count, big_sell_count, tick_count
		 FROM orderflow_market_daily WHERE trade_date = ? AND stock_code = ? LIMIT 1`, tradeDate, code)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	return &rows[0], nil
}

func queryOrderFlowMarketDaily(conn *sql.DB, query string, args ...any) ([]models.OrderFlowMarketDaily, error) {
	rows, err := conn.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.OrderFlowMarketDaily, 0, 128)
	for rows.Next() {
		var it models.OrderFlowMarketDaily
		if err = rows.Scan(&it.StockCode, &it.StockName, &it.BuyVol, &it.SellVol, &it.DeltaVol, &it.TotalAmount,
			&it.BigBuyAmount, &it.BigSellAmount, &it.BigNetAmount, &it.BigNetRatio,
			&it.BigBuyCount, &it.BigSellCount, &it.TickCount); err != nil {
			return nil, err
		}
		list = append(list, it)
	}
	return list, rows.Err()
}

// QueryOrderFlowBigNetTop 某交易日大单净买额 TOP（过滤最低成交额剔除低流动性）。
func QueryOrderFlowBigNetTop(tradeDate string, minAmount float64, limit int) ([]models.OrderFlowMarketDaily, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	return queryOrderFlowMarketDaily(duckDB,
		`SELECT stock_code, stock_name, buy_vol, sell_vol, delta_vol, total_amount,
		 big_buy_amount, big_sell_amount, big_net_amount, big_net_ratio,
		 big_buy_count, big_sell_count, tick_count
		 FROM orderflow_market_daily
		 WHERE trade_date = ? AND total_amount >= ?
		 ORDER BY big_net_amount DESC LIMIT ?`, tradeDate, minAmount, limit)
}

// QueryOrderFlowAbsorbTop 某交易日吸筹强度 TOP：大单净买额/成交额占比降序
// （资金规模小但占比高的隐蔽吸筹也能被挖出）。
func QueryOrderFlowAbsorbTop(tradeDate string, minAmount float64, minRatio float64, limit int) ([]models.OrderFlowMarketDaily, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	return queryOrderFlowMarketDaily(duckDB,
		`SELECT stock_code, stock_name, buy_vol, sell_vol, delta_vol, total_amount,
		 big_buy_amount, big_sell_amount, big_net_amount, big_net_ratio,
		 big_buy_count, big_sell_count, tick_count
		 FROM orderflow_market_daily
		 WHERE trade_date = ? AND total_amount >= ? AND big_net_ratio >= ? AND big_net_amount > 0
		 ORDER BY big_net_ratio DESC LIMIT ?`, tradeDate, minAmount, minRatio, limit)
}

// QueryOrderFlowConsecutiveNetBuy 截至 beforeDate 最近 days 个有数据的交易日中，
// 大单净买额全部为正且日均成交额达标的标的（连续吸筹趋势），按累计净买额降序。
func QueryOrderFlowConsecutiveNetBuy(beforeDate string, days int, minDailyAmount float64, limit int) ([]models.ConsecutiveNetBuyRow, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	// 取 beforeDate 当日及之前最近 days 个有数据的交易日
	var dates []string
	drows, err := duckDB.Query(`SELECT DISTINCT trade_date FROM orderflow_market_daily
		WHERE trade_date <= ? ORDER BY trade_date DESC LIMIT ?`, beforeDate, days)
	if err != nil {
		return nil, err
	}
	for drows.Next() {
		var d string
		if err = drows.Scan(&d); err != nil {
			drows.Close()
			return nil, err
		}
		dates = append(dates, d)
	}
	drows.Close()
	if err = drows.Err(); err != nil {
		return nil, err
	}
	if len(dates) < days {
		return nil, nil // 数据天数不足，连续性结论不成立
	}
	placeholders := make([]string, len(dates))
	args := make([]any, 0, len(dates)+3)
	for i, d := range dates {
		placeholders[i] = "?"
		args = append(args, d)
	}
	// HAVING COUNT(*) = ? 需要 days 参数，顺序：日期占位 → days → 日均成交额下限 → limit
	args = append(args, days, minDailyAmount, limit)
	query := `SELECT stock_code, MAX(stock_name), COUNT(*), SUM(total_amount)/COUNT(*), SUM(big_net_amount)
		FROM orderflow_market_daily
		WHERE trade_date IN (` + strings.Join(placeholders, ",") + `)
		GROUP BY stock_code
		HAVING COUNT(*) = ? AND MIN(big_net_amount) > 0 AND MIN(total_amount) >= ?
		ORDER BY SUM(big_net_amount) DESC LIMIT ?`
	rows, err := duckDB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := make([]models.ConsecutiveNetBuyRow, 0, 32)
	for rows.Next() {
		var it models.ConsecutiveNetBuyRow
		if err = rows.Scan(&it.StockCode, &it.StockName, &it.Days, &it.TotalAmount, &it.TotalNet); err != nil {
			return nil, err
		}
		list = append(list, it)
	}
	return list, rows.Err()
}

// QueryOrderFlowMarketSentiment 某交易日全市场情绪：大单净买合计、净买/净卖家数与占比。
func QueryOrderFlowMarketSentiment(tradeDate string) (netSum float64, netBuyCount, netSellCount, total int, err error) {
	if !duckActive() {
		return 0, 0, 0, 0, fmt.Errorf("duckdb not active")
	}
	err = duckDB.QueryRow(`SELECT COALESCE(SUM(big_net_amount),0),
		COUNT(CASE WHEN big_net_amount > 0 THEN 1 END),
		COUNT(CASE WHEN big_net_amount < 0 THEN 1 END),
		COUNT(*)
		FROM orderflow_market_daily WHERE trade_date = ?`, tradeDate).
		Scan(&netSum, &netBuyCount, &netSellCount, &total)
	return
}

// ListOrderFlowDataDates 已落库的交易日列表（降序），供前端历史数据/报告面板选择。
func ListOrderFlowDataDates() ([]string, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	var dates []string
	rows, err := duckDB.Query(`SELECT DISTINCT trade_date FROM orderflow_market_daily ORDER BY trade_date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var d string
		if err = rows.Scan(&d); err != nil {
			return nil, err
		}
		dates = append(dates, d)
	}
	return dates, rows.Err()
}

// ListOrderFlowDataDatesWithStatus 已落库交易日列表（降序）+ 是否有完成标记：
// 区分「已完整落库」与「部分数据」（盘中临时快照/中断残留），供前端日期下拉标注，
// 避免把采集中/不完整的日期误标为「已落库」。
func ListOrderFlowDataDatesWithStatus() ([]models.OrderFlowDateInfo, error) {
	if !duckActive() {
		return nil, fmt.Errorf("duckdb not active")
	}
	rows, err := duckDB.Query(`
		SELECT d.trade_date, COALESCE(m.row_count, 0) > 0
		FROM (SELECT DISTINCT trade_date FROM orderflow_market_daily) d
		LEFT JOIN orderflow_daily_meta m ON m.trade_date = d.trade_date
		ORDER BY d.trade_date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []models.OrderFlowDateInfo
	for rows.Next() {
		var it models.OrderFlowDateInfo
		if err = rows.Scan(&it.Date, &it.Complete); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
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
