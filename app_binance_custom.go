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
