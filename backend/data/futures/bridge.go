package futures

import (
	"go-stock/backend/data"
	toolsapi "go-stock/backend/data/tools"
)

// init 向 data 包注册 OKX 域钩子与 AI 工具处理器。
//
// 注册是纯内存赋值，无初始化顺序依赖；futures 无 build tag，
// 任何构建（含 -tags custom 定制版）都会完成注册。定制版中 OKX 工具
// 不进 AI 工具注册表（见 data/tools.go），处理器注册后不会被触发，与旧版行为一致。
func init() {
	data.OKXHooks.IsOKXCode = IsOKXCode
	data.OKXHooks.FetchKLine = fetchFromOKX
	data.OKXHooks.FetchAnnouncements = fetchOKXAnnouncements
	data.OKXHooks.FetchOrbitNews = fetchOKXOrbitNews

	toolsapi.RegisterToolHandler("GetOKXAccount", handleGetOKXAccount)
	toolsapi.RegisterToolHandler("GetOKXPositions", handleGetOKXPositions)
	toolsapi.RegisterToolHandler("GetOKXOrders", handleGetOKXOrders)
	toolsapi.RegisterToolHandler("PlaceOKXOrder", handlePlaceOKXOrder)
	toolsapi.RegisterToolHandler("CancelOKXOrder", handleCancelOKXOrder)

	// 币安 USDT-M 合约交易（与 OKX 同模式；定制版中不进 AI 工具注册表，见 data/tools.go）
	toolsapi.RegisterToolHandler("GetBinanceAccount", handleGetBinanceAccount)
	toolsapi.RegisterToolHandler("GetBinancePositions", handleGetBinancePositions)
	toolsapi.RegisterToolHandler("GetBinanceOrders", handleGetBinanceOrders)
	toolsapi.RegisterToolHandler("PlaceBinanceOrder", handlePlaceBinanceOrder)
	toolsapi.RegisterToolHandler("CancelBinanceOrder", handleCancelBinanceOrder)

	// 币润（bi.run）快讯：免密钥公开资讯接口，标准版与定制版均可用
	toolsapi.RegisterToolHandler("GetBiRunNews", handleGetBiRunNews)
}
