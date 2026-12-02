package tools

import (
	"encoding/json"
	"fmt"
	stockdata "go-stock/backend/data"
	emapi "go-stock/backend/data/eastmoney"
	iwencaiapi "go-stock/backend/data/iwencai"
	newsapi "go-stock/backend/data/news"
	stockapi "go-stock/backend/data/stock"
	toolkit "go-stock/backend/data/toolkit"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

func init() {
	RegisterToolHandler("SendDingDingMessage", handleSendDingDingMessage)
	RegisterToolHandler("SendFeishuMessage", handleSendFeishuMessage)

	RegisterToolHandler("GetDailyDimensionStats", handleGetDailyDimensionStats)
	RegisterToolHandler("GetTypeStatsByDate", handleGetTypeStatsByDate)
	RegisterToolHandler("GetUplimitPlateStocks", handleGetUplimitPlateStocks)
	RegisterToolHandler("GetHolidayYear", handleGetHolidayYear)
	RegisterToolHandler("GetHolidayBatch", handleGetHolidayBatch)

	for _, name := range []string{
		"QueryBasicInfo",
		"QueryFinance",
		"QueryIndustry",
		"QueryFutures",
		"SelectETF",
		"QueryManagement",
		"QueryStockConnect",
		"SelectFundManager",
		"SelectConvertibleBond",
		"SelectFundCompany",
		"SelectFund",
		"SelectFuturesOption",
		"SelectHKStock",
		"SelectUSStock",
		"QueryFundFinance",
		"QueryBusinessData",
	} {
		RegisterToolHandler(name, handleAgentParityIwencaiQuery)
	}

	RegisterToolHandler("SearchAnnouncement", handleSearchAnnouncement)
	RegisterToolHandler("StockEarningsReview", handleStockEarningsReview)
	RegisterToolHandler("IndustryResearch", handleIndustryResearch)
	RegisterToolHandler("TrackingReport", handleTrackingReport)
	RegisterToolHandler("FinanceDataQuery", handleFinanceDataQuery)
}

func handleSendDingDingMessage(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleSendToDingDing(o, funcArguments, ctx)
}

func handleSendFeishuMessage(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleSendToFeishu(o, funcArguments, ctx)
}

func handleAgentParityIwencaiQuery(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, ctx.FuncName, funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := int(gjson.Get(funcArguments, "page").Int())
	limit := int(gjson.Get(funcArguments, "limit").Int())
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入查询语句")
		return nil
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func handleSearchAnnouncement(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SearchAnnouncement", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入搜索关键词")
		return nil
	}
	result := iwencaiapi.NewIwencaiAPI().SearchAnnouncementToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func handleStockEarningsReview(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "StockEarningsReview", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	reportDate := gjson.Get(funcArguments, "reportDate").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入股票名称或代码")
		return nil
	}
	result := emapi.NewEmAPI().EarningsReviewToMarkdown(query, reportDate)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func handleIndustryResearch(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "IndustryResearch", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入行业关键词")
		return nil
	}
	result := emapi.NewEmAPI().IndustryResearchToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func handleTrackingReport(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "TrackingReport", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入股票名称/代码或行业关键词")
		return nil
	}
	result := emapi.NewEmAPI().TrackingReportToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func handleFinanceDataQuery(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "FinanceDataQuery", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入查询内容")
		return nil
	}
	result := emapi.NewEmAPI().FinanceDataQueryToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func handleGetDailyDimensionStats(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetDailyDimensionStats", funcArguments)
	dimension := gjson.Get(funcArguments, "dimension").String()
	name := gjson.Get(funcArguments, "name").String()
	days := int(gjson.Get(funcArguments, "days").Int())
	if dimension == "" || name == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请提供dimension和name参数")
		return nil
	}
	if days <= 0 {
		days = 30
	}
	result, err := stockapi.NewStockChangeHistoryService().GetDailyDimensionStats(dimension, name, days)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "查询失败: "+err.Error())
		return nil
	}
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetTypeStatsByDate(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTypeStatsByDate", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	if date == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请提供date参数")
		return nil
	}
	result, err := stockapi.NewStockChangeHistoryService().GetTypeStatsByDate(date)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "查询失败: "+err.Error())
		return nil
	}
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetUplimitPlateStocks(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetUplimitPlateStocks", funcArguments)
	plateName := gjson.Get(funcArguments, "plate_name").String()
	if plateName == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请提供板块名称参数 plate_name")
		return nil
	}
	date := gjson.Get(funcArguments, "date").String()
	if date == "" {
		loc, _ := time.LoadLocation("Asia/Shanghai")
		date = time.Now().In(loc).Format("2006-01-02")
	}
	dataMap, err := getUplimitDataMap(date)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, err.Error())
		return nil
	}
	result := renderUplimitPlateStocks(date, plateName, dataMap)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func handleGetHolidayYear(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetHolidayYear", funcArguments)
	year := gjson.Get(funcArguments, "year").String()
	if year == "" {
		year = time.Now().Format("2006")
	}
	apiURL := fmt.Sprintf("https://timor.tech/api/holiday/year/%s/", year)
	var result map[string]any
	resp, err := restyForHoliday().R().SetResult(&result).Get(apiURL)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "查询失败: "+err.Error())
		return nil
	}
	if resp.StatusCode() != 200 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, fmt.Sprintf("查询失败，HTTP状态码: %d", resp.StatusCode()))
		return nil
	}
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetHolidayBatch(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetHolidayBatch", funcArguments)
	datesStr := gjson.Get(funcArguments, "dates").String()
	if datesStr == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请提供要查询的日期列表")
		return nil
	}
	// 走年度节假日表缓存本地判断（见 holiday_cache.go），避免逐日串行请求外部 API
	results := make(map[string]any)
	for _, date := range strings.Split(datesStr, ",") {
		date = strings.TrimSpace(date)
		if date == "" {
			continue
		}
		t, err := time.Parse("2006-01-02", date)
		if err != nil {
			results[date] = map[string]string{"error": "日期格式错误: " + err.Error()}
			continue
		}
		info, err := stockapi.HolidayInfoOn(t)
		if err != nil {
			results[date] = map[string]string{"error": err.Error()}
			continue
		}
		if info == nil {
			results[date] = map[string]any{
				"date":         date,
				"isHoliday":    false,
				"isTradingDay": t.Weekday() != time.Saturday && t.Weekday() != time.Sunday,
				"name":         "",
			}
			continue
		}
		results[date] = map[string]any{
			"date":      date,
			"isHoliday": info.IsHoliday,
			"name":      info.Name,
			"wage":      info.Wage,
			"rest":      info.Rest,
		}
	}
	jsonBytes, _ := json.Marshal(results)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func getUplimitDataMap(date string) (map[string]any, error) {
	result := newsapi.NewMarketNewsApi().GetUplimitHot(date, 20)
	if result == nil || result["code"] == nil {
		return nil, fmt.Errorf("获取涨停梯队数据失败")
	}
	code, _ := result["code"].(float64)
	if int(code) != 20000 {
		msg, _ := result["message"].(string)
		return nil, fmt.Errorf("获取涨停梯队数据失败: %s", msg)
	}
	dataMap, ok := result["data"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("涨停梯队数据格式异常")
	}
	return dataMap, nil
}

func renderUplimitPlateStocks(date, plateName string, dataMap map[string]any) string {
	plateInfo, _ := dataMap["plate_info"].(map[string]any)
	plateStocks, _ := dataMap["plate_stocks"].(map[string]any)
	stockInfo, _ := dataMap["stock_info"].(map[string]any)

	var targetCode string
	for pCode, pi := range plateInfo {
		if piMap, ok := pi.(map[string]any); ok {
			name, _ := piMap["name"].(string)
			if name == plateName {
				targetCode = pCode
				break
			}
		}
	}
	if targetCode == "" {
		plateArr, _ := dataMap["plate"].([]any)
		for _, p := range plateArr {
			if arr, ok := p.([]any); ok && len(arr) >= 2 {
				name, _ := arr[0].(string)
				pCode, _ := arr[1].(string)
				if name == plateName {
					targetCode = pCode
					break
				}
			}
		}
	}
	if targetCode == "" {
		return fmt.Sprintf("未找到板块【%s】，请检查板块名称是否正确", plateName)
	}
	stocks, ok := plateStocks[targetCode].([]any)
	if !ok || len(stocks) == 0 {
		return fmt.Sprintf("%s 板块【%s】暂无涨停股", date, plateName)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("# %s 板块【%s】涨停股详情\n\n", date, plateName))
	sb.WriteString(fmt.Sprintf("共%d只涨停股\n\n", len(stocks)))
	sb.WriteString("| 代码 | 名称 | 连板 | 类型 | 描述 | 时间 | 封单比 | 收盘封单 | 成交额 | 市值 | 概念板块 |\n")
	sb.WriteString("|---|---|---:|---|---|---|---:|---:|---:|---:|---|\n")
	for _, s := range stocks {
		sm, _ := s.(map[string]any)
		sCode, _ := sm["stock_code"].(string)
		sName, _ := sm["stock_name"].(string)
		keepTimes, _ := sm["up_limit_keep_times"].(float64)
		upType, _ := sm["up_limit_type"].(string)
		upDesc, _ := sm["up_limit_desc"].(string)
		upTime, _ := sm["up_limit_time"].(string)
		platesStr := getUplimitStockPlates(stockInfo, sCode)
		sb.WriteString(fmt.Sprintf("| %s | %s | %d | %s | %s | %s | %.2f%% | %.2f%% | %.2f亿 | %.2f亿 | %s |\n",
			sCode, sName, int(keepTimes), upType, upDesc, upTime,
			floatValue(sm["fd_max"]), floatValue(sm["fd_close"]), floatValue(sm["amount"]), floatValue(sm["market_c"]), platesStr))
	}
	return sb.String()
}

func floatValue(val any) float64 {
	if f, ok := val.(float64); ok {
		return f
	}
	return 0
}

func getUplimitStockPlates(stockInfo map[string]any, code string) string {
	if si, ok := stockInfo[code].(map[string]any); ok {
		if pa, ok := si["plates"].([]any); ok {
			plates := make([]string, 0, len(pa))
			for _, p := range pa {
				plates = append(plates, fmt.Sprintf("%v", p))
			}
			return strings.Join(plates, ",")
		}
	}
	return ""
}
