package tools

import (
	toolkit "go-stock/backend/data/toolkit"
)

// appendCalendarCryptoTools 从 tools.go 拆分而来：注册该领域的 AI 工具定义（保持原有注册顺序与内容不变）
func appendCalendarCryptoTools(tools []toolkit.Tool) []toolkit.Tool {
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
	return tools
}
