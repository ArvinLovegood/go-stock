//go:build custom

package main

import (
	"go-stock/backend/data/futures"
)

// 定制版本（wails build -tags custom）不包含 OKX/合约相关功能：
// 实现版见 app_okx.go（//go:build !custom），本文件只保留同名绑定桩，
// 保证 wails 绑定生成与前端 wailsjs 导出完整（前端在定制版中不展示合约相关界面，
// 也不会调用这些方法；桩实现不发起任何 OKX 网络请求，全部返回空数据）。

// OKXTradingOverview 合约行情总览：SWAP 合约规格 + 24h 行情合并下发。
type OKXTradingOverview struct {
	Instruments []futures.OKXInstrument `json:"instruments"`
	Tickers     []futures.OKXTicker     `json:"tickers"`
}
