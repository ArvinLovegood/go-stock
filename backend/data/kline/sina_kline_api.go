package kline

import (
	"encoding/json"
	"fmt"
	stockcode "go-stock/backend/data/code"
	httpclient "go-stock/backend/data/httpclient"
	textutil "go-stock/backend/data/textutil"
	"go-stock/backend/logger"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	stockdata "go-stock/backend/data"

	"github.com/go-resty/resty/v2"
)

type SinaKLineApi struct {
	client *resty.Client
	config *stockdata.SettingConfig
}

// klineCodeTokenPattern K 线代码合法性校验：仅放行字母/数字/点/冒号/连字符组成的短代码
// （含 BN:/BT:/OK: 等合约前缀与 100.HSI 等指数 secid），拒绝空值与中文等报告标签。
var klineCodeTokenPattern = regexp.MustCompile(`^[A-Za-z0-9.:\-]{1,32}$`)

type SinaKLineItem struct {
	Day    string `json:"day"`
	Open   string `json:"open"`
	High   string `json:"high"`
	Low    string `json:"low"`
	Close  string `json:"close"`
	Volume string `json:"volume"`
}

func NewSinaKLineApi(config *stockdata.SettingConfig) *SinaKLineApi {
	client := httpclient.SharedHTTPClient
	client.SetTimeout(time.Duration(config.CrawlTimeOut) * time.Second)
	return &SinaKLineApi{
		client: client,
		config: config,
	}
}

func sinaScaleFromKlt(klt string) string {
	switch klt {
	case "1":
		return "1"
	case "5":
		return "5"
	case "15":
		return "15"
	case "30":
		return "30"
	case "60":
		return "60"
	case "101":
		return "240"
	case "102":
		return "1200"
	default:
		return ""
	}
}

func sinaSymbolFromStockCode(stockCode string) string {
	code := strings.ToUpper(strings.TrimSpace(stockCode))
	if strings.Contains(code, ".") {
		parts := strings.Split(code, ".")
		if len(parts) == 2 {
			market := parts[1]
			pureCode := parts[0]
			switch market {
			case "SH", "SS":
				return "sh" + pureCode
			case "SZ":
				return "sz" + pureCode
			case "BJ":
				return "bj" + pureCode
			}
		}
	}
	if strings.HasPrefix(code, "SH") || strings.HasPrefix(code, "SZ") || strings.HasPrefix(code, "BJ") {
		return strings.ToLower(code[:2]) + code[2:]
	}
	if len(code) >= 1 {
		first := code[0:1]
		switch first {
		case "6":
			return "sh" + code
		case "0", "3":
			return "sz" + code
		case "8", "9":
			return "bj" + code
		}
	}
	return strings.ToLower(code)
}

func (s *SinaKLineApi) GetKLineData(stockCode, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	// 新浪 getKLineData 只返回不复权数据：请求前复权/后复权时直接跳过，交由后续腾讯/通达信数据源处理
	flag := strings.ToLower(strings.TrimSpace(stockdata.AdjustFlagFromVariadic(adjustFlag...)))
	if flag == "qfq" || flag == "hfq" {
		logger.SugaredLogger.Warnf("SinaKLine: 仅支持不复权数据，跳过 adjustFlag=%s: code=%s", flag, stockCode)
		return result
	}
	scale := sinaScaleFromKlt(klt)
	if scale == "" {
		logger.SugaredLogger.Warnf("SinaKLine: unsupported klt %s", klt)
		return result
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 1023 {
		limit = 1023
	}
	symbol := sinaSymbolFromStockCode(stockCode)
	if symbol == "" {
		logger.SugaredLogger.Errorf("SinaKLine: invalid stock code: %s", stockCode)
		return result
	}

	ts := time.Now().UnixMilli()
	callback := fmt.Sprintf("callback_%d", ts)
	baseURL := "https://quotes.sina.cn/cn/api/jsonp_v2.php/" + callback + "/CN_MarketDataService.getKLineData"
	params := url.Values{}
	params.Set("symbol", symbol)
	params.Set("scale", scale)
	params.Set("ma", "no")
	params.Set("datalen", fmt.Sprintf("%d", limit))
	reqURL := fmt.Sprintf("%s?%s", baseURL, params.Encode())

	req := s.client.R()
	req.SetHeader("User-Agent", stockdata.RandomUA())
	req.SetHeader("Accept", "*/*")
	req.SetHeader("Referer", "https://finance.sina.com.cn")
	req.SetHeader("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")

	resp, err := req.Get(reqURL)
	if err != nil {
		logger.SugaredLogger.Errorf("SinaKLine HTTP error: %v", err)
		return result
	}
	if resp.StatusCode() != 200 {
		logger.SugaredLogger.Errorf("SinaKLine HTTP %d", resp.StatusCode())
		return result
	}

	body := string(resp.Body())
	items := s.parseJSONPResponse(body)
	if items == nil {
		return result
	}

	converted := s.convertToKLineData(items, klt)

	if klt == "101" || klt == "102" || klt == "103" {
		converted = s.appendTodayKLine(converted, stockCode, klt)
	}

	return &converted
}

var jsonpArrayStartRe = regexp.MustCompile(`\[\s*\{`)

func (s *SinaKLineApi) parseJSONPResponse(body string) []SinaKLineItem {
	var items []SinaKLineItem
	trimmed := strings.TrimSpace(body)

	startLoc := jsonpArrayStartRe.FindStringIndex(trimmed)
	if len(startLoc) == 2 {
		jsonStart := startLoc[0]
		lastBracket := strings.LastIndex(trimmed, "]")
		if lastBracket < jsonStart {
			logger.SugaredLogger.Errorf("SinaKLine: no closing ] found, body prefix: %s", truncateStr(trimmed, 200))
			return nil
		}
		jsonStr := trimmed[jsonStart : lastBracket+1]
		if err := json.Unmarshal([]byte(jsonStr), &items); err != nil {
			logger.SugaredLogger.Errorf("SinaKLine JSONP parse error: %v, jsonStr len=%d, body prefix: %s", err, len(jsonStr), truncateStr(trimmed, 200))
			return nil
		}
		return items
	}

	if err := json.Unmarshal([]byte(trimmed), &items); err != nil {
		logger.SugaredLogger.Errorf("SinaKLine JSON parse error: %v, body prefix: %s", err, truncateStr(trimmed, 200))
		return nil
	}
	return items
}

func (s *SinaKLineApi) appendTodayKLine(data []stockdata.KLineData, stockCode, klt string) []stockdata.KLineData {
	if len(data) == 0 {
		return data
	}

	now := time.Now()
	todayStr := now.Format("2006-01-02")

	lastDay := data[len(data)-1].Day
	if len(lastDay) >= 10 && lastDay[:10] == todayStr {
		return data
	}

	hour, minute := now.Hour(), now.Minute()
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return data
	}
	if hour < 9 || (hour == 9 && minute < 30) {
		return data
	}

	symbol := sinaSymbolFromStockCode(stockCode)
	sinaCode := symbol
	if strings.HasPrefix(sinaCode, "bj") {
		sinaCode = "sb" + sinaCode[2:]
	}

	url := fmt.Sprintf("http://hq.sinajs.cn/rn=%d&list=%s", now.UnixMilli(), sinaCode)
	resp, err := s.client.R().
		SetHeader("Host", "hq.sinajs.cn").
		SetHeader("Referer", "https://finance.sina.com.cn/").
		SetHeader("User-Agent", stockdata.RandomUA()).
		Get(url)
	if err != nil {
		logger.SugaredLogger.Warnf("SinaKLine appendTodayKLine hq error: %v", err)
		return data
	}

	body := textutil.GB18030ToUTF8(resp.Body())
	parts := strings.SplitN(body, "\"", 3)
	if len(parts) < 2 {
		return data
	}
	fields := strings.Split(parts[1], ",")
	if len(fields) < 32 {
		return data
	}

	openPrice := strings.TrimSpace(fields[1])
	prevClose := strings.TrimSpace(fields[2])
	curPrice := strings.TrimSpace(fields[3])
	highPrice := strings.TrimSpace(fields[4])
	lowPrice := strings.TrimSpace(fields[5])
	volume := strings.TrimSpace(fields[8])
	amount := strings.TrimSpace(fields[9])
	tradeDate := strings.TrimSpace(fields[30])

	if tradeDate != todayStr {
		return data
	}

	curPriceF, _ := strconv.ParseFloat(curPrice, 64)
	prevCloseF, _ := strconv.ParseFloat(prevClose, 64)
	openF, _ := strconv.ParseFloat(openPrice, 64)
	highF, _ := strconv.ParseFloat(highPrice, 64)
	lowF, _ := strconv.ParseFloat(lowPrice, 64)
	volF, _ := strconv.ParseFloat(volume, 64)
	amountF, _ := strconv.ParseFloat(amount, 64)

	if curPriceF <= 0 || openF <= 0 {
		return data
	}

	day := todayStr
	if klt == "102" {
		_, isoWeek := now.ISOWeek()
		day = fmt.Sprintf("%s-W%02d", now.Format("2006"), isoWeek)
	} else if klt == "103" {
		day = now.Format("2006-01")
	}

	todayKd := stockdata.KLineData{
		Day:    day,
		Open:   fmt.Sprintf("%.2f", openF),
		Close:  fmt.Sprintf("%.2f", curPriceF),
		High:   fmt.Sprintf("%.2f", highF),
		Low:    fmt.Sprintf("%.2f", lowF),
		Volume: fmt.Sprintf("%.0f", volF/100),
		Amount: fmt.Sprintf("%.2f", amountF),
	}
	if prevCloseF > 0 {
		todayKd.ChangePercent = fmt.Sprintf("%.2f", (curPriceF-prevCloseF)/prevCloseF*100)
		todayKd.ChangeValue = fmt.Sprintf("%.2f", curPriceF-prevCloseF)
		todayKd.Amplitude = fmt.Sprintf("%.2f", (highF-lowF)/prevCloseF*100)
	}

	if klt == "101" {
		return append(data, todayKd)
	}

	if klt == "102" || klt == "103" {
		lastDayStr := data[len(data)-1].Day
		samePeriod := false
		if klt == "102" {
			samePeriod = lastDayStr == day
		} else if klt == "103" {
			samePeriod = len(lastDayStr) >= 7 && lastDayStr[:7] == day[:7]
		}
		if samePeriod {
			data[len(data)-1] = todayKd
		} else {
			data = append(data, todayKd)
		}
	}

	return data
}

func (s *SinaKLineApi) convertToKLineData(items []SinaKLineItem, klt string) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(items))
	for i, item := range items {
		kd := stockdata.KLineData{
			Day:    item.Day,
			Open:   safeStr(item.Open),
			Close:  safeStr(item.Close),
			High:   safeStr(item.High),
			Low:    safeStr(item.Low),
			Volume: safeStr(item.Volume),
			Amount: "0",
		}
		if i > 0 {
			prevClose, _ := ParseFloatToFloat(items[i-1].Close)
			curClose, _ := ParseFloatToFloat(item.Close)
			curHigh, _ := ParseFloatToFloat(item.High)
			curLow, _ := ParseFloatToFloat(item.Low)
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (curClose-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", curClose-prevClose)
			}
			if prevClose > 0 {
				kd.Amplitude = fmt.Sprintf("%.2f", (curHigh-curLow)/prevClose*100)
			}
		}
		result = append(result, kd)
	}
	return result
}

func safeStr(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" || s == "null" {
		return "0"
	}
	return s
}

type TencentKLineApi struct {
	client *resty.Client
	config *stockdata.SettingConfig
}

type TencentKLineResponse struct {
	Code int    `json:"code"`
	Msg  string `json:"msg"`
	Data map[string]struct {
		Day      [][]string `json:"day,omitempty"`
		Week     [][]string `json:"week,omitempty"`
		Month    [][]string `json:"month,omitempty"`
		Qfqday   [][]string `json:"qfqday,omitempty"`
		Qfqweek  [][]string `json:"qfqweek,omitempty"`
		Qfqmonth [][]string `json:"qfqmonth,omitempty"`
		Hfqday   [][]string `json:"hfqday,omitempty"`
		Hfqweek  [][]string `json:"hfqweek,omitempty"`
		Hfqmonth [][]string `json:"hfqmonth,omitempty"`
	} `json:"data"`
}

// tencentAdjustFromFlag 将复权标识归一为腾讯接口参数：qfq=前复权、hfq=后复权、none=不复权；
// 空串或未知值沿用历史默认前复权。
func tencentAdjustFromFlag(adjustFlag string) string {
	switch strings.ToLower(strings.TrimSpace(adjustFlag)) {
	case "hfq":
		return "hfq"
	case "none", "0":
		return "none"
	default:
		return "qfq"
	}
}

func NewTencentKLineApi(config *stockdata.SettingConfig) *TencentKLineApi {
	client := httpclient.SharedHTTPClient
	client.SetTimeout(time.Duration(config.CrawlTimeOut) * time.Second)
	return &TencentKLineApi{
		client: client,
		config: config,
	}
}

func tencentPeriodFromKlt(klt string) string {
	switch klt {
	case "101":
		return "day"
	case "102":
		return "week"
	case "103":
		return "month"
	default:
		return ""
	}
}

func tencentSymbolFromStockCode(stockCode string) string {
	code := strings.ToUpper(strings.TrimSpace(stockCode))
	if strings.Contains(code, ".") {
		parts := strings.Split(code, ".")
		if len(parts) == 2 {
			market := parts[1]
			pureCode := parts[0]
			switch market {
			case "SH", "SS":
				return "sh" + pureCode
			case "SZ":
				return "sz" + pureCode
			case "BJ":
				return "bj" + pureCode
			}
		}
	}
	if strings.HasPrefix(code, "SH") || strings.HasPrefix(code, "SZ") || strings.HasPrefix(code, "BJ") {
		return strings.ToLower(code[:2]) + code[2:]
	}
	if len(code) >= 1 {
		first := code[0:1]
		switch first {
		case "6":
			return "sh" + code
		case "0", "3":
			return "sz" + code
		case "8", "9":
			return "bj" + code
		}
	}
	return strings.ToLower(code)
}

func (t *TencentKLineApi) GetKLineData(stockCode, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	period := tencentPeriodFromKlt(klt)
	if period == "" {
		logger.SugaredLogger.Warnf("TencentKLine: unsupported klt %s (only day/week/month)", klt)
		return result
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 800 {
		limit = 800
	}
	symbol := tencentSymbolFromStockCode(stockCode)
	if symbol == "" {
		logger.SugaredLogger.Errorf("TencentKLine: invalid stock code: %s", stockCode)
		return result
	}

	adjust := tencentAdjustFromFlag(stockdata.AdjustFlagFromVariadic(adjustFlag...))
	params := url.Values{}
	var varName, reqURL string
	if adjust == "none" {
		// 不复权走普通 K 线接口（day/week/month）
		varName = fmt.Sprintf("kline_%s", period)
		params.Set("_var", varName)
		params.Set("param", fmt.Sprintf("%s,%s,,,%d", symbol, period, limit))
		reqURL = "https://web.ifzq.gtimg.cn/appstock/app/kline/kline?" + params.Encode()
	} else {
		// 前复权/后复权走复权 K 线接口（qfqday/hfqday）
		varName = fmt.Sprintf("kline_%s%s", period, adjust)
		params.Set("_var", varName)
		params.Set("param", fmt.Sprintf("%s,%s,,,%d,%s", symbol, period, limit, adjust))
		reqURL = "https://web.ifzq.gtimg.cn/appstock/app/fqkline/get?" + params.Encode()
	}

	req := t.client.R()
	req.SetHeader("User-Agent", stockdata.RandomUA())
	req.SetHeader("Accept", "*/*")
	req.SetHeader("Referer", "https://gu.qq.com")

	resp, err := req.Get(reqURL)
	if err != nil {
		logger.SugaredLogger.Errorf("TencentKLine HTTP error: %v", err)
		return result
	}
	if resp.StatusCode() != 200 {
		logger.SugaredLogger.Errorf("TencentKLine HTTP %d", resp.StatusCode())
		return result
	}

	body := string(resp.Body())
	jsonStr := t.stripVarPrefix(body, varName)
	if jsonStr == "" {
		logger.SugaredLogger.Errorf("TencentKLine: failed to strip var prefix, body prefix: %s", truncateStr(body, 200))
		return result
	}

	var tResp TencentKLineResponse
	if err := json.Unmarshal([]byte(jsonStr), &tResp); err != nil {
		logger.SugaredLogger.Errorf("TencentKLine JSON parse error: %v", err)
		return result
	}
	if tResp.Code != 0 {
		logger.SugaredLogger.Errorf("TencentKLine API error: code=%d msg=%s", tResp.Code, tResp.Msg)
		return result
	}

	return t.extractKLineData(&tResp, symbol, period, adjust)
}

func (t *TencentKLineApi) stripVarPrefix(body, varName string) string {
	trimmed := strings.TrimSpace(body)
	prefix := varName + "="
	if strings.HasPrefix(trimmed, prefix) {
		return strings.TrimSuffix(strings.TrimPrefix(trimmed, prefix), ";")
	}
	return trimmed
}

func (t *TencentKLineApi) extractKLineData(tResp *TencentKLineResponse, symbol, period, adjust string) *[]stockdata.KLineData {
	result := &[]stockdata.KLineData{}
	for _, stockData := range tResp.Data {
		var rows [][]string
		switch period {
		case "day":
			switch adjust {
			case "none":
				rows = stockData.Day
			case "hfq":
				rows = stockData.Hfqday
			default:
				if len(stockData.Qfqday) > 0 {
					rows = stockData.Qfqday
				} else {
					rows = stockData.Day
				}
			}
		case "week":
			switch adjust {
			case "none":
				rows = stockData.Week
			case "hfq":
				rows = stockData.Hfqweek
			default:
				if len(stockData.Qfqweek) > 0 {
					rows = stockData.Qfqweek
				} else {
					rows = stockData.Week
				}
			}
		case "month":
			switch adjust {
			case "none":
				rows = stockData.Month
			case "hfq":
				rows = stockData.Hfqmonth
			default:
				if len(stockData.Qfqmonth) > 0 {
					rows = stockData.Qfqmonth
				} else {
					rows = stockData.Month
				}
			}
		}
		if len(rows) == 0 {
			continue
		}
		converted := t.convertRowsToKLineData(rows)
		return &converted
	}
	return result
}

func (t *TencentKLineApi) convertRowsToKLineData(rows [][]string) []stockdata.KLineData {
	result := make([]stockdata.KLineData, 0, len(rows))
	for i, row := range rows {
		if len(row) < 6 {
			continue
		}
		kd := stockdata.KLineData{
			Day:    row[0],
			Open:   safeStr(row[1]),
			Close:  safeStr(row[2]),
			High:   safeStr(row[3]),
			Low:    safeStr(row[4]),
			Volume: safeStr(row[5]),
			Amount: "0",
		}
		if len(row) >= 7 {
			kd.Amount = safeStr(row[6])
		}
		if i > 0 {
			prevClose, _ := ParseFloatToFloat(rows[i-1][2])
			curClose, _ := ParseFloatToFloat(row[2])
			curHigh, _ := ParseFloatToFloat(row[3])
			curLow, _ := ParseFloatToFloat(row[4])
			if prevClose > 0 {
				kd.ChangePercent = fmt.Sprintf("%.2f", (curClose-prevClose)/prevClose*100)
				kd.ChangeValue = fmt.Sprintf("%.2f", curClose-prevClose)
				kd.Amplitude = fmt.Sprintf("%.2f", (curHigh-curLow)/prevClose*100)
			}
		}
		result = append(result, kd)
	}
	return result
}

// eastMoneyAdjustFromFlag 将前端复权标识转为东方财富 API 的 fqt 参数值。
// "qfq"→"1"(前复权)、"hfq"→"2"(后复权)、"none"/"0"→"0"(不复权)；
// 空串或无法识别时返回空串，保留 EastMoney API 默认行为（兼容旧调用方）。
func eastMoneyAdjustFromFlag(adjustFlag string) string {
	switch strings.ToLower(strings.TrimSpace(adjustFlag)) {
	case "qfq":
		return "1"
	case "hfq":
		return "2"
	case "none", "0":
		return "0"
	default:
		return ""
	}
}

// FetchKLineWithFallback 按降级链获取 K 线数据：MAC→东方财富→(港美股/海外指数日线 Yahoo)→新浪→腾讯→通达信。
// 分页请求支持 MAC、东方财富、通达信和港美股 Yahoo 日线。
// adjustFlag 可选，控制复权类型："qfq"前复权、"hfq"后复权、"none"/"0"不复权；
// 未传时各数据源保持原有默认行为（A股 MAC/通达信/腾讯默认前复权，港股默认不复权，EastMoney 走 API 默认）。
// 数据源复权支持：MAC/东财/通达信/腾讯支持 qfq/hfq/none；新浪仅返回不复权数据，请求 qfq/hfq 时自动跳过；
// 港美股 ExKLine2 协议不支持复权。
func FetchKLineWithFallback(stockCode, stockName, klt string, limit int, end string, adjustFlag ...string) *stockdata.KLineSourceResult {
	flag := stockdata.AdjustFlagFromVariadic(adjustFlag...)
	end = strings.TrimSpace(end)
	// 分页标记：end 非空表示图表向左拖动「取更早历史」。
	// MAC 通过 GetMACKLineDataBefore、通达信通过 GetKLineDataBefore（start 偏移翻页）深取后按 end 过滤，
	// 具备日期分页能力；新浪/腾讯不支持 end（会原样返回最新一段，合并后 added=0），分页请求不走它们。
	paged := end != ""

	// 币安 USDT-M 永续合约：独立行情体系，不走 A股/港美股降级链
	if stockcode.IsBinanceFuturesCode(stockCode) {
		return stockdata.BinanceHooks.FetchFromBinanceFutures(stockCode, klt, limit, end)
	}

	// Bitget 美股永续合约：独立行情体系，不走 A股/港美股降级链
	if stockcode.IsBitgetFuturesCode(stockCode) {
		return stockdata.BinanceHooks.FetchFromBitgetFutures(stockCode, klt, limit, end)
	}

	// OKX 合约（ok: 前缀，含币安/Bitget 没有的品种）：独立行情体系，走 OKX 公共 K 线接口。
	// 实现已拆至 backend/data/futures，经 OKXHooks 注入（避免 data↔futures 循环依赖）
	if stockdata.OKXHooks.IsOKXCode != nil && stockdata.OKXHooks.IsOKXCode(stockCode) && stockdata.OKXHooks.FetchKLine != nil {
		return stockdata.OKXHooks.FetchKLine(stockCode, klt, limit, end)
	}

	// 入口拦截：空代码或含中文等非法字符的代码（历史数据里 AI 报告分类标签如"市场分析"塞在 stock_code 字段）
	// 直接返回空结果，避免整条降级链逐源尝试——每条链会刷出 MAC/东财/新浪/腾讯多条错误日志并发起无效网络请求
	stockCode = strings.TrimSpace(stockCode)
	if !klineCodeTokenPattern.MatchString(stockCode) {
		logger.SugaredLogger.Warnf("K线代码非法，跳过降级链: %q (stockName=%q klt=%s)", stockCode, stockName, klt)
		return &stockdata.KLineSourceResult{Data: &[]stockdata.KLineData{}, Source: ""}
	}

	// MAC 为主力源：首屏与分页都先走它（分页由 GetMACKLineDataBefore 按日期过滤出更早一段）
	macResult := fetchFromMACWithTimeout(stockCode, klt, limit, end, 5*time.Second, flag)
	if macResult != nil && macResult.Data != nil && len(*macResult.Data) > 0 {
		macResult.Source = "tdx-mac"
		fillVolumeRatio(macResult.Data)
		return macResult
	}
	if !paged {
		logger.SugaredLogger.Warnf("MAC K线数据为空或超时，尝试东方财富数据源: code=%s klt=%s", stockCode, klt)
	}

	eastMoneyResult := fetchFromEastMoney(stockCode, stockName, klt, limit, end, flag)
	if eastMoneyResult != nil && eastMoneyResult.Data != nil && len(*eastMoneyResult.Data) > 0 {
		eastMoneyResult.Source = "eastmoney"
		fillVolumeRatio(eastMoneyResult.Data)
		return eastMoneyResult
	}

	// Yahoo returns unadjusted daily prices only; do not silently substitute
	// them when the caller explicitly requests adjusted prices.
	if supportsYahooDailyFallback(stockCode, klt, flag) {
		rows, err := NewYahooFinanceAPI().DailyKLine(stockCode, limit, end)
		if err == nil {
			fillVolumeRatio(&rows)
			return &stockdata.KLineSourceResult{Data: &rows, Source: "yahoo"}
		}
		logger.SugaredLogger.Warnf("Yahoo 日线获取失败: code=%s err=%v", stockCode, err)
	}

	// 分页请求：MAC/东财之后继续尝试通达信（主站协议支持 start 偏移翻页），
	// 新浪/腾讯不支持 end，跳过；全部无更早数据时返回空让前端视为「暂无更早数据」而不是误并最新段
	if paged {
		// 港美股/中证指数/海外指数：通达信主站协议不支持，MAC/东财失败后保持空兜底
		if stockcode.IsHKStockCode(stockCode) || stockcode.IsUSStockCode(stockCode) || stockcode.IsCSIIndexCode(stockCode) || stockcode.IsGlobalIndexCode(stockCode) {
			if macResult != nil {
				macResult.Source = "tdx-mac-ex"
				return macResult
			}
			return &stockdata.KLineSourceResult{Data: &[]stockdata.KLineData{}, Source: ""}
		}
		tdxPagedResult := fetchFromTdx(stockCode, klt, limit, end, flag)
		if tdxPagedResult != nil && tdxPagedResult.Data != nil && len(*tdxPagedResult.Data) > 0 {
			tdxPagedResult.Source = "tdx"
			fillVolumeRatio(tdxPagedResult.Data)
			return tdxPagedResult
		}
		logger.SugaredLogger.Warnf("分页取更早K线失败（MAC/东方财富/通达信均无更早数据）: code=%s klt=%s end=%s", stockCode, klt, end)
		return &stockdata.KLineSourceResult{Data: &[]stockdata.KLineData{}, Source: ""}
	}

	// 港美股/中证指数/海外指数：MAC失败后仅走东方财富；海外指数日线已由上方 Yahoo 兜底，
	// 新浪/腾讯/通达信不支持港美股/.CSI/100.XXX海外指数
	if stockcode.IsHKStockCode(stockCode) || stockcode.IsUSStockCode(stockCode) || stockcode.IsCSIIndexCode(stockCode) || stockcode.IsGlobalIndexCode(stockCode) {
		if macResult != nil {
			macResult.Source = "tdx-mac-ex"
			return macResult
		}
		return &stockdata.KLineSourceResult{Data: &[]stockdata.KLineData{}, Source: ""}
	}

	logger.SugaredLogger.Warnf("EastMoney K线数据为空或失败，尝试新浪数据源: code=%s klt=%s", stockCode, klt)

	sinaResult := FetchFromSina(stockCode, klt, limit, flag)
	if sinaResult != nil && sinaResult.Data != nil && len(*sinaResult.Data) > 0 {
		sinaResult.Source = "sina"
		fillVolumeRatio(sinaResult.Data)
		return sinaResult
	}
	logger.SugaredLogger.Warnf("新浪K线数据也为空，尝试腾讯数据源: code=%s klt=%s", stockCode, klt)

	tencentResult := FetchFromTencent(stockCode, klt, limit, flag)
	if tencentResult != nil && tencentResult.Data != nil && len(*tencentResult.Data) > 0 {
		tencentResult.Source = "tencent"
		fillVolumeRatio(tencentResult.Data)
		return tencentResult
	}
	logger.SugaredLogger.Warnf("腾讯K线数据也为空，尝试通达信数据源: code=%s klt=%s", stockCode, klt)

	tdxResult := fetchFromTdx(stockCode, klt, limit, "", flag)
	if tdxResult != nil && tdxResult.Data != nil && len(*tdxResult.Data) > 0 {
		tdxResult.Source = "tdx"
		fillVolumeRatio(tdxResult.Data)
		return tdxResult
	}
	logger.SugaredLogger.Warnf("通达信K线数据也为空: code=%s klt=%s", stockCode, klt)

	if eastMoneyResult != nil {
		eastMoneyResult.Source = "eastmoney"
		return eastMoneyResult
	}
	return &stockdata.KLineSourceResult{Data: &[]stockdata.KLineData{}, Source: ""}
}

// fillVolumeRatio 补算量比：量比 = 当日成交量 / 过去5日平均成交量
func fillVolumeRatio(data *[]stockdata.KLineData) {
	if data == nil || len(*data) < 6 {
		return
	}
	list := *data
	for i := 5; i < len(list); i++ {
		if list[i].VolumeRatio != "" {
			continue
		}
		curVol, err := strconv.ParseFloat(list[i].Volume, 64)
		if err != nil || curVol <= 0 {
			continue
		}
		var sum float64
		validDays := 0
		for j := i - 5; j < i; j++ {
			v, err := strconv.ParseFloat(list[j].Volume, 64)
			if err == nil && v > 0 {
				sum += v
				validDays++
			}
		}
		if validDays > 0 {
			avg := sum / float64(validDays)
			if avg > 0 {
				list[i].VolumeRatio = fmt.Sprintf("%.2f", curVol/avg)
			}
		}
	}
}

func fetchFromEastMoney(stockCode, stockName, klt string, limit int, end string, adjustFlag string) *stockdata.KLineSourceResult {
	api := NewEastMoneyKLineApi(stockdata.GetSettingConfig())
	emAdjust := eastMoneyAdjustFromFlag(adjustFlag)
	var data *[]stockdata.KLineData
	if strings.TrimSpace(end) == "" {
		data = api.GetKLineDataBefore(stockCode, klt, emAdjust, limit, "20500101")
	} else {
		data = api.GetKLineDataBefore(stockCode, klt, emAdjust, limit, end)
	}
	return &stockdata.KLineSourceResult{Data: data}
}

// FetchFromSina 新浪单源 K 线（仅不复权；请求 qfq/hfq 时返回空，交由后续数据源）；
// 导出供 fund 子包的场内基金 K 线降级链直接调用（fund 已 import 本包，无需再经 data 侧钩子）。
func FetchFromSina(stockCode, klt string, limit int, adjustFlag ...string) *stockdata.KLineSourceResult {
	api := NewSinaKLineApi(stockdata.GetSettingConfig())
	data := api.GetKLineData(stockCode, klt, limit, adjustFlag...)
	return &stockdata.KLineSourceResult{Data: data}
}

// FetchFromTencent 腾讯单源 K 线，支持 qfq/hfq/none 复权；导出供 fund 子包的场内基金 K 线降级链直接调用。
func FetchFromTencent(stockCode, klt string, limit int, adjustFlag ...string) *stockdata.KLineSourceResult {
	api := NewTencentKLineApi(stockdata.GetSettingConfig())
	data := api.GetKLineData(stockCode, klt, limit, adjustFlag...)
	return &stockdata.KLineSourceResult{Data: data}
}

func fetchFromTdx(stockCode, klt string, limit int, end string, adjustFlag string) *stockdata.KLineSourceResult {
	var data *[]stockdata.KLineData
	if strings.TrimSpace(end) == "" {
		data = stockdata.TdxHooks.FetchKLineData(stockCode, klt, limit, adjustFlag)
	} else {
		// 普通通达信主站协议支持 start 偏移翻页（GetKLineDataBefore 深取后按 end 过滤），具备分页能力
		data = stockdata.TdxHooks.FetchKLineDataBefore(stockCode, klt, limit, end, adjustFlag)
	}
	return &stockdata.KLineSourceResult{Data: data}
}

func fetchFromMAC(stockCode, klt string, limit int, end string, adjustFlag string) *stockdata.KLineSourceResult {
	var data *[]stockdata.KLineData
	if strings.TrimSpace(end) == "" {
		data = stockdata.TdxHooks.FetchMACKLineData(stockCode, klt, limit, adjustFlag)
	} else {
		data = stockdata.TdxHooks.FetchMACKLineDataBefore(stockCode, klt, limit, end, adjustFlag)
	}
	return &stockdata.KLineSourceResult{Data: data}
}

func fetchFromMACWithTimeout(stockCode, klt string, limit int, end string, timeout time.Duration, adjustFlag string) *stockdata.KLineSourceResult {
	type result struct {
		rs *stockdata.KLineSourceResult
		ok bool
	}
	ch := make(chan result, 1)
	go func() {
		rs := fetchFromMAC(stockCode, klt, limit, end, adjustFlag)
		ch <- result{rs: rs, ok: true}
	}()

	select {
	case r := <-ch:
		return r.rs
	case <-time.After(timeout):
		logger.SugaredLogger.Warnf("fetchFromMAC 超时 (%v)，降级到下一个数据源: code=%s klt=%s", timeout, stockCode, klt)
		return nil
	}
}

func AggregateSinaMonthKLine(dailyData *[]stockdata.KLineData) *[]stockdata.KLineData {
	if dailyData == nil || len(*dailyData) == 0 {
		return dailyData
	}
	arr := *dailyData
	grouped := make(map[string][]stockdata.KLineData)
	var monthKeys []string
	for _, kd := range arr {
		monthKey := extractMonthKey(kd.Day)
		if monthKey == "" {
			continue
		}
		if _, exists := grouped[monthKey]; !exists {
			monthKeys = append(monthKeys, monthKey)
		}
		grouped[monthKey] = append(grouped[monthKey], kd)
	}
	result := make([]stockdata.KLineData, 0, len(monthKeys))
	for _, mk := range monthKeys {
		group := grouped[mk]
		if len(group) == 0 {
			continue
		}
		first := group[0]
		last := group[len(group)-1]
		highF := -1e18
		lowF := 1e18
		volSum := 0.0
		amtSum := 0.0
		for _, k := range group {
			h, _ := ParseFloatToFloat(k.High)
			l, _ := ParseFloatToFloat(k.Low)
			v, _ := ParseFloatToFloat(k.Volume)
			a, _ := ParseFloatToFloat(k.Amount)
			if h > highF {
				highF = h
			}
			if l < lowF {
				lowF = l
			}
			volSum += v
			amtSum += a
		}
		highS := first.High
		lowS := first.Low
		if highF > -1e17 {
			highS = fmt.Sprintf("%.2f", highF)
		}
		if lowF < 1e17 {
			lowS = fmt.Sprintf("%.2f", lowF)
		}
		result = append(result, stockdata.KLineData{
			Day:           last.Day,
			Open:          first.Open,
			Close:         last.Close,
			High:          highS,
			Low:           lowS,
			Volume:        fmt.Sprintf("%.0f", volSum),
			Amount:        fmt.Sprintf("%.2f", amtSum),
			ChangePercent: last.ChangePercent,
			ChangeValue:   last.ChangeValue,
			Amplitude:     last.Amplitude,
			TurnoverRate:  last.TurnoverRate,
		})
	}
	return &result
}

func extractMonthKey(dayStr string) string {
	s := strings.TrimSpace(dayStr)
	if len(s) >= 7 && s[4] == '-' {
		return s[:7]
	}
	if len(s) >= 6 {
		return s[:4] + "-" + s[4:6]
	}
	if len(s) >= 10 && (strings.Contains(s, "/") || strings.Contains(s, "-")) {
		t, err := time.Parse("2006-01-02", strings.ReplaceAll(s, "/", "-"))
		if err == nil {
			return t.Format("2006-01")
		}
	}
	return ""
}
