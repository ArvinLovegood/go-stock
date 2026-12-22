//go:build cgo && windows && amd64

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
// 打开失败返回错误并置 duckFailed，之后所有 DuckDB 操作直接返回该错误。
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

// ClearExpiredOrderFlowTransactionCache 清理保留期之外的逐笔缓存（trade_date 早于阈值即删除）。
// 历史日期不可变且无存量迁移价值的数据量有限，单条 DELETE 即可，无需分批。
// 未激活（从未写入过订单流数据）时跳过，避免维护任务触发懒加载创建空库文件。
func ClearExpiredOrderFlowTransactionCache(keepDays int) error {
	if !duckActive() {
		return nil
	}
	if keepDays < 1 {
		keepDays = 1
	}
	threshold := time.Now().AddDate(0, 0, -keepDays).Format("2006-01-02")
	conn, err := duckInstance()
	if err != nil {
		return err
	}
	duckWriteMu.Lock()
	defer duckWriteMu.Unlock()
	res, err := conn.Exec(`DELETE FROM orderflow_transaction_cache WHERE trade_date < ?`, threshold)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n > 0 {
		log.Printf("duckdb maintenance: cleaned %d expired orderflow rows (< %s)", n, threshold)
	}
	return nil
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
