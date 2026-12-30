package tools

import (
	"encoding/json"
	"fmt"
	stockdata "go-stock/backend/data"
	"go-stock/backend/data/assistant"
	stockcode "go-stock/backend/data/code"
	emapi "go-stock/backend/data/eastmoney"
	fundapi "go-stock/backend/data/fund"
	httpclient "go-stock/backend/data/httpclient"
	iwencaiapi "go-stock/backend/data/iwencai"
	newsapi "go-stock/backend/data/news"
	stockapi "go-stock/backend/data/stock"
	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/db"
	"go-stock/backend/models"
	"strconv"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"
	"github.com/tidwall/gjson"
)

func init() {
	RegisterToolHandler("FilterStocks", handleFilterStocks)
	RegisterToolHandler("QueryStockCodeInfo", handleQueryStockCodeInfo)
	RegisterToolHandler("QueryStockNews", handleQueryStockNews)
	RegisterToolHandler("GetStockInfo", handleGetStockInfoTool)
	RegisterToolHandler("GetStockMinuteData", handleGetStockMinuteData)
	RegisterToolHandler("GetStockChanges", handleGetStockChanges)
	RegisterToolHandler("GetStockChangeHistoryList", handleGetStockChangeHistoryList)
	RegisterToolHandler("GetFollowedStocks", handleGetFollowedStocks)
	RegisterToolHandler("GetAIAnalysisHistory", handleGetAIAnalysisHistory)
	RegisterToolHandler("GetAIAnalysisDetail", handleGetAIAnalysisDetail)
	RegisterToolHandler("GetTradingRecordList", handleGetTradingRecordList)
	RegisterToolHandler("GetTradingRecordStatistics", handleGetTradingRecordStatistics)
	RegisterToolHandler("GetAIAnalysisContent", handleGetAIAnalysisContent)
	RegisterToolHandler("GetHotStockList", handleGetHotStockList)
	RegisterToolHandler("GetHotEventList", handleGetHotEventList)
	RegisterToolHandler("GetIndustryMoneyRank", handleGetIndustryMoneyRank)
	RegisterToolHandler("GetLongTigerList", handleGetLongTigerList)
	RegisterToolHandler("GetLhbSeatDetail", handleGetLhbSeatDetail)
	RegisterToolHandler("GetBkFundFlowRank", handleGetBkFundFlowRank)
	RegisterToolHandler("GetBkConstituentStocks", handleGetBkConstituentStocks)
	RegisterToolHandler("GetPolicyNewsList", handleGetPolicyNewsList)
	RegisterToolHandler("GetPolicyNewsDetail", handleGetPolicyNewsDetail)
	RegisterToolHandler("SearchGovPolicyLibrary", handleSearchGovPolicyLibrary)
	RegisterToolHandler("GetEconomicData", handleGetEconomicData)
	RegisterToolHandler("GetInvestCalendar", handleGetInvestCalendar)
	RegisterToolHandler("GetStockNotice", handleGetStockNoticeTool)
	RegisterToolHandler("SearchFund", handleSearchFund)
	RegisterToolHandler("GetFundInfo", handleGetFundInfo)
	RegisterToolHandler("GetFundKLine", handleGetFundKLine)
	RegisterToolHandler("GetFundHistoryNetValue", handleGetFundHistoryNetValue)
	RegisterToolHandler("GetFundTop10Holdings", handleGetFundTop10Holdings)
	RegisterToolHandler("QueryIwencai", handleQueryIwencai)
	RegisterToolHandler("SelectAStock", handleSelectAStock)
	RegisterToolHandler("SelectSector", handleSelectSector)
	RegisterToolHandler("QueryMacro", handleQueryMacro)
	RegisterToolHandler("QueryZhishu", handleQueryZhishu)
	RegisterToolHandler("QueryEvent", handleQueryEvent)
	RegisterToolHandler("SearchNews", handleSearchNews)
	RegisterToolHandler("SearchInvestor", handleSearchInvestor)
	RegisterToolHandler("SearchReport", handleSearchReport)
	RegisterToolHandler("QueryInsResearch", handleQueryInsResearch)
	RegisterToolHandler("FinanceSearch", handleFinanceSearch)
	RegisterToolHandler("FinancialQA", handleFinancialQA)
	RegisterToolHandler("GetStockLatestFinance", handleGetStockLatestFinance)
	RegisterToolHandler("GetHKStockLatestFinance", handleGetHKStockLatestFinance)
	RegisterToolHandler("GetStockQtrMainFinance", handleGetStockQtrMainFinance)
	RegisterToolHandler("GetStockOrgPredict", handleGetStockOrgPredict)
	RegisterToolHandler("GetStockPredictSummary", handleGetStockPredictSummary)
	RegisterToolHandler("GetStockValuationPercentile", handleGetStockValuationPercentile)
	RegisterToolHandler("GetStockMarginTrading", handleGetStockMarginTrading)
	RegisterToolHandler("GetStockBlockTrade", handleGetStockBlockTrade)
	RegisterToolHandler("GetStockHolderTrend", handleGetStockHolderTrend)
	RegisterToolHandler("GetStockBillboard", handleGetStockBillboard)
	RegisterToolHandler("GetStockOperationDeptTrade", handleGetStockOperationDeptTrade)
	RegisterToolHandler("ComparableCompanyAnalysis", handleComparableCompanyAnalysis)
	RegisterToolHandler("HotspotDiscovery", handleHotspotDiscovery)
	RegisterToolHandler("GetUplimitLadder", handleGetUplimitLadder)
	RegisterToolHandler("GetUplimitHotPlates", handleGetUplimitHotPlates)
	RegisterToolHandler("GetUplimitHotStocks", handleGetUplimitHotStocks)
	RegisterToolHandler("GetUplimitExplodedStocks", handleGetUplimitExplodedStocks)
	RegisterToolHandler("GetDailyChangeStats", handleGetDailyChangeStats)
	RegisterToolHandler("GetChangeRank", handleGetChangeRank)
	RegisterToolHandler("GetHolidayInfo", handleGetHolidayInfo)
	RegisterToolHandler("IsTradingDay", handleIsTradingDay)
	RegisterToolHandler("GetNextTradingDay", handleGetNextTradingDay)
}

func handleFilterStocks(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "FilterStocks", funcArguments)
	page := gjson.Get(funcArguments, "page").Int()
	pageSize := gjson.Get(funcArguments, "pageSize").Int()
	keyword := gjson.Get(funcArguments, "keyword").String()
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	indicators := models.TechnicalIndicators{}
	indicators.MACDGOLDENFORK = gjson.Get(funcArguments, "macdGoldenFork").Bool()
	indicators.KDJGOLDENFORK = gjson.Get(funcArguments, "kdjGoldenFork").Bool()
	indicators.BREAKTHROUGH = gjson.Get(funcArguments, "breakThrough").Bool()
	indicators.LOWFUNDSINFLOW = gjson.Get(funcArguments, "lowFundsInflow").Bool()
	indicators.HIGHFUNDSOUTFLOW = gjson.Get(funcArguments, "highFundsOutflow").Bool()
	indicators.BREAKUPMA5DAYS = gjson.Get(funcArguments, "breakUpMa5Days").Bool()
	indicators.LONGAVGARRAY = gjson.Get(funcArguments, "longAvgArray").Bool()
	indicators.SHORTAVGARRAY = gjson.Get(funcArguments, "shortAvgArray").Bool()
	indicators.UPPERLARGEVOLUME = gjson.Get(funcArguments, "upperLargeVolume").Bool()
	indicators.DOWNNARROWVOLUME = gjson.Get(funcArguments, "downNarrowVolume").Bool()
	indicators.MORNINGSTAR = gjson.Get(funcArguments, "morningStar").Bool()
	indicators.EVENINGSTAR = gjson.Get(funcArguments, "eveningStar").Bool()
	indicators.UPNDAY = int(gjson.Get(funcArguments, "upNday").Int())
	indicators.DOWNNDAY = int(gjson.Get(funcArguments, "downNday").Int())
	res := stockapi.NewStockDataApi().GetAllStocks(int(page), int(pageSize), keyword, indicators)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleQueryStockCodeInfo(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "QueryStockCodeInfo", funcArguments)
	searchWord := gjson.Get(funcArguments, "searchWord").String()
	result := stockapi.NewStockDataApi().GetStockList(searchWord)
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleQueryStockNews(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "QueryStockNews", funcArguments)
	searchWords := gjson.Get(funcArguments, "searchWords").String()
	result := newsapi.NewMarketNewsApi().CailianpressWeb(searchWords)
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetStockInfoTool(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetStockInfo", funcArguments)
	stockCode := gjson.Get(funcArguments, "stockCode").String()
	codes := stockdata.ParseStockCodesFromToolArgs(funcArguments, "stockCode")
	if len(codes) == 0 {
		codes = strings.Split(stockCode, ",")
	}
	if len(codes) == 0 {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "参数 stockCode 不能为空")
		return nil
	}
	md := stockdata.ParallelStockToolSections(codes, func(code string) string {
		res, _ := stockapi.NewStockDataApi().GetStockCodeRealTimeData(code)
		jsonBytes, _ := json.Marshal(res)
		return string(jsonBytes)
	})
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetStockMinuteData(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetStockMinuteData", funcArguments)
	stockCode := gjson.Get(funcArguments, "stockCode").String()
	res, _ := stockapi.NewStockDataApi().GetStockMinutePriceData(stockCode)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetStockChanges(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetStockChanges", funcArguments)
	changeTypesStr := gjson.Get(funcArguments, "changeTypes").String()
	pageSize := gjson.Get(funcArguments, "pageSize").Int()
	if pageSize <= 0 {
		pageSize = 20
	}
	var changeTypes []int
	typeMap := map[string]int{
		"火箭发射": 8201, "快速反弹": 8202, "大笔买入": 8203, "封涨停板": 8204,
		"加速下跌": 8205, "高台跳水": 8206, "大笔卖出": 8207, "封跌停板": 8208,
	}
	if changeTypesStr != "" {
		for _, t := range strings.Split(changeTypesStr, ",") {
			t = strings.TrimSpace(t)
			if code, ok := typeMap[t]; ok {
				changeTypes = append(changeTypes, code)
			} else if n, err := strconv.Atoi(t); err == nil {
				changeTypes = append(changeTypes, n)
			}
		}
	}
	res := stockapi.NewStockChangesApi().GetStockChangesReadable(changeTypes, 0, int(pageSize))
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetStockChangeHistoryList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetStockChangeHistoryList", funcArguments)
	res, err := stockapi.NewStockChangeHistoryService().GetHistoryList(models.StockChangeHistoryQuery{
		StockCode:  gjson.Get(funcArguments, "stockCode").String(),
		ChangeType: int(gjson.Get(funcArguments, "changeType").Int()),
		StartDate:  gjson.Get(funcArguments, "startDate").String(),
		EndDate:    gjson.Get(funcArguments, "endDate").String(),
		Page:       int(gjson.Get(funcArguments, "page").Int()),
		PageSize:   int(gjson.Get(funcArguments, "pageSize").Int()),
	})
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "查询失败: "+err.Error())
		return nil
	}
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetFollowedStocks(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetFollowedStocks", funcArguments)
	groupId := gjson.Get(funcArguments, "groupId").Int()
	if groupId > 0 {
		groupStocks := stockapi.NewStockGroupApi(db.Dao).GetGroupStockByGroupId(int(groupId))
		var results []string
		for _, gs := range groupStocks {
			stocks := stockapi.NewStockDataApi().GetFollowedStockByStockCode(gs.StockCode)
			jsonBytes, _ := json.Marshal(stocks)
			results = append(results, string(jsonBytes))
		}
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, strings.Join(results, "\n"))
	} else {
		res := stockapi.NewStockDataApi().GetFollowList(0)
		jsonBytes, _ := json.Marshal(res)
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	}
	return nil
}

func handleGetAIAnalysisHistory(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetAIAnalysisHistory", funcArguments)
	stockCode := gjson.Get(funcArguments, "stockCode").String()
	stockName := gjson.Get(funcArguments, "stockName").String()
	question := gjson.Get(funcArguments, "question").String()
	startDate := gjson.Get(funcArguments, "startDate").String()
	endDate := gjson.Get(funcArguments, "endDate").String()
	page := gjson.Get(funcArguments, "page").Int()
	pageSize := gjson.Get(funcArguments, "pageSize").Int()
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 10
	}
	res, _ := assistant.NewAIResponseResultService().GetAIResponseResultList(models.AIResponseResultQuery{
		StockCode: stockCode,
		StockName: stockName,
		Question:  question,
		StartDate: startDate,
		EndDate:   endDate,
		Page:      int(page),
		PageSize:  int(pageSize),
	})
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetAIAnalysisDetail(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetAIAnalysisDetail", funcArguments)
	id := gjson.Get(funcArguments, "id").Int()
	var result models.AIResponseResult
	db.Dao.First(&result, id)
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetAIAnalysisContent(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetAIAnalysisContent", funcArguments)
	stockCode := gjson.Get(funcArguments, "stockCode").String()
	var result models.AIResponseResult
	db.Dao.Where("stock_code = ?", stockCode).Order("created_at DESC").First(&result)
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetTradingRecordList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTradingRecordList", funcArguments)
	page := gjson.Get(funcArguments, "page").Int()
	pageSize := gjson.Get(funcArguments, "pageSize").Int()
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 20
	}
	res, err := stockapi.NewStockDataApi().GetTradingRecordList(stockdata.TradingRecordListQuery{
		Keyword:   gjson.Get(funcArguments, "keyword").String(),
		Direction: gjson.Get(funcArguments, "direction").String(),
		StartDate: gjson.Get(funcArguments, "startDate").String(),
		EndDate:   gjson.Get(funcArguments, "endDate").String(),
		Page:      int(page),
		PageSize:  int(pageSize),
	})
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "查询交易日志失败: "+err.Error())
		return nil
	}
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetTradingRecordStatistics(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetTradingRecordStatistics", funcArguments)
	res, err := stockapi.NewStockDataApi().GetTradingRecordStatistics()
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "查询交易日志统计失败: "+err.Error())
		return nil
	}
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetHotStockList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetHotStockList", funcArguments)
	marketType := gjson.Get(funcArguments, "marketType").String()
	if marketType == "" {
		marketType = "10"
	}
	// 兼容中文市场名（工具描述里写的是 全球(10)/沪深(12)/港股(13)/美股(11)）
	switch marketType {
	case "全球":
		marketType = "10"
	case "沪深":
		marketType = "12"
	case "港股":
		marketType = "13"
	case "美股":
		marketType = "11"
	}
	size := gjson.Get(funcArguments, "size").Int()
	if size <= 0 {
		size = 20
	}
	res := newsapi.NewMarketNewsApi().XUEQIUHotStock(int(size), marketType)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetHotEventList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetHotEventList", funcArguments)
	size := gjson.Get(funcArguments, "size").Int()
	if size <= 0 {
		size = 20
	}
	res := newsapi.NewMarketNewsApi().HotEvent(int(size))
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetIndustryMoneyRank(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetIndustryMoneyRank", funcArguments)
	fenlei := gjson.Get(funcArguments, "fenlei").String()
	if fenlei == "" {
		fenlei = "1"
	}
	sort := gjson.Get(funcArguments, "sort").String()
	if sort == "" {
		sort = "netamount"
	}
	res := newsapi.NewMarketNewsApi().GetIndustryMoneyRankSina(fenlei, sort)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetLongTigerList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetLongTigerList", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	if date == "" {
		date = emapi.LatestLhbTradeDate()
	}
	res := newsapi.NewMarketNewsApi().LongTiger(date)
	// 顶层带上数据日期，空数据时也不丢失"查的是哪天"，避免 AI 把回退日期的数据当成今天
	resp := struct {
		TradeDate string          `json:"tradeDate"`
		Note      string          `json:"note"`
		Count     int             `json:"count"`
		Data      json.RawMessage `json:"data"`
	}{
		TradeDate: date,
		Note:      "本数据为 tradeDate 交易日的龙虎榜数据（龙虎榜于交易日收盘后约17点发布，17点前查询当日为空属正常）",
		Count:     len(*res),
	}
	resp.Data, _ = json.Marshal(res)
	jsonBytes, _ := json.Marshal(resp)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetLhbSeatDetail(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetLhbSeatDetail", funcArguments)
	stockCode := gjson.Get(funcArguments, "stockCode").String()
	if stockCode == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "参数 stockCode 不能为空")
		return nil
	}
	date := gjson.Get(funcArguments, "date").String()
	res := emapi.NewLhbSeatApi().GetLhbSeatDetail(stockCode, date)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetBkFundFlowRank(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetBkFundFlowRank", funcArguments)
	boardType := gjson.Get(funcArguments, "boardType").String()
	direction := gjson.Get(funcArguments, "direction").String()
	date := gjson.Get(funcArguments, "date").String()
	topN := gjson.Get(funcArguments, "topN").Int()
	res := emapi.GetBkFundFlowRankToMarkdown(boardType, date, direction, int(topN))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, res)
	return nil
}

func handleGetBkConstituentStocks(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetBkConstituentStocks", funcArguments)
	bkCodeOrName := gjson.Get(funcArguments, "bkCodeOrName").String()
	if bkCodeOrName == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "参数 bkCodeOrName 不能为空")
		return nil
	}
	sortBy := gjson.Get(funcArguments, "sortBy").String()
	order := gjson.Get(funcArguments, "order").String()
	topN := gjson.Get(funcArguments, "topN").Int()
	res := emapi.GetBkConstituentStocksToMarkdown(bkCodeOrName, sortBy, order, int(topN))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, res)
	return nil
}

func handleGetPolicyNewsList(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetPolicyNewsList", funcArguments)
	department := gjson.Get(funcArguments, "department").String()
	keyword := gjson.Get(funcArguments, "keyword").String()
	limit := gjson.Get(funcArguments, "limit").Int()
	res := newsapi.NewPolicyNewsApi().GetPolicyNewsToMarkdown(department, keyword, int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, res)
	return nil
}

func handleGetPolicyNewsDetail(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetPolicyNewsDetail", funcArguments)
	rawurl := gjson.Get(funcArguments, "url").String()
	if rawurl == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "参数 url 不能为空")
		return nil
	}
	res := newsapi.NewPolicyNewsApi().GetPolicyNewsDetail(rawurl)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, res)
	return nil
}

func handleSearchGovPolicyLibrary(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SearchGovPolicyLibrary", funcArguments)
	keyword := gjson.Get(funcArguments, "keyword").String()
	searchField := gjson.Get(funcArguments, "searchField").String()
	department := gjson.Get(funcArguments, "department").String()
	category := gjson.Get(funcArguments, "category").String()
	sortBy := gjson.Get(funcArguments, "sortBy").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page < 1 {
		page = 1
	}
	if limit <= 0 {
		limit = 20
	}
	res := newsapi.NewGovPolicyLibApi().SearchGovPolicyLibraryToMarkdown(keyword, searchField, department, category, sortBy, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, res)
	return nil
}

func handleGetEconomicData(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetEconomicData", funcArguments)
	dataType := gjson.Get(funcArguments, "dataType").String()
	var result interface{}
	switch strings.ToLower(dataType) {
	case "gdp":
		result = newsapi.NewMarketNewsApi().GetGDP()
	case "cpi":
		result = newsapi.NewMarketNewsApi().GetCPI()
	case "ppi":
		result = newsapi.NewMarketNewsApi().GetPPI()
	case "pmi":
		result = newsapi.NewMarketNewsApi().GetPMI()
	default:
		result = map[string]string{"error": "未知数据类型: " + dataType}
	}
	jsonBytes, _ := json.Marshal(result)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetInvestCalendar(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetInvestCalendar", funcArguments)
	yearMonth := gjson.Get(funcArguments, "yearMonth").String()
	if yearMonth == "" {
		yearMonth = time.Now().Format("2006-01")
	}
	res := newsapi.NewMarketNewsApi().InvestCalendar(yearMonth)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetStockNoticeTool(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetStockNotice", funcArguments)
	stockCodes := gjson.Get(funcArguments, "stockCodes").String()
	if stockCodes == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "参数 stockCodes 不能为空")
		return nil
	}
	res := newsapi.NewMarketNewsApi().StockNotice(stockCodes)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleSearchFund(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SearchFund", funcArguments)
	keyword := gjson.Get(funcArguments, "keyword").String()
	res := fundapi.NewFundApi().GetFundList(keyword)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetFundInfo(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetFundInfo", funcArguments)
	fundCode := gjson.Get(funcArguments, "fundCode").String()
	res, _ := fundapi.NewFundApi().CrawlFundBasic(fundCode)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetFundKLine(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetFundKLine", funcArguments)
	fundCode := gjson.Get(funcArguments, "fundCode").String()
	klt := gjson.Get(funcArguments, "klt").String()
	limit := gjson.Get(funcArguments, "limit").Int()
	if klt == "" {
		klt = "101"
	}
	if limit <= 0 {
		limit = 100
	}
	res := fundapi.NewFundKLineApi().GetFundKLine(fundCode, klt, int(limit))
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetFundHistoryNetValue(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetFundHistoryNetValue", funcArguments)
	fundCode := gjson.Get(funcArguments, "fundCode").String()
	pageIndex := gjson.Get(funcArguments, "pageIndex").Int()
	pageSize := gjson.Get(funcArguments, "pageSize").Int()
	startDate := gjson.Get(funcArguments, "startDate").String()
	endDate := gjson.Get(funcArguments, "endDate").String()
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	res, err := fundapi.NewFundApi().GetFundHistoryNetValue(fundCode, int(pageIndex), int(pageSize), startDate, endDate)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, fmt.Sprintf("获取基金历史净值失败: %v", err))
		return nil
	}
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetFundTop10Holdings(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetFundTop10Holdings", funcArguments)
	fundCode := gjson.Get(funcArguments, "fundCode").String()
	res, err := fundapi.NewFundApi().GetFundTop10Holdings(fundCode)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, fmt.Sprintf("获取基金十大持仓股失败: %v", err))
		return nil
	}
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleQueryIwencai(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "QueryIwencai", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleSelectAStock(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SelectAStock", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleSelectSector(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SelectSector", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleQueryMacro(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "QueryMacro", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleQueryZhishu(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "QueryZhishu", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleQueryEvent(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "QueryEvent", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleSearchNews(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SearchNews", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入搜索关键词")
		return nil
	}
	md := iwencaiapi.NewIwencaiAPI().SearchNewsToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleSearchInvestor(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SearchInvestor", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入搜索关键词")
		return nil
	}
	md := iwencaiapi.NewIwencaiAPI().SearchInvestorToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleSearchReport(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "SearchReport", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入搜索关键词")
		return nil
	}
	md := iwencaiapi.NewIwencaiAPI().SearchReportToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleQueryInsResearch(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "QueryInsResearch", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	page := gjson.Get(funcArguments, "page").Int()
	limit := gjson.Get(funcArguments, "limit").Int()
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, int(page), int(limit))
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleFinanceSearch(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "FinanceSearch", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, 1, 10)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleFinancialQA(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "FinancialQA", funcArguments)
	question := gjson.Get(funcArguments, "question").String()
	md := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(question, 1, 10)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleF10ToolCall(funcName string, funcArguments string, ctx *toolkit.ToolContext, fn func(string) string) error {
	stockdata.SendToolCallLog(ctx, funcName, funcArguments)
	stockCode := gjson.Get(funcArguments, "stockCode").String()
	if stockCode == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入股票代码")
		return nil
	}
	md := fn(stockCode)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleGetStockLatestFinance(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockCode := gjson.Get(funcArguments, "stockCode").String()
	// 港股代码自动路由到港股专用工具，避免 AI 误用 A 股 HSF10 接口
	// 支持纯 5 位数字（如 00700）、.HK 后缀、HK 前缀等格式
	if stockcode.IsHKCodeForRoute(stockCode) {
		return handleF10ToolCall("GetStockLatestFinance", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetHKStockLatestFinanceToMarkdown)
	}
	return handleF10ToolCall("GetStockLatestFinance", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockLatestFinanceToMarkdown)
}

func handleGetHKStockLatestFinance(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetHKStockLatestFinance", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetHKStockLatestFinanceToMarkdown)
}

func handleGetStockQtrMainFinance(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockQtrMainFinance", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockQtrMainFinanceToMarkdown)
}

func handleGetStockOrgPredict(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockOrgPredict", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockOrgPredictToMarkdown)
}

func handleGetStockPredictSummary(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockPredictSummary", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockPredictSummaryToMarkdown)
}

func handleGetStockValuationPercentile(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockValuationPercentile", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockValuationPercentileToMarkdown)
}

func handleGetStockMarginTrading(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockMarginTrading", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockMarginTradingToMarkdown)
}

func handleGetStockBlockTrade(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockBlockTrade", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockBlockTradeToMarkdown)
}

func handleGetStockHolderTrend(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockHolderTrend", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockHolderTrendToMarkdown)
}

func handleGetStockBillboard(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockBillboard", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockBillboardToMarkdown)
}

func handleGetStockOperationDeptTrade(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	return handleF10ToolCall("GetStockOperationDeptTrade", funcArguments, ctx, emapi.NewF10Api(httpclient.SharedHTTPClient, stockdata.GetSettingConfig()).GetStockOperationDeptTradeToMarkdown)
}

func handleComparableCompanyAnalysis(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "ComparableCompanyAnalysis", funcArguments)
	query := gjson.Get(funcArguments, "query").String()
	if query == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入公司名称或股票代码")
		return nil
	}
	md := emapi.NewEmAPI().ComparableCompanyAnalysisToMarkdown(query)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

func handleHotspotDiscovery(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "HotspotDiscovery", funcArguments)
	question := gjson.Get(funcArguments, "question").String()
	if question == "" {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "请输入热点描述")
		return nil
	}
	md := emapi.NewEmAPI().HotspotDiscoveryToMarkdown(question)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, md)
	return nil
}

// uplimitToolResponse 涨停梯队类工具返回包装：顶层带数据日期，避免 AI 搞错数据是哪一天的
func uplimitToolResponse(date string, res map[string]any) string {
	resp := struct {
		TradeDate string          `json:"tradeDate"`
		Note      string          `json:"note"`
		Data      json.RawMessage `json:"data"`
	}{
		TradeDate: date,
		Note:      "本数据为 tradeDate 交易日的涨停梯队数据（盘中为实时数据，收盘后为最终数据；非交易日无数据，日期留空时已自动回退到最近有数据的交易日）",
	}
	resp.Data, _ = json.Marshal(res)
	jsonBytes, _ := json.Marshal(resp)
	return string(jsonBytes)
}

func handleGetUplimitLadder(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetUplimitLadder", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	res, actualDate := newsapi.NewMarketNewsApi().GetUplimitHotSmart(date, 20)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, uplimitToolResponse(actualDate, res))
	return nil
}

func handleGetUplimitHotPlates(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetUplimitHotPlates", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	res, actualDate := newsapi.NewMarketNewsApi().GetUplimitHotSmart(date, 20)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, uplimitToolResponse(actualDate, res))
	return nil
}

func handleGetUplimitHotStocks(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetUplimitHotStocks", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	res, actualDate := newsapi.NewMarketNewsApi().GetUplimitHotSmart(date, 20)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, uplimitToolResponse(actualDate, res))
	return nil
}

func handleGetUplimitExplodedStocks(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetUplimitExplodedStocks", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	res, actualDate := newsapi.NewMarketNewsApi().GetUplimitHotSmart(date, 20)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, uplimitToolResponse(actualDate, res))
	return nil
}

func handleGetDailyChangeStats(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetDailyChangeStats", funcArguments)
	days := gjson.Get(funcArguments, "days").Int()
	if days <= 0 {
		days = 30
	}
	res, _ := stockapi.NewStockChangeHistoryService().GetDailyChangeStats(int(days))
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetChangeRank(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetChangeRank", funcArguments)
	tradeDate := gjson.Get(funcArguments, "tradeDate").String()
	_ = tradeDate
	days := 1
	topN := 20
	res, _ := stockapi.NewStockChangeHistoryService().GetChangeRank(days, topN)
	jsonBytes, _ := json.Marshal(res)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, string(jsonBytes))
	return nil
}

func handleGetHolidayInfo(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetHolidayInfo", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	client := restyForHoliday()
	apiURL := fmt.Sprintf("https://timor.tech/api/holiday/info/%s", date)
	var result map[string]interface{}
	resp, err := client.R().SetResult(&result).Get(apiURL)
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

func handleIsTradingDay(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "IsTradingDay", funcArguments)
	date := gjson.Get(funcArguments, "date").String()
	if date == "" {
		date = time.Now().Format("2006-01-02")
	}
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "日期格式错误: "+err.Error())
		return nil
	}
	// 走年度节假日表缓存本地判断（见 holiday_cache.go），无需逐日请求外部 API
	trading, reason, _, err := stockapi.IsTradingDayInfo(t)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "查询失败: "+err.Error())
		return nil
	}
	resultStr := fmt.Sprintf("日期: %s, 是否交易日: %v (原因: %s)", date, trading, reason)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, resultStr)
	return nil
}

func handleGetNextTradingDay(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetNextTradingDay", funcArguments)
	startDate := gjson.Get(funcArguments, "startDate").String()
	days := gjson.Get(funcArguments, "days").Int()
	if days <= 0 {
		days = 1
	}
	if startDate == "" {
		startDate = time.Now().Format("2006-01-02")
	}
	t, err := time.Parse("2006-01-02", startDate)
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, "日期格式错误: "+err.Error())
		return nil
	}
	// 走年度节假日表缓存本地查找（含法定节假日判断，修复旧实现只数周末的问题）
	next, err := stockapi.NthTradingDayAfter(t, int(days))
	if err != nil {
		toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, fmt.Sprintf("从 %s 起 %d 天内未找到交易日: %v", startDate, days, err))
		return nil
	}
	weekdayName := map[time.Weekday]string{
		time.Monday: "周一", time.Tuesday: "周二", time.Wednesday: "周三",
		time.Thursday: "周四", time.Friday: "周五", time.Saturday: "周六", time.Sunday: "周日",
	}[next.Weekday()]
	result := fmt.Sprintf("从 %s 起第 %d 个交易日: %s（%s）", startDate, days, next.Format("2006-01-02"), weekdayName)
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, funcArguments, result)
	return nil
}

func restyForHoliday() *resty.Client {
	// 复用全局共享 HTTP 客户端（连接池），避免每次新建连接带来的额外握手时延
	return httpclient.SharedHTTPClient
}
