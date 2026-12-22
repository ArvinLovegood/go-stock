package agent

// recommend_backtest.go — AI 推荐效果回测（P3）。
//
// 把 AiRecommendStocks 的历史推荐与"推荐后 N 个交易日实际涨跌"对比，
// 计算个股收益率、基准（沪深300）收益率与超额收益，写入 ai_recommend_backtest，
// 供前端展示"AI 历史上推荐准不准"，并把"连续表现差/好"沉淀进学习经验，形成判断质量闭环。
//
// 设计原则：
//   - 复用 FetchKLineWithFallback 拉日 K，不新造行情源
//   - 低频：仅对"已过 N 交易日"且未回测的记录计算；避免每次对话触发
//   - 相对收益（vs 基准）而非绝对收益，缓解大盘时点偏差（见方案 7.1）
//   - 失败单条跳过，不阻断整体；无足够数据（推荐太近）自动跳过

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-stock/backend/data"
	"go-stock/backend/data/assistant"
	klineapi "go-stock/backend/data/kline"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"

	"gorm.io/gorm"
)

// applyBacktestPeriodFilter 按持有期过滤回测行；periodDays<=0 表示不过滤（全部周期）。
func applyBacktestPeriodFilter(q *gorm.DB, periodDays int) *gorm.DB {
	if periodDays > 0 {
		return q.Where("period_days = ?", periodDays)
	}
	return q
}

// backtestRunLock 串行化回测：定时任务/启动补偿与前端「执行回测」可能并发进入，
// 并发时两者都先查"已回测集合"再写库，会让同一条推荐被重复计数（污染胜率统计）。
var backtestRunLock sync.Mutex

// statsCacheKey 统计缓存键（持有期维度；-1 表示混合全部周期）。
type statsCacheKey int

// backtestStatsCache 统计结果缓存：BacktestStats 全量加载 9.5 万行 + 三遍大文本哈希，
// 每次进页面/切换周期都重算一遍（数百 ms 级）。回测数据只在执行回测/回填后变化，
// 故按持有期缓存结果，回测完成后统一失效，页面读取变为 O(1)。
var (
	backtestStatsCacheMu sync.RWMutex
	backtestStatsCache   = map[statsCacheKey]*BacktestStats{}
	// backtestTemplateStatsCache 模板统计缓存（与主统计同生命周期失效）
	backtestTemplateStatsCache = map[statsCacheKey][]*TemplateStat{}
)

// invalidateBacktestStatsCache 回测数据变更后清空统计缓存。
func invalidateBacktestStatsCache() {
	backtestStatsCacheMu.Lock()
	backtestStatsCache = map[statsCacheKey]*BacktestStats{}
	backtestTemplateStatsCache = map[statsCacheKey][]*TemplateStat{}
	backtestStatsCacheMu.Unlock()
}

// RecommendBacktestApi 推荐回测 API（Wails 绑定）
type RecommendBacktestApi struct{}

// NewRecommendBacktestApi 构造推荐回测 API 实例
func NewRecommendBacktestApi() *RecommendBacktestApi {
	return &RecommendBacktestApi{}
}

// 沪深300 基准指数代码（有沪市镜像，走 MAC 主客户端/K线正常路径）
const backtestBenchmarkCode = "000300.SH"

// 回测规模与预算：
//   - 手动入口（前端按钮）用 TryLock：已有任务在执行时立即返回，避免用户长时间等待
//   - 定时入口（cron）用 Lock 排队：并发时等待而非跳过，保证全部历史推荐最终都被覆盖
const (
	backtestManualBudget = 5 * time.Minute  // 手动执行的时间预算
	backtestCronBudget   = 20 * time.Minute // 定时任务的时间预算（需覆盖全部历史推荐）
	// 单只股票单次最多拉取的日 K 根数（≈20 年）。老推荐的推荐日可能在很久以前，
	// 上限过小会导致取不到推荐日而被永久跳过。
	backtestMaxKLineLimit = 5000
)

// RunBacktest 手动执行回测（前端「执行回测」按钮）：并发时直接返回，受手动时间预算约束。
// periodDays <=0 时默认 5。
func (a *RecommendBacktestApi) RunBacktest(periodDays int) (string, error) {
	// 已有回测在执行时直接返回，避免并发重复写入（定时任务常驻后该场景变常见）
	if !backtestRunLock.TryLock() {
		logger.SugaredLogger.Info("推荐回测已在执行中，本次跳过")
		return "回测正在执行中，请稍后再试", nil
	}
	defer backtestRunLock.Unlock()
	return a.runBacktest(periodDays, backtestManualBudget)
}

// RunBacktestFull 定时任务执行回测：并发时排队等待（不跳过），预算更宽且不限条数，
// 用于把全部历史推荐（含 DataTime 为空的存量记录）逐步覆盖完整。
func (a *RecommendBacktestApi) RunBacktestFull(periodDays int) (string, error) {
	backtestRunLock.Lock()
	defer backtestRunLock.Unlock()
	return a.runBacktest(periodDays, backtestCronBudget)
}

// backtestCandidate 一条待回测推荐及其取数参数。
type backtestCandidate struct {
	rec     models.AiRecommendStocks
	recTime time.Time // 推荐时间（DataTime，缺失时退回 CreatedAt）
	recDate time.Time // 推荐基准日（按日截断，用于定位 K 线下标）
	limit   int       // 需拉取的日 K 根数
}

// runBacktest 核心回测流程：筛出「已满持有期且当前持有期未回测」的推荐逐条核算并写库。
// 不再限制单次条数，改用时间预算控制耗时；沪深300 基准 K 线在整轮只拉取一次。
func (a *RecommendBacktestApi) runBacktest(periodDays int, budget time.Duration) (string, error) {
	if periodDays <= 0 {
		periodDays = 5
	}
	if periodDays > 60 {
		periodDays = 60
	}

	// 已回测的 recommendID 排除集合（限定当前持有期）：同一推荐的 3/5/10/20/30 日持有期
	// 需要分别核算，故按"推荐 + 周期"去重，而非仅按推荐去重
	var doneIDs []uint
	applyBacktestPeriodFilter(db.Dao.Model(&models.AiRecommendBacktest{}), periodDays).
		Pluck("recommend_id", &doneIDs)
	doneSet := make(map[uint]bool, len(doneIDs))
	for _, id := range doneIDs {
		doneSet[id] = true
	}

	// 取全部推荐：data_time 为空（存量记录）的排在最前，避免因时间预算耗尽而长期轮不到它们
	var recs []models.AiRecommendStocks
	if err := db.Dao.Model(&models.AiRecommendStocks{}).
		Order("data_time is null desc, data_time desc").Find(&recs).Error; err != nil {
		return "", fmt.Errorf("查询推荐记录失败: %w", err)
	}

	now := time.Now()
	deadline := now.Add(budget)

	// 收集候选并计算所需 K 线长度；基准 K 线按最长需求一次拉取
	candidates := make([]backtestCandidate, 0, len(recs))
	maxLimit := 0
	for _, r := range recs {
		if doneSet[r.ID] {
			continue
		}
		rt, ok := recommendTime(r)
		if !ok {
			// DataTime 与 CreatedAt 均为空：无基准日可用，无法回测
			logger.SugaredLogger.Debugf("回测跳过 %s(%s): 推荐时间为空", r.StockName, r.StockCode)
			continue
		}
		lim := backtestKLineLimit(rt, periodDays, now)
		if lim > maxLimit {
			maxLimit = lim
		}
		candidates = append(candidates, backtestCandidate{
			rec:     r,
			recTime: rt,
			recDate: rt.Truncate(24 * time.Hour),
			limit:   lim,
		})
	}
	if len(candidates) == 0 {
		return "暂无可回测的推荐记录（可能均已回测或暂无推荐）", nil
	}

	benchBars := fetchBenchmarkBars(maxLimit)

	var total, win, skip, remaining int
	for i, c := range candidates {
		if time.Now().After(deadline) {
			remaining = len(candidates) - i
			logger.SugaredLogger.Infof("推荐回测达到时间预算(%s)，剩余 %d 条待下次执行", budget, remaining)
			break
		}
		isWin, err := a.backtestOne(c, periodDays, benchBars)
		if err != nil {
			skip++
			logger.SugaredLogger.Debugf("回测跳过 %s(%s): %v", c.rec.StockName, c.rec.StockCode, err)
			continue
		}
		total++
		if isWin {
			win++
		}
	}

	// 回填同日横截面调整列：个股收益 − 同一(推荐日,持有期)推荐集合的平均收益，
	// 剔除当日普涨/普跌等环境因素，避免把环境变化误读为提示词效果。
	if total > 0 {
		a.recomputeCrossSectionAdj(periodDays)
	}
	// 回测数据已变化：清空统计缓存（下次页面读取重新计算）
	invalidateBacktestStatsCache()

	if total == 0 {
		msg := "暂无可回测的推荐记录（可能均已回测或暂无推荐）"
		if skip > 0 {
			msg = fmt.Sprintf("本次无可回测记录（%d 条因数据不足/时间过近跳过）", skip)
		}
		if remaining > 0 {
			msg += fmt.Sprintf("，剩余 %d 条待下次执行", remaining)
		}
		return msg, nil
	}

	msg := fmt.Sprintf("回测完成：共 %d 条，其中 %d 条为正收益（胜率 %.1f%%），%d 条因数据不足跳过",
		total, win, float64(win)/float64(total)*100, skip)
	if remaining > 0 {
		msg += fmt.Sprintf("，剩余 %d 条待下次执行", remaining)
	}
	return msg, nil
}

// recommendTime 返回推荐的基准时间：DataTime 为空（存量/异常数据）时退回 CreatedAt，
// 两者皆空返回 false。避免 DataTime 为空的历史推荐被永久跳过。
func recommendTime(r models.AiRecommendStocks) (time.Time, bool) {
	if r.DataTime != nil && !r.DataTime.IsZero() {
		return *r.DataTime, true
	}
	if !r.CreatedAt.IsZero() {
		return r.CreatedAt, true
	}
	return time.Time{}, false
}

// backtestKLineLimit 计算覆盖「推荐日至今 + 持有期」所需的日 K 根数。
// 上限取 backtestMaxKLineLimit，保证多年前的老推荐也能取到推荐日所在区间。
func backtestKLineLimit(recTime time.Time, periodDays int, now time.Time) int {
	daysBetween := int(now.Sub(recTime).Hours() / 24)
	limit := daysBetween + periodDays + 10
	if limit < 60 {
		limit = 60
	}
	if limit > backtestMaxKLineLimit {
		limit = backtestMaxKLineLimit
	}
	return limit
}

// fetchBenchmarkBars 拉取沪深300 基准日 K（整轮回测只调用一次，供所有推荐复用）；
// 失败返回 nil，此时基准收益按 0 计（与逐条拉取失败的降级行为一致）。
func fetchBenchmarkBars(limit int) []data.KLineData {
	res := klineapi.FetchKLineWithFallback(backtestBenchmarkCode, "沪深300", "101", limit, "")
	if res == nil || res.Data == nil {
		logger.SugaredLogger.Warnf("回测基准(沪深300)K线获取失败，基准收益按 0 计")
		return nil
	}
	return *res.Data
}

// backtestOne 对单条推荐执行回测并写库，返回是否为正向收益。数据不足返回 error（调用方跳过）。
func (a *RecommendBacktestApi) backtestOne(c backtestCandidate, periodDays int, benchBars []data.KLineData) (bool, error) {
	r, recDate := c.rec, c.recDate

	stockRes := klineapi.FetchKLineWithFallback(r.StockCode, r.StockName, "101", c.limit, "")
	if stockRes == nil || stockRes.Data == nil || len(*stockRes.Data) == 0 {
		return false, fmt.Errorf("个股K线为空")
	}
	stockBars := *stockRes.Data

	baseIdx, endIdx := findBacktestRange(stockBars, recDate, periodDays)
	if baseIdx < 0 || endIdx < 0 {
		return false, fmt.Errorf("推荐日(%s)之后不足 %d 个交易日", recDate.Format("2006-01-02"), periodDays)
	}

	baseClose, err := parsePrice(stockBars[baseIdx].Close)
	if err != nil || baseClose <= 0 {
		return false, fmt.Errorf("基准日收盘价无效")
	}
	endClose, err := parsePrice(stockBars[endIdx].Close)
	if err != nil || endClose <= 0 {
		return false, fmt.Errorf("期末收盘价无效")
	}

	returnPct := (endClose - baseClose) / baseClose * 100

	// 基准：沪深300 同期收益率（按相同两个交易日对齐）
	benchPct := 0.0
	if bi, ei := findBacktestRange(benchBars, recDate, periodDays); bi >= 0 && ei >= 0 {
		if b, err1 := parsePrice(benchBars[bi].Close); err1 == nil && b > 0 {
			if e, err2 := parsePrice(benchBars[ei].Close); err2 == nil && e > 0 {
				benchPct = (e - b) / b * 100
			}
		}
	}

	excessPct := returnPct - benchPct
	outcome := "lose"
	if returnPct >= 0 {
		outcome = "win"
	}

	// 推荐价优先取建议买入价下限，否则用基准日收盘
	recPrice := r.RecommendBuyPriceMin
	if recPrice <= 0 {
		recPrice = baseClose
	}

	// 建议买入价相对推荐日收盘的折溢价（%）：负=折价（低于现价），正=溢价（追高）。
	// 买入价缺失（Min<=0）时视为平价 0，避免污染折价档位分布。
	buyPremiumPct := 0.0
	if mid := recommendBuyPriceMid(r); mid > 0 {
		buyPremiumPct = (mid - baseClose) / baseClose * 100
	}

	bt := models.AiRecommendBacktest{
		RecommendID:    r.ID,
		StockCode:      r.StockCode,
		StockName:      r.StockName,
		Rating:         r.Rating,
		PeriodDays:     periodDays,
		RecommendTime:  c.recTime,
		RecommendPrice: recPrice,
		EndPrice:       endClose,
		ReturnPct:      round2(returnPct),
		BenchmarkPct:   round2(benchPct),
		ExcessPct:      round2(excessPct),
		Outcome:        outcome,
		ModelName:      r.ModelName,
		ConfigName:     r.ConfigName,
		SystemPrompt:   r.SystemPrompt,
		UserPrompt:     r.UserPrompt,
		BuyPremiumPct:  round2(buyPremiumPct),
	}
	// 快照提示词哈希与模板版本：优先取推荐记录中的新字段，缺失时按提示词文本兜底反算，
	// 保证存量记录也能在提示词维度被归因（Resolution 见 3/11.8% 可追溯问题）。
	bt.PromptHash = r.PromptHash
	if bt.PromptHash == "" {
		bt.PromptHash = assistant.ShortPromptHash(r.SystemPrompt)
	}
	bt.SysPromptVersion = r.SysPromptVersion
	// 快照模板 ID：推荐记录缺失时（存量/旧路径）按提示词前缀反查兜底
	bt.SysPromptId = r.SysPromptId
	if bt.SysPromptId == 0 {
		bt.SysPromptId = matchPromptTemplateID(r.SystemPrompt)
	}
	bt.UserPromptId = r.UserPromptId
	if bt.UserPromptId == 0 {
		bt.UserPromptId = matchUserPromptTemplateID(r.UserPrompt)
	}
	// 快照技能 ID（目录名，逗号分隔；空=未使用技能）。存量记录无此字段时留空，
	// 技能维度统计仅覆盖技能推荐的新记录。
	bt.SkillId = strings.TrimSpace(r.SkillId)
	if err := db.Dao.Create(&bt).Error; err != nil {
		return false, fmt.Errorf("写入回测结果失败: %w", err)
	}
	return outcome == "win", nil
}

// findBacktestRange 在日 K 列表中找到推荐日（或之后首个交易日）的基准下标与
// periodDays 个交易日之后的下标。返回 (-1,-1) 表示数据不足。
func findBacktestRange(bars []data.KLineData, recDate time.Time, periodDays int) (baseIdx, endIdx int) {
	baseIdx = -1
	endIdx = -1
	for i := range bars {
		d, err := parseKLineDay(bars[i].Day)
		if err != nil {
			continue
		}
		if !d.Before(recDate) {
			baseIdx = i
			break
		}
	}
	if baseIdx < 0 {
		return -1, -1
	}
	endIdx = baseIdx + periodDays
	if endIdx >= len(bars) {
		return -1, -1
	}
	return baseIdx, endIdx
}

// parseKLineDay 解析 K 线日期（兼容 "2006-01-02" 与 "20060102"）。
func parseKLineDay(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if t, err := time.ParseInLocation("2006-01-02", s, time.Local); err == nil {
		return t, nil
	}
	return time.ParseInLocation("20060102", s, time.Local)
}

// parsePrice 解析价格字符串为 float64。
func parsePrice(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("空价格")
	}
	return strconv.ParseFloat(s, 64)
}

// round2 保留两位小数。
func round2(v float64) float64 {
	return float64(int(v*100+0.5)) / 100
}

// recommendBuyPriceMid 返回建议买入价区间中值；区间缺失时退回下限/上限；均无返回 0。
func recommendBuyPriceMid(r models.AiRecommendStocks) float64 {
	min, max := r.RecommendBuyPriceMin, r.RecommendBuyPriceMax
	if min <= 0 && max <= 0 {
		return 0
	}
	if min <= 0 {
		return max
	}
	if max <= 0 || max < min {
		return min
	}
	return (min + max) / 2
}

// backtestRecommendDate 取回测行的推荐日期（按日，YYYY-MM-DD），用于同日横截面与去重键。
func backtestRecommendDate(t time.Time) string {
	return t.Format("2006-01-02")
}

// backtestDedupKey 生成回测去重键：同一 (提示词, 日期, 个股, 周期) 视为一条。
// 系统提示词以 PromptHash 标识（缺失时退回系统提示词标签）；
// 用户提示词以模板 ID 标识（缺失时退回内容哈希），避免同一系统提示词搭配不同
// 用户模板、推荐同一只股票同一天时被错误折叠成一条。
func backtestDedupKey(b models.AiRecommendBacktest) string {
	ph := strings.TrimSpace(b.PromptHash)
	if ph == "" {
		ph = promptLabel(b.SystemPrompt)
	}
	uph := ""
	if b.UserPromptId > 0 {
		uph = strconv.Itoa(b.UserPromptId)
	} else {
		uph = assistant.ShortPromptHash(b.UserPrompt)
	}
	return fmt.Sprintf("%s|%s|%s|%s|%d", ph, uph, backtestRecommendDate(b.RecommendTime), b.StockCode, b.PeriodDays)
}

// dedupBacktestRows 折叠重复回测行：同一去重键只保留一条，收益/超额/adj 取均值
// （重跑取均值而非累加），并据均值收益重算达标状态。
func dedupBacktestRows(rows []models.AiRecommendBacktest) []models.AiRecommendBacktest {
	if len(rows) == 0 {
		return rows
	}
	type acc struct {
		row    models.AiRecommendBacktest
		n      int
		sumRet float64
		sumExc float64
		sumAdj float64
	}
	accs := make(map[string]*acc, len(rows))
	order := make([]string, 0, len(rows))
	for _, b := range rows {
		k := backtestDedupKey(b)
		a := accs[k]
		if a == nil {
			a = &acc{row: b}
			accs[k] = a
			order = append(order, k)
		}
		a.n++
		a.sumRet += b.ReturnPct
		a.sumExc += b.ExcessPct
		a.sumAdj += b.AdjReturnPct
	}
	out := make([]models.AiRecommendBacktest, 0, len(order))
	for _, k := range order {
		a := accs[k]
		a.row.ReturnPct = round2(a.sumRet / float64(a.n))
		a.row.ExcessPct = round2(a.sumExc / float64(a.n))
		a.row.AdjReturnPct = round2(a.sumAdj / float64(a.n))
		if a.row.ReturnPct >= 0 {
			a.row.Outcome = "win"
		} else {
			a.row.Outcome = "lose"
		}
		out = append(out, a.row)
	}
	return out
}

// discountBucketLabels 折价档位标签（5 档，按建议买入价相对推荐日收盘的折溢价）。
var discountBucketLabels = []string{"≤-3%", "-3%~0%", "0~3%", "3%~6%", ">6%"}

// discountBucketLabel 返回折溢价所属档位标签。
func discountBucketLabel(premiumPct float64) string {
	switch {
	case premiumPct <= -3:
		return discountBucketLabels[0]
	case premiumPct <= 0:
		return discountBucketLabels[1]
	case premiumPct <= 3:
		return discountBucketLabels[2]
	case premiumPct <= 6:
		return discountBucketLabels[3]
	default:
		return discountBucketLabels[4]
	}
}

// crossSectionDayMean 计算同一推荐日的横截面基准：去重后个股收益的均值（%）。
// 入参为原始回测行（内部去重），返回 日期(yyyy-MM-dd) → 平均收益(%)，均值按两位小数取整，
// 与 recomputeCrossSectionAdj 的 SQL 回填口径保持一致。
func crossSectionDayMean(rows []models.AiRecommendBacktest) map[string]float64 {
	return crossSectionDayMeanOfDeduped(dedupBacktestRows(rows))
}

// crossSectionDayMeanOfDeduped 同 crossSectionDayMean，但接受已去重的行（避免重复哈希）。
func crossSectionDayMeanOfDeduped(deduped []models.AiRecommendBacktest) map[string]float64 {
	daySum := map[string]float64{}
	dayCnt := map[string]int{}
	for _, b := range deduped {
		k := backtestRecommendDate(b.RecommendTime)
		daySum[k] += b.ReturnPct
		dayCnt[k]++
	}
	out := make(map[string]float64, len(daySum))
	for k, s := range daySum {
		if dayCnt[k] > 0 {
			out[k] = round2(s / float64(dayCnt[k]))
		}
	}
	return out
}

// fillCrossSectionAdjInMemory 为回测行在内存中补齐 AdjReturnPct = ReturnPct − 同日横截面均值。
// 统计与明细一律走内存现算，不依赖持久化列：存量行的 adj_return_pct 由 AutoMigrate 补为默认 0
// 且从未回填，若直接读列会把「未回填」误判成「调整后收益 0、调整后胜率 100%」。
func fillCrossSectionAdjInMemory(rows []models.AiRecommendBacktest, dayMean map[string]float64) {
	for i := range rows {
		m := dayMean[backtestRecommendDate(rows[i].RecommendTime)]
		rows[i].AdjReturnPct = round2(rows[i].ReturnPct - m)
	}
}

// recomputeCrossSectionAdj 回填当前持有期回测行的 adj_return_pct（持久化缓存）：
// 以同一推荐日去重后个股平均收益为横截面基准，AdjReturnPct = ReturnPct − 当日均值，
// 用于剔除当日普涨/普跌等环境因素。按日批量更新，避免逐行写库。
func (a *RecommendBacktestApi) recomputeCrossSectionAdj(periodDays int) {
	var rows []models.AiRecommendBacktest
	if err := applyBacktestPeriodFilter(db.Dao.Model(&models.AiRecommendBacktest{}), periodDays).
		Find(&rows).Error; err != nil {
		logger.SugaredLogger.Warnf("回填横截面基准失败（查询）: %v", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	dayMean := crossSectionDayMean(rows)
	updated := 0
	for k, mean := range dayMean {
		start, err := time.ParseInLocation("2006-01-02", k, time.Local)
		if err != nil {
			continue
		}
		end := start.Add(24 * time.Hour)
		res := applyBacktestPeriodFilter(db.Dao.Model(&models.AiRecommendBacktest{}), periodDays).
			Where("recommend_time >= ? AND recommend_time < ?", start, end).
			Update("adj_return_pct", gorm.Expr("return_pct - ?", mean))
		if res.Error != nil {
			logger.SugaredLogger.Warnf("回填横截面基准失败（%s）: %v", k, res.Error)
			continue
		}
		updated += int(res.RowsAffected)
	}
	logger.SugaredLogger.Infof("回填同日横截面基准完成：%d 行（持有期 %d 日）", updated, periodDays)
}

// BacktestItem 回测列表条目（含格式化时间）。
type BacktestItem struct {
	models.AiRecommendBacktest
	RecommendTimeStr string `json:"recommendTimeStr"`
}

// BacktestPageData 回测明细分页结果。
type BacktestPageData struct {
	List  []BacktestItem `json:"list"`
	Total int64          `json:"total"`
}

// ListBacktest 分页查询回测结果（按推荐时间倒序）。periodDays<=0 表示不限持有期。
func (a *RecommendBacktestApi) ListBacktest(page, pageSize, periodDays int) (BacktestPageData, error) {
	return a.listBacktest(page, pageSize, "", "", periodDays)
}

// ListBacktestByPrompt 按提示词过滤回测明细。promptType 为 "sys"/"usr"，
// 分别按 SystemPrompt/UserPrompt 精确匹配；prompt 为空或 promptType 非法时等同 ListBacktest。
func (a *RecommendBacktestApi) ListBacktestByPrompt(page, pageSize int, prompt, promptType string, periodDays int) (BacktestPageData, error) {
	return a.listBacktest(page, pageSize, prompt, promptType, periodDays)
}

// listBacktest 分页查询回测结果（按推荐时间倒序），支持按提示词精确过滤与持有期过滤。
func (a *RecommendBacktestApi) listBacktest(page, pageSize int, prompt, promptType string, periodDays int) (BacktestPageData, error) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 200 {
		pageSize = 20
	}
	q := applyBacktestPeriodFilter(db.Dao.Model(&models.AiRecommendBacktest{}), periodDays)
	prompt = strings.TrimSpace(prompt)
	// 依据提示词类型拼装过滤条件（仅当两者都合法时生效）
	if prompt != "" {
		switch promptType {
		case "sys":
			q = q.Where("system_prompt = ?", prompt)
		case "usr":
			q = q.Where("user_prompt = ?", prompt)
		}
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return BacktestPageData{}, err
	}
	var list []models.AiRecommendBacktest
	if err := q.Offset((page - 1) * pageSize).Limit(pageSize).
		Order("recommend_time desc").Find(&list).Error; err != nil {
		return BacktestPageData{}, err
	}
	items := make([]BacktestItem, 0, len(list))
	for _, b := range list {
		items = append(items, BacktestItem{
			AiRecommendBacktest: b,
			RecommendTimeStr:    b.RecommendTime.Format("2006-01-02 15:04"),
		})
	}
	// 本页 adj 同样内存现算：只取本页涉及日期区间的行做同日横截面基准，避免读未回填的持久化列
	// （存量行 adj_return_pct=0 会让明细全部显示 0.00）。
	a.fillPageCrossSectionAdj(items, periodDays)
	return BacktestPageData{List: items, Total: total}, nil
}

// fillPageCrossSectionAdj 为明细分页的内存 adj 现算：按本页涉及的最早/最晚推荐日，
// 取该区间内同持有期的全部回测行求同日横截面均值，再回填本页每行的 AdjReturnPct。
func (a *RecommendBacktestApi) fillPageCrossSectionAdj(items []BacktestItem, periodDays int) {
	if len(items) == 0 {
		return
	}
	minDay, maxDay := "", ""
	for _, it := range items {
		k := backtestRecommendDate(it.RecommendTime)
		if minDay == "" || k < minDay {
			minDay = k
		}
		if k > maxDay {
			maxDay = k
		}
	}
	start, err := time.ParseInLocation("2006-01-02", minDay, time.Local)
	if err != nil {
		return
	}
	end, err := time.ParseInLocation("2006-01-02", maxDay, time.Local)
	if err != nil {
		return
	}
	var dayRows []models.AiRecommendBacktest
	if err := applyBacktestPeriodFilter(db.Dao.Model(&models.AiRecommendBacktest{}), periodDays).
		Where("recommend_time >= ? AND recommend_time < ?", start, end.Add(24*time.Hour)).
		Find(&dayRows).Error; err != nil {
		logger.SugaredLogger.Warnf("明细横截面基准查询失败: %v", err)
		return
	}
	dayMean := crossSectionDayMean(dayRows)
	for i := range items {
		m := dayMean[backtestRecommendDate(items[i].RecommendTime)]
		items[i].AdjReturnPct = round2(items[i].ReturnPct - m)
	}
}

// BacktestStats 回测聚合统计。
type BacktestStats struct {
	Total   int     `json:"total"`   // 已回测总数（去重后：(提示词,日期,个股,周期) 只计一次）
	RawRows int     `json:"rawRows"` // 去重前的回测行数（用于对照，判断重复推荐规模）
	Win     int     `json:"win"`     // 正收益数
	Lose    int     `json:"lose"`    // 负收益数
	WinRate float64 `json:"winRate"` // 胜率（%）
	// 同日横截面调整后指标（剔除当日普涨/普跌影响）
	AdjWinRate float64 `json:"adjWinRate"` // 调整后胜率（%）
	// 平均超额收益（%）：个股收益 − 同期沪深300 收益的均值。
	// 注：全局「平均调整后收益」= 平均(个股收益 − 同日样本均值) 恒为 0，故全局用超额口径。
	AvgExcess float64 `json:"avgExcess"`
	// 盈亏比相关（短线看胜率，中线看盈亏比与平均收益）
	AvgWinReturn    float64 `json:"avgWinReturn"`    // 平均盈利（%）
	AvgLoseReturn   float64 `json:"avgLoseReturn"`   // 平均亏损（%，负值）
	ProfitLossRatio float64 `json:"profitLossRatio"` // 盈亏比 = 平均盈利 / |平均亏损|
	// 待回测条数（覆盖度）：已满持有期但当前持有期尚无回测结果的推荐数
	Pending int `json:"pending"`
	// 按评级分组的胜率
	ByRating map[string]*RatingStat `json:"byRating"`
	// 按模型分组的胜率与收益率（真实模型名；配置名单独见 ByConfigName）
	ByModel []*GroupStat `json:"byModel"`
	// 按 AI 配置名（用户自定义）分组，避免配置名污染模型口径
	ByConfigName []*GroupStat `json:"byConfigName"`
	// 按系统/用户提示词分组的胜率与收益率
	BySystemPrompt []*GroupStat `json:"bySystemPrompt"`
	ByUserPrompt   []*GroupStat `json:"byUserPrompt"`
	// 按提示词模板 ID 分组的统计（含波动率/CV/超额胜率/回撤/综合评分）
	ByTemplate []*TemplateStat `json:"byTemplate"`
	// 按技能 ID（目录名）分组的统计（仅覆盖使用技能产生的推荐）
	BySkill []*GroupStat `json:"bySkill"`
	// 按建议买入价相对推荐日收盘的折溢价档位分组（5 档）
	ByDiscountBucket []*GroupStat `json:"byDiscountBucket"`
	// 达标率最高的模型与提示词
	BestModel        *GroupStat `json:"bestModel"`
	BestSystemPrompt *GroupStat `json:"bestSystemPrompt"`
	BestUserPrompt   *GroupStat `json:"bestUserPrompt"`
	BestSkill        *GroupStat `json:"bestSkill"`
}

// RatingStat 单评级统计。
type RatingStat struct {
	Total   int     `json:"total"`
	Win     int     `json:"win"`
	WinRate float64 `json:"winRate"`
}

// GroupStat 分组统计（按模型 / 提示词 / 配置名 / 折价档位）。
type GroupStat struct {
	Name      string  `json:"name"`    // 展示名（模型名或提示词截断标签）
	Content   string  `json:"content"` // 完整内容（提示词全文本，模型时为模型名）
	Total     int     `json:"total"`
	Win       int     `json:"win"`
	WinRate   float64 `json:"winRate"`
	AvgReturn float64 `json:"avgReturn"` // 平均个股收益率（%）
	AvgExcess float64 `json:"avgExcess"` // 平均超额收益（%）
	// 同日横截面调整后指标：剔除当日普涨/普跌等环境因素，更能反映策略本身效果
	AvgAdjReturn float64 `json:"avgAdjReturn"` // 平均调整后收益（%）
	AdjWinRate   float64 `json:"adjWinRate"`   // 调整后胜率（AdjReturnPct>=0 占比）
	// 盈亏比相关：短线看胜率，中线看盈亏比与平均收益
	AvgWinReturn    float64 `json:"avgWinReturn"`    // 平均盈利（%）
	AvgLoseReturn   float64 `json:"avgLoseReturn"`   // 平均亏损（%，负值）
	ProfitLossRatio float64 `json:"profitLossRatio"` // 盈亏比 = 平均盈利 / |平均亏损|
}

// groupAcc 分组累加器。
type groupAcc struct {
	name       string
	content    string
	total      int
	win        int
	sumRet     float64
	sumExcess  float64
	sumAdj     float64
	adjWin     int
	winCount   int     // 盈利样本数（ReturnPct>=0）
	loseCount  int     // 亏损样本数（ReturnPct<0）
	sumWinRet  float64 // 盈利样本收益和
	sumLoseRet float64 // 亏损样本收益和
}

// promptLabel 生成提示词的截断展示标签。
func promptLabel(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "(空)"
	}
	one := strings.Join(strings.Fields(s), " ")
	r := []rune(one)
	if len(r) > 30 {
		return string(r[:30]) + "…"
	}
	return one
}

// finalizeGroups 将分组累加器转换为按总数倒序（同数按胜率降序）的统计列表。
func finalizeGroups(accs map[string]*groupAcc) []*GroupStat {
	groups := make([]*GroupStat, 0, len(accs))
	for _, g := range accs {
		gs := &GroupStat{Name: g.name, Content: g.content, Total: g.total, Win: g.win}
		if g.total > 0 {
			gs.WinRate = float64(g.win) / float64(g.total) * 100
			gs.AvgReturn = round2(g.sumRet / float64(g.total))
			gs.AvgExcess = round2(g.sumExcess / float64(g.total))
			gs.AvgAdjReturn = round2(g.sumAdj / float64(g.total))
			gs.AdjWinRate = float64(g.adjWin) / float64(g.total) * 100
		}
		if g.winCount > 0 {
			gs.AvgWinReturn = round2(g.sumWinRet / float64(g.winCount))
		}
		if g.loseCount > 0 {
			gs.AvgLoseReturn = round2(g.sumLoseRet / float64(g.loseCount))
		}
		if g.loseCount > 0 && g.sumLoseRet < 0 {
			// 盈亏比 = 平均盈利 / |平均亏损|
			avgWin := g.sumWinRet / float64(g.winCount)
			avgLose := g.sumLoseRet / float64(g.loseCount)
			gs.ProfitLossRatio = round2(avgWin / -avgLose)
		}
		groups = append(groups, gs)
	}
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].Total != groups[j].Total {
			return groups[i].Total > groups[j].Total
		}
		return groups[i].WinRate > groups[j].WinRate
	})
	return groups
}

// bestGroup 返回达标率（胜率）最高的分组。
func bestGroup(groups []*GroupStat) *GroupStat {
	var best *GroupStat
	for _, g := range groups {
		if g.Total <= 0 {
			continue
		}
		if best == nil || g.WinRate > best.WinRate {
			best = g
		}
	}
	return best
}

// BacktestStats 返回回测聚合统计。periodDays<=0 表示统计全部持有期（混合），
// >0 时仅统计该持有期的回测行，避免不同周期的收益被混在一起平均。
// 结果按持有期缓存（回测执行后失效）：全量加载+去重哈希为数百 ms 级，
// 页面每次进入/切换周期直接命中缓存。
func (a *RecommendBacktestApi) BacktestStats(periodDays int) (*BacktestStats, error) {
	key := statsCacheKey(periodDays)
	backtestStatsCacheMu.RLock()
	if cached, ok := backtestStatsCache[key]; ok {
		backtestStatsCacheMu.RUnlock()
		return cached, nil
	}
	backtestStatsCacheMu.RUnlock()

	stats, err := a.computeBacktestStats(periodDays)
	if err != nil {
		return nil, err
	}
	backtestStatsCacheMu.Lock()
	backtestStatsCache[key] = stats
	backtestStatsCacheMu.Unlock()
	return stats, nil
}

// computeBacktestStats 统计的实际计算（无缓存）。
func (a *RecommendBacktestApi) computeBacktestStats(periodDays int) (*BacktestStats, error) {
	var list []models.AiRecommendBacktest
	q := applyBacktestPeriodFilter(db.Dao.Model(&models.AiRecommendBacktest{}), periodDays)
	if err := q.Find(&list).Error; err != nil {
		return nil, err
	}
	// 去重：同一 (提示词, 日期, 个股, 周期) 只计一次，重跑取均值而非累加。
	// 否则同一股票同日被多次推荐会把重复样本计入胜率，放大提示词"效果"。
	// 去重幂等：dedupBacktestRows 对已去重行再处理结果不变（均值=本身）。
	// 此前同一份 list 被主统计/crossSectionDayMean/computeTemplateStats 各自
	// 重复去重一遍（每遍都要对全部大文本做哈希），此处只去重一次并向下复用。
	deduped := dedupBacktestRows(list)
	dayMean := crossSectionDayMeanOfDeduped(deduped)
	// adj 一律内存现算（同日横截面基准），不读持久化列：存量行的 adj_return_pct 未被回填（默认 0），
	// 直接读列会让所有行都满足 adj>=0，从而把「调整后胜率」错算成 100%。
	fillCrossSectionAdjInMemory(deduped, dayMean)

	stats := &BacktestStats{ByRating: map[string]*RatingStat{}, RawRows: len(list), Total: len(deduped)}
	modelAcc := map[string]*groupAcc{}
	configAcc := map[string]*groupAcc{}
	sysAcc := map[string]*groupAcc{}
	usrAcc := map[string]*groupAcc{}
	skillAcc := map[string]*groupAcc{}
	bucketAcc := map[string]*groupAcc{}

	// 全局超额与盈亏样本累加（供 AvgExcess/盈亏比等指标）
	var sumExcess, sumWinRet, sumLoseRet float64
	var adjWin, winSamples, loseSamples int

	for _, b := range deduped {
		win := b.Outcome == "win"
		if win {
			stats.Win++
		} else {
			stats.Lose++
		}
		sumExcess += b.ExcessPct
		if b.AdjReturnPct >= 0 {
			adjWin++
		}
		if b.ReturnPct >= 0 {
			winSamples++
			sumWinRet += b.ReturnPct
		} else {
			loseSamples++
			sumLoseRet += b.ReturnPct
		}

		rating := b.Rating
		if rating == "" {
			rating = "未标注"
		}
		rs := stats.ByRating[rating]
		if rs == nil {
			rs = &RatingStat{}
			stats.ByRating[rating] = rs
		}
		rs.Total++
		if win {
			rs.Win++
		}

		// 按真实模型名分组（配置名单独走 ByConfigName，避免两者混在一起统计）
		m := strings.TrimSpace(b.ModelName)
		if m == "" {
			m = "未记录"
		}
		addToGroup(modelAcc, m, m, m, b, win)

		// 按 AI 配置名（用户自定义，如"四维共振策略"）分组
		cn := strings.TrimSpace(b.ConfigName)
		if cn == "" {
			cn = "未记录"
		}
		addToGroup(configAcc, cn, cn, cn, b, win)

		// 按建议买入价相对推荐日收盘的折溢价档位分组
		bk := discountBucketLabel(b.BuyPremiumPct)
		addToGroup(bucketAcc, bk, bk, bk, b, win)

		// 按系统提示词分组
		sysLabel := promptLabel(b.SystemPrompt)
		addToGroup(sysAcc, sysLabel, sysLabel, b.SystemPrompt, b, win)

		// 按用户提示词分组
		usrLabel := promptLabel(b.UserPrompt)
		addToGroup(usrAcc, usrLabel, usrLabel, b.UserPrompt, b, win)

		// 按技能分组（仅记录了技能 ID 的推荐参与）
		if sid := strings.TrimSpace(b.SkillId); sid != "" {
			addToGroup(skillAcc, sid, sid, sid, b, win)
		}
	}
	if stats.Total > 0 {
		n := float64(stats.Total)
		stats.WinRate = float64(stats.Win) / n * 100
		stats.AdjWinRate = float64(adjWin) / n * 100
		stats.AvgExcess = round2(sumExcess / n)
	}
	if winSamples > 0 {
		stats.AvgWinReturn = round2(sumWinRet / float64(winSamples))
	}
	if loseSamples > 0 {
		stats.AvgLoseReturn = round2(sumLoseRet / float64(loseSamples))
		if sumLoseRet < 0 {
			// 盈亏比 = 平均盈利 / |平均亏损|
			stats.ProfitLossRatio = round2((sumWinRet / float64(winSamples)) / -(sumLoseRet / float64(loseSamples)))
		}
	}
	stats.Pending = countPendingBacktest(periodDays)
	for _, rs := range stats.ByRating {
		if rs.Total > 0 {
			rs.WinRate = float64(rs.Win) / float64(rs.Total) * 100
		}
	}
	stats.ByModel = finalizeGroups(modelAcc)
	stats.ByConfigName = finalizeGroups(configAcc)
	stats.ByDiscountBucket = orderDiscountBuckets(finalizeGroups(bucketAcc))
	stats.BySystemPrompt = finalizeGroups(sysAcc)
	stats.ByUserPrompt = finalizeGroups(usrAcc)
	stats.BySkill = finalizeGroups(skillAcc)
	// 模板维度复用已去重数据（内部不再重复去重）
	stats.ByTemplate = computeTemplateStatsFromDeduped(deduped, false)
	stats.BestModel = bestGroup(stats.ByModel)
	stats.BestSystemPrompt = bestGroup(stats.BySystemPrompt)
	stats.BestUserPrompt = bestGroup(stats.ByUserPrompt)
	stats.BestSkill = bestGroup(stats.BySkill)
	return stats, nil
}

// addToGroup 把一条（已去重）回测行累加进指定分组累加器，含 adj 与盈亏样本字段。
func addToGroup(accs map[string]*groupAcc, key, name, content string, b models.AiRecommendBacktest, win bool) {
	g := accs[key]
	if g == nil {
		g = &groupAcc{name: name, content: content}
		accs[key] = g
	}
	g.total++
	if win {
		g.win++
	}
	g.sumRet += b.ReturnPct
	g.sumExcess += b.ExcessPct
	g.sumAdj += b.AdjReturnPct
	if b.AdjReturnPct >= 0 {
		g.adjWin++
	}
	if b.ReturnPct >= 0 {
		g.winCount++
		g.sumWinRet += b.ReturnPct
	} else {
		g.loseCount++
		g.sumLoseRet += b.ReturnPct
	}
}

// orderDiscountBuckets 按档位定义顺序（折价→溢价）排列折价档位分组，
// 保证前端展示顺序稳定（finalizeGroups 按样本数排序不适用于有序档位）。
func orderDiscountBuckets(groups []*GroupStat) []*GroupStat {
	idx := make(map[string]int, len(discountBucketLabels))
	for i, l := range discountBucketLabels {
		idx[l] = i
	}
	out := make([]*GroupStat, 0, len(groups))
	for _, g := range groups {
		if _, ok := idx[g.Name]; ok {
			out = append(out, g)
		}
	}
	sort.Slice(out, func(i, j int) bool { return idx[out[i].Name] < idx[out[j].Name] })
	return out
}

// countPendingBacktest 统计「已满持有期但当前持有期尚无回测结果」的推荐条数，用于展示回测覆盖度。
// 持有期以自然日近似（periodDays 个交易日 ≈ periodDays*2 个自然日），未满持有期的推荐不计入，
// 避免刚推荐、本就无法回测的记录被当成"漏回测"。periodDays<=0（全部周期）时不按周期过滤。
func countPendingBacktest(periodDays int) int {
	var doneIDs []uint
	applyBacktestPeriodFilter(db.Dao.Model(&models.AiRecommendBacktest{}), periodDays).
		Pluck("recommend_id", &doneIDs)
	doneSet := make(map[uint]bool, len(doneIDs))
	for _, id := range doneIDs {
		doneSet[id] = true
	}

	var recs []models.AiRecommendStocks
	if err := db.Dao.Model(&models.AiRecommendStocks{}).
		Select("id", "data_time", "created_at").Find(&recs).Error; err != nil {
		logger.SugaredLogger.Warnf("统计待回测条数失败: %v", err)
		return 0
	}
	now := time.Now()
	n := 0
	for _, r := range recs {
		if doneSet[r.ID] {
			continue
		}
		rt, ok := recommendTime(r)
		if !ok {
			continue
		}
		if periodDays > 0 && now.Sub(rt).Hours() < float64(periodDays*2)*24 {
			continue // 尚未满持有期，无法核算，不计入待回测
		}
		n++
	}
	return n
}
