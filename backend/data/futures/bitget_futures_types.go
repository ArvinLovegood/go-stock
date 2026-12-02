package futures

import (
	"time"

	stockdata "go-stock/backend/data"
)

// 本文件定义 Bitget 美股永续合约（RWA，api.bitget.com/api/v2/mix/market）相关的领域结构体。
// 设计约定与币安一致：K线/分时/实时行情复用项目既有的 KLineData / MinuteData / StockInfo（留在 data 包），
// 经 Wails 绑定暴露的 BitgetSymbolInfo / BitgetTicker 等类型同样留在 data（见 binance_models.go），
// 本文件仅保留只在合约域内部使用的 /contracts 白名单缓存结构。

// BitgetFuturesInfo /contracts 的解析结果与缓存时间（已过滤为美股 RWA 白名单）。
type BitgetFuturesInfo struct {
	Symbols   []stockdata.BitgetSymbolInfo
	SymbolMap map[string]stockdata.BitgetSymbolInfo // key 为大写 symbol
	FetchedAt time.Time
}
