package localapi

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/data/eastmoney"
	"go-stock/backend/data/iwencai"
	"go-stock/backend/data/news"
	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/models"
)

// NewDefaultRegistry 构建 go-stock 的只读工具集合。
//
// 这里刻意只放“查询”，不放任何关注/取关、下单、改配置、发消息的入口：
// 连接器首先是数据出口，写操作应当继续留在桌面端由人确认。
func NewDefaultRegistry() *Registry {
	r := NewRegistry()
	r.Add(stockQuoteTool())
	r.Add(stockKLineTool())
	r.Add(stockMinuteTool())
	r.Add(stockSearchTool())
	r.Add(followedStocksTool())
	r.Add(marketOverviewTool())
	r.Add(sectorFundFlowTool())
	r.Add(marketNewsTool())
	r.Add(iwencaiQueryTool())
	r.Add(aiRecommendationsTool())
	return r
}

func stockQuoteTool() *Tool {
	return &Tool{
		Name:        "stock_quote",
		Title:       "实时行情",
		Description: "查询 A 股/港股/美股的实时行情快照。代码支持 600519、sh600519、600519.SH、hk00700、usAAPL 等写法，单次最多 50 个。",
		Schema: objectSchema(map[string]any{
			"codes": propStringArray("股票代码列表，例如 [\"600519\",\"000001\"]；也接受逗号分隔字符串", 1, 50),
		}, "codes"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			codes := argStringSlice(args, "codes")
			if len(codes) == 0 {
				return nil, badRequestf("codes 不能为空")
			}
			if len(codes) > 50 {
				return nil, badRequestf("codes 一次最多 50 个，当前 %d 个", len(codes))
			}
			// 裸代码必须先补市场前缀：GetStockCodeRealTimeData 只做 tushare 后缀→前缀的转换，
			// 传 "600519" 会原样拼进腾讯/新浪接口，结果为空。
			normalized := make([]string, 0, len(codes))
			for _, c := range codes {
				if v := stockcode.NormalizeStockCode(c); v != "" {
					normalized = append(normalized, v)
				}
			}
			if len(normalized) == 0 {
				return nil, badRequestf("codes 中没有有效代码")
			}
			infos, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(normalized...)
			if err != nil {
				return nil, fmt.Errorf("获取实时行情失败: %w", err)
			}
			if infos == nil {
				return map[string]any{"source": "tencent/sina", "count": 0, "items": []any{}}, nil
			}
			return map[string]any{
				"source": "tencent/sina",
				"count":  len(*infos),
				"items":  enrichQuote(*infos),
			}, nil
		},
	}
}

func stockKLineTool() *Tool {
	return &Tool{
		Name:        "stock_kline",
		Title:       "K 线数据",
		Description: "查询 A 股/港股/美股的 K 线。A 股支持 day 与 5m/15m/30m/60m，港股美股支持 day/week/month。",
		Schema: objectSchema(map[string]any{
			"code":   propString("股票代码，例如 600519、sh600519、hk00700、usAAPL"),
			"period": propStringEnum("K 线周期", "day", "day", "week", "month", "5m", "15m", "30m", "60m"),
			"limit":  propInt("返回最近多少根 K 线", 120, 1, 1000),
		}, "code"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			raw := argString(args, "code")
			if raw == "" {
				return nil, badRequestf("code 不能为空")
			}
			code := stockcode.NormalizeStockCode(raw)
			period := strings.ToLower(argStringDefault(args, "period", "day"))
			limit := argInt(args, "limit", 120, 1, 1000)
			api := stockapi.NewStockDataApi()

			var (
				rows   *[]stockdata.KLineData
				source string
				klt    string
			)
			switch {
			case hasAnyPrefix(code, "sh", "sz"):
				klt = aShareKLinePeriod(period)
				if klt == "" {
					return nil, badRequestf("A 股暂不支持 %s 周期，请使用 day 或 5m/15m/30m/60m", period)
				}
				rows = api.GetKLineData(code, klt, int64(limit))
				source = "sina"
			case hasAnyPrefix(code, "hk", "us", "gb_"):
				if period != "day" && period != "week" && period != "month" {
					return nil, badRequestf("港股/美股暂不支持 %s 周期，请使用 day/week/month", period)
				}
				klt = period
				rows = api.GetHK_KLineData(code, klt, int64(limit))
				source = "tencent"
			default:
				return nil, badRequestf("无法识别的代码 %q，请使用 sh/sz/hk/us 前缀或 6 位 A 股代码", raw)
			}

			items := []stockdata.KLineData{}
			if rows != nil {
				items = *rows
			}
			return map[string]any{
				"source": source,
				"code":   code,
				"period": period,
				"klt":    klt,
				"count":  len(items),
				"items":  items,
			}, nil
		},
	}
}

func stockMinuteTool() *Tool {
	return &Tool{
		Name:        "stock_minute",
		Title:       "分时数据",
		Description: "查询当日分时价格与成交量（A 股与港股美股均支持，视上游数据源而定）。",
		Schema: objectSchema(map[string]any{
			"code": propString("股票代码，例如 600519、hk00700"),
		}, "code"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			raw := argString(args, "code")
			if raw == "" {
				return nil, badRequestf("code 不能为空")
			}
			code := stockcode.NormalizeStockCode(raw)
			rows, date := stockapi.NewStockDataApi().GetStockMinutePriceData(code)
			items := []stockdata.MinuteData{}
			if rows != nil {
				items = *rows
			}
			return map[string]any{
				"source": "tencent/sina",
				"code":   code,
				"date":   date,
				"count":  len(items),
				"items":  items,
			}, nil
		},
	}
}

func stockSearchTool() *Tool {
	return &Tool{
		Name:        "stock_search",
		Title:       "股票搜索",
		Description: "按代码、名称、拼音或行业关键字搜索股票基础信息，用于把自然语言里的公司名解析成代码。",
		Schema: objectSchema(map[string]any{
			"keyword": propString("搜索关键字，例如 茅台、600519、新能源、银行"),
			"limit":   propInt("最多返回条数", 20, 1, 100),
		}, "keyword"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			keyword := argString(args, "keyword")
			if keyword == "" {
				return nil, badRequestf("keyword 不能为空")
			}
			limit := argInt(args, "limit", 20, 1, 100)
			list := stockapi.NewStockDataApi().GetStockList(keyword)
			total := len(list)
			if total > limit {
				list = list[:limit]
			}
			return map[string]any{
				"source":  "local-db",
				"keyword": keyword,
				"total":   total,
				"count":   len(list),
				"items":   list,
			}, nil
		},
	}
}

func followedStocksTool() *Tool {
	return &Tool{
		Name:        "followed_stocks",
		Title:       "自选股与持仓",
		Description: "读取本地自选股列表，包含现价、成本价、涨跌幅与浮动盈亏比例。group_id 为 0 表示全部分组。",
		Schema: objectSchema(map[string]any{
			"group_id": propInt("自选分组 ID，0 表示全部", 0, 0, 0),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			groupID := argInt(args, "group_id", 0, 0, 0)
			rows := stockapi.NewStockDataApi().GetFollowList(groupID)
			items := make([]map[string]any, 0)
			if rows != nil {
				for _, f := range *rows {
					profit := 0.0
					if f.CostPrice > 0 && f.Price > 0 {
						profit = round2((f.Price/f.CostPrice - 1) * 100)
					}
					items = append(items, map[string]any{
						"code":            f.StockCode,
						"name":            f.Name,
						"price":           f.Price,
						"costPrice":       f.CostPrice,
						"changePercent":   round2(f.ChangePercent),
						"profitPercent":   profit,
						"volume":          f.Volume,
						"entryPrice":      f.EntryPrice,
						"takeProfitPrice": f.TakeProfitPrice,
						"stopLossPrice":   f.StopLossPrice,
					})
				}
			}
			res := map[string]any{
				"source":   "local-db",
				"group_id": groupID,
				"count":    len(items),
				"items":    items,
			}
			if len(items) > 0 {
				// 这里的涨跌幅读自本地缓存，由桌面端刷新频率决定；缓存未刷新时会是 0。
				// 明确标注一句，避免调用方把「还没刷新」当成「今天平盘」。
				res["note"] = "price 与 changePercent 来自本地缓存（随桌面端刷新更新）；changePercent 为 0 可能表示尚未刷新，需要实时涨跌幅请用 stock_quote"
			}
			return res, nil
		},
	}
}

func marketOverviewTool() *Tool {
	return &Tool{
		Name:        "market_overview",
		Title:       "市场情绪概览",
		Description: "读取本地缓存的涨跌家数、涨跌停家数与情绪描述，latest 为最新快照，series 为最近 N 个交易日每日收盘快照。",
		Schema: objectSchema(map[string]any{
			"days": propInt("返回最近多少个交易日", 5, 1, 30),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			days := argInt(args, "days", 5, 1, 30)
			api := eastmoney.NewMarketStatisticApi()
			today := api.GetTodayData()
			var latest *models.MarketStatistic
			if n := len(today); n > 0 {
				latest = &today[n-1]
			}
			series := latestPerDay(api.GetRecentDaysData(days))
			resp := map[string]any{
				"source": "local-db/cls",
				"days":   days,
				"series": series,
			}
			if latest != nil {
				resp["latest"] = latest
			} else {
				resp["latest"] = nil
				resp["note"] = "本地暂无市场统计数据，请确认定时任务“异动数据保存”正在运行"
			}
			return resp, nil
		},
	}
}

func sectorFundFlowTool() *Tool {
	return &Tool{
		Name:        "sector_fund_flow",
		Title:       "板块资金流",
		Description: "读取本地缓存的板块主力资金流排行。direction=inflow 为净流入榜，outflow 为净流出榜。金额单位为元，同时给出亿元值。",
		Schema: objectSchema(map[string]any{
			"top":       propInt("返回前多少名", 20, 1, 200),
			"direction": propStringEnum("榜单方向", "inflow", "inflow", "outflow"),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			top := argInt(args, "top", 20, 1, 200)
			direction := argStringDefault(args, "direction", "inflow")
			if direction != "inflow" && direction != "outflow" {
				return nil, badRequestf("direction 只能是 inflow 或 outflow")
			}
			rows := eastmoney.NewBKFundFlowApi().GetBKFundFlowRankList(top, direction)
			items := make([]map[string]any, 0, len(rows))
			for _, row := range rows {
				items = append(items, map[string]any{
					"code":        row.Code,
					"name":        row.Name,
					"netInflow":   row.NetInflow,
					"netInflowYi": round2(float64(row.NetInflow) / 1e8),
					"snapTime":    row.SnapTime,
				})
			}
			return map[string]any{
				"source":    "local-db/eastmoney",
				"direction": direction,
				"count":     len(items),
				"items":     items,
			}, nil
		},
	}
}

func marketNewsTool() *Tool {
	return &Tool{
		Name:        "market_news",
		Title:       "市场快讯",
		Description: "拉取财联社电报快讯，返回时间、标题、正文、来源与链接，用于事件驱动分析。",
		Schema: objectSchema(map[string]any{
			"limit": propInt("最多返回条数", 20, 1, 100),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			limit := argInt(args, "limit", 20, 1, 100)
			rows := news.NewMarketNewsApi().TelegraphList(10)
			items := make([]map[string]any, 0, limit)
			if rows != nil {
				for i, row := range *rows {
					if i >= limit {
						break
					}
					items = append(items, map[string]any{
						"time":    row.Time,
						"title":   row.Title,
						"content": truncateRunes(row.Content, 600),
						"source":  row.Source,
						"url":     row.Url,
					})
				}
			}
			res := map[string]any{
				"source": "cls-telegraph",
				"count":  len(items),
				"items":  items,
			}
			if len(items) == 0 {
				// 上游失败与"真的没有快讯"在数据层是同一个空切片，这里补一句说明，
				// 避免调用方把网络问题当成"市场无消息"。
				res["note"] = "上游财联社未返回数据（可能网络受限、接口变更或本地无法访问 cls.cn），不代表当前没有快讯"
			}
			return res, nil
		},
	}
}

func iwencaiQueryTool() *Tool {
	return &Tool{
		Name:        "iwencai_query",
		Title:       "问财自然语言选股",
		Description: "用自然语言向同花顺问财提问并返回 Markdown 表格，例如“周线多头且近5日成交额大于0.8亿”。需要先在设置中配置 IwencaiApiKey。",
		Schema: objectSchema(map[string]any{
			"query": propString("自然语言选股条件"),
			"limit": propInt("最多返回条数", 20, 1, 100),
		}, "query"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			query := argString(args, "query")
			if query == "" {
				return nil, badRequestf("query 不能为空")
			}
			limit := argInt(args, "limit", 20, 1, 100)
			api := iwencai.NewIwencaiAPI()
			if api.GetAPIKey() == "" {
				return nil, fmt.Errorf("同花顺问财 API 密钥未配置：请在 go-stock 设置中填写 IwencaiApiKey")
			}
			markdown := api.QueryToMarkdown(query, 1, limit)
			return map[string]any{
				"source":   "iwencai",
				"query":    query,
				"markdown": markdown,
			}, nil
		},
	}
}

func aiRecommendationsTool() *Tool {
	return &Tool{
		Name:        "ai_recommendations",
		Title:       "AI 推荐记录",
		Description: "读取本地保存的 AI 选股推荐记录，包含评级、推荐理由、建议买卖价与当前价，可按代码/名称过滤。",
		Schema: objectSchema(map[string]any{
			"limit":      propInt("最多返回条数", 20, 1, 100),
			"stock_code": propString("按股票代码过滤，可留空"),
			"stock_name": propString("按股票名称过滤，可留空"),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			limit := argInt(args, "limit", 20, 1, 100)
			page, err := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksList(&models.AiRecommendStocksQuery{
				Page:      1,
				PageSize:  limit,
				StockCode: argString(args, "stock_code"),
				StockName: argString(args, "stock_name"),
			})
			if err != nil {
				return nil, fmt.Errorf("读取 AI 推荐记录失败: %w", err)
			}
			return map[string]any{
				"source": "local-db",
				"data":   page,
			}, nil
		},
	}
}

// aShareKLinePeriod 把通用周期映射为新浪 K 线的 scale 参数（240 表示日线）。
func aShareKLinePeriod(period string) string {
	switch period {
	case "day":
		return "240"
	case "5m":
		return "5"
	case "15m":
		return "15"
	case "30m":
		return "30"
	case "60m":
		return "60"
	default:
		return ""
	}
}

func hasAnyPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

// latestPerDay 按交易日聚合，保留每天最后一条快照；输入需按日期升序。
func latestPerDay(rows []models.MarketStatistic) []models.MarketStatistic {
	if len(rows) == 0 {
		return []models.MarketStatistic{}
	}
	byDate := make(map[string]models.MarketStatistic, len(rows))
	order := make([]string, 0, len(rows))
	for _, row := range rows {
		if _, ok := byDate[row.DataDate]; !ok {
			order = append(order, row.DataDate)
		}
		byDate[row.DataDate] = row
	}
	out := make([]models.MarketStatistic, 0, len(order))
	for _, date := range order {
		out = append(out, byDate[date])
	}
	return out
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

// parseFloatLoose 解析行情里以字符串形式返回的价格，失败时返回 0。
func parseFloatLoose(s string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0
	}
	return v
}

// enrichQuote 把 StockInfo 转成 JSON 对象，并补上数据层留空的计算字段。
//
// 数据层把这几个字段标注为「需二次计算」，桌面端由前端自己算；但第三方客户端
// 并不知道这个约定，直接拿到 0 会把 -2% 的下跌读成「平盘」，比缺字段更危险。
// 这里按昨收价现算，且不修改原 struct，避免影响桌面端与落库逻辑。
func enrichQuote(items []stockdata.StockInfo) []map[string]any {
	out := make([]map[string]any, 0, len(items))
	for _, si := range items {
		raw, err := json.Marshal(si)
		if err != nil {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(raw, &m); err != nil {
			continue
		}
		price := parseFloatLoose(si.Price)
		preClose := parseFloatLoose(si.PreClose)
		// 腾讯港股请求会加 r_ 前缀，解析后原样留在结果里；对外统一去掉，
		// 并额外给一个纯小写的 code，方便第三方按固定键取值（中文键不便于编程）。
		code := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(si.Code)), "r_")
		m["股票代码"] = code
		m["code"] = code
		if price > 0 && preClose > 0 {
			m["changePercent"] = round2((price/preClose - 1) * 100)
			m["changePrice"] = round2(price - preClose)
			if hi := parseFloatLoose(si.High); hi > 0 {
				m["highRate"] = round2((hi/preClose - 1) * 100)
			}
			if lo := parseFloatLoose(si.Low); lo > 0 {
				m["lowRate"] = round2((lo/preClose - 1) * 100)
			}
		}
		out = append(out, m)
	}
	return out
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// queryTimeout 是单次工具调用的默认上限，避免上游数据源或数据库卡住连接。
const queryTimeout = 25 * time.Second
