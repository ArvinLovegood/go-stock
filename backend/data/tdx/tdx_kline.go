package tdx

import (
	"fmt"
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/logger"
	"sort"
	"strings"

	"github.com/bensema/gotdx/proto"
	"github.com/bensema/gotdx/types"
)

func (t *TdxKLineApi) GetKLineData(stockCode string, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return result
	}
	if limit <= 0 {
		limit = 500
	}
	market, code := tdxMarketFromStockCode(stockCode)

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}

	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine: unsupported klt %s", klt)
		return result
	}

	fetchCount := limit
	if aggN > 1 {
		fetchCount = limit * aggN
		if fetchCount > 8000 {
			fetchCount = 8000
		}
	}

	adjust := tdxAdjustFromFlag(stockdata.AdjustFlagFromVariadic(adjustFlag...), types.AdjustQFQ)

	t.mu.Lock()
	bars, err := t.client.StockKLine(uint16(klineType), market, code, 0, uint16(fetchCount), 0, adjust)
	t.mu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine StockKLine error: %v, reconnecting...", err)
		if reconnectErr := t.reconnect(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
			return result
		}
		t.mu.Lock()
		bars, err = t.client.StockKLine(uint16(klineType), market, code, 0, uint16(fetchCount), 0, adjust)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine StockKLine retry error: %v", err)
			return result
		}
	}

	if len(bars) == 0 {
		return result
	}

	converted := convertTdxKLine(bars)

	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	return &converted
}

func tdxKLineTypeFromKlt(klt string) int {
	switch klt {
	case "1":
		return 8
	case "5":
		return 0
	case "15":
		return 1
	case "30":
		return 2
	case "60":
		return 3
	case "101":
		return 4
	case "102":
		return 5
	case "103":
		return 6
	case "104":
		return 10
	case "106":
		return 11
	default:
		return -1
	}
}

func tdxAggregationParams(klt string) (srcKlt string, n int) {
	switch klt {
	case "10":
		return "1", 10
	case "120":
		return "60", 2
	case "105":
		return "102", 26
	default:
		return "", 1
	}
}

// GetMACKLineData 通过 MAC 行情接口获取 K 线数据
// A股使用 MAC 主客户端（MACSymbolBars），港美股/中证指数使用 MAC Ex 扩展行情客户端（ExKLine2）
// adjustFlag 可选，控制复权类型："qfq"前复权(默认A股)、"hfq"后复权、"none"/"0"不复权(默认港股)；
// 港美股/中证指数 ExKLine2 协议不支持复权参数，adjustFlag 对其无效；东方财富降级源支持复权。
func (t *TdxKLineApi) GetMACKLineData(stockCode string, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
	if limit <= 0 {
		limit = 500
	}

	// 海外指数（100.XXX，如 100.DJIA 道琼斯/100.SPX 标普500/100.NDX 纳斯达克/100.HSI 恒生）：
	// MAC 主客户端不识别此类代码（tdxMarketFromStockCode 会落入 default 返回 MarketSH，
	// MACSymbolBars 把 "100.DJIA" 当沪市代码查询返回错误非空数据），直接返回空让回退链走东方财富。
	// 东方财富 secid=100.DJIA 等即为有效格式（convertStockCode 原样返回）。
	if stockcode.IsGlobalIndexCode(stockCode) {
		return &[]stockdata.KLineData{}
	}

	flag := stockdata.AdjustFlagFromVariadic(adjustFlag...)

	// 判断是否港美股/中证指数（.CSI 后缀）
	if exMarket, exCode, ok := macExMarketFromStockCode(stockCode); ok {
		// 港美股/中证指数统一走 MAC Ex 扩展行情（ExKLine2，港股主板=31/创业板=48/美股=74/中证指数=62）。
		// 注意：MAC 主客户端（MACSymbolBars）不支持港美股 market=3/4，会忽略 market 参数，
		// 把 5 位港股代码当 A 股 6 位代码处理（如 02202→002202.SZ 金风科技），返回错误的非空数据，
		// 因此港美股不再尝试 MAC 主源，直接走 ExKLine2（ExKLine2 协议不支持复权参数，忽略 adjustFlag）。
		// 中证指数（930XXX 等）无沪/深市镜像代码，MAC 主客户端同样无法寻址，必须走 ExKLine2 + category=62。
		return t.getMACExKLineData(exMarket, exCode, klt, limit)
	}

	// A股走 MAC 客户端，默认前复权
	aAdjust := tdxAdjustFromFlag(flag, types.AdjustQFQ)
	return t.getMACMainKLineDataEx(stockCode, klt, limit, aAdjust)
}

// macSymbolBarsPaged 项目侧手动分页拉取 MAC K 线（绕过 gotdx 库内自动分页缺陷）。
// 实测（见 kline_paging_diag_test.go TestKlinePagingSourceDiag）：MAC 服务器单请求上限 699 根
// （请求 700 只回 699），gotdx 库内分页以「本页返回数 < 请求数」判定历史到底，导致深取
// 必然在第 1 页提前终止；而 start 偏移完全有效。因此这里每页请求 700 根、按实际返回数推进
// start 偏移，按 DateTime 去重防止边界重叠，累计到 deep 根或服务器返回 0 根（历史取尽）为止。
// 持有 t.macMu 的调用方负责加锁。
func (t *TdxKLineApi) macSymbolBarsPaged(market uint8, code string, klineType uint16, deep int, adjust uint16) []proto.MACSymbolBar {
	all := make([]proto.MACSymbolBar, 0, deep)
	seen := make(map[string]struct{}, deep)
	const page = 700
	offset := uint32(0)
	for len(all) < deep {
		bars, err := t.macClient.MACSymbolBars(market, code, klineType, 1, offset, page, adjust)
		if err != nil {
			logger.SugaredLogger.Warnf("MACSymbolBars paged offset=%d error: %v", offset, err)
			break
		}
		if len(bars) == 0 {
			break
		}
		added := 0
		for _, b := range bars {
			key := b.DateTime.Format("2006-01-02 15:04:05")
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			all = append(all, b)
			added++
		}
		// 整页全部重复时停止，避免死循环
		if added == 0 {
			break
		}
		offset += uint32(len(bars))
	}
	// MAC 每页内升序（旧→新）、页间按 start 递减（新→旧）返回，直接拼接是乱序，
	// 必须整体按时间升序排序后才是正确的历史序列
	sort.Slice(all, func(i, j int) bool { return all[i].DateTime.Before(all[j].DateTime) })
	if len(all) > deep {
		// 排序后丢弃最旧的超出部分，保留最近 deep 根（与单次请求 limit 语义一致）
		all = all[len(all)-deep:]
	}
	return all
}

// getMACMainKLineDataEx A股走 MAC 主客户端，adjust 指定复权类型（默认前复权 AdjustQFQ）
func (t *TdxKLineApi) getMACMainKLineDataEx(stockCode string, klt string, limit int, adjust uint16) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	if err := t.ensureMACClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACClient error: %v", err)
		return result
	}
	market, code := tdxMarketFromStockCode(stockCode)

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}

	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine MAC: unsupported klt %s", klt)
		return result
	}

	fetchCount := uint32(limit)
	if aggN > 1 {
		fetchCount = uint32(limit * aggN)
		if fetchCount > 8000 {
			fetchCount = 8000
		}
	}

	t.macMu.Lock()
	bars := t.macSymbolBarsPaged(market, code, uint16(klineType), int(fetchCount), adjust)
	t.macMu.Unlock()

	if len(bars) == 0 {
		logger.SugaredLogger.Warnf("TdxKLine MACSymbolBars empty, reconnecting...")
		if reconnectErr := t.reconnectMAC(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMAC error: %v", reconnectErr)
			return result
		}
		t.macMu.Lock()
		bars = t.macSymbolBarsPaged(market, code, uint16(klineType), int(fetchCount), adjust)
		t.macMu.Unlock()
		if len(bars) == 0 {
			logger.SugaredLogger.Errorf("TdxKLine MACSymbolBars retry empty")
			return result
		}
	}

	if len(bars) == 0 {
		return result
	}

	converted := convertMACSymbolBar(bars)

	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	return &converted
}

// GetMACKLineDataBefore 按日期取「更早一段」K 线（图表向左拖动分页用）。
// MAC 协议本身只支持 start 偏移量、不支持日期区间，这里深取一段（8000 根上限）后按 end 日期过滤，
// 取 end（含）之前的最后 limit 根返回。A股/港美股/中证指数走同一入口。
// end 支持 8 位 YYYYMMDD、14 位 YYYYMMDDHHmmss 与 YYYY-MM-DD[ HH:mm] 等格式。
func (t *TdxKLineApi) GetMACKLineDataBefore(stockCode string, klt string, limit int, end string, adjustFlag ...string) *[]stockdata.KLineData {
	empty := &[]stockdata.KLineData{}
	cut := stockdata.KlineCutoffKey(end)
	if cut == "" {
		return empty
	}
	// 深取：日/周/月线 8000 根≈30 年，足以覆盖 A股全部历史；分钟线受 8000 根上限限制，
	// 深度有限但能连续翻若干页（比完全不能翻页好），东财可用时会作为补充源。
	const deep = 8000
	all := t.GetMACKLineData(stockCode, klt, deep, adjustFlag...)
	if all == nil || len(*all) == 0 {
		return empty
	}
	// 按时间过滤：只保留 <= cut 的根，再取最后 limit 根（即紧邻 cut 的更早一段）
	filtered := make([]stockdata.KLineData, 0, len(*all))
	for _, r := range *all {
		if stockdata.KlineCutoffKey(r.Day) <= cut {
			filtered = append(filtered, r)
		}
	}
	if len(filtered) == 0 {
		return empty
	}
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return &filtered
}

// GetKLineDataBefore 按日期取「更早一段」K 线（图表向左拖动分页用，普通通达信主站协议版）。
// 参考 gotdx 最新源码（client_unified.go 的 StockFullKLine）：StockKLine 的 start 是偏移量
// （0=最新一根，越大越旧），返回正序（旧→新）序列；主站协议单次 count 上限 800，
// 官方翻页封装每页仅 20 根太慢，这里仿其模式自写翻页循环（page=800）：
// 翻到本批最旧一根已覆盖 end（<= cut）或本页不足（历史取完）为止，累计 deep=8000 根上限，
// 转换/聚合后按 end 过滤取最后 limit 根。
// end 支持 8 位 YYYYMMDD、14 位 YYYYMMDDHHmmss 与 YYYY-MM-DD[ HH:mm] 等格式（同 GetMACKLineDataBefore）。
// 8 位日期（cut 落在 00:00）时按「日期部分 <= cut 日期部分」放宽比较：
// convertTdxKLine 的 Day 含时分（日线为 15:00），精确到分钟比较会把 end 当日的根误排除。
func (t *TdxKLineApi) GetKLineDataBefore(stockCode string, klt string, limit int, end string, adjustFlag ...string) *[]stockdata.KLineData {
	empty := &[]stockdata.KLineData{}
	cut := stockdata.KlineCutoffKey(end)
	if cut == "" {
		return empty
	}
	dateOnly := strings.HasSuffix(cut, " 00:00")

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}
	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine: unsupported klt %s", klt)
		return empty
	}
	adjust := tdxAdjustFromFlag(stockdata.AdjustFlagFromVariadic(adjustFlag...), types.AdjustQFQ)

	if err := t.ensureClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureClient error: %v", err)
		return empty
	}

	const page = 800
	const deep = 8000
	market, code := tdxMarketFromStockCode(stockCode)

	fetchPage := func(start uint16) []proto.SecurityBar {
		t.mu.Lock()
		bars, err := t.client.StockKLine(uint16(klineType), market, code, start, page, 0, adjust)
		t.mu.Unlock()
		if err != nil {
			logger.SugaredLogger.Warnf("TdxKLine StockKLine(start=%d) error: %v, reconnecting...", start, err)
			if reconnectErr := t.reconnect(); reconnectErr != nil {
				logger.SugaredLogger.Errorf("TdxKLine reconnect error: %v", reconnectErr)
				return nil
			}
			t.mu.Lock()
			bars, err = t.client.StockKLine(uint16(klineType), market, code, start, page, 0, adjust)
			t.mu.Unlock()
			if err != nil {
				logger.SugaredLogger.Errorf("TdxKLine StockKLine(start=%d) retry error: %v", start, err)
				return nil
			}
		}
		return bars
	}

	// start=0 为最新一根、越大越旧，每页正序（旧→新）：更旧的新页拼在累计序列前面
	acc := make([]proto.SecurityBar, 0, deep)
	for start := uint16(0); ; start += page {
		batch := fetchPage(start)
		if batch == nil {
			return empty
		}
		if len(batch) > 0 {
			acc = append(batch, acc...)
		}
		// 本页不足一页说明历史已取完；本批最旧一根（batch[0]）已覆盖 end 则无需再往前翻
		if len(batch) < page {
			break
		}
		oldest := stockdata.KlineCutoffKey(batch[0].DateTime.Format("2006-01-02 15:04"))
		if klineKeyLE(oldest, cut, dateOnly) {
			break
		}
		if len(acc) >= deep {
			break
		}
	}
	if len(acc) == 0 {
		return empty
	}

	converted := convertTdxKLine(acc)
	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	// 按时间过滤：只保留 <= cut 的根，再取最后 limit 根（即紧邻 cut 的更早一段）
	filtered := filterKLineDataBefore(converted, cut, dateOnly, limit)
	if len(filtered) == 0 {
		return empty
	}
	return &filtered
}

// klineKeyLE 判断已归一化键（stockdata.KlineCutoffKey 的输出）key 是否落在 cut（含）之前。
// dateOnly（8 位日期 end，cut 归一为 00:00）时只比较日期部分：
// convertTdxKLine 的 Day 含时分（日线为 15:00），精确到分钟比较会把 end 当日的根误排除。
// key 为空串（无法解析）视为不在 cut 之前。
func klineKeyLE(key, cut string, dateOnly bool) bool {
	if key == "" {
		return false
	}
	if dateOnly {
		return key[:10] <= cut[:10]
	}
	return key <= cut
}

// filterKLineDataBefore 从正序（旧→新）的 K 线序列中保留落在 cut（含）之前的根，
// 再取最后 limit 根（即紧邻 cut 的更早一段）。limit<=0 时返回全部匹配根。
func filterKLineDataBefore(converted []stockdata.KLineData, cut string, dateOnly bool, limit int) []stockdata.KLineData {
	filtered := make([]stockdata.KLineData, 0, len(converted))
	for _, r := range converted {
		if klineKeyLE(stockdata.KlineCutoffKey(r.Day), cut, dateOnly) {
			filtered = append(filtered, r)
		}
	}
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[len(filtered)-limit:]
	}
	return filtered
}

// getMACExKLineData 通过 MAC 扩展行情接口获取港美股 K 线数据
func (t *TdxKLineApi) getMACExKLineData(market uint8, code string, klt string, limit int) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	if err := t.ensureMACExClient(); err != nil {
		logger.SugaredLogger.Errorf("TdxKLine ensureMACExClient error: %v", err)
		return result
	}

	aggSrc, aggN := tdxAggregationParams(klt)
	actualKlt := klt
	if aggSrc != "" {
		actualKlt = aggSrc
	}

	klineType := tdxKLineTypeFromKlt(actualKlt)
	if klineType < 0 {
		logger.SugaredLogger.Warnf("TdxKLine MAC Ex: unsupported klt %s", klt)
		return result
	}

	fetchCount := uint32(limit)
	if aggN > 1 {
		fetchCount = uint32(limit * aggN)
		if fetchCount > 8000 {
			fetchCount = 8000
		}
	}

	// 港美股通过扩展行情接口 ExKLine2 获取，不复权
	t.macExMu.Lock()
	items, err := t.macExClient.ExKLine2(market, code, uint16(klineType), 0, fetchCount, 1)
	t.macExMu.Unlock()

	if err != nil {
		logger.SugaredLogger.Warnf("TdxKLine MACEx ExKLine2 error: %v, reconnecting...", err)
		if reconnectErr := t.reconnectMACEx(); reconnectErr != nil {
			logger.SugaredLogger.Errorf("TdxKLine reconnectMACEx error: %v", reconnectErr)
			return result
		}
		t.macExMu.Lock()
		items, err = t.macExClient.ExKLine2(market, code, uint16(klineType), 0, fetchCount, 1)
		t.macExMu.Unlock()
		if err != nil {
			logger.SugaredLogger.Errorf("TdxKLine MACEx ExKLine2 retry error: %v", err)
			return result
		}
	}

	if len(items) == 0 {
		return result
	}

	converted := convertExKLineItem(items)

	if aggN > 1 {
		converted = *AggregateKLineEveryN(&converted, aggN)
	}

	return &converted
}

func convertMACSymbolBar(list []proto.MACSymbolBar) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(list))
	for i, bar := range list {
		day := formatMACDateTime(bar.DateTime.Format("2006-01-02 15:04:05"))
		kd := stockdata.KLineData{
			Day:    day,
			Open:   fmt.Sprintf("%.2f", bar.Open),
			Close:  fmt.Sprintf("%.2f", bar.Close),
			High:   fmt.Sprintf("%.2f", bar.High),
			Low:    fmt.Sprintf("%.2f", bar.Low),
			Volume: fmt.Sprintf("%.0f", bar.Vol),
			Amount: fmt.Sprintf("%.2f", bar.Amount),
		}
		if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (bar.Close-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", bar.Close-prevClose)
				kd.Amplitude = fmt.Sprintf("%.2f", (bar.High-bar.Low)/prevClose*100)
			}
		}
		// 指数等品种 FloatShares 为垃圾值，库内 Vol/(FloatShares*10000)*100 会算出天文数字换手率
		// （实测上证指数 6.7e+38%），换手率不可能超过 1000%，超出视为无效不采纳
		if bar.Turnover > 0 && bar.Turnover <= 1000 {
			kd.TurnoverRate = fmt.Sprintf("%.2f", bar.Turnover)
		}
		result = append(result, kd)
	}
	return result
}

// convertExKLineItem 将扩展行情 ExKLine2 返回的 ExKLineItem 列表转为 KLineData
// 用于港股（cat=31/48）和美股（cat=74）K 线
func convertExKLineItem(list []proto.ExKLineItem) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(list))
	for i, item := range list {
		day := formatMACDateTime(item.DateTime.Format("2006-01-02 15:04:05"))
		kd := stockdata.KLineData{
			Day:    day,
			Open:   fmt.Sprintf("%.2f", item.Open),
			Close:  fmt.Sprintf("%.2f", item.Close),
			High:   fmt.Sprintf("%.2f", item.High),
			Low:    fmt.Sprintf("%.2f", item.Low),
			Volume: fmt.Sprintf("%d", item.Vol),
			Amount: fmt.Sprintf("%.2f", item.Amount),
		}
		if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (item.Close-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", item.Close-prevClose)
				kd.Amplitude = fmt.Sprintf("%.2f", (item.High-item.Low)/prevClose*100)
			}
		}
		result = append(result, kd)
	}
	return result
}

// formatMACDateTime 将 MAC 返回的 DateTime 字符串转为统一格式
// MAC DateTime: "2006-01-02 15:04:05" 或 "2006-01-02 00:00:00"
// 分钟线需要时间: "2006-01-02 15:04"
// 日线及以上只需日期: "2006-01-02"
func formatMACDateTime(dt string) string {
	if len(dt) <= 10 {
		return dt
	}
	// 有时间部分，判断是否为 00:00:00（日线及以上）
	timePart := dt[11:]
	if timePart == "00:00:00" {
		return dt[:10]
	}
	// 分钟线：去掉秒，保留 "YYYY-MM-DD HH:MM"
	if len(dt) >= 16 {
		return dt[:16]
	}
	return dt[:10]
}

func convertTdxKLine(list []proto.SecurityBar) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(list))
	for i, bar := range list {
		kd := stockdata.KLineData{
			Day:    bar.DateTime.Format("2006-01-02 15:04"),
			Open:   fmt.Sprintf("%.2f", bar.Open),
			Close:  fmt.Sprintf("%.2f", bar.Close),
			High:   fmt.Sprintf("%.2f", bar.High),
			Low:    fmt.Sprintf("%.2f", bar.Low),
			Volume: fmt.Sprintf("%.0f", bar.Vol),
			Amount: fmt.Sprintf("%.2f", bar.Amount),
		}
		if bar.RiseRate != 0 {
			kd.ChangePercent = fmt.Sprintf("%.2f", bar.RiseRate)
			kd.ChangeValue = fmt.Sprintf("%.2f", bar.RisePrice)
		} else if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (bar.Close-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", bar.Close-prevClose)
			}
		}
		if i > 0 {
			prevClose := list[i-1].Close
			if prevClose > 0 {
				kd.Amplitude = fmt.Sprintf("%.2f", (bar.High-bar.Low)/prevClose*100)
			}
		}
		// 同 convertMACSymbolBar：过滤 FloatShares 垃圾值导致的天文数字换手率
		if bar.Turnover > 0 && bar.Turnover <= 1000 {
			kd.TurnoverRate = fmt.Sprintf("%.2f", bar.Turnover)
		}
		result = append(result, kd)
	}
	return result
}
