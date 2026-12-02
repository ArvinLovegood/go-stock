package futures

import (
	stockdata "go-stock/backend/data"
	toolsapi "go-stock/backend/data/tools"
)

// init 向 data 包注册币安 / Bitget 合约域钩子（见 data/binance_bridge.go），并注册 AI 工具 handler。
//
// 币安 USDT-M 永续、Bitget 美股永续与交易所公告聚合原拆至独立子包 backend/data/binance，
// 现并入合约域 futures 包（OKX 与币安/Bitget 同属合约数据源）。
// 注册是纯内存赋值，无初始化顺序依赖；各钩子内部按次构造 API 对象，避免在 init 阶段读取设置。
func init() {
	stockdata.BinanceHooks.FetchBinanceKLine = fetchFromBinanceFutures
	stockdata.BinanceHooks.FetchBitgetKLine = fetchFromBitgetFutures
	stockdata.BinanceHooks.BinanceMinutePriceData = BinanceMinutePriceData
	stockdata.BinanceHooks.BitgetMinutePriceData = BitgetMinutePriceData
	stockdata.BinanceHooks.BinanceRealtimeStockInfo = BinanceRealtimeStockInfo
	stockdata.BinanceHooks.BitgetRealtimeStockInfo = BitgetRealtimeStockInfo

	toolsapi.RegisterToolHandler("GetBinanceFuturesMarket", handleGetBinanceFuturesMarket)
	toolsapi.RegisterToolHandler("GetBinanceFuturesKLine", handleGetBinanceFuturesKLine)
	toolsapi.RegisterToolHandler("GetBinanceFuturesDerivatives", handleGetBinanceFuturesDerivatives)
	toolsapi.RegisterToolHandler("GetBitgetFuturesMarket", handleGetBitgetFuturesMarket)
	toolsapi.RegisterToolHandler("GetBitgetFuturesKLine", handleGetBitgetFuturesKLine)
	toolsapi.RegisterToolHandler("GetBitgetFuturesDerivatives", handleGetBitgetFuturesDerivatives)
}
