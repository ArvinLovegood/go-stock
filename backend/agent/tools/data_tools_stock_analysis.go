package tools

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/tidwall/gjson"
	"go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	emapi "go-stock/backend/data/eastmoney"
	iwencaiapi "go-stock/backend/data/iwencai"
	klineapi "go-stock/backend/data/kline"
	newsapi "go-stock/backend/data/news"
	stockapi "go-stock/backend/data/stock"
	tdxapi "go-stock/backend/data/tdx"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/util"
)

// getStockAnalysisTools 返回个股分析组：实时行情、K 线与分时、竞价、财务、股东、两融、概念。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getStockAnalysisTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"GetStockFinancialInfo",
		"获取股票财务报表信息",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：601138.SH",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			result := stockapi.NewStockDataApi().GetStockFinancialInfo(stockCode)
			md := util.MarkdownTableWithTitle("股票"+stockCode+"财务报表信息", result.Result.Data)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockHolderNum",
		"获取股票股东人数信息",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：601138.SH",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			result := stockapi.NewStockDataApi().GetStockHolderNum(stockCode)
			md := util.MarkdownTableWithTitle("股票"+stockCode+"股东人数信息", result.Result.Data)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockRZRQInfo",
		"获取股票融资融券信息",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			result := stockapi.NewStockDataApi().GetStockRZRQInfo(stockCode)
			md := util.MarkdownTableWithTitle(stockCode+" 融资融券信息", result.Result.Data)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetIndustryValuation",
		"获取行业/板块平均估值和中值",
		map[string]*schema.ParameterInfo{
			"bkName": {
				Type:     "string",
				Desc:     "行业/板块名称，如：半导体",
				Required: true,
			},
		},
		func(args string) (string, error) {
			bkName := gjson.Get(args, "bkName").String()
			result := stockapi.NewStockDataApi().GetIndustryValuation(bkName)
			md := util.MarkdownTableWithTitle(bkName+"行业估值", result.Result.Data)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockKLine",
		"获取股票日K线数据。支持一次查询多只。数据源优先级：通达信MAC→东方财富→新浪→腾讯→通达信。",
		map[string]*schema.ParameterInfo{
			"days": {
				Type:     "string",
				Desc:     "日K数据条数",
				Required: true,
			},
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码（A股：sh,sz开头;港股hk开头,美股：us开头）",
				Required: true,
			},
			"stockCodes": {
				Type:     "array",
				Desc:     "可选，多只股票代码列表",
				Required: false,
				ElemInfo: &schema.ParameterInfo{Type: "string"},
			},
		},
		func(args string) (string, error) {
			days := gjson.Get(args, "days").String()
			codes := parseStockCodesFromArgs(args, "stockCode")
			toIntDay := 90
			if days != "" {
				if d, err := parseInt(days); err == nil {
					toIntDay = d
				}
			}
			// 源头限流：日线超过 250 根对分析无增益，却会让结果表膨胀数万字符，
			// 触发 trimToolResult 事后压缩（额外延迟/摘要调用）。上限裁剪保住 token 与延迟。
			if toIntDay > 250 {
				toIntDay = 250
			}
			var allResults []map[string]any
			for _, code := range codes {
				var klineData *[]data.KLineData
				if strings.HasPrefix(code, "hk") || strings.HasPrefix(code, "us") || strings.HasPrefix(code, "gb_") {
					api := stockapi.NewStockDataApi()
					klineData = api.GetHK_KLineData(code, "day", int64(toIntDay))
				} else {
					// A股优先使用 FetchKLineWithFallback（MAC→东方财富→新浪→腾讯→通达信）
					fallbackResult := klineapi.FetchKLineWithFallback(code, "", "101", toIntDay, "")
					if fallbackResult.Data != nil && len(*fallbackResult.Data) > 0 {
						klineData = fallbackResult.Data
					}
				}
				if klineData != nil {
					for _, k := range *klineData {
						allResults = append(allResults, map[string]any{
							"stockCode": code,
							"date":      k.Day,
							"open":      k.Open,
							"high":      k.High,
							"low":       k.Low,
							"close":     k.Close,
							"volume":    k.Volume,
						})
					}
				}
			}
			if len(allResults) == 0 {
				return "未获取到 K 线数据", nil
			}
			jsonData, _ := json.Marshal(allResults)
			markdownTable, _ := data.JSONToMarkdownTable(jsonData)
			return markdownTable, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetEastMoneyKLine",
		"获取股票 K 线数据。支持日/周/月/季/年 K 线及 1/5/15/30/60 分钟线，可选前复权或后复权。A股数据源优先级：通达信MAC→东方财富→新浪→腾讯→通达信。港股走东方财富。股票代码格式：A股 000001.SZ、600000.SH，港股 00700.HK 等。支持一次查询多只。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码。A股如 000001.SZ、600000.SH；港股如 00700.HK。多只时可用英文逗号分隔。",
				Required: true,
			},
			"stockCodes": {
				Type:     "array",
				Desc:     "可选，多只股票代码列表",
				Required: false,
				ElemInfo: &schema.ParameterInfo{Type: "string"},
			},
			"kLineType": {
				Type:     "string",
				Desc:     "K 线类型：day/日/101=日K，week/周/102=周K，month/月/103=月K，quarter/季/104=季K，halfYear/半年/105=半年K，year/年/106=年K；分钟线：1/5/15/30/60/120",
				Required: true,
			},
			"adjustFlag": {
				Type:     "string",
				Desc:     "复权类型，仅日K有效：空=不复权，qfq=前复权，hfq=后复权",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "获取 K 线根数",
				Required: false,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			kLineType := gjson.Get(args, "kLineType").String()
			adjustFlag := gjson.Get(args, "adjustFlag").String()
			limit := int(gjson.Get(args, "limit").Int())
			if limit <= 0 {
				limit = 60
			}
			// 源头限流：单次最多 250 根，防止 limit 传入过大致结果表膨胀（多代码时成倍放大）
			if limit > 250 {
				limit = 250
			}
			codes := parseStockCodesFromArgs(args, "stockCode")
			if stockCode != "" {
				codes = append(codes, stockCode)
			}
			if len(codes) == 0 {
				return "参数 stockCode 或 stockCodes 不能为空", nil
			}
			kType := toolsapi.NormalizeKLineType(kLineType)
			var results []string
			for _, code := range codes {
				if code == "" {
					continue
				}
				// A股优先使用 FetchKLineWithFallback（MAC→东方财富→新浪→腾讯→通达信）
				if stockcode.IsAStockCode(code) {
					res := toolsapi.FetchKLineWithFallbackAsSection(code, kType, limit)
					results = append(results, res)
				} else {
					api := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig())
					res := toolsapi.EastMoneyKLineSection(api, code, kLineType, adjustFlag, limit)
					results = append(results, res)
				}
			}
			return strings.Join(results, "\n"), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetEastMoneyKLineWithMA",
		"获取股票 K 线数据并带多条均线（SMA，按收盘价计算）。用于技术分析时同时查看 K 线与均线。A股数据源优先级：通达信MAC→东方财富→新浪→腾讯→通达信。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码。A股如 000001.SZ、600000.SH；港股如 00700.HK。多只时可用英文逗号分隔。",
				Required: true,
			},
			"stockCodes": {
				Type:     "array",
				Desc:     "可选，多只股票代码列表",
				Required: false,
				ElemInfo: &schema.ParameterInfo{Type: "string"},
			},
			"kLineType": {
				Type:     "string",
				Desc:     "K 线类型：day/日/101=日K，week/周/102=周K，month/月/103=月K；分钟线：1/5/15/30/60/120",
				Required: true,
			},
			"limit": {
				Type:     "integer",
				Desc:     "获取 K 线根数",
				Required: false,
			},
			"maPeriods": {
				Type:     "string",
				Desc:     "均线周期，逗号分隔，如 5,10,20,60。不传则默认 5,10,20,60,120",
				Required: false,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			kLineType := gjson.Get(args, "kLineType").String()
			limit := int(gjson.Get(args, "limit").Int())
			maPeriodsStr := gjson.Get(args, "maPeriods").String()
			if limit <= 0 {
				limit = 60
			}
			// 源头限流：单次最多 250 根（含均线计算），防止结果表膨胀
			if limit > 250 {
				limit = 250
			}
			codes := parseStockCodesFromArgs(args, "stockCode")
			if stockCode != "" {
				codes = append(codes, stockCode)
			}
			if len(codes) == 0 {
				return "参数 stockCode 或 stockCodes 不能为空", nil
			}
			kType := toolsapi.NormalizeKLineType(kLineType)
			var results []string
			for _, code := range codes {
				if code == "" {
					continue
				}
				// A股优先使用 FetchKLineWithFallback + 均线计算
				if stockcode.IsAStockCode(code) {
					res := toolsapi.FetchKLineWithMASection(code, kType, limit, maPeriodsStr)
					results = append(results, res)
				} else {
					api := klineapi.NewEastMoneyKLineApi(data.GetSettingConfig())
					res := toolsapi.EastMoneyKLineWithMASection(api, code, kLineType, limit, maPeriodsStr)
					results = append(results, res)
				}
			}
			return strings.Join(results, "\n"), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockInfo",
		"获取股票详细信息，包括实时行情、基本信息等",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码(（A股：sh,sz开头;港股hk开头,美股：us开头）)，支持多个股票代码，用逗号分隔",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请输入股票代码", nil
			}
			codes := parseStockCodesFromArgs(args, "stockCode")
			if len(codes) == 0 {
				return "请输入股票代码", nil
			}
			var results []string
			for _, code := range codes {
				if code == "" {
					continue
				}
				stockData, err := stockapi.NewStockDataApi().GetStockCodeRealTimeData(code)
				if err != nil || stockData == nil || len(*stockData) == 0 {
					results = append(results, code+"：未找到股票信息")
					continue
				}
				for _, s := range *stockData {
					price, _ := convertor.ToFloat(s.Price)
					prePrice, _ := convertor.ToFloat(s.PrePrice)
					change := price - prePrice
					var pChange float64
					if prePrice > 0 {
						pChange = (price - prePrice) / prePrice * 100
					}
					content := fmt.Sprintf("### %s %s\n\n| 项目 | 值 |\n| --- | --- |\n| 股票代码 | %s |\n| 股票名称 | %s |\n| 当前价格 | %.2f |\n| 涨跌额 | %.2f |\n| 涨跌幅 | %.2f%% |\n| 成交量 | %s手 |\n| 成交额 | %s元 |\n| 今开 | %s |\n| 昨收 | %s |\n| 最高 | %s |\n| 最低 | %s |\n| 时间 | %s %s |",
						s.Name, s.Code,
						s.Code, s.Name, price, change, pChange,
						s.Volume, s.Amount,
						s.Open, s.PreClose, s.High, s.Low,
						s.Date, s.Time)
					results = append(results, content)
				}
			}
			return strings.Join(results, "\n\n"), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetLhbSeatDetail",
		"获取个股某交易日龙虎榜买5卖5席位明细（游资/机构买卖数据），含营业部名称、买卖金额、占总成交比例、席位类型识别（机构专用/北向通道/知名游资/普通营业部）及游资昵称标签。数据来源于东方财富数据中心。龙虎榜在交易日收盘后约17点发布，查询当日须在17点后，17点前或非交易日请传最近一个已发布的交易日期",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如 600519、000001.SZ",
				Required: true,
			},
			"date": {
				Type:     "string",
				Desc:     "交易日期，格式：2026-03-28。龙虎榜收盘后约17点发布，17点前查当日会无数据，应传上一交易日",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请输入股票代码", nil
			}
			date := gjson.Get(args, "date").String()
			return emapi.NewLhbSeatApi().GetLhbSeatDetailToMarkdown(stockCode, date), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockMinuteData",
		"获取股票分时数据（当日分钟级成交量和价格）",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：600519.SH",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请输入股票代码", nil
			}
			minuteData, updateTime := stockapi.NewStockDataApi().GetStockMinutePriceData(stockCode)
			if minuteData == nil || len(*minuteData) == 0 {
				return "未获取到分时数据", nil
			}
			type minuteRow struct {
				Time   string  `md:"时间"`
				Price  float64 `md:"价格"`
				Volume float64 `md:"成交量(手)"`
				Amount float64 `md:"成交额(元)"`
			}
			var rows []minuteRow
			for _, m := range *minuteData {
				price, _ := convertor.ToFloat(m.Price)
				volume, _ := convertor.ToFloat(m.Volume)
				amount, _ := convertor.ToFloat(m.Amount)
				rows = append(rows, minuteRow{
					Time:   m.Time,
					Price:  price,
					Volume: volume,
					Amount: amount,
				})
			}
			return fmt.Sprintf("**更新时间**: %s\n\n%s", updateTime, util.MarkdownTableWithTitle(stockCode+" 分时数据", rows)), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockCallAuction",
		"查询股票集合竞价明细数据（支持A股/港股/美股）。返回逐笔竞价的时间、价格、已成交数量、未成交数量及买卖方向。集合竞价发生在开盘前（A股9:15-9:25）和收盘前（A股14:57-15:00）。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：600519.SH、000001.SZ、02202.HK、AAPL.US",
				Required: true,
			},
			"count": {
				Type:     "string",
				Desc:     "返回的竞价明细条数，默认50，最大500",
				Required: false,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请输入股票代码", nil
			}
			count := uint32(50)
			if c := gjson.Get(args, "count").String(); c != "" {
				if n, err := strconv.ParseUint(c, 10, 32); err == nil && n > 0 {
					count = uint32(n)
				}
			}
			list := tdxapi.NewTdxKLineApi().GetCallAuctionAuto(stockCode, 0, count)
			if list == nil || len(*list) == 0 {
				return "未获取到 " + stockCode + " 的集合竞价数据（非竞价时段或代码不支持）", nil
			}
			type auctionRow struct {
				Time      string `md:"时间"`
				Price     string `md:"价格"`
				Matched   string `md:"已成交"`
				Unmatched string `md:"未成交"`
				Flag      string `md:"方向"`
			}
			rows := make([]auctionRow, 0, len(*list))
			for _, item := range *list {
				rows = append(rows, auctionRow{
					Time:      item.Time,
					Price:     item.Price,
					Matched:   item.Matched,
					Unmatched: item.Unmatched,
					Flag:      item.Flag,
				})
			}
			return util.MarkdownTableWithTitle(stockCode+" 集合竞价明细", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockConceptInfo",
		"获取股票的概念板块信息，包括概念名称、成分股数量等",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：600519",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请输入股票代码", nil
			}
			conceptInfo := stockapi.NewStockDataApi().GetStockConceptInfo(stockCode)
			if !conceptInfo.Success || len(conceptInfo.Result.Data) == 0 {
				return "未获取到概念板块信息", nil
			}
			type conceptRow struct {
				BoardName string  `md:"概念名称"`
				Desc      string  `md:"概念描述"`
				Yield     float64 `md:"涨跌幅(%)"`
			}
			var rows []conceptRow
			for _, c := range conceptInfo.Result.Data {
				rows = append(rows, conceptRow{
					BoardName: c.BOARDNAME,
					Desc:      c.SELECTEDBOARDREASON,
					Yield:     c.BOARDYIELD,
				})
			}
			return util.MarkdownTableWithTitle(stockCode+" 概念板块", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryEvent",
		"事件数据查询。查询个股业绩预告、增发配股、股权质押、限售解禁、机构调研、监管函、股东大会等事件数据。当用户询问业绩预告、增发配股、股权质押、限售解禁、机构调研、监管函等事件数据时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：同花顺业绩预告、最近的增发配股、机构调研记录等",
				Required: true,
			},
			"page": {
				Type:     "integer",
				Desc:     "分页页码，默认1",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			page := int(gjson.Get(args, "page").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if query == "" {
				return "请输入查询语句", nil
			}
			if page <= 0 {
				page = 1
			}
			if limit <= 0 {
				limit = 10
			}
			result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryBasicInfo",
		"基本资料查询。查询全品类标的（股票、指数、基金、期货、期权、转债、债券、理财、保险等）的基础信息、发行主体、机构资料、费率、上市地点、上市日期等静态信息。当用户询问股票基本信息、基金资料、期货合约信息、债券资料、费率信息、上市日期等基本资料时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：同花顺上市日期、基金费率、期货合约详情、可转债基本信息等",
				Required: true,
			},
			"page": {
				Type:     "integer",
				Desc:     "分页页码，默认1",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			page := int(gjson.Get(args, "page").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if query == "" {
				return "请输入查询语句", nil
			}
			if page <= 0 {
				page = 1
			}
			if limit <= 0 {
				limit = 10
			}
			result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryFinance",
		"财务数据查询。查询全市场个股营业收入、净利润、毛利率、净利率、ROE、ROA、负债率、现金流、市盈率、市净率、市销率等财务指标。当用户询问股票财务指标、营业收入、净利润、ROE、负债率、现金流、毛利率、净利率等财务数据时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：同花顺营业收入、ROE最高的股票、负债率最低的行业等",
				Required: true,
			},
			"page": {
				Type:     "integer",
				Desc:     "分页页码，默认1",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			page := int(gjson.Get(args, "page").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if query == "" {
				return "请输入查询语句", nil
			}
			if page <= 0 {
				page = 1
			}
			if limit <= 0 {
				limit = 10
			}
			result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryIndustry",
		"行业数据查询。查询行业估值、行业财务指标、行业盈利数据、行业行情数据、板块排名等行业维度数据，支持自然语言问句输入。当用户询问行业数据、行业估值、行业排名、行业财务、行业盈利、行业行情、板块排名等行业相关问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：A股行业估值排名、银行业盈利数据、新能源板块行情等",
				Required: true,
			},
			"page": {
				Type:     "integer",
				Desc:     "分页页码，默认1",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			page := int(gjson.Get(args, "page").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if query == "" {
				return "请输入查询语句", nil
			}
			if page <= 0 {
				page = 1
			}
			if limit <= 0 {
				limit = 10
			}
			result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryManagement",
		"公司股东股本查询。查询股本结构（总股本、流通股本、限售股本等）、股权结构、股东户数、前十大股东/流通股东、主要持有人、实控人信息、股权质押情况、高管信息（董事会、监事会、高管团队等）。当用户询问股本结构、股东户数、前十大股东、实控人、股权质押、高管等股东股本数据时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：同花顺股本结构、前十大股东、实控人信息、股东户数变化等",
				Required: true,
			},
			"page": {
				Type:     "integer",
				Desc:     "分页页码，默认1",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			page := int(gjson.Get(args, "page").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if query == "" {
				return "请输入查询语句", nil
			}
			if page <= 0 {
				page = 1
			}
			if limit <= 0 {
				limit = 10
			}
			result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryFundFinance",
		"基金理财查询。对基金做业绩、持仓、风险、评级、获奖、基金经理、基金公司综合分析，支持自然语言问句输入，返回相关基金理财数据结果。当用户询问基金查询、基金业绩、基金持仓、基金风险、基金评级、基金获奖、基金经理、基金公司分析等基金理财相关问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：业绩最好的基金有哪些、基金持仓明细、基金风险评级等",
				Required: true,
			},
			"page": {
				Type:     "integer",
				Desc:     "分页页码，默认1",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			page := int(gjson.Get(args, "page").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if query == "" {
				return "请输入查询语句", nil
			}
			if page <= 0 {
				page = 1
			}
			if limit <= 0 {
				limit = 10
			}
			result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryBusinessData",
		"公司经营数据查询。查询主营业务构成、主要客户、供应商、参控股公司、股权投资、重大合同等经营相关数据，支持自然语言问句输入，返回相关经营数据结果。当用户询问主营业务构成、主要客户、供应商信息、参控股公司、股权投资、重大合同等经营数据时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：同花顺主营业务构成、主要客户、供应商信息、参控股公司等",
				Required: true,
			},
			"page": {
				Type:     "integer",
				Desc:     "分页页码，默认1",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			page := int(gjson.Get(args, "page").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if query == "" {
				return "请输入查询语句", nil
			}
			if page <= 0 {
				page = 1
			}
			if limit <= 0 {
				limit = 10
			}
			result := iwencaiapi.NewIwencaiAPI().QueryToMarkdown(query, page, limit)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"StockEarningsReview",
		"个股业绩点评。获取上市公司业绩点评报告，包含营收分析、利润分析、财务指标解读等深度内容。支持沪深京港美市场股票。当用户询问个股业绩点评、财报分析、业绩报告、营收利润分析等问题时使用此工具。数据来源于东方财富AI。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "股票名称或代码，如：贵州茅台、600519、宁德时代等",
				Required: true,
			},
			"reportDate": {
				Type:     "string",
				Desc:     "报告期，格式YYYY-MM-DD，如：2024-12-31。不填则使用最新报告期",
				Required: false,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			reportDate := gjson.Get(args, "reportDate").String()
			if query == "" {
				return "请输入股票名称或代码", nil
			}
			result := emapi.NewEmAPI().EarningsReviewToMarkdown(query, reportDate)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"IndustryResearch",
		"行业研究报告生成。根据行业关键词生成深度行业研究报告，包含行业概况、市场规模、竞争格局、发展趋势、投资建议等内容。当用户要求生成行业研究报告、行业深度分析、产业分析、行业趋势分析等时使用此工具。数据来源于东方财富AI。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "行业关键词，如：半导体、新能源汽车、AI芯片、消费电子等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入行业关键词", nil
			}
			result := emapi.NewEmAPI().IndustryResearchToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"TrackingReport",
		"个股/行业跟踪报告。根据用户输入的股票或行业关键词，生成跟踪报告，包含最新动态、核心观点、关键指标变化、重要事件梳理等内容。支持A股、港股、美股及行业板块。当用户要求生成跟踪报告、最新动态跟踪、个股跟踪、行业跟踪等时使用此工具。数据来源于东方财富AI。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "股票名称/代码或行业关键词，如：贵州茅台、600519、半导体行业等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入股票名称/代码或行业关键词", nil
			}
			result := emapi.NewEmAPI().TrackingReportToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"FinanceDataQuery",
		"金融数据查询。基于东方财富数据库，支持自然语言查询金融结构化数据，覆盖A股、港股、美股、基金、债券等多种资产，包含实时行情、公司信息、估值指标、财务报表等。单次查询最多支持5个实体。当用户需要查询具体的金融数据、指标数值、财务数据、行情数据等结构化数据时使用此工具。数据来源于东方财富妙想。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询，如：贵州茅台最近一年的营业收入和净利润、沪深300当前点位和成交额、东方财富和拼多多最近一年的营收等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入查询内容", nil
			}
			result := emapi.NewEmAPI().FinanceDataQueryToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"ComparableCompanyAnalysis",
		"可比公司分析(东方财富妙想)。对指定公司进行可比公司分析，包括财务指标对比和估值对比，帮助判断公司相对估值水平。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "公司名称或股票代码，如：贵州茅台、东方财富",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入公司名称或股票代码", nil
			}
			return emapi.NewEmAPI().ComparableCompanyAnalysisToMarkdown(query), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetTdxCompanyInfo",
		"通过通达信协议获取股票F10公司资料，包括公司简介、股本结构、财务摘要、除权除息等完整信息。当东方财富F10接口不可用或需要补充数据时可使用此工具。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码,如：600519.SH。上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请提供股票代码参数 stockCode", nil
			}
			api := tdxapi.NewTdxKLineApi()
			bundle := api.GetF10Data(stockCode)
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s F10公司资料（通达信）\n\n", stockCode))
			for _, s := range bundle.Sections {
				sb.WriteString(fmt.Sprintf("## %s\n\n%s\n\n", s.Name, s.Content))
			}
			if bundle.Finance != nil {
				f := bundle.Finance
				sb.WriteString("## 财务摘要\n\n")
				sb.WriteString("| 指标 | 值 |\n|---|---|\n")
				sb.WriteString(fmt.Sprintf("| 股票代码 | %s |\n", f.Code))
				if f.IPODate != "" {
					sb.WriteString(fmt.Sprintf("| 上市日期 | %s |\n", f.IPODate))
				}
				sb.WriteString(fmt.Sprintf("| 每股收益 | %.4f |\n", f.EPS))
				sb.WriteString(fmt.Sprintf("| 每股净资产 | %.4f |\n", f.NetAssetsPerShare))
				sb.WriteString(fmt.Sprintf("| 流通股本(万股) | %.2f |\n", f.FloatShares))
				sb.WriteString(fmt.Sprintf("| 总股本(万股) | %.2f |\n", f.TotalShares))
				sb.WriteString(fmt.Sprintf("| 总资产(万元) | %.2f |\n", f.TotalAssets))
				sb.WriteString(fmt.Sprintf("| 净资产(万元) | %.2f |\n", f.TotalEquity))
				sb.WriteString(fmt.Sprintf("| 营业收入(万元) | %.2f |\n", f.OperatingRevenue))
				sb.WriteString(fmt.Sprintf("| 净利润(万元) | %.2f |\n", f.NetProfit))
				sb.WriteString(fmt.Sprintf("| 股东人数 | %.0f |\n", f.ShareholderCount))
				sb.WriteString("\n")
			}
			if len(bundle.XDXR) > 0 {
				sb.WriteString("## 除权除息\n\n")
				sb.WriteString("| 日期 | 类别 | 分红(每股) | 送转股 | 配股价 | 配股 |\n|---|---|---|---|---|---|\n")
				for _, x := range bundle.XDXR {
					fh := "-"
					if x.Fenhong != nil {
						fh = fmt.Sprintf("%.4f", *x.Fenhong)
					}
					szg := "-"
					if x.Songzhuangu != nil {
						szg = fmt.Sprintf("%.4f", *x.Songzhuangu)
					}
					pgj := "-"
					if x.Peigujia != nil {
						pgj = fmt.Sprintf("%.2f", *x.Peigujia)
					}
					pg := "-"
					if x.Peigu != nil {
						pg = fmt.Sprintf("%.4f", *x.Peigu)
					}
					sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n", x.Date, x.Name, fh, szg, pgj, pg))
				}
				sb.WriteString("\n")
			}
			return sb.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetTdxFinanceInfo",
		"通过通达信协议获取股票财务信息，包括每股收益、总资产、净资产、营业收入、净利润、股东人数等核心财务指标。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码,如：600519.SH。上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请提供股票代码参数 stockCode", nil
			}
			api := tdxapi.NewTdxKLineApi()
			f := api.GetFinanceInfo(stockCode)
			if f == nil {
				return fmt.Sprintf("%s：获取财务信息失败", stockCode), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s 财务信息（通达信）\n\n", stockCode))
			sb.WriteString("| 指标 | 值 |\n|---|---|\n")
			sb.WriteString(fmt.Sprintf("| 股票代码 | %s |\n", f.Code))
			if f.IPODate != "" {
				sb.WriteString(fmt.Sprintf("| 上市日期 | %s |\n", f.IPODate))
			}
			if f.UpdatedDate != "" {
				sb.WriteString(fmt.Sprintf("| 更新日期 | %s |\n", f.UpdatedDate))
			}
			sb.WriteString(fmt.Sprintf("| 每股收益 | %.4f |\n", f.EPS))
			sb.WriteString(fmt.Sprintf("| 每股净资产 | %.4f |\n", f.NetAssetsPerShare))
			sb.WriteString(fmt.Sprintf("| 流通股本(万股) | %.2f |\n", f.FloatShares))
			sb.WriteString(fmt.Sprintf("| 总股本(万股) | %.2f |\n", f.TotalShares))
			sb.WriteString(fmt.Sprintf("| 总资产(万元) | %.2f |\n", f.TotalAssets))
			sb.WriteString(fmt.Sprintf("| 净资产(万元) | %.2f |\n", f.TotalEquity))
			sb.WriteString(fmt.Sprintf("| 营业收入(万元) | %.2f |\n", f.OperatingRevenue))
			sb.WriteString(fmt.Sprintf("| 营业成本(万元) | %.2f |\n", f.OperatingCost))
			sb.WriteString(fmt.Sprintf("| 营业利润(万元) | %.2f |\n", f.OperatingProfit))
			sb.WriteString(fmt.Sprintf("| 净利润(万元) | %.2f |\n", f.NetProfit))
			sb.WriteString(fmt.Sprintf("| 股东人数 | %.0f |\n", f.ShareholderCount))
			sb.WriteString(fmt.Sprintf("| 资本公积金(万元) | %.2f |\n", f.CapitalReserve))
			sb.WriteString(fmt.Sprintf("| 未分配利润(万元) | %.2f |\n", f.UndistributedProfit))
			sb.WriteString("\n")
			return sb.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetTdxXDXRInfo",
		"通过通达信协议获取股票除权除息信息，包括分红、配股、送转股等历史记录及股本变动情况。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码,如：600519.SH。上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请提供股票代码参数 stockCode", nil
			}
			api := tdxapi.NewTdxKLineApi()
			items := api.GetXDXRInfo(stockCode)
			if items == nil || len(*items) == 0 {
				return fmt.Sprintf("%s：暂无除权除息数据", stockCode), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s 除权除息信息（通达信）\n\n", stockCode))
			sb.WriteString("| 日期 | 类别 | 分红(每股) | 送转股 | 配股价 | 配股 |\n|---|---|---|---|---|---|\n")
			for _, x := range *items {
				fh := "-"
				if x.Fenhong != nil {
					fh = fmt.Sprintf("%.4f", *x.Fenhong)
				}
				szg := "-"
				if x.Songzhuangu != nil {
					szg = fmt.Sprintf("%.4f", *x.Songzhuangu)
				}
				pgj := "-"
				if x.Peigujia != nil {
					pgj = fmt.Sprintf("%.2f", *x.Peigujia)
				}
				pg := "-"
				if x.Peigu != nil {
					pg = fmt.Sprintf("%.4f", *x.Peigu)
				}
				sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %s |\n", x.Date, x.Name, fh, szg, pgj, pg))
			}
			sb.WriteString("\n")
			return sb.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetTdxCompanyCategory",
		"通过通达信协议获取股票F10分类信息。不传category参数时返回所有可用分类名称列表；传入category参数时返回该分类的详细内容。可用分类包括：最新提示、公司概况、财务分析、股本结构、股东研究、机构持股、分红融资、高管治理、资金动向、资本运作、热点题材、公司公告、公司报道、经营分析、行业分析、研报评级。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码,如：600519.SH。上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
				Required: true,
			},
			"category": {
				Type:     "string",
				Desc:     "F10分类名称，如：公司概况、财务分析、股本结构、股东研究、机构持股、分红融资、高管治理、资金动向、资本运作、热点题材、公司公告、公司报道、经营分析、行业分析、研报评级、最新提示。不传或为空时返回所有可用分类列表。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			category := gjson.Get(args, "category").String()
			if stockCode == "" {
				return "请提供股票代码参数 stockCode", nil
			}
			api := tdxapi.NewTdxKLineApi()
			if category == "" {
				cats := api.GetF10CategoryList(stockCode)
				if cats == nil || len(*cats) == 0 {
					return fmt.Sprintf("%s：获取分类列表失败", stockCode), nil
				}
				var sb strings.Builder
				sb.WriteString(fmt.Sprintf("# %s F10可用分类列表（通达信）\n\n", stockCode))
				sb.WriteString("| 序号 | 分类名称 |\n|---|---|\n")
				for i, c := range *cats {
					sb.WriteString(fmt.Sprintf("| %d | %s |\n", i+1, c.Name))
				}
				sb.WriteString("\n> 提示：传入 category 参数可获取对应分类的详细内容。\n")
				return sb.String(), nil
			}
			section := api.GetF10CategoryContent(stockCode, category)
			if section == nil || section.Content == "" {
				return fmt.Sprintf("%s：分类 '%s' 获取失败或内容为空", stockCode, category), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s - %s（通达信）\n\n", stockCode, section.Name))
			sb.WriteString(section.Content + "\n")
			return sb.String(), nil
		},
	))

	// GetTdxSymbolBelongBoard - 通过通达信MAC接口获取股票所属板块信息
	tools = append(tools, NewDataToolWrapper(
		"GetTdxSymbolBelongBoard",
		"通过通达信MAC接口获取股票所属板块信息，包括行业板块、概念板块、地域板块、风格板块等，以及板块指数、涨停/跌停家数等数据。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码,如：600519.SH。上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾，港股以.HK结尾。多只时可用英文逗号分隔。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请提供股票代码参数 stockCode", nil
			}
			api := tdxapi.NewTdxKLineApi()
			items := api.GetMACSymbolBelongBoard(stockCode)
			if items == nil || len(*items) == 0 {
				return fmt.Sprintf("%s：获取所属板块信息失败或无数据", stockCode), nil
			}
			return util.MarkdownTableWithTitle(stockCode+" 所属板块（通达信MAC）", *items), nil
		},
	))

	// 融资融券余额排名（行业/概念/个股），数据来源于同花顺
	tools = append(tools, NewDataToolWrapper(
		"GetRzrqRank",
		"获取融资融券余额排名数据（行业/概念/个股），含融资余额、融券余额、净买入额、两融余额、余额增幅、涨跌幅等。金额字段单位为千元。数据来源于同花顺。当指定日期无数据时会自动向前回退最多7天。",
		map[string]*schema.ParameterInfo{
			"type": {
				Type:     "string",
				Desc:     "排名维度：hyList(行业)/gnList(概念)/ggList(个股)，默认 hyList",
				Required: false,
			},
			"sortKey": {
				Type:     "string",
				Desc:     "排序字段，默认 jmr(净买入额)。可选: jmr/rzye/rqye/rzmre/rzjmce/lrye/yezf/close_profit",
				Required: false,
			},
			"sortType": {
				Type:     "string",
				Desc:     "排序方式：desc(降序,默认)/asc(升序)",
				Required: false,
			},
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式 YYYY-MM-DD，留空取最新",
				Required: false,
			},
			"length": {
				Type:     "integer",
				Desc:     "返回条数，默认20",
				Required: false,
			},
		},
		func(args string) (string, error) {
			rzrqType := gjson.Get(args, "type").String()
			if rzrqType == "" {
				rzrqType = "hyList"
			}
			sortKey := gjson.Get(args, "sortKey").String()
			sortType := gjson.Get(args, "sortType").String()
			date := gjson.Get(args, "date").String()
			length := int(gjson.Get(args, "length").Int())
			if length <= 0 {
				length = 20
			}

			res := newsapi.NewMarketNewsApi().RzrqRank(rzrqType, sortKey, sortType, date, length, 0)
			// 无数据时逐日回退，最多尝试前 7 天
			if res == nil || len(res.List) == 0 {
				loc, _ := time.LoadLocation("Asia/Shanghai")
				baseTs := time.Now().In(loc)
				if date != "" {
					if parsed, err := time.ParseInLocation("2006-01-02", date, loc); err == nil {
						baseTs = parsed
					}
				}
				for i := 1; i <= 7; i++ {
					prev := baseTs.AddDate(0, 0, -i).Format("2006-01-02")
					res = newsapi.NewMarketNewsApi().RzrqRank(rzrqType, sortKey, sortType, prev, length, 0)
					if res != nil && len(res.List) > 0 {
						break
					}
				}
			}

			if res == nil || len(res.List) == 0 {
				return "无符合条件的数据", nil
			}

			// 从首条数据提取实际日期用于标题
			dataDate := ""
			if len(res.List) > 0 && res.List[0].Date > 0 {
				ts := res.List[0].Date
				if ts > 1e12 {
					ts = ts / 1000
				}
				dataDate = time.Unix(ts, 0).In(time.Local).Format("2006-01-02")
			}
			typeName := map[string]string{"hyList": "行业", "gnList": "概念", "ggList": "个股"}[res.Type]
			if typeName == "" {
				typeName = res.Type
			}
			title := fmt.Sprintf("融资融券余额排名-%s%s", typeName, func() string {
				if dataDate != "" {
					return "(" + dataDate + ")"
				}
				return ""
			}())
			md := util.MarkdownTableWithTitle(title, res.List)
			return md, nil
		},
	))

	// 融资融券余额走势（全市场汇总趋势），数据来源于同花顺
	tools = append(tools, NewDataToolWrapper(
		"GetRzrqTrend",
		"获取融资融券余额走势数据（全市场汇总），含融资余额、融资净买入、上证收盘价及涨幅的时间序列。数据来源于同花顺。",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			res := newsapi.NewMarketNewsApi().RzrqTrend("", "")
			if res == nil || len(res.Items) == 0 {
				return "无符合条件的数据", nil
			}
			var b strings.Builder
			b.WriteString(fmt.Sprintf("\n## 融资融券余额走势(全市场汇总)\n"))
			b.WriteString(fmt.Sprintf("**数据更新日期**: %s\n", res.UpdateTime))
			b.WriteString(fmt.Sprintf("**单位**: 融资余额=%s, 融资净买入=%s\n", res.RzyeUnit, res.RzjlrUnit))
			b.WriteString(util.MarkdownTable(res.Items))
			return b.String(), nil
		},
	))

	return tools
}
