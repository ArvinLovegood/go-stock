package tools

import (
	"regexp"
	"strings"

	"github.com/cloudwego/eino/components/tool"
)

type ToolGroup string

const (
	GroupBase          ToolGroup = "base"
	GroupStockAnalysis ToolGroup = "stock_analysis"
	GroupMarket        ToolGroup = "market"
	GroupScreening     ToolGroup = "screening"
	GroupMoneyFlow     ToolGroup = "money_flow"
	GroupNewsResearch  ToolGroup = "news_research"
	GroupAIAnalysis    ToolGroup = "ai_analysis"
	GroupOperations    ToolGroup = "operations"
	GroupCrypto        ToolGroup = "crypto"
)

var toolGroupMap = map[string]ToolGroup{
	"QueryStockCodeInfo":           GroupBase,
	"QueryBKDictInfo":              GroupBase,
	"GetCurrentTime":               GroupBase,
	"GetFollowedStocks":            GroupBase,
	"CleanupStockCodes":            GroupBase,
	"GetHolidayInfo":               GroupBase,
	"GetHolidayYear":               GroupBase,
	"GetHolidayBatch":              GroupBase,
	"IsTradingDay":                 GroupBase,
	"GetNextTradingDay":            GroupBase,
	"CreateAiRecommendStocks":      GroupBase,
	"BatchCreateAiRecommendStocks": GroupBase,
	// 消息推送工具归基础组：无需关键词触发，每次对话对 AI 均可见，
	// 便于 AI 分析完成后主动推送结论到钉钉/飞书
	"SendDingDingMessage": GroupBase,
	"SendToDingDing":      GroupBase,
	"SendFeishuMessage":   GroupBase,
	"SendToFeishu":        GroupBase,

	"GetStockInfo":            GroupStockAnalysis,
	"GetStockKLine":           GroupStockAnalysis,
	"GetEastMoneyKLine":       GroupStockAnalysis,
	"GetEastMoneyKLineWithMA": GroupStockAnalysis,
	"GetStockMinuteData":      GroupStockAnalysis,
	"GetStockFinancialInfo":   GroupStockAnalysis,
	"GetStockHolderNum":       GroupStockAnalysis,
	"GetStockRZRQInfo":        GroupStockAnalysis,
	"GetStockConceptInfo":     GroupStockAnalysis,

	// 批量实时股价：个股行情的基础能力，与 GetStockInfo 同属个股分析组
	"QueryStockPriceInfo": GroupStockAnalysis,

	"QueryEvent": GroupStockAnalysis,

	"QueryBasicInfo": GroupStockAnalysis,

	"QueryFinance": GroupStockAnalysis,

	"QueryIndustry": GroupStockAnalysis,

	"QueryManagement": GroupStockAnalysis,

	"QueryFundFinance":  GroupStockAnalysis,
	"QueryBusinessData": GroupStockAnalysis,

	"GetMarketData":              GroupMarket,
	"GlobalStockIndexesReadable": GroupMarket,
	"GetStockChanges":            GroupMarket,
	"GetStockChangeHistoryList":  GroupMarket,
	"GetDailyChangeStats":        GroupMarket,
	"GetChangeRank":              GroupMarket,
	"GetDailyDimensionStats":     GroupMarket,
	"GetTypeStatsByDate":         GroupMarket,
	"QueryIwencai":               GroupMarket,

	"QueryZhishu": GroupMarket,

	"QueryMacro":               GroupMarket,
	"GetWorldBankIndicator":    GroupMarket,
	"GetTreasuryExchangeRates": GroupMarket,

	"QueryFutures": GroupMarket,

	"QueryStockConnect": GroupMarket,

	"StockEarningsReview": GroupStockAnalysis,

	"FinancialQA": GroupAIAnalysis,

	"GetStockLatestFinance":       GroupStockAnalysis,
	"GetHKStockLatestFinance":     GroupStockAnalysis,
	"GetStockQtrMainFinance":      GroupStockAnalysis,
	"GetStockOrgPredict":          GroupStockAnalysis,
	"GetStockPredictSummary":      GroupStockAnalysis,
	"GetStockValuationPercentile": GroupStockAnalysis,
	"GetStockMarginTrading":       GroupStockAnalysis,
	"GetStockBlockTrade":          GroupStockAnalysis,
	"GetRzrqRank":                 GroupStockAnalysis,
	"GetRzrqTrend":                GroupStockAnalysis,
	"GetStockHolderTrend":         GroupStockAnalysis,
	"GetStockBillboard":           GroupStockAnalysis,
	"GetStockOperationDeptTrade":  GroupStockAnalysis,
	"GetLhbSeatDetail":            GroupStockAnalysis,
	"GetPolicyNewsList":           GroupNewsResearch,
	"GetPolicyNewsDetail":         GroupNewsResearch,
	"SearchGovPolicyLibrary":      GroupNewsResearch,
	"GetStockOrgBasicInfo":        GroupStockAnalysis,
	"ComparableCompanyAnalysis":   GroupStockAnalysis,
	"HotspotDiscovery":            GroupMarket,

	"IndustryResearch": GroupStockAnalysis,

	"TrackingReport": GroupStockAnalysis,

	"FinanceDataQuery": GroupStockAnalysis,

	"FinanceSearch": GroupNewsResearch,

	"SearchReport": GroupNewsResearch,

	"QueryInsResearch": GroupNewsResearch,

	"SearchNews":             GroupNewsResearch,
	"SearchYahooStockNews":   GroupNewsResearch,
	"GetBloombergMarketNews": GroupNewsResearch,

	"SearchInvestor": GroupNewsResearch,

	"SearchAnnouncement": GroupNewsResearch,

	// DeepSeek 联网搜索/网页抓取：通用资讯类能力，归 news_research 常驻组
	"WebSearch": GroupNewsResearch,
	"WebFetch":  GroupNewsResearch,

	"SelectAStock": GroupScreening,

	"SelectSector": GroupScreening,

	"SelectETF":             GroupScreening,
	"SelectFundManager":     GroupScreening,
	"SelectConvertibleBond": GroupScreening,
	"SelectFundCompany":     GroupScreening,
	"SelectFund":            GroupScreening,
	"SelectFuturesOption":   GroupScreening,
	"SelectHKStock":         GroupScreening,
	"SelectUSStock":         GroupScreening,
	"HotStockTable":         GroupScreening,

	"GetStockMoneyData":        GroupMoneyFlow,
	"GetMutualTop10Deal":       GroupMoneyFlow,
	"GetStockHistoryMoneyData": GroupMoneyFlow,
	"GetIndustryMoneyRank":     GroupMoneyFlow,
	"GetBkFundFlowRank":        GroupMoneyFlow,
	"GetBkConstituentStocks":   GroupMoneyFlow,
	"GetMACCapitalFlow":        GroupMoneyFlow,
	"GetFuturesPosition":       GroupMoneyFlow,
	"GetTdxTickData":           GroupMoneyFlow,

	// 本地快讯库检索：与 SearchNews / GetNewsListData 同族的资讯检索能力
	"QueryMarketNews":             GroupNewsResearch,
	"QueryStockNewsTool":          GroupNewsResearch,
	"GetNewsListData":             GroupNewsResearch,
	"GetStockResearchReport":      GroupNewsResearch,
	"GetSecuritiesCompanyOpinion": GroupNewsResearch,
	"StockNotice":                 GroupNewsResearch,
	"GetStockNotice":              GroupNewsResearch,
	"InteractiveAnswer":           GroupNewsResearch,
	"GetInvestCalendar":           GroupNewsResearch,
	"GetClsCalendar":              GroupNewsResearch,
	"GetLongTigerList":            GroupNewsResearch,
	"GetHotStockList":             GroupNewsResearch,
	"GetHotEventList":             GroupNewsResearch,
	"GetUplimitLadder":            GroupNewsResearch,
	"GetUplimitHotPlates":         GroupNewsResearch,
	"GetUplimitHotStocks":         GroupNewsResearch,
	"GetUplimitExplodedStocks":    GroupNewsResearch,
	"GetUplimitPlateStocks":       GroupNewsResearch,

	"GetWallstreetcnLives":      GroupNewsResearch,
	"GetWallstreetcnMarketReal": GroupMarket,
	"GetWallstreetcnKline":      GroupMarket,
	"GetWallstreetcnCalendar":   GroupNewsResearch,

	// 通达信 ICFQS：龙虎榜/游资席位（与 GetLongTigerList 同组）
	"GetStockLHBDetail":      GroupNewsResearch,
	"GetYYBLHBDetail":        GroupNewsResearch,
	"GetActiveCapitalDetail": GroupNewsResearch,

	// 通达信 ICFQS 每日复盘：与龙虎榜/复盘类资讯同组
	"GetICFQSDailyReview": GroupNewsResearch,

	// 通达信 ICFQS：主题投资与轮动
	"GetTopicRotation": GroupMarket,
	"GetHotTopics":     GroupMarket,
	"GetTopTopics":     GroupMarket,
	"GetTopicStocks":   GroupMarket,
	"GetTopicKLine":    GroupMarket,

	// 通达信 MAC：板块/成分/异动/盘口摘要与分时
	"GetMACBoardList":     GroupMarket,
	"GetMACBoardMembers":  GroupMarket,
	"GetMACMarketMonitor": GroupMarket,
	"GetMACSymbolInfo":    GroupMarket,
	"GetTdxMinuteTrend":   GroupMarket,

	// 通达信第二批工具：多日分时/主题投资/商品现货归市场组
	"GetMACMultiDayTickChart": GroupMarket,
	"GetTopicList":            GroupMarket,
	"SearchTopic":             GroupMarket,
	"GetTopicDetail":          GroupMarket,
	"GetTopicEvents":          GroupMarket,
	"GetTdxGoodsQuotesList":   GroupMarket,

	// 通达信主力异动事件查询与统计分析（本地 tdx_unusual_events 表，含北交所）；
	// GroupMarket 关键词已含「异动/异动类型/异动统计」等，可直接触达。
	"QueryTdxUnusualEvents": GroupMarket,

	"AnalyzeTdxUnusualMarketPulse":   GroupMarket,
	"QueryTdxUnusualHotStocks":       GroupMarket,
	"QueryTdxUnusualNewActiveStocks": GroupMarket,
	"QueryTdxUnusualTypeLeaders":     GroupMarket,
	"QueryTdxUnusualStockProfile":    GroupMarket,

	"AiRecommendStocks":    GroupAIAnalysis,
	"GetAIAnalysisHistory": GroupAIAnalysis,
	"GetAIAnalysisDetail":  GroupAIAnalysis,
	"GetAIAnalysisContent": GroupAIAnalysis,

	"SetTradingPrice":                GroupOperations,
	"FollowStock":                    GroupOperations,
	"AddDailyOperationPlan":          GroupOperations,
	"GetDailyOperationPlanList":      GroupOperations,
	"UpdateDailyOperationPlan":       GroupOperations,
	"UpdateDailyOperationPlanStatus": GroupOperations,
	"SearchFund":                     GroupOperations,
	"GetFundInfo":                    GroupOperations,
	"GetEconomicData":                GroupOperations,
	"GetTradingRecordList":           GroupOperations,
	"GetTradingRecordStatistics":     GroupOperations,

	// 分组与概念标签管理（16 个工具）
	"GetStockGroups":          GroupOperations,
	"CreateStockGroup":        GroupOperations,
	"UpdateStockGroup":        GroupOperations,
	"DeleteStockGroup":        GroupOperations,
	"AddStockToGroup":         GroupOperations,
	"RemoveStockFromGroup":    GroupOperations,
	"BatchMoveStocksToGroup":  GroupOperations,
	"GetStockConcepts":        GroupOperations,
	"CreateStockConcept":      GroupOperations,
	"UpdateStockConcept":      GroupOperations,
	"DeleteStockConcept":      GroupOperations,
	"AddStockToConcept":       GroupOperations,
	"RemoveStockFromConcept":  GroupOperations,
	"BatchAddStocksToConcept": GroupOperations,
	"MergeStockConcepts":      GroupOperations,
	"ReorganizeStockGroups":   GroupOperations,

	"MarkdownToImage": GroupOperations,

	// 基金数据（净值/持仓/K线）：与 SearchFund/GetFundInfo 同组，
	// operations 已有关键词「基金/基金代码/基金名称/净值」可触达。
	"GetFundHistoryNetValue": GroupOperations,
	"GetFundKLine":           GroupOperations,
	"GetFundTop10Holdings":   GroupOperations,

	// 通达信 ICFQS：公司资料/财务/归属板块/除权除息与标准财务工具同类，
	// 归入基本面组；关键词已补「公司资料/所属板块/除权/除息/分红/送转」。
	"GetTdxCompanyCategory":   GroupStockAnalysis,
	"GetTdxCompanyInfo":       GroupStockAnalysis,
	"GetTdxFinanceInfo":       GroupStockAnalysis,
	"GetTdxSymbolBelongBoard": GroupStockAnalysis,
	"GetTdxXDXRInfo":          GroupStockAnalysis,
	"GetIndustryValuation":    GroupStockAnalysis,
	"GetStockCallAuction":     GroupStockAnalysis,

	// 订单流时段热力图（本地缓存统计）：个股盘口分析能力，归入个股分析组。
	// 该组属 coreResearchGroups 常驻组，任何非闲聊问题均可见。
	"GetOrderFlowHeatmap":     GroupStockAnalysis,
	"GetOrderFlowDailyReport": GroupStockAnalysis,
	"GetStockOrderFlowReport": GroupStockAnalysis,

	// 通达信第二批工具（gotdx 20261214）：MAC 盘口/成交分布/竞价归个股分析组
	"GetMACDeepQuote":     GroupStockAnalysis,
	"GetTdxVolumeProfile": GroupStockAnalysis,
	"GetTdxAuctionDetail": GroupStockAnalysis,

	"ListPromptTemplates":  GroupBase,
	"GetPromptTemplate":    GroupBase,
	"SavePromptTemplate":   GroupBase,
	"DeletePromptTemplate": GroupBase,

	// MCP 服务管理（读写 mcp_servers / mcp_server_tools）：归入运营组，
	// 关键词补「mcp / 服务器」，避免这些工具对所有问题常驻可见。
	"ListMCPServers":     GroupOperations,
	"GetMCPServerDetail": GroupOperations,
	"CreateMCPServer":    GroupOperations,
	"UpdateMCPServer":    GroupOperations,
	"DeleteMCPServer":    GroupOperations,
	"EnableMCPServer":    GroupOperations,
	"TestMCPServer":      GroupOperations,
	"ListMCPServerTools": GroupOperations,
	"GetMCPToolDetail":   GroupOperations,

	// 币安 USDT-M 永续合约（加密资产/美股永续，24/7 交易）：单独成组，
	// 仅当问题命中加密相关关键词时注入，避免与 A股/港股工具混用。
	"GetBinanceFuturesMarket":      GroupCrypto,
	"GetBinanceFuturesKLine":       GroupCrypto,
	"GetBinanceFuturesDerivatives": GroupCrypto,

	// Bitget 美股永续合约（RWA）：与币安永续同属加密组
	"GetBitgetFuturesMarket":      GroupCrypto,
	"GetBitgetFuturesKLine":       GroupCrypto,
	"GetBitgetFuturesDerivatives": GroupCrypto,

	// OKX（欧易）交易：与币安同属加密组，关键词触发（OKX/欧易/下单等）；
	// 未配置凭证时 IsToolKeyConfigured 会整体过滤。
	"GetOKXAccount":   GroupCrypto,
	"GetOKXPositions": GroupCrypto,
	"GetOKXOrders":    GroupCrypto,
	"PlaceOKXOrder":   GroupCrypto,
	"CancelOKXOrder":  GroupCrypto,

	// 币安（Binance USDT-M 合约）交易：同属加密组，关键词触发（币安/合约/下单等）。
	"GetBinanceAccount":   GroupCrypto,
	"GetBinancePositions": GroupCrypto,
	"GetBinanceOrders":    GroupCrypto,
	"PlaceBinanceOrder":   GroupCrypto,
	"CancelBinanceOrder":  GroupCrypto,

	// 币润快讯（bi.run）：加密/交易所公告/宏观等综合资讯
	"GetBiRunNews": GroupCrypto,
}

type groupKeywords struct {
	group    ToolGroup
	keywords []string
}

var groupKeywordsList = []groupKeywords{
	{GroupStockAnalysis, []string{
		"股票", "股价", "行情", "K线", "k线", "日K", "周K", "月K", "分钟线",
		"分时", "实时", "价格", "涨跌", "成交量", "成交额",
		"集合竞价", "竞价", "开盘竞价", "收盘竞价", "竞价明细",
		"财务", "报表", "营收", "利润", "ROE", "PE", "PB", "EPS",
		"毛利率", "净利率", "现金流", "负债率",
		"行业估值", "行业排名", "行业盈利",
		"股东", "持股", "融资融券", "融券", "融资", "杠杆", "两融", "走势",
		"股本结构", "股东户数", "实控人", "前十大股东",
		"概念", "板块归属", "所属概念",
		"业绩预告", "增发", "配股", "质押", "解禁", "调研", "监管函",
		"基本资料", "上市日期", "基金资料", "费率", "合约信息",
		"公司资料", "公司简介", "所属板块", "分红", "送转", "除权", "除息",
		"主营业务", "主要客户", "供应商", "参控股", "股权投资", "重大合同",
		"基金业绩", "基金持仓", "基金风险", "基金评级", "基金获奖",
		"业绩点评", "财报分析", "业绩报告", "营收分析", "利润分析", "季报", "年报", "中报",
		"行业研究", "行业报告", "产业分析", "行业深度", "行业趋势",
		"跟踪报告", "个股跟踪", "行业跟踪", "动态跟踪", "最新动态跟踪",
		"查数", "金融数据查询", "数据查询", "指标查询", "估值数据", "行情数据查询",
		"诊断", "评估", "估值",
		"技术面", "基本面", "MACD", "KDJ", "RSI", "布林", "BOLL",
		"均线", "MA5", "MA10", "MA20", "MA60", "MA120",
		"前复权", "后复权", "复权",
		"可比公司", "对标公司", "同行对比", "行业对标",
		"机构预测", "券商预测", "目标价", "一致性预期",
		"分析一下", "分析",
	}},
	{GroupMarket, []string{
		"大盘", "市场", "指数", "行情", "涨跌分布", "涨停", "跌停",
		"上涨家数", "下跌家数", "申购", "新股",
		"异动", "火箭发射", "快速反弹", "大笔买入", "封涨停",
		"加速下跌", "高台跳水", "大笔卖出", "封跌停",
		"大单托盘", "大单压盘", "主力买入", "主力卖出", "高位回落", "低位回升",
		"通达信异动", "异动事件",
		"全球指数", "道琼斯", "纳斯达克", "标普", "恒生", "日经",
		"异动统计", "异动趋势", "异动排行", "异动排名", "异动次数",
		"利好", "利空", "异动类型", "异动分布",
		"问财", "同花顺", "行情查询", "行情数据",
		"热点", "题材", "市场热点", "热点发现", "热点板块",
		"指数行情", "指数点位", "沪深300", "创业板指", "中证500",
		"宏观", "GDP", "CPI", "PPI", "PMI", "社融", "M2", "LPR", "世界银行", "汇率", "美元", "通胀", "失业率",
		"期货", "期权", "波动率", "持仓", "行权",
		"北向资金", "南向资金", "沪深港通", "沪股通", "深股通", "港股通", "AH溢价",
	}},
	{GroupScreening, []string{
		"筛选", "选股", "过滤", "条件选股", "指标选股",
		"智能选股",
		"选板块", "板块排行", "板块筛选",
		"选ETF", "ETF筛选",
		"选基金经理", "基金经理筛选", "基金经理排名",
		"选可转债", "可转债筛选", "可转债溢价率",
		"选基金公司", "基金公司筛选", "基金公司排名",
		"选基金", "基金筛选", "基金排名",
		"选期货期权", "期货筛选", "期权筛选",
		"选港股", "港股筛选", "港股排行",
		"选美股", "美股筛选", "美股排行",
		"形态选股", "MACD金叉", "KDJ金叉", "放量突破",
		"连涨", "连跌", "多头排列", "空头排列",
		"板块", "概念", "ETF",
		"热门策略", "热门股票", "策略",
	}},
	{GroupMoneyFlow, []string{
		"资金", "流入", "流出", "净流入", "净流出",
		"北向", "南向", "沪股通", "深股通", "港股通",
		"主力", "机构", "外资",
		"行业资金", "板块资金", "概念资金", "资金流向",
		"成分股", "板块成分", "概念成分",
	}},
	{GroupNewsResearch, []string{
		"新闻", "资讯", "消息", "公告", "研报", "研究报告", "彭博", "Bloomberg",
		"最新动态", "政策动态", "行业趋势",
		"政策", "部委", "国务院", "政策利好", "政策利空",
		"券商", "机构观点", "分析师", "评级",
		"投资评级", "目标价", "行业分析", "深度分析",
		"ESG", "信用评级", "主体评级", "基金评级", "券商金股", "业绩预测",
		"互动", "问答", "投资者互动",
		"投资者关系", "业绩说明会", "路演", "投资者调研", "分析师会议", "投关活动",
		"公告搜索", "分红公告", "回购公告", "重组公告", "定期报告",
		"资讯搜索", "金融资讯", "舆情监控", "热点捕捉", "研报速览", "公告精读",
		"日历", "财报日", "股东大会", "IPO",
		"龙虎榜", "营业部", "游资", "席位",
		"涨停", "连板", "梯队", "涨停复盘", "涨停板块", "炸板", "封板",
		"热门板块", "板块热度", "板块轮动", "主线题材", "接力板块",
		"个股热度", "热门个股", "人气股", "关注度",
		"封板失败", "开板", "破板",
		"热门话题", "热点事件", "雪球",
		"华尔街见闻", "见闻快讯", "全球快讯", "7x24",
		"美元指数", "非农", "美联储", "降息", "加息", "通胀数据",
		"财经日历", "经济数据公布", "重要数据",
	}},
	{GroupAIAnalysis, []string{
		"AI分析", "AI推荐", "AI 分析", "AI 推荐",
		"历史分析", "分析报告", "分析记录",
		"推荐股票", "买入评级", "增持评级", "减持评级",
		"金融问答", "智能问答", "FinancialQA",
		"GetAIAnalysis", "AiRecommendStocks",
	}},
	{GroupOperations, []string{
		"预警", "价位", "开仓", "止盈价", "止损价", "成本价",
		"钉钉", "飞书", "QQ", "通知", "推送", "发送消息",
		"mcp", "服务器", "工具列表", "工具详情",
		"基金", "基金代码", "基金名称", "净值",
		"GDP", "CPI", "PPI", "PMI", "宏观经济",
		"关注", "自选", "加自选", "加入分组", "设置概念", "概念标签", "归类", "持仓", "持仓量",
		"交易日志", "交易记录", "盈亏",
		"操作计划", "每日计划", "操作方案", "明日操作", "明天操作", "盘中预警",
		"生成图片", "转成图片", "转为图片", "导出图片", "保存为图片", "图片形式", "长图", "渲染图片", "markdown转图片",
	}},
	{GroupCrypto, []string{
		"币安", "币安合约", "币安永续", "永续", "永续合约", "合约行情",
		"USDT", "USDC", "加密货币", "数字货币", "加密资产", "加密",
		"比特币", "以太坊", "狗狗币", "瑞波币", "山寨币", "主流币",
		"BTC", "ETH", "SOL", "BNB", "DOGE",
		"美股永续", "美股合约", "资金费率", "未平仓", "多空比", "bn:",
		"OKX", "欧易", "ok:", "挂单", "撤单", "杠杆", "开多", "开空", "平仓",
		"币润", "交易所公告",
	}},
}

// MatchedToolGroups 仅返回问题中「显式命中关键词」的工具组（始终含 base 组），不含常驻的
// coreResearchGroups。供复杂度/执行模式判定使用：常驻组给的是「能力上限」而非「问题真实涉及的
// 领域数」，用它计数会把任何问题都误判成横跨多领域的高复杂度任务。
func MatchedToolGroups(question string) map[ToolGroup]bool {
	matched := map[ToolGroup]bool{
		GroupBase: true,
	}

	lowerQ := strings.ToLower(question)

	for _, gk := range groupKeywordsList {
		for _, kw := range gk.keywords {
			if strings.Contains(lowerQ, strings.ToLower(kw)) {
				matched[gk.group] = true
				break
			}
		}
	}

	return matched
}

// coreResearchGroups 常驻核心工具组：个股分析 / 行情 / 资讯 / 选股 / 资金流。
//
// 这五类是所有问题都可能用到的基础研究能力，故对任何问题都常驻注入，与用户措辞无关——
// 否则一旦问得模糊就会缺失对应工具。刻意不含 GroupOperations（自选/持仓/操作计划/分组与
// MCP 管理）、GroupAIAnalysis（AI 荐股/历史分析）与 GroupCrypto（币安永续）：
// 这几类需要用户明确指令才该启用，常驻只会平白占用工具 schema 的上下文预算。
var coreResearchGroups = []ToolGroup{
	GroupStockAnalysis,
	GroupMarket,
	GroupNewsResearch,
	GroupScreening,
	GroupMoneyFlow,
}

// chitchatPatterns 问候/致谢/身份询问类开场白（前缀匹配，忽略大小写）。
//
// 仅当问题未命中任何领域关键词组时才做闲聊判定（见 ClassifyQuestion），
// 因此不会误伤「你好，帮我分析下茅台」这类问候+正事的混合输入——后者已命中
// stock_analysis 组，走正常分组路径。
var chitchatPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)^(你好|您好|哈喽|哈罗|hello+|hi+|嗨|在吗|在么|早安|早上好|中午好|下午好|晚上好|晚安|再见|拜拜|谢谢|多谢|感谢|辛苦了?)[，,。！!~？?\s]*`),
	regexp.MustCompile(`^(你是谁|你叫什么(名字)?|介绍一下?你自己?|介绍下自己|说说你自己|用一句话介绍|你能做什么|你会什么|你有什么功能|你能干什么)`),
}

// IsChitchatQuestion 判断是否为纯闲聊/问候/身份询问（无实际数据处理诉求）。
// 闲聊开场白都很短，长问题不参与判定，避免误伤长输入。
func IsChitchatQuestion(question string) bool {
	q := strings.TrimSpace(question)
	if q == "" {
		return true
	}
	if len([]rune(q)) > 40 {
		return false
	}
	for _, re := range chitchatPatterns {
		if re.MatchString(q) {
			return true
		}
	}
	return false
}

// ClassifyQuestion 决定某个问题要注入哪些工具组。
//
// coreResearchGroups 常驻；关键词匹配只做增量，用于额外放开运营/加密/AI 分析等
// 需要用户明确指令才该启用的分组。纯闲聊/问候（「你好」）不注入研究组——
// 问候语没必要背着 180+ 工具 schema；DeepAgents 下其余工具仍可经 ToolSearch
// 动态检索兜底，React/PlanExecute 下闲聊也确实用不到数据工具。
func ClassifyQuestion(question string) map[ToolGroup]bool {
	matched := MatchedToolGroups(question)

	// 未命中任何领域关键词且是闲聊开场白 → 仅保留 base 组
	if len(matched) == 1 && IsChitchatQuestion(question) {
		return matched
	}

	for _, g := range coreResearchGroups {
		matched[g] = true
	}

	return matched
}

func FilterToolsByGroups(allTools []tool.BaseTool, groups map[ToolGroup]bool) []tool.BaseTool {
	var filtered []tool.BaseTool
	for _, t := range allTools {
		// 外部 MCP 工具属 ToolSearch 动态检索池，不参与静态分组裁剪：
		// 否则一旦其名称与内置工具重名，会被当作内置工具按分组剔除。
		if IsDynamicTool(t) {
			filtered = append(filtered, t)
			continue
		}
		info, err := t.Info(nil)
		if err != nil {
			filtered = append(filtered, t)
			continue
		}
		group, exists := toolGroupMap[info.Name]
		if !exists || groups[group] {
			filtered = append(filtered, t)
		}
	}
	return filtered
}

// alwaysVisibleTools 有意不参与分组裁剪的工具（key=工具名，value=原因）。
//
// 这些工具跨领域，任何问题都可能用到：知识库/长期记忆随时可能被引用，用户画像
// 决定个性化回答口径。一旦按问题裁剪，会出现「用户明确问知识库却检索不到」的
// 体验回退，故保持常驻（代价是每轮固定占用少量 schema token）。
// 新增工具默认应显式分组；确需常驻则在此登记并写明原因。
var alwaysVisibleTools = map[string]string{
	"SearchStockByIndicators": "自然语言指标选股是跨场景入口级能力：个股验证、策略回溯、对比筛选都可能用到，不依赖问题措辞命中选股关键词",
	"FilterStocks":            "自然语言条件过滤股票，与指标选股同属入口级筛选能力，个股验证/对比场景随时可能用到",
	"SearchBk":                "板块/概念/指数整体查询，分析个股所属板块强弱或轮动时随时可能用到",
	"SearchETF":               "ETF 整体查询，ETF 是行情/轮动/替代持仓讨论的常用载体，跨场景可用",
	"HotStrategyTable":        "热门策略表提供市场当前有效策略概览，机会发现类问题常隐式依赖，不依赖措辞命中",
	"SearchKnowledgeBase":     "知识库检索可能被任何问题引用",
	"ListKnowledgeBases":      "需要先列出知识库再决定检索哪一个",
	"SearchAllKnowledge":      "跨全部知识源与长期记忆的统一检索入口",
	"SearchLongTermMemory":    "长期记忆可能被任何问题引用",
	"GetUserProfile":          "个性化回答需读取用户偏好画像",
	"UpdateUserProfile":       "对话中可能随时更新用户偏好画像",
}

// IsToolGrouped 判断工具是否已被显式纳入分组体系（分组裁剪或常驻白名单）。
//
// FilterToolsByGroups 对未登记工具一律保留（向后兼容），因此「忘记登记」不会报错，
// 只会让该工具对所有问题常驻可见。装配层与守护测试用本函数把这种静默失效暴露出来。
func IsToolGrouped(name string) bool {
	if _, ok := toolGroupMap[name]; ok {
		return true
	}
	_, ok := alwaysVisibleTools[name]
	return ok
}

// IsAlwaysVisibleTool 判断工具是否属于跨领域常驻白名单（知识库/长期记忆/画像）。
// 主要供 FilterToolsByGroups 等装配层判定跨领域常驻集合。
func IsAlwaysVisibleTool(name string) bool {
	_, ok := alwaysVisibleTools[name]
	return ok
}
