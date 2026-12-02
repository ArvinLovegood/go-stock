package data

import (
	"encoding/json"
	"strconv"
	"strings"
)

// 币安 / Bitget 合约域经由 Wails 绑定暴露给前端的数据类型。
// Wails 按类型所在包生成前端 TS 命名空间（见 frontend/wailsjs/go/models.ts 的 namespace data），
// 这些类型必须留在 data 包；合约抓取逻辑已拆至 backend/data/futures，通过 data.BinanceTicker24h 等引用。
// BinanceTicker24h /fapi/v1/ticker/24hr 单个合约的 24 小时统计。
type BinanceTicker24h struct {
	Symbol             string `json:"symbol"`
	LastPrice          string `json:"lastPrice"`
	PriceChange        string `json:"priceChange"`
	PriceChangePercent string `json:"priceChangePercent"`
	OpenPrice          string `json:"openPrice"`
	HighPrice          string `json:"highPrice"`
	LowPrice           string `json:"lowPrice"`
	Volume             string `json:"volume"`
	QuoteVolume        string `json:"quoteVolume"`
	WeightedAvgPrice   string `json:"weightedAvgPrice"`
	OpenTime           int64  `json:"openTime"`
	CloseTime          int64  `json:"closeTime"`
	Count              int64  `json:"count"`
}

// BinancePremiumIndex /fapi/v1/premiumIndex 标记价、指数价与当期资金费率。
type BinancePremiumIndex struct {
	Symbol          string `json:"symbol"`
	MarkPrice       string `json:"markPrice"`
	IndexPrice      string `json:"indexPrice"`
	LastFundingRate string `json:"lastFundingRate"`
	NextFundingTime int64  `json:"nextFundingTime"`
	Time            int64  `json:"time"`
}

// BinanceSymbolInfo 单个 USDT-M 永续合约的基础信息。
type BinanceSymbolInfo struct {
	Symbol         string `json:"symbol"`      // 币安合约标识，如 BTCUSDT
	BaseAsset      string `json:"baseAsset"`   // 基础币种，如 BTC / AAPL
	DisplayName    string `json:"displayName"` // 展示名，如「比特币/USDT 永续」
	PricePrecision int    `json:"pricePrecision"`
	OnboardDate    int64  `json:"onboardDate"` // 上线时间（毫秒）
	IsTradFi       bool   `json:"isTradFi"`    // 是否 TradFi 永续（contractType=TRADIFI_PERPETUAL，含美股/ETF/大宗商品等）
}

// BinanceFundingRate 单期资金费率。
type BinanceFundingRate struct {
	Symbol      string `json:"symbol"`
	FundingTime int64  `json:"fundingTime"` // 毫秒
	FundingRate string `json:"fundingRate"` // 小数形式字符串，如 "0.00010000"
}

// BinanceOpenInterestHist 未平仓量历史点。
type BinanceOpenInterestHist struct {
	Symbol               string `json:"symbol"`
	SumOpenInterest      string `json:"sumOpenInterest"`      // 币数
	SumOpenInterestValue string `json:"sumOpenInterestValue"` // 名义价值（USDT）
	Timestamp            int64  `json:"timestamp"`
}

// BinanceLongShortRatio 多空比历史点。
// 不同端点返回的字段不同：globalLongShortAccountRatio 返回 longAccount/shortAccount，
// takerlongshortRatio 返回 buyVol/sellVol，未涉及的字段留空。
type BinanceLongShortRatio struct {
	Symbol         string `json:"symbol"`
	LongShortRatio string `json:"longShortRatio"` // 多空比
	LongAccount    string `json:"longAccount"`    // 多头账户占比
	ShortAccount   string `json:"shortAccount"`   // 空头账户占比
	BuySellRatio   string `json:"buySellRatio"`   // 主动买卖比
	BuyVol         string `json:"buyVol"`
	SellVol        string `json:"sellVol"`
	Timestamp      int64  `json:"timestamp"`
}

// BinanceDerivativesPoint 通用时序点（用于 OI 与多空比曲线）。
type BinanceDerivativesPoint struct {
	Timestamp int64   `json:"timestamp"`
	Value     float64 `json:"value"`
}

// BinanceDerivativesBundle 单个合约的衍生指标汇总（实时 + 历史序列）。
type BinanceDerivativesBundle struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`

	// 实时
	MarkPrice          float64 `json:"markPrice"`          // 标记价
	IndexPrice         float64 `json:"indexPrice"`         // 指数价
	LastPrice          float64 `json:"lastPrice"`          // 最新成交价
	Basis              float64 `json:"basis"`              // 基差 (mark-index)/index*100，单位 %
	LastFundingRate    float64 `json:"lastFundingRate"`    // 当期资金费率（小数）
	NextFundingTime    int64   `json:"nextFundingTime"`    // 下次结算时间（毫秒）
	AnnualizedRate     float64 `json:"annualizedRate"`     // 当期费率年化（%，按 8h 一期 *3*365）
	OpenInterest       float64 `json:"openInterest"`       // 未平仓量（币数）
	OpenInterestValue  float64 `json:"openInterestValue"`  // 未平仓名义价值（USDT）
	LongShortRatio     float64 `json:"longShortRatio"`     // 全局多空账户比
	LongAccount        float64 `json:"longAccount"`        // 多头账户占比
	ShortAccount       float64 `json:"shortAccount"`       // 空头账户占比
	TakerBuySellRatio  float64 `json:"takerBuySellRatio"`  // 主动买卖量比
	OpenInterestChange float64 `json:"openInterestChange"` // 区间 OI 变化率（%）

	// 历史序列
	FundingRateHistory  []BinanceFundingRate      `json:"fundingRateHistory"`
	OpenInterestHistory []BinanceDerivativesPoint `json:"openInterestHistory"`
	LongShortHistory    []BinanceDerivativesPoint `json:"longShortHistory"`
}

// BitgetSymbolInfo 单个 Bitget 美股永续合约基础信息。
type BitgetSymbolInfo struct {
	Symbol       string `json:"symbol"`       // Bitget 合约标识，如 AAPLUSDT
	BaseCoin     string `json:"baseCoin"`     // 基础标的（股票代码），如 AAPL
	DisplayName  string `json:"displayName"`  // 展示名，如「苹果/USDT 美股永续」
	PricePlace   string `json:"pricePlace"`   // 价格小数位（接口原样字符串）
	VolumePlace  string `json:"volumePlace"`  // 数量小数位
	FundInterval string `json:"fundInterval"` // 资金费率结算间隔（小时）
	MaxLever     string `json:"maxLever"`     // 最大杠杆
}

// BitgetTicker /ticker 与 /tickers 的 24h 行情。
// 注意：接口不返回 priceChangePercent，只返回 ratio 形式的 change24h（小数），
// 涨跌幅 = change24h * 100；涨跌额 = lastPr - open24h。
type BitgetTicker struct {
	Symbol        string `json:"symbol"`
	LastPr        string `json:"lastPr"`
	BidPr         string `json:"bidPr"`
	BidSz         string `json:"bidSz"`
	AskPr         string `json:"askPr"`
	AskSz         string `json:"askSz"`
	High24h       string `json:"high24h"`
	Low24h        string `json:"low24h"`
	Open24h       string `json:"open24h"`
	Change24h     string `json:"change24h"` // 24h 涨跌，比率形式（小数）
	BaseVolume    string `json:"baseVolume"`
	QuoteVolume   string `json:"quoteVolume"`
	FundingRate   string `json:"fundingRate"`
	MarkPrice     string `json:"markPrice"`
	IndexPrice    string `json:"indexPrice"`
	HoldingAmount string `json:"holdingAmount"` // 当前持仓量（OI）
	Ts            string `json:"ts"`
}

// BitgetFundingRate 单期资金费率。
// 注意：/history-fund-rate 的 fundingTime 是字符串（如 "1790812800000"），
// 而其它端点多为数字，故自定义反序列化以同时兼容两种形态。
type BitgetFundingRate struct {
	Symbol      string `json:"symbol"`
	FundingRate string `json:"fundingRate"` // 小数形式字符串
	FundingTime int64  `json:"fundingTime"` // 毫秒
}

// UnmarshalJSON 兼容 fundingTime 的字符串与数字两种返回形态。
func (f *BitgetFundingRate) UnmarshalJSON(b []byte) error {
	raw := struct {
		Symbol      string          `json:"symbol"`
		FundingRate string          `json:"fundingRate"`
		FundingTime json.RawMessage `json:"fundingTime"`
	}{}
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	f.Symbol = raw.Symbol
	f.FundingRate = raw.FundingRate
	f.FundingTime = bitgetRawInt(raw.FundingTime)
	return nil
}

// BitgetDerivativesBundle 单个合约的衍生指标汇总。
// 与币安不同：Bitget 美股永续**无多空持仓比**、**无 OI 历史端点**，故只有当前值，无历史序列。
type BitgetDerivativesBundle struct {
	Symbol string `json:"symbol"`
	Name   string `json:"name"`

	LastPrice       float64 `json:"lastPrice"`       // 最新成交价
	MarkPrice       float64 `json:"markPrice"`       // 标记价
	IndexPrice      float64 `json:"indexPrice"`      // 指数价
	Basis           float64 `json:"basis"`           // 基差 (mark-index)/index*100，单位 %
	FundingRate     float64 `json:"fundingRate"`     // 当期资金费率（小数）
	RatePeriod      int     `json:"ratePeriod"`      // 结算周期（小时）
	NextFundingTime int64   `json:"nextFundingTime"` // 下次结算时间（毫秒）
	AnnualizedRate  float64 `json:"annualizedRate"`  // 当期费率年化（%），按 ratePeriod 折算
	OpenInterest    float64 `json:"openInterest"`    // 当前未平仓量（币数/张）
	OpenInterestUSD float64 `json:"openInterestUsd"` // 当前未平仓名义价值（USDT）

	FundingRateHistory []BitgetFundingRate `json:"fundingRateHistory"`
}

// bitgetRawStr / bitgetRawInt 原与 BitgetFundingRate 同处 bitget 域文件；因该类型的 UnmarshalJSON 须随类型留在 data，
// 这两个解析辅助一并留在 data，并经 binance_bridge.go 的 BitgetRawStr / BitgetRawInt 转发给 binance 子包复用。

func bitgetRawStr(r json.RawMessage) string {
	s := strings.TrimSpace(string(r))
	return strings.Trim(s, `"`)
}

func bitgetRawInt(r json.RawMessage) int64 {
	n, _ := strconv.ParseInt(bitgetRawStr(r), 10, 64)
	return n
}

// ExchangeAnnouncement 统一公告条目。
type ExchangeAnnouncement struct {
	Source      string `json:"source"`      // binance / binancenews / okx / okxorbit
	ID          string `json:"id"`          // 原始 ID（币安公告 article id，广场新闻为帖子 id，OKX 为空）
	Title       string `json:"title"`       // 标题
	URL         string `json:"url"`         // 公告跳转链接（币安公告按 code 构造，其余为原始链接）
	Catalog     string `json:"catalog"`     // 分类展示名（快讯为来源媒体名）
	Summary     string `json:"summary"`     // 内容摘要（快讯类有）
	PublishedAt int64  `json:"publishedAt"` // 毫秒时间戳
}
