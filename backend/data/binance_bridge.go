package data

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"go-stock/backend/logger"
)

// 币安 / Bitget 合约域反向钩子（依赖倒置桥），模式同 OKXHooks（见 okx_bridge.go）。
//
// 币安 USDT-M 永续、Bitget 美股永续及交易所公告聚合（exchange_news）的实现已拆至子包
// backend/data/futures（package futures，与 OKX 同属合约域），依赖方向为 futures → data。
// data 包不得反向 import futures（会成环），因此 data 内部对合约数据的调用通过本钩子表注入，
// 由 futures 包在 init() 注册。
//
// 未注册时（binance 子包未被链接，例如单独编译 data 包）各入口返回空结果并记录日志，不 panic。

// BinanceHookSet binance 子包注入的回调集合；签名只使用 data 包可见的类型。
type BinanceHookSet struct {
	// K 线源，供 FetchKLineWithFallback 调用；Source 标记实际结果（正常 / 不可达 / 标识无效）。
	FetchBinanceKLine func(stockCode, klt string, limit int, end string) *KLineSourceResult
	FetchBitgetKLine  func(stockCode, klt string, limit int, end string) *KLineSourceResult
	// 分时数据，供 GetStockMinutePriceData 调用。
	BinanceMinutePriceData func(stockCode string) *[]MinuteData
	BitgetMinutePriceData  func(stockCode string) *[]MinuteData
	// 实时行情，供 GetStockCodeRealTimeData 调用。
	BinanceRealtimeStockInfo func(stockCode string) *StockInfo
	BitgetRealtimeStockInfo  func(stockCode string) *StockInfo
}

// BinanceHooks 全局钩子表；binance 包 init() 写入，data 侧只读。
var BinanceHooks = &BinanceHookSet{}

func binanceHookMissing(name string) {
	logger.SugaredLogger.Warnf("binance 子包未链接（钩子 %s 未注册），返回空结果", name)
}

// fetchFromBinanceFutures / fetchFromBitgetFutures 恒返回非 nil 结果（调用方会直接解引用 Data）。
func (h *BinanceHookSet) fetchFromBinanceFutures(stockCode, klt string, limit int, end string) *KLineSourceResult {
	if h.FetchBinanceKLine == nil {
		binanceHookMissing("FetchBinanceKLine")
		return &KLineSourceResult{Data: &[]KLineData{}}
	}
	return h.FetchBinanceKLine(stockCode, klt, limit, end)
}

func (h *BinanceHookSet) fetchFromBitgetFutures(stockCode, klt string, limit int, end string) *KLineSourceResult {
	if h.FetchBitgetKLine == nil {
		binanceHookMissing("FetchBitgetKLine")
		return &KLineSourceResult{Data: &[]KLineData{}}
	}
	return h.FetchBitgetKLine(stockCode, klt, limit, end)
}

func (h *BinanceHookSet) binanceMinutePriceData(stockCode string) *[]MinuteData {
	if h.BinanceMinutePriceData == nil {
		binanceHookMissing("BinanceMinutePriceData")
		return &[]MinuteData{}
	}
	return h.BinanceMinutePriceData(stockCode)
}

func (h *BinanceHookSet) bitgetMinutePriceData(stockCode string) *[]MinuteData {
	if h.BitgetMinutePriceData == nil {
		binanceHookMissing("BitgetMinutePriceData")
		return &[]MinuteData{}
	}
	return h.BitgetMinutePriceData(stockCode)
}

func (h *BinanceHookSet) binanceRealtimeStockInfo(stockCode string) *StockInfo {
	if h.BinanceRealtimeStockInfo == nil {
		binanceHookMissing("BinanceRealtimeStockInfo")
		return nil
	}
	return h.BinanceRealtimeStockInfo(stockCode)
}

func (h *BinanceHookSet) bitgetRealtimeStockInfo(stockCode string) *StockInfo {
	if h.BitgetRealtimeStockInfo == nil {
		binanceHookMissing("BitgetRealtimeStockInfo")
		return nil
	}
	return h.BitgetRealtimeStockInfo(stockCode)
}

// ===== 供 binance 子包使用的导出转发（子包无法访问 data 的未导出符号）=====

// OKXFetchAnnouncements / OKXFetchOrbitNews 转发 okx_news_bridge.go 中的未导出钩子包装，
// 供随合约域迁入 binance 子包的交易所公告聚合（exchange_news_api.go）调用。
func OKXFetchAnnouncements(ctx context.Context, annType string, page int) []ExchangeAnnouncement {
	return okxFetchAnnouncements(ctx, annType, page)
}

func OKXFetchOrbitNews(ctx context.Context) []ExchangeAnnouncement {
	return okxFetchOrbitNews(ctx)
}

// BitgetRawStr / BitgetRawInt 转发 BitgetFundingRate.UnmarshalJSON 所用的解析辅助（见 binance_models.go）。
func BitgetRawStr(r json.RawMessage) string {
	return bitgetRawStr(r)
}

func BitgetRawInt(r json.RawMessage) int64 {
	return bitgetRawInt(r)
}

// ===== 留在 data 的通用辅助与常量 =====
// 以下定义原在币安 / Bitget 域文件中，因 data 留存文件（stock_data_api.go）或其它子包（backend/data/futures）
// 仍在引用而保留在 data；binance 子包通过 stockdata.TruncateForLog 等引用。
// BinanceCST 币安 K 线以 UTC 为界，展示时统一转 UTC+8，与 A 股/港股用户习惯一致。
var BinanceCST = time.FixedZone("CST", 8*60*60)

// BinanceBaseAliases 主流币种中文别名，用于展示名与 AI 参数容错。
var BinanceBaseAliases = map[string]string{
	"BTC": "比特币", "ETH": "以太坊", "SOL": "Solana", "BNB": "币安币",
	"XRP": "瑞波币", "DOGE": "狗狗币", "ADA": "艾达币", "TRX": "波场",
	"AVAX": "雪崩", "LINK": "Chainlink", "DOT": "波卡", "MATIC": "Polygon",
	"LTC": "莱特币", "BCH": "比特现金", "UNI": "Uniswap", "ATOM": "Cosmos",
	"ETC": "以太经典", "FIL": "Filecoin", "APT": "Aptos", "ARB": "Arbitrum",
	"OP": "Optimism", "SUI": "Sui", "NEAR": "NEAR", "ICP": "ICP",
	"PEPE": "PEPE", "SHIB": "柴犬币", "TON": "Toncoin", "SEI": "Sei",
	"TIA": "Celestia", "INJ": "Injective", "AAVE": "Aave", "MKR": "Maker",
	"CRV": "Curve", "LDO": "Lido", "RUNE": "Thorchain", "GALA": "Gala",
	"FTM": "Fantom", "ALGO": "Algorand", "XLM": "恒星币", "EOS": "柚子币",
	"ZEC": "Zcash", "DASH": "达世币", "XTZ": "Tezos", "SAND": "The Sandbox",
	"MANA": "Decentraland", "AXS": "Axie", "GMT": "STEPN", "WLD": "Worldcoin",
	"ORDI": "Ordinals", "1000PEPE": "PEPE(1000)", "1000SHIB": "柴犬币(1000)",
}

func TruncateForLog(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 200 {
		return s[:200]
	}
	return s
}

func Round4(v float64) float64 {
	return float64(int64(v*10000+0.5)) / 10000
}
