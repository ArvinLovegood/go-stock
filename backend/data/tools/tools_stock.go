package tools

import (
	toolkit "go-stock/backend/data/toolkit"
)

// appendStockDataTools 从 tools.go 拆分而来：注册该领域的 AI 工具定义（保持原有注册顺序与内容不变）
func appendStockDataTools(tools []toolkit.Tool) []toolkit.Tool {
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

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetMACDeepQuote",
			Description: "通过通达信MAC接口获取个股深度盘口与资金指标摘要：现价、涨跌幅、近日指标提示（MACD/KDJ金叉死叉、多头/空头排列、放量上攻、价量齐升等中文信号，多头✅空头⚠️标注）、封板状态（一字板/T字板/炸板/回封板等）、DDX/DDY/DDZ大单动向、5分钟/3日/5日/10日主力净额与主买净额、活跃度、连续上涨天数、年内涨停天数、量涨速、亮点数、股息率。用于盘中快速判断个股资金面与近期信号强度。字段缺失时显示'无数据'。支持一次查询多只。",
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
			Name:        "GetTdxVolumeProfile",
			Description: "通过通达信接口获取个股成交分布（价位成交量分布）：各价位档位的总成交量、主买量、主卖量与占比，并标注最大量密集价位（筹码/成本密集区），同时返回最新价、今开、最高、最低、昨收等盘口快照。用于判断支撑位、压力位与主力成本区。支持一次查询多只。",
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
			Name:        "GetOrderFlowHeatmap",
			Description: "获取个股订单流时段热力图统计（本地缓存，零行情请求，毫秒级返回）：最近N个交易日的「30分钟时段 × 净Delta」矩阵。连续竞价列=该时段主动买量−主动卖量（手），正值净买入、负值净卖出，用于识别主力习惯出没时段（开盘30分钟攻防、午午后发力、尾盘偷袭等）；09:25开盘与15:00收盘两列为集合竞价撮合成交额（无主动方向）；另含当日净量与当日大单净额。数据来自本地持久化缓存，若该股无缓存请提示用户先在K线图弹窗展开「订单流」窗格加载。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"days": map[string]any{
						"type":        "integer",
						"description": "可选，返回的交易日数，默认 10，最大 30。",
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
			Name:        "GetStockOrderFlowReport",
			Description: "获取个股指定交易日的订单流分析报告（A股）：汇总主动买量/卖量、净主动量(Delta)、主动买占比、总成交额、成交笔数、大单买入额/卖出额/净买额、吸筹强度（大单净买额/成交额）、大单买卖笔数；按关键时段（集合竞价、开盘30分钟、上午中段、上午尾段、午后开盘、午后中段、尾盘30分钟）拆分净主动量、大单净买与成交额；并给出累计Delta峰值/谷值、大单净流入/流出最集中分钟及规则引擎信号解读。支持多只股票（stockCode 英文逗号分隔或 stockCodes 数组）。不传 date 默认当日（盘中为实时逐笔）；历史日期优先使用本地订单流缓存/历史逐笔。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"stockCodes": toolSchemaStockCodes,
					"date": map[string]any{
						"type":        "string",
						"description": "可选，交易日，格式 YYYY-MM-DD；不传默认当日。",
					},
				},
				Required: []string{"stockCode"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxAuctionDetail",
			Description: "通过通达信接口获取个股集合竞价逐笔明细：时间、价格、已成交量、未成交量、买卖方向。A股走标准协议，港美股走MAC协议。集合竞价发生在开盘前（A股9:15-9:25）和收盘前（A股14:57-15:00），用于观察竞价期间的抢筹/抛压。非竞价时段可能无数据。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"count": map[string]any{
						"type":        "integer",
						"description": "可选，返回的竞价明细条数，默认 30，最大 500。",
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
			Name:        "GetMACMultiDayTickChart",
			Description: "通过通达信MAC接口获取个股多日分时摘要：返回最近N个交易日的整体概览（昨收/今开/最高/最低/最新）与每日摘要（日期、昨收、首个/末个分时时间、分时点数、日内最高/最低、收盘价、涨跌幅）。用于快速对比近几日的盘中走势强弱与量价形态，无需逐日查询分时。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"stockCode": map[string]any{
						"type":        "string",
						"description": "股票代码,如：600519.SH。多只时可用英文逗号分隔。",
					},
					"days": map[string]any{
						"type":        "integer",
						"description": "可选，返回的交易日数，默认 2，最大 10。",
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
			Name:        "GetICFQSDailyReview",
			Description: "通过通达信ICFQS接口获取每日复盘数据表格（含涨停/跌停/连板、板块轮动、市场情绪等复盘内容，具体列以接口返回为准）。date 不传时自动取最新可用复盘日期。用于盘后复盘与次日预案制定。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"date": map[string]any{
						"type":        "string",
						"description": "可选，复盘日期，格式 YYYYMMDD 或 YYYY-MM-DD。留空时自动取最新可用日期。",
					},
					"reviewType": map[string]any{
						"type":        "string",
						"description": "可选，复盘类型编号文本（服务端约定，默认 jrpm=今日复盘）。",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，返回条数，默认 10，最大 200。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTopicList",
			Description: "通过通达信ICFQS接口分页获取主题（题材）列表，可按分类与市场编码筛选。用于浏览当前市场有哪些题材主题，获取主题代码后可配合 GetTopicDetail / GetTopicStocks / GetTopicKLine 深入分析。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"category": map[string]any{
						"type":        "string",
						"description": "可选，主题分类文本，留空返回全部。",
					},
					"setcode": map[string]any{
						"type":        "string",
						"description": "可选，市场/分类编码，留空返回全部。",
					},
					"page": map[string]any{
						"type":        "integer",
						"description": "可选，页码，默认 1。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "SearchTopic",
			Description: "通过通达信ICFQS接口按关键词搜索主题（题材），返回主题代码、名称等信息。用于把热点关键词（如 固态电池、低空经济）映射到主题代码，再配合 GetTopicDetail / GetTopicStocks 查看成分股。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"keyword": map[string]any{
						"type":        "string",
						"description": "主题搜索关键词，如：固态电池、低空经济。",
					},
				},
				Required: []string{"keyword"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTopicDetail",
			Description: "通过通达信ICFQS接口查询指定主题（题材）的详情信息。主题代码可先通过 SearchTopic / GetTopicList 获取。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"code": map[string]any{
						"type":        "string",
						"description": "主题代码，如 880904。",
					},
					"setcode": map[string]any{
						"type":        "string",
						"description": "可选，市场/分类编码，默认 2。",
					},
				},
				Required: []string{"code"},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTopicEvents",
			Description: "通过通达信ICFQS接口获取题材事件列表（事件日期、主题、事件描述等），用于了解近期驱动题材的事件催化与时间线。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"limit": map[string]any{
						"type":        "integer",
						"description": "可选，展示条数，默认 20，最大 200。",
					},
				},
			},
		},
	})

	tools = append(tools, toolkit.Tool{
		Type: "function",
		Function: toolkit.ToolFunction{
			Name:        "GetTdxGoodsQuotesList",
			Description: "通过通达信扩展行情接口获取商品现货（贵金属/能源/外汇/国际期货等）排序行情列表：代码、最新价、涨跌幅、今开、最高、最低、昨收、成交量、成交额。用于查看黄金白银等贵金属、原油等大宗商品现货价格。常用 market 值：46=上海黄金（贵金属）、28/29/30=郑商所/大商所/上期所期货、16/17/18=COMEX/NYMEX/CBOT外盘期货、60=期货主力合约、10=基础外汇、12=国际指数。",
			Parameters: &toolkit.FunctionParameters{
				Type: "object",
				Properties: map[string]any{
					"market": map[string]any{
						"type":        "integer",
						"description": "可选，扩展市场类别编号，默认 0（按库默认）。常用：46=上海黄金贵金属、28=郑商所、29=大商所、30=上期所、60=期货主力、16=COMEX、17=NYMEX、18=CBOT、10=基础外汇。",
					},
					"start": map[string]any{
						"type":        "integer",
						"description": "可选，起始偏移条数（分页），默认 0。",
					},
					"count": map[string]any{
						"type":        "integer",
						"description": "可选，返回条数，默认 20，最大 50。",
					},
					"sortType": map[string]any{
						"type":        "integer",
						"description": "可选，排序字段编号（服务端约定），默认 0。",
					},
					"reverse": map[string]any{
						"type":        "boolean",
						"description": "可选，是否降序排列，默认 false（升序）。",
					},
				},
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

	return tools
}
