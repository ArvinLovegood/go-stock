package main

import (
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/data"
	"go-stock/backend/data/futures"
	"go-stock/backend/data/notify"
	signalapi "go-stock/backend/data/signal"
	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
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

// StartWaveTrendScan 启动全市场 WaveTrend(10,21,4) 极值扫描。
// 筛出最新已收盘 K 线 WT1 落在 ±level 以外的股票，事件推送：
//   - waveTrendScanProgress：进度快照
//   - waveTrendScanHit：单条命中
func (s *MonitorService) StartWaveTrendScan(req data.WaveTrendScanRequest) error {
	return signalapi.StartWaveTrendScan(req, signalapi.WaveTrendScanCallbacks{
		OnProgress: func(p data.WaveTrendScanProgress) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "waveTrendScanProgress", p)
			}
		},
		OnHit: func(h signalapi.WaveTrendHit) {
			if s.app.ctx != nil {
				runtime.EventsEmit(s.app.ctx, "waveTrendScanHit", h)
			}
		},
	})
}

// StopWaveTrendScan 停止全市场 WaveTrend 极值扫描
func (s *MonitorService) StopWaveTrendScan() {
	signalapi.StopWaveTrendScan()
}

// GetWaveTrendScanStatus 查询全市场 WaveTrend 极值扫描进度快照
func (s *MonitorService) GetWaveTrendScanStatus() data.WaveTrendScanProgress {
	return signalapi.GetWaveTrendScanStatus()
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

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetStockChanges(changeTypes []int, pageIndex, pageSize int) *data.StockChangesResponse {
	return stockapi.NewStockChangesApi().GetStockChanges(changeTypes, pageIndex, pageSize)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetAllStockChangesWithPaging(pageSize int) *data.StockChangesResponse {
	all := stockapi.NewStockChangesApi().GetAllStockChangesWithPaging(pageSize)
	historyService := stockapi.NewStockChangeHistoryService()
	_, _ = historyService.SaveStockChangesWithDedup(all.Data)
	return all
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetStockChangeHistory(query models.StockChangeHistoryQuery) *models.StockChangeHistoryPageData {
	result, err := stockapi.NewStockChangeHistoryService().GetHistoryList(query)
	if err != nil {
		return &models.StockChangeHistoryPageData{}
	}
	return result
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) SaveStockChangesToHistory(changeTypes []int) string {
	api := stockapi.NewStockChangesApi()
	result := api.GetStockChanges(changeTypes, 0, 500)
	if result == nil || len(result.Data) == 0 {
		return "没有获取到异动数据"
	}

	err := stockapi.NewStockChangeHistoryService().SaveStockChanges(result.Data)
	if err != nil {
		return "保存失败: " + err.Error()
	}
	return fmt.Sprintf("成功保存 %d 条异动数据", len(result.Data))
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) DeleteStockChangeHistory(days int) string {
	err := stockapi.NewStockChangeHistoryService().DeleteOldData(days)
	if err != nil {
		return "删除失败: " + err.Error()
	}
	return fmt.Sprintf("已删除 %d 天前的历史数据", days)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetDailyChangeStats(days int) []data.DailyChangeStats {
	result, err := stockapi.NewStockChangeHistoryService().GetDailyChangeStats(days)
	if err != nil {
		return []data.DailyChangeStats{}
	}
	return result
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetChangeTypeDailyStats(days int) []data.ChangeTypeDailyStats {
	result, err := stockapi.NewStockChangeHistoryService().GetChangeTypeDailyStats(days)
	if err != nil {
		return []data.ChangeTypeDailyStats{}
	}
	return result
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetChangeRank(days int, topN int) *data.ChangeRankResult {
	result, err := stockapi.NewStockChangeHistoryService().GetChangeRank(days, topN)
	if err != nil {
		return &data.ChangeRankResult{}
	}
	return result
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetDailyDimensionStats(dimension string, name string, days int) []data.DailyDimensionStats {
	result, err := stockapi.NewStockChangeHistoryService().GetDailyDimensionStats(dimension, name, days)
	if err != nil {
		return []data.DailyDimensionStats{}
	}
	return result
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetTypeStatsByDate(date string) []data.TypeCountStats {
	result, err := stockapi.NewStockChangeHistoryService().GetTypeStatsByDate(date)
	if err != nil {
		return []data.TypeCountStats{}
	}
	return result
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
// GetSignalScanInterval 信号扫描节拍间隔（秒）。前端启动时用它迁移旧版全局设置，并按三套监控
// 各自扫描周期的最小值回写（Go tick 只按最小周期唤醒，各实例在前端自行节流）。
// SetSignalScanInterval 设置信号扫描节拍间隔（1~600 秒）：落库、热更新 Go cron 并通知前端
// 重排兜底定时器，无需重启应用。由前端引擎在三套监控的扫描周期变化后按最小值调用。
// 返回空串表示成功，否则为错误信息。
// restartSignalMonitorTickCron 按 newSec 秒重注册信号监控节拍 cron（先移除旧任务再加新任务）。
func (s *MonitorService) GetSignalScanInterval() int {
	return data.GetSignalScanIntervalSec()
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) SetSignalScanInterval(sec int) string {
	if sec < 1 || sec > 600 {
		return "扫描间隔仅支持 1~600 秒"
	}
	if err := data.SetSignalScanIntervalSec(sec); err != nil {
		logger.SugaredLogger.Errorf("SetSignalScanInterval error:%s", err.Error())
		return err.Error()
	}
	s.app.restartSignalMonitorTickCron(sec)
	go runtime.EventsEmit(s.app.ctx, "signalScanIntervalChanged", sec)
	return ""
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) NotifySignal(title, content, plain string, channels []string) string {
	if strings.TrimSpace(title) == "" {
		return "empty title"
	}
	useAll := len(channels) == 0
	send := func(ch string) bool {
		if useAll {
			return true
		}
		for _, c := range channels {
			if c == ch {
				return true
			}
		}
		return false
	}

	toastText := orDefault(plain, title)

	if send(NotifyChannelApp) {
		go notify.NewAlertWindowsApi("go-stock买卖点信号", title, toastText, "").SendNotification()
		go runtime.EventsEmit(s.app.ctx, "newsPush", map[string]any{
			"time":    title,
			"isRed":   true,
			"source":  "go-stock",
			"content": toastText,
		})
	}
	if send(NotifyChannelFeishu) {
		go notify.NewFeishuAPI().SendToFeishu(title, content)
	}
	if send(NotifyChannelDingDing) {
		go notify.NewDingDingAPI().SendToDingDing(title, content)
	}
	return "ok"
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) SaveSignalRecords(items []models.SignalRecord) string {
	news, err := signalapi.NewSignalRecordService().SaveSignalRecords(items)
	if err != nil {
		logger.SugaredLogger.Errorf("SaveSignalRecords error:%s", err.Error())
		return err.Error()
	}
	if len(news) > 0 && !CustomBuild {
		futures.DispatchOKXSignalTrades(news)
		futures.DispatchBinanceSignalTrades(news)
	}
	return ""
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetSignalRecordPage(query models.SignalRecordQuery) models.SignalRecordPageData {
	page, err := signalapi.NewSignalRecordService().GetSignalRecordPage(query)
	if err != nil {
		logger.SugaredLogger.Errorf("GetSignalRecordPage error:%s", err.Error())
		return models.SignalRecordPageData{List: []models.SignalRecord{}}
	}
	return *page
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
// NotifySignal 信号提醒推送出口。
// title 通知标题；content 为 markdown（飞书/钉钉）；plain 为纯文本（系统通知气泡与前端横幅，markdown 在系统通知里会显示成裸符号）。
// channels 取 app/feishu/dingding，为空表示全部渠道，语义与「每日操作计划预警」保持一致。
// SaveSignalRecords 信号流水落库（SQLite）。
// 返回空串表示成功，否则是错误信息；前端不阻塞等待，落库失败不影响提醒本身。
// 落库成功后，本次真正新增的信号会进入 OKX 信号自动交易调度（模拟盘，开关在设置页）；
// 定制版本（-tags custom）不含 OKX 功能，跳过该调度。
// GetSignalRecordPage 分页查询信号流水（支持代码/名称关键词与命中时刻区间）。
// 查询条件由前端组装，Go 侧只做条件拼装与分页。
// ClearSignalRecords 清空信号流水。source=crypto/stock 时只清对应来源（股票监控与
// OKX 加密监控两套引擎各自的清空互不影响），空串清全部。
// GetSignalStats 统计区间内按买卖点信号操作下来的收益与胜率（整体 + 按股票）。
// 区间由前端按「今日」算好（K 线时间的 Unix 秒），Go 侧只做配对与汇总。
// GetSignalTradePage 分页查询 OKX 信号模拟交易流水（面板「模拟交易」页签）。
// 定制版本（-tags custom）不含 OKX 功能，前端不展示该页签，这里直接返回空页。
// ClearSignalTradeRecords 清空 OKX 信号自动交易流水；env 为「模拟盘」/「实盘」时只清该环境。
// 定制版本（-tags custom）不含 OKX 功能，直接返回成功（无可清数据）。
func (s *MonitorService) ClearSignalRecords(source string, env string) string {
	if err := signalapi.NewSignalRecordService().ClearSignalRecords(source, env); err != nil {
		logger.SugaredLogger.Errorf("ClearSignalRecords error:%s", err.Error())
		return err.Error()
	}
	return ""
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetSignalStats(query models.SignalStatQuery) models.SignalStatResult {
	res, err := signalapi.NewSignalRecordService().GetSignalStats(query)
	if err != nil {
		logger.SugaredLogger.Errorf("GetSignalStats error:%s", err.Error())
		return models.SignalStatResult{Stocks: []models.SignalStatItem{}}
	}
	return *res
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) GetSignalTradePage(query models.SignalTradeQuery) models.SignalTradePageData {
	if CustomBuild {
		return models.SignalTradePageData{List: []models.SignalTradeRecord{}}
	}
	page, err := futures.NewOKXSignalTradeService().GetSignalTradePage(query)
	if err != nil {
		logger.SugaredLogger.Errorf("GetSignalTradePage error:%s", err.Error())
		return models.SignalTradePageData{List: []models.SignalTradeRecord{}}
	}
	return *page
}

// 拆分自 app_signal_monitor.go（方法体逐字保留，接收者 a 换成 s）
func (s *MonitorService) ClearSignalTradeRecords(env, venue string) string {
	if CustomBuild {
		return ""
	}
	if err := futures.NewOKXSignalTradeService().ClearSignalTradeRecords(env, venue); err != nil {
		logger.SugaredLogger.Errorf("ClearSignalTradeRecords error:%s", err.Error())
		return err.Error()
	}
	return ""
}
