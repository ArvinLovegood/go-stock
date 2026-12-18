package localapi

import (
	"sort"
	"strings"
)

// 业务域：把两百多个工具按用户能理解的能力面切开，让第三方客户端只订阅自己需要的部分。
//
// 这是 opt-out 模型——配置里记录「关闭了哪些域」，而不是「开启了哪些域」。
// 理由：新增工具或新增域时，既有用户不会被一份旧配置悄悄挡掉；
// 而"关掉不用的域"才是使用者的真实动作（例如只要行情，不想要下单与推送）。
//
// 域 key 用常量而不是裸字符串，避免配置、日志与前端三处写错。
const (
	DomainQuote     = "quote"
	DomainMarket    = "market"
	DomainSelect    = "select"
	DomainResearch  = "research"
	DomainNews      = "news"
	DomainVariety   = "variety"
	DomainAI        = "ai"
	DomainKnowledge = "knowledge"
	DomainConfig    = "config"
	DomainNotify    = "notify"
	DomainCrypto    = "crypto"
	DomainSystem    = "system"
)

// Domain 是一个业务域的元信息。ToolCount 由注册表实时统计，不写死。
type Domain struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// DomainStatus 是某个业务域的实时状态：有多少工具、当前是否启用、实际可用多少。
//
// 三个数字分开给，是因为"关掉写权限"会让某个域的可用数变少但不为 0 ——
// 只报一个数字，用户会误以为域开关没生效。
type DomainStatus struct {
	Domain
	// ToolCount 是该域的全部工具数（不受权限开关影响）。
	ToolCount int `json:"toolCount"`
	// EnabledToolCount 是当前真正可调用的数量（同时满足域开启 + 分级放行）。
	EnabledToolCount int `json:"enabledToolCount"`
	// Enabled 表示该域是否订阅。
	Enabled bool `json:"enabled"`
}

// allDomains 的顺序即设置页展示顺序：从"看数据"到"改配置"再到"危险能力"，
// 让用户从上往下扫时自然形成风险递增的预期。
var allDomains = []Domain{
	{Key: DomainQuote, Name: "行情与K线", Desc: "实时报价、K线、分时、盘口逐笔、除权、个股资金与板块归属"},
	{Key: DomainMarket, Name: "市场全景", Desc: "指数、涨跌统计、涨停梯队、龙虎榜与游资、板块资金流、两融、异动与题材热度"},
	{Key: DomainSelect, Name: "选股与筛选", Desc: "条件选股、指标筛选、问财自然语言选股、策略热榜"},
	{Key: DomainResearch, Name: "个股研究", Desc: "财务、估值、研报、公告、股东、机构调研与经营数据"},
	{Key: DomainNews, Name: "资讯与政策", Desc: "新闻快讯、政策库、事件、投研与财经日历、宏观数据"},
	{Key: DomainVariety, Name: "基金与其它品种", Desc: "基金/ETF、期货期权、可转债、港美股、汇率"},
	{Key: DomainAI, Name: "AI 分析", Desc: "AI 推荐、深度分析、历史分析报告、金融问答"},
	{Key: DomainKnowledge, Name: "知识与记忆", Desc: "知识库检索、长期记忆、用户画像"},
	{Key: DomainConfig, Name: "配置与自选数据", Desc: "提示词模板、技能、自选分组、概念、交易计划、MCP 服务配置"},
	{Key: DomainNotify, Name: "消息推送", Desc: "钉钉与飞书推送"},
	{Key: DomainCrypto, Name: "数字货币", Desc: "币安/OKX 行情、账户、持仓与订单（含真实下单）"},
	{Key: DomainSystem, Name: "系统与联网", Desc: "时间、交易日历、节假日、联网搜索与网页抓取"},
}

// Domains 返回全部业务域（副本），供设置页与 /api/v1/domains 使用。
func Domains() []Domain {
	return append([]Domain(nil), allDomains...)
}

// DomainName 返回域的中文名；未知 key 原样返回，便于日志排错。
func DomainName(key string) string {
	for _, d := range allDomains {
		if d.Key == key {
			return d.Name
		}
	}
	return key
}

// IsKnownDomain 判断 key 是否合法，用于清洗配置与请求参数。
func IsKnownDomain(key string) bool {
	for _, d := range allDomains {
		if d.Key == key {
			return true
		}
	}
	return false
}

// AllDomainKeys 返回全部域 key（稳定顺序）。
func AllDomainKeys() []string {
	out := make([]string, 0, len(allDomains))
	for _, d := range allDomains {
		out = append(out, d.Key)
	}
	return out
}

// toolDomains 是已知工具到业务域的映射。
//
// 为什么不纯靠关键词规则：工具命名跨了十几家数据源（通达信、东财、同花顺、雪球、
// 华尔街见闻、币安、OKX），同一个词在不同来源含义不同（GetStockChanges 是盘口异动，
// 不是"变更记录"）。显式名单保证归类可 review、可回归测试；关键词只用于兜住
// agent 后续新增的工具，避免新工具掉进"未知"。
var toolDomains = map[string]string{
	// ---- 行情与K线 ----
	"stock_quote":               DomainQuote,
	"stock_kline":               DomainQuote,
	"stock_minute":              DomainQuote,
	"stock_search":              DomainQuote,
	"GetStockKLine":             DomainQuote,
	"GetStockMinuteData":        DomainQuote,
	"GetStockMoneyData":         DomainQuote,
	"GetStockHistoryMoneyData":  DomainQuote,
	"GetStockInfo":              DomainQuote,
	"GetStockCallAuction":       DomainQuote,
	"GetEastMoneyKLine":         DomainQuote,
	"GetEastMoneyKLineWithMA":   DomainQuote,
	"GetTdxMinuteTrend":         DomainQuote,
	"GetTdxTickData":            DomainQuote,
	"GetTdxXDXRInfo":            DomainQuote,
	"GetMACSymbolInfo":          DomainQuote,
	"GetMACDeepQuote":           DomainQuote,
	"GetTdxVolumeProfile":       DomainQuote,
	"GetTdxAuctionDetail":       DomainQuote,
	"GetMACMultiDayTickChart":   DomainQuote,
	"GetWallstreetcnKline":      DomainQuote,
	"GetWallstreetcnMarketReal": DomainQuote,
	"QueryStockPriceInfo":       DomainQuote,
	"QueryStockCodeInfo":        DomainQuote,

	// ---- 市场全景 ----
	"market_overview":                DomainMarket,
	"sector_fund_flow":               DomainMarket,
	"GetMarketData":                  DomainMarket,
	"GetChangeRank":                  DomainMarket,
	"GetDailyChangeStats":            DomainMarket,
	"GetDailyDimensionStats":         DomainMarket,
	"GetTypeStatsByDate":             DomainMarket,
	"GetStockChanges":                DomainMarket,
	"GetStockChangeHistoryList":      DomainMarket,
	"GetStockBillboard":              DomainMarket,
	"GetStockLHBDetail":              DomainMarket,
	"GetLhbSeatDetail":               DomainMarket,
	"GetYYBLHBDetail":                DomainMarket,
	"GetLongTigerList":               DomainMarket,
	"GetActiveCapitalDetail":         DomainMarket,
	"GetUplimitLadder":               DomainMarket,
	"GetUplimitExplodedStocks":       DomainMarket,
	"GetUplimitHotPlates":            DomainMarket,
	"GetUplimitHotStocks":            DomainMarket,
	"GetUplimitPlateStocks":          DomainMarket,
	"GetBkConstituentStocks":         DomainMarket,
	"GetBkFundFlowRank":              DomainMarket,
	"QueryBKDictInfo":                DomainMarket,
	"SearchBk":                       DomainMarket,
	"GetIndustryMoneyRank":           DomainMarket,
	"GetStockConcepts":               DomainMarket,
	"GetStockConceptInfo":            DomainMarket,
	"GetTopicKLine":                  DomainMarket,
	"GetTopicRotation":               DomainMarket,
	"GetTopicStocks":                 DomainMarket,
	"GetHotTopics":                   DomainMarket,
	"GetTopTopics":                   DomainMarket,
	"GetTopicList":                   DomainMarket,
	"SearchTopic":                    DomainMarket,
	"GetTopicDetail":                 DomainMarket,
	"GetTopicEvents":                 DomainMarket,
	"GetTdxGoodsQuotesList":          DomainMarket,
	"HotspotDiscovery":               DomainMarket,
	"GetHotStockList":                DomainMarket,
	"HotStockTable":                  DomainMarket,
	"GetMACBoardList":                DomainMarket,
	"GetMACBoardMembers":             DomainMarket,
	"GetMACCapitalFlow":              DomainMarket,
	"GetMACMarketMonitor":            DomainMarket,
	"GetRzrqRank":                    DomainMarket,
	"GetRzrqTrend":                   DomainMarket,
	"GetStockRZRQInfo":               DomainMarket,
	"GetStockMarginTrading":          DomainMarket,
	"GetMutualTop10Deal":             DomainMarket,
	"QueryStockConnect":              DomainMarket,
	"QueryZhishu":                    DomainMarket,
	"GlobalStockIndexesReadable":     DomainMarket,
	"GetStockOperationDeptTrade":     DomainMarket,
	"GetTdxSymbolBelongBoard":        DomainMarket,
	"AnalyzeTdxUnusualMarketPulse":   DomainMarket,
	"QueryTdxUnusualEvents":          DomainMarket,
	"QueryTdxUnusualHotStocks":       DomainMarket,
	"QueryTdxUnusualNewActiveStocks": DomainMarket,
	"QueryTdxUnusualStockProfile":    DomainMarket,
	"QueryTdxUnusualTypeLeaders":     DomainMarket,

	// ---- 选股与筛选 ----
	"SelectAStock":            DomainSelect,
	"SelectSector":            DomainSelect,
	"FilterStocks":            DomainSelect,
	"SearchStockByIndicators": DomainSelect,
	"QueryIwencai":            DomainSelect,
	"iwencai_query":           DomainSelect,
	"HotStrategyTable":        DomainSelect,

	// ---- 个股研究 ----
	"GetStockFinancialInfo":       DomainResearch,
	"GetStockLatestFinance":       DomainResearch,
	"GetStockQtrMainFinance":      DomainResearch,
	"GetHKStockLatestFinance":     DomainResearch,
	"GetTdxFinanceInfo":           DomainResearch,
	"GetTdxCompanyInfo":           DomainResearch,
	"GetTdxCompanyCategory":       DomainResearch,
	"QueryFinance":                DomainResearch,
	"FinanceDataQuery":            DomainResearch,
	"QueryBasicInfo":              DomainResearch,
	"QueryBusinessData":           DomainResearch,
	"QueryIndustry":               DomainResearch,
	"QueryEvent":                  DomainResearch,
	"QueryInsResearch":            DomainResearch,
	"QueryManagement":             DomainResearch,
	"ComparableCompanyAnalysis":   DomainResearch,
	"GetStockValuationPercentile": DomainResearch,
	"GetIndustryValuation":        DomainResearch,
	"GetStockResearchReport":      DomainResearch,
	"SearchReport":                DomainResearch,
	"IndustryResearch":            DomainResearch,
	"TrackingReport":              DomainResearch,
	"StockEarningsReview":         DomainResearch,
	"GetStockNotice":              DomainResearch,
	"StockNotice":                 DomainResearch,
	"GetStockHolderNum":           DomainResearch,
	"GetStockHolderTrend":         DomainResearch,
	"GetStockOrgBasicInfo":        DomainResearch,
	"GetStockOrgPredict":          DomainResearch,
	"GetStockPredictSummary":      DomainResearch,
	"GetStockBlockTrade":          DomainResearch,
	"GetSecuritiesCompanyOpinion": DomainResearch,
	"SearchInvestor":              DomainResearch,
	"InteractiveAnswer":           DomainResearch,

	// ---- 资讯与政策 ----
	"market_news":             DomainNews,
	"GetNewsListData":         DomainNews,
	"QueryMarketNews":         DomainNews,
	"QueryStockNewsTool":      DomainNews,
	"SearchNews":              DomainNews,
	"GetBiRunNews":            DomainNews,
	"GetBloombergMarketNews":  DomainNews,
	"SearchYahooStockNews":    DomainNews,
	"FinanceSearch":           DomainNews,
	"SearchAnnouncement":      DomainNews,
	"GetPolicyNewsList":       DomainNews,
	"GetPolicyNewsDetail":     DomainNews,
	"SearchGovPolicyLibrary":  DomainNews,
	"GetHotEventList":         DomainNews,
	"GetClsCalendar":          DomainNews,
	"GetInvestCalendar":       DomainNews,
	"GetWallstreetcnCalendar": DomainNews,
	"GetWallstreetcnLives":    DomainNews,
	"GetICFQSDailyReview":     DomainNews,
	"QueryMacro":              DomainNews,
	"GetEconomicData":         DomainNews,
	"GetWorldBankIndicator":   DomainNews,

	// ---- 基金与其它品种 ----
	"GetFundInfo":              DomainVariety,
	"GetFundKLine":             DomainVariety,
	"GetFundHistoryNetValue":   DomainVariety,
	"GetFundTop10Holdings":     DomainVariety,
	"QueryFundFinance":         DomainVariety,
	"QueryFutures":             DomainVariety,
	"GetFuturesPosition":       DomainVariety,
	"SearchFund":               DomainVariety,
	"SearchETF":                DomainVariety,
	"SelectFund":               DomainVariety,
	"SelectFundCompany":        DomainVariety,
	"SelectFundManager":        DomainVariety,
	"SelectETF":                DomainVariety,
	"SelectConvertibleBond":    DomainVariety,
	"SelectFuturesOption":      DomainVariety,
	"SelectHKStock":            DomainVariety,
	"SelectUSStock":            DomainVariety,
	"GetTreasuryExchangeRates": DomainVariety,

	// ---- AI 分析 ----
	"AiRecommendStocks":         DomainAI,
	"ai_recommendations":        DomainAI,
	"ai_recommendation_get":     DomainAI,
	"ai_recommendation_prompts": DomainAI,
	"ai_recommendation_stats":   DomainAI,
	"ai_reports_list":           DomainAI,
	"ai_report_get":             DomainAI,
	"ai_report_latest":          DomainAI,
	"GetAIAnalysisContent":      DomainAI,
	"GetAIAnalysisDetail":       DomainAI,
	"GetAIAnalysisHistory":      DomainAI,
	"FinancialQA":               DomainAI,

	// ---- 知识与记忆 ----
	"SearchKnowledgeBase":  DomainKnowledge,
	"SearchAllKnowledge":   DomainKnowledge,
	"ListKnowledgeBases":   DomainKnowledge,
	"SearchLongTermMemory": DomainKnowledge,
	"GetUserProfile":       DomainKnowledge,
	// 画像的读写在同一个域：否则关掉 knowledge 后仍能通过 config 域改画像，
	// 用户会以为"记忆已经关了"。
	"UpdateUserProfile": DomainKnowledge,

	// ---- 配置与自选数据 ----
	"followed_stocks":            DomainConfig,
	"GetFollowedStocks":          DomainConfig,
	"GetStockGroups":             DomainConfig,
	"prompt_templates_list":      DomainConfig,
	"prompt_template_get":        DomainConfig,
	"ListPromptTemplates":        DomainConfig,
	"GetPromptTemplate":          DomainConfig,
	"skills_list":                DomainConfig,
	"skill_get":                  DomainConfig,
	"GetDailyOperationPlanList":  DomainConfig,
	"GetTradingRecordList":       DomainConfig,
	"GetTradingRecordStatistics": DomainConfig,
	"ListMCPServers":             DomainConfig,
	"ListMCPServerTools":         DomainConfig,
	"GetMCPServerDetail":         DomainConfig,
	"GetMCPToolDetail":           DomainConfig,

	// ---- 系统与联网 ----
	"GetCurrentTime":    DomainSystem,
	"IsTradingDay":      DomainSystem,
	"GetNextTradingDay": DomainSystem,
	"GetHolidayInfo":    DomainSystem,
	"GetHolidayYear":    DomainSystem,
	"GetHolidayBatch":   DomainSystem,
	"WebSearch":         DomainSystem,
	"WebFetch":          DomainSystem,
}

// domainOfTool 返回工具所属业务域。
//
// 分级优先于名字：写工具绝大多数是"改本地配置"，命中 config；
// 高危工具里下单类归 crypto、MCP 服务管理归 config、导出图片归 system。
// 这样即使 agent 将来新增 CreateXxx 工具，也不会因为名字没进名单而落到别处。
func domainOfTool(name, tier string) string {
	if d, ok := toolDomains[name]; ok {
		return d
	}
	switch tier {
	case TierDanger:
		switch {
		case hasAnyToken(name, "Binance", "OKX"):
			return DomainCrypto
		case strings.Contains(name, "MCPServer"):
			return DomainConfig
		case strings.Contains(name, "Image"):
			return DomainSystem
		}
		return DomainSystem
	case TierWrite:
		switch {
		case strings.HasPrefix(name, "Send"):
			return DomainNotify
		case strings.Contains(name, "AiRecommendStocks"):
			return DomainAI
		case hasAnyToken(name, "Binance", "OKX"):
			return DomainCrypto
		default:
			return DomainConfig
		}
	}
	return guessDomainByName(name)
}

// guessDomainByName 是兜底：agent 新增的只读工具还没进名单时，按词干猜一个最接近的域。
// 猜错的代价只是"关域时多关/少关一个工具"，不会越权——权限仍由分级决定。
func guessDomainByName(name string) string {
	contains := func(words ...string) bool { return hasAnyToken(name, words...) }
	switch {
	case contains("Binance", "OKX"):
		return DomainCrypto
	case contains("Knowledge", "Memory", "UserProfile"):
		return DomainKnowledge
	case contains("Prompt", "Skill", "MCPServer", "MCPTool", "StockGroup", "StockConcept", "OperationPlan", "TradingRecord"):
		return DomainConfig
	case contains("Send", "Feishu", "DingDing"):
		return DomainNotify
	case contains("News", "Policy", "Calendar", "Macro", "Economic", "Lives", "Event"):
		return DomainNews
	case contains("Fund", "ETF", "Futures", "Option", "Convertible", "HKStock", "USStock", "ExchangeRate", "Treasury"):
		return DomainVariety
	case contains("Ai", "AI", "Recommend", "Analysis"):
		return DomainAI
	case contains("Select", "Filter", "Iwencai", "Strategy"):
		return DomainSelect
	case contains("Uplimit", "LHB", "LongTiger", "Billboard", "Bk", "Board", "Topic", "Hotspot", "HotStock", "Change", "MoneyRank", "Rzrq", "Margin", "Connect", "Unusual", "Market", "Index", "Zhishu"):
		return DomainMarket
	case contains("KLine", "Minute", "Tick", "Quote", "CallAuction", "XDXR", "Price", "Symbol"):
		return DomainQuote
	case contains("Finance", "Valuation", "Report", "Notice", "Holder", "Org", "Research", "Investor", "Management", "InsResearch"):
		return DomainResearch
	}
	return DomainSystem
}

// hasAnyToken 判断 name 是否包含任意一个词。用词而不是前缀，
// 因为工具名把动词放在前面（GetStockKLine / QueryStockPriceInfo），名词才是分类依据。
func hasAnyToken(name string, words ...string) bool {
	for _, w := range words {
		if w != "" && strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// normalizeDomains 清洗外部传入的域列表：去空、去未知、去重、保持稳定顺序。
func normalizeDomains(list []string) []string {
	if len(list) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(list))
	out := make([]string, 0, len(list))
	for _, raw := range list {
		key := strings.ToLower(strings.TrimSpace(raw))
		if key == "" || !IsKnownDomain(key) {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, key)
	}
	sort.SliceStable(out, func(i, j int) bool {
		// 按 allDomains 的顺序排，保证配置文件与日志可读、可 diff。
		return domainOrderIndex(out[i]) < domainOrderIndex(out[j])
	})
	return out
}

func domainOrderIndex(key string) int {
	for i, d := range allDomains {
		if d.Key == key {
			return i
		}
	}
	return len(allDomains)
}
