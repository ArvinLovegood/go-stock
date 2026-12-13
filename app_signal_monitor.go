package main

import (
	"fmt"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"go-stock/backend/logger"
)

// 后台买卖点信号监控的 Go 侧职责只有一件：把前端算出的信号落到各提醒通道。
//
// 信号计算刻意留在前端 —— 买卖点/ TEMA 转折算法只存在一份 TypeScript 实现（kline/calc.ts），
// 移植到 Go 会造成永久双份维护且必然漂移（图上箭头与监控信号对不上）。
// Go 侧负责的是前端做不到的事：按分钟唤醒（窗口最小化时 Chromium 会把前端定时器深度节流）
// 以及复用已有的系统通知 / 飞书 / 钉钉通道。

// signalMonitorTick 后台信号监控节拍：按「扫描间隔」设置唤醒前端引擎（默认 60s，可 5~600s）。
// 前端会在收到后自行判断交易时段、监控开关与监控池，Go 侧不做业务判断。
// 刻意不导出（不暴露为前端绑定）：节拍只应由 cron 驱动。
func (a *App) signalMonitorTick() {
	go runtime.EventsEmit(a.ctx, "signalMonitorTick")
}

func (a *App) restartSignalMonitorTickCron(newSec int) {
	if id, ok := a.getCronEntry("SignalMonitorTick"); ok {
		a.cron.Remove(id)
	}
	id, err := a.cron.AddFunc(fmt.Sprintf("@every %ds", newSec), func() {
		a.signalMonitorTick()
	})
	if err != nil {
		logger.SugaredLogger.Errorf("AddFunc SignalMonitorTick(%ds) error:%s", newSec, err.Error())
		return
	}
	a.setCronEntry("SignalMonitorTick", id)
	logger.SugaredLogger.Infof("信号扫描节拍已更新为 %ds", newSec)
}
