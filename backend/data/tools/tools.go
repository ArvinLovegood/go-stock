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
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchStockByIndicators",
			Description: "根据自然语言问句筛选股票（东方财富AI选股，问财回退）。问句语义覆盖面极广，支持：范围（市场板块、上市时间、概念风格、行业、地区、指数成份、企业性质等）；基本面（估值、每股指标、盈利能力、成长能力、资产负债、股东户数、分红等各类财务指标）；行情技术面（MACD/KDJ/RSI/BOLL等技术指标，各类K线形态、量价形态，主力净流入/沪深股通/DDX等资金流向，换手率、量比、创阶段新高/新低、涨停、竞价异动等）；消息面（限售解禁、定增重组、股权质押、商誉、业绩预告、机构调研评级、龙虎榜、融资融券、监管函/风险警示等）；人气&涨停（人气排名、连板、N天M板、涨停方式、封单强度、曾涨停等）。同一时段多条件用「且」连接，支持相对时间表述（今日/近3日/上周/近一月等）。支持多只股票查询（用,分隔）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"words": map[string]any{
						"type":        "string",
						"description": "选股问句，可组合范围/基本面/行情技术面/消息面/人气涨停等各大类条件；同一时段多条件用「且」连接，支持相对时间表述，如：上周涨停且放量 且 市盈率小于30。",
					},
				},
				Required: []string{"words"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchBk",
			Description: "根据自然语言问句查询板块/概念/指数整体数据（东方财富AI选股）。支持按涨幅排名、资金流向、市盈率等条件筛选板块。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"words": map[string]any{
						"type":        "string",
						"description": "板块/概念/指数问句，多条件用「且」连接，如：半导体概念 且 今日涨幅大于1%。",
					},
				},
				Required: []string{"words"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchETF",
			Description: "根据自然语言问句查询ETF数据（东方财富AI选股）。支持按涨幅、规模、行业主题等条件筛选ETF。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"words": map[string]any{
						"type":        "string",
						"description": "ETF问句，多条件用「且」连接，如：科创50ETF 且 规模大于100亿。",
					},
				},
				Required: []string{"words"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockKLine",
			Description: "获取股票日K线数据。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"days": map[string]any{
						"type":        "string",
						"description": "日K数据条数",
					},
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码（A股：sh,sz开头;港股hk开头,美股：us开头）。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"days", "stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetEastMoneyKLine",
			Description: "获取股票 K 线数据。支持日/周/月/季/年 K 线及 1/5/15/30/60 分钟线，可选前复权(qfq)或后复权(hfq)。股票代码格式：A股 000001.SZ、600000.SH，港股 00700.HK 等。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码。A股如 000001.SZ、600000.SH；港股如 00700.HK。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
					"kLineType": map[string]any{
						"type":        "string",
						"description": "K 线类型：day/日/101=日K，week/周/102=周K，month/月/103=月K，quarter/季/104=季K，halfYear/半年/105=半年K，year/年/106=年K；分钟线：1/5/15/30/60/120。",
					},
					"adjustFlag": map[string]any{
						"type":        "string",
						"description": "复权类型，仅日K有效：空=不复权，qfq=前复权，hfq=后复权。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "获取 K 线根数（日K为天数，周K为周数，月K为月数，分钟为天数内分钟数等）。",
					},
				},
				Required: []string{"stockCode", "kLineType", "limit"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetEastMoneyKLineWithMA",
			Description: "获取股票 K 线数据并带多条均线（SMA，按收盘价计算）。用于技术分析时同时查看 K 线与均线。股票代码格式同 GetEastMoneyKLine。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码。A股如 000001.SZ、600000.SH；港股如 00700.HK。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
					"kLineType": map[string]any{
						"type":        "string",
						"description": "K 线类型：day/日/101=日K，week/周/102=周K，month/月/103=月K；分钟线：1/5/15/30/60/120。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "获取 K 线根数（如 60 表示最近 60 根）。",
					},
					"maPeriods": map[string]any{
						"type":        "string",
						"description": "均线周期，逗号分隔，如 \"5,10,20,60\"。不传则默认 5,10,20,60,120。",
					},
				},
				Required: []string{"stockCode", "kLineType", "limit"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "InteractiveAnswer",
			Description: "获取投资者与上市公司互动问答的数据,反映当前投资者关注的热点问题",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"page": map[string]any{
						"type":        "string",
						"description": "分页号",
					},
					"pageSize": map[string]any{
						"type":        "string",
						"description": "分页大小",
					},
					"keyWord": map[string]any{
						"type":        "string",
						"description": "搜索关键词（可输入股票名称或者当前热门板块/行业/概念/标的/事件等）",
					},
				},
				Required: []string{"page", "pageSize"},
			},
		},
	})

	//tools = append(tools, Tool{
	//	Type: "function",
	//	Function: ToolFunction{
	//		Name:        "QueryBKDictInfo",
	//		Description: "获取所有板块/行业名称或者代码(bkCode,bkName)",
	//	},
	//})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockResearchReport",
			Description: "获取市场分析师的股票研究报告。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "HotStrategyTable",
			Description: "获取当前热门选股策略排行榜（东方财富选股热榜，含各策略近期收益表现）。无需参数，无需额外API Key。",
			Parameters: &toolkit.FunctionParameters{
				Type:       "object",
				Properties: map[string]any{},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "HotStockTable",
			Description: "当前热门股票排名",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"pageSize": map[string]any{
						"type":        "string",
						"description": "分页大小",
					},
				},
				Required: []string{"pageSize"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockMoneyData",
			Description: "今日股票资金流入排名",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"pageSize": map[string]any{
						"type":        "string",
						"description": "分页大小",
					},
				},
				Required: []string{"pageSize"},
			},
		},
	})
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetMutualTop10Deal",
			Description: "获取:北向资金（沪股通、深股通）南向资金（港股通）交易日期对应十大成交股数据（注意：当日数据 17:00–18:00 左右更新）。" +
				"MUTUAL_TYPE=001 表示沪股通十大成交股；" +
				"002 表示港股通(沪)十大成交股；" +
				"003 表示深股通十大成交股；" +
				"004 表示港股通(深)十大成交股。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"mutualType": map[string]any{
						"type": "string",
						"description": "互联互通通道类型：" +
							"001=沪股通十大成交股，" +
							"002=港股通(沪)十大成交股，" +
							"003=深股通十大成交股，" +
							"004=港股通(深)十大成交股",
					},
					"tradeDate": map[string]any{
						"type":        "string",
						"description": "交易日期，格式：YYYY-MM-DD，例如 2026-03-16（注意：当日数据 17:00–18:00 左右更新）",
					},
					"page": map[string]any{
						"type":        "number",
						"description": "页码，从 1 开始，默认 1",
					},
					"pageSize": map[string]any{
						"type":        "number",
						"description": "每页条数，默认 10",
					},
				},
				Required: []string{"mutualType", "tradeDate"},
			},
		},
	})
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockConceptInfo",
			Description: "获取股票所属概念详细信息。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "股票代码,如：601138.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，港股股票以.HK结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"code"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockFinancialInfo",
			Description: "获取股票财务报表信息。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：601138.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，港股股票以.HK结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockHolderNum",
			Description: "获取股票股东人数信息(股东人数与股价比( 注:股票价格通常与股东人数成反比，股东人数越少代表筹码越集中，股价越有可能上涨))。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：601138.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，港股股票以.HK结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockHistoryMoneyData",
			Description: "获取股票历史资金流向数据。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：601138.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，港股股票以.HK结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockRZRQInfo",
			Description: "获取股票融资融券信息，包括融资余额、融券余额、两融余额、融资净买入等。适用于 A 股两融标的。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码。如：601138.SH、000001.SZ 或 sh601138、sz000001。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetIndustryValuation",
			Description: "获取行业/板块平均估值和中值（PE,PEG等）",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"bkName": map[string]any{
						"type":        "string",
						"description": "行业/板块名称,如：半导体",
					},
				},
				Required: []string{"bkName"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxCompanyInfo",
			Description: "通过通达信协议获取股票F10公司资料，包括公司简介、股本结构、财务摘要、除权除息等完整信息。当东方财富F10接口不可用或需要补充数据时可使用此工具。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxFinanceInfo",
			Description: "通过通达信协议获取股票财务信息，包括每股收益、总资产、净资产、营业收入、净利润、股东人数等核心财务指标。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxXDXRInfo",
			Description: "通过通达信协议获取股票除权除息信息，包括分红、配股、送转股等历史记录及股本变动情况。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxSymbolBelongBoard",
			Description: "通过通达信MAC接口获取股票所属板块信息，包括行业板块、概念板块等，以及板块涨跌幅、涨停/跌停家数等数据。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾，港股以.HK结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetMACCapitalFlow",
			Description: "通过通达信MAC接口获取个股资金流向数据，包括今日主力/散户流入流出及净流入、5日主力买卖净额与超大/大/中/小单净流入（单位：元）。主要支持A股。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetFuturesPosition",
			Description: "获取股指期货（IF沪深300/IH上证50/IC中证500/IM中证1000）前20名会员的多空单持仓趋势，" +
				"包括多单/空单持仓量及增减、净持仓（多单-空单）、结算价、现货指数收盘价与基差，可判断期指多空情绪与大盘走势的背离或共振。" +
				"数据为盘后更新（约17:30后），主源东方财富，降级中金所官网。当用户询问期指多空单、股指期货持仓、净持仓、空头增减、市场多空情绪时使用。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"variety": map[string]any{
						"type":        "string",
						"description": "期指品种：IF（沪深300）、IH（上证50）、IC（中证500）、IM（中证1000），也支持中文名如 沪深300。",
					},
					"days": map[string]any{
						"type":        "integer",
						"description": "可选，返回最近多少个交易日，默认 20，最大 120。",
					},
					"includeMembers": map[string]any{
						"type":        "boolean",
						"description": "可选，是否附带最新交易日前20会员持仓明细龙虎榜（中金所），默认 false。",
					},
				},
				Required: []string{"variety"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockLHBDetail",
			Description: "通过通达信ICFQS接口获取个股龙虎榜席位明细，包含上榜日期、上榜类型、买卖方向与排名、营业部/游资名称、买入金额、卖出金额（单位：元）。用于分析游资与机构席位动向、判断资金性质（知名游资/机构专用/深股通等）。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"startDate": map[string]any{
						"type":        "string",
						"description": "可选，开始日期，格式 YYYY-MM-DD 或 YYYYMMDD。留空由服务端决定默认区间。",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "可选，结束日期，格式 YYYY-MM-DD 或 YYYYMMDD。",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，最多返回多少条记录，默认 40，最大 500。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetYYBLHBDetail",
			Description: "通过通达信ICFQS接口按营业部名称查询龙虎榜明细，返回该营业部近期上榜的股票、买卖方向、金额与日期。用于跟踪知名游资营业部的操作轨迹。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"yybName": map[string]any{
						"type":        "string",
						"description": "营业部全称（接口为精确匹配，不支持模糊搜索），如：东方财富证券股份有限公司拉萨团结路第二证券营业部。建议直接使用 GetStockLHBDetail 返回结果中的营业部名称原值。",
					},
					"startDate": map[string]any{
						"type":        "string",
						"description": "可选，开始日期，格式 YYYY-MM-DD 或 YYYYMMDD。",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "可选，结束日期，格式 YYYY-MM-DD 或 YYYYMMDD。",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，最多返回多少条记录，默认 40，最大 500。",
					},
				},
				Required: []string{"yybName"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetActiveCapitalDetail",
			Description: "通过通达信ICFQS接口按游资/席位代码查询其买卖明细（上榜股票、营业部、买卖金额与日期）。用于追踪特定游资席位的操作风格与持仓方向。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "游资或席位代码，如 000066。",
					},
					"startDate": map[string]any{
						"type":        "string",
						"description": "可选，开始日期，格式 YYYY-MM-DD 或 YYYYMMDD。",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "可选，结束日期，格式 YYYY-MM-DD 或 YYYYMMDD。",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，最多返回多少条记录，默认 40，最大 500。",
					},
				},
				Required: []string{"code"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTopicRotation",
			Description: "通过通达信ICFQS接口获取主题/板块轮动排行，返回按涨跌幅排序的主题代码、名称、涨跌幅、日期与排名。用于判断当前市场主线题材、题材轮动方向。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"dataNum": map[string]any{
						"type":        "integer",
						"description": "取数范围：1=前后10 2=前10（默认） 3=前20 4=前30 5=后20 6=后30。",
					},
					"dataType": map[string]any{
						"type":        "integer",
						"description": "排序类型，默认 1，通常保持默认即可。",
					},
					"dataDate": map[string]any{
						"type":        "integer",
						"description": "日期口径，默认 2，通常保持默认即可。",
					},
					"themeType": map[string]any{
						"type":        "string",
						"description": "主题类型，默认 0（全部）。",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，最多返回多少条，默认 30，最大 200。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetHotTopics",
			Description: "通过通达信ICFQS接口获取热门主题列表，每个主题包含主题代码、名称、事件日期、事件驱动描述与详情链接。适合快速了解当前市场最受关注的事件驱动型题材及其逻辑。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，最多返回多少条，默认 20，最大 100。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTopTopics",
			Description: "通过通达信ICFQS接口获取领涨主题排行，返回主题代码与名称（按涨幅排名）。与 GetTopicRotation 搭配可定位最强题材。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"topN": map[string]any{
						"type":        "integer",
						"description": "可选，取前 N 个领涨主题，默认 10，最大 100。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTopicStocks",
			Description: "通过通达信ICFQS接口获取指定主题的关联成分股列表，返回股票代码、名称、入选说明与收录日期。用于把一个题材拆解到具体标的。主题代码可从 GetHotTopics / GetTopTopics / GetTopicRotation 获取。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "主题/板块代码，如 880904。",
					},
					"setcode": map[string]any{
						"type":        "string",
						"description": "主题所属类型代码，默认 2（板块指数）。",
					},
					"page": map[string]any{
						"type":        "integer",
						"description": "可选，页码，默认 1。",
					},
					"size": map[string]any{
						"type":        "integer",
						"description": "可选，每页数量，默认 30，最大 200。",
					},
				},
				Required: []string{"code"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTopicKLine",
			Description: "通过通达信ICFQS接口获取指定主题的历史日线走势，包含日期、指数点位、涨跌幅与成交额，用于判断题材的持续性、是否处于加速或退潮阶段。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "主题/板块代码，如 880904。",
					},
					"setcode": map[string]any{
						"type":        "string",
						"description": "主题所属类型代码，默认 2（板块指数）。",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，最多返回最近多少个交易日，默认 30，最大 250。",
					},
				},
				Required: []string{"code"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetMACBoardList",
			Description: "通过通达信MAC接口获取板块列表（板块指数、涨速、代表个股）。可用于查看当前哪些板块走强、板块内部领涨个股。A股默认 boardType=0（行业板块涨幅榜）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"boardType": map[string]any{
						"type":        "integer",
						"description": "板块类型，默认 0（A股行业板块涨幅榜）。其它取值部分为空，建议保持默认。",
					},
					"market": map[string]any{
						"type":        "string",
						"description": "市场：a=A股（默认，主行情节点）、hk/us=港股美股（扩展行情节点）。",
					},
					"count": map[string]any{
						"type":        "integer",
						"description": "可选，返回条数，默认 50，最大 300。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetMACBoardMembers",
			Description: "通过通达信MAC接口获取指定板块的成分股报价，包含最新价、涨跌幅、换手率、量比、PE(TTM)、成交额，默认按涨速降序。用于查看板块内个股强弱排序与龙头/补涨标的。板块代码可从 GetMACBoardList 或所属板块接口获取（如 880761）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"boardSymbol": map[string]any{
						"type":        "string",
						"description": "板块代码，如 880761。",
					},
					"market": map[string]any{
						"type":        "string",
						"description": "市场：a=A股（默认）、hk/us=港股美股（扩展行情节点）。",
					},
					"sortType": map[string]any{
						"type":        "integer",
						"description": "排序字段类型，默认 14（涨速/涨幅）。",
					},
					"sortOrder": map[string]any{
						"type":        "integer",
						"description": "排序方向，默认 1（降序）。",
					},
					"count": map[string]any{
						"type":        "integer",
						"description": "可选，返回条数，默认 30，最大 200。",
					},
				},
				Required: []string{"boardSymbol"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetMACMarketMonitor",
			Description: "通过通达信MAC接口获取市场实时异动监控列表，包含异动个股代码/名称、时间、异动描述（如封涨停板、封跌停板）、异动值。用于即时发现盘中涨停、跌停、异动个股。非交易时段可能为空。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"market": map[string]any{
						"type":        "string",
						"description": "市场：all=深市+沪市（默认）、sz=深圳、sh=上海、bj=北京。",
					},
					"count": map[string]any{
						"type":        "integer",
						"description": "可选，每个市场返回条数，默认 30，最大 200。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetMACSymbolInfo",
			Description: "通过通达信MAC接口获取个股盘口摘要，包含昨收、今开、最高、最低、最新价、涨跌幅、涨速、成交量、成交额、内盘、外盘、换手率、量比、均价。支持一次查询多只。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxTickData",
			Description: "通过通达信接口获取个股逐笔成交明细统计：成交笔数、总成交量/成交额、主动买/主动卖成交额与主动买占比，并列出成交额最大的若干笔大单（时间、价格、成交量、方向）。用于判断盘中大单资金方向与主力吸筹/派发。A股走标准协议，港美股走MAC协议。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"tradeDate": map[string]any{
						"type":        "string",
						"description": "可选，交易日，格式 YYYY-MM-DD 或 YYYYMMDD。留空为当日。",
					},
					"topN": map[string]any{
						"type":        "integer",
						"description": "可选，大单榜单条数，默认 15，最大 50。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxMinuteTrend",
			Description: "通过通达信接口获取个股分时走势（含当日概览与等间隔采样的分时点），可用于盘中分时形态判断（如分时均线支撑、尾盘拉升）。A股走标准协议，港美股走MAC协议。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"tradeDate": map[string]any{
						"type":        "string",
						"description": "可选，历史交易日，格式 YYYY-MM-DD 或 YYYYMMDD。留空为当日。",
					},
					"points": map[string]any{
						"type":        "integer",
						"description": "可选，分时采样点数量，默认 30，最大 100。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxCompanyCategory",
			Description: "通过通达信协议获取股票F10分类信息。不传category参数时返回所有可用分类名称列表；传入category参数时返回该分类的详细内容。可用分类包括：最新提示、公司概况、财务分析、股本结构、股东研究、机构持股、分红融资、高管治理、资金动向、资本运作、热点题材、公司公告、公司报道、经营分析、行业分析、研报评级。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
					},
					"category": map[string]any{
						"type":        "string",
						"description": "F10分类名称，如：公司概况、财务分析、股本结构、股东研究、机构持股、分红融资、高管治理、资金动向、资本运作、热点题材、公司公告、公司报道、经营分析、行业分析、研报评级、最新提示。不传或为空时返回所有可用分类列表。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	//tools = append(tools, Tool{
	//	Type: "function",
	//	Function: ToolFunction{
	//		Name:        "CailianpressWeb",
	//		Description: "财经新闻资讯搜索",
	//		Parameters: &FunctionParameters{
	//			Type: "object",
	//			Properties: map[string]any{
	//				"searchWords": map[string]any{
	//					"type": "string",
	//					"description": "搜索关键词（不要使用分隔符如空格逗号），为空时返回最新10条新闻资讯" +
	//						"板块/概念名称：半导体\n" +
	//						"股票名称：中科曙光\n" +
	//						"政策：十五五规划\n",
	//				},
	//			},
	//			Required: []string{},
	//		},
	//	},
	//})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetNewsListData",
			Description: "获取新闻资讯",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"keyWord": map[string]any{
						"type":        "string",
						"description": "搜索时的关键词，可为空",
					},
					"startTime": map[string]any{
						"type":        "string",
						"description": "开始时间（如：2026-02-23 00:00:00）",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "每页条数（未传 page/pageSize 时生效，默认 20）",
					},
					"page": map[string]any{
						"type":        "number",
						"description": "页码，从 1 开始",
					},
					"pageSize": map[string]any{
						"type":        "number",
						"description": "每页条数，与 page 配合使用",
					},
				},
				Required: []string{"startTime"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GlobalStockIndexesReadable",
			Description: "获取全球主要指数概览，并输出为 AI 易读的 Markdown 结构化文本。",
			Parameters: &toolkit.FunctionParameters{
				Type:       "object",
				Properties: map[string]any{},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SendToDingDing",
			Description: "将指定标题和内容以 Markdown 形式发送到钉钉机器人。用于把分析结果、摘要或通知推送到钉钉群。需在设置中开启钉钉推送并配置机器人 Webhook。通知内容需尽可能精简。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"title": map[string]any{
						"type":        "string",
						"description": "消息标题，会显示为「go-stock {title}」",
					},
					"message": map[string]any{
						"type":        "string",
						"description": "消息正文，支持 Markdown 格式，通知内容需尽可能精简",
					},
				},
				Required: []string{"title", "message"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SendToFeishu",
			Description: "将指定标题和内容以 Markdown 卡片形式发送到飞书自定义机器人。用于把分析结果、摘要或通知推送到飞书群。需在设置中开启飞书推送并配置机器人 Webhook（可选填写签名校验 Secret）。通知内容需尽可能精简。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"title": map[string]any{
						"type":        "string",
						"description": "消息标题，会显示为卡片标题「go-stock {title}」",
					},
					"message": map[string]any{
						"type":        "string",
						"description": "消息正文，支持 Markdown 格式，通知内容需尽可能精简",
					},
				},
				Required: []string{"title", "message"},
			},
		},
	})

	//CreateAiRecommendStocks
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "CreateAiRecommendStocks",
			Description: "创建/保存AI推荐股票记录",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"modelName": map[string]any{
						"type":        "string",
						"description": "模型名称",
					},
					"rating": map[string]any{
						"type":        "string",
						"description": "评级(买入:强烈看好，预期显著跑赢行业 / 大盘，涨幅空间大。 增持:依然看好，预期跑赢行业 / 大盘，但强度弱于买入。中性:不看多也不看空，预期基本持平市场 / 行业。减持:不看好，预期跑输行业 / 大盘，建议减仓。卖出:强烈看空，预期大幅跑输，建议回避。)",
					},
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：601138.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，港股股票以.HK结尾，北交所股票以.BJ结尾，",
					},
					"stockName": map[string]any{
						"type":        "string",
						"description": "股票名称",
					},
					"bkCode": map[string]any{
						"type":        "string",
						"description": "板块/行业代码",
					},
					"bkName": map[string]any{
						"type":        "string",
						"description": "板块/概念/行业名称",
					},
					"stockPrice": map[string]any{
						"type":        "string",
						"description": "推荐时股票价格",
					},
					"stockPrePrice": map[string]any{
						"type":        "string",
						"description": "前一交易日股票价格",
					},
					"stockClosePrice": map[string]any{
						"type":        "string",
						"description": "推荐时股票收盘价格",
					},
					"recommendReason": map[string]any{
						"type":        "string",
						"description": "推荐理由/驱动因素/逻辑",
					},
					"recommendBuyPrice": map[string]any{
						"type":        "string",
						"description": "ai建议买入价区间最低价和最高价之间用`-`分隔",
					},
					"recommendBuyPriceMax": map[string]any{
						"type":        "number",
						"description": "ai建议最高买入价",
					},
					"recommendBuyPriceMin": map[string]any{
						"type":        "number",
						"description": "ai建议最低买入价",
					},
					"recommendStopProfitPrice": map[string]any{
						"type":        "string",
						"description": "ai建议止盈价区间最低价和最高价之间用`-`分隔",
					},
					"recommendStopProfitPriceMax": map[string]any{
						"type":        "number",
						"description": "ai建议最高止盈价",
					},
					"recommendStopProfitPriceMin": map[string]any{
						"type":        "number",
						"description": "ai建议最低止盈价",
					},

					"recommendStopLossPrice": map[string]any{
						"type":        "string",
						"description": "ai建议止损价",
					},
					"riskRemarks": map[string]any{
						"type":        "string",
						"description": "风险提示",
					},
					"remarks": map[string]any{
						"type":        "string",
						"description": "操作总结/备注",
					},
				},
				Required: []string{"rating", "stockCode", "stockName", "bkName", "modelName", "recommendReason", "stockPrice"},
			},
		},
	})

	//BatchCreateAiRecommendStocks
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "BatchCreateAiRecommendStocks",
			Description: "批量创建/保存AI推荐股票记录，建议每次批量保存5条记录",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stocks": map[string]any{
						"type": "array",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"modelName": map[string]any{
									"type":        "string",
									"description": "模型名称",
								},
								"rating": map[string]any{
									"type":        "string",
									"description": "评级(买入:强烈看好，预期显著跑赢行业 / 大盘，涨幅空间大。 增持:依然看好，预期跑赢行业 / 大盘，但强度弱于买入。中性:不看多也不看空，预期基本持平市场 / 行业。减持:不看好，预期跑输行业 / 大盘，建议减仓。卖出:强烈看空，预期大幅跑输，建议回避。)",
								},
								"stockCode": map[string]any{
									"type":        "string",
									"description": "股票代码,如：601138.SH。注意 上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，港股股票以.HK结尾，北交所股票以.BJ结尾，",
								},
								"stockName": map[string]any{
									"type":        "string",
									"description": "股票名称",
								},
								"bkCode": map[string]any{
									"type":        "string",
									"description": "板块/行业代码",
								},
								"bkName": map[string]any{
									"type":        "string",
									"description": "板块/概念/行业名称",
								},
								"stockPrice": map[string]any{
									"type":        "string",
									"description": "推荐时股票价格",
								},
								"stockPrePrice": map[string]any{
									"type":        "string",
									"description": "前一交易日股票价格",
								},
								"stockClosePrice": map[string]any{
									"type":        "string",
									"description": "推荐时股票收盘价格",
								},
								"recommendReason": map[string]any{
									"type":        "string",
									"description": "推荐理由/驱动因素/逻辑",
								},
								"recommendBuyPrice": map[string]any{
									"type":        "string",
									"description": "ai建议买入价区间最低价和最高价之间用`-`分隔",
								},
								"recommendBuyPriceMin": map[string]any{
									"type":        "number",
									"description": "ai建议最低买入价",
								},
								"recommendBuyPriceMax": map[string]any{
									"type":        "number",
									"description": "ai建议最高买入价",
								},
								"recommendStopProfitPrice": map[string]any{
									"type":        "string",
									"description": "ai建议止盈价区间最低价和最高价之间用`-`分隔",
								},
								"recommendStopProfitPriceMin": map[string]any{
									"type":        "number",
									"description": "ai建议最低止盈价",
								},
								"recommendStopProfitPriceMax": map[string]any{
									"type":        "number",
									"description": "ai建议最高止盈价",
								},
								"recommendStopLossPrice": map[string]any{
									"type":        "string",
									"description": "ai建议止损价",
								},
								"riskRemarks": map[string]any{
									"type":        "string",
									"description": "风险提示",
								},
								"remarks": map[string]any{
									"type":        "string",
									"description": "操作总结/备注",
								},
							},
						},
					},
				},

				Required: []string{"rating", "stockCode", "stockName", "bkName", "modelName", "recommendReason", "stockPrice"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "AiRecommendStocks",
			Description: "获取近期AI分析/推荐股票明细列表",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"startDate": map[string]any{
						"type":        "string",
						"description": "开始时间（如：2026-02-23 00:00:00）",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "结束时间（如：2026-02-26 23:59:59）",
					},
					"page": map[string]any{
						"type":        "string",
						"description": "分页号（如：1）",
					},
					"pageSize": map[string]any{
						"type":        "string",
						"description": "分页大小(如： 1500)",
					},
					"keyWord": map[string]any{
						"type":        "string",
						"description": "搜索关键词",
					},
				},
				Required: []string{"startDate", "endDate", "page", "pageSize"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "StockNotice",
			Description: "获取上市公司公告列表。可查询一只或多只股票的最新公告（如业绩预告、重大事项、募集资金、减持、增持、监管问题、财务异常等），多只股票用英文逗号分隔。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stock_list": map[string]any{
						"type":        "string",
						"description": "股票代码，多只用英文逗号分隔。例如：600584,600900 或 002046,601138",
					},
				},
				Required: []string{"stock_list"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetSecuritiesCompanyOpinion",
			Description: "获取券商/机构的市场分析观点/要点",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"startDate": map[string]any{
						"type":        "string",
						"description": "开始时间（如：2026-02-23）",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "结束时间（如：2026-02-26）",
					},
				},
				Required: []string{"startDate", "endDate"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetCurrentTime",
			Description: "获取当前本地时间（格式：YYYY-MM-DD HH:mm:ss）及星期几",
			Parameters: &toolkit.FunctionParameters{
				Type:       "object",
				Properties: map[string]any{},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "SetTradingPrice",
			Description: "设置股票的预警价位线（开仓价、止盈价、止损价），用于设置股票的买入价格和风险控制参数。设置后会同步到行情界面显示。" +
				"开仓价：买入的目标价格；止盈价：预期卖出获利价格；止损价：亏损到该价格时必须卖出止损。" +
				"注意：所有价格参数必须为正数，0 表示不设置该价格。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 000001.SZ、600000.SH（沪市）、00700.HK（港股）。注意：上海以.SH结尾，深圳以.SZ结尾，港股以.HK结尾，北交所以.BJ结尾。",
					},
					"entryPrice": map[string]any{
						"type":        "number",
						"description": "开仓价/买入价（目标买入价格），0 表示不设置",
					},
					"takeProfitPrice": map[string]any{
						"type":        "number",
						"description": "止盈价（预期卖出价格），0 表示不设置",
					},
					"stopLossPrice": map[string]any{
						"type":        "number",
						"description": "止损价（亏损止损价格），0 表示不设置",
					},
					"costPrice": map[string]any{
						"type":        "number",
						"description": "成本价（持仓成本价格），0 表示不设置",
					},
				},
				Required: []string{"stockCode", "entryPrice", "takeProfitPrice", "stopLossPrice", "costPrice"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetMarketData",
			Description: "获取市场行情数据，包括指数行情、涨跌分布和今日申购信息",
			Parameters: &toolkit.FunctionParameters{
				Type:       "object",
				Properties: map[string]any{},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "FilterStocks",
			Description: "根据结构化条件筛选股票（东方财富数据中心）。支持技术指标（MACD金叉、KDJ金叉、均线排列等）、多种K线形态、资金流向、人气/关注排名、连涨/连跌天数等；与自然语言选股工具互补。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"keyword": map[string]any{
						"type":        "string",
						"description": "股票名称或代码关键词搜索",
					},
					"page": map[string]any{
						"type":        "integer",
						"description": "页码，默认1",
					},
					"pageSize": map[string]any{
						"type":        "integer",
						"description": "每页条数，默认20",
					},
					"macdGoldenFork": map[string]any{
						"type":        "boolean",
						"description": "MACD金叉",
					},
					"kdjGoldenFork": map[string]any{
						"type":        "boolean",
						"description": "KDJ金叉",
					},
					"breakThrough": map[string]any{
						"type":        "boolean",
						"description": "放量突破",
					},
					"lowFundsInflow": map[string]any{
						"type":        "boolean",
						"description": "低位资金净流入",
					},
					"highFundsOutflow": map[string]any{
						"type":        "boolean",
						"description": "高位资金净流出",
					},
					"breakUpMa5Days": map[string]any{
						"type":        "boolean",
						"description": "向上突破5日均线",
					},
					"longAvgArray": map[string]any{
						"type":        "boolean",
						"description": "均线多头排列",
					},
					"shortAvgArray": map[string]any{
						"type":        "boolean",
						"description": "均线空头排列",
					},
					"upperLargeVolume": map[string]any{
						"type":        "boolean",
						"description": "连涨放量",
					},
					"downNarrowVolume": map[string]any{
						"type":        "boolean",
						"description": "下跌无量",
					},
					"morningStar": map[string]any{
						"type":        "boolean",
						"description": "早晨之星",
					},
					"eveningStar": map[string]any{
						"type":        "boolean",
						"description": "黄昏之星",
					},
					"upNday": map[string]any{
						"type":        "integer",
						"description": "连涨天数：3/5/8天及以上",
					},
					"downNday": map[string]any{
						"type":        "integer",
						"description": "连跌天数：3/5/8/10/14天及以上",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "QueryStockCodeInfo",
			Description: "查询股票/指数信息(名称、代码、拼音、交易所等)",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"searchWord": map[string]any{
						"type":        "string",
						"description": "股票搜索关键词",
					},
				},
				Required: []string{"searchWord"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "QueryStockNews",
			Description: "按关键词搜索相关市场资讯/新闻(财联社)",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"searchWords": map[string]any{
						"type":        "string",
						"description": "搜索关键词(多个关键词使用空格分隔)",
					},
				},
				Required: []string{"searchWords"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockInfo",
			Description: "获取股票详细信息，包括实时行情、基本数据等。支持一次查询多只，将并行请求后合并结果。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码（A股：sh,sz开头;港股hk开头,美股：us开头）。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockMinuteData",
			Description: "获取股票分时数据（当日分钟级成交量和价格）",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如：600519.SH",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockChanges",
			Description: "获取股票异动数据，包括火箭发射、快速反弹、大笔买入、封涨停板、加速下跌、高台跳水、大笔卖出、封跌停板等异动类型。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"changeTypes": map[string]any{
						"type":        "string",
						"description": "异动类型，多个用逗号分隔。如：火箭发射,快速反弹,大笔买入,封涨停板,加速下跌,高台跳水,大笔卖出,封跌停板",
					},
					"pageSize": map[string]any{
						"type":        "integer",
						"description": "每页条数，默认20",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockChangeHistoryList",
			Description: "查询股票异动历史记录。可以根据股票代码、异动类型、日期范围等条件筛选历史异动数据。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码筛选，支持模糊匹配",
					},
					"changeType": map[string]any{
						"type":        "integer",
						"description": "异动类型代码",
					},
					"startDate": map[string]any{
						"type":        "string",
						"description": "开始日期，格式：YYYY-MM-DD",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "结束日期，格式：YYYY-MM-DD",
					},
					"page": map[string]any{
						"type":        "integer",
						"description": "页码，默认1",
					},
					"pageSize": map[string]any{
						"type":        "integer",
						"description": "每页条数，默认20",
					},
				},
				Required: []string{"startDate", "endDate"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetFollowedStocks",
			Description: "获取用户关注/自选的股票列表",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"groupId": map[string]any{
						"type":        "integer",
						"description": "股票分组ID，不传则返回所有关注/自选的股票",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "CleanupStockCodes",
			Description: "扫描 followed_stock 和 group_stock_info 表，把不规范的 stock_code（后缀格式 600938.SH、纯数字 600938、大写 SH600938 等）" +
				"归一化为前缀小写格式（sh600938）。遇到同一只股票两种格式都存在的重复记录，会合并 cost_price/volume 后删除重复。" +
				"建议先以 dryRun=true 预览，确认后再以 dryRun=false 执行实际清理。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"dryRun": map[string]any{
						"type":        "boolean",
						"description": "是否仅预览不修改数据库。true=只扫描返回报告；false=执行实际清理（默认 false）",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "FollowStock",
			Description: "关注（新增自选）一只股票，并可同时设置其附加信息：分组、概念标签、成本价、持仓量、止盈止损价位等。" +
				"分组/概念不存在时自动创建，概念名称忽略大小写去重；美股代码 us 前缀会被自动归一化。" +
				"若该股票已关注，仍会继续设置附加信息（幂等）。" +
				"未传的可选参数会被跳过。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 000001.SZ、sh600519、00700.HK、usaapl。上海.SH、深圳.SZ、港股.HK、北交所.BJ、美股 us 前缀。",
					},
					"groupNames": map[string]any{
						"type":        "string",
						"description": "可选，分组名称，多个用英文逗号分隔（如 白酒,消费）。不存在则自动创建。",
					},
					"conceptNames": map[string]any{
						"type":        "string",
						"description": "可选，概念标签名称，多个用英文逗号分隔（如 AI,芯片,新能源）。自动去重创建。",
					},
					"costPrice": map[string]any{
						"type":        "number",
						"description": "可选，持仓成本价，大于 0 生效。",
					},
					"volume": map[string]any{
						"type":        "integer",
						"description": "可选，持仓数量（股），大于 0 生效。",
					},
					"entryPrice": map[string]any{
						"type":        "number",
						"description": "可选，开仓价（价位线），大于 0 生效。",
					},
					"takeProfitPrice": map[string]any{
						"type":        "number",
						"description": "可选，止盈价（价位线），大于 0 生效。",
					},
					"stopLossPrice": map[string]any{
						"type":        "number",
						"description": "可选，止损价（价位线），大于 0 生效。",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "AddDailyOperationPlan",
			Description: "为指定股票创建一条「每日操作计划」，包含总体判断、多个情景方案（不同价格走势下的操作动作）、操作纪律、总结与风险提示，并可开启盘中价格预警。" +
				"AI 在完成个股分析后，应主动调用此工具将操作建议结构化保存，方便用户在「每日操作计划」页面查看，并在盘中达到触发条件时自动推送通知。" +
				"情景方案的 triggerPriceMin/Max（触发价区间）、stopLossPriceNum（止损价）、target1Min/Max、target2Min/Max 为量化字段，用于盘中预警监控，应尽量填写。" +
				"actionType 取值：buy(买入)/wait(观望)/observe(观察)/stop_loss(止损离场)。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 603986、000001.SZ、sh600519、00700.HK、usaapl。",
					},
					"stockName": map[string]any{
						"type":        "string",
						"description": "股票名称，如 兆易创新。",
					},
					"planDate": map[string]any{
						"type":        "string",
						"description": "计划开始日期，格式 YYYY-MM-DD。不传则默认为今天。",
					},
					"planEndDate": map[string]any{
						"type":        "string",
						"description": "计划结束日期，格式 YYYY-MM-DD。可选，不传或为空表示仅当天有效。",
					},
					"overallJudgment": map[string]any{
						"type":        "string",
						"description": "对该股的总体判断，包括基本面+技术面分析结论、是否可以买、仓位与止损要求等。",
					},
					"summary": map[string]any{
						"type":        "string",
						"description": "一句话总结整体操作方案。",
					},
					"riskWarning": map[string]any{
						"type":        "string",
						"description": "风险提示。可选，不传则使用默认风险提示文案。",
					},
					"enableAlert": map[string]any{
						"type":        "boolean",
						"description": "是否开启盘中价格预警监控，默认 true。开启后盘中每分钟监控实时价，达到触发条件时推送通知。",
					},
					"notifyChannels": map[string]any{
						"type":        "array",
						"description": "通知渠道数组，可选值：app(软件内提醒)、feishu(飞书)、dingding(钉钉)。不传则默认全部渠道。",
						"items": map[string]any{
							"type":        "string",
							"description": "通知渠道：app / feishu / dingding",
						},
					},
					"scenarios": map[string]any{
						"type":        "array",
						"description": "情景方案数组，按不同价格走势给出对应的操作动作。至少一个。",
						"items": map[string]any{
							"type":        "object",
							"description": "单个情景方案",
							"properties": map[string]any{
								"title":            map[string]any{"type": "string", "description": "情景标题，如：情景一：低开/平开在 460-475 区间（最理想）"},
								"condition":        map[string]any{"type": "string", "description": "触发条件描述，如 低开/平开在 460-475 区间"},
								"actionType":       map[string]any{"type": "string", "description": "动作类型：buy(买入)/wait(观望)/observe(观察)/stop_loss(止损离场)", "enum": []string{"buy", "wait", "observe", "stop_loss"}},
								"action":           map[string]any{"type": "string", "description": "动作描述，如 分批买入"},
								"position":         map[string]any{"type": "string", "description": "仓位，如 总仓位1/3"},
								"buyPriceRange":    map[string]any{"type": "string", "description": "买入区间，如 460-470元"},
								"stopLossPrice":    map[string]any{"type": "string", "description": "止损价（文本），如 400元"},
								"target1":          map[string]any{"type": "string", "description": "第一目标，如 500-505元（减仓1/2）"},
								"target2":          map[string]any{"type": "string", "description": "第二目标，如 550-560元（全部止盈）"},
								"strategy":         map[string]any{"type": "string", "description": "策略说明/备注"},
								"isBest":           map[string]any{"type": "boolean", "description": "是否最理想情景，默认 false"},
								"triggerPriceMin":  map[string]any{"type": "number", "description": "情景触发价下限，实时价进入[下限,上限]区间时触发情景提醒。0或省略表示不监控"},
								"triggerPriceMax":  map[string]any{"type": "number", "description": "情景触发价上限"},
								"stopLossPriceNum": map[string]any{"type": "number", "description": "止损价（数值），实时价<=此值触发止损预警。0或省略表示不监控"},
								"target1Min":       map[string]any{"type": "number", "description": "第一目标价下限，实时价>=此值触发目标1达成"},
								"target1Max":       map[string]any{"type": "number", "description": "第一目标价上限"},
								"target2Min":       map[string]any{"type": "number", "description": "第二目标价下限，实时价>=此值触发目标2达成"},
								"target2Max":       map[string]any{"type": "number", "description": "第二目标价上限"},
							},
						},
					},
					"discipline": map[string]any{
						"type":        "array",
						"description": "操作纪律数组，如仓位控制、严格止损等原则。可选。",
						"items": map[string]any{
							"type":        "object",
							"description": "单条操作纪律",
							"properties": map[string]any{
								"principle": map[string]any{"type": "string", "description": "原则，如 仓位控制"},
								"detail":    map[string]any{"type": "string", "description": "说明，如 首次建仓不超过总计划资金的1/3，留足子弹补仓"},
							},
						},
					},
				},
				Required: []string{"stockCode", "stockName", "scenarios"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetDailyOperationPlanList",
			Description: "查询每日操作计划列表，返回 Markdown 格式的计划详情（含情景方案、量化价位、操作纪律等），供 AI 分析。支持按股票代码/名称/日期/状态筛选。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "可选，按股票代码模糊筛选，如 603986",
					},
					"stockName": map[string]any{
						"type":        "string",
						"description": "可选，按股票名称模糊筛选，如 兆易创新",
					},
					"planDate": map[string]any{
						"type":        "string",
						"description": "可选，按计划日期筛选，格式 YYYY-MM-DD，如 2026-07-23",
					},
					"status": map[string]any{
						"type":        "string",
						"description": "可选，按状态筛选：pending=待执行，executing=执行中，done=已完成，cancelled=已取消",
					},
					"page": map[string]any{
						"type":        "number",
						"description": "页码，默认 1",
					},
					"pageSize": map[string]any{
						"type":        "number",
						"description": "每页条数，默认 20，最大 100",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "UpdateDailyOperationPlan",
			Description: "编辑修改已有操作计划（部分更新，仅更新传入的字段，未传入字段保持原值）。需要先通过 GetDailyOperationPlanList 获取计划 ID。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"planId": map[string]any{
						"type":        "number",
						"description": "要编辑的操作计划 ID（必填）",
					},
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码（可选，不传保持原值）",
					},
					"stockName": map[string]any{
						"type":        "string",
						"description": "股票名称（可选，不传保持原值）",
					},
					"planDate": map[string]any{
						"type":        "string",
						"description": "计划开始日期 YYYY-MM-DD（可选，不传保持原值）",
					},
					"planEndDate": map[string]any{
						"type":        "string",
						"description": "计划结束日期 YYYY-MM-DD（可选，不传保持原值。为空表示仅当天有效）",
					},
					"overallJudgment": map[string]any{
						"type":        "string",
						"description": "总体判断（可选，传入则覆盖）",
					},
					"scenarios": map[string]any{
						"type":        "array",
						"description": "情景方案数组（可选，传入则整体覆盖）。结构与 AddDailyOperationPlan 的 scenarios 相同",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"title":            map[string]any{"type": "string", "description": "情景标题"},
								"condition":        map[string]any{"type": "string", "description": "触发条件"},
								"actionType":       map[string]any{"type": "string", "description": "操作类型:buy/sell/watch"},
								"action":           map[string]any{"type": "string", "description": "具体操作"},
								"position":         map[string]any{"type": "string", "description": "仓位"},
								"buyPriceRange":    map[string]any{"type": "string", "description": "买入区间"},
								"stopLossPrice":    map[string]any{"type": "string", "description": "止损价"},
								"target1":          map[string]any{"type": "string", "description": "第一目标"},
								"target2":          map[string]any{"type": "string", "description": "第二目标"},
								"strategy":         map[string]any{"type": "string", "description": "策略说明"},
								"isBest":           map[string]any{"type": "boolean", "description": "是否最优"},
								"triggerPriceMin":  map[string]any{"type": "number", "description": "触发价下限"},
								"triggerPriceMax":  map[string]any{"type": "number", "description": "触发价上限"},
								"stopLossPriceNum": map[string]any{"type": "number", "description": "止损价(数值)"},
								"target1Min":       map[string]any{"type": "number", "description": "目标1下限"},
								"target1Max":       map[string]any{"type": "number", "description": "目标1上限"},
								"target2Min":       map[string]any{"type": "number", "description": "目标2下限"},
								"target2Max":       map[string]any{"type": "number", "description": "目标2上限"},
							},
						},
					},
					"discipline": map[string]any{
						"type":        "array",
						"description": "操作纪律数组（可选，传入则整体覆盖）",
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"principle": map[string]any{"type": "string", "description": "原则"},
								"detail":    map[string]any{"type": "string", "description": "说明"},
							},
						},
					},
					"summary": map[string]any{
						"type":        "string",
						"description": "操作总结（可选）",
					},
					"riskWarning": map[string]any{
						"type":        "string",
						"description": "风险提示（可选）",
					},
					"status": map[string]any{
						"type":        "string",
						"description": "状态（可选）：pending/executing/done/cancelled",
					},
					"enableAlert": map[string]any{
						"type":        "boolean",
						"description": "是否开启盘中预警（可选）",
					},
					"notifyChannels": map[string]any{
						"type":        "array",
						"description": "通知渠道数组（可选）：app/feishu/dingding",
						"items":       map[string]any{"type": "string"},
					},
				},
				Required: []string{"planId"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "UpdateDailyOperationPlanStatus",
			Description: "快速更新操作计划状态。需要计划 ID 和新状态值。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"planId": map[string]any{
						"type":        "number",
						"description": "操作计划 ID",
					},
					"status": map[string]any{
						"type":        "string",
						"description": "新状态：pending=待执行，executing=执行中，done=已完成，cancelled=已取消",
					},
				},
				Required: []string{"planId", "status"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetAIAnalysisHistory",
			Description: "查询历史AI分析报告。可以根据股票代码、股票名称、问题关键词、日期范围等条件筛选历史AI分析记录。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码筛选",
					},
					"stockName": map[string]any{
						"type":        "string",
						"description": "股票名称筛选",
					},
					"question": map[string]any{
						"type":        "string",
						"description": "问题关键词搜索",
					},
					"startDate": map[string]any{
						"type":        "string",
						"description": "开始日期，格式：YYYY-MM-DD",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "结束日期，格式：YYYY-MM-DD",
					},
					"page": map[string]any{
						"type":        "integer",
						"description": "页码，默认1",
					},
					"pageSize": map[string]any{
						"type":        "integer",
						"description": "每页条数，默认10",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTradingRecordList",
			Description: "查询用户交易日志（买入/卖出记录）。可按股票代码或名称关键词、买卖方向、交易日期范围筛选，并支持分页。返回包含盈亏金额、盈亏率等信息。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"keyword": map[string]any{
						"type":        "string",
						"description": "股票代码或名称关键词（可选，模糊匹配）",
					},
					"direction": map[string]any{
						"type":        "string",
						"description": "交易方向筛选：买入 或 卖出，不传则返回全部",
					},
					"startDate": map[string]any{
						"type":        "string",
						"description": "交易时间起始日期，格式：YYYY-MM-DD（可选，含当日）",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "交易时间结束日期，格式：YYYY-MM-DD（可选，含当日）",
					},
					"page": map[string]any{
						"type":        "integer",
						"description": "页码，默认1",
					},
					"pageSize": map[string]any{
						"type":        "integer",
						"description": "每页条数，默认20，最大50",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTradingRecordStatistics",
			Description: "获取用户交易日志的统计概况，包括累计买入/卖出金额、总盈亏、收益率、当前持仓数、持仓成本与市值，以及当日盈亏与收益率。基于全部历史记录按FIFO计算，无需传参。",
			Parameters: &toolkit.FunctionParameters{
				Type:       "object",
				Properties: map[string]any{},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetAIAnalysisDetail",
			Description: "根据ID获取历史AI分析报告的详细内容",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"id": map[string]any{
						"type":        "integer",
						"description": "分析报告ID",
					},
				},
				Required: []string{"id"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetAIAnalysisContent",
			Description: "根据股票代码获取最新的AI分析报告内容",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如：600519.SH、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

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

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockNotice",
			Description: "获取个股公告信息",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCodes": map[string]any{
						"type":        "string",
						"description": "股票代码列表，逗号分隔，如：600519,000001",
					},
				},
				Required: []string{"stockCodes"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchFund",
			Description: "搜索基金信息，支持按基金代码或名称模糊搜索",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"keyword": map[string]any{
						"type":        "string",
						"description": "搜索关键词（基金代码或名称）",
					},
				},
				Required: []string{"keyword"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetFundInfo",
			Description: "获取基金详细信息，包括净值、涨跌幅、评级等",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"fundCode": map[string]any{
						"type":        "string",
						"description": "基金代码，如 000001",
					},
				},
				Required: []string{"fundCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetFundKLine",
			Description: "获取基金K线数据，支持多周期(日K/周K/月K/年K等)。场内基金(ETF/LOF)使用4层数据源fallback，场外基金从东方财富历史净值接口获取",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"fundCode": map[string]any{
						"type":        "string",
						"description": "基金代码，如 510050(场内ETF)、000001(场外基金)",
					},
					"klt": map[string]any{
						"type":        "string",
						"description": "K线周期: 101=日K, 102=周K, 103=月K, 104=年K",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "返回数据条数，默认100",
					},
				},
				Required: []string{"fundCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetFundHistoryNetValue",
			Description: "获取基金历史净值数据。场外基金从东方财富API获取，场内基金(ETF/LOF)从K线收盘价换算",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"fundCode": map[string]any{
						"type":        "string",
						"description": "基金代码，如 000001",
					},
					"pageIndex": map[string]any{
						"type":        "integer",
						"description": "页码，默认1",
					},
					"pageSize": map[string]any{
						"type":        "integer",
						"description": "每页条数，默认20",
					},
					"startDate": map[string]any{
						"type":        "string",
						"description": "开始日期，格式 YYYY-MM-DD",
					},
					"endDate": map[string]any{
						"type":        "string",
						"description": "结束日期，格式 YYYY-MM-DD",
					},
				},
				Required: []string{"fundCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetFundTop10Holdings",
			Description: "获取基金前十大重仓持股信息，包括股票代码、名称、持仓占比、实时股价和涨跌幅",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"fundCode": map[string]any{
						"type":        "string",
						"description": "基金代码，如 000001",
					},
				},
				Required: []string{"fundCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "QueryIwencai",
			Description: "同花顺问财行情数据查询。支持自然语言查询股票、ETF、指数等实时价格、涨跌幅、成交量、技术指标等行情数据。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "自然语言查询语句，如：同花顺最新价格、主力资金流向、上证指数行情等",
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
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SelectAStock",
			Description: "A股智能选股(同花顺i问财)。通过自然语言查询进行A股股票筛选，支持行情指标、技术形态、财务指标、行业概念等多条件组合筛选。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "自然语言选股条件",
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
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SelectSector",
			Description: "选板块(同花顺i问财)。通过自然语言查询板块/概念信息。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "自然语言查询板块条件",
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
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "QueryMacro",
			Description: "宏观数据查询(同花顺i问财)。查询GDP、CPI、PPI、利率、汇率、社融、M2、PMI等宏观经济指标数据。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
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
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "QueryZhishu",
			Description: "指数数据查询(同花顺i问财)。查询上证指数、沪深300、创业板指等指数行情数据。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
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
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "QueryEvent",
			Description: "事件数据查询(同花顺i问财)。查询业绩预告、增发配股、股权质押、限售解禁、机构调研等事件数据。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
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
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchNews",
			Description: "财经新闻搜索(同花顺i问财)。搜索财经领域新闻资讯，覆盖官媒、主流财经媒体等。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "搜索关键词",
					},
				},
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetBloombergMarketNews",
			Description: "获取彭博 Bloomberg Markets RSS 最新市场新闻，包含标题、摘要、发布时间和原文链接；不支持历史时点回测。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"limit": map[string]any{"type": "integer", "description": "返回条数，1至20，默认10"},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchInvestor",
			Description: "投资者关系活动搜索(同花顺i问财)。搜索上市公司投资者关系活动记录。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "搜索关键词",
					},
				},
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchReport",
			Description: "研报搜索(同花顺i问财)。搜索主流投研机构发布的研究报告。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "搜索关键词",
					},
				},
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "QueryInsResearch",
			Description: "机构研究与评级查询(同花顺i问财)。查询研报评级、业绩预测、ESG评级、券商金股等机构观点数据。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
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
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "FinanceSearch",
			Description: "金融资讯搜索(东方财富妙想)。支持自然语言搜索全网最新公告、研报、财经新闻。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "自然语言搜索查询",
					},
				},
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "FinancialQA",
			Description: "金融问答。针对金融领域专业问题进行回答，包括股票分析、财务指标解读、投资策略等。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"question": map[string]any{
						"type":        "string",
						"description": "金融相关问题",
					},
				},
				Required: []string{"question"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockLatestFinance",
			Description: "获取A股股票最新财务主要数据，包括每股收益(EPS)、每股净资产(BPS)、净资产收益率(ROE)、营业收入、净利润及同比/环比增速等。数据来源于东方财富F10（HSF10，沪深京A股市场）。仅适用于A股（沪市/深市/北交所），港股请使用 GetHKStockLatestFinance，美股暂不支持。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "A股股票代码，支持 600519、000001.SZ、600000.SH、830799.BJ 等格式",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetHKStockLatestFinance",
			Description: "获取港股股票最新财务主要指标，包括基本/稀释每股收益、TTM每股收益、每股净资产、每股经营现金流、营业总收入、毛利润、归母净利润、同比/环比增速、平均/年化净资产收益率、毛利率、净利率、资产负债率、流动比率等。数据来源于东方财富港股F10（HKF10）。仅适用于港股（.HK 后缀，如 00700.HK 腾讯控股、09988.HK 阿里巴巴）。A股请使用 GetStockLatestFinance。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "港股股票代码，支持 00700.HK、00700、hk00700 等格式",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockQtrMainFinance",
			Description: "获取股票季度主要财务指标，包括EPS、BPS、营业收入、净利润、同比增长率、ROE、毛利率等按季度列示。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockOrgPredict",
			Description: "获取股票机构预测数据，包括各券商/机构对未来数年的EPS和PE预测明细。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockPredictSummary",
			Description: "获取股票机构预测汇总，按年度汇总多家机构的EPS预测均值、增长率和PE估值。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockValuationPercentile",
			Description: "获取股票估值百分位数据，展示当前PE在历史30%/50%/70%分位的值，判断估值高低。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockMarginTrading",
			Description: "获取股票融资融券数据，包括融资买入额、融资余额、融券卖出量、融券余额等按日列示。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockBlockTrade",
			Description: "获取股票大宗交易数据，包括成交价、溢价率、成交金额、买方/卖方营业部等。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockHolderTrend",
			Description: "获取股票户均持股趋势数据，展示股东户数和户均持股数量随时间的变化趋势。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockBillboard",
			Description: "获取股票龙虎榜数据，包括上榜日期、上榜原因、买入/卖出总额等。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetStockOperationDeptTrade",
			Description: "获取股票营业部买卖明细，展示各营业部在龙虎榜上的买入/卖出金额和占比。数据来源于东方财富F10。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码，如 600519、000001.SZ",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "ComparableCompanyAnalysis",
			Description: "可比公司分析(东方财富妙想)。对指定公司进行可比公司分析，包括财务指标对比和估值对比，帮助判断公司相对估值水平。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "公司名称或股票代码，如：贵州茅台、东方财富",
					},
				},
				Required: []string{"query"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "HotspotDiscovery",
			Description: "市场热点发现(东方财富妙想)。发现当前A股市场热点板块和题材，包括热点逻辑分析和相关个股。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"question": map[string]any{
						"type":        "string",
						"description": "热点的自然语言描述，如：今日热点、新能源热点、AI概念热点",
					},
				},
				Required: []string{"question"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetUplimitLadder",
			Description: "获取连板梯队数据，包括连板统计和连板梯队详情。适用于分析连板高度、市场情绪、龙头股识别等场景。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetUplimitHotPlates",
			Description: "获取涨停热门板块数据",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetUplimitHotStocks",
			Description: "获取涨停热门个股数据",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetUplimitExplodedStocks",
			Description: "获取炸板(封板失败)个股数据",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetDailyChangeStats",
			Description: "获取近N日每日异动统计趋势，包括每天的上涨异动数、下跌异动数、封涨停数、封跌停数和总异动数。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"days": map[string]any{
						"type":        "integer",
						"description": "查询天数，默认30",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetChangeRank",
			Description: "获取异动排行数据",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"tradeDate": map[string]any{
						"type":        "string",
						"description": "交易日期，格式：YYYY-MM-DD",
					},
					"changeType": map[string]any{
						"type":        "string",
						"description": "异动类型",
					},
				},
				Required: []string{"tradeDate"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetHolidayInfo",
			Description: "查询指定日期的节假日信息。返回该日期是否为节假日、节假日名称、是否需要补班等信息。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：YYYY-MM-DD。不传则查询今天",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "IsTradingDay",
			Description: "判断指定日期是否为A股交易日",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "查询日期，格式：YYYY-MM-DD。不传则查询今天",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetNextTradingDay",
			Description: "获取下一个A股交易日",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"startDate": map[string]any{
						"type":        "string",
						"description": "起始日期，格式：YYYY-MM-DD。不传则从今天开始",
					},
					"days": map[string]any{
						"type":        "integer",
						"description": "获取N个交易日后的日期",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetWallstreetcnLives",
			Description: "获取华尔街见闻实时快讯。支持全球7x24、A股、美股、港股、外汇、商品、黄金、原油、债券、加密货币等频道。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"channel": map[string]any{
						"type":        "string",
						"description": "频道：global-channel=全球7x24, a-stock-channel=A股, us-stock-channel=美股, hk-stock-channel=港股, forex-channel=外汇, commodity-channel=商品, goldc-channel=黄金, oil-channel=原油, bond-channel=债券, crypto-channel=加密货币。默认global-channel",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "条数，默认20，最大50",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetWallstreetcnMarketReal",
			Description: "获取华尔街见闻全球实时行情报价。包含美元指数、欧元/美元、美元/日元、离岸人民币、现货黄金、WTI原油等品种。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"prodCodes": map[string]any{
						"type":        "string",
						"description": "品种代码(逗号分隔)，可选：DXY.OTC=美元指数, EURUSD.OTC=欧元美元, USDJPY.OTC=美元日元, USDCNH.OTC=离岸人民币, XAUUSD.OTC=现货黄金, USCL.OTC=WTI原油。留空返回全部。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetWallstreetcnKline",
			Description: "获取华尔街见闻K线数据。支持美元指数、外汇、黄金、原油等品种的各周期K线。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"prodCode": map[string]any{
						"type":        "string",
						"description": "品种代码：DXY.OTC=美元指数, EURUSD.OTC=欧元美元, USDJPY.OTC=美元日元, USDCNH.OTC=离岸人民币, XAUUSD.OTC=现货黄金, USCL.OTC=WTI原油",
					},
					"periodType": map[string]any{
						"type":        "integer",
						"description": "K线周期(秒)：60=1分钟, 300=5分钟, 900=15分钟, 1800=30分钟, 3600=1小时, 14400=4小时, 86400=日线。默认300",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "K线条数，默认50",
					},
				},
				Required: []string{"prodCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetWallstreetcnCalendar",
			Description: "获取华尔街见闻财经日历。包含全球重要经济数据公布时间、预期值、前值等。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"days": map[string]any{
						"type":        "integer",
						"description": "查看未来几天内的财经日历，默认3天",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "MarkdownToImage",
			Description: "将 Markdown 文本或本地 Markdown 文件渲染为 PNG 图片并保存到本地文件，返回图片的绝对路径。" +
				"输入支持两种形式（二选一，同时提供时优先 markdown 内联文本）：markdown 直接传入文本；" +
				"filePath 传入本地文件路径（如 D:\\docs\\report.md，相对路径优先按工作目录解析、失败后回退程序所在目录）。" +
				"渲染基于无头 Chrome，自动跟随应用深色/浅色主题，支持标题、表格、代码块、列表、加粗、涨跌红绿着色等 Markdown 排版，" +
				"适合把较长的分析报告、表格密集型内容生成图片以便查看、分享或存档。" +
				"当用户要求把内容转成图片、生成图片、导出为图片、做成长图时使用。" +
				"注意：渲染耗时约 1~3 秒；输入内容超过 200KB 会直接失败。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"markdown": map[string]any{
						"type":        "string",
						"description": "要渲染的 Markdown 内联文本，支持标题、表格、代码块、列表、加粗等语法。与 filePath 二选一，同时提供时优先使用本参数。",
					},
					"filePath": map[string]any{
						"type":        "string",
						"description": "本地 Markdown 文件路径（.md/.markdown/.txt 等文本文件），如 D:\\docs\\report.md 或 report.md。与 markdown 二选一；相对路径优先按进程工作目录解析，失败后回退到程序所在目录。",
					},
					"filename": map[string]any{
						"type":        "string",
						"description": "可选的输出文件名（不含 .png 扩展名），默认取 filePath 文件基名或按时间戳自动生成；仅允许字母、数字、中文、下划线与中横线。",
					},
				},
			},
		},
	})

	// 币安 USDT-M 永续合约（加密资产，24/7 交易）
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBinanceFuturesMarket",
			Description: "获取币安 USDT-M 永续合约行情榜单（24/7 交易的加密资产）。返回合约、最新价、24h涨跌幅、24h成交额、标记价、当期资金费率与下次结算时间。" +
				"symbol 参数支持中文别名容错（如「比特币」「BTC」「btc/usdt」均可）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"sort": map[string]any{
						"type":        "string",
						"description": "排序方式：percent=按24h涨跌幅（默认），amount=按24h成交额，funding=按当期资金费率绝对值。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "返回条数，默认 20，最大 100。",
					},
					"symbols": map[string]any{
						"type":        "string",
						"description": "可选，指定合约并忽略排序，如 btc,eth,sol 或 bn:btcusdt，英文逗号分隔。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetBinanceFuturesKLine",
			Description: "获取币安 USDT-M 永续合约 K 线数据。注意：币安 K 线以 UTC 为界（日K 为 UTC 00:00），与 A股/港股交易日不同。symbol 支持中文别名。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"symbol": map[string]any{
						"type":        "string",
						"description": "合约标识，如 btc、比特币、btc/usdt、BTCUSDT、bn:btcusdt。",
					},
					"interval": map[string]any{
						"type":        "string",
						"description": "K 线周期：day/日/101=日K，week/周/102=周K，month/月/103=月K，quarter/季/104、halfYear/半年/105、year/年/106 均归为月K；分钟线：1/5/15/30/60/120/240。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "K 线根数，默认 90，最大 1500。",
					},
				},
				Required: []string{"symbol"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBinanceFuturesDerivatives",
			Description: "获取币安 USDT-M 永续合约的衍生指标：资金费率（当期/近期均值/年化）、未平仓量 OI（当期与区间变化率）、多空比（全局账户比/大户持仓比/主动买卖比）。" +
				"用于判断杠杆情绪与多空拥挤度。symbol 支持中文别名。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"symbol": map[string]any{
						"type":        "string",
						"description": "合约标识，如 btc、比特币、btc/usdt、BTCUSDT、bn:btcusdt。",
					},
					"period": map[string]any{
						"type":        "string",
						"description": "历史采样周期：5m/15m/30m/1h/2h/4h/6h/12h/1d，默认 1h。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "历史序列条数，默认 48，最大 120。",
					},
				},
				Required: []string{"symbol"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBitgetFuturesMarket",
			Description: "获取 Bitget 美股永续合约（RWA，24/7 交易的美股映射合约）行情榜单。返回标的、最新价、24h涨跌幅、24h成交额、标记价、当期资金费率。" +
				"symbol 参数支持中文别名容错（如「苹果」「AAPL」「aapl/usdt」均可）；仅覆盖 Bitget 美股永续，不含加密币合约。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"sort": map[string]any{
						"type":        "string",
						"description": "排序方式：percent=按24h涨跌幅（默认），amount=按24h成交额，funding=按当期资金费率绝对值。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "返回条数，默认 20，最大 100。",
					},
					"symbols": map[string]any{
						"type":        "string",
						"description": "可选，指定合约并忽略排序，如 aapl,tsla,nvda 或 bt:aaplusdt，英文逗号分隔。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetBitgetFuturesKLine",
			Description: "获取 Bitget 美股永续合约 K 线数据。注意：Bitget K 线以 UTC 为界（日K 为 UTC 00:00），与 A股/港股交易日不同。symbol 支持中文别名，如「苹果」「AAPL」。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"symbol": map[string]any{
						"type":        "string",
						"description": "合约标识，如 aapl、苹果、aapl/usdt、AAPLUSDT、bt:aaplusdt。",
					},
					"interval": map[string]any{
						"type":        "string",
						"description": "K 线周期：day/日/101=日K，week/周/102=周K，month/月/103=月K，quarter/季/104、halfYear/半年/105、year/年/106 均归为月K；分钟线：1/5/15/30/60/120/240。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "K 线根数，默认 90，最大 1000。",
					},
				},
				Required: []string{"symbol"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBitgetFuturesDerivatives",
			Description: "获取 Bitget 美股永续合约的衍生指标：资金费率（当期/近期均值/年化）、标记价与指数价（基差）、当前未平仓量 OI。" +
				"注意：Bitget 美股永续**不提供多空持仓比**，也**无 OI 历史序列**，故只能得到当前值。symbol 支持中文别名。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"symbol": map[string]any{
						"type":        "string",
						"description": "合约标识，如 aapl、苹果、aapl/usdt、AAPLUSDT、bt:aaplusdt。",
					},
				},
				Required: []string{"symbol"},
			},
		},
	})

	// OKX（欧易）交易：账户/持仓/订单查询 + 下单/撤单（需在设置页配置 API 凭证并开启交易开关）
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetOKXAccount",
			Description: "查询用户 OKX（欧易）账户余额：总权益（USD）、各币种权益/可用/冻结与持仓模式。" +
				"用 env 参数选择账户环境：sim=模拟盘（默认），live=实盘（真实资金）。模拟盘与实盘是两套独立密钥与独立账户。" +
				"需先在设置页配置对应环境的 OKX API 凭证。当用户问「我的 OKX 余额/账户/资产/权益」时使用。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "账户环境：sim=模拟盘（默认），live=实盘（真实资金，只读查询不产生交易）。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetOKXPositions",
			Description: "查询用户 OKX（欧易）当前持仓：品种、方向（多/空）、数量（SWAP 以张计）、开仓均价、标记价、" +
				"未实现盈亏、收益率、杠杆、保证金模式与预估强平价。用 env 参数选择账户环境：sim=模拟盘（默认），live=实盘（真实资金）。" +
				"两环境账户独立、持仓互不可见。当用户问「我的 OKX 持仓/仓位/浮盈浮亏」时使用。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"instId": map[string]any{
						"type":        "string",
						"description": "可选，品种标识（如 btc、BTC-USDT-SWAP、BTC-USDT），为空查全部持仓。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "账户环境：sim=模拟盘（默认），live=实盘（真实资金，只读查询不产生交易）。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetOKXOrders",
			Description: "查询用户 OKX（欧易）订单：待成交委托或历史订单（含成交均价、成交量、状态）。" +
				"用 env 参数选择账户环境：sim=模拟盘（默认），live=实盘（真实资金），两环境订单互不可见。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"status": map[string]any{
						"type":        "string",
						"description": "pending=待成交（默认），history=历史订单（含已成交/已撤销）。",
					},
					"instType": map[string]any{
						"type":        "string",
						"description": "可选，SPOT=币币现货，SWAP=永续合约（默认），不传查两类。",
					},
					"instId": map[string]any{
						"type":        "string",
						"description": "可选，品种标识（如 btc、BTC-USDT-SWAP），为空查全部。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "返回条数，默认 20，最大 100。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "账户环境：sim=模拟盘（默认），live=实盘（真实资金，只读查询不产生交易）。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "PlaceOKXOrder",
			Description: "在用户 OKX（欧易）账户下单，交易环境由 env 参数显式指定：sim=模拟盘（默认，不动真实资金），" +
				"live=实盘（真实资金！下单前必须与用户二次确认）。支持 SPOT 现货与 SWAP 永续、限价/市价、附带止损止盈。" +
				"注意：SWAP 数量单位是「张」（一张=ctVal 个币），SPOT 数量单位是基础币数量；" +
				"下单前应与用户确认品种/方向/数量/价格/环境，并先查余额或行情辅助决策。需在设置页开启「OKX 交易」开关。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"instId": map[string]any{
						"type":        "string",
						"description": "品种标识，如 btc、BTC-USDT-SWAP（永续）、BTC-USDT（现货）。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "交易环境：sim=模拟盘（默认），live=实盘（真实资金，谨慎！下单前必须与用户确认）。",
					},
					"instType": map[string]any{
						"type":        "string",
						"description": "可选，SPOT 或 SWAP；不传时按标识自动判断（默认 SWAP）。",
					},
					"side": map[string]any{
						"type":        "string",
						"description": "buy=买入/开多，sell=卖出/开空。",
					},
					"sz": map[string]any{
						"type":        "string",
						"description": "下单数量：SWAP 为张数（如 1），SPOT 为基础币数量（如 0.01）。",
					},
					"ordType": map[string]any{
						"type":        "string",
						"description": "limit=限价（默认，需传 px），market=市价。",
					},
					"px": map[string]any{
						"type":        "string",
						"description": "限价单价格；市价单不传。",
					},
					"tdMode": map[string]any{
						"type":        "string",
						"description": "可选保证金模式：cash=现货（默认），cross=全仓（SWAP 默认），isolated=逐仓。",
					},
					"posSide": map[string]any{
						"type":        "string",
						"description": "可选持仓方向：net（默认，单向持仓），long/short（双向持仓模式必须传）。",
					},
					"reduceOnly": map[string]any{
						"type":        "string",
						"description": "可选，true=只减仓（平仓不反向开新仓）。",
					},
					"slTriggerPx": map[string]any{
						"type":        "string",
						"description": "可选，止损触发价（市价止损）。",
					},
					"tpTriggerPx": map[string]any{
						"type":        "string",
						"description": "可选，止盈触发价（市价止盈）。",
					},
				},
				Required: []string{"instId", "side", "sz"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "CancelOKXOrder",
			Description: "撤销用户 OKX（欧易）账户的待成交订单，用 env 参数选择环境：sim=模拟盘（默认），live=实盘（真实资金）。" +
				"两环境订单互不可见，撤单必须用下单时相同的环境。需提供品种与订单号（可先调用 GetOKXOrders status=pending 获取）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"instId": map[string]any{
						"type":        "string",
						"description": "品种标识，如 BTC-USDT-SWAP。",
					},
					"ordId": map[string]any{
						"type":        "string",
						"description": "订单号（GetOKXOrders 返回的订单号字段）。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "交易环境：sim=模拟盘（默认），live=实盘（真实资金）。须与下单时的环境一致。",
					},
				},
				Required: []string{"instId", "ordId"},
			},
		},
	})

	// 币安（Binance USDT-M 合约）交易：账户/持仓/订单查询 + 下单/撤单（需在设置页配置 API 凭证并开启交易开关）
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBinanceAccount",
			Description: "查询用户币安（Binance）USDT-M 合约账户余额：总权益（USDT）、各币种钱包/保证金/可用余额与持仓模式（单向/双向）。" +
				"用 env 参数选择账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。testnet 与主网是两套独立密钥与独立账户。" +
				"需先在设置页配置对应环境的币安 API 凭证。当用户问「我的币安余额/账户/资产/权益」时使用。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，只读查询不产生交易）。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBinancePositions",
			Description: "查询用户币安（Binance）USDT-M 合约当前持仓：合约、方向（多/空）、数量（基础币数量）、开仓均价、标记价、" +
				"未实现盈亏、收益率、杠杆、保证金模式与预估强平价。用 env 参数选择账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。" +
				"两环境账户独立、持仓互不可见。当用户问「我的币安持仓/仓位/浮盈浮亏」时使用。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"symbol": map[string]any{
						"type":        "string",
						"description": "可选，合约标识（如 btc、BTCUSDT、bn:btcusdt），为空查全部持仓。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，只读查询不产生交易）。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBinanceOrders",
			Description: "查询用户币安（Binance）USDT-M 合约订单：待成交委托或历史订单（含成交均价、成交量、状态）。" +
				"用 env 参数选择账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金），两环境订单互不可见。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"status": map[string]any{
						"type":        "string",
						"description": "pending=待成交（默认），history=历史订单（含已成交/已撤销）。",
					},
					"symbol": map[string]any{
						"type":        "string",
						"description": "可选，合约标识（如 btc、BTCUSDT），为空查全部。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "返回条数，默认 20，最大 100。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，只读查询不产生交易）。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "PlaceBinanceOrder",
			Description: "在用户币安（Binance）USDT-M 合约账户下单，交易环境由 env 参数显式指定：sim=模拟盘 testnet（默认，不动真实资金），" +
				"live=实盘（真实资金！下单前必须与用户二次确认）。支持限价/市价、只减仓与附带止盈止损（触发后市价全平）。" +
				"注意：数量单位是基础币数量（BTCUSDT 的 0.01 即 0.01 BTC）；" +
				"下单前应与用户确认合约/方向/数量/价格/环境，并先查余额或行情辅助决策。需在设置页开启「币安交易」开关。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"symbol": map[string]any{
						"type":        "string",
						"description": "合约标识，如 btc、BTCUSDT、bn:btcusdt。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "交易环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，谨慎！下单前必须与用户确认）。",
					},
					"side": map[string]any{
						"type":        "string",
						"description": "buy=买入/开多，sell=卖出/开空。",
					},
					"type": map[string]any{
						"type":        "string",
						"description": "limit=限价（默认），market=市价。",
					},
					"quantity": map[string]any{
						"type":        "string",
						"description": "下单数量：基础币数量（如 BTCUSDT 的 0.01 即 0.01 BTC）。",
					},
					"price": map[string]any{
						"type":        "string",
						"description": "限价单必填的委托价格。",
					},
					"positionSide": map[string]any{
						"type":        "string",
						"description": "可选，LONG=开多，SHORT=开空；双向持仓账户必传其一，单向持仓账户无需传递。",
					},
					"reduceOnly": map[string]any{
						"type":        "boolean",
						"description": "可选，true=只减仓（单向持仓模式有效，平仓用）。",
					},
					"tpTriggerPx": map[string]any{
						"type":        "string",
						"description": "可选，止盈触发价（主单成交后追加 TAKE_PROFIT_MARKET，触发后市价全平）。",
					},
					"slTriggerPx": map[string]any{
						"type":        "string",
						"description": "可选，止损触发价（主单成交后追加 STOP_MARKET，触发后市价全平）。",
					},
					"workingType": map[string]any{
						"type":        "string",
						"description": "可选，触发价类型：CONTRACT_PRICE=最新成交价（默认），MARK_PRICE=标记价格。",
					},
				},
				Required: []string{"symbol", "side", "quantity"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "CancelBinanceOrder",
			Description: "撤销用户币安（Binance）USDT-M 合约账户的待成交订单，用 env 参数选择环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。" +
				"两环境订单互不可见，撤单必须用下单时相同的环境。需提供合约与订单号（可先调用 GetBinanceOrders status=pending 获取）。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"symbol": map[string]any{
						"type":        "string",
						"description": "合约标识，如 BTCUSDT。",
					},
					"orderId": map[string]any{
						"type":        "string",
						"description": "订单号（GetBinanceOrders 返回的订单号字段）。",
					},
					"env": map[string]any{
						"type":        "string",
						"enum":        []string{"sim", "live"},
						"description": "交易环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。须与下单时的环境一致。",
					},
				},
				Required: []string{"symbol", "orderId"},
			},
		},
	})

	// 币润（bi.run）快讯：免密钥公开资讯接口（交易所公告/要闻/行情监测/链上异动），标准版与定制版均可用
	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name: "GetBiRunNews",
			Description: "查询币润（bi.run）加密快讯与资讯：交易所公告（支持按 Binance/OKX/Bybit 等交易所筛选）、要闻、上新、" +
				"价格异动、OI 异动、巨鲸链上、行情监测、宏观、美股、AI 行业等频道；也支持关键词搜索近 30 天快讯与文章。" +
				"当用户问「加密最新消息/币圈快讯/交易所公告/币安或OKX公告/巨鲸动向/上新信息/宏观与美股快讯」或想按关键词搜资讯时使用。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"query": map[string]any{
						"type":        "string",
						"description": "可选，关键词搜索（近 30 天快讯 + 最新文章）；传了 query 则忽略 channel/exchange/coin。",
					},
					"channel": map[string]any{
						"type":        "string",
						"description": "可选，频道筛选：important=要闻, primary=一手信源, exchange=交易所公告, listing=上新, price=价格异动, oi=OI异动, monitor=行情监测, whale=巨鲸链上, macro=宏观, stocks=美股, ai=AI行业。为空查全部。",
					},
					"exchange": map[string]any{
						"type":        "string",
						"description": "可选，交易所筛选（仅 channel=exchange 时生效）：binance, okx, bybit, bitget, upbit, bithumb, kucoin, kraken, htx, gate, bitfinex, mexc。",
					},
					"coin": map[string]any{
						"type":        "string",
						"description": "可选，币种筛选（如 BTC、ETH）。",
					},
					"limit": map[string]any{
						"type":        "number",
						"description": "返回条数，默认 20，最大 50。",
					},
				},
			},
		},
	})

	tools = appendAgentParityTools(tools)

	// 根据 API Key 配置过滤工具，未配置对应 Key 的工具不注册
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
