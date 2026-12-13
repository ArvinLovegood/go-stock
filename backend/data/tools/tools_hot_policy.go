package tools

import (
	toolkit "go-stock/backend/data/toolkit"
)

// appendHotPolicyTools 从 tools.go 拆分而来：注册该领域的 AI 工具定义（保持原有注册顺序与内容不变）
func appendHotPolicyTools(tools []toolkit.Tool) []toolkit.Tool {
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetHotStockList",
			Description: "获取雪球热门股票排行榜",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"marketType": map[string]any{
						"type":        "string",
						"description": "市场类型：全球(10)、沪深(12)、港股(13)、美股(11)，默认10",
					},
					"size": map[string]any{
						"type":        "integer",
						"description": "返回条数，默认20",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetHotEventList",
			Description: "获取雪球热门话题/事件",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"size": map[string]any{
						"type":        "integer",
						"description": "返回条数，默认20",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetIndustryMoneyRank",
			Description: "获取行业资金流向排名（按行业分类）",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"fenlei": map[string]any{
						"type":        "string",
						"description": "行业分类：0=所有行业,1=行业分类,2=概念板块,3=地域板块，默认1",
					},
					"sort": map[string]any{
						"type":        "string",
						"description": "排序字段：netamount=净流入,netbuy=主力净流入,change=涨跌幅，默认netamount",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "返回条数，默认20",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetLongTigerList",
			Description: "获取龙虎榜数据（营业部排行榜）。龙虎榜在交易日收盘后约17点发布，查询当日须在17点后，17点前或非交易日请传最近一个已发布的交易日期",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "交易日期，格式：2026-03-28。龙虎榜收盘后约17点发布，17点前查当日会无数据，应传上一交易日",
					},
				},
				Required: []string{"date"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetLhbSeatDetail",
			Description: "获取个股某交易日龙虎榜买5卖5席位明细（游资/机构买卖数据），含营业部名称、买卖金额、占总成交比例、席位类型识别（机构专用/北向通道/知名游资/普通营业部）及游资昵称标签。龙虎榜在交易日收盘后约17点发布，查询当日须在17点后，17点前或非交易日请传最近一个已发布的交易日期",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
					"date": map[string]any{
						"type":        "string",
						"description": "交易日期，格式：2026-03-28。龙虎榜收盘后约17点发布，17点前查当日会无数据，应传上一交易日",
					},
				},
				Required: []string{"stockCode", "date"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetBkFundFlowRank",
			Description: "获取板块/概念资金流向主力净流入排名TOP榜（如板块/概念资金流入流出前20名）。支持行业板块与概念板块、净流入榜与净流出榜；查询当天资金流向、板块轮动、主力资金动向时使用。返回板块代码与名称，可用 GetBkConstituentStocks 进一步查看成分股",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"boardType": map[string]any{
						"type":        "string",
						"description": "板块类型：industry=行业板块（默认），concept=概念板块，both=两者都查",
					},
					"direction": map[string]any{
						"type":        "string",
						"description": "方向：inflow=净流入榜，outflow=净流出榜，both=流入流出都查（默认）",
					},
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：2026-09-08，为空取最新快照（非交易日自动回退最近交易日）",
					},
					"topN": map[string]any{
						"type":        "number",
						"description": "返回条数，默认20，最大100",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetBkConstituentStocks",
			Description: "获取板块/概念的成分股列表TOP N，支持按涨跌幅、量比、换手率、总市值、流通市值、主力净流入、主力净流入占比、成交额升序/降序排序（如某板块主力净流入前20的成分股、板块内涨幅榜/换手率榜/市值龙头）。输入板块代码（BK0475，可从 GetBkFundFlowRank 获取）或名称（如 银行、机器人概念）",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"bkCodeOrName": map[string]any{
						"type":        "string",
						"description": "板块/概念代码或名称，如 BK0475、银行、机器人概念",
					},
					"sortBy": map[string]any{
						"type":        "string",
						"description": "排序字段：mainNetInflow=主力净流入（默认）、changePercent=涨跌幅、volumeRatio=量比、turnoverRate=换手率、totalMarketCap=总市值、flowMarketCap=流通市值、mainNetInflowPct=主力净流入占比、dealAmount=成交额",
					},
					"order": map[string]any{
						"type":        "string",
						"description": "排序方向：desc=降序（默认）、asc=升序",
					},
					"topN": map[string]any{
						"type":        "number",
						"description": "返回条数，默认20，最大50",
					},
				},
				Required: []string{"bkCodeOrName"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetPolicyNewsList",
			Description: "获取政府部门最新政策新闻列表（数据来自各部委官网，如发改委/央行/证监会/财政部等82个部门，按日期倒序去重）。支持按部门名称或关键词过滤（如 能源/数据/证监会），也可按关键词检索已入库的历史政策标题。分析政策利好利空、行业影响、政策动向时使用",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"department": map[string]any{
						"type":        "string",
						"description": "部门名称或关键词：支持部门全名（如 国家能源局）及名称关键词（如 能源 命中 国家能源局，数据 命中 国家数据局），为空则聚合全部部门",
					},
					"keyword": map[string]any{
						"type":        "string",
						"description": "标题关键词，如 新能源/人工智能/房地产，非空时检索已入库历史政策",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "返回条数，默认20，最大100",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetPolicyNewsDetail",
			Description: "获取某条政策新闻的详情全文内容（抓取政策原文页面并提取正文，含标题与原文链接）。输入政策新闻列表（GetPolicyNewsList）或政策文件库检索（SearchGovPolicyLibrary）中返回的链接，用于深入分析具体政策条款、实施时间、适用范围等",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"url": map[string]any{
						"type":        "string",
						"description": "政策详情页链接，即 GetPolicyNewsList/SearchGovPolicyLibrary 返回的链接字段（*.gov.cn 域名）",
					},
				},
				Required: []string{"url"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchGovPolicyLibrary",
			Description: "检索国务院政策文件库（sousuo.www.gov.cn 官方权威库，含国务院文件/部门文件/国务院公报等数万份正式政策文件，可查文号、发文机关、发布日期）。支持按发文机关（部门名称或关键词，如 能源/数据局/证监会）过滤。查询国家层面的正式政策文件、红头文件、法律法规原文时优先使用此工具；部委官网的新闻动态用 GetPolicyNewsList",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"keyword": map[string]any{
						"type":        "string",
						"description": "检索关键词，如 人工智能/新能源/住房公积金/新质生产力，为空则按发布时间返回最新文件",
					},
					"department": map[string]any{
						"type":        "string",
						"description": "发文机关：支持部门全名（如 商务部）及名称关键词（如 能源 命中 国家能源局，数据 命中 国家数据局）；含国务院时检索国务院本级文件（如 国务院办公厅）。为空则不过滤",
					},
					"searchField": map[string]any{
						"type":        "string",
						"description": "检索字段：title=按标题（默认），content=按正文全文",
					},
					"category": map[string]any{
						"type":        "string",
						"description": "文件类别：gongwen=国务院文件，bumenfile=部门文件，otherfile=其他文件（政策解读等），gongbao=国务院公报；为空合并全部类别",
					},
					"sortBy": map[string]any{
						"type":        "string",
						"description": "排序方式：score=按相关度（默认），pubtime=按发布时间倒序",
					},
					"page": map[string]any{
						"type":        "number",
						"description": "页码，默认 1，用于翻页获取更多结果",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "每页条数，默认 20，最大 50",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetEconomicData",
			Description: "获取宏观经济数据，包括GDP、CPI、PPI、PMI等",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"dataType": map[string]any{
						"type":        "string",
						"description": "数据类型：gdp=国内生产总值,cpi=居民消费价格指数,ppi=工业生产者出厂价格指数,pmi=采购经理指数",
					},
				},
				Required: []string{"dataType"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetInvestCalendar",
			Description: "获取投资日历，包括财报发布、股东大会、IPO等重要日期事件",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"yearMonth": map[string]any{
						"type":        "string",
						"description": "年月，格式：2026-03，不传则查询当月",
					},
				},
			},
		},
	})
	return tools
}
