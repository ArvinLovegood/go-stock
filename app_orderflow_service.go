package main

// app_orderflow_service.go — 盘后订单流日报的前端服务接口：
// 报告/历史数据日期列表、报告内容读取、某日全市场订单流历史数据查询。
// 手动执行入口 RunOrderFlowDailyJob / RunOrderFlowDailyJobForDate 见本文件与 app_system_service.go。

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go-stock/backend/agent"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// orderFlowDateRe 日期参数白名单校验：仅允许 YYYY-MM-DD，防止路径拼接注入。
var orderFlowDateRe = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func orderFlowReportsDir() string {
	return filepath.Join(db.OrderFlowDataDir(), "reports")
}

// ListOrderFlowReportDates 可查看的日期列表（降序）：
// DuckDB 已落库日期 ∪ 历史遗留报告文件（orderflow-<date>.md）。
func (s *SystemService) ListOrderFlowReportDates() []string {
	set := make(map[string]struct{})
	if entries, err := os.ReadDir(orderFlowReportsDir()); err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasPrefix(name, "orderflow-") || !strings.HasSuffix(name, ".md") {
				continue
			}
			d := strings.TrimSuffix(strings.TrimPrefix(name, "orderflow-"), ".md")
			if orderFlowDateRe.MatchString(d) {
				set[d] = struct{}{}
			}
		}
	}
	if dates, err := db.ListOrderFlowDataDates(); err == nil {
		for _, d := range dates {
			if orderFlowDateRe.MatchString(d) {
				set[d] = struct{}{}
			}
		}
	} else {
		logger.SugaredLogger.Debugf("ListOrderFlowReportDates: duckdb 日期查询失败（nocgo 或未初始化）: %v", err)
	}
	out := make([]string, 0, len(set))
	for d := range set {
		out = append(out, d)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

// GetOrderFlowReport 兼容保留：读取历史落盘的报告文件（新版报告改为前端实时计算，
// 见 GenerateOrderFlowReport；此方法仅用于查看任务时代生成的旧报告）。
func (s *SystemService) GetOrderFlowReport(date string) string {
	if !orderFlowDateRe.MatchString(date) {
		return "❌ 日期格式非法（期望 YYYY-MM-DD）"
	}
	path := filepath.Join(orderFlowReportsDir(), fmt.Sprintf("orderflow-%s.md", date))
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}

// GenerateOrderFlowReport 实时计算某交易日的机会挖掘报告（结构化数据，不落盘）：
// 基于 DuckDB 当前数据即时聚合分析，数据未完整落库时 Complete=false 由前端提示口径，
// 无数据时返回 nil；前端用 naive-ui 组件直接渲染表格与分节。
func (s *SystemService) GenerateOrderFlowReport(date string, boards []string) *models.OrderFlowDailyReport {
	return agent.BuildOrderFlowDailyReportForDate(date, boards)
}

// RunOrderFlowDailyJobForDate 按日期手动执行盘后订单流任务（采集 + 落库缓存）：
// 异步启动——同步占锁并立即把任务状态置为 Running 后返回，采集在后台执行，
// 前端通过轮询 GetOrderFlowDailyJobStatus 展示进度（避免绑定返回早于任务置位导致误判完成）。
// 返回 "" = 已启动；非空 = 未启动原因（日期非法/已有任务在执行）。
func (s *SystemService) RunOrderFlowDailyJobForDate(date string, boards []string) string {
	return agent.StartOrderFlowDailyJob(date, boards)
}

// GetOrderFlowDailyJobStatus 订单流任务实时状态（前端轮询展示执行进度）。
func (s *SystemService) GetOrderFlowDailyJobStatus() models.OrderFlowJobStatus {
	return agent.GetOrderFlowDailyJobStatus()
}

// GetOrderFlowDailyData 某交易日全市场订单流历史数据（按大单净买额降序）。
func (s *SystemService) GetOrderFlowDailyData(date string) []models.OrderFlowMarketDaily {
	if !orderFlowDateRe.MatchString(date) {
		return nil
	}
	rows, err := db.LoadOrderFlowMarketDaily(date)
	if err != nil {
		logger.SugaredLogger.Warnf("GetOrderFlowDailyData(%s) 查询失败: %v", date, err)
		return nil
	}
	return rows
}

// ListOrderFlowDailyDatesWithStatus 日期下拉数据源（降序）：
// DuckDB 已落库日期（含完成标记：区分「已落库」与「部分数据」）∪ 历史遗留报告文件日期。
func (s *SystemService) ListOrderFlowDailyDatesWithStatus() []models.OrderFlowDateInfo {
	set := make(map[string]*models.OrderFlowDateInfo)
	if infos, err := db.ListOrderFlowDataDatesWithStatus(); err == nil {
		for _, it := range infos {
			v := it
			set[v.Date] = &v
		}
	} else {
		logger.SugaredLogger.Debugf("ListOrderFlowDailyDatesWithStatus: duckdb 查询失败（nocgo 或未初始化）: %v", err)
	}
	if entries, err := os.ReadDir(orderFlowReportsDir()); err == nil {
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasPrefix(name, "orderflow-") || !strings.HasSuffix(name, ".md") {
				continue
			}
			d := strings.TrimSuffix(strings.TrimPrefix(name, "orderflow-"), ".md")
			if orderFlowDateRe.MatchString(d) {
				if _, ok := set[d]; !ok {
					set[d] = &models.OrderFlowDateInfo{Date: d, Complete: false}
				}
			}
		}
	}
	out := make([]models.OrderFlowDateInfo, 0, len(set))
	for _, v := range set {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date > out[j].Date })
	return out
}
