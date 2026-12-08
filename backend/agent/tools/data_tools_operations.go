package tools

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/tidwall/gjson"
	"go-stock/backend/data"
	fundapi "go-stock/backend/data/fund"
	newsapi "go-stock/backend/data/news"
	signalapi "go-stock/backend/data/signal"
	stockapi "go-stock/backend/data/stock"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/db"
	"go-stock/backend/models"
	"go-stock/backend/util"
)

// getOperationsTools 返回操作组：自选分组与概念管理、操作计划、交易记录、提示词模板、通达信 MAC/ICFQS。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getOperationsTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"SetTradingPrice",
		"设置股票的预警价位线（开仓价、止盈价、止损价），用于设置股票的买入价格和风险控制参数",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如 000001.SZ、600000.SH",
				Required: true,
			},
			"entryPrice": {
				Type:     "number",
				Desc:     "开仓价/买入价（目标买入价格），0 表示不设置",
				Required: true,
			},
			"takeProfitPrice": {
				Type:     "number",
				Desc:     "止盈价（预期卖出价格），0 表示不设置",
				Required: true,
			},
			"stopLossPrice": {
				Type:     "number",
				Desc:     "止损价（亏损止损价格），0 表示不设置",
				Required: true,
			},
			"costPrice": {
				Type:     "number",
				Desc:     "成本价（持仓成本价格），0 表示不设置",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			entryPrice := gjson.Get(args, "entryPrice").Float()
			takeProfitPrice := gjson.Get(args, "takeProfitPrice").Float()
			stopLossPrice := gjson.Get(args, "stopLossPrice").Float()
			costPrice := gjson.Get(args, "costPrice").Float()
			result := stockapi.NewStockDataApi().SetTradingPrice(entryPrice, takeProfitPrice, stopLossPrice, costPrice, stockCode)
			if result == "设置成功" {
				return fmt.Sprintf("✅ 价位线设置成功！\n\n📈 %s\n💰 开仓价：%.2f\n🎯 止盈价：%.2f\n🛑 止损价：%.2f\n💵 成本价：%.2f", stockCode, entryPrice, takeProfitPrice, stopLossPrice, costPrice), nil
			}
			return "❌ 价位线设置失败：" + result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"AddDailyOperationPlan",
		"创建每日操作计划：将 AI 生成的操作方案结构化保存，支持多情景方案、操作纪律、盘中量化预警（触发价/止损/目标价区间）和多渠道通知（软件内/飞书/钉钉）",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如 603986.SH、000001.SZ、00700.HK",
				Required: true,
			},
			"stockName": {
				Type:     "string",
				Desc:     "股票名称，如 兆易创新",
				Required: true,
			},
			"planDate": {
				Type: "string",
				Desc: "计划日期，格式 YYYY-MM-DD，如 2026-07-23。不传默认今天",
			},
			"overallJudgment": {
				Type: "string",
				Desc: "整体研判：对该股今日走势的综合判断",
			},
			"scenarios": {
				Type: "string",
				Desc: `情景方案 JSON 数组字符串。每个对象包含：` +
					`title(情景标题,如"情景一：低开反弹")、condition(触发条件描述)、` +
					`actionType(操作类型:buy买入/sell卖出/watch观望,默认buy)、action(具体操作描述)、` +
					`position(仓位建议,如"半仓")、buyPriceRange(买入价区间,如"85.00-86.00")、` +
					`stopLossPrice(止损价描述)、target1(第一目标价描述)、target2(第二目标价描述)、` +
					`strategy(策略说明)、isBest(是否最优方案,布尔值)、` +
					`triggerPriceMin(触发价下限,数字)、triggerPriceMax(触发价上限,数字)、` +
					`stopLossPriceNum(止损价,数字)、target1Min(目标1下限,数字)、target1Max(目标1上限,数字)、` +
					`target2Min(目标2下限,数字)、target2Max(目标2上限,数字)。` +
					`示例：[{"title":"情景一","condition":"低开","actionType":"buy","action":"逢低买入","position":"半仓","buyPriceRange":"85-86","stopLossPrice":"83","target1":"89","target2":"92","triggerPriceMin":85,"triggerPriceMax":86,"stopLossPriceNum":83,"target1Min":89,"target1Max":90,"target2Min":91,"target2Max":92,"isBest":true}]`,
				Required: true,
			},
			"discipline": {
				Type: "string",
				Desc: `操作纪律 JSON 数组字符串。每个对象包含：principle(原则,如"严格止损")、detail(详细说明)。` +
					`示例：[{"principle":"严格止损","detail":"跌破止损价无条件卖出"}]`,
			},
			"summary": {
				Type: "string",
				Desc: "操作总结",
			},
			"riskWarning": {
				Type: "string",
				Desc: "风险提示。不传将使用默认文案",
			},
			"enableAlert": {
				Type: "boolean",
				Desc: "是否开启盘中预警，默认 true。开启后盘中触及触发价/止损/目标价将发送通知",
			},
			"notifyChannels": {
				Type: "string",
				Desc: `通知渠道 JSON 数组字符串，可选值：app(软件内提醒)、feishu(飞书)、dingding(钉钉)。` +
					`默认 ["app","feishu","dingding"]。示例：["app","feishu"]`,
			},
		},
		func(args string) (string, error) {
			stockCode := strings.TrimSpace(gjson.Get(args, "stockCode").String())
			stockName := strings.TrimSpace(gjson.Get(args, "stockName").String())
			if stockCode == "" || stockName == "" {
				return "❌ 参数 stockCode 和 stockName 不能为空。", nil
			}
			planDate := strings.TrimSpace(gjson.Get(args, "planDate").String())
			if planDate == "" {
				planDate = time.Now().Format("2006-01-02")
			}
			scenarios := toolsapi.ParseScenariosFromArgs(args)
			if len(scenarios) == 0 {
				return "❌ 参数 scenarios 不能为空，至少需要一个情景方案。", nil
			}
			scenariosJSON, _ := json.Marshal(scenarios)
			discipline := toolsapi.ParseDisciplineFromArgs(args)
			disciplineJSON, _ := json.Marshal(discipline)
			enableAlert := true
			if gjson.Get(args, "enableAlert").Exists() {
				enableAlert = gjson.Get(args, "enableAlert").Bool()
			}
			channels := toolsapi.ParseNotifyChannelsFromArgs(args)
			channelsJSON, _ := json.Marshal(channels)
			riskWarning := strings.TrimSpace(gjson.Get(args, "riskWarning").String())
			if riskWarning == "" {
				riskWarning = "该股近期波动较大，日内振幅可能较高，属于高波动品种。以上分析基于公开数据，不构成投资建议。投资有风险，入市需谨慎。请根据自身风险承受能力理性决策。"
			}
			planEndDate := strings.TrimSpace(gjson.Get(args, "planEndDate").String())
			plan := models.DailyOperationPlan{
				PlanDate:        planDate,
				PlanEndDate:     planEndDate,
				StockCode:       stockCode,
				StockName:       stockName,
				OverallJudgment: gjson.Get(args, "overallJudgment").String(),
				Scenarios:       string(scenariosJSON),
				Discipline:      string(disciplineJSON),
				Summary:         gjson.Get(args, "summary").String(),
				RiskWarning:     riskWarning,
				Status:          "pending",
				EnableAlert:     enableAlert,
				NotifyChannels:  string(channelsJSON),
			}
			result := signalapi.NewDailyOperationPlanApi().SaveDailyOperationPlan(plan)
			var lines []string
			if strings.Contains(result, "成功") {
				lines = append(lines, fmt.Sprintf("✅ %s(%s) 操作计划已创建，计划日期 %s", stockName, stockCode, planDate))
				lines = append(lines, fmt.Sprintf("📋 共 %d 个情景方案", len(scenarios)))
				if len(discipline) > 0 {
					lines = append(lines, fmt.Sprintf("📌 共 %d 条操作纪律", len(discipline)))
				}
				if enableAlert {
					lines = append(lines, fmt.Sprintf("🔔 已开启盘中预警，通知渠道：%s", strings.Join(toolsapi.ChannelLabels(channels), "、")))
				} else {
					lines = append(lines, "🔕 未开启盘中预警")
				}
				lines = append(lines, "👉 可在「研究中心 → 每日操作计划」页面查看详情")
			} else {
				lines = append(lines, fmt.Sprintf("❌ 创建失败：%s", result))
			}
			return strings.Join(lines, "\n"), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetDailyOperationPlanList",
		"查询每日操作计划列表，返回 Markdown 格式的计划详情（含情景方案、量化价位、操作纪律等），供分析。支持按股票代码/名称/日期/状态筛选。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type: "string",
				Desc: "可选，按股票代码模糊筛选，如 603986",
			},
			"stockName": {
				Type: "string",
				Desc: "可选，按股票名称模糊筛选，如 兆易创新",
			},
			"planDate": {
				Type: "string",
				Desc: "可选，按计划日期筛选，格式 YYYY-MM-DD，如 2026-07-23",
			},
			"status": {
				Type: "string",
				Desc: "可选，按状态筛选：pending=待执行，executing=执行中，done=已完成，cancelled=已取消",
			},
			"page": {
				Type: "integer",
				Desc: "页码，默认 1",
			},
			"pageSize": {
				Type: "integer",
				Desc: "每页条数，默认 20，最大 100",
			},
		},
		func(args string) (string, error) {
			query := toolsapi.BuildPlanQuery(args)
			result, err := signalapi.NewDailyOperationPlanApi().GetDailyOperationPlanList(query)
			if err != nil {
				return "❌ 查询失败: " + err.Error(), nil
			}
			return toolsapi.RenderPlanListToMarkdown(result), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"UpdateDailyOperationPlan",
		"编辑修改已有操作计划（部分更新，仅更新传入的字段，未传入字段保持原值）。需要先通过 GetDailyOperationPlanList 获取计划 ID。",
		map[string]*schema.ParameterInfo{
			"planId": {
				Type:     "integer",
				Desc:     "要编辑的操作计划 ID（必填）",
				Required: true,
			},
			"stockCode": {
				Type: "string",
				Desc: "股票代码（可选，不传保持原值）",
			},
			"stockName": {
				Type: "string",
				Desc: "股票名称（可选，不传保持原值）",
			},
			"planDate": {
				Type: "string",
				Desc: "计划日期 YYYY-MM-DD（可选，不传保持原值）",
			},
			"overallJudgment": {
				Type: "string",
				Desc: "总体判断（可选，传入则覆盖）",
			},
			"scenarios": {
				Type: "string",
				Desc: `情景方案 JSON 数组字符串（可选，传入则整体覆盖）。结构同 AddDailyOperationPlan 的 scenarios。` +
					`示例：[{"title":"情景一","condition":"低开","actionType":"buy","action":"逢低买入","position":"半仓","buyPriceRange":"85-86","stopLossPrice":"83","target1":"89","target2":"92","triggerPriceMin":85,"triggerPriceMax":86,"stopLossPriceNum":83,"target1Min":89,"target1Max":90,"target2Min":91,"target2Max":92,"isBest":true}]`,
			},
			"discipline": {
				Type: "string",
				Desc: `操作纪律 JSON 数组字符串（可选，传入则整体覆盖）。示例：[{"principle":"严格止损","detail":"跌破止损价无条件卖出"}]`,
			},
			"summary": {
				Type: "string",
				Desc: "操作总结（可选）",
			},
			"riskWarning": {
				Type: "string",
				Desc: "风险提示（可选）",
			},
			"status": {
				Type: "string",
				Desc: "状态（可选）：pending/executing/done/cancelled",
			},
			"enableAlert": {
				Type: "boolean",
				Desc: "是否开启盘中预警（可选）",
			},
			"notifyChannels": {
				Type: "string",
				Desc: `通知渠道 JSON 数组字符串（可选）：app/feishu/dingding。示例：["app","feishu"]`,
			},
		},
		func(args string) (string, error) {
			planID := uint(gjson.Get(args, "planId").Int())
			if planID == 0 {
				return "❌ 参数 planId 不能为空。可先调用 GetDailyOperationPlanList 查询计划列表获取 ID。", nil
			}
			existing, err := signalapi.NewDailyOperationPlanApi().GetDailyOperationPlanByID(planID)
			if err != nil || existing.ID == 0 {
				return fmt.Sprintf("❌ 计划 ID %d 不存在", planID), nil
			}
			updated := *existing
			if v := strings.TrimSpace(gjson.Get(args, "stockCode").String()); v != "" {
				updated.StockCode = v
			}
			if v := strings.TrimSpace(gjson.Get(args, "stockName").String()); v != "" {
				updated.StockName = v
			}
			if v := strings.TrimSpace(gjson.Get(args, "planDate").String()); v != "" {
				updated.PlanDate = v
			}
			if v := strings.TrimSpace(gjson.Get(args, "planEndDate").String()); v != "" {
				updated.PlanEndDate = v
			}
			if gjson.Get(args, "overallJudgment").Exists() {
				updated.OverallJudgment = gjson.Get(args, "overallJudgment").String()
			}
			if gjson.Get(args, "summary").Exists() {
				updated.Summary = gjson.Get(args, "summary").String()
			}
			if gjson.Get(args, "riskWarning").Exists() {
				updated.RiskWarning = gjson.Get(args, "riskWarning").String()
			}
			if v := strings.TrimSpace(gjson.Get(args, "status").String()); v != "" {
				updated.Status = v
			}
			if gjson.Get(args, "scenarios").Exists() {
				scenarios := toolsapi.ParseScenariosFromArgs(args)
				if len(scenarios) > 0 {
					scenariosJSON, _ := json.Marshal(scenarios)
					updated.Scenarios = string(scenariosJSON)
				}
			}
			if gjson.Get(args, "discipline").Exists() {
				discipline := toolsapi.ParseDisciplineFromArgs(args)
				disciplineJSON, _ := json.Marshal(discipline)
				updated.Discipline = string(disciplineJSON)
			}
			if gjson.Get(args, "enableAlert").Exists() {
				updated.EnableAlert = gjson.Get(args, "enableAlert").Bool()
			}
			if gjson.Get(args, "notifyChannels").Exists() {
				channels := toolsapi.ParseNotifyChannelsFromArgs(args)
				channelsJSON, _ := json.Marshal(channels)
				updated.NotifyChannels = string(channelsJSON)
			}
			result := signalapi.NewDailyOperationPlanApi().SaveDailyOperationPlan(updated)
			if strings.Contains(result, "成功") {
				return fmt.Sprintf("✅ %s(%s) 操作计划已更新\n📋 计划ID：%d，计划日期：%s\n👉 可在「研究中心 → 每日操作计划」页面查看详情",
					updated.StockName, updated.StockCode, planID, updated.PlanDate), nil
			}
			return "❌ 更新失败：" + result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"UpdateDailyOperationPlanStatus",
		"快速更新操作计划状态。需要计划 ID 和新状态值。",
		map[string]*schema.ParameterInfo{
			"planId": {
				Type:     "integer",
				Desc:     "操作计划 ID",
				Required: true,
			},
			"status": {
				Type:     "string",
				Desc:     "新状态：pending=待执行，executing=执行中，done=已完成，cancelled=已取消",
				Required: true,
			},
		},
		func(args string) (string, error) {
			planID := uint(gjson.Get(args, "planId").Int())
			status := strings.TrimSpace(gjson.Get(args, "status").String())
			if planID == 0 {
				return "❌ 参数 planId 不能为空。", nil
			}
			validStatus := map[string]bool{"pending": true, "executing": true, "done": true, "cancelled": true}
			if !validStatus[status] {
				return "❌ 参数 status 无效，可选值：pending(待执行)、executing(执行中)、done(已完成)、cancelled(已取消)", nil
			}
			existing, err := signalapi.NewDailyOperationPlanApi().GetDailyOperationPlanByID(planID)
			if err != nil || existing.ID == 0 {
				return fmt.Sprintf("❌ 计划 ID %d 不存在", planID), nil
			}
			if err := signalapi.NewDailyOperationPlanApi().UpdateDailyOperationPlanStatus(planID, status); err != nil {
				return "❌ 状态更新失败: " + err.Error(), nil
			}
			return fmt.Sprintf("✅ %s(%s) 操作计划状态已更新", existing.StockName, existing.StockCode), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchFund",
		"搜索基金信息，支持按基金代码或名称模糊搜索",
		map[string]*schema.ParameterInfo{
			"keyword": {
				Type:     "string",
				Desc:     "搜索关键词（基金代码或名称）",
				Required: true,
			},
		},
		func(args string) (string, error) {
			keyword := gjson.Get(args, "keyword").String()
			if keyword == "" {
				return "请输入搜索关键词", nil
			}
			funds := fundapi.NewFundApi().GetFundList(keyword)
			if len(funds) == 0 {
				return "未找到相关基金，请检查关键词是否正确", nil
			}
			type fundRow struct {
				Code        string   `md:"基金代码"`
				Name        string   `md:"基金名称"`
				Type        string   `md:"基金类型"`
				Manager     string   `md:"基金经理"`
				NetGrowth1  *float64 `md:"近1月涨幅"`
				NetGrowth3  *float64 `md:"近3月涨幅"`
				NetGrowth6  *float64 `md:"近6月涨幅"`
				NetGrowth12 *float64 `md:"近1年涨幅"`
			}
			var rows []fundRow
			for _, f := range funds {
				rows = append(rows, fundRow{
					Code:        f.Code,
					Name:        f.Name,
					Type:        f.Type,
					Manager:     f.Manager,
					NetGrowth1:  f.NetGrowth1,
					NetGrowth3:  f.NetGrowth3,
					NetGrowth6:  f.NetGrowth6,
					NetGrowth12: f.NetGrowth12,
				})
			}
			return util.MarkdownTableWithTitle("基金搜索结果", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetFundInfo",
		"获取基金详细信息，包括净值、涨跌幅、评级等",
		map[string]*schema.ParameterInfo{
			"fundCode": {
				Type:     "string",
				Desc:     "基金代码，如 000001",
				Required: true,
			},
		},
		func(args string) (string, error) {
			fundCode := gjson.Get(args, "fundCode").String()
			if fundCode == "" {
				return "请输入基金代码", nil
			}
			fund, err := fundapi.NewFundApi().CrawlFundBasic(fundCode)
			if err != nil || fund.Code == "" {
				return "未找到该基金信息，请检查基金代码是否正确", nil
			}
			type fundDetailRow struct {
				Code           string   `md:"基金代码"`
				Name           string   `md:"基金名称"`
				FullName       string   `md:"基金全称"`
				Type           string   `md:"基金类型"`
				Establishment  string   `md:"成立日期"`
				Scale          string   `md:"最新规模(亿)"`
				Company        string   `md:"基金管理人"`
				Manager        string   `md:"基金经理"`
				Rating         string   `md:"基金评级"`
				TrackingTarget string   `md:"跟踪标的"`
				NetUnitValue   *float64 `md:"单位净值"`
				NetAccumulated *float64 `md:"累计净值"`
				NetGrowth1     *float64 `md:"近1月涨幅(%)"`
				NetGrowth3     *float64 `md:"近3月涨幅(%)"`
				NetGrowth6     *float64 `md:"近6月涨幅(%)"`
				NetGrowth12    *float64 `md:"近1年涨幅(%)"`
				NetGrowthYTD   *float64 `md:"今年来涨幅(%)"`
			}
			row := fundDetailRow{
				Code:           fund.Code,
				Name:           fund.Name,
				FullName:       fund.FullName,
				Type:           fund.Type,
				Establishment:  fund.Establishment,
				Scale:          fund.Scale,
				Company:        fund.Company,
				Manager:        fund.Manager,
				Rating:         fund.Rating,
				TrackingTarget: fund.TrackingTarget,
				NetUnitValue:   fund.NetUnitValue,
				NetAccumulated: fund.NetAccumulated,
				NetGrowth1:     fund.NetGrowth1,
				NetGrowth3:     fund.NetGrowth3,
				NetGrowth6:     fund.NetGrowth6,
				NetGrowth12:    fund.NetGrowth12,
				NetGrowthYTD:   fund.NetGrowthYTD,
			}
			return util.MarkdownTableWithTitle(fund.Name+" ("+fund.Code+") 基金详细信息", row), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetFundKLine",
		"获取基金K线数据，支持多周期(日K/周K/月K/年K等)。场内基金(ETF/LOF)使用4层数据源fallback，场外基金从东方财富历史净值接口获取",
		map[string]*schema.ParameterInfo{
			"fundCode": {
				Type:     "string",
				Desc:     "基金代码，如 510050(场内ETF)、000001(场外基金)",
				Required: true,
			},
			"klt": {
				Type:     "string",
				Desc:     "K线周期: 101=日K, 102=周K, 103=月K, 104=年K",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "返回数据条数，默认100",
				Required: false,
			},
		},
		func(args string) (string, error) {
			fundCode := gjson.Get(args, "fundCode").String()
			klt := gjson.Get(args, "klt").String()
			limit := gjson.Get(args, "limit").Int()
			if fundCode == "" {
				return "请输入基金代码", nil
			}
			if klt == "" {
				klt = "101"
			}
			if limit <= 0 {
				limit = 100
			}
			result := fundapi.NewFundKLineApi().GetFundKLine(fundCode, klt, int(limit))
			if result == nil || result.Data == nil || len(*result.Data) == 0 {
				return "未获取到该基金的K线数据", nil
			}
			type klineRow struct {
				Day           string `md:"日期"`
				Open          string `md:"开盘价"`
				Close         string `md:"收盘价"`
				High          string `md:"最高价"`
				Low           string `md:"最低价"`
				Volume        string `md:"成交量"`
				ChangePercent string `md:"涨跌幅(%)"`
			}
			var rows []klineRow
			klineData := *result.Data
			startIdx := 0
			if len(klineData) > 20 {
				startIdx = len(klineData) - 20
			}
			for i := startIdx; i < len(klineData); i++ {
				item := klineData[i]
				rows = append(rows, klineRow{
					Day:           item.Day,
					Open:          item.Open,
					Close:         item.Close,
					High:          item.High,
					Low:           item.Low,
					Volume:        item.Volume,
					ChangePercent: item.ChangePercent,
				})
			}
			source := result.Source
			if source == "" {
				source = "未知"
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("基金 %s K线数据(最近20条, 来源:%s, 总%d条)", fundCode, source, len(klineData)), rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetFundHistoryNetValue",
		"获取基金历史净值数据。场外基金从东方财富API获取，场内基金(ETF/LOF)从K线收盘价换算",
		map[string]*schema.ParameterInfo{
			"fundCode": {
				Type:     "string",
				Desc:     "基金代码，如 000001",
				Required: true,
			},
			"pageIndex": {
				Type:     "integer",
				Desc:     "页码，默认1",
				Required: false,
			},
			"pageSize": {
				Type:     "integer",
				Desc:     "每页条数，默认20",
				Required: false,
			},
			"startDate": {
				Type:     "string",
				Desc:     "开始日期，格式 YYYY-MM-DD",
				Required: false,
			},
			"endDate": {
				Type:     "string",
				Desc:     "结束日期，格式 YYYY-MM-DD",
				Required: false,
			},
		},
		func(args string) (string, error) {
			fundCode := gjson.Get(args, "fundCode").String()
			pageIndex := gjson.Get(args, "pageIndex").Int()
			pageSize := gjson.Get(args, "pageSize").Int()
			startDate := gjson.Get(args, "startDate").String()
			endDate := gjson.Get(args, "endDate").String()
			if fundCode == "" {
				return "请输入基金代码", nil
			}
			if pageIndex <= 0 {
				pageIndex = 1
			}
			if pageSize <= 0 {
				pageSize = 20
			}
			values, err := fundapi.NewFundApi().GetFundHistoryNetValue(fundCode, int(pageIndex), int(pageSize), startDate, endDate)
			if err != nil {
				return fmt.Sprintf("获取基金历史净值失败: %v", err), nil
			}
			if len(values) == 0 {
				return "未获取到该基金的历史净值数据", nil
			}
			type netValueRow struct {
				Date        string  `md:"日期"`
				NetValue    float64 `md:"单位净值"`
				AccumValue  float64 `md:"累计净值"`
				DailyGrowth float64 `md:"日增长率(%)"`
			}
			var rows []netValueRow
			for _, v := range values {
				rows = append(rows, netValueRow{
					Date:        v.Date,
					NetValue:    v.NetValue,
					AccumValue:  v.AccumValue,
					DailyGrowth: v.DailyGrowth,
				})
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("基金 %s 历史净值(第%d页, 每页%d条)", fundCode, pageIndex, pageSize), rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetFundTop10Holdings",
		"获取基金前十大重仓持股信息，包括股票代码、名称、持仓占比、实时股价和涨跌幅",
		map[string]*schema.ParameterInfo{
			"fundCode": {
				Type:     "string",
				Desc:     "基金代码，如 000001",
				Required: true,
			},
		},
		func(args string) (string, error) {
			fundCode := gjson.Get(args, "fundCode").String()
			if fundCode == "" {
				return "请输入基金代码", nil
			}
			holdings, err := fundapi.NewFundApi().GetFundTop10Holdings(fundCode)
			if err != nil {
				return fmt.Sprintf("获取基金十大持仓股失败: %v", err), nil
			}
			if len(holdings) == 0 {
				return "未获取到该基金的持仓数据", nil
			}
			type holdingRow struct {
				Rank       int      `md:"排名"`
				StockCode  string   `md:"股票代码"`
				StockName  string   `md:"股票名称"`
				Market     string   `md:"市场"`
				Ratio      float64  `md:"持仓占比(%)"`
				Price      *float64 `md:"最新价"`
				ChangeRate *float64 `md:"涨跌幅(%)"`
				Quarter    string   `md:"报告期"`
			}
			var rows []holdingRow
			for _, h := range holdings {
				rows = append(rows, holdingRow{
					Rank:       h.Rank,
					StockCode:  h.StockCode,
					StockName:  h.StockName,
					Market:     h.Market,
					Ratio:      h.Ratio,
					Price:      h.Price,
					ChangeRate: h.ChangeRate,
					Quarter:    h.Quarter,
				})
			}
			quarter := holdings[0].Quarter
			if quarter == "" {
				quarter = "最新"
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("基金 %s 十大重仓股(%s)", fundCode, quarter), rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetEconomicData",
		"获取宏观经济数据，包括GDP、CPI、PPI、PMI等",
		map[string]*schema.ParameterInfo{
			"dataType": {
				Type:     "string",
				Desc:     "数据类型：gdp=国内生产总值, cpi=居民消费价格指数, ppi=工业生产者出厂价格指数, pmi=采购经理指数",
				Required: true,
			},
		},
		func(args string) (string, error) {
			dataType := gjson.Get(args, "dataType").String()
			if dataType == "" {
				return "请指定数据类型", nil
			}
			api := newsapi.NewMarketNewsApi()
			var result string
			switch dataType {
			case "gdp":
				gdp := api.GetGDP()
				if gdp == nil || len(gdp.GDPResult.Data) == 0 {
					return "暂无GDP数据", nil
				}
				type gdpRow struct {
					Time           string  `md:"时间"`
					Total          float64 `md:"国内生产总值(亿元)"`
					FirstIndustry  float64 `md:"第一产业(亿元)"`
					SecondIndustry float64 `md:"第二产业(亿元)"`
					ThirdIndustry  float64 `md:"第三产业(亿元)"`
				}
				var rows []gdpRow
				for _, d := range gdp.GDPResult.Data {
					rows = append(rows, gdpRow{
						Time:           d.TIME,
						Total:          d.DOMESTICLPRODUCTBASE / 100000000,
						FirstIndustry:  d.FIRSTPRODUCTBASE / 100000000,
						SecondIndustry: d.SECONDPRODUCTBASE / 100000000,
						ThirdIndustry:  d.THIRDPRODUCTBASE / 100000000,
					})
				}
				result = util.MarkdownTableWithTitle("国内生产总值(GDP)", rows)
			case "cpi":
				cpi := api.GetCPI()
				if cpi == nil || len(cpi.CPIResult.Data) == 0 {
					return "暂无CPI数据", nil
				}
				type cpiRow struct {
					Time         string  `md:"时间"`
					NationalBase float64 `md:"全国当月"`
					NationalSame float64 `md:"全国同比增长(%)"`
					CityBase     float64 `md:"城市当月"`
					RuralBase    float64 `md:"农村当月"`
				}
				var rows []cpiRow
				for _, d := range cpi.CPIResult.Data {
					rows = append(rows, cpiRow{
						Time:         d.TIME,
						NationalBase: d.NATIONALBASE,
						NationalSame: d.NATIONALSAME,
						CityBase:     d.CITYBASE,
						RuralBase:    d.RURALBASE,
					})
				}
				result = util.MarkdownTableWithTitle("居民消费价格指数(CPI)", rows)
			case "ppi":
				ppi := api.GetPPI()
				if ppi == nil || len(ppi.PPIResult.Data) == 0 {
					return "暂无PPI数据", nil
				}
				type ppiRow struct {
					Time  string  `md:"时间"`
					Base  float64 `md:"当月指数"`
					Same  float64 `md:"同比增长(%)"`
					Accum float64 `md:"累计指数"`
				}
				var rows []ppiRow
				for _, d := range ppi.PPIResult.Data {
					rows = append(rows, ppiRow{
						Time:  d.TIME,
						Base:  d.BASE,
						Same:  d.BASESAME,
						Accum: d.BASEACCUMULATE,
					})
				}
				result = util.MarkdownTableWithTitle("工业生产者出厂价格指数(PPI)", rows)
			case "pmi":
				pmi := api.GetPMI()
				if pmi == nil || len(pmi.PMIResult.Data) == 0 {
					return "暂无PMI数据", nil
				}
				type pmiRow struct {
					Time       string  `md:"时间"`
					MakeIndex  float64 `md:"制造业PMI"`
					MakeSame   float64 `md:"制造业同比增长(%)"`
					NMakeIndex float64 `md:"非制造业PMI"`
					NMakeSame  float64 `md:"非制造业同比增长(%)"`
				}
				var rows []pmiRow
				for _, d := range pmi.PMIResult.Data {
					rows = append(rows, pmiRow{
						Time:       d.TIME,
						MakeIndex:  d.MAKEINDEX,
						MakeSame:   d.MAKESAME,
						NMakeIndex: d.NMAKEINDEX,
						NMakeSame:  d.NMAKESAME,
					})
				}
				result = util.MarkdownTableWithTitle("采购经理指数(PMI)", rows)
			default:
				return "不支持的数据类型：" + dataType, nil
			}
			return result, nil
		},
	))

	// === 自选关注管理 ===
	// FollowStock - 关注（新增自选）一只股票，并可同时设置分组、概念标签、成本价、持仓量、止盈止损价位等。
	// 这是把股票加入自选关注列表的唯一入口；AddStockToGroup/AddStockToConcept 仅建立分组/概念关联，不会关注股票。
	tools = append(tools, NewDataToolWrapper(
		"FollowStock",
		"关注（新增自选）一只股票，并可同时设置其附加信息：分组、概念标签、成本价、持仓量、止盈止损价位等。"+
			"分组/概念不存在时自动创建，概念名称忽略大小写去重；美股代码 us 前缀会被自动归一化。"+
			"若该股票已关注，仍会继续设置附加信息（幂等）。"+
			"未传的可选参数会被跳过。这是把股票加入自选关注列表的唯一入口；AddStockToGroup 仅建立分组关联，不会关注股票。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如 000001.SZ、sh600519、00700.HK、usaapl。上海.SH、深圳.SZ、港股.HK、北交所.BJ、美股 us 前缀。",
				Required: true,
			},
			"groupNames": {
				Type: "string",
				Desc: "可选，分组名称，多个用英文逗号分隔（如 白酒,消费）。不存在则自动创建。",
			},
			"conceptNames": {
				Type: "string",
				Desc: "可选，概念标签名称，多个用英文逗号分隔（如 AI,芯片,新能源）。自动去重创建。",
			},
			"costPrice": {
				Type: "number",
				Desc: "可选，持仓成本价，大于 0 生效。",
			},
			"volume": {
				Type: "integer",
				Desc: "可选，持仓数量（股），大于 0 生效。",
			},
			"entryPrice": {
				Type: "number",
				Desc: "可选，开仓价（价位线），大于 0 生效。",
			},
			"takeProfitPrice": {
				Type: "number",
				Desc: "可选，止盈价（价位线），大于 0 生效。",
			},
			"stopLossPrice": {
				Type: "number",
				Desc: "可选，止损价（价位线），大于 0 生效。",
			},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			stockCode := strings.TrimSpace(gjson.Get(args, "stockCode").String())
			if stockCode == "" {
				return "❌ 参数 stockCode 不能为空。", nil
			}
			api := stockapi.NewStockDataApi()
			followResult := api.Follow(stockCode)
			// 关注失败（非"已经关注了"）则中止
			if followResult != "关注成功" && followResult != "已经关注了" {
				return fmt.Sprintf("❌ 关注失败：%s", followResult), nil
			}
			// 归一化 stockCode：与 Follow 内部一致（us/US → gb_+小写；其余小写）
			normalized := normalizeStockCodeEino(stockCode)
			var lines []string
			if followResult == "已经关注了" {
				lines = append(lines, fmt.Sprintf("ℹ️ %s 已经关注过，继续设置附加信息。", stockCode))
			} else {
				lines = append(lines, fmt.Sprintf("✅ 关注成功：%s", stockCode))
			}
			// 分组：按名查找/创建并关联
			groupNames := gjson.Get(args, "groupNames").String()
			if strings.TrimSpace(groupNames) != "" {
				groupApi := stockapi.NewStockGroupApi(db.Dao)
				var added []string
				for _, name := range splitNamesEino(groupNames) {
					name = strings.TrimSpace(name)
					if name == "" {
						continue
					}
					gid, err := findOrCreateGroupEino(name)
					if err != nil || gid <= 0 {
						continue
					}
					if groupApi.AddStockGroup(gid, normalized) {
						added = append(added, name)
					}
				}
				if len(added) > 0 {
					lines = append(lines, fmt.Sprintf("📂 加入分组：%s", strings.Join(added, "、")))
				}
			}
			// 概念：按名查找/去重创建并关联
			conceptNames := gjson.Get(args, "conceptNames").String()
			if strings.TrimSpace(conceptNames) != "" {
				conceptApi := stockapi.NewStockConceptApi(db.Dao)
				var added []string
				for _, name := range splitNamesEino(conceptNames) {
					name = strings.TrimSpace(name)
					if name == "" {
						continue
					}
					cid, err := findOrCreateConceptEino(name)
					if err != nil || cid <= 0 {
						continue
					}
					if conceptApi.AddStockConcept(cid, normalized) {
						added = append(added, name)
					}
				}
				if len(added) > 0 {
					lines = append(lines, fmt.Sprintf("🏷️ 加入概念：%s", strings.Join(added, "、")))
				}
			}
			// 成本价 / 持仓量
			costPrice := gjson.Get(args, "costPrice").Float()
			volume := gjson.Get(args, "volume").Int()
			if costPrice > 0 || volume > 0 {
				priceResult := api.SetCostPriceAndVolume(costPrice, volume, normalized)
				if priceResult == "设置成功" {
					lines = append(lines, fmt.Sprintf("💵 成本价：%.2f，持仓：%d 股", costPrice, volume))
				} else {
					lines = append(lines, fmt.Sprintf("⚠️ 成本/持仓设置失败：%s", priceResult))
				}
			}
			// 价位线（开仓/止盈/止损/成本）
			entryPrice := gjson.Get(args, "entryPrice").Float()
			takeProfitPrice := gjson.Get(args, "takeProfitPrice").Float()
			stopLossPrice := gjson.Get(args, "stopLossPrice").Float()
			if entryPrice > 0 || takeProfitPrice > 0 || stopLossPrice > 0 {
				tpResult := api.SetTradingPrice(entryPrice, takeProfitPrice, stopLossPrice, costPrice, normalized)
				if tpResult == "设置成功" {
					lines = append(lines, fmt.Sprintf("🎯 价位线：开仓 %.2f / 止盈 %.2f / 止损 %.2f", entryPrice, takeProfitPrice, stopLossPrice))
				} else {
					lines = append(lines, fmt.Sprintf("⚠️ 价位线设置失败：%s", tpResult))
				}
			}
			return strings.Join(lines, "\n"), nil
		},
	))

	// === 分组与概念标签管理（16 个工具）===
	// 1. GetStockGroups
	tools = append(tools, NewDataToolWrapper(
		"GetStockGroups",
		"获取所有股票分组列表，以及每个分组下的股票代码。可用于查看分组结构、确认分组ID。",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			groupApi := stockapi.NewStockGroupApi(db.Dao)
			groups := groupApi.GetGroupList()
			allStocks := groupApi.GetAllGroupStocks()
			stocksByGroup := map[int][]string{}
			for _, gs := range allStocks {
				stocksByGroup[int(gs.GroupId)] = append(stocksByGroup[int(gs.GroupId)], gs.StockCode)
			}
			if len(groups) == 0 {
				return "暂无分组", nil
			}
			type row struct {
				GroupId   int    `md:"分组ID"`
				GroupName string `md:"分组名称"`
				Sort      int    `md:"排序"`
				StockCode string `md:"股票代码"`
			}
			var rows []row
			for _, g := range groups {
				codes := stocksByGroup[int(g.ID)]
				if len(codes) == 0 {
					rows = append(rows, row{int(g.ID), g.Name, g.Sort, ""})
					continue
				}
				for _, code := range codes {
					rows = append(rows, row{int(g.ID), g.Name, g.Sort, code})
				}
			}
			return util.MarkdownTableWithTitle("股票分组列表", rows), nil
		},
	))

	// 2. CreateStockGroup
	tools = append(tools, NewDataToolWrapper(
		"CreateStockGroup",
		"创建股票分组（按名称查找/创建，已存在则幂等返回）。返回分组ID。",
		map[string]*schema.ParameterInfo{
			"groupName": {Type: "string", Desc: "分组名称", Required: true},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			name := strings.TrimSpace(gjson.Get(args, "groupName").String())
			if name == "" {
				return "❌ 参数 groupName 不能为空。", nil
			}
			groupApi := stockapi.NewStockGroupApi(db.Dao)
			lower := strings.ToLower(name)
			for _, g := range groupApi.GetGroupList() {
				if strings.ToLower(g.Name) == lower {
					return fmt.Sprintf("✅ 分组「%s」已就绪（ID: %d）", name, g.ID), nil
				}
			}
			if !groupApi.AddGroup(data.Group{Name: name, Sort: 1}) {
				return fmt.Sprintf("❌ 创建分组失败：%s", name), nil
			}
			for _, g := range groupApi.GetGroupList() {
				if strings.ToLower(g.Name) == lower {
					return fmt.Sprintf("✅ 分组「%s」已就绪（ID: %d）", name, g.ID), nil
				}
			}
			return fmt.Sprintf("❌ 创建分组后未找到：%s", name), nil
		},
	))

	// 3. UpdateStockGroup
	tools = append(tools, NewDataToolWrapper(
		"UpdateStockGroup",
		"重命名股票分组。需先获取分组ID（可用 GetStockGroups 查询）。",
		map[string]*schema.ParameterInfo{
			"groupId":   {Type: "integer", Desc: "分组ID", Required: true},
			"groupName": {Type: "string", Desc: "新的分组名称", Required: true},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			id := gjson.Get(args, "groupId").Int()
			name := strings.TrimSpace(gjson.Get(args, "groupName").String())
			if id <= 0 || name == "" {
				return "❌ 参数 groupId 和 groupName 均不能为空。", nil
			}
			if stockapi.NewStockGroupApi(db.Dao).UpdateGroup(int(id), name) {
				return fmt.Sprintf("✅ 已将分组 ID=%d 重命名为「%s」", id, name), nil
			}
			return fmt.Sprintf("⚠️ 重命名失败（可能 ID=%d 不存在）", id), nil
		},
	))

	// 4. DeleteStockGroup
	tools = append(tools, NewDataToolWrapper(
		"DeleteStockGroup",
		"删除股票分组，级联删除该分组下的股票归属关系（不会取消关注股票本身）。",
		map[string]*schema.ParameterInfo{
			"groupId": {Type: "integer", Desc: "分组ID", Required: true},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			id := gjson.Get(args, "groupId").Int()
			if id <= 0 {
				return "❌ 参数 groupId 不能为空。", nil
			}
			if stockapi.NewStockGroupApi(db.Dao).RemoveGroup(int(id)) {
				return fmt.Sprintf("✅ 已删除分组 ID=%d（其下归属已一并清除，股票未被取消关注）", id), nil
			}
			return fmt.Sprintf("⚠️ 删除分组失败（可能 ID=%d 不存在）", id), nil
		},
	))

	// 5. AddStockToGroup
	tools = append(tools, NewDataToolWrapper(
		"AddStockToGroup",
		"将一只股票加入指定分组（按分组名查找/创建，幂等）。仅建立归属关系，不会触发关注动作。美股代码 us 前缀会被自动归一化。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "股票代码，如 000001.SZ、sh600519、00700.HK、usaapl。", Required: true},
			"groupName": {Type: "string", Desc: "分组名称，不存在则自动创建。", Required: true},
		},
		func(args string) (string, error) {
			return groupConceptAddStock(args, "group")
		},
	))

	// 6. RemoveStockFromGroup
	tools = append(tools, NewDataToolWrapper(
		"RemoveStockFromGroup",
		"将一只股票从指定分组中移出（仅解除归属，不会取消关注）。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "股票代码", Required: true},
			"groupName": {Type: "string", Desc: "分组名称", Required: true},
		},
		func(args string) (string, error) {
			return groupConceptRemoveStock(args, "group")
		},
	))

	// 7. BatchMoveStocksToGroup
	tools = append(tools, NewDataToolWrapper(
		"BatchMoveStocksToGroup",
		"批量将多只股票加入同一分组（按分组名查找/创建，幂等）。美股代码 us 前缀自动归一化。",
		map[string]*schema.ParameterInfo{
			"stockCodes": {Type: "array", Desc: "股票代码列表", Required: true, ElemInfo: &schema.ParameterInfo{Type: "string"}},
			"groupName":  {Type: "string", Desc: "分组名称，不存在则自动创建", Required: true},
		},
		func(args string) (string, error) {
			return batchAddStocks(args, "group")
		},
	))

	// 8. GetStockConcepts
	tools = append(tools, NewDataToolWrapper(
		"GetStockConcepts",
		"获取概念标签列表。可选传入 stockCode 只查该股票的概念；不传则返回全部概念-股票归属。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "可选，股票代码，传入则只返回该股票的概念标签", Required: false},
		},
		func(args string) (string, error) {
			conceptApi := stockapi.NewStockConceptApi(db.Dao)
			stockCode := strings.TrimSpace(gjson.Get(args, "stockCode").String())
			type row struct {
				ConceptId   int    `md:"概念ID"`
				ConceptName string `md:"概念名称"`
				StockCode   string `md:"股票代码"`
			}
			var rows []row
			if stockCode != "" {
				normalized := normalizeStockCodeEino(stockCode)
				for _, cs := range conceptApi.GetStockConceptsByStockCode(normalized) {
					rows = append(rows, row{int(cs.ConceptId), cs.ConceptInfo.Name, cs.StockCode})
				}
			} else {
				for _, cs := range conceptApi.GetAllStockConcepts() {
					rows = append(rows, row{int(cs.ConceptId), cs.ConceptInfo.Name, cs.StockCode})
				}
			}
			if len(rows) == 0 {
				return "暂无概念标签", nil
			}
			return util.MarkdownTableWithTitle("概念标签列表", rows), nil
		},
	))

	// 9. CreateStockConcept
	tools = append(tools, NewDataToolWrapper(
		"CreateStockConcept",
		"创建概念标签（按名称查找/去重创建，已存在则幂等返回）。返回概念ID。",
		map[string]*schema.ParameterInfo{
			"conceptName": {Type: "string", Desc: "概念名称", Required: true},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			name := strings.TrimSpace(gjson.Get(args, "conceptName").String())
			if name == "" {
				return "❌ 参数 conceptName 不能为空。", nil
			}
			id, ok := findConceptByNameEino(name)
			if ok {
				return fmt.Sprintf("✅ 概念「%s」已就绪（ID: %d）", name, id), nil
			}
			conceptApi := stockapi.NewStockConceptApi(db.Dao)
			if !conceptApi.AddConcept(data.Concept{Name: name, Sort: 1}) {
				return fmt.Sprintf("❌ 创建概念失败：%s", name), nil
			}
			if id, ok := findConceptByNameEino(name); ok {
				return fmt.Sprintf("✅ 概念「%s」已就绪（ID: %d）", name, id), nil
			}
			return fmt.Sprintf("❌ 创建概念后未找到：%s", name), nil
		},
	))

	// 10. UpdateStockConcept
	tools = append(tools, NewDataToolWrapper(
		"UpdateStockConcept",
		"重命名概念标签。重名（忽略大小写）会被拒绝。需先获取概念ID（可用 GetStockConcepts 查询）。",
		map[string]*schema.ParameterInfo{
			"conceptId":   {Type: "integer", Desc: "概念ID", Required: true},
			"conceptName": {Type: "string", Desc: "新的概念名称", Required: true},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			id := gjson.Get(args, "conceptId").Int()
			name := strings.TrimSpace(gjson.Get(args, "conceptName").String())
			if id <= 0 || name == "" {
				return "❌ 参数 conceptId 和 conceptName 均不能为空。", nil
			}
			if stockapi.NewStockConceptApi(db.Dao).UpdateConcept(int(id), name) {
				return fmt.Sprintf("✅ 已将概念 ID=%d 重命名为「%s」", id, name), nil
			}
			return fmt.Sprintf("⚠️ 重命名失败（可能 ID=%d 不存在或名称已被占用）", id), nil
		},
	))

	// 11. DeleteStockConcept
	tools = append(tools, NewDataToolWrapper(
		"DeleteStockConcept",
		"删除概念标签，级联删除该概念下的所有股票归属关系。",
		map[string]*schema.ParameterInfo{
			"conceptId": {Type: "integer", Desc: "概念ID", Required: true},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			id := gjson.Get(args, "conceptId").Int()
			if id <= 0 {
				return "❌ 参数 conceptId 不能为空。", nil
			}
			if stockapi.NewStockConceptApi(db.Dao).RemoveConcept(int(id)) {
				return fmt.Sprintf("✅ 已删除概念 ID=%d（其下归属已一并清除）", id), nil
			}
			return fmt.Sprintf("⚠️ 删除概念失败（可能 ID=%d 不存在）", id), nil
		},
	))

	// 12. AddStockToConcept
	tools = append(tools, NewDataToolWrapper(
		"AddStockToConcept",
		"为一只股票打上概念标签（按概念名查找/去重创建，幂等）。不会触发关注动作。美股代码 us 前缀会被自动归一化。",
		map[string]*schema.ParameterInfo{
			"stockCode":   {Type: "string", Desc: "股票代码", Required: true},
			"conceptName": {Type: "string", Desc: "概念名称，不存在则自动去重创建", Required: true},
		},
		func(args string) (string, error) {
			return groupConceptAddStock(args, "concept")
		},
	))

	// 13. RemoveStockFromConcept
	tools = append(tools, NewDataToolWrapper(
		"RemoveStockFromConcept",
		"移除一只股票的概念标签。",
		map[string]*schema.ParameterInfo{
			"stockCode":   {Type: "string", Desc: "股票代码", Required: true},
			"conceptName": {Type: "string", Desc: "概念名称", Required: true},
		},
		func(args string) (string, error) {
			return groupConceptRemoveStock(args, "concept")
		},
	))

	// 14. BatchAddStocksToConcept
	tools = append(tools, NewDataToolWrapper(
		"BatchAddStocksToConcept",
		"批量为多只股票打上同一概念标签（按概念名查找/去重创建，幂等）。",
		map[string]*schema.ParameterInfo{
			"stockCodes":  {Type: "array", Desc: "股票代码列表", Required: true, ElemInfo: &schema.ParameterInfo{Type: "string"}},
			"conceptName": {Type: "string", Desc: "概念名称，不存在则自动去重创建", Required: true},
		},
		func(args string) (string, error) {
			return batchAddStocks(args, "concept")
		},
	))

	// 15. MergeStockConcepts
	tools = append(tools, NewDataToolWrapper(
		"MergeStockConcepts",
		"合并概念标签：将源概念下的所有股票转移到目标概念（目标不存在则创建），然后删除源概念。用于整理重复/相似的概念。",
		map[string]*schema.ParameterInfo{
			"sourceConceptName": {Type: "string", Desc: "源概念名称（将被删除）", Required: true},
			"targetConceptName": {Type: "string", Desc: "目标概念名称（将保留并接收所有股票）", Required: true},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			srcName := strings.TrimSpace(gjson.Get(args, "sourceConceptName").String())
			tgtName := strings.TrimSpace(gjson.Get(args, "targetConceptName").String())
			if srcName == "" || tgtName == "" {
				return "❌ 参数 sourceConceptName 和 targetConceptName 均不能为空。", nil
			}
			srcId, ok := findConceptByNameEino(srcName)
			if !ok {
				return fmt.Sprintf("❌ 源概念「%s」不存在", srcName), nil
			}
			if strings.ToLower(srcName) == strings.ToLower(tgtName) {
				return "ℹ️ 源概念与目标概念相同，无需合并", nil
			}
			// 创建/查找目标概念
			tgtId, tgtOk := findConceptByNameEino(tgtName)
			if !tgtOk {
				conceptApi := stockapi.NewStockConceptApi(db.Dao)
				if !conceptApi.AddConcept(data.Concept{Name: tgtName, Sort: 1}) {
					return fmt.Sprintf("❌ 创建目标概念失败：%s", tgtName), nil
				}
				tgtId, tgtOk = findConceptByNameEino(tgtName)
				if !tgtOk {
					return fmt.Sprintf("❌ 创建目标概念后未找到：%s", tgtName), nil
				}
			}
			conceptApi := stockapi.NewStockConceptApi(db.Dao)
			var codes []string
			for _, cs := range conceptApi.GetAllStockConcepts() {
				if int(cs.ConceptId) == srcId {
					codes = append(codes, cs.StockCode)
				}
			}
			moved := 0
			for _, code := range codes {
				if conceptApi.AddStockConcept(tgtId, code) {
					moved++
				}
			}
			if !conceptApi.RemoveConcept(srcId) {
				return fmt.Sprintf("⚠️ 已将 %d 只股票从「%s」转移到「%s」，但删除源概念失败：请手动删除", moved, srcName, tgtName), nil
			}
			return fmt.Sprintf("✅ 已将 %d 只股票从「%s」合并到「%s」，并删除源概念", moved, srcName, tgtName), nil
		},
	))

	// 16. ReorganizeStockGroups
	tools = append(tools, NewDataToolWrapper(
		"ReorganizeStockGroups",
		"批量重新整理多只股票的分组归属（一次操作多只股票、多个分组）。可选先清除各股票的现有分组归属再加入新分组。assignments 每项为 {stockCode, groupName}。",
		map[string]*schema.ParameterInfo{
			"assignments": {
				Type:     "array",
				Desc:     "归属分配列表，每项含 stockCode 和 groupName",
				Required: true,
				ElemInfo: &schema.ParameterInfo{
					Type: "object",
					SubParams: map[string]*schema.ParameterInfo{
						"stockCode": {Type: "string", Desc: "股票代码", Required: true},
						"groupName": {Type: "string", Desc: "分组名称，不存在则自动创建", Required: true},
					},
				},
			},
			"clearExisting": {Type: "boolean", Desc: "可选，是否先清除各股票现有的全部分组归属，默认 false", Required: false},
		},
		func(args string) (string, error) {
			defer data.EmitStockDataChanged()
			clearExisting := gjson.Get(args, "clearExisting").Bool()
			assigns := gjson.Get(args, "assignments").Array()
			if len(assigns) == 0 {
				return "❌ 参数 assignments 不能为空。", nil
			}
			groupApi := stockapi.NewStockGroupApi(db.Dao)
			var stocksByCode map[string][]int
			if clearExisting {
				stocksByCode = map[string][]int{}
				for _, gs := range groupApi.GetAllGroupStocks() {
					stocksByCode[gs.StockCode] = append(stocksByCode[gs.StockCode], int(gs.GroupId))
				}
			}
			ok, fail := 0, []string{}
			for _, a := range assigns {
				rawCode := strings.TrimSpace(a.Get("stockCode").String())
				gName := strings.TrimSpace(a.Get("groupName").String())
				if rawCode == "" || gName == "" {
					continue
				}
				normalized := normalizeStockCodeEino(rawCode)
				// 查找/创建分组
				gid, found := findGroupByNameEino(gName)
				if !found {
					if !groupApi.AddGroup(data.Group{Name: gName, Sort: 1}) {
						fail = append(fail, rawCode)
						continue
					}
					gid, found = findGroupByNameEino(gName)
					if !found {
						fail = append(fail, rawCode)
						continue
					}
				}
				if clearExisting {
					for _, oldGid := range stocksByCode[normalized] {
						if oldGid != gid {
							groupApi.RemoveStockGroup(normalized, gName, oldGid)
						}
					}
				}
				if groupApi.AddStockGroup(gid, normalized) {
					ok++
				} else {
					fail = append(fail, rawCode)
				}
			}
			clearLabel := "否"
			if clearExisting {
				clearLabel = "是"
			}
			content := fmt.Sprintf("✅ 已重整 %d/%d 只股票分组（清除旧归属：%s）", ok, len(assigns), clearLabel)
			if len(fail) > 0 {
				content += fmt.Sprintf("，失败：%s", strings.Join(fail, "、"))
			}
			return content, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetTradingRecordList",
		"查询用户交易日志（买入/卖出记录）。可按股票代码或名称关键词、买卖方向、交易日期范围筛选，并支持分页。返回包含盈亏金额、盈亏率等信息。",
		map[string]*schema.ParameterInfo{
			"keyword": {
				Type:     "string",
				Desc:     "股票代码或名称关键词（可选，模糊匹配）",
				Required: false,
			},
			"direction": {
				Type:     "string",
				Desc:     "交易方向筛选：买入 或 卖出，不传则返回全部",
				Required: false,
			},
			"startDate": {
				Type:     "string",
				Desc:     "交易时间起始日期，格式：YYYY-MM-DD（可选，含当日）",
				Required: false,
			},
			"endDate": {
				Type:     "string",
				Desc:     "交易时间结束日期，格式：YYYY-MM-DD（可选，含当日）",
				Required: false,
			},
			"page": {
				Type:     "integer",
				Desc:     "页码，默认1",
				Required: false,
			},
			"pageSize": {
				Type:     "integer",
				Desc:     "每页条数，默认20，最大50",
				Required: false,
			},
		},
		func(args string) (string, error) {
			page := int(gjson.Get(args, "page").Int())
			pageSize := int(gjson.Get(args, "pageSize").Int())
			if page <= 0 {
				page = 1
			}
			if pageSize <= 0 || pageSize > 50 {
				pageSize = 20
			}
			pageData, err := stockapi.NewStockDataApi().GetTradingRecordList(data.TradingRecordListQuery{
				Keyword:   gjson.Get(args, "keyword").String(),
				Direction: gjson.Get(args, "direction").String(),
				StartDate: gjson.Get(args, "startDate").String(),
				EndDate:   gjson.Get(args, "endDate").String(),
				Page:      page,
				PageSize:  pageSize,
			})
			if err != nil {
				return "", err
			}
			if pageData == nil || len(pageData.List) == 0 {
				return "暂无符合条件的交易日志", nil
			}
			type tradingRecordRow struct {
				TradingTime   string  `md:"交易时间"`
				StockCode     string  `md:"股票代码"`
				StockName     string  `md:"股票名称"`
				Direction     string  `md:"方向"`
				Price         float64 `md:"价格"`
				Volume        int64   `md:"数量"`
				Amount        float64 `md:"金额"`
				ProfitAmount  float64 `md:"盈亏金额"`
				ProfitPercent float64 `md:"盈亏率(%)"`
				Reason        string  `md:"交易理由"`
			}
			var rows []tradingRecordRow
			for _, item := range pageData.List {
				reason := item.Reason
				if len(reason) > 50 {
					reason = reason[:50] + "..."
				}
				rows = append(rows, tradingRecordRow{
					TradingTime:   item.TradingTime.In(time.Local).Format("2006-01-02 15:04"),
					StockCode:     item.StockCode,
					StockName:     item.StockName,
					Direction:     item.Direction,
					Price:         item.Price,
					Volume:        item.Volume,
					Amount:        item.Amount,
					ProfitAmount:  item.ProfitAmount,
					ProfitPercent: item.ProfitPercent,
					Reason:        reason,
				})
			}
			summary := fmt.Sprintf("共找到 %d 条交易日志，当前第 %d/%d 页", pageData.Total, page, pageData.TotalPages)
			return summary + "\n\n" + util.MarkdownTableWithTitle("交易日志", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetTradingRecordStatistics",
		"获取用户交易日志的统计概况，包括累计买入/卖出金额、总盈亏、收益率、当前持仓数、持仓成本与市值，以及当日盈亏与收益率。基于全部历史记录按FIFO计算，无需传参。",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			stats, err := stockapi.NewStockDataApi().GetTradingRecordStatistics()
			if err != nil {
				return "", err
			}
			if stats == nil {
				return "暂无交易日志统计数据", nil
			}
			content := fmt.Sprintf("### 交易日志统计\n\n"+
				"| 指标 | 数值 |\n|---|---|\n"+
				"| 累计买入金额(元) | %.2f |\n"+
				"| 累计卖出金额(元) | %.2f |\n"+
				"| 总盈亏(元) | %.2f |\n"+
				"| 总收益率(%%) | %.2f |\n"+
				"| 持仓股票数 | %d |\n"+
				"| 持仓成本(元) | %.2f |\n"+
				"| 当前持仓市值(元) | %.2f |\n"+
				"| 当日买入金额(元) | %.2f |\n"+
				"| 当日卖出金额(元) | %.2f |\n"+
				"| 当日已实现盈亏(元) | %.2f |\n"+
				"| 当日浮动盈亏(元) | %.2f |\n"+
				"| 当日总盈亏(元) | %.2f |\n"+
				"| 当日收益率(%%) | %.2f |\n",
				stats.TotalBuyAmount, stats.TotalSellAmount, stats.TotalProfit, stats.ProfitRate,
				stats.StockCount, stats.HoldingsAmount, stats.CurrentValue,
				stats.TodayBuyAmount, stats.TodaySellAmount, stats.TodayRealizedProfit,
				stats.TodayFloatingProfit, stats.TodayProfit, stats.TodayProfitRate)
			return content, nil
		},
	))

	return tools
}
