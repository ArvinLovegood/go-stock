package futures

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/logger"

	stockdata "go-stock/backend/data"
)

// 币安 USDT-M 合约交易数据源门面：公共行情（免签）+ 私有账户/交易接口（HMAC 签名）。
// 与 OKX 门面（okx_trade_api.go）同模式：
//   - 双环境显式指定（simulated=true 走 testnet 模拟盘，false 走主网实盘），账户互相独立；
//   - 交易开关（Settings.BinanceEnableTrade）拦截下单/撤单，查询不受限；
//   - 合约规格（exchangeInfo）与 24h 行情 6h/3s 缓存，按环境独立缓存（testnet 与主网规格不同）。
//
// 数量单位为基础币数量（BTC 合约 0.01 即 0.01 BTC），无 OKX「张」概念；
// 止盈止损通过下单后追加 TAKE_PROFIT_MARKET / STOP_MARKET（closePosition=true）实现。

// ===== JSON 数值兼容 =====

// binanceJSONNum 兼容数字与字符串数值（币安各接口混用两种形式）。
type binanceJSONNum float64

func (n *binanceJSONNum) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` {
		*n = 0
		return nil
	}
	if len(s) > 0 && s[0] == '"' {
		s = strings.Trim(s, `"`)
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		*n = 0
		return nil
	}
	*n = binanceJSONNum(f)
	return nil
}

// binanceJSONInt 兼容数字与字符串的整型（orderId 等大整数，避免 float64 精度丢失）。
type binanceJSONInt int64

func (n *binanceJSONInt) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "null" || s == `""` {
		*n = 0
		return nil
	}
	if len(s) > 0 && s[0] == '"' {
		s = strings.Trim(s, `"`)
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		*n = 0
		return nil
	}
	*n = binanceJSONInt(v)
	return nil
}

func (n binanceJSONNum) F() float64 { return float64(n) }
func (n binanceJSONNum) S() string  { return strconv.FormatFloat(float64(n), 'f', -1, 64) }
func (n binanceJSONInt) I() int64   { return int64(n) }
func (n binanceJSONInt) S() string  { return strconv.FormatInt(int64(n), 10) }

// binanceJSONStr 兼容字符串与数字的字符串字段（orderId 在部分接口为 JSON 数字）。
type binanceJSONStr string

func (s *binanceJSONStr) UnmarshalJSON(b []byte) error {
	raw := strings.TrimSpace(string(b))
	raw = strings.Trim(raw, `"`)
	if raw == "null" {
		raw = ""
	}
	*s = binanceJSONStr(raw)
	return nil
}

// ===== 类型 =====

// BinanceSymbolSpec /fapi/v1/exchangeInfo 合约规格（交易面板下单校验与精度用）。
type BinanceSymbolSpec struct {
	Symbol            string  `json:"symbol"` // BTCUSDT
	BaseAsset         string  `json:"baseAsset"`
	DisplayName       string  `json:"displayName"`
	Status            string  `json:"status"`
	PricePrecision    int     `json:"pricePrecision"`
	QuantityPrecision int     `json:"quantityPrecision"`
	StepSize          float64 `json:"stepSize"` // LOT_SIZE 步进
	MinQty            float64 `json:"minQty"`   // 最小下单量
	MaxQty            float64 `json:"maxQty"`
	TickSize          float64 `json:"tickSize"` // 价格步进
	MinNotional       float64 `json:"minNotional"`
	MaxLeverage       int     `json:"maxLeverage"`
	IsTradFi          bool    `json:"isTradFi"` // 美股/ETF/大宗商品永续
}

// BinanceTicker /fapi/v1/ticker/24hr 24h 行情（交易面板列表用）。
type BinanceTicker struct {
	Symbol             string `json:"symbol"`
	LastPrice          string `json:"lastPrice"`
	OpenPrice          string `json:"openPrice"`
	PriceChangePercent string `json:"priceChangePercent"`
	HighPrice          string `json:"highPrice"`
	LowPrice           string `json:"lowPrice"`
	Volume             string `json:"volume"`
	QuoteVolume        string `json:"quoteVolume"`
}

// BinanceBalanceAsset 单币种资产余额（/fapi/v2/balance 行，数值字段字符串/数字兼容）。
type BinanceBalanceAsset struct {
	Asset            string         `json:"asset"`
	Balance          binanceJSONNum `json:"balance"`          // 钱包余额
	MarginBalance    binanceJSONNum `json:"marginBalance"`    // 保证金余额（钱包 + 未实现盈亏）
	AvailableBalance binanceJSONNum `json:"availableBalance"` // 可用余额
	CrossUnPnl       binanceJSONNum `json:"crossUnPnl"`       // 全仓未实现盈亏
}

// BinanceBalance 账户余额。
type BinanceBalance struct {
	TotalEq float64               `json:"totalEq"` // 总权益（各资产保证金余额合计，USD 口径）
	Details []BinanceBalanceAsset `json:"details"`
}

// BinanceAccountConfig 账户配置（/fapi/v2/account + /fapi/v1/positionSide/dual）。
type BinanceAccountConfig struct {
	DualSidePosition      bool   `json:"dualSidePosition"` // true=双向持仓（下单需带 positionSide LONG/SHORT）
	TotalWalletBalance    string `json:"totalWalletBalance"`
	TotalMarginBalance    string `json:"totalMarginBalance"`
	TotalMaintMargin      string `json:"totalMaintMargin"`
	TotalUnrealizedProfit string `json:"totalUnrealizedProfit"`
	AvailableBalance      string `json:"availableBalance"`
}

// MaintMarginRatioPct 维持保证金 / 保证金余额（%）。权益为 0 时返回 0。
func (c *BinanceAccountConfig) MaintMarginRatioPct() float64 {
	if c == nil {
		return 0
	}
	maint, _ := strconv.ParseFloat(strings.TrimSpace(c.TotalMaintMargin), 64)
	eq, _ := strconv.ParseFloat(strings.TrimSpace(c.TotalMarginBalance), 64)
	if eq <= 0 {
		return 0
	}
	return maint / eq * 100
}

// BinancePosition /fapi/v2/positionRisk 持仓（数值字段字符串/数字兼容）。
type BinancePosition struct {
	Symbol           string         `json:"symbol"`
	PositionSide     string         `json:"positionSide"` // BOTH / LONG / SHORT
	PositionAmt      binanceJSONNum `json:"positionAmt"`  // 持仓数量（基础币，负数=空头）
	EntryPrice       binanceJSONNum `json:"entryPrice"`
	MarkPrice        binanceJSONNum `json:"markPrice"`
	UnRealizedProfit binanceJSONNum `json:"unRealizedProfit"`
	LiquidationPrice binanceJSONNum `json:"liquidationPrice"`
	Leverage         binanceJSONNum `json:"leverage"`
	MarginType       string         `json:"marginType"` // cross / isolated
	Notional         binanceJSONNum `json:"notional"`
	UpdateTime       int64          `json:"updateTime"`
}

// 收益率（%）：未实现盈亏 / 名义成本（|持仓量|×开仓均价）。
func (p BinancePosition) UplRatio() float64 {
	cost := absF(p.PositionAmt.F()) * p.EntryPrice.F()
	if cost <= 0 {
		return 0
	}
	return p.UnRealizedProfit.F() / cost * 100
}

// BinanceOrder /fapi/v1/openOrders、/fapi/v1/allOrders 订单；条件单（止盈止损）来自
// /fapi/v1/algoOpenOrders（Algo Order API），以 AlgoId 区分。
type BinanceOrder struct {
	Symbol        string         `json:"symbol"`
	OrderId       binanceJSONStr `json:"orderId"` // 兼容数字/字符串
	AlgoId        binanceJSONStr `json:"algoId"`  // 条件单 algoId（Algo Order API，非空=条件单）
	ClientOrderId string         `json:"clientOrderId"`
	Side          string         `json:"side"`         // BUY / SELL
	PositionSide  string         `json:"positionSide"` // BOTH / LONG / SHORT
	Type          string         `json:"type"`         // LIMIT / MARKET / STOP_MARKET / TAKE_PROFIT_MARKET ...
	Status        string         `json:"status"`       // NEW / PARTIALLY_FILLED / FILLED / CANCELED ...
	TimeInForce   string         `json:"timeInForce"`
	Price         string         `json:"price"`
	AvgPrice      string         `json:"avgPrice"`
	StopPrice     string         `json:"stopPrice"`
	OrigQty       string         `json:"origQty"`
	ExecutedQty   string         `json:"executedQty"`
	CumQuote      string         `json:"cumQuote"`
	ReduceOnly    bool           `json:"reduceOnly"`
	ClosePosition bool           `json:"closePosition"`
	WorkingType   string         `json:"workingType"` // MARK_PRICE / CONTRACT_PRICE
	OrigType      string         `json:"origType"`
	Time          int64          `json:"time"`
	UpdateTime    int64          `json:"updateTime"`
}

// BinanceTradeFill /fapi/v1/userTrades 成交明细（数值字段字符串/数字兼容）。
type BinanceTradeFill struct {
	Symbol          string         `json:"symbol"`
	OrderId         binanceJSONStr `json:"orderId"` // 兼容数字/字符串
	Side            string         `json:"side"`
	PositionSide    string         `json:"positionSide"`
	Price           binanceJSONNum `json:"price"`
	Qty             binanceJSONNum `json:"qty"`
	QuoteQty        binanceJSONNum `json:"quoteQty"`
	Commission      binanceJSONNum `json:"commission"`
	CommissionAsset string         `json:"commissionAsset"`
	RealizedPnl     binanceJSONNum `json:"realizedPnl"`
	Time            int64          `json:"time"`
}

// BinanceOrderRequest 下单请求。Quantity/Price 为字符串（前端/AI 传入原样精度处理在核心内完成）。
type BinanceOrderRequest struct {
	Symbol       string `json:"symbol"`                 // BTCUSDT
	Side         string `json:"side"`                   // buy / sell（大小写兼容）
	Type         string `json:"type"`                   // limit / market（大小写兼容）
	PositionSide string `json:"positionSide,omitempty"` // LONG / SHORT / BOTH（双向持仓账户必填其一）
	Quantity     string `json:"quantity"`
	Price        string `json:"price,omitempty"`       // 限价单必填
	ReduceOnly   *bool  `json:"reduceOnly,omitempty"`  // 只减仓（单向持仓模式有效）
	TpTriggerPx  string `json:"tpTriggerPx,omitempty"` // 止盈触发价（下单成功后追加 TAKE_PROFIT_MARKET）
	SlTriggerPx  string `json:"slTriggerPx,omitempty"` // 止损触发价（下单成功后追加 STOP_MARKET）
	WorkingType  string `json:"workingType,omitempty"` // MARK_PRICE / CONTRACT_PRICE（默认 CONTRACT_PRICE）
}

// BinancePlaceOrderResult 下单/撤单结果。
type BinancePlaceOrderResult struct {
	OrderId   string `json:"orderId"`
	SCode     string `json:"sCode"` // "0" 成功
	SMsg      string `json:"sMsg"`
	TpOrderId string `json:"tpOrderId,omitempty"`
	SlOrderId string `json:"slOrderId,omitempty"`
	Warning   string `json:"warning,omitempty"` // 追加止盈止损失败的提示（主单不受影响）
}

// BinanceLeverageResult /fapi/v1/leverage 设置杠杆响应。
type BinanceLeverageResult struct {
	Symbol           string         `json:"symbol"`
	Leverage         binanceJSONNum `json:"leverage"`
	MaxNotionalValue string         `json:"maxNotionalValue"`
}

// ===== 合约规格与行情缓存（按环境独立） =====

const (
	binanceSpecTTL    = 6 * time.Hour
	binanceTickerTTL  = 15 * time.Second // 主网 24hr 全量响应约 1.5MB，TTL 过短会导致轮询频繁拉大响应
	binanceDualTTLOne = 10 * time.Minute
)

// binanceAlgoOrdersUnavailableAt 各环境 /fapi/v1/algoOpenOrders 首次 404 的 unix 秒（0=可用/未探测）。
// 主网当前无该端点（条件单迁移分环境推进），404 后 6h 内跳过请求。
var binanceAlgoOrdersUnavailableAt = [2]atomic.Int64{}

type binanceSpecCache struct {
	mu        sync.RWMutex
	fetchedAt time.Time
	list      []BinanceSymbolSpec
	bySymbol  map[string]BinanceSymbolSpec
}

var binanceSpecCaches = [2]*binanceSpecCache{{}, {}} // [0]=主网实盘, [1]=testnet 模拟盘

type binanceTickerCache struct {
	mu        sync.RWMutex
	fetchedAt time.Time
	list      []BinanceTicker
}

var binanceTickerCaches = [2]*binanceTickerCache{{}, {}}

func specIdx(simulated bool) int {
	if simulated {
		return 1
	}
	return 0
}

// getBinanceSymbolSpecs 拉取（带缓存）某环境 USDT 永续合约规格；返回列表与 symbol→规格映射。
// 请求失败时降级返回过期缓存（可用优先），无缓存返回 nil。
func getBinanceSymbolSpecs(simulated bool) ([]BinanceSymbolSpec, map[string]BinanceSymbolSpec) {
	c := binanceSpecCaches[specIdx(simulated)]
	c.mu.RLock()
	fresh := c.list != nil && time.Since(c.fetchedAt) < binanceSpecTTL
	list, bySymbol := c.list, c.bySymbol
	c.mu.RUnlock()
	if fresh {
		return list, bySymbol
	}

	body, err := doBinanceTradeRequest(context.Background(), simulated, nil, http.MethodGet, "/fapi/v1/exchangeInfo", nil)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币安合约规格失败: sim=%v err=%v", simulated, err)
		return list, bySymbol // 降级旧缓存
	}
	var raw struct {
		Symbols []struct {
			Symbol            string `json:"symbol"`
			ContractType      string `json:"contractType"`
			Status            string `json:"status"`
			BaseAsset         string `json:"baseAsset"`
			QuoteAsset        string `json:"quoteAsset"`
			PricePrecision    int    `json:"pricePrecision"`
			QuantityPrecision int    `json:"quantityPrecision"`
			Filters           []struct {
				FilterType      string `json:"filterType"`
				StepSize        string `json:"stepSize"`
				MinQty          string `json:"minQty"`
				MaxQty          string `json:"maxQty"`
				TickSize        string `json:"tickSize"`
				Notional        string `json:"notional"`
				InitialLeverage int    `json:"initialLeverage"`
			} `json:"filters"`
		} `json:"symbols"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		logger.SugaredLogger.Warnf("解析币安合约规格失败: %v", err)
		return list, bySymbol
	}

	newList := make([]BinanceSymbolSpec, 0, len(raw.Symbols))
	newBy := make(map[string]BinanceSymbolSpec, len(raw.Symbols))
	for _, s := range raw.Symbols {
		ct := strings.ToUpper(s.ContractType)
		if (ct != "PERPETUAL" && ct != "TRADIFI_PERPETUAL") ||
			!strings.EqualFold(s.Status, "TRADING") || !strings.EqualFold(s.QuoteAsset, "USDT") {
			continue
		}
		spec := BinanceSymbolSpec{
			Symbol:            strings.ToUpper(s.Symbol),
			BaseAsset:         strings.ToUpper(s.BaseAsset),
			Status:            s.Status,
			PricePrecision:    s.PricePrecision,
			QuantityPrecision: s.QuantityPrecision,
			MaxLeverage:       20,
			IsTradFi:          ct == "TRADIFI_PERPETUAL",
		}
		spec.DisplayName = binanceDisplayName(spec.BaseAsset, spec.IsTradFi)
		for _, f := range s.Filters {
			switch f.FilterType {
			case "LOT_SIZE":
				spec.StepSize = parseBinanceFilterNum(f.StepSize)
				spec.MinQty = parseBinanceFilterNum(f.MinQty)
				spec.MaxQty = parseBinanceFilterNum(f.MaxQty)
			case "PRICE_FILTER":
				spec.TickSize = parseBinanceFilterNum(f.TickSize)
			case "MIN_NOTIONAL":
				spec.MinNotional = parseBinanceFilterNum(f.Notional)
			case "LEVERAGE_FILTER":
				if f.InitialLeverage > 0 {
					spec.MaxLeverage = f.InitialLeverage
				}
			}
		}
		newList = append(newList, spec)
		newBy[spec.Symbol] = spec
	}
	if len(newList) == 0 {
		return list, bySymbol
	}
	c.mu.Lock()
	c.list, c.bySymbol, c.fetchedAt = newList, newBy, time.Now()
	c.mu.Unlock()
	return newList, newBy
}

// parseBinanceFilterNum 规格过滤器数值（字符串形式）。
func parseBinanceFilterNum(s string) float64 {
	f, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return f
}

// binanceLookupSymbolSpec 查询单个合约规格；缓存为空时尝试拉取一次。
func binanceLookupSymbolSpec(simulated bool, symbol string) *BinanceSymbolSpec {
	_, bySymbol := getBinanceSymbolSpecs(simulated)
	if bySymbol == nil {
		return nil
	}
	if spec, ok := bySymbol[strings.ToUpper(strings.TrimSpace(symbol))]; ok {
		return &spec
	}
	return nil
}

// GetBinanceSymbolSpecsForEnv 供面板下拉/搜索使用的规格列表（simulated=true 模拟盘）。
func GetBinanceSymbolSpecsForEnv(simulated bool) []BinanceSymbolSpec {
	list, _ := getBinanceSymbolSpecs(simulated)
	return list
}

// GetBinanceTradeTickersForEnv 某环境全部 24h 行情（公共接口；simulated=true 时请求 testnet）。
func GetBinanceTradeTickersForEnv(simulated bool) []BinanceTicker {
	c := binanceTickerCaches[specIdx(simulated)]
	c.mu.RLock()
	fresh := c.list != nil && time.Since(c.fetchedAt) < binanceTickerTTL
	list := c.list
	c.mu.RUnlock()
	if fresh {
		return list
	}

	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	body, err := doBinanceTradeRequest(ctx, simulated, nil, http.MethodGet, "/fapi/v1/ticker/24hr", nil)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币安24h行情失败: sim=%v err=%v", simulated, err)
		return list
	}
	var raw []BinanceTicker
	if err := json.Unmarshal(body, &raw); err != nil {
		logger.SugaredLogger.Warnf("解析币安24h行情失败: %v", err)
		return list
	}
	// 仅保留 USDT 永续（规格表可用时按其过滤，剔除交割合约等）
	if _, bySymbol := getBinanceSymbolSpecs(simulated); bySymbol != nil {
		filtered := make([]BinanceTicker, 0, len(raw))
		for _, t := range raw {
			if _, ok := bySymbol[strings.ToUpper(t.Symbol)]; ok {
				filtered = append(filtered, t)
			}
		}
		raw = filtered
	}
	if len(raw) == 0 {
		return list
	}
	c.mu.Lock()
	c.list, c.fetchedAt = raw, time.Now()
	c.mu.Unlock()
	return raw
}

// ===== K 线（交易面板图表用，按环境取各自行情） =====

// BinanceCandle 单根 K 线（/fapi/v1/klines，字段语义与 OKXCandle 对齐，供前端 lightweight-charts 使用）。
type BinanceCandle struct {
	Ts      int64   `json:"ts"` // 开盘时间（毫秒）
	Open    float64 `json:"open"`
	High    float64 `json:"high"`
	Low     float64 `json:"low"`
	Close   float64 `json:"close"`
	Vol     float64 `json:"vol"`    // 成交量（基础币）
	VolCcy  float64 `json:"volCcy"` // 成交额（计价币 USDT）
	Confirm bool    `json:"confirm"`
}

// binanceBarToInterval 前端周期标识（与 OKX 面板一致）→ 币安 K 线 interval。
// 注意：分钟/小时/天为小写（1m/1h/1d），月线为大写 1M，两者大小写敏感不可混用。
func binanceBarToInterval(bar string) string {
	switch bar {
	case "1m", "3m", "5m", "15m", "30m":
		return bar
	case "1H":
		return "1h"
	case "2H":
		return "2h"
	case "4H":
		return "4h"
	case "6H":
		return "6h"
	case "8H":
		return "8h"
	case "12H":
		return "12h"
	case "1D":
		return "1d"
	case "1W":
		return "1w"
	case "1M":
		return "1M"
	default:
		return "15m"
	}
}

// binanceCandleCaches K 线缓存：[0]=实盘, [1]=模拟盘，key=symbol|interval|limit。
var binanceCandleCaches = [2]struct {
	mu sync.Mutex
	m  map[string]binanceCandleEntry
}{}

type binanceCandleEntry struct {
	list      []BinanceCandle
	fetchedAt time.Time
}

// GetBinanceCandleListForEnv 某环境合约 K 线（公共接口；simulated=true 时请求 testnet，与面板行情同源）。
// bar 支持 1m/3m/5m/15m/30m/1H/2H/4H/6H/12H/1D/1W/1M；limit 1~1500，默认 200。
func GetBinanceCandleListForEnv(simulated bool, symbol, bar string, limit int) []BinanceCandle {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	interval := binanceBarToInterval(bar)
	if limit <= 0 {
		limit = 200
	}
	if limit > 1500 {
		limit = 1500
	}
	key := fmt.Sprintf("%s|%s|%d", symbol, interval, limit)

	c := &binanceCandleCaches[specIdx(simulated)]
	c.mu.Lock()
	if e, ok := c.m[key]; ok && time.Since(e.fetchedAt) < binanceTTLKline {
		list := e.list
		c.mu.Unlock()
		return list
	}
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	params := url.Values{}
	params.Set("symbol", symbol)
	params.Set("interval", interval)
	params.Set("limit", strconv.Itoa(limit))
	body, err := doBinanceTradeRequest(ctx, simulated, nil, http.MethodGet, "/fapi/v1/klines", params)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币安K线失败: sim=%v symbol=%s interval=%s err=%v", simulated, symbol, interval, err)
		// 失败时回退最近一次成功缓存（若存在），避免图表直接空白
		c.mu.Lock()
		if e, ok := c.m[key]; ok {
			list := e.list
			c.mu.Unlock()
			return list
		}
		c.mu.Unlock()
		return []BinanceCandle{}
	}

	var rows [][]json.RawMessage
	if err := json.Unmarshal(body, &rows); err != nil {
		logger.SugaredLogger.Warnf("解析币安K线失败: sim=%v symbol=%s err=%v", simulated, symbol, err)
		return []BinanceCandle{}
	}
	list := make([]BinanceCandle, 0, len(rows))
	for i, row := range rows {
		if len(row) < 6 {
			continue
		}
		var ts int64
		var o, h, l, cl, v, vc binanceJSONNum
		_ = json.Unmarshal(row[0], &ts)
		_ = json.Unmarshal(row[1], &o)
		_ = json.Unmarshal(row[2], &h)
		_ = json.Unmarshal(row[3], &l)
		_ = json.Unmarshal(row[4], &cl)
		_ = json.Unmarshal(row[5], &v)
		if len(row) > 7 {
			_ = json.Unmarshal(row[7], &vc)
		}
		list = append(list, BinanceCandle{
			Ts: ts, Open: o.F(), High: h.F(), Low: l.F(), Close: cl.F(), Vol: v.F(), VolCcy: vc.F(),
			// 币安无 confirm 字段：最后一根为进行中的 K 线
			Confirm: i < len(rows)-1,
		})
	}
	if len(list) == 0 {
		return []BinanceCandle{}
	}
	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]binanceCandleEntry{}
	}
	c.m[key] = binanceCandleEntry{list: list, fetchedAt: time.Now()}
	c.mu.Unlock()
	return list
}

// binanceLeverageCaches 各合约当前杠杆倍数缓存：[0]=实盘, [1]=模拟盘。
var binanceLeverageCaches = [2]struct {
	mu        sync.Mutex
	m         map[string]int
	fetchedAt time.Time
}{}

// GetBinanceLeverageMapForEnv 全部合约当前杠杆倍数（/fapi/v2/positionRisk 返回全部品种行含零仓位，
// leverage 为各合约当前设置的杠杆倍数；60s 缓存）。用于已实现盈亏收益率折算保证金口径
// （收益率 = 净盈亏 / (名义价值/杠杆)）；历史委托/成交明细接口不带成交时点杠杆，以当前设置近似。
func GetBinanceLeverageMapForEnv(simulated bool) map[string]int {
	idx := specIdx(simulated)
	c := &binanceLeverageCaches[idx]
	c.mu.Lock()
	if c.m != nil && time.Since(c.fetchedAt) < 60*time.Second {
		m := c.m
		c.mu.Unlock()
		return m
	}
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	body, err := binanceSignedGet(ctx, simulated, "/fapi/v2/positionRisk", nil)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币安合约杠杆表失败: sim=%v err=%v", simulated, err)
		c.mu.Lock()
		m := c.m
		c.mu.Unlock()
		if m != nil {
			return m
		}
		return map[string]int{}
	}
	var rows []BinancePosition
	if err := json.Unmarshal(body, &rows); err != nil {
		logger.SugaredLogger.Warnf("解析币安合约杠杆表失败: %v", err)
		return map[string]int{}
	}
	m := make(map[string]int, len(rows))
	for _, p := range rows {
		if p.Symbol == "" {
			continue
		}
		m[p.Symbol] = int(p.Leverage.F())
	}
	c.mu.Lock()
	c.m, c.fetchedAt = m, time.Now()
	c.mu.Unlock()
	return m
}

// ===== 持仓模式缓存 =====

// binanceDualSideCaches 双向持仓开关缓存：[0]=实盘, [1]=模拟盘（值为 binanceDualSideEntry）。
var binanceDualSideCaches = [2]atomic.Value{}

type binanceDualSideEntry struct {
	val       bool
	expiresAt time.Time
}

// binanceDualSidePositionCached 查询某环境账户持仓模式；失败按单向持仓（false）处理。
func binanceDualSidePositionCached(simulated bool) bool {
	idx := specIdx(simulated)
	if v := binanceDualSideCaches[idx].Load(); v != nil {
		if e, ok := v.(binanceDualSideEntry); ok && time.Now().Before(e.expiresAt) {
			return e.val
		}
	}
	cfg, err := GetBinanceAccountConfigForEnv(simulated)
	if err != nil || cfg == nil {
		return false
	}
	binanceDualSideCaches[idx].Store(binanceDualSideEntry{val: cfg.DualSidePosition, expiresAt: time.Now().Add(binanceDualTTLOne)})
	return cfg.DualSidePosition
}

// ===== 私有接口 =====

// binanceSignedDo 统一的私有接口请求：超时控制 + -1021 时间戳偏差自动校准重试（一次）。
func binanceSignedDo(simulated bool, cred *binanceTradeCredentials, method, path string, params url.Values) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	body, err := doBinanceTradeRequest(ctx, simulated, cred, method, path, params)
	var be *binanceTradeBizError
	if err != nil && errors.As(err, &be) && be.code == -1021 {
		binanceResetTimeOffset(simulated)
		return doBinanceTradeRequest(ctx, simulated, cred, method, path, params)
	}
	return body, err
}

func binanceSignedGet(ctx context.Context, simulated bool, path string, params url.Values) ([]byte, error) {
	cred := binanceTradeGetCredentialsForEnv(simulated)
	if cred == nil {
		return nil, binanceTradeCredMissingErrorForEnv(simulated)
	}
	_ = ctx // 超时由 binanceSignedDo 统一控制
	return binanceSignedDo(simulated, cred, http.MethodGet, path, params)
}

// GetBinanceBalanceForEnv 账户余额：TotalEq=各资产保证金余额合计；明细过滤零资产。
func GetBinanceBalanceForEnv(simulated bool) (*BinanceBalance, error) {
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	body, err := binanceSignedGet(ctx, simulated, "/fapi/v2/balance", nil)
	if err != nil {
		return nil, err
	}
	var rows []BinanceBalanceAsset
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("解析币安余额失败: %w", err)
	}
	bal := &BinanceBalance{Details: []BinanceBalanceAsset{}}
	for _, r := range rows {
		if r.Balance == 0 && r.MarginBalance == 0 && r.AvailableBalance == 0 && r.CrossUnPnl == 0 {
			continue
		}
		bal.Details = append(bal.Details, r)
		// marginBalance=钱包+未实现盈亏；部分环境（如测试网）该字段不填充，兜底用钱包余额
		eq := r.MarginBalance.F()
		if eq <= 0 {
			eq = r.Balance.F()
		}
		bal.TotalEq += eq
	}
	return bal, nil
}

// GetBinanceAccountConfigForEnv 账户配置：总权益汇总 + 持仓模式（双向/单向）。
func GetBinanceAccountConfigForEnv(simulated bool) (*BinanceAccountConfig, error) {
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	body, err := binanceSignedGet(ctx, simulated, "/fapi/v2/account", nil)
	if err != nil {
		return nil, err
	}
	var acct struct {
		TotalWalletBalance    string `json:"totalWalletBalance"`
		TotalMarginBalance    string `json:"totalMarginBalance"`
		TotalMaintMargin      string `json:"totalMaintMargin"`
		TotalUnrealizedProfit string `json:"totalUnrealizedProfit"`
		AvailableBalance      string `json:"availableBalance"`
		CanTrade              bool   `json:"canTrade"`
	}
	if err := json.Unmarshal(body, &acct); err != nil {
		return nil, fmt.Errorf("解析币安账户配置失败: %w", err)
	}
	cfg := &BinanceAccountConfig{
		TotalWalletBalance:    acct.TotalWalletBalance,
		TotalMarginBalance:    acct.TotalMarginBalance,
		TotalMaintMargin:      acct.TotalMaintMargin,
		TotalUnrealizedProfit: acct.TotalUnrealizedProfit,
		AvailableBalance:      acct.AvailableBalance,
	}
	dual, err := binanceSignedGet(ctx, simulated, "/fapi/v1/positionSide/dual", nil)
	if err == nil {
		var dm struct {
			DualSidePosition bool `json:"dualSidePosition"`
		}
		if json.Unmarshal(dual, &dm) == nil {
			cfg.DualSidePosition = dm.DualSidePosition
		}
	}
	return cfg, nil
}

// GetBinancePositionListForEnv 当前持仓；symbol 传空查全部，过滤零仓位。
func GetBinancePositionListForEnv(simulated bool, symbol string) ([]BinancePosition, error) {
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	params := url.Values{}
	if s := strings.TrimSpace(symbol); s != "" {
		params.Set("symbol", strings.ToUpper(s))
	}
	body, err := binanceSignedGet(ctx, simulated, "/fapi/v2/positionRisk", params)
	if err != nil {
		return nil, err
	}
	var rows []BinancePosition
	if err := json.Unmarshal(body, &rows); err != nil {
		return nil, fmt.Errorf("解析币安持仓失败: %w", err)
	}
	out := make([]BinancePosition, 0, len(rows))
	for _, p := range rows {
		if p.PositionAmt == 0 {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// GetBinanceOpenOrdersForEnv 当前委托：普通委托（/fapi/v1/openOrders）+ 条件单
// （/fapi/v1/algoOpenOrders，止盈止损/追踪委托走 Algo Order API），合并返回。
// 主网尚未提供 algoOpenOrders 端点（404 HTML），首次 404 后按环境记忆 6 小时内跳过，
// 避免每次轮询都白打一个 404 请求（直连被墙环境下该请求会再浪费一次直连超时）。
func GetBinanceOpenOrdersForEnv(simulated bool) ([]BinanceOrder, error) {
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()
	body, err := binanceSignedGet(ctx, simulated, "/fapi/v1/openOrders", nil)
	if err != nil {
		return nil, err
	}
	var list []BinanceOrder
	if err := binanceOrderJSONToStruct(body, &list); err != nil {
		return nil, err
	}
	// 条件单（algo）：失败不阻断普通委托展示
	const algoSkipSec = int64(6 * 3600)
	idx := specIdx(simulated)
	if ts := binanceAlgoOrdersUnavailableAt[idx].Load(); ts > 0 && time.Now().Unix()-ts < algoSkipSec {
		return list, nil
	}
	if algoBody, algoErr := binanceSignedGet(ctx, simulated, "/fapi/v1/algoOpenOrders", nil); algoErr == nil {
		var algoList []BinanceOrder
		if err := binanceAlgoOrderJSONToStruct(algoBody, &algoList); err == nil {
			list = append(list, algoList...)
		} else {
			logger.SugaredLogger.Warnf("解析币安条件单列表失败: %v", err)
		}
	} else {
		var he *binanceHTTPError
		if errors.As(algoErr, &he) && he.statusCode == http.StatusNotFound {
			binanceAlgoOrdersUnavailableAt[idx].Store(time.Now().Unix())
			logger.SugaredLogger.Infof("币安条件单列表端点不可用（http 404），%v 内跳过: sim=%v", (time.Duration(algoSkipSec) * time.Second), simulated)
		}
	}
	return list, nil
}

// binanceAlgoOrderJSONToStruct Algo 条件单 JSON → BinanceOrder（OrderId=algoId，触发价→StopPrice）。
func binanceAlgoOrderJSONToStruct(body []byte, list *[]BinanceOrder) error {
	var raw []struct {
		AlgoId        binanceJSONInt `json:"algoId"`
		Symbol        string         `json:"symbol"`
		Side          string         `json:"side"`
		PositionSide  string         `json:"positionSide"`
		OrderType     string         `json:"orderType"`
		AlgoStatus    string         `json:"algoStatus"` // NEW / TRIGGERING / ...
		TimeInForce   string         `json:"timeInForce"`
		Price         binanceJSONNum `json:"price"`
		TriggerPrice  binanceJSONNum `json:"triggerPrice"`
		Quantity      binanceJSONNum `json:"quantity"`
		ReduceOnly    bool           `json:"reduceOnly"`
		ClosePosition bool           `json:"closePosition"`
		WorkingType   string         `json:"workingType"`
		CreateTime    int64          `json:"createTime"`
		UpdateTime    int64          `json:"updateTime"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("解析币安条件单失败: %w", err)
	}
	out := make([]BinanceOrder, 0, len(raw))
	for _, r := range raw {
		out = append(out, BinanceOrder{
			Symbol:        r.Symbol,
			OrderId:       binanceJSONStr(r.AlgoId.S()),
			AlgoId:        binanceJSONStr(r.AlgoId.S()),
			ClientOrderId: "",
			Side:          r.Side,
			PositionSide:  r.PositionSide,
			Type:          r.OrderType,
			Status:        r.AlgoStatus,
			TimeInForce:   r.TimeInForce,
			Price:         r.Price.S(),
			StopPrice:     r.TriggerPrice.S(),
			OrigQty:       r.Quantity.S(),
			ReduceOnly:    r.ReduceOnly,
			ClosePosition: r.ClosePosition,
			WorkingType:   r.WorkingType,
			Time:          r.CreateTime,
			UpdateTime:    r.UpdateTime,
		})
	}
	*list = out
	return nil
}

// binanceOrderJSONToStruct 订单 JSON 兼容转换：orderId 数值 → 字符串。
func binanceOrderJSONToStruct(body []byte, list *[]BinanceOrder) error {
	var raw []struct {
		Symbol        string         `json:"symbol"`
		OrderId       binanceJSONInt `json:"orderId"`
		ClientOrderId string         `json:"clientOrderId"`
		Side          string         `json:"side"`
		PositionSide  string         `json:"positionSide"`
		Type          string         `json:"type"`
		Status        string         `json:"status"`
		TimeInForce   string         `json:"timeInForce"`
		Price         binanceJSONNum `json:"price"`
		AvgPrice      binanceJSONNum `json:"avgPrice"`
		StopPrice     binanceJSONNum `json:"stopPrice"`
		OrigQty       binanceJSONNum `json:"origQty"`
		ExecutedQty   binanceJSONNum `json:"executedQty"`
		CumQuote      binanceJSONNum `json:"cumQuote"`
		ReduceOnly    bool           `json:"reduceOnly"`
		ClosePosition bool           `json:"closePosition"`
		WorkingType   string         `json:"workingType"`
		OrigType      string         `json:"origType"`
		Time          int64          `json:"time"`
		UpdateTime    int64          `json:"updateTime"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return fmt.Errorf("解析币安订单失败: %w", err)
	}
	out := make([]BinanceOrder, 0, len(raw))
	for _, r := range raw {
		out = append(out, BinanceOrder{
			Symbol:        r.Symbol,
			OrderId:       binanceJSONStr(r.OrderId.S()),
			ClientOrderId: r.ClientOrderId,
			Side:          r.Side,
			PositionSide:  r.PositionSide,
			Type:          r.Type,
			Status:        r.Status,
			TimeInForce:   r.TimeInForce,
			Price:         r.Price.S(),
			AvgPrice:      r.AvgPrice.S(),
			StopPrice:     r.StopPrice.S(),
			OrigQty:       r.OrigQty.S(),
			ExecutedQty:   r.ExecutedQty.S(),
			CumQuote:      r.CumQuote.S(),
			ReduceOnly:    r.ReduceOnly,
			ClosePosition: r.ClosePosition,
			WorkingType:   r.WorkingType,
			OrigType:      r.OrigType,
			Time:          r.Time,
			UpdateTime:    r.UpdateTime,
		})
	}
	*list = out
	return nil
}

// binanceRecentSymbols 最近交易过的合约（按环境，最多 30 个）：币安 allOrders / userTrades
// 必须按 symbol 查询，平仓后 symbol 会从持仓/挂单集合消失，若不留存则历史委托、成交明细与
// 已实现盈亏统计会立刻查不到。仅在进程内保留，重启后随首次持仓/挂单重新积累。
type binanceRecentSymbolCache struct {
	mu   sync.Mutex
	list []string
}

var binanceRecentSymbolCaches = [2]*binanceRecentSymbolCache{{}, {}} // [0]=主网实盘, [1]=testnet 模拟盘

func rememberBinanceRecentSymbol(simulated bool, symbol string) {
	sym := strings.ToUpper(strings.TrimSpace(symbol))
	if sym == "" {
		return
	}
	c := binanceRecentSymbolCaches[specIdx(simulated)]
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, s := range c.list {
		if s == sym {
			c.list = append(c.list[:i], c.list[i+1:]...)
			break
		}
	}
	c.list = append([]string{sym}, c.list...)
	if len(c.list) > 30 {
		c.list = c.list[:30]
	}
}

func binanceRecentSymbolList(simulated bool) []string {
	c := binanceRecentSymbolCaches[specIdx(simulated)]
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, len(c.list))
	copy(out, c.list)
	return out
}

// getBinanceActiveSymbolsForEnv 活跃合约集合：最近下过单的合约优先，其次持仓 + 挂单
// （历史订单/成交按 symbol 查询用；最近交易合约优先可避免被截断时丢掉刚平仓的品种）。
func getBinanceActiveSymbolsForEnv(simulated bool) []string {
	seen := map[string]struct{}{}
	out := make([]string, 0, 32)
	add := func(sym string) {
		s := strings.ToUpper(strings.TrimSpace(sym))
		if s == "" {
			return
		}
		if _, ok := seen[s]; ok {
			return
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	for _, s := range binanceRecentSymbolList(simulated) {
		add(s)
	}
	if positions, err := GetBinancePositionListForEnv(simulated, ""); err == nil {
		for _, p := range positions {
			add(p.Symbol)
		}
	}
	if orders, err := GetBinanceOpenOrdersForEnv(simulated); err == nil {
		for _, o := range orders {
			add(o.Symbol)
		}
	}
	if len(out) > 30 {
		out = out[:30]
	}
	return out
}

// GetBinanceHistoryOrdersForEnv 历史委托（allOrders 只支持按 symbol 查询；
// symbol 为空时遍历活跃合约合并，按时间倒序截取 limit 条）。
func GetBinanceHistoryOrdersForEnv(simulated bool, symbol string, limit int) ([]BinanceOrder, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()

	symbols := []string{}
	if s := strings.ToUpper(strings.TrimSpace(symbol)); s != "" {
		symbols = []string{s}
	} else {
		symbols = getBinanceActiveSymbolsForEnv(simulated)
		if len(symbols) == 0 {
			return []BinanceOrder{}, nil
		}
	}

	perSymbol := limit
	if len(symbols) > 1 {
		perSymbol = 30
	}
	var all []BinanceOrder
	for _, sym := range symbols {
		params := url.Values{"symbol": {sym}, "limit": {strconv.Itoa(perSymbol)}}
		body, err := binanceSignedGet(ctx, simulated, "/fapi/v1/allOrders", params)
		if err != nil {
			if len(symbols) == 1 {
				return nil, err
			}
			logger.SugaredLogger.Warnf("获取币安历史委托失败(跳过): symbol=%s err=%v", sym, err)
			continue
		}
		var list []BinanceOrder
		if err := binanceOrderJSONToStruct(body, &list); err != nil {
			return nil, err
		}
		all = append(all, list...)
		if len(all) >= limit {
			break
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].UpdateTime > all[j].UpdateTime })
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// GetBinanceUserTradesForEnv 近期成交明细（userTrades 只支持按 symbol 查询；
// symbol 为空时遍历活跃合约合并，按时间倒序截取 limit 条）。
func GetBinanceUserTradesForEnv(simulated bool, symbol string, limit int) ([]BinanceTradeFill, error) {
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}
	ctx, cancel := context.WithTimeout(context.Background(), binanceProxyTimeout)
	defer cancel()

	symbols := []string{}
	if s := strings.ToUpper(strings.TrimSpace(symbol)); s != "" {
		symbols = []string{s}
	} else {
		symbols = getBinanceActiveSymbolsForEnv(simulated)
		if len(symbols) == 0 {
			return []BinanceTradeFill{}, nil
		}
		if len(symbols) > 15 {
			symbols = symbols[:15] // userTrades 单 symbol weight=20，控制消耗
		}
	}

	perSymbol := limit
	if len(symbols) > 1 {
		perSymbol = 40
	}
	var all []BinanceTradeFill
	for _, sym := range symbols {
		params := url.Values{"symbol": {sym}, "limit": {strconv.Itoa(perSymbol)}}
		body, err := binanceSignedGet(ctx, simulated, "/fapi/v1/userTrades", params)
		if err != nil {
			if len(symbols) == 1 {
				return nil, err
			}
			logger.SugaredLogger.Warnf("获取币安成交明细失败(跳过): symbol=%s err=%v", sym, err)
			continue
		}
		var list []BinanceTradeFill
		if err := json.Unmarshal(body, &list); err != nil {
			return nil, fmt.Errorf("解析币安成交明细失败: %w", err)
		}
		all = append(all, list...)
		if len(all) >= limit {
			break
		}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Time > all[j].Time })
	if len(all) > limit {
		all = all[:limit]
	}
	return all, nil
}

// ===== 下单 / 撤单 / 平仓 / 杠杆 =====

// formatBinanceQty 按合约数量精度格式化数量。
func formatBinanceQty(spec *BinanceSymbolSpec, qty float64) string {
	precision := 8
	if spec != nil && spec.QuantityPrecision > 0 && spec.QuantityPrecision < 8 {
		precision = spec.QuantityPrecision
	}
	return strconv.FormatFloat(qty, 'f', precision, 64)
}

// binanceStepDecimals 按步长（tickSize/stepSize）数值推导小数位（exchangeInfo 的
// 精度字段与实际 tick 可能不一致，如 DOGEUSDT pricePrecision=6 而 tickSize=1e-5）。
func binanceStepDecimals(step float64) int {
	if step <= 0 {
		return 8
	}
	d := 0
	v := step
	for d < 8 {
		if v >= 0.9999999 {
			break
		}
		v *= 10
		d++
	}
	return d
}

// formatBinancePrice 按 tickSize 格式化价格：向下对齐到 tick 整数倍（避免 -4014
// Price not increased by tick size），tick 不可用时回退 pricePrecision。
func formatBinancePrice(spec *BinanceSymbolSpec, price float64) string {
	if spec != nil && spec.TickSize > 0 {
		ticks := math.Floor(price/spec.TickSize + 1e-9)
		aligned := ticks * spec.TickSize
		if aligned <= 0 && price > 0 {
			aligned = spec.TickSize
		}
		return strconv.FormatFloat(aligned, 'f', binanceStepDecimals(spec.TickSize), 64)
	}
	precision := 8
	if spec != nil && spec.PricePrecision > 0 && spec.PricePrecision < 8 {
		precision = spec.PricePrecision
	}
	return strconv.FormatFloat(price, 'f', precision, 64)
}

// validateBinanceQty 规格校验：最小下单量与步进（浮点容差与 OKX 一致）。
func validateBinanceQty(spec *BinanceSymbolSpec, qty float64) error {
	if qty <= 0 {
		return fmt.Errorf("下单数量无效: %s", strconv.FormatFloat(qty, 'f', -1, 64))
	}
	if spec == nil {
		return nil
	}
	if spec.MinQty > 0 && qty < spec.MinQty {
		return fmt.Errorf("下单数量 %s 低于最小下单量 %s（symbol=%s）", strconv.FormatFloat(qty, 'f', -1, 64),
			strconv.FormatFloat(spec.MinQty, 'f', -1, 64), spec.Symbol)
	}
	if spec.StepSize > 0 {
		steps := qty / spec.StepSize
		nearest := math.Round(steps)
		if absF(steps-nearest) > 1e-6 {
			return fmt.Errorf("下单数量 %s 不符合步进 %s（symbol=%s）", strconv.FormatFloat(qty, 'f', -1, 64),
				strconv.FormatFloat(spec.StepSize, 'f', -1, 64), spec.Symbol)
		}
	}
	return nil
}

// placeBinanceConditionalOrder 追加条件单（止盈/止损）：触发后市价全平。
// 条件单迁移是分环境推进的：testnet 已迁移到 Algo Order API（POST /fapi/v1/algoOrder，
// 参数 algoType=CONDITIONAL + triggerPrice，旧接口报 -4120），主网目前旧接口
// /fapi/v1/order 仍可用且 algoOrder 端点不存在（404）。此处先走旧端点，
// 报 -4120 时自动切换到 Algo Order API，两个环境均兼容；响应优先取 algoId，否则 orderId。
func placeBinanceConditionalOrder(simulated bool, cred *binanceTradeCredentials, symbol, side, positionSide, orderType, stopPrice, workingType string) (string, error) {
	base := url.Values{
		"symbol":        {symbol},
		"side":          {side},
		"type":          {orderType},
		"closePosition": {"true"},
	}
	if positionSide != "" {
		base.Set("positionSide", positionSide)
	}
	if workingType != "" {
		base.Set("workingType", workingType)
	}

	// 旧端点：触发价字段为 stopPrice
	legacyParams := cloneBinanceURLValues(base)
	legacyParams.Set("stopPrice", stopPrice)
	body, err := binanceSignedDo(simulated, cred, http.MethodPost, "/fapi/v1/order", legacyParams)
	var be *binanceTradeBizError
	if err != nil && errors.As(err, &be) && be.code == -4120 {
		// 新 Algo Order API：触发价字段为 triggerPrice，需 algoType=CONDITIONAL
		algoParams := cloneBinanceURLValues(base)
		algoParams.Set("algoType", "CONDITIONAL")
		algoParams.Set("triggerPrice", stopPrice)
		body, err = binanceSignedDo(simulated, cred, http.MethodPost, "/fapi/v1/algoOrder", algoParams)
	}
	if err != nil {
		return "", err
	}
	var res struct {
		OrderId binanceJSONInt `json:"orderId"`
		AlgoId  binanceJSONInt `json:"algoId"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return "", fmt.Errorf("解析币安条件单响应失败: %w", err)
	}
	if res.AlgoId != 0 {
		return res.AlgoId.S(), nil
	}
	return res.OrderId.S(), nil
}

// cloneBinanceURLValues 复制 url.Values（条件单端点切换时参数复用）。
func cloneBinanceURLValues(src url.Values) url.Values {
	dst := url.Values{}
	for k, vs := range src {
		for _, v := range vs {
			dst.Add(k, v)
		}
	}
	return dst
}

// PlaceBinanceSignalOrder 信号自动交易下单：不经过「币安交易」总开关，只校验对应环境的信号开关。
// simulated=true 走测试网，false 走主网真实资金。
func PlaceBinanceSignalOrder(simulated bool, req *BinanceOrderRequest) (*BinancePlaceOrderResult, error) {
	if db.Dao == nil {
		return nil, errors.New("数据库不可用")
	}
	cfg := stockdata.GetSettingConfig()
	if cfg == nil || cfg.Settings == nil {
		return nil, errors.New("配置不可用")
	}
	if simulated && !cfg.BinanceSignalTradeEnable {
		return nil, errors.New("币安信号自动交易·模拟盘开关未开启")
	}
	if !simulated && !cfg.BinanceSignalTradeLive {
		return nil, errors.New("币安信号自动交易·实盘开关未开启")
	}
	cred := binanceTradeGetCredentialsForEnv(simulated)
	if cred == nil {
		return nil, binanceTradeCredMissingErrorForEnv(simulated)
	}
	return placeBinanceOrderWithEnv(simulated, cred, req)
}

// closeBinanceSignalPosition 信号/止盈止损市价平仓：不经过「币安交易」总开关，只校验该环境密钥。
func closeBinanceSignalPosition(simulated bool, symbol, positionSide, positionAmt string) (*BinancePlaceOrderResult, error) {
	cred := binanceTradeGetCredentialsForEnv(simulated)
	if cred == nil {
		return nil, binanceTradeCredMissingErrorForEnv(simulated)
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	amtStr := strings.TrimSpace(positionAmt)
	if symbol == "" || amtStr == "" {
		return nil, errors.New("平仓参数不完整")
	}
	amt, err := strconv.ParseFloat(amtStr, 64)
	if err != nil || amt == 0 {
		return nil, errors.New("持仓数量无效: " + amtStr)
	}
	side := "sell"
	if amt < 0 {
		side = "buy"
	}
	posSide := strings.ToUpper(strings.TrimSpace(positionSide))
	if posSide == "LONG" {
		side = "sell"
	} else if posSide == "SHORT" {
		side = "buy"
	}
	dual := binanceDualSidePositionCached(simulated)
	req := &BinanceOrderRequest{
		Symbol:   symbol,
		Side:     side,
		Type:     "market",
		Quantity: strconv.FormatFloat(absF(amt), 'f', -1, 64),
	}
	if dual && (posSide == "LONG" || posSide == "SHORT") {
		req.PositionSide = posSide
	} else {
		ro := true
		req.ReduceOnly = &ro
	}
	return placeBinanceOrderWithEnv(simulated, cred, req)
}

// SubmitBinanceOrderEnv 显式指定环境下单：simulated=true 走 testnet 模拟盘，false 走主网实盘（真实资金）。
// 「币安交易」总开关照常拦截。限价/市价 + 可选附带止盈止损（主单成交后追加条件单，失败不影响主单）。
func SubmitBinanceOrderEnv(simulated bool, req *BinanceOrderRequest) (*BinancePlaceOrderResult, error) {
	if !binanceTradeEnabled() {
		return nil, errors.New("币安交易开关未开启：请在设置页币安区块开启「币安交易」后再执行下单操作")
	}
	cred := binanceTradeGetCredentialsForEnv(simulated)
	if cred == nil {
		return nil, binanceTradeCredMissingErrorForEnv(simulated)
	}
	return placeBinanceOrderWithEnv(simulated, cred, req)
}

// placeBinanceOrderWithEnv 下单核心：规格校验、持仓模式补齐、限价/市价参数组装与附带止盈止损。
func placeBinanceOrderWithEnv(simulated bool, cred *binanceTradeCredentials, req *BinanceOrderRequest) (*BinancePlaceOrderResult, error) {
	if req == nil || strings.TrimSpace(req.Symbol) == "" || strings.TrimSpace(req.Quantity) == "" {
		return nil, errors.New("下单参数不完整：symbol/quantity 必填")
	}
	symbol := strings.ToUpper(strings.TrimSpace(req.Symbol))
	side := strings.ToLower(strings.TrimSpace(req.Side))
	if side != "buy" && side != "sell" {
		return nil, fmt.Errorf("无效的 side: %s（仅支持 buy/sell）", req.Side)
	}
	ordType := strings.ToLower(strings.TrimSpace(req.Type))
	if ordType == "" {
		ordType = "limit"
	}
	if ordType != "limit" && ordType != "market" {
		return nil, fmt.Errorf("无效的订单类型: %s（仅支持 limit/market）", req.Type)
	}

	spec := binanceLookupSymbolSpec(simulated, symbol)
	qty, err := strconv.ParseFloat(strings.TrimSpace(req.Quantity), 64)
	if err != nil {
		return nil, fmt.Errorf("下单数量无效: %s", req.Quantity)
	}
	if err := validateBinanceQty(spec, qty); err != nil {
		return nil, err
	}

	var price float64
	if ordType == "limit" {
		if strings.TrimSpace(req.Price) == "" {
			return nil, errors.New("限价单必须提供价格 price（或改用 type=market）")
		}
		price, err = strconv.ParseFloat(strings.TrimSpace(req.Price), 64)
		if err != nil || price <= 0 {
			return nil, fmt.Errorf("限价单价格无效: %s", req.Price)
		}
	}

	// 持仓模式：双向持仓账户必须显式 positionSide（LONG/SHORT）；单向持仓默认 BOTH（省略）。
	dual := binanceDualSidePositionCached(simulated)
	positionSide := strings.ToUpper(strings.TrimSpace(req.PositionSide))
	if dual {
		switch positionSide {
		case "LONG", "SHORT":
			// 显式指定优先
		default:
			if side == "buy" {
				positionSide = "LONG"
			} else {
				positionSide = "SHORT"
			}
		}
	} else {
		positionSide = "" // 单向持仓模式不传 positionSide（默认 BOTH）
	}

	// 只减仓仅单向持仓模式支持；双向持仓平仓走反向 positionSide 语义
	reduceOnly := false
	if req.ReduceOnly != nil && *req.ReduceOnly && !dual {
		reduceOnly = true
	}

	workingType := strings.ToUpper(strings.TrimSpace(req.WorkingType))
	if workingType != "MARK_PRICE" {
		workingType = "CONTRACT_PRICE"
	}

	params := url.Values{
		"symbol":           {symbol},
		"side":             {strings.ToUpper(side)},
		"type":             {strings.ToUpper(ordType)},
		"quantity":         {formatBinanceQty(spec, qty)},
		"newOrderRespType": {"RESULT"},
		"workingType":      {workingType},
	}
	if ordType == "limit" {
		params.Set("timeInForce", "GTC")
		params.Set("price", formatBinancePrice(spec, price))
	}
	if positionSide != "" {
		params.Set("positionSide", positionSide)
	}
	if reduceOnly {
		params.Set("reduceOnly", "true")
	}

	body, err := binanceSignedDo(simulated, cred, http.MethodPost, "/fapi/v1/order", params)
	if err != nil {
		return nil, translateBinanceOrderError(err, symbol)
	}
	var res struct {
		OrderId     binanceJSONInt `json:"orderId"`
		Status      string         `json:"status"`
		AvgPrice    binanceJSONNum `json:"avgPrice"`
		ExecutedQty binanceJSONNum `json:"executedQty"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("解析币安下单响应失败: %w", err)
	}
	// 下单成功即记住该合约，平仓后仍能在历史委托/成交/盈亏统计中查到
	rememberBinanceRecentSymbol(simulated, symbol)

	out := &BinancePlaceOrderResult{OrderId: res.OrderId.S(), SCode: "0"}

	// 附带止盈止损：closePosition=true 的条件单，触发后市价全平该合约仓位
	closeSide := "SELL"
	if side == "sell" {
		closeSide = "BUY"
	}
	if px := strings.TrimSpace(req.TpTriggerPx); px != "" {
		tpPrice, perr := strconv.ParseFloat(px, 64)
		if perr != nil || tpPrice <= 0 {
			out.Warning = fmt.Sprintf("止盈触发价无效: %s（未追加止盈单）", px)
		} else if oid, terr := placeBinanceConditionalOrder(simulated, cred, symbol, closeSide, positionSide,
			"TAKE_PROFIT_MARKET", formatBinancePrice(spec, tpPrice), workingType); terr != nil {
			out.Warning = fmt.Sprintf("追加止盈条件单失败: %v", terr)
		} else {
			out.TpOrderId = oid
		}
	}
	if px := strings.TrimSpace(req.SlTriggerPx); px != "" {
		slPrice, perr := strconv.ParseFloat(px, 64)
		if perr != nil || slPrice <= 0 {
			w := fmt.Sprintf("止损触发价无效: %s（未追加止损单）", px)
			if out.Warning != "" {
				out.Warning += "；" + w
			} else {
				out.Warning = w
			}
		} else if oid, terr := placeBinanceConditionalOrder(simulated, cred, symbol, closeSide, positionSide,
			"STOP_MARKET", formatBinancePrice(spec, slPrice), workingType); terr != nil {
			w := fmt.Sprintf("追加止损条件单失败: %v", terr)
			if out.Warning != "" {
				out.Warning += "；" + w
			} else {
				out.Warning = w
			}
		} else {
			out.SlOrderId = oid
		}
	}
	return out, nil
}

// translateBinanceOrderError 下单失败的常见原因提示。
func translateBinanceOrderError(err error, symbol string) error {
	msg := err.Error()
	var be *binanceTradeBizError
	if errors.As(err, &be) {
		switch be.code {
		case -2015, -2014:
			return fmt.Errorf("下单被拒绝（%d %s）：API Key 无效或未开通合约交易权限，请检查币安 API 凭证与「币安交易」开关", be.code, be.msg)
		case -2019:
			return fmt.Errorf("下单被拒绝（%d %s）：保证金不足，请检查可用余额或降低杠杆", be.code, be.msg)
		case -2022:
			return fmt.Errorf("下单被拒绝（%d %s）：ReduceOnly 只减仓校验失败（当前无对应方向持仓或已平仓）", be.code, be.msg)
		case -4013:
			return fmt.Errorf("下单被拒绝（%d %s）：价格低于该合约最小限价", be.code, be.msg)
		case -4014:
			return fmt.Errorf("下单被拒绝（%d %s）：价格未按价格步进（tickSize）对齐", be.code, be.msg)
		case -4015:
			return fmt.Errorf("下单被拒绝（%d %s）：数量未按数量步进（stepSize）对齐", be.code, be.msg)
		case -4164:
			return fmt.Errorf("下单被拒绝（%d %s）：订单名义价值低于最小要求（MIN_NOTIONAL），请增加数量", be.code, be.msg)
		case -4111:
			return fmt.Errorf("下单被拒绝（%d %s）：价格偏离过大", be.code, be.msg)
		}
	}
	if strings.Contains(msg, "-1021") || strings.Contains(strings.ToLower(msg), "timestamp") {
		return fmt.Errorf("下单被拒绝（时间戳偏差）：本机时间与币安服务器时间相差过大，请校准系统时间后重试（%s）", msg)
	}
	return fmt.Errorf("下单失败（%s）: %s", symbol, msg)
}

// CancelBinanceOrderEnv 撤销委托：simulated=true 模拟盘，false 实盘。
func CancelBinanceOrderEnv(simulated bool, symbol, orderId string) (*BinancePlaceOrderResult, error) {
	if !binanceTradeEnabled() {
		return nil, errors.New("币安交易开关未开启：请在设置页币安区块开启「币安交易」后再执行撤单操作")
	}
	cred := binanceTradeGetCredentialsForEnv(simulated)
	if cred == nil {
		return nil, binanceTradeCredMissingErrorForEnv(simulated)
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	orderId = strings.TrimSpace(orderId)
	if symbol == "" || orderId == "" {
		return nil, errors.New("撤单参数不完整：symbol 与 orderId 必填")
	}
	body, err := binanceSignedDo(simulated, cred, http.MethodDelete, "/fapi/v1/order", url.Values{
		"symbol":  {symbol},
		"orderId": {orderId},
	})
	if err != nil {
		// 条件单（止盈止损）走 Algo Order API，orderId 实为 algoId；
		// 普通撤单报「未知订单」时自动尝试条件单撤单
		var be *binanceTradeBizError
		if errors.As(err, &be) && (be.code == -2011 || be.code == -2013) {
			if algoRes, algoErr := binanceSignedDo(simulated, cred, http.MethodDelete, "/fapi/v1/algoOrder", url.Values{
				"symbol": {symbol},
				"algoId": {orderId},
			}); algoErr == nil {
				var algo struct {
					AlgoId binanceJSONInt `json:"algoId"`
				}
				if json.Unmarshal(algoRes, &algo) == nil {
					return &BinancePlaceOrderResult{OrderId: algo.AlgoId.S(), SCode: "0"}, nil
				}
			}
		}
		return nil, err
	}
	if err != nil {
		return nil, err
	}
	var res struct {
		OrderId binanceJSONInt `json:"orderId"`
		Status  string         `json:"status"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("解析币安撤单响应失败: %w", err)
	}
	return &BinancePlaceOrderResult{OrderId: res.OrderId.S(), SCode: "0"}, nil
}

// CloseBinancePositionMarketEnv 市价平仓：单向持仓（BOTH）按持仓量正负判方向并用 reduceOnly；
// 双向持仓（LONG/SHORT）用反向方向平对应仓位。positionAmt 传持仓量原值（含正负号亦可）。
func CloseBinancePositionMarketEnv(simulated bool, symbol, positionSide, positionAmt string) (*BinancePlaceOrderResult, error) {
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	amtStr := strings.TrimSpace(positionAmt)
	if symbol == "" || amtStr == "" {
		return nil, errors.New("平仓参数不完整")
	}
	amt, err := strconv.ParseFloat(amtStr, 64)
	if err != nil || amt == 0 {
		return nil, errors.New("持仓数量无效: " + amtStr)
	}
	amtAbs := absF(amt)

	// 方向：持仓为多（正）→ 卖出平仓；持仓为空（负）→ 买入平回
	side := "sell"
	if amt < 0 {
		side = "buy"
	}
	posSide := strings.ToUpper(strings.TrimSpace(positionSide))
	if posSide == "LONG" {
		side = "sell"
	} else if posSide == "SHORT" {
		side = "buy"
	}

	dual := binanceDualSidePositionCached(simulated)
	req := &BinanceOrderRequest{
		Symbol:   symbol,
		Side:     side,
		Type:     "market",
		Quantity: strconv.FormatFloat(amtAbs, 'f', -1, 64),
	}
	if dual && (posSide == "LONG" || posSide == "SHORT") {
		req.PositionSide = posSide
	} else {
		ro := true
		req.ReduceOnly = &ro
	}
	return SubmitBinanceOrderEnv(simulated, req)
}

// SetBinanceLeverageEnv 按环境设置合约杠杆（1~125，随合约上限校验）；重复设置同一杠杆幂等无害。
func SetBinanceLeverageEnv(simulated bool, symbol, lever string) (*BinanceLeverageResult, error) {
	cred := binanceTradeGetCredentialsForEnv(simulated)
	if cred == nil {
		return nil, binanceTradeCredMissingErrorForEnv(simulated)
	}
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	lever = strings.TrimSpace(lever)
	if symbol == "" {
		return nil, errors.New("杠杆设置参数不完整：symbol 必填")
	}
	n, err := strconv.Atoi(lever)
	if err != nil || n < 1 || n > 125 {
		return nil, fmt.Errorf("无效杠杆值: %s（支持 1~125）", lever)
	}
	if spec := binanceLookupSymbolSpec(simulated, symbol); spec != nil && spec.MaxLeverage > 0 && n > spec.MaxLeverage {
		return nil, fmt.Errorf("杠杆 %d 超出 %s 合约上限 %d", n, symbol, spec.MaxLeverage)
	}
	body, err := binanceSignedDo(simulated, cred, http.MethodPost, "/fapi/v1/leverage", url.Values{
		"symbol":   {symbol},
		"leverage": {strconv.Itoa(n)},
	})
	if err != nil {
		return nil, err
	}
	var res BinanceLeverageResult
	if err := json.Unmarshal(body, &res); err != nil {
		return nil, fmt.Errorf("解析币安杠杆设置响应失败: %w", err)
	}
	return &res, nil
}

// ===== 展示辅助 =====

// binanceStateText 订单状态中文。
func binanceStateText(status string) string {
	switch status {
	case "NEW":
		return "待成交"
	case "PARTIALLY_FILLED":
		return "部分成交"
	case "FILLED":
		return "已成交"
	case "CANCELED":
		return "已撤销"
	case "REJECTED":
		return "已拒绝"
	case "EXPIRED":
		return "已过期"
	}
	return status
}

// binanceOrdTypeText 订单类型中文。
func binanceOrdTypeText(t string) string {
	switch strings.ToUpper(t) {
	case "LIMIT":
		return "限价"
	case "MARKET":
		return "市价"
	case "STOP":
		return "止损限价"
	case "STOP_MARKET":
		return "市价止损"
	case "TAKE_PROFIT":
		return "止盈限价"
	case "TAKE_PROFIT_MARKET":
		return "市价止盈"
	case "TRAILING_STOP_MARKET":
		return "追踪委托"
	}
	return t
}

// binancePosSideText 持仓方向中文（大小写兼容 OKX 同名函数）。
func binancePosSideText(side string) string {
	switch strings.ToUpper(strings.TrimSpace(side)) {
	case "LONG":
		return "多"
	case "SHORT":
		return "空"
	case "BOTH":
		return "净持仓"
	}
	return side
}

// binanceSideText 买卖方向中文。
func binanceSideText(side string) string {
	switch strings.ToUpper(strings.TrimSpace(side)) {
	case "BUY":
		return "买入"
	case "SELL":
		return "卖出"
	}
	return side
}

// binanceMarginTypeText 保证金模式中文。
func binanceMarginTypeText(marginType string) string {
	switch strings.ToLower(marginType) {
	case "cross":
		return "全仓"
	case "isolated":
		return "逐仓"
	}
	return marginType
}

// ===== 通用数值辅助 =====

func absF(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// binanceMsToTime 毫秒时间戳转展示时间（UTC+8）。
func binanceMsToTime(ms int64) string {
	if ms <= 0 {
		return "-"
	}
	if ms < 1e12 {
		ms *= 1000
	}
	return time.UnixMilli(ms).In(stockdata.BinanceCST).Format("01-02 15:04:05")
}
