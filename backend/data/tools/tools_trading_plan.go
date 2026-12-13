package tools

import (
	toolkit "go-stock/backend/data/toolkit"
)

// appendTradingPlanTools 从 tools.go 拆分而来：注册该领域的 AI 工具定义（保持原有注册顺序与内容不变）
func appendTradingPlanTools(tools []toolkit.Tool) []toolkit.Tool {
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
	return tools
}
