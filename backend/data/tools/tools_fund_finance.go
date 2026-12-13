package tools

import (
	toolkit "go-stock/backend/data/toolkit"
)

// appendFundFinanceTools 从 tools.go 拆分而来：注册该领域的 AI 工具定义（保持原有注册顺序与内容不变）
func appendFundFinanceTools(tools []toolkit.Tool) []toolkit.Tool {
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
	return tools
}
