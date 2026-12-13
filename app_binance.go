//go:build !custom

package main

import (
	"sync"
	"time"

	"go-stock/backend/logger"

	"go-stock/backend/data/futures"
)

// 币安（Binance USDT-M 合约）交易绑定：供「合约行情 → 币安模拟盘/实盘」页签的人工手动交易界面使用。
// 与 OKX（app_okx.go）同模式：下单/撤单经由 futures.SubmitBinanceOrderEnv/CancelBinanceOrderEnv，
// 受设置页「币安交易」开关控制；环境由前端页签显式指定（simulated=true 走 testnet 模拟盘，
// false 走主网实盘真实资金），两套密钥相互独立。

// BinanceTradingOverview 币安合约交易总览：USDT 永续合约规格 + 24h 行情合并下发。
type BinanceTradingOverview struct {
	Symbols []futures.BinanceSymbolSpec `json:"symbols"`
	Tickers []futures.BinanceTicker     `json:"tickers"`
}

// GetBinanceTradingOverviewEnv 拉取某环境合约交易总览（simulated=true 模拟盘 testnet，false 实盘）。
// 规格与行情按环境独立请求与缓存（testnet 与主网的合约列表不同）。
// 两请求并行执行（各自最坏 12s 代理超时 + 3s 直连兜底，串行最坏 30s 会让面板转圈过久）。
// 入口/出口打 INFO 日志：页签转圈时可立即判断「请求未到达后端（前端问题）」还是「后端处理慢/失败」。
func (s *TradeService) GetBinanceTradingOverviewEnv(simulated bool) BinanceTradingOverview {
	start := time.Now()
	logger.SugaredLogger.Infof("交易面板总览请求: sim=%v", simulated)
	var symbols []futures.BinanceSymbolSpec
	var tickers []futures.BinanceTicker
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		symbols = futures.GetBinanceSymbolSpecsForEnv(simulated)
	}()
	go func() {
		defer wg.Done()
		tickers = futures.GetBinanceTradeTickersForEnv(simulated)
	}()
	wg.Wait()
	logger.SugaredLogger.Infof("交易面板总览完成: sim=%v 规格=%d 行情=%d 耗时=%v", simulated, len(symbols), len(tickers), time.Since(start))
	return BinanceTradingOverview{
		Symbols: symbols,
		Tickers: tickers,
	}
}

// GetBinanceCandleListEnv 合约 K 线（交易面板 lightweight-charts 图表用）。
// bar 支持 1m/3m/5m/15m/30m/1H/2H/4H/6H/12H/1D/1W/1M；simulated=true 走 testnet（与面板行情同源）。
func (s *TradeService) GetBinanceCandleListEnv(simulated bool, symbol, bar string, limit int) []futures.BinanceCandle {
	res := futures.GetBinanceCandleListForEnv(simulated, symbol, bar, limit)
	if res == nil {
		return []futures.BinanceCandle{}
	}
	return res
}

// GetBinanceLeverageMapEnv 各合约当前杠杆倍数表（symbol→杠杆倍数，60s 缓存）。
// 前端用于把已实现盈亏收益率折算为保证金口径（收益率 = 净盈亏 / (名义价值/杠杆)）。
func (s *TradeService) GetBinanceLeverageMapEnv(simulated bool) map[string]int {
	return futures.GetBinanceLeverageMapForEnv(simulated)
}

// GetBinanceWalletEnv 账户余额（总权益 + 币种明细）。
func (s *TradeService) GetBinanceWalletEnv(simulated bool) *futures.BinanceBalance {
	res, err := futures.GetBinanceBalanceForEnv(simulated)
	if err != nil {
		logger.SugaredLogger.Errorf("GetBinanceWalletEnv error:%s", err.Error())
		return &futures.BinanceBalance{Details: []futures.BinanceBalanceAsset{}}
	}
	return res
}

// GetBinanceAccountConfigVMEnv 账户配置（持仓模式：双向/单向，前端下单时决定是否传 positionSide）。
func (s *TradeService) GetBinanceAccountConfigVMEnv(simulated bool) *futures.BinanceAccountConfig {
	res, err := futures.GetBinanceAccountConfigForEnv(simulated)
	if err != nil {
		logger.SugaredLogger.Errorf("GetBinanceAccountConfigVMEnv error:%s", err.Error())
		return nil
	}
	return res
}

// GetBinancePositionListEnv 当前持仓（symbol 传空 = 全部）。
func (s *TradeService) GetBinancePositionListEnv(simulated bool, symbol string) []futures.BinancePosition {
	positions, err := futures.GetBinancePositionListForEnv(simulated, symbol)
	if err != nil {
		logger.SugaredLogger.Errorf("GetBinancePositionListEnv error:%s", err.Error())
		return []futures.BinancePosition{}
	}
	return positions
}

// GetBinanceOpenOrdersEnv 当前委托（未成交/部分成交，全部合约）。
func (s *TradeService) GetBinanceOpenOrdersEnv(simulated bool) []futures.BinanceOrder {
	orders, err := futures.GetBinanceOpenOrdersForEnv(simulated)
	if err != nil {
		logger.SugaredLogger.Errorf("GetBinanceOpenOrdersEnv error:%s", err.Error())
		return []futures.BinanceOrder{}
	}
	return orders
}

// GetBinanceHistoryOrdersEnv 历史委托（活跃合约合并取最近，前端按 10 条/页滚动加载）。
func (s *TradeService) GetBinanceHistoryOrdersEnv(simulated bool) []futures.BinanceOrder {
	orders, err := futures.GetBinanceHistoryOrdersForEnv(simulated, "", 100)
	if err != nil {
		logger.SugaredLogger.Errorf("GetBinanceHistoryOrdersEnv error:%s", err.Error())
		return []futures.BinanceOrder{}
	}
	return orders
}

// GetBinanceFillsHistoryEnv 近期成交明细（含每笔成交的已实现盈亏 realizedPnl），
// 供交易面板按订单聚合出每笔盈亏/收益率与整体统计。
func (s *TradeService) GetBinanceFillsHistoryEnv(simulated bool, symbol string, limit int) []futures.BinanceTradeFill {
	fills, err := futures.GetBinanceUserTradesForEnv(simulated, symbol, limit)
	if err != nil {
		logger.SugaredLogger.Errorf("GetBinanceFillsHistoryEnv error:%s", err.Error())
		return []futures.BinanceTradeFill{}
	}
	return fills
}

// SubmitBinanceOrderEnv 人工下单（限价/市价，可附带止盈止损）。
// 受「币安交易」开关拦截；simulated=true 走 testnet 模拟盘，false 走主网实盘（真实资金）。
func (s *TradeService) SubmitBinanceOrderEnv(simulated bool, req futures.BinanceOrderRequest) *futures.BinancePlaceOrderResult {
	res, err := futures.SubmitBinanceOrderEnv(simulated, &req)
	if err != nil {
		logger.SugaredLogger.Errorf("SubmitBinanceOrderEnv error:%s", err.Error())
		return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: err.Error()}
	}
	return res
}

// RevokeBinanceOrderEnv 撤销委托。
func (s *TradeService) RevokeBinanceOrderEnv(simulated bool, symbol, orderId string) *futures.BinancePlaceOrderResult {
	res, err := futures.CancelBinanceOrderEnv(simulated, symbol, orderId)
	if err != nil {
		logger.SugaredLogger.Errorf("RevokeBinanceOrderEnv error:%s", err.Error())
		return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: err.Error()}
	}
	return res
}

// CloseBinancePositionEnv 市价平仓：单向持仓按持仓量正负判方向并用 reduceOnly；
// 双向持仓按 positionSide 判方向。reduceOnly 保证只减仓不反向开仓。
func (s *TradeService) CloseBinancePositionEnv(simulated bool, symbol, positionSide, positionAmt string) *futures.BinancePlaceOrderResult {
	res, err := futures.CloseBinancePositionMarketEnv(simulated, symbol, positionSide, positionAmt)
	if err != nil {
		logger.SugaredLogger.Errorf("CloseBinancePositionEnv error:%s", err.Error())
		return &futures.BinancePlaceOrderResult{SCode: "1", SMsg: err.Error()}
	}
	return res
}

// SetBinanceLeverageEnv 设置合约杠杆（1~125，受合约上限约束）；simulated=true 模拟盘，false 实盘。
func (s *TradeService) SetBinanceLeverageEnv(simulated bool, symbol, lever string) (*futures.BinanceLeverageResult, error) {
	return futures.SetBinanceLeverageEnv(simulated, symbol, lever)
}
