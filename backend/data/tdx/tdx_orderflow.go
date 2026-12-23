package tdx

import (
	"errors"
	"fmt"
	stockdata "go-stock/backend/data"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/bensema/gotdx/types"
)

// ErrOrderFlowNoTransactions 该股该交易日确实无逐笔成交（停牌/未交易等合法空结果）；
// 与接口/网络失败区分：调用方不应把此类跳过视为数据遗漏，也不应重试。
var ErrOrderFlowNoTransactions = errors.New("未获取到逐笔成交数据")

// 订单流聚合（K线弹窗「订单流」窗格）：
// 复用 tdx_minute.go 现有逐笔成交 wrapper（当日 GetAllTransactionDataAuto / 历史 GetHistoryTransactionDataAuto），
// 在后端按分钟分桶聚合出 Delta / CumDelta / 大单统计，前端只收聚合结果。

// orderFlowBigTradeAmount 大单固定阈值的回退值：单笔成交额（价×量）≥ 50 万元。
// 仅当该股无足够缓存历史（无法计算动态阈值）时使用。
const orderFlowBigTradeAmount = 500000.0

// orderFlowDynamicBigFloor 动态大单阈值下限（元）：防止清淡标的动态值过小导致大单统计失真。
// 动态阈值 = max(近20日均单笔成交额 × 2, 该下限)；缓存历史不足时回退 orderFlowBigTradeAmount。
const orderFlowDynamicBigFloor = 10000.0

// orderFlowDynamicBigDays 动态阈值的回看交易日数
const orderFlowDynamicBigDays = 20

// orderFlowDynamicBigMultiplier 动态阈值倍数：均单笔成交额的 N 倍视为大单
const orderFlowDynamicBigMultiplier = 2.0

// orderFlowDynamicBigThreshold 计算动态大单阈值：
// 该股在 beforeDate 之前最近 20 个缓存交易日的平均单笔成交额 × 2，下限 1 万元；
// 缓存历史不足（无任何有数据的交易日）时回退固定 50 万。
func orderFlowDynamicBigThreshold(codeKey, beforeDate string) float64 {
	amount, ticks, days, err := db.GetStockOrderFlowTickStatsAuto(codeKey, beforeDate, orderFlowDynamicBigDays)
	if err != nil || days == 0 || ticks <= 0 || amount <= 0 {
		return orderFlowBigTradeAmount
	}
	dynamic := (amount / float64(ticks)) * orderFlowDynamicBigMultiplier
	if dynamic < orderFlowDynamicBigFloor {
		return orderFlowDynamicBigFloor
	}
	return dynamic
}

// orderFlowVolUnit 通达信分笔成交量的单位换算：Vol 为「手」（1 手 = 100 股），
// 成交额 = 价（元/股）× 量（手）× 100。与 gotdx proto 注释一致（成交量（手））。
const orderFlowVolUnit = 100

// isAShareOrderFlowCode 判断代码是否为支持订单流的 A 股代码。
// 仅放行 6 位纯数字代码（可带 .SH/.SS/.SZ/.BJ 后缀）；gb_/hk_/us_ 前缀、
// .HK/.US 后缀、加密货币前缀（bn:/bt:/ok:）一律排除。
func isAShareOrderFlowCode(stockCode string) bool {
	code := strings.ToUpper(strings.TrimSpace(stockCode))
	if code == "" {
		return false
	}
	// 显式排除港美股/加密货币常见前缀（gb_、hk、us）与加密货币前缀
	for _, prefix := range []string{"GB_", "HK", "US", "BN:", "BT:", "OK:"} {
		if strings.HasPrefix(code, prefix) {
			return false
		}
	}
	bare := code
	if idx := strings.LastIndex(bare, "."); idx >= 0 {
		switch bare[idx+1:] {
		case "SH", "SS", "SZ", "BJ":
			bare = bare[:idx]
		default:
			// .HK/.US 等其他后缀不支持
			return false
		}
	}
	if len(bare) != 6 {
		return false
	}
	for i := 0; i < len(bare); i++ {
		if bare[i] < '0' || bare[i] > '9' {
			return false
		}
	}
	return true
}

// GetStockOrderFlow 获取 A 股订单流聚合数据（分钟 Delta + 累积 Delta + 大单统计）。
// stockCode 支持 600519 / 600519.SH / SH600519 等格式；tradeDate 为空取当日，
// 历史日期格式 "YYYY-MM-DD"（如 "2026-12-17"），当日走 StockFullTransaction、
// 历史走 StockHistoryFullTransactionWithTrans（均带买卖方向）。
// 历史日期结果落数据库缓存（SQLite stock_order_flow_cache 1 天热存 + DuckDB
// orderflow_minute_cache 永久冷存，双写）避免重复调用通达信历史逐笔接口；
// 当日数据不缓存（盘中逐分钟变化，必须实时拉取）。
func (t *TdxKLineApi) GetStockOrderFlow(stockCode string, tradeDate string) (*stockdata.StockOrderFlowResult, error) {
	return t.getStockOrderFlow(stockCode, tradeDate, false)
}

// GetStockOrderFlowFresh 订单流采集直取模式：
// 当日强制跳过 5 分钟逐笔缓存重新拉取（拿到最新逐笔），且不读写逐笔缓存、不落聚合缓存，
// 避免全市场采集时数千只并发的逐笔缓存双写风暴拖死落库。
func (t *TdxKLineApi) GetStockOrderFlowFresh(stockCode string, tradeDate string) (*stockdata.StockOrderFlowResult, error) {
	return t.getStockOrderFlow(stockCode, tradeDate, true)
}

func (t *TdxKLineApi) getStockOrderFlow(stockCode string, tradeDate string, direct bool) (*stockdata.StockOrderFlowResult, error) {
	if !isAShareOrderFlowCode(stockCode) {
		return nil, fmt.Errorf("订单流仅支持A股代码（gb_/hk_/us_ 不支持）：%s", stockCode)
	}
	// 市场兜底校验：港美股市场直接拒绝
	market, _ := tdxMarketFromStockCode(stockCode)
	if market == uint8(types.MarketHK) || market == uint8(types.MarketUSA) {
		return nil, fmt.Errorf("订单流仅支持A股：%s", stockCode)
	}

	result := &stockdata.StockOrderFlowResult{Code: stockCode, TradeDate: strings.TrimSpace(tradeDate)}
	if result.TradeDate != "" {
		result.TradeDate = normalizeOrderFlowDate(result.TradeDate)
	}
	// 当日必须走实时逐笔通道：通达信历史逐笔协议只有往日数据，查当天会返回空。
	// 前端传的 tradeDate 来自最新K线日期，盘中即当天，此时不能走历史路径。
	isToday := result.TradeDate == "" || result.TradeDate == time.Now().Format("2006-01-02")
	if !isToday {
		// 历史日期优先读缓存（历史逐笔不可变，命中即免请求通达信）
		if cached := loadOrderFlowCache(stockCode, result.TradeDate); cached != nil {
			return cached, nil
		}
	}
	if isToday && result.TradeDate == "" {
		result.TradeDate = time.Now().Format("2006-01-02")
	}
	var ticks *[]stockdata.TdxTransactionData
	if direct {
		// 采集直取：绕开逐笔缓存读写，避免缓存双写风暴拖死全市场采集
		if isToday {
			ticks = t.GetAllTransactionDataDirect(stockCode)
		} else {
			ticks = t.GetHistoryTransactionDataDirect(stockCode, result.TradeDate)
		}
	} else if isToday {
		ticks = t.GetAllTransactionDataAuto(stockCode, false)
	} else {
		ticks = t.GetHistoryTransactionDataAuto(stockCode, result.TradeDate, false)
	}
	if ticks == nil {
		// 接口/网络失败：不得当作“无成交”落负缓存，交由调用方重试
		return nil, fmt.Errorf("拉取逐笔成交失败（接口异常）：%s %s", stockCode, result.TradeDate)
	}
	if len(*ticks) == 0 {
		// 历史日期空结果落负缓存（短时效）：越界/停牌日期不重复请求（采集直取模式不写缓存层）
		if !isToday && !direct {
			saveOrderFlowCache(stockCode, result.TradeDate, &stockdata.StockOrderFlowResult{Code: stockCode, TradeDate: result.TradeDate})
		}
		logger.SugaredLogger.Warnf("TdxKLine GetStockOrderFlow: no transaction data: %s %s", stockCode, result.TradeDate)
		return nil, fmt.Errorf("%w：%s %s", ErrOrderFlowNoTransactions, stockCode, result.TradeDate)
	}
	// 动态大单阈值：该股此前 20 个缓存交易日平均单笔成交额 × 2（历史不足回退 50 万）。
	// 按交易日之前的缓存统计，与拉取顺序无关，同一交易日的阈值恒定，缓存口径一致。
	codeKey := orderFlowCacheCodeKey(stockCode)
	bigAmount := orderFlowDynamicBigThreshold(codeKey, result.TradeDate)
	aggregated := aggregateOrderFlow(stockCode, result.TradeDate, *ticks, bigAmount)
	logger.SugaredLogger.Infof("TdxKLine GetStockOrderFlow: %s %s 大单阈值=%.0f元", stockCode, result.TradeDate, bigAmount)
	if !isToday && !direct {
		saveOrderFlowCache(stockCode, result.TradeDate, aggregated)
	}
	return aggregated, nil
}

// normalizeOrderFlowDate 归一化日期为 "YYYY-MM-DD"（兼容 "YYYYMMDD" 与带空白/短横线的变体）。
func normalizeOrderFlowDate(date string) string {
	d := strings.ReplaceAll(strings.TrimSpace(date), "-", "")
	if len(d) == 8 {
		return d[:4] + "-" + d[4:6] + "-" + d[6:8]
	}
	return strings.TrimSpace(date)
}

// aggregateOrderFlow 将逐笔成交按分钟分桶聚合（输入顺序不限，输出按分钟时间升序）。
// 口径：Delta = Σ主动买量 − Σ主动卖量；大单阈值 bigAmount 按单笔成交额（价×量）判定
// （动态：近20日均单笔成交额×2，见 orderFlowDynamicBigThreshold）；
// 中性单不计入 Delta 与大单方向统计，但计入分钟成交额与笔数。
func aggregateOrderFlow(code, tradeDate string, ticks []stockdata.TdxTransactionData, bigAmount float64) *stockdata.StockOrderFlowResult {
	result := &stockdata.StockOrderFlowResult{Code: code, TradeDate: tradeDate}
	minuteOrder := make([]string, 0, 256)
	minuteMap := make(map[string]*stockdata.StockOrderFlowMinute, 256)
	var cumDelta int64

	for _, item := range ticks {
		minute := minuteKeyOfTickTime(item.Time)
		if minute == "" {
			continue
		}
		m, ok := minuteMap[minute]
		if !ok {
			m = &stockdata.StockOrderFlowMinute{Time: minute}
			minuteMap[minute] = m
			minuteOrder = append(minuteOrder, minute)
		}
		amount := item.Price * float64(item.Vol) * orderFlowVolUnit
		m.Amount += amount
		m.TickCount++
		switch item.BuyOrSell {
		case 0: // 主动买
			m.BuyVol += item.Vol
			if amount >= bigAmount {
				m.BigBuyCount++
				m.BigBuyAmount += amount
			}
		case 1: // 主动卖
			m.SellVol += item.Vol
			if amount >= bigAmount {
				m.BigSellCount++
				m.BigSellAmount += amount
			}
		default: // 中性单：不计入 Delta 与大单方向统计
		}
	}

	result.Minutes = make([]stockdata.StockOrderFlowMinute, 0, len(minuteOrder))
	// 时间升序输出：当日 wrapper（缓存未命中时）与缓存命中路径的逐笔顺序可能相反，
	// 且 "HH:MM" 字典序即时间序，统一排序后 CumDelta 才能正确累积
	sort.Strings(minuteOrder)
	for _, key := range minuteOrder {
		m := minuteMap[key]
		m.Delta = m.BuyVol - m.SellVol
		cumDelta += m.Delta
		m.CumDelta = cumDelta
		result.BuyTotal += m.BuyVol
		result.SellTotal += m.SellVol
		result.BigBuyTotal += int64(m.BigBuyCount)
		result.BigSellTotal += int64(m.BigSellCount)
		result.BigBuyAmount += m.BigBuyAmount
		result.BigSellAmount += m.BigSellAmount
		result.Minutes = append(result.Minutes, *m)
	}
	return result
}

// minuteKeyOfTickTime 将逐笔成交时间归一化为分钟键 "HH:MM"（兼容 "HH:MM" 与 "HH:MM:SS"）。
func minuteKeyOfTickTime(ts string) string {
	ts = strings.TrimSpace(ts)
	if len(ts) >= 5 && ts[2] == ':' {
		return ts[:5]
	}
	return ts
}

// ===== 历史订单流数据库缓存（SQLite stock_order_flow_cache 明细表 + meta 元数据表） =====
//
// 历史日期逐笔成交不可变，分钟聚合明细按列落库复用（可 SQL 过滤/聚合），
// 避免每次展开订单流窗格/切换标的都调用通达信历史逐笔接口。当日数据不落库
// （盘中逐分钟变化）。空结果也做短时效负缓存（越界/停牌日期 24h 内不重复请求），
// 但可能是临时故障，过期后自动重试。

// orderFlowEmptyCacheTTL 空结果负缓存时效：超时视为临时故障，重新请求通达信
const orderFlowEmptyCacheTTL = 24 * time.Hour

// orderFlowCacheMemMax 内存缓存条目上限：超过整体清空（单条约 240 分钟行，量级很小）
const orderFlowCacheMemMax = 1024

var (
	orderFlowCacheMu  sync.Mutex
	orderFlowCacheMem = map[string]*stockdata.StockOrderFlowResult{}
)

// orderFlowCacheCodeKey 缓存键的代码归一：取 6 位数字代码（同一股票
// "600519"/"600519.SH"/"sh600519" 等写法归一为同一缓存行）。
func orderFlowCacheCodeKey(stockCode string) string {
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

// loadOrderFlowCache 读缓存：内存命中 → 数据库明细行重建结果（含空结果短时效校验）。
// 未命中返回 nil。
func loadOrderFlowCache(stockCode, tradeDate string) *stockdata.StockOrderFlowResult {
	key := orderFlowCacheCodeKey(stockCode) + "|" + tradeDate
	orderFlowCacheMu.Lock()
	hit := orderFlowCacheMem[key]
	orderFlowCacheMu.Unlock()
	if hit != nil {
		return hit
	}
	if db.Dao == nil {
		return nil
	}
	rows, meta, err := db.GetStockOrderFlowCacheAuto(orderFlowCacheCodeKey(stockCode), tradeDate)
	if err != nil || (rows == nil && meta == nil) {
		return nil
	}
	// 空结果短时效：超过 TTL 认为当时可能是临时故障，重新拉取
	if len(rows) == 0 {
		if meta == nil || !meta.IsEmpty || time.Since(meta.LastSyncTime) > orderFlowEmptyCacheTTL {
			return nil
		}
		return &stockdata.StockOrderFlowResult{Code: stockCode, TradeDate: tradeDate}
	}
	minutes := make([]stockdata.StockOrderFlowMinute, 0, len(rows))
	var buyTotal, sellTotal, bigBuyTotal, bigSellTotal int64
	var bigBuyAmount, bigSellAmount float64
	for _, r := range rows {
		minutes = append(minutes, stockdata.StockOrderFlowMinute{
			Time:          r.Minute,
			BuyVol:        r.BuyVol,
			SellVol:       r.SellVol,
			Delta:         r.Delta,
			CumDelta:      r.CumDelta,
			Amount:        r.Amount,
			TickCount:     r.TickCount,
			BigBuyCount:   r.BigBuyCount,
			BigSellCount:  r.BigSellCount,
			BigBuyAmount:  r.BigBuyAmount,
			BigSellAmount: r.BigSellAmount,
		})
		buyTotal += r.BuyVol
		sellTotal += r.SellVol
		bigBuyTotal += int64(r.BigBuyCount)
		bigSellTotal += int64(r.BigSellCount)
		bigBuyAmount += r.BigBuyAmount
		bigSellAmount += r.BigSellAmount
	}
	res := &stockdata.StockOrderFlowResult{
		Code:          stockCode,
		TradeDate:     tradeDate,
		BuyTotal:      buyTotal,
		SellTotal:     sellTotal,
		BigBuyTotal:   bigBuyTotal,
		BigSellTotal:  bigSellTotal,
		BigBuyAmount:  bigBuyAmount,
		BigSellAmount: bigSellAmount,
		Minutes:       minutes,
	}
	orderFlowCacheMu.Lock()
	if len(orderFlowCacheMem) >= orderFlowCacheMemMax {
		orderFlowCacheMem = map[string]*stockdata.StockOrderFlowResult{}
	}
	orderFlowCacheMem[key] = res
	orderFlowCacheMu.Unlock()
	return res
}

// saveOrderFlowCache 写缓存（明细行落库 + 元数据 upsert），当日数据不落库。
func saveOrderFlowCache(stockCode, tradeDate string, result *stockdata.StockOrderFlowResult) {
	if result == nil || strings.TrimSpace(tradeDate) == "" || tradeDate == time.Now().Format("2006-01-02") {
		return
	}
	if db.Dao == nil {
		return
	}
	codeKey := orderFlowCacheCodeKey(stockCode)
	now := time.Now()
	rows := make([]models.StockOrderFlowCache, 0, len(result.Minutes))
	for _, m := range result.Minutes {
		rows = append(rows, models.StockOrderFlowCache{
			StockCode:     codeKey,
			TradeDate:     tradeDate,
			Minute:        m.Time,
			BuyVol:        m.BuyVol,
			SellVol:       m.SellVol,
			Delta:         m.Delta,
			CumDelta:      m.CumDelta,
			Amount:        m.Amount,
			TickCount:     m.TickCount,
			BigBuyCount:   m.BigBuyCount,
			BigSellCount:  m.BigSellCount,
			BigBuyAmount:  m.BigBuyAmount,
			BigSellAmount: m.BigSellAmount,
			CachedAt:      now,
		})
	}
	if err := db.SaveStockOrderFlowCache(codeKey, tradeDate, rows, len(rows) == 0); err != nil {
		logger.SugaredLogger.Warnf("orderflow cache save failed: %s %s %v", stockCode, tradeDate, err)
		return
	}
	// 仅非空结果进内存缓存
	if len(rows) > 0 {
		key := codeKey + "|" + tradeDate
		orderFlowCacheMu.Lock()
		if len(orderFlowCacheMem) >= orderFlowCacheMemMax {
			orderFlowCacheMem = map[string]*stockdata.StockOrderFlowResult{}
		}
		orderFlowCacheMem[key] = result
		orderFlowCacheMu.Unlock()
	}
}
