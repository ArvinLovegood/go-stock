//go:build custom

package main

import (
	"go-stock/backend/data/futures"
)

// 定制版本（wails build -tags custom）合约交易绑定桩：实现版见 app_okx.go / app_binance.go（//go:build !custom）。
// 桩实现不发起任何网络请求，全部返回空数据/统一错误，保证 wails 绑定生成完整（前端在定制版不展示合约界面）。

// GetBinanceTradingOverviewEnv 拉取合约交易总览（定制版桩：返回空表）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceTradingOverviewEnv(simulated bool) BinanceTradingOverview {
	return BinanceTradingOverview{Symbols: []futures.BinanceSymbolSpec{}, Tickers: []futures.BinanceTicker{}}
}

// GetBinanceCandleListEnv 合约 K 线（定制版桩：返回空表）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceCandleListEnv(simulated bool, symbol, bar string, limit int) []futures.BinanceCandle {
	return []futures.BinanceCandle{}
}

// GetBinanceLeverageMapEnv 各合约当前杠杆倍数表（定制版桩：返回空表）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceLeverageMapEnv(simulated bool) map[string]int {
	return map[string]int{}
}

// GetBinanceWalletEnv 账户余额（定制版桩：返回空）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceWalletEnv(simulated bool) *futures.BinanceBalance {
	return &futures.BinanceBalance{Details: []futures.BinanceBalanceAsset{}}
}

// GetBinanceAccountConfigVMEnv 账户配置（定制版桩：返回空）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceAccountConfigVMEnv(simulated bool) *futures.BinanceAccountConfig {
	return &futures.BinanceAccountConfig{}
}

// GetBinancePositionListEnv 当前持仓（定制版桩：返回空表）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinancePositionListEnv(simulated bool, symbol string) []futures.BinancePosition {
	return []futures.BinancePosition{}
}

// GetBinanceOpenOrdersEnv 当前委托（定制版桩：返回空表）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceOpenOrdersEnv(simulated bool) []futures.BinanceOrder {
	return []futures.BinanceOrder{}
}

// GetBinanceHistoryOrdersEnv 历史委托（定制版桩：返回空表）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceHistoryOrdersEnv(simulated bool) []futures.BinanceOrder {
	return []futures.BinanceOrder{}
}

// GetBinanceFillsHistoryEnv 近期成交明细（定制版桩：返回空表）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetBinanceFillsHistoryEnv(simulated bool, symbol string, limit int) []futures.BinanceTradeFill {
	return []futures.BinanceTradeFill{}
}

// SubmitBinanceOrderEnv 人工下单（定制版桩：返回不支持）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) SubmitBinanceOrderEnv(simulated bool, req futures.BinanceOrderRequest) *futures.BinancePlaceOrderResult {
	return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// RevokeBinanceOrderEnv 撤销委托（定制版桩：返回不支持）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) RevokeBinanceOrderEnv(simulated bool, symbol, orderId string) *futures.BinancePlaceOrderResult {
	return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// CloseBinancePositionEnv 市价平仓（定制版桩：返回不支持）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) CloseBinancePositionEnv(simulated bool, symbol, positionSide, positionAmt string) *futures.BinancePlaceOrderResult {
	return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// SetBinanceLeverageEnv 设置合约杠杆（定制版桩：返回不支持）。
// 拆分自 app_binance_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) SetBinanceLeverageEnv(simulated bool, symbol, lever string) (*futures.BinanceLeverageResult, error) {
	return &futures.BinanceLeverageResult{}, errCustomBuildNoOKX()
}

// GetOKXTradingOverview 拉取当前账户可交易品种（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXTradingOverview() OKXTradingOverview {
	return OKXTradingOverview{Instruments: []futures.OKXInstrument{}, Tickers: []futures.OKXTicker{}}
}

// GetOKXTradingOverviewEnv 按指定环境拉取可交易品种（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXTradingOverviewEnv(simulated bool) OKXTradingOverview {
	return OKXTradingOverview{Instruments: []futures.OKXInstrument{}, Tickers: []futures.OKXTicker{}}
}

// GetOkxInstruments 拉取 OKX 公共品种表（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOkxInstruments() []futures.OKXInstrument {
	return []futures.OKXInstrument{}
}

// SetOKXLeverageEnv 按环境设置合约杠杆（定制版桩：返回未支持错误）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) SetOKXLeverageEnv(simulated bool, instId, lever string) (*futures.OKXSetLeverageResult, error) {
	return &futures.OKXSetLeverageResult{}, errCustomBuildNoOKX()
}

// GetOKXCandleList 拉取 K 线（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXCandleList(instId, bar string, limit int) []futures.OKXCandle {
	return []futures.OKXCandle{}
}

// GetOKXInstTickers 按合约类型拉取 24h 行情（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXInstTickers(instType string) []futures.OKXTicker {
	return []futures.OKXTicker{}
}

// GetOKXInstTicker 单合约最新行情（定制版桩：返回空）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXInstTicker(instId string) *futures.OKXTicker {
	return &futures.OKXTicker{}
}

// SubscribeOKXMarket 订阅 OKX 公共 WebSocket 行情频道（定制版桩：空操作）。
func (s *TradeService) SubscribeOKXMarket(channel, instId string) {}

// UnsubscribeOKXMarket 取消订阅 OKX 公共 WebSocket 行情频道（定制版桩：空操作）。
func (s *TradeService) UnsubscribeOKXMarket(channel, instId string) {}

// SubscribeOKXPrivate 订阅 OKX 私有交易频道（定制版桩：空操作）。
func (s *TradeService) SubscribeOKXPrivate(simulated bool) {}

// UnsubscribeOKXPrivate 取消订阅 OKX 私有交易频道（定制版桩：空操作）。
func (s *TradeService) UnsubscribeOKXPrivate(simulated bool) {}

// GetOKXRankings OKX USDT 永续行情榜单（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXRankings(kind string, limit int) []futures.OKXRankItem {
	return []futures.OKXRankItem{}
}

// GetOKXWallet 账户余额（定制版桩：返回空）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXWallet() *futures.OKXBalance {
	return &futures.OKXBalance{Details: []futures.OKXBalanceDetail{}}
}

// GetOKXWalletEnv 账户余额（定制版桩：返回空）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXWalletEnv(simulated bool) *futures.OKXBalance {
	return &futures.OKXBalance{Details: []futures.OKXBalanceDetail{}}
}

// GetOKXPositionList 当前持仓（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXPositionList(instId string) []futures.OKXPosition {
	return []futures.OKXPosition{}
}

// GetOKXPositionListEnv 当前持仓（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXPositionListEnv(simulated bool, instId string) []futures.OKXPosition {
	return []futures.OKXPosition{}
}

// GetOKXPositionTPSLEnv 当前持仓的止盈止损线视图（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXPositionTPSLEnv(simulated bool) []futures.OKXPositionTPSLView {
	return []futures.OKXPositionTPSLView{}
}

// GetOKXOpenOrders 当前委托（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXOpenOrders() []futures.OKXOrder {
	return []futures.OKXOrder{}
}

// GetOKXOpenOrdersEnv 当前委托（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXOpenOrdersEnv(simulated bool) []futures.OKXOrder {
	return []futures.OKXOrder{}
}

// GetOKXHistoryOrders 历史委托（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXHistoryOrders() []futures.OKXOrder {
	return []futures.OKXOrder{}
}

// GetOKXHistoryOrdersEnv 历史委托（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXHistoryOrdersEnv(simulated bool) []futures.OKXOrder {
	return []futures.OKXOrder{}
}

// GetOKXFillsHistory 近期成交明细（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXFillsHistory(instType, instId string, limit int) []futures.OKXTradeFill {
	return []futures.OKXTradeFill{}
}

// GetOKXFillsHistoryEnv 近期成交明细（定制版桩：返回空表）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXFillsHistoryEnv(simulated bool, instType, instId string, limit int) []futures.OKXTradeFill {
	return []futures.OKXTradeFill{}
}

// SubmitOKXOrder 人工下单（定制版桩：返回不支持）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) SubmitOKXOrder(req futures.OKXOrderRequest) *futures.OKXPlaceOrderResult {
	return &futures.OKXPlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// SubmitOKXOrderEnv 人工下单（定制版桩：返回不支持）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) SubmitOKXOrderEnv(simulated bool, req futures.OKXOrderRequest) *futures.OKXPlaceOrderResult {
	return &futures.OKXPlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// RevokeOKXOrder 撤销委托（定制版桩：返回不支持）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) RevokeOKXOrder(instId, ordId string) *futures.OKXPlaceOrderResult {
	return &futures.OKXPlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// RevokeOKXOrderEnv 撤销委托（定制版桩：返回不支持）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) RevokeOKXOrderEnv(simulated bool, instId, ordId string) *futures.OKXPlaceOrderResult {
	return &futures.OKXPlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// CloseOKXPosition 市价平仓（定制版桩：返回不支持）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) CloseOKXPosition(instId, posSide, pos string) *futures.OKXPlaceOrderResult {
	return &futures.OKXPlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// CloseOKXPositionEnv 市价平仓（定制版桩：返回不支持）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) CloseOKXPositionEnv(simulated bool, instId, posSide, pos string) *futures.OKXPlaceOrderResult {
	return &futures.OKXPlaceOrderResult{SCode: "1", SMsg: errCustomBuildNoOKX().Error()}
}

// GetOKXAccountConfigVM 账户配置（定制版桩：返回空）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXAccountConfigVM() *futures.OKXAccountConfig {
	return &futures.OKXAccountConfig{}
}

// GetOKXAccountConfigVMEnv 账户配置（定制版桩：返回空）。
// 拆分自 app_okx_custom.go（方法体逐字保留，接收者 a 换成 s）
func (s *TradeService) GetOKXAccountConfigVMEnv(simulated bool) *futures.OKXAccountConfig {
	return &futures.OKXAccountConfig{}
}
