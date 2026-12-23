package agent

// orderflow_daily_job.go — 盘后全市场订单流采集与机会挖掘定时任务。
//
// 每个交易日收盘后（默认 15:40）执行：
//  1. 交易日校验（节假日自动跳过）
//  2. 通达信逐笔成交拉取全市场 A 股（worker 并发池，5000+ 只约 20~40 分钟）
//  3. 按股聚合成日报行（主动买卖量/大单买卖额/吸筹强度）写入 DuckDB orderflow_market_daily
//  4. SQL 挖掘：大单净买 TOP / 隐蔽吸筹强度 TOP / 连续 N 日吸筹 / 全市场情绪
//  5. 生成 Markdown 机会挖掘报告（data/reports/orderflow-<date>.md）
//
// 幂等：当日已落库则跳过；失败重跑覆盖写。DuckDB 不可用（nocgo 构建）自动降级仅记日志。
// 放在 agent 包：需要同时引用 data（TdxStockBasic/行情单例）与 data/stock（交易日历），
// data 包自身无法反向引用 stock（import cycle）。

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-stock/backend/agent/tools"
	stockdata "go-stock/backend/data"
	stockapi "go-stock/backend/data/stock"
	tdxapi "go-stock/backend/data/tdx"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// orderFlowDailyWorkers 并发拉取逐笔的 worker 数。
// TdxKLineApi 为进程级单例，底层连接吞吐有限，4 并发已在吞吐与稳定性间平衡。
const orderFlowDailyWorkers = 4

// orderFlowDailyReportMinAmount 分析报告的流动性门槛：全日成交额 ≥ 3000 万（剔除僵尸股噪声）
const orderFlowDailyReportMinAmount = 30_000_000.0

// init 向工具层注入订单流日报实时计算能力，使 Agent 可通过 GetOrderFlowDailyReport 查询日报。
func init() {
	tools.OrderFlowDailyReportProvider = BuildOrderFlowDailyReportForDate
}

// 采集阶段流式落库刷盘阈值：每累计 N 只或间隔 T 秒写入一批 DuckDB 供报告实时计算。
const (
	orderFlowStreamFlushRows     = 100
	orderFlowStreamFlushInterval = 5 * time.Second
)

// isDailyJobStock 判断全市场列表中的代码是否纳入盘后采集：
// 仅 A 股正股（沪 60/68 开头、深 00/30 开头、北交所全部），排除指数（sh000xxx）、
// 基金/ETF（sh5/sz15）、债券（sh10/sz12）、期权等非正股代码段。
func isDailyJobStock(b stockdata.TdxStockBasic) bool {
	code := b.Code
	switch b.Market {
	case "SH":
		return strings.HasPrefix(code, "60") || strings.HasPrefix(code, "68")
	case "SZ":
		return strings.HasPrefix(code, "00") || strings.HasPrefix(code, "30")
	case "BJ":
		return true
	}
	return false
}

// orderFlowMinStocksByMarket 全市场股票列表完整性下限：防止 GetAllStockList 某个市场
// 接口失败被静默吞掉（该市场返回 0 只）却继续采集并写完成标记造成整市场遗漏。
var orderFlowMinStocksByMarket = map[string]int{"SH": 1200, "SZ": 2000, "BJ": 50}

// validateOrderFlowStockList 校验全市场股票列表各必需市场数量是否达标（无法容忍缺市场）。
func validateOrderFlowStockList(list []stockdata.TdxStockBasic, boards []string) error {
	if len(list) == 0 {
		return fmt.Errorf("通达信全市场股票列表为空")
	}
	counts := make(map[string]int, 3)
	for _, b := range list {
		if isDailyJobStock(b) {
			counts[b.Market]++
		}
	}
	need := make(map[string]bool, 3)
	if len(boards) == 0 {
		need["SH"], need["SZ"], need["BJ"] = true, true, true
	} else {
		for _, b := range boards {
			switch b {
			case "主板":
				need["SH"], need["SZ"] = true, true
			case "科创板":
				need["SH"] = true
			case "创业板":
				need["SZ"] = true
			case "北交所":
				need["BJ"] = true
			}
		}
	}
	for m := range need {
		if minN := orderFlowMinStocksByMarket[m]; counts[m] < minN {
			return fmt.Errorf("市场 %s 股票数量异常（%d < %d），股票列表可能不完整", m, counts[m], minN)
		}
	}
	return nil
}

// orderFlowScopeKey 完成标记口径：空板块=全市场 "all"，否则排序后的板块名逗号拼接。
func orderFlowScopeKey(boards []string) string {
	if len(boards) == 0 {
		return "all"
	}
	cp := append([]string(nil), boards...)
	sort.Strings(cp)
	return strings.Join(cp, ",")
}

// 板块名称白名单（执行过滤与报告分析共用）
var orderFlowBoards = []string{"主板", "创业板", "科创板", "北交所"}

// stockBoardOfCode 按 6 位代码归类板块（沪 60=主板 / 沪 68=科创板 / 深 30=创业板 /
// 北交所 43/83/87/88/92 开头；沪 60 与深 00 均为主板且代码段不冲突，可从裸代码判定）。
func stockBoardOfCode(code6 string) string {
	switch {
	case strings.HasPrefix(code6, "68"):
		return "科创板"
	case strings.HasPrefix(code6, "30"):
		return "创业板"
	case strings.HasPrefix(code6, "43"), strings.HasPrefix(code6, "83"),
		strings.HasPrefix(code6, "87"), strings.HasPrefix(code6, "88"), strings.HasPrefix(code6, "92"):
		return "北交所"
	default:
		return "主板"
	}
}

// orderFlowBoardsMatch 判断标的（market+code 或纯 6 位代码）是否命中板块过滤；空列表 = 全部。
// market 已知时用市场精确判定，否则回退 6 位代码前缀判定。
func orderFlowBoardsMatch(market, code string, boards []string) bool {
	if len(boards) == 0 {
		return true
	}
	board := ""
	switch market {
	case "SH":
		if strings.HasPrefix(code, "68") {
			board = "科创板"
		} else {
			board = "主板"
		}
	case "SZ":
		if strings.HasPrefix(code, "30") {
			board = "创业板"
		} else {
			board = "主板"
		}
	case "BJ":
		board = "北交所"
	default:
		board = stockBoardOfCode(orderFlowCodeKey(code))
	}
	for _, b := range boards {
		if b == board {
			return true
		}
	}
	return false
}

// normalizeOrderFlowBoards 过滤非法板块名，空入参 = 全部。
func normalizeOrderFlowBoards(boards []string) []string {
	if len(boards) == 0 {
		return nil
	}
	var out []string
	for _, b := range boards {
		b = strings.TrimSpace(b)
		for _, valid := range orderFlowBoards {
			if b == valid {
				out = append(out, b)
				break
			}
		}
	}
	if len(out) == len(orderFlowBoards) {
		return nil // 全选等价于不过滤
	}
	return out
}

// OrderFlowDailyCronSpec 盘后任务 cron 表达式（交易日 15:40），供启动注册使用。
// 调度器使用 6 字段（秒 分 时 日 月 周）。
func OrderFlowDailyCronSpec() string {
	return "0 40 15 * * 1-5"
}

// RunOrderFlowDailyCollection 盘后全市场订单流采集 + 落库 + 机会挖掘报告（当日，全部板块）。
// 返回执行摘要（供日志与手动触发展示）；定时任务与手动触发两处复用。
func RunOrderFlowDailyCollection() string {
	return RunOrderFlowDailyCollectionForDate(time.Now().Format("2006-01-02"), nil)
}

// orderFlowDateFmtRe 日期参数格式校验
var orderFlowDateFmtRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// orderFlowMaxBackfillDays 历史补采窗口：仅支持近 N 天（通达信历史逐笔可用窗口有限，
// 且更早的日期当日大单阈值所需的缓存数据未必齐全）
const orderFlowMaxBackfillDays = 30

// orderFlowJobRunning 进程级执行锁：防止定时任务与手动触发（或重复点击）并发双跑，
// 并发双跑会对同一交易日交错 DELETE/INSERT 产生重复行——这是覆盖写幂等的唯一漏洞。
var orderFlowJobRunning atomic.Bool

// orderFlowStatus 任务实时状态（前端轮询 GetOrderFlowDailyJobStatus 展示进度）。
var (
	orderFlowStatusMu    sync.RWMutex
	orderFlowStatus      models.OrderFlowJobStatus
	orderFlowStatusStart time.Time
)

func orderFlowSetStatus(fn func(*models.OrderFlowJobStatus)) {
	orderFlowStatusMu.Lock()
	defer orderFlowStatusMu.Unlock()
	fn(&orderFlowStatus)
	orderFlowStatus.ElapsedSec = int64(time.Since(orderFlowStatusStart).Seconds())
}

// orderFlowFinish 设置终态并返回摘要。
func orderFlowFinish(msg string) string {
	orderFlowSetStatus(func(st *models.OrderFlowJobStatus) {
		st.Running = false
		st.Message = msg
		if st.Phase != "failed" {
			st.Phase = "done"
		}
	})
	return msg
}

// GetOrderFlowDailyJobStatus 供前端轮询的任务状态快照。
// Running 时 ElapsedSec 实时计算（否则只在状态变化时更新，前端耗时显示会停滞）；
// saving 阶段的 Saved 由 db 侧原子计数器实时填充（落库期间任务 goroutine 被阻塞，
// 无法自行推进状态，由读取方补齐实时进度）。
func GetOrderFlowDailyJobStatus() models.OrderFlowJobStatus {
	orderFlowStatusMu.RLock()
	st := orderFlowStatus
	startAt := orderFlowStatusStart
	orderFlowStatusMu.RUnlock()
	if st.Running {
		st.ElapsedSec = int64(time.Since(startAt).Seconds())
	}
	if st.Phase == "saving" {
		st.Saved = int(db.GetOrderFlowDailySaveProgress())
	}
	return st
}

// RunOrderFlowDailyCollectionForDate 按日期执行盘后订单流任务（采集 + 落库缓存）：
// 当日 = 定时调度入口；历史日期 = 补采。报告不再在任务内生成——
// 前端「机会挖掘报告」页签基于 DuckDB 数据实时计算（见 BuildOrderFlowDailyReportForDate）。
// boards = 板块过滤（主板/创业板/科创板/北交所，空或全选 = 全部），同时作用于采集范围。
// 幂等：以 DuckDB 完成标记为准——完整落库过的日期跳过；中断/部分落库的日期按股票+日期断点续采；
// 盘中滚动采集写入的 intraday 临时行不算完整口径，盘后任务会全量重新刷新为 final。
// panic 恢复：通达信/聚合层的底层异常不能带崩应用，捕获后返回错误摘要。
func RunOrderFlowDailyCollectionForDate(tradeDate string, boards []string) (summary string) {
	return runOrderFlowCollection(tradeDate, boards, false)
}

// OrderFlowIntradayCronSpec 盘中滚动采集 cron：工作日 9–11 点、13–14 点每分钟第 0 秒触发；
// 是否真正执行由 RunOrderFlowIntradayCollection 校验交易时段/交易日/执行锁决定。
// 调度器使用 6 字段（秒 分 时 日 月 周）。
func OrderFlowIntradayCronSpec() string {
	return "0 * 9-11,13-14 * * 1-5"
}

// isOrderFlowIntradaySession A 股连续竞价时段：9:30–11:30、13:00–15:00（排除周末）。
func isOrderFlowIntradaySession(t time.Time) bool {
	if wd := t.Weekday(); wd == time.Saturday || wd == time.Sunday {
		return false
	}
	hm := t.Hour()*60 + t.Minute()
	return (hm >= 9*60+30 && hm <= 11*60+30) || (hm >= 13*60 && hm < 15*60)
}

// RunOrderFlowIntradayCollection 交易日盘中全市场滚动续采（cron 每分钟触发）：
// 上一轮尚未结束时直接跳过（扫完一轮后下一分钟节拍自动开始下一轮，形成滚动续采）；
// 每轮把全市场当日最新逐笔聚合幂等写入 DuckDB（标记 intraday），不写完成标记——
// 15:40 盘后任务按 final 完整口径刷新所有 intraday 行并写完成标记。
func RunOrderFlowIntradayCollection() string {
	now := time.Now()
	if !isOrderFlowIntradaySession(now) || orderFlowJobRunning.Load() {
		return ""
	}
	trading, _, _, err := stockapi.IsTradingDayInfo(now)
	if err != nil || !trading {
		return ""
	}
	return runOrderFlowCollection(now.Format("2006-01-02"), nil, true)
}

// runOrderFlowCollection 采集任务统一实现入口：占执行锁后进入 WithLock 主体。
// intraday=true 为盘中滚动续采（不跳过已有行、不写完成标记、数据标记 intraday）；
// intraday=false 为盘后/手动任务（跳过已 final 的个股断点续采、写完成标记、标记 final）。
func runOrderFlowCollection(tradeDate string, boards []string, intraday bool) (summary string) {
	if !orderFlowJobRunning.CompareAndSwap(false, true) {
		return "已有订单流任务在执行中，请等待完成后再触发"
	}
	defer orderFlowJobRunning.Store(false)
	return runOrderFlowCollectionWithLock(tradeDate, boards, intraday)
}

// StartOrderFlowDailyJob 手动触发入口（前端「执行所选日期」按钮）：
// 同步占锁并把状态置为 Running 后再异步执行。修复此前竞态——同步绑定里
// 交易日校验等前置检查耗时数秒，期间状态仍是上一轮的终态（running=false），
// 前端轮询会误判「任务完成」弹出旧消息并提前收尾轮询。
// 返回 "" = 已启动；非空 = 未启动原因（日期非法/已有任务在执行）。
func StartOrderFlowDailyJob(tradeDate string, boards []string) string {
	if !orderFlowDateFmtRe.MatchString(tradeDate) {
		return "日期格式非法（期望 YYYY-MM-DD）"
	}
	day, err := time.ParseInLocation("2006-01-02", tradeDate, time.Local)
	if err != nil {
		return fmt.Sprintf("日期解析失败: %v", err)
	}
	if day.After(time.Now().AddDate(0, 0, 1)) {
		return "不能采集未来日期"
	}
	if time.Since(day) > time.Duration(orderFlowMaxBackfillDays)*24*time.Hour {
		return fmt.Sprintf("仅支持近 %d 天内的补采（通达信历史逐笔可用窗口有限）", orderFlowMaxBackfillDays)
	}
	if !orderFlowJobRunning.CompareAndSwap(false, true) {
		return "已有订单流任务在执行中，请等待完成后再触发"
	}
	// 立即置为运行态：前端下一次轮询（1.5s 内）就能看到 running=true
	orderFlowStatusMu.Lock()
	orderFlowStatusStart = time.Now()
	orderFlowStatus = models.OrderFlowJobStatus{
		Running:   true,
		Phase:     "collecting",
		TradeDate: tradeDate,
		Message:   "任务启动中：校验交易日与落库状态…",
	}
	orderFlowStatusMu.Unlock()
	go func() {
		defer orderFlowJobRunning.Store(false)
		runOrderFlowCollectionWithLock(tradeDate, normalizeOrderFlowBoards(boards), false)
	}()
	return ""
}

// runOrderFlowCollectionWithLock 采集任务主体（调用方须已持有执行锁）。
func runOrderFlowCollectionWithLock(tradeDate string, boards []string, intraday bool) (summary string) {
	boards = normalizeOrderFlowBoards(boards)
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("订单流任务 panic(已恢复，应用不受影响): %v\n%s", r, debug.Stack())
			summary = fmt.Sprintf("订单流任务异常终止（已恢复）: %v", r)
			orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Phase = "failed" })
			summary = orderFlowFinish(summary)
		}
	}()
	modeLabel := "订单流盘后任务"
	stage := "final"
	if intraday {
		modeLabel = "订单流盘中滚动采集"
		stage = "intraday"
	}
	if !orderFlowDateFmtRe.MatchString(tradeDate) {
		return "日期格式非法（期望 YYYY-MM-DD）"
	}
	day, err := time.ParseInLocation("2006-01-02", tradeDate, time.Local)
	if err != nil {
		return fmt.Sprintf("日期解析失败: %v", err)
	}
	if day.After(time.Now().AddDate(0, 0, 1)) {
		return "不能采集未来日期"
	}
	if time.Since(day) > time.Duration(orderFlowMaxBackfillDays)*24*time.Hour {
		return fmt.Sprintf("仅支持近 %d 天内的补采（通达信历史逐笔可用窗口有限）", orderFlowMaxBackfillDays)
	}

	trading, reason, _, err := stockapi.IsTradingDayInfo(day.Add(12 * time.Hour))
	if err != nil {
		// 提前返回也必须收尾置终态：否则状态停留 Running=true，前端进度条永远卡住
		return orderFlowFinish(fmt.Sprintf("%s跳过：交易日校验失败 %v", modeLabel, err))
	}
	if !trading {
		logger.SugaredLogger.Infof("%s跳过（非交易日: %s）: %s", modeLabel, tradeDate, reason)
		return orderFlowFinish(fmt.Sprintf("%s 为非交易日（%s），跳过", tradeDate, reason))
	}

	if db.HasOrderFlowMarketDailyCompleteForBoards(tradeDate, boards) {
		logger.SugaredLogger.Infof("%s跳过：%s 当前板块口径（%v）已完整落库（幂等）", modeLabel, tradeDate, boards)
		return orderFlowFinish(fmt.Sprintf("%s 当前板块口径已完整落库，跳过重复采集", tradeDate))
	}

	// 进入正式执行：初始化任务状态（前端轮询展示进度）
	boardLabel := "全部板块"
	if len(boards) > 0 {
		boardLabel = strings.Join(boards, "/")
	}
	initMsg := fmt.Sprintf("板块范围：%s，正在拉取逐笔成交…", boardLabel)
	if intraday {
		initMsg = fmt.Sprintf("板块范围：%s，盘中滚动采集最新逐笔成交…", boardLabel)
	}
	orderFlowStatusMu.Lock()
	orderFlowStatusStart = time.Now()
	orderFlowStatus = models.OrderFlowJobStatus{
		Running:   true,
		Phase:     "collecting",
		TradeDate: tradeDate,
		Message:   initMsg,
	}
	orderFlowStatusMu.Unlock()

	start := time.Now()
	logger.SugaredLogger.Infof("%s开始: %s（板块：%s）", modeLabel, tradeDate, boardLabel)

	// 断点续采（仅盘后任务）：该日已按完整口径（final）落库的个股不再重复采集，
	// 异常中断后重跑只补采缺失个股；盘中 intraday 临时行不算完整口径，盘后全量刷新。
	existing := map[string]struct{}{}
	if !intraday {
		loaded, err := db.LoadOrderFlowDailyStockCodes(tradeDate)
		if err != nil {
			logger.SugaredLogger.Warnf("%s：读取已落库代码失败（按全新采集处理）: %v", modeLabel, err)
		} else {
			existing = loaded
		}
	}

	// 采集阶段流式落库：按阈值分批幂等写入 DuckDB（先按股票+日期清旧行再插入），
	// 让前端报告与历史数据随采集进度实时可见（不必等全部采集完成）。
	var (
		streamStarted  bool
		streamWriteErr error
		pending        []models.OrderFlowMarketDaily
		pendingSince   time.Time
		written        = len(existing) // 当日库内已有行数 + 本次新增写入行数（盘中模式从 0 计本轮刷新数）
	)
	flushPending := func(force bool) {
		if !streamStarted || streamWriteErr != nil || len(pending) == 0 {
			return
		}
		if !force && len(pending) < orderFlowStreamFlushRows && time.Since(pendingSince) < orderFlowStreamFlushInterval {
			return
		}
		if err := db.AppendOrderFlowDailyRows(tradeDate, pending, stage); err != nil {
			streamWriteErr = err
			logger.SugaredLogger.Errorf("%s增量落库失败: %v", modeLabel, err)
			return
		}
		written += len(pending)
		pending = pending[:0]
		pendingSince = time.Now()
		orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Saved = written })
	}
	onRow := func(row models.OrderFlowMarketDaily) {
		if streamWriteErr != nil {
			return
		}
		if !streamStarted {
			if err := db.StartOrderFlowDailyWrite(tradeDate); err != nil {
				streamWriteErr = err
				logger.SugaredLogger.Errorf("%s流式落库不可用: %v", modeLabel, err)
				return
			}
			streamStarted = true
		}
		if len(pending) == 0 {
			pendingSince = time.Now()
		}
		pending = append(pending, row)
		flushPending(false)
	}
	collectRes := collectAllMarketOrderFlow(tradeDate, boards, existing, onRow)
	if collectRes.listErr != nil {
		msg := fmt.Sprintf("%s失败：%s 全市场股票列表不完整: %v（未采集、未写完成标记）",
			modeLabel, tradeDate, collectRes.listErr)
		logger.SugaredLogger.Errorf("%s", msg)
		orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Phase = "failed" })
		return orderFlowFinish(msg)
	}
	rows, skipped, reused, failed := collectRes.rows, collectRes.skipped, collectRes.reused, collectRes.failed
	scopeKey := orderFlowScopeKey(boards)
	if len(rows) == 0 {
		if !intraday && reused > 0 && skipped == 0 && failed == 0 {
			// 该日标的均已按完整口径落库（仅缺完成标记）：直接补标记，不重复采集
			orderFlowSetStatus(func(st *models.OrderFlowJobStatus) {
				st.Phase = "saving"
				st.Message = "标的均已在库，补写完成标记…"
			})
			if err := db.CompleteOrderFlowDailyWrite(tradeDate, reused, scopeKey); err != nil {
				msg := fmt.Sprintf("%s落库失败: %v", modeLabel, err)
				logger.SugaredLogger.Errorf("%s", msg)
				orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Phase = "failed" })
				return orderFlowFinish(msg)
			}
			return orderFlowFinish(fmt.Sprintf("%s（%s）标的均已在库（复用 %d 只），耗时 %s，已补写完成标记",
				tradeDate, boardLabel, reused, time.Since(start).Round(time.Second)))
		}
		msg := fmt.Sprintf("%s失败：%s 未采集到任何数据（无逐笔跳过 %d 只，拉取失败 %d 只），耗时 %s",
			modeLabel, tradeDate, skipped, failed, time.Since(start).Round(time.Second))
		logger.SugaredLogger.Errorf("%s", msg)
		orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Phase = "failed" })
		return orderFlowFinish(msg)
	}
	flushPending(true)
	orderFlowSetStatus(func(st *models.OrderFlowJobStatus) {
		st.Phase = "saving"
		st.Message = "DuckDB 落库收尾中…"
	})
	if streamWriteErr != nil {
		msg := fmt.Sprintf("%s落库失败: %v", modeLabel, streamWriteErr)
		logger.SugaredLogger.Errorf("%s（已落库数据保留，下次执行将断点续采）", msg)
		orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Phase = "failed" })
		return orderFlowFinish(msg)
	}
	if intraday {
		if failed > 0 {
			logger.SugaredLogger.Warnf("%s本轮部分失败: %s 刷新 %d 只、无逐笔跳过 %d、拉取失败 %d（下一轮自动重试），耗时 %s",
				modeLabel, tradeDate, len(rows), skipped, failed, time.Since(start).Round(time.Second))
			return orderFlowFinish(fmt.Sprintf("%s 盘中滚动刷新 %d 只（无逐笔 %d，拉取失败 %d，下轮重试），耗时 %s（不写完成标记，15:40 盘后任务补全）",
				tradeDate, len(rows), skipped, failed, time.Since(start).Round(time.Second)))
		}
		// 盘中滚动采集：不写完成标记（最后一轮可能在收盘前），15:40 盘后任务负责最终补全
		logger.SugaredLogger.Infof("%s本轮完成: %s 刷新 %d 只（无逐笔跳过 %d），耗时 %s",
			modeLabel, tradeDate, len(rows), skipped, time.Since(start).Round(time.Second))
		return orderFlowFinish(fmt.Sprintf("%s 盘中滚动刷新 %d 只（无逐笔跳过 %d），耗时 %s（不写完成标记，15:40 盘后任务补全）",
			tradeDate, len(rows), skipped, time.Since(start).Round(time.Second)))
	}
	if failed > 0 {
		// 存在重试后仍拉取失败的个股：不写完成标记，避免遗漏被误判完成；
		// 本轮已写入的 final 行下次复用，只补采失败/缺失个股。
		msg := fmt.Sprintf("%s未完成：%s 已写入 %d 只，但仍有 %d 只拉取失败（无逐笔跳过 %d 只）；未写完成标记，再次执行将仅补采缺失个股",
			modeLabel, tradeDate, len(rows), failed, skipped)
		logger.SugaredLogger.Errorf("%s", msg)
		orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Phase = "failed" })
		return orderFlowFinish(msg)
	}
	if err := db.CompleteOrderFlowDailyWrite(tradeDate, written, scopeKey); err != nil {
		msg := fmt.Sprintf("%s落库失败: %v", modeLabel, err)
		logger.SugaredLogger.Errorf("%s", msg)
		orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Phase = "failed" })
		return orderFlowFinish(msg)
	}
	logger.SugaredLogger.Infof("%s落库完成: %s 新增 %d 只、复用已落库 %d 只（无逐笔跳过 %d），耗时 %s",
		modeLabel, tradeDate, len(rows), reused, skipped, time.Since(start).Round(time.Second))

	// 定时任务职责仅到落库为止（缓存数据）；机会挖掘报告由前端查看时
	// 基于 DuckDB 当前数据实时计算（BuildOrderFlowDailyReportForDate），不再落盘。
	return orderFlowFinish(fmt.Sprintf("%s（%s）新增采集 %d 只、复用已落库 %d 只（无逐笔跳过 %d），耗时 %s，已落库（报告在「机会挖掘报告」页签实时计算）",
		tradeDate, boardLabel, len(rows), reused, skipped, time.Since(start).Round(time.Second)))
}

// BuildOrderFlowDailyReportForDate 前端实时计算机会挖掘报告：
// 基于 DuckDB 当前数据即时聚合分析，返回结构化报告（前端用 naive-ui 组件渲染），不落盘。
// 数据未完整落库时同样可算（Complete=false，前端提示口径），板块过滤与采集口径一致。
// 无任何落库数据返回 nil（前端显示空状态）。
func BuildOrderFlowDailyReportForDate(tradeDate string, boards []string) *models.OrderFlowDailyReport {
	if !orderFlowDateFmtRe.MatchString(tradeDate) {
		return &models.OrderFlowDailyReport{Error: "日期格式非法（期望 YYYY-MM-DD）"}
	}
	boards = normalizeOrderFlowBoards(boards)
	report := buildOrderFlowDailyReport(tradeDate, boards)
	if report == nil || report.Error != "" {
		return report
	}
	report.Complete = db.HasOrderFlowMarketDailyCompleteForBoards(tradeDate, boards)
	return report
}

// 单股采集结果状态
const (
	orderFlowStockOK     = iota
	orderFlowStockNoData // 无逐笔成交（停牌/未交易等合法空结果）
	orderFlowStockFailed // 接口/网络失败（重试耗尽，存在此类结果不得写完成标记）
)

// orderFlowCollectResult 一轮全市场采集的结果统计与完整性诊断
type orderFlowCollectResult struct {
	rows    []models.OrderFlowMarketDaily
	skipped int   // 无逐笔成交合法跳过数
	reused  int   // 断点续采复用的已落库(final)个股数
	failed  int   // 重试后仍拉取失败的个股数（>0 时任务不得写完成标记）
	listErr error // 全市场股票列表缺失/不完整（>nil 时不采集、不写标记）
}

// processOneStock 拉取并聚合单股订单流：接口/网络失败自动重试（3 次、间隔递增）；
// 区分「无逐笔成交（停牌等合法跳过）」与「拉取失败（计入 failed）」。
func processOneStock(api *tdxapi.TdxKLineApi, code, tradeDate, name string) (row models.OrderFlowMarketDaily, status int) {
	const maxAttempts = 3
	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		r, st, err := processOneStockOnce(api, code, tradeDate, name)
		if err == nil {
			return r, st
		}
		lastErr = err
		if attempt < maxAttempts {
			time.Sleep(time.Duration(attempt) * 800 * time.Millisecond)
		}
	}
	logger.SugaredLogger.Warnf("订单流任务单股拉取失败（重试 %d 次后放弃，本次不写完成标记）%s@%s: %v",
		maxAttempts, code, tradeDate, lastErr)
	return models.OrderFlowMarketDaily{}, orderFlowStockFailed
}

func processOneStockOnce(api *tdxapi.TdxKLineApi, code, tradeDate, name string) (row models.OrderFlowMarketDaily, status int, err error) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Warnf("订单流任务单股异常(计入失败并重试) %s@%s: %v", code, tradeDate, r)
			err = fmt.Errorf("panic: %v", r)
		}
	}()
	var res *stockdata.StockOrderFlowResult
	// 采集统一走直取模式（当日强制新鲜拉取；历史命中聚合缓存则复用，未命中直接拉取且不写任何缓存）。
	// 历史补采若走普通缓存模式，会为数千只股票异步双写逐笔/分钟缓存，形成写风暴把落库卡死。
	res, err = api.GetStockOrderFlowFresh(code, tradeDate)
	if err != nil {
		if errors.Is(err, tdxapi.ErrOrderFlowNoTransactions) {
			return models.OrderFlowMarketDaily{}, orderFlowStockNoData, nil
		}
		return models.OrderFlowMarketDaily{}, orderFlowStockFailed, err
	}
	if res == nil || len(res.Minutes) == 0 {
		return models.OrderFlowMarketDaily{}, orderFlowStockNoData, nil
	}
	var totalAmount float64
	var tickCount int64
	for _, m := range res.Minutes {
		totalAmount += m.Amount
		tickCount += int64(m.TickCount)
	}
	if totalAmount <= 0 {
		return models.OrderFlowMarketDaily{}, orderFlowStockNoData, nil
	}
	bigNet := res.BigBuyAmount - res.BigSellAmount
	return models.OrderFlowMarketDaily{
		TradeDate:     tradeDate,
		StockCode:     orderFlowCodeKey(code),
		StockName:     name,
		BuyVol:        res.BuyTotal,
		SellVol:       res.SellTotal,
		DeltaVol:      res.BuyTotal - res.SellTotal,
		TotalAmount:   totalAmount,
		BigBuyAmount:  res.BigBuyAmount,
		BigSellAmount: res.BigSellAmount,
		BigNetAmount:  bigNet,
		BigNetRatio:   bigNet / totalAmount,
		BigBuyCount:   res.BigBuyTotal,
		BigSellCount:  res.BigSellTotal,
		TickCount:     tickCount,
	}, orderFlowStockOK, nil
}

// collectAllMarketOrderFlow 并发拉取当日订单流并聚合为日报行（boards 过滤采集范围）。
// skipCodes 为该日已按 complete 口径落库的股票代码集合：命中的标的直接跳过（断点续采）。
// 股票列表不完整直接返回 listErr；单股失败重试后仍失败计入 failed（不静默丢弃）。
// 每完成一只同步推进 orderFlowStatus 的 Collected/Skipped，供前端进度轮询；
// onRow 非空时逐只回调（同一消费 goroutine 内串行调用，供采集阶段流式落库）。
func collectAllMarketOrderFlow(tradeDate string, boards []string, skipCodes map[string]struct{}, onRow func(models.OrderFlowMarketDaily)) orderFlowCollectResult {
	var res orderFlowCollectResult
	list := tdxapi.NewTdxKLineApi().GetAllStockList()
	if list == nil || len(*list) == 0 {
		res.listErr = fmt.Errorf("通达信全市场股票列表为空")
		logger.SugaredLogger.Errorf("订单流任务：%v", res.listErr)
		return res
	}
	if err := validateOrderFlowStockList(*list, boards); err != nil {
		res.listErr = err
		logger.SugaredLogger.Errorf("订单流任务：股票列表校验失败: %v", err)
		return res
	}

	var targets []stockdata.TdxStockBasic
	seen := make(map[string]struct{}, 1024)
	for _, b := range *list {
		if !isDailyJobStock(b) || !orderFlowBoardsMatch(b.Market, b.Code, boards) {
			continue
		}
		key := orderFlowCodeKey(b.Code)
		// 同一代码在列表中若重复出现只保留一条，避免重复拉取与重复计数
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		if _, ok := skipCodes[key]; ok {
			res.reused++
			continue
		}
		targets = append(targets, b)
	}
	collectMsg := fmt.Sprintf("正在采集 %d 只标的的逐笔成交…", len(targets))
	if res.reused > 0 {
		collectMsg = fmt.Sprintf("断点续采：复用已落库 %d 只，待补采 %d 只…", res.reused, len(targets))
	}
	logger.SugaredLogger.Infof("订单流任务：待采集 %d 只（复用已落库 %d 只，并发 %d）", len(targets), res.reused, orderFlowDailyWorkers)
	orderFlowSetStatus(func(st *models.OrderFlowJobStatus) {
		st.Total = len(targets)
		st.Message = collectMsg
	})

	type result struct {
		row    models.OrderFlowMarketDaily
		status int
	}
	results := make(chan result, len(targets))
	jobs := make(chan stockdata.TdxStockBasic)
	var wg sync.WaitGroup

	for i := 0; i < orderFlowDailyWorkers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			// 每个 worker 独立客户端连接，避免单例互斥锁把网络请求串行化
			api := tdxapi.NewTdxKLineApiWorker()
			for b := range jobs {
				row, status := processOneStock(api, b.Code, tradeDate, b.Name)
				results <- result{row: row, status: status}
			}
		}()
	}

	go func() {
		for i, b := range targets {
			jobs <- b
			if (i+1)%200 == 0 {
				logger.SugaredLogger.Infof("订单流盘后任务进度: %d/%d", i+1, len(targets))
			}
		}
		close(jobs)
	}()
	go func() {
		wg.Wait()
		close(results)
	}()

	for r := range results {
		switch r.status {
		case orderFlowStockOK:
			res.rows = append(res.rows, r.row)
			if onRow != nil {
				onRow(r.row)
			}
			orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Collected++ })
		case orderFlowStockNoData:
			res.skipped++
			orderFlowSetStatus(func(st *models.OrderFlowJobStatus) {
				st.Collected++
				st.Skipped++
			})
		default:
			res.failed++
			orderFlowSetStatus(func(st *models.OrderFlowJobStatus) { st.Collected++ })
		}
	}
	logger.SugaredLogger.Infof("订单流盘后任务采集完成: 成功 %d / 无逐笔跳过 %d / 拉取失败 %d",
		len(res.rows), res.skipped, res.failed)

	// 按净买额降序稳定输出（报告 TOP 与落库顺序无关，稳定顺序利于排查）
	sort.Slice(res.rows, func(i, j int) bool { return res.rows[i].BigNetAmount > res.rows[j].BigNetAmount })
	return res
}

// orderFlowCodeKey 归一化为 6 位数字代码（与订单流缓存 codeKey 口径一致）。
func orderFlowCodeKey(stockCode string) string {
	var digits strings.Builder
	for _, r := range stockCode {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	s := digits.String()
	if len(s) >= 6 {
		return s[len(s)-6:]
	}
	return strings.ToLower(strings.TrimSpace(stockCode))
}

// buildOrderFlowDailyReport 基于 DuckDB 对当日数据做机会挖掘，输出结构化报告。
// 挖掘维度（订单流口径，不含价格因子）：
//  1. 全市场大单情绪：净买合计与净买家数占比
//  2. 大单净买额 TOP（主力抢筹，成交额门槛过滤流动性）
//  3. 吸筹强度 TOP（大单净买/成交额占比，隐蔽吸筹）
//  4. 连续 3 日大单净买为正（趋势吸筹，需 ≥3 天数据积累）
//  5. 大单净卖额 TOP（主力出货预警）
func buildOrderFlowDailyReport(tradeDate string, boards []string) *models.OrderFlowDailyReport {
	boardLabel := "全部板块"
	if len(boards) > 0 {
		boardLabel = strings.Join(boards, "/")
	}
	report := &models.OrderFlowDailyReport{
		TradeDate:  tradeDate,
		Title:      fmt.Sprintf("订单流盘后机会挖掘（%s）", tradeDate),
		BoardLabel: boardLabel,
		Notes: []string{
			fmt.Sprintf("数据口径：通达信逐笔主动买卖聚合；大单阈值按各股动态计算；流动性门槛：全日成交额 ≥ %.0f 万元；板块范围：%s。",
				orderFlowDailyReportMinAmount/10000, boardLabel),
			"本报告由规则引擎生成，仅供研究参考，不构成投资建议。",
		},
		Footer: "使用提示：订单流信号需结合价格位置/板块环境/消息面交叉验证（可在 Agent 对话中引用本报告进一步分析）；单一订单流因子不构成买卖依据。",
	}

	// 1. 全市场情绪
	netSum, netBuy, netSell, total, err := db.QueryOrderFlowMarketSentiment(tradeDate)
	if err != nil {
		report.Error = fmt.Sprintf("数据读取失败：%v", err)
		return report
	}
	// 该日期无任何落库数据：返回 nil，前端显示空状态（避免输出一份全 0 的空报告）
	if total == 0 {
		return nil
	}
	// 全市场日报行（一次加载供情绪/板块排行/对倒标记/出货预警复用）
	allRows, allRowsErr := db.LoadOrderFlowMarketDaily(tradeDate)
	// 上一/上二交易日数据（供榜单日环比、信号延续、首次转正/吸筹中断、背离对比使用）
	prevDate, prevRows, prev2Rows := orderFlowPriorRows(tradeDate)
	todayByCode := orderFlowRowsByCode(allRows)
	// 板块过滤口径下的情绪统计（在 Go 侧过滤，避免 SQL 依赖代码段规则）
	if len(boards) > 0 && allRowsErr == nil {
		netSum, netBuy, netSell, total = 0, 0, 0, 0
		for _, r := range allRows {
			if !orderFlowBoardsMatch("", r.StockCode, boards) {
				continue
			}
			total++
			netSum += r.BigNetAmount
			switch {
			case r.BigNetAmount > 0:
				netBuy++
			case r.BigNetAmount < 0:
				netSell++
			}
		}
	}
	netBuyPct := 0.0
	if total > 0 {
		netBuyPct = float64(netBuy) / float64(total) * 100
	}
	report.Sections = append(report.Sections, models.OrderFlowDailyReportSection{
		Key:   "sentiment",
		Title: fmt.Sprintf("一、大单情绪（%s）", boardLabel),
		Lines: []string{
			fmt.Sprintf("覆盖标的：%d 只；大单净买合计 %.2f 亿元", total, netSum/1e8),
			fmt.Sprintf("大单净买方 %d 只 / 净卖方 %d 只（净买占比 %.1f%%）", netBuy, netSell, netBuyPct),
		},
	})

	// 2. 板块资金排行（主板/创业板/科创板/北交所横截面）
	report.Sections = append(report.Sections, buildOrderFlowBoardRankingSection(allRows, allRowsErr, boards))

	// 3. 大单净买额 TOP（多取 200 再按板块过滤截断，保证过滤后仍有足够样本）
	if rows, err := db.QueryOrderFlowBigNetTop(tradeDate, orderFlowDailyReportMinAmount, 200); err == nil && len(rows) > 0 {
		top := filterOrderFlowBoardRows(rows, boards, 20)
		if len(top) > 0 {
			prevTop := orderFlowTopByBigNet(prevRows, boards, 20)
			prevRank := make(map[string]int, len(prevTop))
			for i, r := range prevTop {
				prevRank[r.StockCode] = i + 1
			}
			todayRank := make(map[string]int, len(top))
			table := &models.OrderFlowDailyReportTable{
				Columns: []models.OrderFlowDailyReportColumn{
					{Title: "代码", Align: "left"},
					{Title: "名称", Align: "left"},
					{Title: "对倒", Align: "left"},
					{Title: "较昨日排名", Align: "left"},
					{Title: "大单净买(万)", Align: "right", Signed: true},
					{Title: "占成交额", Align: "right"},
					{Title: "总成交额(万)", Align: "right"},
					{Title: "大单买/卖笔数", Align: "right"},
				},
			}
			newCount := 0
			for i, r := range top {
				todayRank[r.StockCode] = i + 1
				rankChange := "-"
				if pr, ok := prevRank[r.StockCode]; ok {
					diff := pr - (i + 1)
					switch {
					case diff > 0:
						rankChange = fmt.Sprintf("↑%d", diff)
					case diff < 0:
						rankChange = fmt.Sprintf("↓%d", -diff)
					default:
						rankChange = "持平"
					}
				} else if len(prevTop) > 0 {
					rankChange = "新进"
					newCount++
				}
				table.Rows = append(table.Rows, []string{
					r.StockCode, r.StockName, orderFlowWashTradeFlag(r), rankChange,
					fmt.Sprintf("%.0f", r.BigNetAmount/1e4),
					fmt.Sprintf("%.1f%%", r.BigNetRatio*100),
					fmt.Sprintf("%.0f", r.TotalAmount/1e4),
					fmt.Sprintf("%d/%d", r.BigBuyCount, r.BigSellCount),
				})
			}
			var lines []string
			if prevDate != "" && len(prevTop) > 0 {
				continued := 0
				for _, r := range prevTop {
					if cur, ok := todayByCode[r.StockCode]; ok && cur.BigNetAmount > 0 {
						continued++
					}
				}
				kept := 0
				for _, r := range prevTop {
					if _, ok := todayRank[r.StockCode]; ok {
						kept++
					}
				}
				lines = append(lines, fmt.Sprintf("信号延续（对比上一交易日 %s）：昨日 TOP20 今日仍大单净买 %d/%d（%.0f%%）；仍居今日 TOP20 %d 只；今日新进 %d 只、掉出 %d 只",
					prevDate, continued, len(prevTop), float64(continued)/float64(len(prevTop))*100, kept, newCount, len(prevTop)-kept))
			} else {
				lines = append(lines, "上一交易日数据不足，暂无法计算榜单日环比与信号延续")
			}
			report.Sections = append(report.Sections, models.OrderFlowDailyReportSection{
				Key: "bigNetTop", Title: "三、主力大单净买额 TOP20（抢筹信号）", Lines: lines, Table: table,
			})
		}
	}

	// 4. 吸筹强度 TOP
	if rows, err := db.QueryOrderFlowAbsorbTop(tradeDate, orderFlowDailyReportMinAmount, 0.08, 200); err == nil && len(rows) > 0 {
		top := filterOrderFlowBoardRows(rows, boards, 15)
		if len(top) > 0 {
			table := &models.OrderFlowDailyReportTable{
				Columns: []models.OrderFlowDailyReportColumn{
					{Title: "代码", Align: "left"},
					{Title: "名称", Align: "left"},
					{Title: "对倒", Align: "left"},
					{Title: "大单净买(万)", Align: "right", Signed: true},
					{Title: "占成交额", Align: "right"},
					{Title: "总成交额(万)", Align: "right"},
				},
			}
			for _, r := range top {
				table.Rows = append(table.Rows, []string{
					r.StockCode, r.StockName, orderFlowWashTradeFlag(r),
					fmt.Sprintf("%.0f", r.BigNetAmount/1e4),
					fmt.Sprintf("%.1f%%", r.BigNetRatio*100),
					fmt.Sprintf("%.0f", r.TotalAmount/1e4),
				})
			}
			report.Sections = append(report.Sections, models.OrderFlowDailyReportSection{
				Key: "absorbTop", Title: "四、隐蔽吸筹强度 TOP15（大单净买/成交额 ≥ 8%）", Table: table,
			})
		}
	}

	// 5. 对倒嫌疑标记（大单双向活跃但净买额接近 0）
	report.Sections = append(report.Sections, buildOrderFlowWashTradeSection(allRows, allRowsErr, boards))

	// 6. 连续吸筹（优先连续 5 日；数据不足 5 日时回退连续 3 日并提示）
	report.Sections = append(report.Sections, buildOrderFlowConsecutiveSection(tradeDate, boards))

	// 7. 出货预警：取净卖额最大的 10 只
	if allRowsErr == nil && len(allRows) > 0 {
		var sellRows []models.OrderFlowMarketDaily
		for i := len(allRows) - 1; i >= 0 && len(sellRows) < 10; i-- {
			if allRows[i].TotalAmount >= orderFlowDailyReportMinAmount && allRows[i].BigNetAmount < 0 &&
				orderFlowBoardsMatch("", allRows[i].StockCode, boards) {
				sellRows = append(sellRows, allRows[i])
			}
		}
		if len(sellRows) > 0 {
			table := &models.OrderFlowDailyReportTable{
				Columns: []models.OrderFlowDailyReportColumn{
					{Title: "代码", Align: "left"},
					{Title: "名称", Align: "left"},
					{Title: "对倒", Align: "left"},
					{Title: "大单净卖(万)", Align: "right", Signed: true},
					{Title: "占成交额", Align: "right"},
					{Title: "总成交额(万)", Align: "right"},
				},
			}
			for _, r := range sellRows {
				table.Rows = append(table.Rows, []string{
					r.StockCode, r.StockName, orderFlowWashTradeFlag(r),
					fmt.Sprintf("%.0f", r.BigNetAmount/1e4),
					fmt.Sprintf("%.1f%%", r.BigNetRatio*100),
					fmt.Sprintf("%.0f", r.TotalAmount/1e4),
				})
			}
			report.Sections = append(report.Sections, models.OrderFlowDailyReportSection{
				Key: "bigSellTop", Title: "七、主力大单净卖额 TOP10（出货预警）", Table: table,
			})
		}
	}

	// 8. 资金信号变化（首次转正 / 连续吸筹中断）
	report.Sections = append(report.Sections, buildOrderFlowSignalChangeSection(allRows, allRowsErr, prevDate, prevRows, prev2Rows, boards))

	// 9. 背离检测（大单与主动盘方向背离）
	report.Sections = append(report.Sections, buildOrderFlowDivergenceSection(allRows, allRowsErr, boards))
	return report
}

// ---------- 对倒嫌疑判定 ----------

const (
	// orderFlowWashMinParticipation 大单双向参与度门槛：(大单买额+大单卖额)/成交额 ≥ 35%
	orderFlowWashMinParticipation = 0.35
	// orderFlowWashMinBalance 大单双向均衡度门槛：较小边/较大边 ≥ 0.75（多空比 0.75~1.33）
	orderFlowWashMinBalance = 0.75
	// orderFlowWashMaxNetRatio 净买额占比绝对值上限：|大单净买额|/成交额 ≤ 3%
	orderFlowWashMaxNetRatio = 0.03
	// orderFlowWashMinBigCount 大单买/卖笔数下限，避免单笔对倒误报
	orderFlowWashMinBigCount = 3
)

// orderFlowWashTradeMetrics 计算对倒嫌疑指标：
// participation = (大单买额+大单卖额)/成交额（大单参与度）
// balance = min(大单买额, 大单卖额)/max(...)（双向均衡度，1=完全对称）
// suspected = 流动性达标 && 参与度≥35% && 均衡度≥0.75 && |净买额占比|≤3% && 双边大单笔数≥3
func orderFlowWashTradeMetrics(r models.OrderFlowMarketDaily) (participation, balance float64, suspected bool) {
	if r.TotalAmount < orderFlowDailyReportMinAmount || r.BigBuyAmount <= 0 || r.BigSellAmount <= 0 {
		return 0, 0, false
	}
	participation = (r.BigBuyAmount + r.BigSellAmount) / r.TotalAmount
	big, small := r.BigBuyAmount, r.BigSellAmount
	if small > big {
		big, small = small, big
	}
	balance = small / big
	suspected = participation >= orderFlowWashMinParticipation &&
		balance >= orderFlowWashMinBalance &&
		math.Abs(r.BigNetRatio) <= orderFlowWashMaxNetRatio &&
		r.BigBuyCount >= orderFlowWashMinBigCount &&
		r.BigSellCount >= orderFlowWashMinBigCount
	return participation, balance, suspected
}

func orderFlowWashTradeFlag(r models.OrderFlowMarketDaily) string {
	if _, _, ok := orderFlowWashTradeMetrics(r); ok {
		return "⚠️对倒嫌疑"
	}
	return "-"
}

// buildOrderFlowWashTradeSection 生成对倒嫌疑分节：按大单参与度降序取前 15 只。
func buildOrderFlowWashTradeSection(allRows []models.OrderFlowMarketDaily, loadErr error, boards []string) models.OrderFlowDailyReportSection {
	sec := models.OrderFlowDailyReportSection{
		Key:   "washTradeSuspect",
		Title: "五、对倒嫌疑标记（大单双向活跃、净买额接近 0）",
	}
	if loadErr != nil {
		logger.SugaredLogger.Warnf("订单流报告对倒标记查询失败: %v", loadErr)
		sec.Lines = []string{fmt.Sprintf("对倒标记读取失败：%v", loadErr)}
		return sec
	}
	type washRow struct {
		row           models.OrderFlowMarketDaily
		participation float64
		balance       float64
	}
	var list []washRow
	for _, r := range allRows {
		if !orderFlowBoardsMatch("", r.StockCode, boards) {
			continue
		}
		if p, b, ok := orderFlowWashTradeMetrics(r); ok {
			list = append(list, washRow{row: r, participation: p, balance: b})
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].participation != list[j].participation {
			return list[i].participation > list[j].participation
		}
		return list[i].row.TotalAmount > list[j].row.TotalAmount
	})
	totalMatched := len(list)
	if len(list) > 15 {
		list = list[:15]
	}
	sec.Lines = []string{
		fmt.Sprintf("判定口径：成交额≥%.0f万，大单参与度(买+卖)/成交额≥%.0f%%，双向均衡度(小/大)≥%.2f，|大单净买额|/成交额≤%.0f%%，大单买卖笔数均≥%d；命中 %d 只（展示前 15，按参与度降序）",
			orderFlowDailyReportMinAmount/1e4, orderFlowWashMinParticipation*100, orderFlowWashMinBalance,
			orderFlowWashMaxNetRatio*100, orderFlowWashMinBigCount, totalMatched),
	}
	if len(list) == 0 {
		sec.Lines = append(sec.Lines, "当日暂无命中对倒嫌疑条件的标的")
		return sec
	}
	table := &models.OrderFlowDailyReportTable{
		Columns: []models.OrderFlowDailyReportColumn{
			{Title: "代码", Align: "left"},
			{Title: "名称", Align: "left"},
			{Title: "总成交额(万)", Align: "right"},
			{Title: "大单买入(万)", Align: "right"},
			{Title: "大单卖出(万)", Align: "right"},
			{Title: "大单参与度", Align: "right"},
			{Title: "双向均衡度", Align: "right"},
			{Title: "大单净买(万)", Align: "right", Signed: true},
		},
	}
	for _, it := range list {
		r := it.row
		table.Rows = append(table.Rows, []string{
			r.StockCode, r.StockName,
			fmt.Sprintf("%.0f", r.TotalAmount/1e4),
			fmt.Sprintf("%.0f", r.BigBuyAmount/1e4),
			fmt.Sprintf("%.0f", r.BigSellAmount/1e4),
			fmt.Sprintf("%.1f%%", it.participation*100),
			fmt.Sprintf("%.2f", it.balance),
			fmt.Sprintf("%.0f", r.BigNetAmount/1e4),
		})
	}
	sec.Table = table
	return sec
}

// ---------- 板块资金排行 ----------

func buildOrderFlowBoardRankingSection(allRows []models.OrderFlowMarketDaily, loadErr error, boards []string) models.OrderFlowDailyReportSection {
	sec := models.OrderFlowDailyReportSection{
		Key:   "boardRanking",
		Title: "二、板块资金排行（大单净买额降序）",
	}
	if loadErr != nil {
		logger.SugaredLogger.Warnf("订单流报告板块排行查询失败: %v", loadErr)
		sec.Lines = []string{fmt.Sprintf("板块资金排行读取失败：%v", loadErr)}
		return sec
	}
	type boardStat struct {
		name      string
		count     int
		netBuy    int
		netSum    float64
		amountSum float64
	}
	stats := make(map[string]*boardStat, len(orderFlowBoards))
	for _, b := range orderFlowBoards {
		stats[b] = &boardStat{name: b}
	}
	for _, r := range allRows {
		if !orderFlowBoardsMatch("", r.StockCode, boards) {
			continue
		}
		st := stats[stockBoardOfCode(r.StockCode)]
		if st == nil {
			continue
		}
		st.count++
		st.netSum += r.BigNetAmount
		st.amountSum += r.TotalAmount
		if r.BigNetAmount > 0 {
			st.netBuy++
		}
	}
	var list []*boardStat
	for _, b := range orderFlowBoards {
		if st := stats[b]; st != nil && st.count > 0 {
			list = append(list, st)
		}
	}
	if len(list) == 0 {
		sec.Lines = []string{"当前范围内暂无板块数据"}
		return sec
	}
	sort.SliceStable(list, func(i, j int) bool {
		return list[i].netSum > list[j].netSum
	})
	table := &models.OrderFlowDailyReportTable{
		Columns: []models.OrderFlowDailyReportColumn{
			{Title: "板块", Align: "left"},
			{Title: "标的数", Align: "right"},
			{Title: "大单净买(亿)", Align: "right", Signed: true},
			{Title: "净买占比", Align: "right"},
			{Title: "大单净买/成交额", Align: "right"},
			{Title: "成交额(亿)", Align: "right"},
		},
	}
	var best, worst *boardStat
	for _, st := range list {
		netBuyPct := 0.0
		if st.count > 0 {
			netBuyPct = float64(st.netBuy) / float64(st.count) * 100
		}
		netRatio := 0.0
		if st.amountSum > 0 {
			netRatio = st.netSum / st.amountSum * 100
		}
		table.Rows = append(table.Rows, []string{
			st.name,
			fmt.Sprintf("%d", st.count),
			fmt.Sprintf("%.2f", st.netSum/1e8),
			fmt.Sprintf("%.1f%%", netBuyPct),
			fmt.Sprintf("%.1f%%", netRatio),
			fmt.Sprintf("%.2f", st.amountSum/1e8),
		})
		if best == nil || st.netSum > best.netSum {
			best = st
		}
		if worst == nil || st.netSum < worst.netSum {
			worst = st
		}
	}
	if best != nil && worst != nil && best != worst {
		sec.Lines = []string{
			fmt.Sprintf("资金最强板块：%s（大单净买 %.2f 亿元）；最弱：%s（%.2f 亿元）",
				best.name, best.netSum/1e8, worst.name, worst.netSum/1e8),
		}
	}
	sec.Table = table
	return sec
}

// ---------- 连续吸筹（优先 5 日，不足时回退 3 日） ----------

func buildOrderFlowConsecutiveSection(tradeDate string, boards []string) models.OrderFlowDailyReportSection {
	days := 3
	availableDays := 0
	if dates, err := db.ListOrderFlowDataDates(); err == nil {
		for _, d := range dates {
			if d <= tradeDate {
				availableDays++
			}
		}
		if availableDays >= 5 {
			days = 5
		}
	}
	if availableDays > 0 && availableDays < 3 {
		return models.OrderFlowDailyReportSection{
			Key:   "consecutiveNetBuy",
			Title: "六、连续吸筹（趋势吸筹）",
			Lines: []string{fmt.Sprintf("数据积累不足 3 个交易日（当前 %d 个），该维度自第 3 个采集日起生效", availableDays)},
		}
	}
	title := fmt.Sprintf("六、连续 %d 日大单净买为正（趋势吸筹）", days)
	rows, err := db.QueryOrderFlowConsecutiveNetBuy(tradeDate, days, orderFlowDailyReportMinAmount, 200)
	if err != nil {
		logger.SugaredLogger.Warnf("订单流报告连续%d日查询失败: %v", days, err)
		return models.OrderFlowDailyReportSection{
			Key:   "consecutiveNetBuy",
			Title: title,
			Lines: []string{fmt.Sprintf("连续吸筹维度读取失败：%v", err)},
		}
	}
	var top []models.ConsecutiveNetBuyRow
	for _, r := range rows {
		if orderFlowBoardsMatch("", r.StockCode, boards) {
			top = append(top, r)
			if len(top) >= 15 {
				break
			}
		}
	}
	if len(top) == 0 {
		lines := []string{fmt.Sprintf("暂无连续 %d 日大单净买为正且每日成交额≥%.0f万的标的", days, orderFlowDailyReportMinAmount/1e4)}
		if days == 3 && availableDays > 0 && availableDays < 5 {
			lines = append(lines, fmt.Sprintf("当前仅积累 %d 个交易日（不足 5 日），暂按连续 3 日展示；满 5 日后自动切换为连续 5 日口径", availableDays))
		}
		return models.OrderFlowDailyReportSection{Key: "consecutiveNetBuy", Title: title, Lines: lines}
	}
	table := &models.OrderFlowDailyReportTable{
		Columns: []models.OrderFlowDailyReportColumn{
			{Title: "代码", Align: "left"},
			{Title: "名称", Align: "left"},
			{Title: "连续天数", Align: "right"},
			{Title: "累计大单净买(万)", Align: "right", Signed: true},
			{Title: "日均成交额(万)", Align: "right"},
		},
	}
	for _, r := range top {
		table.Rows = append(table.Rows, []string{
			r.StockCode, r.StockName,
			fmt.Sprintf("%d", r.Days),
			fmt.Sprintf("%.0f", r.TotalNet/1e4),
			fmt.Sprintf("%.0f", r.TotalAmount/1e4),
		})
	}
	sec := models.OrderFlowDailyReportSection{Key: "consecutiveNetBuy", Title: title, Table: table}
	if days == 3 && availableDays > 0 && availableDays < 5 {
		sec.Lines = []string{fmt.Sprintf("当前仅积累 %d 个交易日（不足 5 日），暂按连续 3 日展示；满 5 日后自动切换为连续 5 日口径", availableDays)}
	}
	return sec
}

// ---------- 日环比 / 信号变化 / 背离检测 ----------

// orderFlowPriorRows 返回 tradeDate 之前最近两个有数据的交易日及其日报行（prevDate 为最近一日）。
func orderFlowPriorRows(tradeDate string) (prevDate string, prevRows, prev2Rows []models.OrderFlowMarketDaily) {
	dates, err := db.ListOrderFlowDataDates()
	if err != nil {
		return "", nil, nil
	}
	var prior []string
	for _, d := range dates {
		if d < tradeDate {
			prior = append(prior, d)
			if len(prior) >= 2 {
				break
			}
		}
	}
	if len(prior) == 0 {
		return "", nil, nil
	}
	prevDate = prior[0]
	if rows, err := db.LoadOrderFlowMarketDaily(prevDate); err == nil {
		prevRows = rows
	}
	if len(prior) > 1 {
		if rows, err := db.LoadOrderFlowMarketDaily(prior[1]); err == nil {
			prev2Rows = rows
		}
	}
	return prevDate, prevRows, prev2Rows
}

func orderFlowRowsByCode(rows []models.OrderFlowMarketDaily) map[string]models.OrderFlowMarketDaily {
	m := make(map[string]models.OrderFlowMarketDaily, len(rows))
	for _, r := range rows {
		m[r.StockCode] = r
	}
	return m
}

// orderFlowTopByBigNet 按大单净买额降序取前 topN（流动性≥3000万、按板块过滤，与榜单同口径）。
func orderFlowTopByBigNet(rows []models.OrderFlowMarketDaily, boards []string, topN int) []models.OrderFlowMarketDaily {
	if len(rows) == 0 {
		return nil
	}
	filtered := make([]models.OrderFlowMarketDaily, 0, len(rows))
	for _, r := range rows {
		if r.TotalAmount >= orderFlowDailyReportMinAmount && orderFlowBoardsMatch("", r.StockCode, boards) {
			filtered = append(filtered, r)
		}
	}
	sort.SliceStable(filtered, func(i, j int) bool {
		if filtered[i].BigNetAmount != filtered[j].BigNetAmount {
			return filtered[i].BigNetAmount > filtered[j].BigNetAmount
		}
		return filtered[i].TotalAmount > filtered[j].TotalAmount
	})
	if len(filtered) > topN {
		filtered = filtered[:topN]
	}
	return filtered
}

// buildOrderFlowSignalChangeSection 生成资金信号变化分节：
// 首次转正 = 今日大单净买>0 且上一交易日大单净买<0；
// 连续吸筹中断 = 前一日及前二日大单净买均>0（至少连续2日）且今日大单净买<0。
func buildOrderFlowSignalChangeSection(allRows []models.OrderFlowMarketDaily, loadErr error, prevDate string, prevRows, prev2Rows []models.OrderFlowMarketDaily, boards []string) models.OrderFlowDailyReportSection {
	sec := models.OrderFlowDailyReportSection{
		Key:   "signalChange",
		Title: "八、资金信号变化（首次转正 / 连续吸筹中断）",
	}
	if loadErr != nil {
		sec.Lines = []string{fmt.Sprintf("信号变化读取失败：%v", loadErr)}
		return sec
	}
	if prevDate == "" || len(prevRows) == 0 {
		sec.Lines = []string{"上一交易日数据不足，暂无法计算首次转正与连续吸筹中断信号"}
		return sec
	}
	prevByCode := orderFlowRowsByCode(prevRows)
	prev2ByCode := orderFlowRowsByCode(prev2Rows)
	type changeRow struct {
		kind     string
		row      models.OrderFlowMarketDaily
		prevNet  float64
		prevDays int
	}
	var turnPositive []changeRow
	var interrupted []changeRow
	for _, r := range allRows {
		if r.TotalAmount < orderFlowDailyReportMinAmount || !orderFlowBoardsMatch("", r.StockCode, boards) {
			continue
		}
		prev, ok := prevByCode[r.StockCode]
		if !ok {
			continue
		}
		if r.BigNetAmount > 0 && prev.BigNetAmount < 0 {
			turnPositive = append(turnPositive, changeRow{kind: "首次转正", row: r, prevNet: prev.BigNetAmount})
			continue
		}
		if r.BigNetAmount < 0 && prev.BigNetAmount > 0 {
			streak := 1
			if prev2, ok2 := prev2ByCode[r.StockCode]; ok2 && prev2.BigNetAmount > 0 {
				streak = 2
			}
			if streak >= 2 {
				interrupted = append(interrupted, changeRow{
					kind: fmt.Sprintf("吸筹中断(前%d日净买)", streak), row: r, prevNet: prev.BigNetAmount, prevDays: streak,
				})
			}
		}
	}
	sort.SliceStable(turnPositive, func(i, j int) bool {
		return turnPositive[i].row.BigNetAmount > turnPositive[j].row.BigNetAmount
	})
	sort.SliceStable(interrupted, func(i, j int) bool {
		return interrupted[i].row.BigNetAmount < interrupted[j].row.BigNetAmount
	})
	sec.Lines = []string{
		fmt.Sprintf("对比上一交易日 %s：首次由负转正 %d 只；连续吸筹中断（前%d日净买、今日转净卖）%d 只（展示前 20）",
			prevDate, len(turnPositive), 2, len(interrupted)),
	}
	combined := make([]changeRow, 0, len(turnPositive)+len(interrupted))
	combined = append(combined, turnPositive...)
	combined = append(combined, interrupted...)
	if len(combined) == 0 {
		sec.Lines = append(sec.Lines, "当日未出现首次转正或连续吸筹中断信号")
		return sec
	}
	if len(combined) > 20 {
		combined = combined[:20]
	}
	table := &models.OrderFlowDailyReportTable{
		Columns: []models.OrderFlowDailyReportColumn{
			{Title: "类型", Align: "left"},
			{Title: "代码", Align: "left"},
			{Title: "名称", Align: "left"},
			{Title: "今日大单净买(万)", Align: "right", Signed: true},
			{Title: "昨日大单净买(万)", Align: "right", Signed: true},
			{Title: "今日占成交额", Align: "right"},
			{Title: "今日成交额(万)", Align: "right"},
		},
	}
	for _, it := range combined {
		r := it.row
		table.Rows = append(table.Rows, []string{
			it.kind, r.StockCode, r.StockName,
			fmt.Sprintf("%.0f", r.BigNetAmount/1e4),
			fmt.Sprintf("%.0f", it.prevNet/1e4),
			fmt.Sprintf("%.1f%%", r.BigNetRatio*100),
			fmt.Sprintf("%.0f", r.TotalAmount/1e4),
		})
	}
	sec.Table = table
	return sec
}

// buildOrderFlowDivergenceSection 生成背离检测分节：
// A 大单吸筹·主动盘抛压：大单净买额>0 且 净主动量 Delta<0；
// B 主动买盘·大单出货：大单净买额<0 且 净主动量 Delta>0。
// 均要求成交额≥3000万 且 |大单净买额|/成交额 ≥ 3%，避免微小噪音。
func buildOrderFlowDivergenceSection(allRows []models.OrderFlowMarketDaily, loadErr error, boards []string) models.OrderFlowDailyReportSection {
	sec := models.OrderFlowDailyReportSection{
		Key:   "divergence",
		Title: "九、背离检测（大单与主动盘方向背离）",
	}
	if loadErr != nil {
		sec.Lines = []string{fmt.Sprintf("背离检测读取失败：%v", loadErr)}
		return sec
	}
	type divRow struct {
		kind string
		row  models.OrderFlowMarketDaily
	}
	var absorbDiv, sellDiv []divRow
	for _, r := range allRows {
		if r.TotalAmount < orderFlowDailyReportMinAmount || !orderFlowBoardsMatch("", r.StockCode, boards) {
			continue
		}
		if math.Abs(r.BigNetRatio) < 0.03 {
			continue
		}
		if r.BigNetAmount > 0 && r.DeltaVol < 0 {
			absorbDiv = append(absorbDiv, divRow{kind: "大单吸筹·主动盘抛压", row: r})
		} else if r.BigNetAmount < 0 && r.DeltaVol > 0 {
			sellDiv = append(sellDiv, divRow{kind: "主动买盘·大单出货", row: r})
		}
	}
	sort.SliceStable(absorbDiv, func(i, j int) bool {
		return absorbDiv[i].row.BigNetAmount > absorbDiv[j].row.BigNetAmount
	})
	sort.SliceStable(sellDiv, func(i, j int) bool {
		return sellDiv[i].row.BigNetAmount < sellDiv[j].row.BigNetAmount
	})
	sec.Lines = []string{
		fmt.Sprintf("判定口径：成交额≥%.0f万且|大单净买额|/成交额≥3%%；大单吸筹·主动盘抛压 %d 只（大单净买但主动卖量占优，主力承接/吸筹背离）；主动买盘·大单出货 %d 只（主动买量占优但大单净卖，拉高派发/分歧风险）；各展示前 10",
			orderFlowDailyReportMinAmount/1e4, len(absorbDiv), len(sellDiv)),
	}
	combined := make([]divRow, 0, 20)
	if len(absorbDiv) > 10 {
		combined = append(combined, absorbDiv[:10]...)
	} else {
		combined = append(combined, absorbDiv...)
	}
	if len(sellDiv) > 10 {
		combined = append(combined, sellDiv[:10]...)
	} else {
		combined = append(combined, sellDiv...)
	}
	if len(combined) == 0 {
		sec.Lines = append(sec.Lines, "当日暂无满足条件的大单/主动盘方向背离标的")
		return sec
	}
	table := &models.OrderFlowDailyReportTable{
		Columns: []models.OrderFlowDailyReportColumn{
			{Title: "类型", Align: "left"},
			{Title: "代码", Align: "left"},
			{Title: "名称", Align: "left"},
			{Title: "大单净买(万)", Align: "right", Signed: true},
			{Title: "净主动量(手)", Align: "right"},
			{Title: "占成交额", Align: "right"},
			{Title: "成交额(万)", Align: "right"},
		},
	}
	for _, it := range combined {
		r := it.row
		table.Rows = append(table.Rows, []string{
			it.kind, r.StockCode, r.StockName,
			fmt.Sprintf("%.0f", r.BigNetAmount/1e4),
			fmt.Sprintf("%d", r.DeltaVol),
			fmt.Sprintf("%.1f%%", r.BigNetRatio*100),
			fmt.Sprintf("%.0f", r.TotalAmount/1e4),
		})
	}
	sec.Table = table
	return sec
}

// filterOrderFlowBoardRows 按板块过滤日报行并截断 topN（保持原有排序）。
func filterOrderFlowBoardRows(rows []models.OrderFlowMarketDaily, boards []string, topN int) []models.OrderFlowMarketDaily {
	var out []models.OrderFlowMarketDaily
	for _, r := range rows {
		if orderFlowBoardsMatch("", r.StockCode, boards) {
			out = append(out, r)
			if len(out) >= topN {
				break
			}
		}
	}
	return out
}
