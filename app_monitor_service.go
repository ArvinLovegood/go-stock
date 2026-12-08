package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/data"
	signalapi "go-stock/backend/data/signal"
)

// MonitorService 监控域：买卖点信号扫描、批量区间扫描与批量回测的后台任务控制。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type MonitorService struct {
	app *App
}

// StartMarketSignalScan 启动全市场买卖点扫描（通达信数据源）。
// 扫描范围由 req.Markets 指定（SH/SZ/BJ 任意组合，空=全部），逐只拉 K 线并用
// Go 版买卖点算法（与前端 calc.ts 同口径）打分，命中与进度经事件推送：
//   - marketSignalScanProgress：进度快照（已节流 300ms）
//   - marketSignalScanHit：单条命中信号
func (s *MonitorService) StartMarketSignalScan(req data.MarketSignalScanRequest) error {
	return signalapi.StartMarketSignalScan(req, signalapi.MarketSignalScanCallbacks{
		OnProgress: func(p data.MarketSignalScanProgress) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "marketSignalScanProgress", p)
			}
		},
		OnHit: func(h signalapi.MarketSignalHit) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "marketSignalScanHit", h)
			}
		},
	})
}

// StopMarketSignalScan 停止全市场买卖点扫描（异步生效）
func (s *MonitorService) StopMarketSignalScan() {
	signalapi.StopMarketSignalScan()
}

// GetMarketSignalScanStatus 查询全市场买卖点扫描进度快照
func (s *MonitorService) GetMarketSignalScanStatus() data.MarketSignalScanProgress {
	return signalapi.GetMarketSignalScanStatus()
}

// StartMassZoneScan 启动全市场 MASS 反转预警扫描（通达信数据源，日K）。
// 筛出当前处于 Mass Index 反转预警窗口且处于多头/上升趋势的标的，事件推送：
//   - massZoneScanProgress：进度快照（Go 侧 300ms 节流）
//   - massZoneScanHit：单条命中
func (s *MonitorService) StartMassZoneScan(req data.MassZoneScanRequest) error {
	return signalapi.StartMassZoneScan(req, signalapi.MassZoneScanCallbacks{
		OnProgress: func(p data.MassZoneScanProgress) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "massZoneScanProgress", p)
			}
		},
		OnHit: func(h signalapi.MassZoneHit) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "massZoneScanHit", h)
			}
		},
	})
}

// StopMassZoneScan 停止全市场 MASS 预警扫描（异步生效）
func (s *MonitorService) StopMassZoneScan() {
	signalapi.StopMassZoneScan()
}

// GetMassZoneScanStatus 查询全市场 MASS 预警扫描进度快照
func (s *MonitorService) GetMassZoneScanStatus() data.MassZoneScanProgress {
	return signalapi.GetMassZoneScanStatus()
}

// StartMassBacktest 启动 MASS 反转策略全市场回测（通达信数据源，日K）。
// 「凸起首日收盘买入」为固定入场，9 种卖出策略并行模拟，事件推送：
//   - massBacktestProgress：进度快照（Go 侧 300ms 节流）
//   - massBacktestEvent：单条入场事件（含各卖出策略收益率/持有天数）
//   - massBacktestResult：回测结束后的全部 策略×趋势分桶 统计
func (s *MonitorService) StartMassBacktest(req data.MassBacktestRequest) error {
	return signalapi.StartMassBacktest(req, signalapi.MassBacktestCallbacks{
		OnProgress: func(p data.MassBacktestProgress) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "massBacktestProgress", p)
			}
		},
		OnEvent: func(e signalapi.MassBacktestEvent) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "massBacktestEvent", e)
			}
		},
		OnResult: func(r signalapi.MassBacktestResult) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "massBacktestResult", r)
			}
		},
	})
}

// StopMassBacktest 停止 MASS 策略回测（异步生效）
func (s *MonitorService) StopMassBacktest() {
	signalapi.StopMassBacktest()
}

// GetMassBacktestStatus 查询 MASS 策略回测进度快照
func (s *MonitorService) GetMassBacktestStatus() data.MassBacktestProgress {
	return signalapi.GetMassBacktestStatus()
}
