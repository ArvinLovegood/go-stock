package tools

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/tidwall/gjson"
	emapi "go-stock/backend/data/eastmoney"
	iwencaiapi "go-stock/backend/data/iwencai"
	newsapi "go-stock/backend/data/news"
	stockapi "go-stock/backend/data/stock"
	tdxapi "go-stock/backend/data/tdx"
	"go-stock/backend/models"
	"go-stock/backend/util"
)

// getMarketTools 返回市场组：大盘指数、市场异动、涨跌统计、板块概览、问财行情。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getMarketTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"GlobalStockIndexesReadable",
		"获取全球主要指数概览",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			result := newsapi.NewMarketNewsApi().GlobalStockIndexesReadable(30)
			if result == "" {
				return "暂无全球指数数据。", nil
			}
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetMarketData",
		"获取市场行情数据，包括指数行情、上涨/下跌/涨停/跌停家数、涨跌分布和今日申购信息",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			return getMarketDataContent()
		},
	))

	//tools = append(tools, NewDataToolWrapper(
	//	"WebSearch",
	//	"联网搜索工具，支持搜索最新财经新闻、股票资讯、市场动态等信息。使用此工具获取实时网络数据。",
	//	map[string]*schema.ParameterInfo{
	//		"query": {
	//			Type:     "string",
	//			Desc:     "搜索关键词/问题，如：茅台最新股价、A股今日行情、人工智能板块最新消息",
	//			Required: true,
	//		},
	//		"maxResults": {
	//			Type:     "integer",
	//			Desc:     "最大返回结果数，默认10条",
	//			Required: false,
	//		},
	//	},
	//	func(args string) (string, error) {
	//		defer data.GetBrowserManager().ResetBrowser()
	//		query := gjson.Get(args, "query").String()
	//		maxResults := int(gjson.Get(args, "maxResults").Int())
	//		if query == "" {
	//			return "请输入搜索关键词", nil
	//		}
	//		if maxResults <= 0 {
	//			maxResults = 10
	//		}
	//		searchApi := data.NewWebSearchApi(30)
	//		return searchApi.SearchToMarkdown(query, maxResults), nil
	//	},
	//))

	//tools = append(tools, NewDataToolWrapper(
	//	"SearchParams",
	//	"联网搜索股票技术指标参数、财务参数、API参数等的工具，用于查询指标的计算公式、参数设置和用法说明。",
	//	map[string]*schema.ParameterInfo{
	//		"paramName": {
	//			Type:     "string",
	//			Desc:     "参数/指标名称，如：MACD、RSI、布林带、PE、PB等技术指标或财务指标名称",
	//			Required: true,
	//		},
	//		"searchScope": {
	//			Type:     "string",
	//			Desc:     "搜索范围：technical=技术指标参数, financial=财务指标参数, api=API参数说明",
	//			Required: false,
	//		},
	//	},
	//	func(args string) (string, error) {
	//		defer data.GetBrowserManager().ResetBrowser()
	//		paramName := gjson.Get(args, "paramName").String()
	//		searchScope := gjson.Get(args, "searchScope").String()
	//		if paramName == "" {
	//			return "请输入参数名称", nil
	//		}
	//		var query string
	//		switch searchScope {
	//		case "technical":
	//			query = fmt.Sprintf("股票 %s 指标参数设置 计算公式 使用方法", paramName)
	//		case "financial":
	//			query = fmt.Sprintf("股票 %s 财务指标参数 计算公式 含义", paramName)
	//		case "api":
	//			query = fmt.Sprintf("%s API参数说明 接口文档", paramName)
	//		default:
	//			query = fmt.Sprintf("股票 %s 指标参数 计算公式 使用方法", paramName)
	//		}
	//		searchApi := data.NewWebSearchApi(30)
	//		return searchApi.SearchToMarkdown(query, 5), nil
	//	},
	//))

	tools = append(tools, NewDataToolWrapper(
		"GetStockChanges",
		"获取股票异动数据，包括火箭发射、快速反弹、大笔买入、封涨停板、加速下跌、高台跳水、大笔卖出、封跌停板等异动类型。",
		map[string]*schema.ParameterInfo{
			"changeTypes": {
				Type:     "string",
				Desc:     "异动类型，多个用逗号分隔：火箭发射=8201,快速反弹=8202,大笔买入=8193,封涨停板=4,打开跌停板=32,有大买盘=64,竞价上涨=8207,高开5日线=8209,向上缺口=8211,60日新高=8213,60日大幅上涨=8215,加速下跌=8204,高台跳水=8203,大笔卖出=8194,封跌停板=8,打开涨停板=16,有大卖盘=128,竞价下跌=8208,低开5日线=8210,向下缺口=8212,60日新低=8214,60日大幅下跌=8216。默认查询火箭发射、快速反弹、大笔买入、封涨停板、加速下跌、高台跳水、大笔卖出、封跌停板",
				Required: false,
			},
			"pageSize": {
				Type:     "integer",
				Desc:     "每页条数，默认20",
				Required: false,
			},
		},
		func(args string) (string, error) {
			changeTypesStr := gjson.Get(args, "changeTypes").String()
			pageSize := int(gjson.Get(args, "pageSize").Int())
			if pageSize <= 0 {
				pageSize = 20
			}

			var changeTypes []int
			if changeTypesStr != "" {
				typeMap := map[string]int{
					"火箭发射": 8201, "快速反弹": 8202, "大笔买入": 8193, "封涨停板": 4,
					"打开跌停板": 32, "有大买盘": 64, "竞价上涨": 8207, "高开5日线": 8209,
					"向上缺口": 8211, "60日新高": 8213, "60日大幅上涨": 8215,
					"加速下跌": 8204, "高台跳水": 8203, "大笔卖出": 8194, "封跌停板": 8,
					"打开涨停板": 16, "有大卖盘": 128, "竞价下跌": 8208, "低开5日线": 8210,
					"向下缺口": 8212, "60日新低": 8214, "60日大幅下跌": 8216,
				}
				for _, t := range strings.Split(changeTypesStr, ",") {
					t = strings.TrimSpace(t)
					if code, ok := typeMap[t]; ok {
						changeTypes = append(changeTypes, code)
					} else if code, err := strconv.Atoi(t); err == nil {
						changeTypes = append(changeTypes, code)
					}
				}
			}

			return stockapi.NewStockChangesApi().GetStockChangesReadable(changeTypes, 0, pageSize), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockChangeHistoryList",
		"查询股票异动历史记录。可以根据股票代码、股票名称、异动类型、日期范围、成交量、金额、涨跌幅、行业、概念等条件筛选历史异动数据。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码筛选（可选），支持模糊匹配",
				Required: false,
			},
			"stockName": {
				Type:     "string",
				Desc:     "股票名称筛选（可选），支持模糊匹配",
				Required: false,
			},
			"changeType": {
				Type:     "integer",
				Desc:     "异动类型代码筛选（可选）。完整列表：8201=火箭发射,8202=快速反弹,8193=大笔买入,4=封涨停板,32=打开跌停板,64=有大买盘,8207=竞价上涨,8209=高开5日线,8211=向上缺口,8213=60日新高,8215=60日大幅上涨,8204=加速下跌,8203=高台跳水,8194=大笔卖出,8=封跌停板,16=打开涨停板,128=有大卖盘,8208=竞价下跌,8210=低开5日线,8212=向下缺口,8214=60日新低,8216=60日大幅下跌",
				Required: false,
			},
			"typeName": {
				Type:     "string",
				Desc:     "异动类型名称筛选（可选），如 火箭发射/大笔买入/封涨停板/60日新低 等，见 changeType 参数说明中的类型名",
				Required: false,
			},
			"startDate": {
				Type:     "string",
				Desc:     "开始日期，格式：YYYY-MM-DD（可选）",
				Required: true,
			},
			"endDate": {
				Type:     "string",
				Desc:     "结束日期，格式：YYYY-MM-DD（可选）",
				Required: true,
			},
			"startTime": {
				Type:     "string",
				Desc:     "开始时间，格式：HH:MM:SS（可选）",
				Required: true,
			},
			"endTime": {
				Type:     "string",
				Desc:     "结束时间，格式：HH:MM:SS（可选）",
				Required: true,
			},
			"minVolume": {
				Type:     "integer",
				Desc:     "最小成交量筛选（股），如50000表示大于500手（可选）",
				Required: false,
			},
			"minAmount": {
				Type:     "number",
				Desc:     "最小金额筛选（元），如10000000表示大于1000万（可选）",
				Required: false,
			},
			"minChangeRate": {
				Type:     "number",
				Desc:     "最小涨跌幅筛选（%），如5表示涨幅大于5%（可选）",
				Required: false,
			},
			"maxChangeRate": {
				Type:     "number",
				Desc:     "最大涨跌幅筛选（%），如-5表示跌幅小于-5%（可选）",
				Required: false,
			},
			"industry": {
				Type:     "string",
				Desc:     "行业关键词筛选（可选），支持模糊匹配",
				Required: false,
			},
			"concept": {
				Type:     "string",
				Desc:     "概念关键词筛选（可选），支持模糊匹配",
				Required: false,
			},
			"page": {
				Type:     "integer",
				Desc:     "页码，默认1",
				Required: true,
			},
			"pageSize": {
				Type:     "integer",
				Desc:     "每页条数，默认20",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			stockName := gjson.Get(args, "stockName").String()
			changeType := int(gjson.Get(args, "changeType").Int())
			typeName := gjson.Get(args, "typeName").String()
			startDate := gjson.Get(args, "startDate").String()
			endDate := gjson.Get(args, "endDate").String()
			page := int(gjson.Get(args, "page").Int())
			pageSize := int(gjson.Get(args, "pageSize").Int())
			startTime := gjson.Get(args, "startTime").String()
			endTime := gjson.Get(args, "endTime").String()
			minVolume := gjson.Get(args, "minVolume").Int()
			minAmount := gjson.Get(args, "minAmount").Float()
			minChangeRate := gjson.Get(args, "minChangeRate").Float()
			maxChangeRate := gjson.Get(args, "maxChangeRate").Float()
			industry := gjson.Get(args, "industry").String()
			concept := gjson.Get(args, "concept").String()

			if page <= 0 {
				page = 1
			}
			if pageSize <= 0 {
				pageSize = 20
			}

			query := models.StockChangeHistoryQuery{
				StockCode:     stockCode,
				StockName:     stockName,
				ChangeType:    changeType,
				TypeName:      typeName,
				StartDate:     startDate,
				EndDate:       endDate,
				Page:          page,
				PageSize:      pageSize,
				StartTime:     startTime,
				EndTime:       endTime,
				MinVolume:     minVolume,
				MinAmount:     minAmount,
				MinChangeRate: minChangeRate,
				MaxChangeRate: maxChangeRate,
				Industry:      industry,
				Concept:       concept,
			}

			pageData, err := stockapi.NewStockChangeHistoryService().GetHistoryList(query)
			if err != nil {
				return "", err
			}

			if pageData == nil || len(pageData.List) == 0 {
				return "未找到符合条件的异动历史记录", nil
			}

			type historyRow struct {
				ChangeTime string  `md:"异动时间"`
				ChangeDate string  `md:"异动日期"`
				StockCode  string  `md:"股票代码"`
				StockName  string  `md:"股票名称"`
				TypeName   string  `md:"异动类型"`
				Volume     int64   `md:"成交量(股)"`
				Price      float64 `md:"价格"`
				ChangeRate float64 `md:"涨跌幅(%)"`
				Amount     float64 `md:"金额"`
				Industry   string  `md:"所属行业"`
				Concept    string  `md:"所属概念"`
			}

			var rows []historyRow
			for _, item := range pageData.List {
				rows = append(rows, historyRow{
					ChangeTime: item.ChangeTime,
					ChangeDate: item.ChangeDate,
					StockCode:  item.StockCode,
					StockName:  item.StockName,
					TypeName:   item.TypeName,
					Volume:     item.Volume,
					Price:      item.Price,
					ChangeRate: item.ChangeRate,
					Amount:     item.Amount,
					Industry:   item.Industry,
					Concept:    item.Concept,
				})
			}

			summary := fmt.Sprintf("共找到 %d 条异动历史记录，当前第 %d/%d 页", pageData.Total, page, pageData.TotalPages)
			return summary + "\n\n" + util.MarkdownTableWithTitle("股票异动历史记录", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetDailyChangeStats",
		"获取近N日每日异动统计趋势，包括每天的上涨异动数、下跌异动数、封涨停数、封跌停数和总异动数。用于分析市场异动活跃度的变化趋势。",
		map[string]*schema.ParameterInfo{
			"days": {
				Type:     "integer",
				Desc:     "查询天数，如7表示近7日，30表示近30日，默认30",
				Required: false,
			},
		},
		func(args string) (string, error) {
			days := int(gjson.Get(args, "days").Int())
			if days <= 0 {
				days = 30
			}
			result, err := stockapi.NewStockChangeHistoryService().GetDailyChangeStats(days)
			if err != nil {
				return "", err
			}
			if len(result) == 0 {
				return "暂无异动统计数据", nil
			}
			type row struct {
				ChangeDate string `md:"日期"`
				TotalCount int64  `md:"总异动数"`
				UpCount    int64  `md:"上涨异动"`
				DownCount  int64  `md:"下跌异动"`
				LimitUp    int64  `md:"封涨停"`
				LimitDown  int64  `md:"封跌停"`
			}
			var rows []row
			for _, d := range result {
				rows = append(rows, row{
					ChangeDate: d.ChangeDate,
					TotalCount: d.TotalCount,
					UpCount:    d.UpCount,
					DownCount:  d.DownCount,
					LimitUp:    d.LimitUp,
					LimitDown:  d.LimitDown,
				})
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("近%d日每日异动统计", days), rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetChangeRank",
		"获取异动次数排行榜，支持按股票、行业、概念三个维度排名，区分利好异动（封涨停板、火箭发射、快速反弹等）和利空异动（封跌停板、高台跳水、加速下跌等）。",
		map[string]*schema.ParameterInfo{
			"days": {
				Type:     "integer",
				Desc:     "查询天数，1=当日，3=近3日，5=近5日，10=近10日，默认1",
				Required: false,
			},
			"topN": {
				Type:     "integer",
				Desc:     "返回排名前N个，默认20",
				Required: false,
			},
		},
		func(args string) (string, error) {
			days := int(gjson.Get(args, "days").Int())
			if days <= 0 {
				days = 1
			}
			topN := int(gjson.Get(args, "topN").Int())
			if topN <= 0 {
				topN = 20
			}
			result, err := stockapi.NewStockChangeHistoryService().GetChangeRank(days, topN)
			if err != nil {
				return "", err
			}
			periodLabel := "当日"
			if days > 1 {
				periodLabel = fmt.Sprintf("近%d日", days)
			}
			var sb strings.Builder
			if len(result.TopStocks) > 0 {
				type row struct {
					Rank      int    `md:"排名"`
					StockName string `md:"股票名称"`
					StockCode string `md:"股票代码"`
					UpCount   int64  `md:"利好异动"`
					DownCount int64  `md:"利空异动"`
					Total     int64  `md:"合计"`
				}
				var rows []row
				for i, d := range result.TopStocks {
					rows = append(rows, row{Rank: i + 1, StockName: d.Name, StockCode: d.Code, UpCount: d.UpCount, DownCount: d.DownCount, Total: d.Count})
				}
				sb.WriteString(util.MarkdownTableWithTitle(periodLabel+"异动次数最多的股票", rows))
				sb.WriteString("\n\n")
			}
			if len(result.TopIndustries) > 0 {
				type row struct {
					Rank      int    `md:"排名"`
					Industry  string `md:"行业"`
					UpCount   int64  `md:"利好异动"`
					DownCount int64  `md:"利空异动"`
					Total     int64  `md:"合计"`
				}
				var rows []row
				for i, d := range result.TopIndustries {
					rows = append(rows, row{Rank: i + 1, Industry: d.Name, UpCount: d.UpCount, DownCount: d.DownCount, Total: d.Count})
				}
				sb.WriteString(util.MarkdownTableWithTitle(periodLabel+"异动次数最多的行业", rows))
				sb.WriteString("\n\n")
			}
			if len(result.TopConcepts) > 0 {
				type row struct {
					Rank      int    `md:"排名"`
					Concept   string `md:"概念"`
					UpCount   int64  `md:"利好异动"`
					DownCount int64  `md:"利空异动"`
					Total     int64  `md:"合计"`
				}
				var rows []row
				for i, d := range result.TopConcepts {
					rows = append(rows, row{Rank: i + 1, Concept: d.Name, UpCount: d.UpCount, DownCount: d.DownCount, Total: d.Count})
				}
				sb.WriteString(util.MarkdownTableWithTitle(periodLabel+"异动次数最多的概念", rows))
			}
			output := sb.String()
			if output == "" {
				return "暂无异动排行数据", nil
			}
			return output, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetDailyDimensionStats",
		"按维度查询近N日每日异动趋势，支持按股票、行业、概念、异动类型四个维度查询，返回每天的利好异动数、利空异动数和总异动数。用于分析某个股票/行业/概念/异动类型在一段时间内的异动变化趋势。",
		map[string]*schema.ParameterInfo{
			"dimension": {
				Type:     "string",
				Desc:     "查询维度：stock=按股票，industry=按行业，concept=按概念，type=按异动类型",
				Required: true,
			},
			"name": {
				Type:     "string",
				Desc:     "维度名称，如股票名称/代码、行业名称、概念名称、异动类型名称",
				Required: true,
			},
			"days": {
				Type:     "integer",
				Desc:     "查询天数，默认30",
				Required: false,
			},
		},
		func(args string) (string, error) {
			dimension := gjson.Get(args, "dimension").String()
			name := gjson.Get(args, "name").String()
			days := int(gjson.Get(args, "days").Int())
			if dimension == "" || name == "" {
				return "请提供dimension和name参数", nil
			}
			if days <= 0 {
				days = 30
			}
			result, err := stockapi.NewStockChangeHistoryService().GetDailyDimensionStats(dimension, name, days)
			if err != nil {
				return "", err
			}
			if len(result) == 0 {
				return fmt.Sprintf("未找到%s[%s]的异动趋势数据", dimension, name), nil
			}
			type row struct {
				ChangeDate string `md:"日期"`
				UpCount    int64  `md:"利好异动"`
				DownCount  int64  `md:"利空异动"`
				TotalCount int64  `md:"总异动数"`
			}
			var rows []row
			for _, d := range result {
				rows = append(rows, row{
					ChangeDate: d.ChangeDate,
					UpCount:    d.UpCount,
					DownCount:  d.DownCount,
					TotalCount: d.TotalCount,
				})
			}
			dimLabels := map[string]string{"stock": "股票", "industry": "行业", "concept": "概念", "type": "异动类型"}
			title := fmt.Sprintf("%s[%s]近%d日异动趋势", dimLabels[dimension], name, days)
			return util.MarkdownTableWithTitle(title, rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetTypeStatsByDate",
		"查询某一天的异动类型分布统计，返回该天每种异动类型的利好/利空次数和总次数。用于分析某天的市场异动结构。",
		map[string]*schema.ParameterInfo{
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式：YYYY-MM-DD，如2025-04-13",
				Required: true,
			},
		},
		func(args string) (string, error) {
			date := gjson.Get(args, "date").String()
			if date == "" {
				return "请提供date参数", nil
			}
			result, err := stockapi.NewStockChangeHistoryService().GetTypeStatsByDate(date)
			if err != nil {
				return "", err
			}
			if len(result) == 0 {
				return fmt.Sprintf("未找到%s的异动类型分布数据", date), nil
			}
			type row struct {
				TypeName   string `md:"异动类型"`
				UpCount    int64  `md:"利好异动"`
				DownCount  int64  `md:"利空异动"`
				TotalCount int64  `md:"总次数"`
			}
			var rows []row
			for _, d := range result {
				rows = append(rows, row{
					TypeName:   d.TypeName,
					UpCount:    d.UpCount,
					DownCount:  d.DownCount,
					TotalCount: d.TotalCount,
				})
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("%s异动类型分布", date), rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryIwencai",
		"同花顺问财行情数据查询。支持自然语言查询股票、ETF、指数等实时价格、涨跌幅、成交量、主力资金流向、大小单、技术指标等行情数据。当用户询问股票价格、ETF行情、指数行情、涨跌幅、成交量、资金流向、技术指标等行情数据查询问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：同花顺最新价格、主力资金流向、上证指数行情、连续涨停的股票等",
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
		"QueryZhishu",
		"指数数据查询。查询上证指数、沪深300、创业板指、恒生指数、纳斯达克指数等指数行情数据，支持涨跌幅、成交量、点位等指标查询。当用户询问指数数据、上证指数、沪深300、创业板指、恒生指数、纳斯达克指数、指数行情、指数涨跌幅、指数点位等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：上证指数涨跌幅、沪深300最新点位、创业板指成交量等",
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
		"QueryMacro",
		"宏观数据查询。查询GDP、CPI、PPI、利率、汇率、社融、M2、PMI、工业增加值、消费、投资、进出口等宏观经济指标数据。当用户询问宏观经济数据、GDP、CPI、PPI、利率、汇率、社融、M2、PMI等宏观经济指标时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：2024年中国GDP、最近一期CPI、LPR利率、M2增速等",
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
		"QueryFutures",
		"期货期权数据查询。查询期货期权的行情数据（价格、涨跌幅、成交量等）、波动率数据（隐含波动率、历史波动率等）、产销数据（库存、产量、销量等）、会员持仓数据（持仓量、持仓变化等）、会员榜单数据（成交量排行、持仓量排行等）、行权数据（行权价、行权量等）。当用户询问期货行情、期权波动率、期货持仓、期货产销、会员持仓、行权等期货期权数据时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：沪铜期货最新行情、50ETF期权隐含波动率、螺纹钢期货会员持仓排名等",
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
		"QueryStockConnect",
		"沪深港通资金流查询。查询北向资金（沪股通、深股通）和南向资金（港股通）的净流入流出、个股资金流向、板块资金配置、北向持股变动、AH溢价指数等沪深港通资金流数据。当用户询问北向资金、南向资金、沪深港通、沪股通、深股通、港股通、外资流入、AH溢价等资金流问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：今日北向资金净流入、沪深港通个股资金流向、北向持股变动、AH溢价指数等",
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
		"HotspotDiscovery",
		"市场热点发现(东方财富妙想)。发现当前A股市场热点板块和题材，包括热点逻辑分析和相关个股。",
		map[string]*schema.ParameterInfo{
			"question": {
				Type:     "string",
				Desc:     "热点的自然语言描述，如：今日热点、新能源热点、AI概念热点",
				Required: true,
			},
		},
		func(args string) (string, error) {
			question := gjson.Get(args, "question").String()
			if question == "" {
				return "请输入热点描述", nil
			}
			return emapi.NewEmAPI().HotspotDiscoveryToMarkdown(question), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetWallstreetcnMarketReal",
		"获取华尔街见闻全球实时行情报价。包含美元指数、欧元/美元、美元/日元、离岸人民币、现货黄金、WTI原油等品种。数据来源：华尔街见闻(wallstreetcn.com)。",
		map[string]*schema.ParameterInfo{
			"prodCodes": {
				Type:     "string",
				Desc:     "品种代码(逗号分隔)，可选：DXY.OTC=美元指数, EURUSD.OTC=欧元美元, USDJPY.OTC=美元日元, USDCNH.OTC=离岸人民币, XAUUSD.OTC=现货黄金, USCL.OTC=WTI原油。留空返回全部。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			prodCodesStr := gjson.Get(args, "prodCodes").String()
			var prodCodes []string
			if prodCodesStr != "" {
				prodCodes = strings.Split(prodCodesStr, ",")
			}
			return newsapi.NewWallstreetcnApi().GetMarketRealReadable(prodCodes), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetWallstreetcnKline",
		"获取华尔街见闻K线数据。支持美元指数、外汇、黄金、原油等品种。数据来源：华尔街见闻(wallstreetcn.com)。",
		map[string]*schema.ParameterInfo{
			"prodCode": {
				Type:     "string",
				Desc:     "品种代码：DXY.OTC=美元指数, EURUSD.OTC=欧元美元, USDJPY.OTC=美元日元, USDCNH.OTC=离岸人民币, XAUUSD.OTC=现货黄金, USCL.OTC=WTI原油",
				Required: true,
			},
			"periodType": {
				Type:     "integer",
				Desc:     "K线周期(秒)：60=1分钟, 300=5分钟, 900=15分钟, 1800=30分钟, 3600=1小时, 14400=4小时, 86400=日线",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "K线条数，默认50",
				Required: false,
			},
		},
		func(args string) (string, error) {
			prodCode := gjson.Get(args, "prodCode").String()
			periodType := int(gjson.Get(args, "periodType").Int())
			limit := int(gjson.Get(args, "limit").Int())
			if prodCode == "" {
				prodCode = "XAUUSD.OTC"
			}
			if periodType <= 0 {
				periodType = 300
			}
			if limit <= 0 {
				limit = 50
			}
			return newsapi.NewWallstreetcnApi().GetKlineReadable(prodCode, periodType, limit), nil
		},
	))

	// ---------- 通达信 ICFQS：主题投资 / 轮动 ----------

	// GetTopicRotation - 主题轮动排行（按涨跌幅）
	tools = append(tools, NewDataToolWrapper(
		"GetTopicRotation",
		"通过通达信ICFQS接口获取主题概念轮动排行（按涨跌幅排序），返回主题代码/名称、主题类型、涨跌幅、日期与排名。当用户询问题材轮动、概念板块涨跌排行时使用。",
		map[string]*schema.ParameterInfo{
			"dataNum":   {Type: "integer", Desc: "可选，返回范围：1=前后10、2=前10（默认）、3=前20、4=前30、5=后20、6=后30。取值为正整数。"},
			"dataType":  {Type: "integer", Desc: "可选，数据类型（1=按涨幅，默认 1）。"},
			"dataDate":  {Type: "integer", Desc: "可选，数据日期口径，默认 2。"},
			"themeType": {Type: "string", Desc: "可选，主题类型过滤，留空为全部。"},
			"limit":     {Type: "integer", Desc: "可选，最多返回条数，默认 30，最大 200。"},
		},
		func(args string) (string, error) {
			dataNum := agentIntArg(args, "dataNum", 2, 6)
			dataType := agentIntArg(args, "dataType", 1, 10)
			dataDate := agentIntArg(args, "dataDate", 2, 10)
			limit := agentIntArg(args, "limit", 30, 200)
			columns, rows, err := tdxapi.NewIcfqsApi().GetTopicRotation(dataNum, dataType, dataDate, strings.TrimSpace(gjson.Get(args, "themeType").String()))
			if err != nil {
				return fmt.Sprintf("主题轮动数据获取失败：%v", err), nil
			}
			return tdxapi.IcfqsMarkdown("主题轮动排行（ICFQS）", columns, rows, tdxapi.IcfqsTopicRotationLabels, limit), nil
		},
	))

	// GetHotTopics - 热门主题列表（含事件驱动说明）
	tools = append(tools, NewDataToolWrapper(
		"GetHotTopics",
		"通过通达信ICFQS接口获取当前热门主题列表，返回主题排名/代码/名称、事件日期、事件描述与详情链接，用于发现事件驱动的题材机会。",
		map[string]*schema.ParameterInfo{
			"limit": {Type: "integer", Desc: "可选，最多返回条数，默认 20，最大 100。"},
		},
		func(args string) (string, error) {
			limit := agentIntArg(args, "limit", 20, 100)
			columns, rows, err := tdxapi.NewIcfqsApi().GetHotTopics()
			if err != nil {
				return fmt.Sprintf("热门主题数据获取失败：%v", err), nil
			}
			return tdxapi.IcfqsMarkdown("热门主题（ICFQS）", columns, rows, tdxapi.IcfqsHotTopicsLabels, limit), nil
		},
	))

	// GetTopTopics - 领涨主题排行
	tools = append(tools, NewDataToolWrapper(
		"GetTopTopics",
		"通过通达信ICFQS接口获取领涨主题排行，返回主题类型代码、主题代码与名称。当用户询问当前最强题材/领涨概念时使用。",
		map[string]*schema.ParameterInfo{
			"topN": {Type: "integer", Desc: "可选，返回前 N 个主题，默认 10，最大 100。"},
		},
		func(args string) (string, error) {
			topN := agentIntArg(args, "topN", 10, 100)
			columns, rows, err := tdxapi.NewIcfqsApi().GetTopTopics(topN)
			if err != nil {
				return fmt.Sprintf("领涨主题数据获取失败：%v", err), nil
			}
			return tdxapi.IcfqsMarkdown("领涨主题排行（ICFQS）", columns, rows, tdxapi.IcfqsTopTopicsLabels, topN), nil
		},
	))

	// GetTopicStocks - 主题关联成分股
	tools = append(tools, NewDataToolWrapper(
		"GetTopicStocks",
		"通过通达信ICFQS接口获取指定主题的关联成分股列表，返回股票代码/名称、关联度、入选说明与收录日期。当用户从某个题材出发寻找具体标的时使用。",
		map[string]*schema.ParameterInfo{
			"code":    {Type: "string", Desc: "主题代码，如：880904。可从 GetHotTopics / GetTopTopics / GetTopicRotation 结果中获得。", Required: true},
			"setcode": {Type: "string", Desc: "主题所属市场代码，默认 2。"},
			"page":    {Type: "integer", Desc: "可选，页码，默认 1。"},
			"size":    {Type: "integer", Desc: "可选，每页条数，默认 30，最大 200。"},
		},
		func(args string) (string, error) {
			code := strings.TrimSpace(gjson.Get(args, "code").String())
			if code == "" {
				return "请提供主题代码参数 code", nil
			}
			setcode := strings.TrimSpace(gjson.Get(args, "setcode").String())
			if setcode == "" {
				setcode = "2"
			}
			page := agentIntArg(args, "page", 1, 0)
			size := agentIntArg(args, "size", 30, 200)
			columns, rows, err := tdxapi.NewIcfqsApi().GetTopicStocks(code, setcode, page, size)
			if err != nil {
				return fmt.Sprintf("主题成分股获取失败：%v", err), nil
			}
			return tdxapi.IcfqsMarkdown(code+" 主题成分股（ICFQS）", columns, rows, tdxapi.IcfqsTopicStocksLabels, size), nil
		},
	))

	// GetTopicKLine - 主题历史走势
	tools = append(tools, NewDataToolWrapper(
		"GetTopicKLine",
		"通过通达信ICFQS接口获取指定主题概念的历史走势（日线），返回日期、点位、涨跌幅与成交额，可用于判断题材所处阶段与持续性。",
		map[string]*schema.ParameterInfo{
			"code":    {Type: "string", Desc: "主题代码，如：880904。", Required: true},
			"setcode": {Type: "string", Desc: "主题所属市场代码，默认 2。"},
			"limit":   {Type: "integer", Desc: "可选，最多返回最近多少条，默认 30，最大 250。"},
		},
		func(args string) (string, error) {
			code := strings.TrimSpace(gjson.Get(args, "code").String())
			if code == "" {
				return "请提供主题代码参数 code", nil
			}
			setcode := strings.TrimSpace(gjson.Get(args, "setcode").String())
			if setcode == "" {
				setcode = "2"
			}
			limit := agentIntArg(args, "limit", 30, 250)
			columns, rows, err := tdxapi.NewIcfqsApi().GetTopicKLine(code, setcode)
			if err != nil {
				return fmt.Sprintf("主题走势获取失败：%v", err), nil
			}
			return tdxapi.IcfqsMarkdown(code+" 主题历史走势（ICFQS）", columns, rows, tdxapi.IcfqsTopicKLineLabels, limit), nil
		},
	))

	// ---------- 通达信 MAC：板块 / 成分 / 异动 / 盘口 ----------

	// GetMACBoardList - MAC 板块列表
	tools = append(tools, NewDataToolWrapper(
		"GetMACBoardList",
		"通过通达信MAC接口获取板块列表（板块指数、涨速、代表个股）。market=a 为A股行业板块；market=hk/us 走扩展行情节点获取港股/美股板块。当用户询问有哪些板块、板块涨速排行时使用。",
		map[string]*schema.ParameterInfo{
			"market":    {Type: "string", Desc: "可选，市场：a（A股，默认）、hk（港股）、us（美股）。"},
			"boardType": {Type: "integer", Desc: "可选，板块类别，A股默认 0（行业板块）。"},
			"count":     {Type: "integer", Desc: "可选，返回数量，默认 50，最大 300。"},
		},
		func(args string) (string, error) {
			boardType := agentIntArg(args, "boardType", 0, 65535)
			count := agentIntArg(args, "count", 50, 300)
			market := strings.TrimSpace(gjson.Get(args, "market").String())
			useEx := strings.HasPrefix(strings.ToLower(market), "hk") || strings.HasPrefix(strings.ToLower(market), "us")
			items := tdxapi.NewTdxKLineApi().GetMACBoardList(uint16(boardType), uint32(count), useEx)
			if items == nil || len(*items) == 0 {
				return "未获取到板块列表数据，请确认 market 与 boardType 参数（A股默认 market=a、boardType=0）。", nil
			}
			marketName := "A股"
			if useEx {
				marketName = "扩展行情（港股/美股）"
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("%s 板块列表（通达信MAC，共%d个）", marketName, len(*items)), *items), nil
		},
	))

	// GetMACBoardMembers - MAC 板块成分股报价
	tools = append(tools, NewDataToolWrapper(
		"GetMACBoardMembers",
		"通过通达信MAC接口获取指定板块的成分股实时报价（最新价、涨跌幅、换手率、量比、PE、成交额）。板块代码可先用 GetMACBoardList 获取；港股板块需传 market=hk。",
		map[string]*schema.ParameterInfo{
			"boardSymbol": {Type: "string", Desc: "板块代码，如：880761（A股行业板块）、HK0247（港股板块）。", Required: true},
			"market":      {Type: "string", Desc: "可选，市场：a（A股，默认）、hk（港股）、us（美股）。"},
			"count":       {Type: "integer", Desc: "可选，返回数量，默认 30，最大 200。"},
			"sortType":    {Type: "integer", Desc: "可选，排序字段，默认 14（涨速）。"},
			"sortOrder":   {Type: "integer", Desc: "可选，排序方向：1=降序（默认），0=升序。"},
		},
		func(args string) (string, error) {
			boardSymbol := strings.TrimSpace(gjson.Get(args, "boardSymbol").String())
			if boardSymbol == "" {
				return "请提供板块代码参数 boardSymbol", nil
			}
			count := agentIntArg(args, "count", 30, 200)
			sortType := agentIntArg(args, "sortType", 14, 65535)
			sortOrder := agentIntArg(args, "sortOrder", 1, 255)
			market := strings.TrimSpace(gjson.Get(args, "market").String())
			useEx := strings.HasPrefix(strings.ToLower(market), "hk") || strings.HasPrefix(strings.ToLower(market), "us")
			items := tdxapi.NewTdxKLineApi().GetMACBoardMemberQuotes(boardSymbol, uint32(count), uint16(sortType), uint8(sortOrder), useEx)
			if items == nil || len(*items) == 0 {
				return fmt.Sprintf("未获取到板块 %s 的成分股报价，请确认板块代码是否正确。", boardSymbol), nil
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("板块 %s 成分股报价（通达信MAC，共%d只）", boardSymbol, len(*items)), *items), nil
		},
	))

	// GetMACMarketMonitor - MAC 市场实时异动
	tools = append(tools, NewDataToolWrapper(
		"GetMACMarketMonitor",
		"通过通达信MAC接口获取市场实时异动监控列表（火箭发射、快速反弹、大笔买入、封涨停、高台跳水、大笔卖出等），含代码、名称、时间、异动描述与异动值。默认合并深市与沪市。",
		map[string]*schema.ParameterInfo{
			"market": {Type: "string", Desc: "可选，市场：all（默认，深市+沪市）、sz、sh、bj。"},
			"count":  {Type: "integer", Desc: "可选，每个市场返回条数，默认 30，最大 200。"},
		},
		func(args string) (string, error) {
			count := agentIntArg(args, "count", 30, 200)
			market := strings.TrimSpace(gjson.Get(args, "market").String())
			markets := tdxapi.MACMarketCodes(market)
			if markets == nil {
				return "参数 market 取值不合法，可选：all（默认）、sz、sh、bj。", nil
			}
			api := tdxapi.NewTdxKLineApi()
			merged := make([]tdxapi.MACMarketMonitorItem, 0, count*len(markets))
			for _, m := range markets {
				items := api.GetMACMarketMonitorData(m, uint32(count))
				if items == nil {
					continue
				}
				merged = append(merged, *items...)
			}
			if len(merged) == 0 {
				return "未获取到市场异动数据（可能为非交易时段或无符合条件的异动）。", nil
			}
			return util.MarkdownTableWithTitle(fmt.Sprintf("市场实时异动监控（通达信MAC，共%d条）", len(merged)), merged), nil
		},
	))

	// GetMACSymbolInfo - MAC 个股盘口摘要
	tools = append(tools, NewDataToolWrapper(
		"GetMACSymbolInfo",
		"通过通达信MAC接口获取个股盘口摘要：昨收/今开/最高/最低/最新、涨跌幅、涨速、成交量额、内盘/外盘、换手率、量比、均价。适合快速了解个股当日盘口强弱。支持一次查询多只。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "股票代码，如：600519.SH。多只时可用英文逗号分隔。", Required: true},
		},
		func(args string) (string, error) {
			codes := parseStockCodesFromArgs(args, "stockCode")
			if len(codes) == 0 {
				return "请提供股票代码参数 stockCode", nil
			}
			api := tdxapi.NewTdxKLineApi()
			sections := make([]string, 0, len(codes))
			for _, code := range codes {
				row := api.GetMACSymbolInfoData(code)
				if row == nil {
					sections = append(sections, code+"：获取MAC盘口摘要失败或无数据")
					continue
				}
				sections = append(sections, util.MarkdownTableWithTitle(code+" 盘口摘要（通达信MAC）", []tdxapi.MACSymbolInfoData{*row}))
			}
			return strings.Join(sections, "\r\n\r\n"), nil
		},
	))

	// GetTdxMinuteTrend - 分时走势（采样）
	tools = append(tools, NewDataToolWrapper(
		"GetTdxMinuteTrend",
		"通过通达信接口获取个股分时走势数据（时间、价格、均价、成交量），等间隔采样输出以控制长度，并附昨收/今开/最高/最低/最新与涨跌幅、总量额。不传 tradeDate 为当日，传则取历史日期。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "股票代码，如：600519.SH。多只时可用英文逗号分隔。", Required: true},
			"tradeDate": {Type: "string", Desc: "可选，交易日期，格式 YYYY-MM-DD；不传为当日。"},
			"points":    {Type: "integer", Desc: "可选，采样点数量，默认 30，最大 100。"},
		},
		func(args string) (string, error) {
			codes := parseStockCodesFromArgs(args, "stockCode")
			if len(codes) == 0 {
				return "请提供股票代码参数 stockCode", nil
			}
			tradeDate := strings.TrimSpace(gjson.Get(args, "tradeDate").String())
			points := agentIntArg(args, "points", 30, 100)
			api := tdxapi.NewTdxKLineApi()
			sections := make([]string, 0, len(codes))
			for _, code := range codes {
				section := tdxapi.TdxMinuteTrendSection(api, code, tradeDate, points)
				sections = append(sections, section)
			}
			return strings.Join(sections, "\r\n\r\n"), nil
		},
	))

	// GetMACMultiDayTickChart - MAC 多日分时摘要，复用数据层 MACMultiDayTickChartSection
	tools = append(tools, NewDataToolWrapper(
		"GetMACMultiDayTickChart",
		"通过通达信MAC接口获取个股多日分时摘要：返回最近N个交易日的整体概览（昨收/今开/最高/最低/最新）与每日摘要（日期、昨收、首个/末个分时时间、分时点数、日内最高/最低、收盘价、涨跌幅）。用于快速对比近几日的盘中走势强弱与量价形态，无需逐日查询分时。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "股票代码,如：600519.SH。多只时可用英文逗号分隔。", Required: true},
			"days":      {Type: "integer", Desc: "可选，返回的交易日数，默认 2，最大 10。"},
			"stockCodes": {
				Type:     "array",
				Desc:     "可选，多只股票代码列表",
				Required: false,
				ElemInfo: &schema.ParameterInfo{Type: "string"},
			},
		},
		func(args string) (string, error) {
			codes := parseStockCodesFromArgs(args, "stockCode")
			if len(codes) == 0 {
				return "参数 stockCode 或 stockCodes 不能为空", nil
			}
			days := int(gjson.Get(args, "days").Int())
			sections := make([]string, 0, len(codes))
			for _, code := range codes {
				if code == "" {
					continue
				}
				sections = append(sections, tdxapi.MACMultiDayTickChartSection(code, days))
			}
			if len(sections) == 0 {
				return "参数 stockCode 或 stockCodes 不能为空", nil
			}
			return strings.Join(sections, "\n\n"), nil
		},
	))

	// GetTopicList - ICFQS 主题（题材）分页列表，复用数据层 TopicListSection
	tools = append(tools, NewDataToolWrapper(
		"GetTopicList",
		"通过通达信ICFQS接口分页获取主题（题材）列表，可按分类与市场编码筛选。用于浏览当前市场有哪些题材主题，获取主题代码后可配合 GetTopicDetail / GetTopicStocks / GetTopicKLine 深入分析。",
		map[string]*schema.ParameterInfo{
			"category": {Type: "string", Desc: "可选，主题分类文本，留空返回全部。"},
			"setcode":  {Type: "string", Desc: "可选，市场/分类编码，留空返回全部。"},
			"page":     {Type: "integer", Desc: "可选，页码，默认 1。"},
		},
		func(args string) (string, error) {
			category := strings.TrimSpace(gjson.Get(args, "category").String())
			setcode := strings.TrimSpace(gjson.Get(args, "setcode").String())
			page := int(gjson.Get(args, "page").Int())
			return tdxapi.TopicListSection(category, setcode, page), nil
		},
	))

	// SearchTopic - ICFQS 主题关键词搜索，复用数据层 TopicSearchSection
	tools = append(tools, NewDataToolWrapper(
		"SearchTopic",
		"通过通达信ICFQS接口按关键词搜索主题（题材），返回主题代码、名称等信息。用于把热点关键词（如 固态电池、低空经济）映射到主题代码，再配合 GetTopicDetail / GetTopicStocks 查看成分股。",
		map[string]*schema.ParameterInfo{
			"keyword": {Type: "string", Desc: "主题搜索关键词，如：固态电池、低空经济。", Required: true},
		},
		func(args string) (string, error) {
			return tdxapi.TopicSearchSection(gjson.Get(args, "keyword").String()), nil
		},
	))

	// GetTopicDetail - ICFQS 主题详情，复用数据层 TopicDetailSection
	tools = append(tools, NewDataToolWrapper(
		"GetTopicDetail",
		"通过通达信ICFQS接口查询指定主题（题材）的详情信息。主题代码可先通过 SearchTopic / GetTopicList 获取。",
		map[string]*schema.ParameterInfo{
			"code":    {Type: "string", Desc: "主题代码，如 880904。", Required: true},
			"setcode": {Type: "string", Desc: "可选，市场/分类编码，默认 2。"},
		},
		func(args string) (string, error) {
			code := strings.TrimSpace(gjson.Get(args, "code").String())
			setcode := strings.TrimSpace(gjson.Get(args, "setcode").String())
			return tdxapi.TopicDetailSection(code, setcode), nil
		},
	))

	// GetTopicEvents - ICFQS 题材事件列表，复用数据层 TopicEventsSection
	tools = append(tools, NewDataToolWrapper(
		"GetTopicEvents",
		"通过通达信ICFQS接口获取题材事件列表（事件日期、主题、事件描述等），用于了解近期驱动题材的事件催化与时间线。",
		map[string]*schema.ParameterInfo{
			"limit": {Type: "integer", Desc: "可选，展示条数，默认 20，最大 200。"},
		},
		func(args string) (string, error) {
			return tdxapi.TopicEventsSection(int(gjson.Get(args, "limit").Int())), nil
		},
	))

	// GetTdxGoodsQuotesList - 通达信扩展市场商品现货行情，复用数据层 GoodsQuotesListSection
	tools = append(tools, NewDataToolWrapper(
		"GetTdxGoodsQuotesList",
		"通过通达信扩展行情接口获取商品现货（贵金属/能源/外汇/国际期货等）排序行情列表：代码、最新价、涨跌幅、今开、最高、最低、昨收、成交量、成交额。用于查看黄金白银等贵金属、原油等大宗商品现货价格。常用 market 值：46=上海黄金（贵金属）、28/29/30=郑商所/大商所/上期所期货、16/17/18=COMEX/NYMEX/CBOT外盘期货、60=期货主力合约、10=基础外汇、12=国际指数。",
		map[string]*schema.ParameterInfo{
			"market":   {Type: "integer", Desc: "可选，扩展市场类别编号，默认 0（按库默认）。常用：46=上海黄金贵金属、28=郑商所、29=大商所、30=上期所、60=期货主力、16=COMEX、17=NYMEX、18=CBOT、10=基础外汇。"},
			"start":    {Type: "integer", Desc: "可选，起始偏移条数（分页），默认 0。"},
			"count":    {Type: "integer", Desc: "可选，返回条数，默认 20，最大 50。"},
			"sortType": {Type: "integer", Desc: "可选，排序字段编号（服务端约定），默认 0。"},
			"reverse":  {Type: "boolean", Desc: "可选，是否降序排列，默认 false（升序）。"},
		},
		func(args string) (string, error) {
			market := int(gjson.Get(args, "market").Int())
			start := int(gjson.Get(args, "start").Int())
			count := int(gjson.Get(args, "count").Int())
			sortType := int(gjson.Get(args, "sortType").Int())
			reverse := gjson.Get(args, "reverse").Bool()
			if market < 0 || market > 255 {
				market = 0
			}
			return tdxapi.GoodsQuotesListSection(market, start, count, sortType, reverse), nil
		},
	))

	return tools
}
