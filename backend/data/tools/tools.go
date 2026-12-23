package tools

import "strings"
import (
	stockdata "go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
)

// @Author spark
// @Date 2026/3/7 18:48
// @Desc
//-----------------------------------------------------------------------------------

// toolSchemaStockCodes 可选多只股票，与 code/stockCode 合并解析（去重）；也可仅在 code/stockCode 中用英文逗号分隔。
var toolSchemaStockCodes = map[string]any{
	"type": "array",
	"items": map[string]any{
		"type": "string",
	},
	"description": "可选，多只股票代码列表；与主字段合并后去重。也可仅在主字段中用英文逗号分隔多只。",
}

func Tools(tools []toolkit.Tool) []toolkit.Tool {
	tools = appendStockDataTools(tools)
	tools = appendNewsNotifyTools(tools)
	tools = appendTradingPlanTools(tools)
	tools = appendHotPolicyTools(tools)
	tools = appendFundFinanceTools(tools)
	tools = appendCalendarCryptoTools(tools)
	tools = FilterToolsByApiKey(tools)

	// 定制版本（-tags custom）不包含 OKX/合约相关功能：过滤币安/Bitget 合约与 OKX 交易工具
	tools = filterToolsForCustomBuild(tools)

	return tools
}

// customBuildExcludedTools 定制版本（-tags custom）从 AI 工具注册表中排除的
// OKX/合约相关工具（功能与设置均不包含；handler 注册保留但永远不会被调用）。
var customBuildExcludedTools = map[string]bool{
	"GetBinanceFuturesMarket":      true,
	"GetBinanceFuturesKLine":       true,
	"GetBinanceFuturesDerivatives": true,
	"GetBitgetFuturesMarket":       true,
	"GetBitgetFuturesKLine":        true,
	"GetBitgetFuturesDerivatives":  true,
	"GetOKXAccount":                true,
	"GetOKXPositions":              true,
	"GetOKXOrders":                 true,
	"PlaceOKXOrder":                true,
	"CancelOKXOrder":               true,
	"GetBinanceAccount":            true,
	"GetBinancePositions":          true,
	"GetBinanceOrders":             true,
	"PlaceBinanceOrder":            true,
	"CancelBinanceOrder":           true,
}

// filterToolsForCustomBuild 非定制版本原样返回；定制版本剔除 OKX/合约相关工具。
func filterToolsForCustomBuild(tools []toolkit.Tool) []toolkit.Tool {
	if !stockdata.CustomBuild {
		return tools
	}
	filtered := make([]toolkit.Tool, 0, len(tools))
	for _, t := range tools {
		if customBuildExcludedTools[t.Function.Name] {
			continue
		}
		filtered = append(filtered, t)
	}
	return filtered
}

type dataToolGroup string

const (
	dataToolGroupBase          dataToolGroup = "base"
	dataToolGroupStockAnalysis dataToolGroup = "stock_analysis"
	dataToolGroupMarket        dataToolGroup = "market"
	dataToolGroupScreening     dataToolGroup = "screening"
	dataToolGroupMoneyFlow     dataToolGroup = "money_flow"
	dataToolGroupNewsResearch  dataToolGroup = "news_research"
	dataToolGroupAIAnalysis    dataToolGroup = "ai_analysis"
	dataToolGroupOperations    dataToolGroup = "operations"
)

var dataToolGroupMap = map[string]dataToolGroup{
	"QueryStockCodeInfo": dataToolGroupBase,
	"GetCurrentTime":     dataToolGroupBase,
	"GetHolidayInfo":     dataToolGroupBase,
	"GetHolidayYear":     dataToolGroupBase,
	"GetHolidayBatch":    dataToolGroupBase,
	"IsTradingDay":       dataToolGroupBase,
	"GetNextTradingDay":  dataToolGroupBase,
	"GetFollowedStocks":  dataToolGroupBase,
	"CleanupStockCodes":  dataToolGroupBase,

	"GetStockInfo":                dataToolGroupStockAnalysis,
	"GetStockKLine":               dataToolGroupStockAnalysis,
	"GetEastMoneyKLine":           dataToolGroupStockAnalysis,
	"GetEastMoneyKLineWithMA":     dataToolGroupStockAnalysis,
	"GetStockMinuteData":          dataToolGroupStockAnalysis,
	"GetStockFinancialInfo":       dataToolGroupStockAnalysis,
	"GetStockHolderNum":           dataToolGroupStockAnalysis,
	"GetStockRZRQInfo":            dataToolGroupStockAnalysis,
	"GetStockConceptInfo":         dataToolGroupStockAnalysis,
	"GetIndustryValuation":        dataToolGroupStockAnalysis,
	"GetTdxCompanyInfo":           dataToolGroupStockAnalysis,
	"GetTdxFinanceInfo":           dataToolGroupStockAnalysis,
	"GetTdxXDXRInfo":              dataToolGroupStockAnalysis,
	"GetTdxCompanyCategory":       dataToolGroupStockAnalysis,
	"GetTdxSymbolBelongBoard":     dataToolGroupStockAnalysis,
	"GetStockLatestFinance":       dataToolGroupStockAnalysis,
	"GetHKStockLatestFinance":     dataToolGroupStockAnalysis,
	"GetStockQtrMainFinance":      dataToolGroupStockAnalysis,
	"GetStockOrgPredict":          dataToolGroupStockAnalysis,
	"GetStockPredictSummary":      dataToolGroupStockAnalysis,
	"GetStockValuationPercentile": dataToolGroupStockAnalysis,
	"GetStockMarginTrading":       dataToolGroupStockAnalysis,
	"GetStockBlockTrade":          dataToolGroupStockAnalysis,
	"GetStockHolderTrend":         dataToolGroupStockAnalysis,
	"GetStockBillboard":           dataToolGroupStockAnalysis,
	"GetStockOperationDeptTrade":  dataToolGroupStockAnalysis,
	"GetLhbSeatDetail":            dataToolGroupStockAnalysis,
	"GetBkFundFlowRank":           dataToolGroupMoneyFlow,
	"GetBkConstituentStocks":      dataToolGroupMoneyFlow,
	"ComparableCompanyAnalysis":   dataToolGroupStockAnalysis,
	"FinancialQA":                 dataToolGroupStockAnalysis,
	"GetAIAnalysisContent":        dataToolGroupStockAnalysis,
	"GetStockResearchReport":      dataToolGroupStockAnalysis,
	"InteractiveAnswer":           dataToolGroupStockAnalysis,
	"GetSecuritiesCompanyOpinion": dataToolGroupStockAnalysis,
	"StockNotice":                 dataToolGroupStockAnalysis,
	"GetStockNotice":              dataToolGroupStockAnalysis,
	"SearchInvestor":              dataToolGroupStockAnalysis,
	"SearchReport":                dataToolGroupStockAnalysis,
	"QueryInsResearch":            dataToolGroupStockAnalysis,
	"QueryBasicInfo":              dataToolGroupStockAnalysis,
	"QueryFinance":                dataToolGroupStockAnalysis,
	"QueryIndustry":               dataToolGroupStockAnalysis,
	"QueryManagement":             dataToolGroupStockAnalysis,
	"QueryFundFinance":            dataToolGroupStockAnalysis,
	"QueryBusinessData":           dataToolGroupStockAnalysis,
	"StockEarningsReview":         dataToolGroupStockAnalysis,
	"IndustryResearch":            dataToolGroupStockAnalysis,
	"TrackingReport":              dataToolGroupStockAnalysis,
	"FinanceDataQuery":            dataToolGroupStockAnalysis,

	"GetMarketData":              dataToolGroupMarket,
	"GlobalStockIndexesReadable": dataToolGroupMarket,
	"GetStockChanges":            dataToolGroupMarket,
	"GetStockChangeHistoryList":  dataToolGroupMarket,
	"GetDailyChangeStats":        dataToolGroupMarket,
	"GetChangeRank":              dataToolGroupMarket,
	"QueryIwencai":               dataToolGroupMarket,
	"QueryMacro":                 dataToolGroupMarket,
	"QueryZhishu":                dataToolGroupMarket,
	"QueryEvent":                 dataToolGroupMarket,
	"QueryFutures":               dataToolGroupMarket,
	"QueryStockConnect":          dataToolGroupMarket,
	"HotspotDiscovery":           dataToolGroupMarket,
	"GetWallstreetcnMarketReal":  dataToolGroupMarket,
	"GetWallstreetcnKline":       dataToolGroupMarket,
	"GetDailyDimensionStats":     dataToolGroupMarket,
	"GetTypeStatsByDate":         dataToolGroupMarket,

	// SearchStockByIndicators / FilterStocks / SearchBk / SearchETF / HotStrategyTable
	// 常驻：不登记进 dataToolGroupMap，filterDataToolsByGroups 对未登记工具一律保留，
	// 任何问题（含闲聊）都可见。
	"HotStockTable":         dataToolGroupScreening,
	"SelectAStock":          dataToolGroupScreening,
	"SelectSector":          dataToolGroupScreening,
	"SelectETF":             dataToolGroupScreening,
	"SelectFundManager":     dataToolGroupScreening,
	"SelectConvertibleBond": dataToolGroupScreening,
	"SelectFundCompany":     dataToolGroupScreening,
	"SelectFund":            dataToolGroupScreening,
	"SelectFuturesOption":   dataToolGroupScreening,
	"SelectHKStock":         dataToolGroupScreening,
	"SelectUSStock":         dataToolGroupScreening,

	"GetStockMoneyData":        dataToolGroupMoneyFlow,
	"GetMutualTop10Deal":       dataToolGroupMoneyFlow,
	"GetStockHistoryMoneyData": dataToolGroupMoneyFlow,
	"GetIndustryMoneyRank":     dataToolGroupMoneyFlow,
	"GetMACCapitalFlow":        dataToolGroupMoneyFlow,
	"GetFuturesPosition":       dataToolGroupMoneyFlow,
	"GetTdxTickData":           dataToolGroupMoneyFlow,

	// 通达信 ICFQS 龙虎榜/游资
	"GetStockLHBDetail":      dataToolGroupNewsResearch,
	"GetYYBLHBDetail":        dataToolGroupNewsResearch,
	"GetActiveCapitalDetail": dataToolGroupNewsResearch,

	// 通达信 ICFQS 主题投资与 MAC 盘口/异动
	"GetTopicRotation":    dataToolGroupMarket,
	"GetHotTopics":        dataToolGroupMarket,
	"GetTopTopics":        dataToolGroupMarket,
	"GetTopicStocks":      dataToolGroupMarket,
	"GetTopicKLine":       dataToolGroupMarket,
	"GetMACBoardList":     dataToolGroupMarket,
	"GetMACBoardMembers":  dataToolGroupMarket,
	"GetMACMarketMonitor": dataToolGroupMarket,
	"GetMACSymbolInfo":    dataToolGroupMarket,
	"GetTdxMinuteTrend":   dataToolGroupMarket,

	// 通达信 agent 工具第二批（MAC深度盘口/成交分布/竞价/多日分时/ICFQS主题与复盘/商品现货）
	"GetMACDeepQuote":         dataToolGroupStockAnalysis,
	"GetTdxVolumeProfile":     dataToolGroupStockAnalysis,
	"GetOrderFlowHeatmap":     dataToolGroupStockAnalysis,
	"GetStockOrderFlowReport": dataToolGroupStockAnalysis,
	"GetTdxAuctionDetail":     dataToolGroupStockAnalysis,
	"GetMACMultiDayTickChart": dataToolGroupMarket,
	"GetTopicList":            dataToolGroupMarket,
	"SearchTopic":             dataToolGroupMarket,
	"GetTopicDetail":          dataToolGroupMarket,
	"GetTopicEvents":          dataToolGroupMarket,
	"GetTdxGoodsQuotesList":   dataToolGroupMarket,
	"GetICFQSDailyReview":     dataToolGroupNewsResearch,

	"GetNewsListData":          dataToolGroupNewsResearch,
	"QueryStockNews":           dataToolGroupNewsResearch,
	"GetInvestCalendar":        dataToolGroupNewsResearch,
	"GetLongTigerList":         dataToolGroupNewsResearch,
	"GetHotStockList":          dataToolGroupNewsResearch,
	"GetHotEventList":          dataToolGroupNewsResearch,
	"SearchNews":               dataToolGroupNewsResearch,
	"GetBloombergMarketNews":   dataToolGroupNewsResearch,
	"SearchAnnouncement":       dataToolGroupNewsResearch,
	"FinanceSearch":            dataToolGroupNewsResearch,
	"GetUplimitLadder":         dataToolGroupNewsResearch,
	"GetUplimitHotPlates":      dataToolGroupNewsResearch,
	"GetUplimitHotStocks":      dataToolGroupNewsResearch,
	"GetUplimitExplodedStocks": dataToolGroupNewsResearch,
	"GetUplimitPlateStocks":    dataToolGroupNewsResearch,
	"GetWallstreetcnLives":     dataToolGroupNewsResearch,
	"GetWallstreetcnCalendar":  dataToolGroupNewsResearch,

	"CreateAiRecommendStocks":      dataToolGroupAIAnalysis,
	"BatchCreateAiRecommendStocks": dataToolGroupAIAnalysis,
	"AiRecommendStocks":            dataToolGroupAIAnalysis,
	"GetAIAnalysisHistory":         dataToolGroupAIAnalysis,
	"GetAIAnalysisDetail":          dataToolGroupAIAnalysis,

	"SetTradingPrice":                dataToolGroupOperations,
	"FollowStock":                    dataToolGroupOperations,
	"AddDailyOperationPlan":          dataToolGroupOperations,
	"GetDailyOperationPlanList":      dataToolGroupOperations,
	"UpdateDailyOperationPlan":       dataToolGroupOperations,
	"UpdateDailyOperationPlanStatus": dataToolGroupOperations,
	"SendDingDingMessage":            dataToolGroupOperations,
	"SendToDingDing":                 dataToolGroupOperations,
	"SendFeishuMessage":              dataToolGroupOperations,
	"SendToFeishu":                   dataToolGroupOperations,
	"SearchFund":                     dataToolGroupOperations,
	"GetFundInfo":                    dataToolGroupOperations,
	"GetFundKLine":                   dataToolGroupOperations,
	"GetFundHistoryNetValue":         dataToolGroupOperations,
	"GetFundTop10Holdings":           dataToolGroupOperations,
	"GetEconomicData":                dataToolGroupOperations,
	"GetTradingRecordList":           dataToolGroupOperations,
	"GetTradingRecordStatistics":     dataToolGroupOperations,

	// 分组与概念标签管理（16 个工具）
	"GetStockGroups":          dataToolGroupOperations,
	"CreateStockGroup":        dataToolGroupOperations,
	"UpdateStockGroup":        dataToolGroupOperations,
	"DeleteStockGroup":        dataToolGroupOperations,
	"AddStockToGroup":         dataToolGroupOperations,
	"RemoveStockFromGroup":    dataToolGroupOperations,
	"BatchMoveStocksToGroup":  dataToolGroupOperations,
	"GetStockConcepts":        dataToolGroupOperations,
	"CreateStockConcept":      dataToolGroupOperations,
	"UpdateStockConcept":      dataToolGroupOperations,
	"DeleteStockConcept":      dataToolGroupOperations,
	"AddStockToConcept":       dataToolGroupOperations,
	"RemoveStockFromConcept":  dataToolGroupOperations,
	"BatchAddStocksToConcept": dataToolGroupOperations,
	"MergeStockConcepts":      dataToolGroupOperations,
	"ReorganizeStockGroups":   dataToolGroupOperations,

	"MarkdownToImage": dataToolGroupOperations,

	"ListPromptTemplates":  dataToolGroupBase,
	"GetPromptTemplate":    dataToolGroupBase,
	"SavePromptTemplate":   dataToolGroupBase,
	"DeletePromptTemplate": dataToolGroupBase,
}

type dataToolGroupKeywords struct {
	group    dataToolGroup
	keywords []string
}

var dataToolGroupKeywordsList = []dataToolGroupKeywords{
	{dataToolGroupStockAnalysis, []string{
		"股票", "股价", "个股", "行情", "K线", "k线", "日K", "周K", "月K", "分时", "实时", "价格",
		"财务", "报表", "营收", "利润", "ROE", "PE", "PB", "EPS", "现金流", "负债率",
		"股东", "持股", "融资融券", "融券", "融资", "概念", "基本面", "技术面", "估值",
		"基本资料", "上市日期", "股本结构", "股东户数", "实控人", "主营业务", "主要客户",
		"供应商", "经营数据", "业绩点评", "财报分析", "行业研究", "跟踪报告", "金融数据查询",
		"研报", "研究报告", "机构预测", "券商预测", "目标价", "可比公司", "同行对比",
		"分析", "诊断", "评估", "怎么样", "怎么看", "能买吗", "值得买吗",
	}},
	{dataToolGroupMarket, []string{
		"大盘", "市场", "指数", "涨跌分布", "涨停", "跌停", "上涨家数", "下跌家数", "异动",
		"热点", "题材", "宏观", "GDP", "CPI", "PPI", "PMI", "社融", "M2", "LPR",
		"美元指数", "黄金", "原油", "外汇", "美股", "港股", "A股", "全球",
		"期货", "期权", "波动率", "持仓", "北向资金", "南向资金", "沪深港通", "AH溢价",
	}},
	{dataToolGroupScreening, []string{
		"筛选", "选股", "条件选股", "指标选股", "智能选股", "选板块", "板块排行",
		"选ETF", "ETF", "形态选股", "MACD金叉", "KDJ金叉", "放量突破", "连涨", "连跌",
		"基金经理", "基金公司", "选基金", "基金筛选", "基金排名", "可转债", "转债",
		"选期货", "选期权", "港股筛选", "美股筛选", "选港股", "选美股",
		"多头排列", "空头排列", "热门策略", "热门股票",
	}},
	{dataToolGroupMoneyFlow, []string{
		"资金", "流入", "流出", "净流入", "净流出", "北向", "南向", "沪股通", "深股通",
		"港股通", "主力", "外资", "行业资金", "板块资金",
		"期指", "股指期货", "多空单", "多空", "净持仓", "空头", "多头持仓",
	}},
	{dataToolGroupNewsResearch, []string{
		"新闻", "资讯", "消息", "公告", "最新动态", "政策", "券商", "机构观点", "评级", "彭博", "Bloomberg",
		"互动", "问答", "投资者关系", "调研", "财经日历", "龙虎榜", "连板", "梯队",
		"公告搜索", "分红公告", "回购公告", "重组公告", "涨停股", "涨停明细",
		"炸板", "华尔街见闻", "见闻快讯", "7x24", "非农", "美联储", "降息", "加息",
	}},
	{dataToolGroupAIAnalysis, []string{
		"AI分析", "AI推荐", "历史分析", "分析报告", "推荐股票", "买入评级", "增持", "减持",
		"止盈", "止损", "买入价",
	}},
	{dataToolGroupOperations, []string{
		"预警", "价位", "开仓", "成本价", "钉钉", "QQ", "通知", "推送", "发送消息",
		"基金", "基金代码", "基金名称", "净值",
		"关注", "自选", "加自选", "加入分组", "设置概念", "概念标签", "归类", "持仓", "持仓量",
		"交易日志", "交易记录", "盈亏",
		"操作计划", "每日计划", "操作方案", "明日操作", "明天操作", "盘中预警",
		"生成图片", "转成图片", "转为图片", "导出图片", "保存为图片", "图片形式", "长图", "渲染图片",
	}},
}

func ToolsForQuestion(question string) []toolkit.Tool {
	allTools := Tools(nil)
	groups := classifyDataToolGroups(question)
	return filterDataToolsByGroups(allTools, groups)
}

func classifyDataToolGroups(question string) map[dataToolGroup]bool {
	matched := map[dataToolGroup]bool{
		dataToolGroupBase: true,
	}
	lowerQ := strings.ToLower(question)
	for _, groupKeywords := range dataToolGroupKeywordsList {
		for _, keyword := range groupKeywords.keywords {
			if strings.Contains(lowerQ, strings.ToLower(keyword)) {
				matched[groupKeywords.group] = true
				break
			}
		}
	}
	if len(matched) <= 1 {
		matched[dataToolGroupStockAnalysis] = true
		matched[dataToolGroupMarket] = true
		matched[dataToolGroupNewsResearch] = true
	}
	return matched
}

func filterDataToolsByGroups(allTools []toolkit.Tool, groups map[dataToolGroup]bool) []toolkit.Tool {
	filtered := make([]toolkit.Tool, 0, len(allTools))
	for _, tool := range allTools {
		group, exists := dataToolGroupMap[tool.Function.Name]
		if !exists || groups[group] {
			filtered = append(filtered, tool)
		}
	}
	return filtered
}

func appendAgentParityTools(tools []toolkit.Tool) []toolkit.Tool {
	for _, def := range []struct {
		name        string
		description string
	}{
		{"SendDingDingMessage", "将指定标题和内容以 Markdown 形式发送到钉钉机器人。等同于 SendToDingDing。"},
		{"SendFeishuMessage", "将指定标题和内容以 Markdown 卡片形式发送到飞书机器人。等同于 SendToFeishu。"},
	} {
		tools = append(tools, toolkit.Tool{
			Type: "function",
			Function: toolkit.ToolFunction{
				Name:        def.name,
				Description: def.description,
				Parameters: &toolkit.FunctionParameters{
					Type: "object",
					Properties: map[string]any{
						"title": map[string]any{
							"type":        "string",
							"description": "消息标题",
						},
						"message": map[string]any{
							"type":        "string",
							"description": "消息正文，通知内容需尽可能精简",
						},
					},
					Required: []string{"title", "message"},
				},
			},
		})
	}

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetHolidayYear",
			Description: "查询指定年份的所有节假日数据，包括日期、名称、连休天数、补班安排等。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"year": map[string]any{
						"type":        "string",
						"description": "查询年份，格式：YYYY。不传则查询当前年份",
					},
				},
			},
		},
	})
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetHolidayBatch",
			Description: "批量查询多个日期的节假日信息。适合需要一次性查询多个日期是否为节假日的场景。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"dates": map[string]any{
						"type":        "string",
						"description": "查询日期列表，多个日期用逗号分隔，格式：YYYY-MM-DD",
					},
				},
				Required: []string{"dates"},
			},
		},
	})

	for _, def := range []struct {
		name        string
		description string
	}{
		{"QueryBasicInfo", "基本资料查询。查询股票、指数、基金、期货、期权、转债、债券、理财、保险等基础信息、发行主体、机构资料、费率、上市地点、上市日期等。"},
		{"QueryFinance", "财务数据查询。查询营业收入、净利润、毛利率、净利率、ROE、ROA、负债率、现金流、市盈率、市净率等财务指标。"},
		{"QueryIndustry", "行业数据查询。查询行业估值、行业财务指标、行业盈利数据、行业行情数据、板块排名等行业维度数据。"},
		{"QueryFutures", "期货期权数据查询。查询期货期权行情、波动率、库存产销、会员持仓、榜单、行权等数据。"},
		{"SelectETF", "ETF智能筛选。按行情、跟踪指数、估值、费率、规模、份额变化等条件筛选ETF。"},
		{"QueryManagement", "公司股东股本查询。查询股本结构、股权结构、股东户数、前十大股东、实控人、质押、高管等。"},
		{"QueryStockConnect", "沪深港通资金流查询。查询北向资金、南向资金、沪股通、深股通、港股通、北向持股变动、AH溢价等。"},
		{"SelectFundManager", "智能选基金经理。根据历史业绩、管理规模、投资风格、风险控制等维度筛选基金经理。"},
		{"SelectConvertibleBond", "智能选可转债。按转股溢价率、正股表现、评级、剩余期限等条件筛选可转债。"},
		{"SelectFundCompany", "智能选基金公司。根据管理规模、旗下产品业绩、投研实力、风险评级等维度筛选基金公司。"},
		{"SelectFund", "智能选基金。根据基金类型、业绩、基金经理、风险、持仓、资产配置等维度筛选基金。"},
		{"SelectFuturesOption", "智能选期货期权。通过行情、波动率、产销、会员持仓、榜单、行权等条件筛选期货期权。"},
		{"SelectHKStock", "智能选港股。通过行情指标、财务指标、行业概念、陆港通等条件筛选港股。"},
		{"SelectUSStock", "智能选美股。通过行情指标、财务指标、行业概念、业绩预测、研报评级等条件筛选美股。"},
		{"QueryFundFinance", "基金理财查询。对基金做业绩、持仓、风险、评级、获奖、基金经理、基金公司综合分析。"},
		{"QueryBusinessData", "公司经营数据查询。查询主营业务构成、主要客户、供应商、参控股公司、股权投资、重大合同等经营数据。"},
	} {
		tools = append(tools, newQueryTool(def.name, def.description, "query"))
	}

	for _, def := range []struct {
		name        string
		description string
	}{
		{"SearchAnnouncement", "公告搜索。搜索A股、港股、基金、ETF等金融标的公告，包括定期财务报告、分红派息、回购增持、资产重组等。"},
		{"StockEarningsReview", "个股业绩点评。获取上市公司业绩点评报告，包含营收分析、利润分析、财务指标解读等深度内容。"},
		{"IndustryResearch", "行业研究报告生成。根据行业关键词生成深度行业研究报告。"},
		{"TrackingReport", "个股或行业跟踪报告。根据股票或行业关键词生成跟踪报告。"},
		{"FinanceDataQuery", "金融数据查询。基于东方财富数据库，支持自然语言查询A股、港股、美股、基金、债券等结构化金融数据。"},
	} {
		tools = append(tools, newSimpleQueryTool(def.name, def.description, "query"))
	}

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetDailyDimensionStats",
			Description: "按维度查询近N日每日异动趋势，支持按股票、行业、概念、异动类型四个维度查询。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"dimension": map[string]any{
						"type":        "string",
						"description": "查询维度：stock=股票，industry=行业，concept=概念，type=异动类型",
					},
					"name": map[string]any{
						"type":        "string",
						"description": "维度名称，如股票名称/代码、行业名称、概念名称、异动类型名称",
					},
					"days": map[string]any{
						"type":        "integer",
						"description": "查询天数，默认30",
					},
				},
				Required: []string{"dimension", "name"},
			},
		},
	})
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTypeStatsByDate",
			Description: "查询某一天的异动类型分布统计，返回该天每种异动类型的利好/利空次数和总次数。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：YYYY-MM-DD",
					},
				},
				Required: []string{"date"},
			},
		},
	})
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetUplimitPlateStocks",
			Description: "获取指定板块的涨停股详情，包括板块内所有涨停股票的代码、名称、连板数、封单比、成交额、市值、概念板块等。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"plate_name": map[string]any{
						"type":        "string",
						"description": "板块名称，如：人工智能、机器人、芯片等",
					},
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：YYYY-MM-DD，默认今天",
					},
				},
				Required: []string{"plate_name"},
			},
		},
	})

	// === 分组与概念标签管理（16 个工具）===
	// 1. GetStockGroups
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockGroups",
			Description: "获取所有股票分组列表，以及每个分组下的股票代码。可用于查看分组结构、确认分组ID。",
			Parameters: &toolkit.FunctionParameters{
				Type:       "object",
				Properties: map[string]any{},
			},
		},
	})
	// 2. CreateStockGroup
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "CreateStockGroup",
			Description: "创建股票分组（按名称查找/创建，已存在则幂等返回）。返回分组ID。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"groupName": map[string]any{
						"type":        "string",
						"description": "分组名称",
					},
				},
				Required: []string{"groupName"},
			},
		},
	})
	// 3. UpdateStockGroup
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "UpdateStockGroup",
			Description: "重命名股票分组。需先获取分组ID（可用 GetStockGroups 查询）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"groupId": map[string]any{
						"type":        "integer",
						"description": "分组ID",
					},
					"groupName": map[string]any{
						"type":        "string",
						"description": "新的分组名称",
					},
				},
				Required: []string{"groupId", "groupName"},
			},
		},
	})
	// 4. DeleteStockGroup
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "DeleteStockGroup",
			Description: "删除股票分组，级联删除该分组下的股票归属关系（不会取消关注股票本身）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"groupId": map[string]any{
						"type":        "integer",
						"description": "分组ID",
					},
				},
				Required: []string{"groupId"},
			},
		},
	})
	// 5. AddStockToGroup
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "AddStockToGroup",
			Description: "将一只股票加入指定分组（按分组名查找/创建，幂等）。仅建立归属关系，不会触发关注动作。" +
				"美股代码 us 前缀会被自动归一化。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 000001.SZ、sh600519、00700.HK、usaapl。",
					},
					"groupName": map[string]any{
						"type":        "string",
						"description": "分组名称，不存在则自动创建。",
					},
				},
				Required: []string{"stockCode", "groupName"},
			},
		},
	})
	// 6. RemoveStockFromGroup
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "RemoveStockFromGroup",
			Description: "将一只股票从指定分组中移出（仅解除归属，不会取消关注）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码",
					},
					"groupName": map[string]any{
						"type":        "string",
						"description": "分组名称",
					},
				},
				Required: []string{"stockCode", "groupName"},
			},
		},
	})
	// 7. BatchMoveStocksToGroup
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "BatchMoveStocksToGroup",
			Description: "批量将多只股票加入同一分组（按分组名查找/创建，幂等）。美股代码 us 前缀自动归一化。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCodes": map[string]any{
						"type":        "array",
						"description": "股票代码列表",
						"items": map[string]any{
							"type": "string",
						},
					},
					"groupName": map[string]any{
						"type":        "string",
						"description": "分组名称，不存在则自动创建",
					},
				},
				Required: []string{"stockCodes", "groupName"},
			},
		},
	})
	// 8. GetStockConcepts
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockConcepts",
			Description: "获取概念标签列表。可选传入 stockCode 只查该股票的概念；不传则返回全部概念-股票归属。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "可选，股票代码，传入则只返回该股票的概念标签",
					},
				},
			},
		},
	})
	// 9. CreateStockConcept
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "CreateStockConcept",
			Description: "创建概念标签（按名称查找/去重创建，已存在则幂等返回）。返回概念ID。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"conceptName": map[string]any{
						"type":        "string",
						"description": "概念名称",
					},
				},
				Required: []string{"conceptName"},
			},
		},
	})
	// 10. UpdateStockConcept
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "UpdateStockConcept",
			Description: "重命名概念标签。重名（忽略大小写）会被拒绝。需先获取概念ID（可用 GetStockConcepts 查询）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"conceptId": map[string]any{
						"type":        "integer",
						"description": "概念ID",
					},
					"conceptName": map[string]any{
						"type":        "string",
						"description": "新的概念名称",
					},
				},
				Required: []string{"conceptId", "conceptName"},
			},
		},
	})
	// 11. DeleteStockConcept
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "DeleteStockConcept",
			Description: "删除概念标签，级联删除该概念下的所有股票归属关系。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"conceptId": map[string]any{
						"type":        "integer",
						"description": "概念ID",
					},
				},
				Required: []string{"conceptId"},
			},
		},
	})
	// 12. AddStockToConcept
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "AddStockToConcept",
			Description: "为一只股票打上概念标签（按概念名查找/去重创建，幂等）。不会触发关注动作。" +
				"美股代码 us 前缀会被自动归一化。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码",
					},
					"conceptName": map[string]any{
						"type":        "string",
						"description": "概念名称，不存在则自动去重创建",
					},
				},
				Required: []string{"stockCode", "conceptName"},
			},
		},
	})
	// 13. RemoveStockFromConcept
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "RemoveStockFromConcept",
			Description: "移除一只股票的概念标签。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码",
					},
					"conceptName": map[string]any{
						"type":        "string",
						"description": "概念名称",
					},
				},
				Required: []string{"stockCode", "conceptName"},
			},
		},
	})
	// 14. BatchAddStocksToConcept
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "BatchAddStocksToConcept",
			Description: "批量为多只股票打上同一概念标签（按概念名查找/去重创建，幂等）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCodes": map[string]any{
						"type":        "array",
						"description": "股票代码列表",
						"items": map[string]any{
							"type": "string",
						},
					},
					"conceptName": map[string]any{
						"type":        "string",
						"description": "概念名称，不存在则自动去重创建",
					},
				},
				Required: []string{"stockCodes", "conceptName"},
			},
		},
	})
	// 15. MergeStockConcepts
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "MergeStockConcepts",
			Description: "合并概念标签：将源概念下的所有股票转移到目标概念（目标不存在则创建），然后删除源概念。用于整理重复/相似的概念。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"sourceConceptName": map[string]any{
						"type":        "string",
						"description": "源概念名称（将被删除）",
					},
					"targetConceptName": map[string]any{
						"type":        "string",
						"description": "目标概念名称（将保留并接收所有股票）",
					},
				},
				Required: []string{"sourceConceptName", "targetConceptName"},
			},
		},
	})
	// 16. ReorganizeStockGroups
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "ReorganizeStockGroups",
			Description: "批量重新整理多只股票的分组归属（一次操作多只股票、多个分组）。可选先清除各股票的现有分组归属再加入新分组。" +
				"assignments 每项为 {stockCode, groupName}。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"assignments": map[string]any{
						"type":        "array",
						"description": "归属分配列表，每项含 stockCode 和 groupName",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"stockCode": map[string]any{"type": "string", "description": "股票代码"},
								"groupName": map[string]any{"type": "string", "description": "目标分组名称"},
							},
						},
					},
					"clearExisting": map[string]any{
						"type":        "boolean",
						"description": "可选，是否先清除各股票现有的全部分组归属，默认 false",
					},
				},
				Required: []string{"assignments"},
			},
		},
	})

	// 提示词模板管理（4 个工具）
	// 1. ListPromptTemplates
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "ListPromptTemplates",
			Description: "查询提示词模板列表。可按名称关键词模糊搜索（如传\"龙头\"可命中\"龙头战法复盘\"）、按类型筛选，为空则返回全部。返回摘要列表（content 截断为 200 字预览）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"name": map[string]any{
						"type":        "string",
						"description": "可选，按模板名称关键词模糊筛选（支持部分匹配）",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "可选，按模板类型筛选（如 system/user）",
					},
				},
			},
		},
	})
	// 2. GetPromptTemplate
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetPromptTemplate",
			Description: "按 ID 获取单个提示词模板的完整内容。当需要查看模板全文时使用。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"id": map[string]any{
						"type":        "integer",
						"description": "模板 ID",
					},
				},
				Required: []string{"id"},
			},
		},
	})
	// 3. SavePromptTemplate
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SavePromptTemplate",
			Description: "创建或更新提示词模板。id > 0 时为更新已有模板，否则为新建。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"id": map[string]any{
						"type":        "integer",
						"description": "可选，模板 ID。提供时为更新，不提供时为新建",
					},
					"name": map[string]any{
						"type":        "string",
						"description": "模板名称",
					},
					"content": map[string]any{
						"type":        "string",
						"description": "模板内容",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "可选，模板类型（如 system/user）",
					},
				},
				Required: []string{"name", "content"},
			},
		},
	})
	// 4. DeletePromptTemplate
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "DeletePromptTemplate",
			Description: "按 ID 删除提示词模板。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"id": map[string]any{
						"type":        "integer",
						"description": "模板 ID",
					},
				},
				Required: []string{"id"},
			},
		},
	})

	return tools
}

func newQueryTool(name, description, queryField string) toolkit.Tool {
	return toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        name,
			Description: description,
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					queryField: map[string]any{
						"type":        "string",
						"description": "自然语言查询语句",
					},
					"page": map[string]any{
						"type":        "integer",
						"description": "分页页码，默认1",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "每页条数，默认10",
					},
				},
				Required: []string{queryField},
			},
		},
	}
}

func newSimpleQueryTool(name, description, queryField string) toolkit.Tool {
	return toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        name,
			Description: description,
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					queryField: map[string]any{
						"type":        "string",
						"description": "自然语言查询语句或关键词",
					},
					"reportDate": map[string]any{
						"type":        "string",
						"description": "仅 StockEarningsReview 可用：报告期，格式YYYY-MM-DD",
					},
				},
				Required: []string{queryField},
			},
		},
	}
}
