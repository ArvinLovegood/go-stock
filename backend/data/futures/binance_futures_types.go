package futures

import (
	"time"

	stockdata "go-stock/backend/data"
)

// 本文件定义币安 USDT-M 永续合约（fapi.binance.com）相关的领域结构体。
// 设计约定：K线/分时/实时行情复用项目既有的 KLineData / MinuteData / StockInfo（留在 data 包），
// 经 Wails 绑定暴露的 BinanceSymbolInfo 等类型同样留在 data（见 binance_models.go），
// 本文件仅保留只在合约域内部使用的 exchangeInfo 缓存结构。

// BinanceExchangeInfo exchangeInfo 的解析结果与缓存时间。
type BinanceExchangeInfo struct {
	Symbols   []stockdata.BinanceSymbolInfo
	SymbolMap map[string]stockdata.BinanceSymbolInfo // key 为大写 symbol
	FetchedAt time.Time
}
