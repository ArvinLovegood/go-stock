//go:build custom

package main

import (
	"go-stock/backend/data/futures"
)

// 定制版本（wails build -tags custom）不包含 OKX/合约相关功能：
// 币安交易绑定桩实现版见 app_binance.go（//go:build !custom）。
// 桩实现不发起任何币安交易网络请求，全部返回空数据/统一错误，
// 保证 wails 绑定生成与前端 wailsjs 导出完整（前端在定制版中不展示相关界面）。

// BinanceTradingOverview 币安合约交易总览（定制版桩）。
type BinanceTradingOverview struct {
	Symbols []futures.BinanceSymbolSpec `json:"symbols"`
	Tickers []futures.BinanceTicker     `json:"tickers"`
}

// GetBinanceTradingOverviewEnv 拉取合约交易总览（定制版桩：返回空表）。
func (a *App) GetBinanceTradingOverviewEnv(simulated bool) BinanceTradingOverview {
	return BinanceTradingOverview{Symbols: []futures.BinanceSymbolSpec{}, Tickers: []futures.BinanceTicker{}}
}

// GetBinanceCandleListEnv 合约 K 线（定制版桩：返回空表）。
func (a *App) GetBinanceCandleListEnv(simulated bool, symbol, bar string, limit int) []futures.BinanceCandle {
	return []futures.BinanceCandle{}
}

// GetBinanceLeverageMapEnv 各合约当前杠杆倍数表（定制版桩：返回空表）。
func (a *App) GetBinanceLeverageMapEnv(simulated bool) map[string]int {
	return map[string]int{}
}

// GetBinanceWalletEnv 账户余额（定制版桩：返回空）。
func (a *App) GetBinanceWalletEnv(simulated bool) *futures.BinanceBalance {
	return &futures.BinanceBalance{Details: []futures.BinanceBalanceAsset{}}
}

// GetBinanceAccountConfigVMEnv 账户配置（定制版桩：返回空）。
func (a *App) GetBinanceAccountConfigVMEnv(simulated bool) *futures.BinanceAccountConfig {
	return &futures.BinanceAccountConfig{}
}

// GetBinancePositionListEnv 当前持仓（定制版桩：返回空表）。
func (a *App) GetBinancePositionListEnv(simulated bool, symbol string) []futures.BinancePosition {
	return []futures.BinancePosition{}
}

// GetBinanceOpenOrdersEnv 当前委托（定制版桩：返回空表）。
func (a *App) GetBinanceOpenOrdersEnv(simulated bool) []futures.BinanceOrder {
	return []futures.BinanceOrder{}
}

// GetBinanceHistoryOrdersEnv 历史委托（定制版桩：返回空表）。
func (a *App) GetBinanceHistoryOrdersEnv(simulated bool) []futures.BinanceOrder {
	return []futures.BinanceOrder{}
}

// GetBinanceFillsHistoryEnv 近期成交明细（定制版桩：返回空表）。
func (a *App) GetBinanceFillsHistoryEnv(simulated bool, symbol string, limit int) []futures.BinanceTradeFill {
	return []futures.BinanceTradeFill{}
}

// SubmitBinanceOrderEnv 人工下单（定制版桩：返回不支持）。
func (a *App) SubmitBinanceOrderEnv(simulated bool, req futures.BinanceOrderRequest) *futures.BinancePlaceOrderResult {
	return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// RevokeBinanceOrderEnv 撤销委托（定制版桩：返回不支持）。
func (a *App) RevokeBinanceOrderEnv(simulated bool, symbol, orderId string) *futures.BinancePlaceOrderResult {
	return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// CloseBinancePositionEnv 市价平仓（定制版桩：返回不支持）。
func (a *App) CloseBinancePositionEnv(simulated bool, symbol, positionSide, positionAmt string) *futures.BinancePlaceOrderResult {
	return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// SetBinanceLeverageEnv 设置合约杠杆（定制版桩：返回不支持）。
func (a *App) SetBinanceLeverageEnv(simulated bool, symbol, lever string) (*futures.BinanceLeverageResult, error) {
	return &futures.BinanceLeverageResult{}, errCustomBuildNoOKX()
}
