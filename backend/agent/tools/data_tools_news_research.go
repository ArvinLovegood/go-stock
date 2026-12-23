package tools

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/tidwall/gjson"
	emapi "go-stock/backend/data/eastmoney"
	iwencaiapi "go-stock/backend/data/iwencai"
	newsapi "go-stock/backend/data/news"
	tdxapi "go-stock/backend/data/tdx"
	"go-stock/backend/util"
)

// getNewsResearchTools 返回资讯研报组：政策文件、公告、新闻检索、研报评级、涨停梯队、题材轮动。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getNewsResearchTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"InteractiveAnswer",
		"获取投资者与上市公司互动问答的数据",
		map[string]*schema.ParameterInfo{
			"page": {
				Type:     "string",
				Desc:     "分页号",
				Required: true,
			},
			"pageSize": {
				Type:     "string",
				Desc:     "分页大小",
				Required: true,
			},
			"keyWord": {
				Type:     "string",
				Desc:     "搜索关键词",
				Required: false,
			},
		},
		func(args string) (string, error) {
			page := gjson.Get(args, "page").String()
			pageSize := gjson.Get(args, "pageSize").String()
			keyWord := gjson.Get(args, "keyWord").String()
			pageNo, _ := convertor.ToInt(page)
			if pageNo == 0 {
				pageNo = 1
			}
			pageSizeNum, _ := convertor.ToInt(pageSize)
			if pageSizeNum == 0 {
				pageSizeNum = 50
			}
			datas := newsapi.NewMarketNewsApi().InteractiveAnswer(int(pageNo), int(pageSizeNum), keyWord)
			content := util.MarkdownTableWithTitle("投资互动数据", datas.Results)
			return content, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockResearchReport",
		"获取市场分析师的股票研究报告。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			news := newsapi.NewMarketNewsApi()
			res := news.StockResearchReport(stockCode, 30)
			var md strings.Builder
			for _, a := range res {
				d, ok := a.(map[string]any)
				if !ok {
					continue
				}
				infoCode, _ := d["infoCode"].(string)
				md.WriteString(news.GetIndustryReportInfo(infoCode))
			}
			out := strings.TrimSpace(md.String())
			if out == "" {
				return stockCode + "：未查询到相关研究报告。", nil
			}
			return "### " + stockCode + " 研究报告\r\n" + out, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetNewsListData",
		"获取新闻资讯",
		map[string]*schema.ParameterInfo{
			"startTime": {
				Type:     "string",
				Desc:     "开始时间（如：2026-02-23 00:00:00）",
				Required: true,
			},
			"keyWord": {
				Type:     "string",
				Desc:     "搜索关键词",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "每页条数",
				Required: false,
			},
			"page": {
				Type:     "integer",
				Desc:     "页码",
				Required: false,
			},
			"pageSize": {
				Type:     "integer",
				Desc:     "每页条数",
				Required: false,
			},
		},
		func(args string) (string, error) {
			startTime := gjson.Get(args, "startTime").String()
			keyWord := gjson.Get(args, "keyWord").String()
			limit := int(gjson.Get(args, "limit").Int())
			page := int(gjson.Get(args, "page").Int())
			pageSize := int(gjson.Get(args, "pageSize").Int())
			if pageSize <= 0 {
				pageSize = limit
			}
			if pageSize <= 0 {
				pageSize = 20
			}
			if page < 1 {
				page = 1
			}

			parseTime, err := time.Parse(time.DateTime, startTime)
			if err != nil {
				parseTime = time.Now().Add(-time.Hour * 24)
			}
			list, total := newsapi.NewMarketNewsApi().GetNewsListData(keyWord, parseTime, page, pageSize)

			var md strings.Builder
			md.WriteString("### 最近新闻资讯（共 " + convertor.ToString(total) + " 条，本页 " + convertor.ToString(len(*list)) + " 条）\r\n")
			for _, d := range *list {
				md.WriteString(d.DataTime.Format(time.DateTime) + " " + stripHTMLForAI(d.Content) + "\r\n")
			}
			return md.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"StockNotice",
		"获取上市公司公告列表",
		map[string]*schema.ParameterInfo{
			"stock_list": {
				Type:     "string",
				Desc:     "股票代码，多只用英文逗号分隔",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockList := gjson.Get(args, "stock_list").String()
			res := newsapi.NewMarketNewsApi().StockNotice(stockList)
			if len(res) == 0 {
				return "未查询到相关上市公司公告。", nil
			}

			type row struct {
				Title      string `md:"公告标题"`
				NoticeDate string `md:"公告日期"`
				ColumnName string `md:"公告类型"`
			}
			var rows []row
			for _, a := range res {
				m, ok := a.(map[string]any)
				if !ok {
					continue
				}
				if m["columns"].([]any) != nil && len(m["columns"].([]any)) > 0 {
					columns := m["columns"].([]any)[0].(map[string]any)
					rows = append(rows, row{
						Title:      convertor.ToString(m["title"]),
						NoticeDate: convertor.ToString(m["notice_date"]),
						ColumnName: convertor.ToString(columns["column_name"]),
					})
				} else {
					rows = append(rows, row{
						Title:      convertor.ToString(m["title"]),
						NoticeDate: convertor.ToString(m["notice_date"]),
					})
				}
			}
			md := util.MarkdownTableWithTitle("上市公司公告", rows)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetSecuritiesCompanyOpinion",
		"获取券商/机构的市场分析观点",
		map[string]*schema.ParameterInfo{
			"startDate": {
				Type:     "string",
				Desc:     "开始时间（如：2026-02-23）",
				Required: true,
			},
			"endDate": {
				Type:     "string",
				Desc:     "结束时间（如：2026-02-26）",
				Required: true,
			},
		},
		func(args string) (string, error) {
			startDate := gjson.Get(args, "startDate").String()
			endDate := gjson.Get(args, "endDate").String()
			res := newsapi.NewMarketNewsApi().GetSecuritiesCompanyOpinion(startDate, endDate)
			var md strings.Builder
			for _, d := range res.Data {
				md.WriteString(d.OpinionData + "\r\n")
			}
			return md.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetHotStockList",
		"获取雪球热门股票排行榜",
		map[string]*schema.ParameterInfo{
			"marketType": {
				Type:     "string",
				Desc:     "市场类型：全球(10)、沪深(12)、港股(13)、美股(11)",
				Required: false,
			},
			"size": {
				Type:     "integer",
				Desc:     "返回条数，默认20",
				Required: false,
			},
		},
		func(args string) (string, error) {
			marketType := gjson.Get(args, "marketType").String()
			size := int(gjson.Get(args, "size").Int())
			if size <= 0 {
				size = 20
			}
			if marketType == "" {
				marketType = "10"
			}
			hotItems := newsapi.NewMarketNewsApi().XUEQIUHotStock(size, marketType)
			if hotItems == nil || len(*hotItems) == 0 {
				return "暂无热门股票数据", nil
			}
			type hotStockRow struct {
				Rank    int     `md:"排名"`
				Code    string  `md:"股票代码"`
				Name    string  `md:"股票名称"`
				Price   float64 `md:"当前价"`
				Chg     float64 `md:"股价变化"`
				Percent float64 `md:"涨跌幅(%)"`
				Value   float64 `md:"热度"`
			}
			var rows []hotStockRow
			for i, item := range *hotItems {
				rows = append(rows, hotStockRow{
					Rank:    i + 1,
					Code:    item.Code,
					Name:    item.Name,
					Price:   item.Current,
					Chg:     item.Chg,
					Percent: item.Percent,
					Value:   item.Value,
				})
			}
			marketName := map[string]string{
				"10": "全球",
				"12": "沪深",
				"13": "港股",
				"11": "美股",
			}[marketType]
			return util.MarkdownTableWithTitle(marketName+"热门股票排行榜", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetHotEventList",
		"获取雪球热门话题/事件",
		map[string]*schema.ParameterInfo{
			"size": {
				Type:     "integer",
				Desc:     "返回条数，默认20",
				Required: false,
			},
		},
		func(args string) (string, error) {
			size := int(gjson.Get(args, "size").Int())
			if size <= 0 {
				size = 20
			}
			hotEvents := newsapi.NewMarketNewsApi().HotEvent(size)
			if hotEvents == nil || len(*hotEvents) == 0 {
				return "暂无热门话题数据", nil
			}
			type hotEventRow struct {
				Rank    int    `md:"排名"`
				Tag     string `md:"话题标签"`
				Content string `md:"话题内容"`
				Hot     int    `md:"热度"`
			}
			var rows []hotEventRow
			for i, event := range *hotEvents {
				rows = append(rows, hotEventRow{
					Rank:    i + 1,
					Tag:     event.Tag,
					Content: event.Content,
					Hot:     event.Hot,
				})
			}
			return util.MarkdownTableWithTitle("雪球热门话题", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetLongTigerList",
		"获取龙虎榜数据（营业部排行榜）。龙虎榜在交易日收盘后约17点发布，查询当日须在17点后，17点前或非交易日请传最近一个已发布的交易日期",
		map[string]*schema.ParameterInfo{
			"date": {
				Type:     "string",
				Desc:     "交易日期，格式：2026-03-28。龙虎榜收盘后约17点发布，17点前查当日会无数据，应传上一交易日",
				Required: true,
			},
		},
		func(args string) (string, error) {
			date := gjson.Get(args, "date").String()
			if date == "" {
				date = emapi.LatestLhbTradeDate()
			}
			longTigerData := newsapi.NewMarketNewsApi().LongTiger(date)
			if longTigerData == nil || len(*longTigerData) == 0 {
				// 带上数据日期，避免 AI 误以为是其他日期无数据
				return fmt.Sprintf("%s 龙虎榜数据：当日暂无数据（龙虎榜于交易日收盘后约17点发布，非交易日或17点前查询会无数据）", date), nil
			}
			type longTigerRow struct {
				TradeDate    string  `md:"交易日期"`
				Rank         int     `md:"排名"`
				Code         string  `md:"股票代码"`
				Name         string  `md:"股票名称"`
				ClosePrice   float64 `md:"收盘价"`
				ChangeRate   float64 `md:"涨跌幅(%)"`
				BizNetAmt    float64 `md:"营业部净买入(万)"`
				TurnoverRate float64 `md:"换手率(%)"`
			}
			var rows []longTigerRow
			for i, item := range *longTigerData {
				if i >= 50 {
					break
				}
				closePrice, _ := convertor.ToFloat(item.CLOSEPRICE)
				changeRate, _ := convertor.ToFloat(item.CHANGERATE)
				bizNetAmt, _ := convertor.ToFloat(item.BILLBOARDNETAMT)
				turnoverRate, _ := convertor.ToFloat(item.TURNOVERRATE)
				// TRADE_DATE 形如 "2026-09-08 00:00:00"，取日期部分；缺失时回退查询日期
				tradeDate := strings.TrimSpace(strings.Split(item.TRADEDATE, " ")[0])
				if tradeDate == "" {
					tradeDate = date
				}
				rows = append(rows, longTigerRow{
					TradeDate:    tradeDate,
					Rank:         i + 1,
					Code:         item.SECURITYCODE,
					Name:         item.SECURITYNAMEABBR,
					ClosePrice:   closePrice,
					ChangeRate:   changeRate,
					BizNetAmt:    bizNetAmt / 10000,
					TurnoverRate: turnoverRate,
				})
			}
			return util.MarkdownTableWithTitle(date+" 龙虎榜数据", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetPolicyNewsList",
		"获取政府部门最新政策新闻列表（数据来自各部委官网，如发改委/央行/证监会/财政部等82个部门，按日期倒序去重）。支持按部门名称或关键词过滤（如 能源/数据/证监会），也可按关键词检索已入库的历史政策标题。分析政策利好利空、行业影响、政策动向时使用",
		map[string]*schema.ParameterInfo{
			"department": {
				Type:     "string",
				Desc:     "部门名称或关键词：支持部门全名（如 国家能源局）及名称关键词（如 能源 命中 国家能源局，数据 命中 国家数据局），为空则聚合全部部门",
				Required: false,
			},
			"keyword": {
				Type:     "string",
				Desc:     "标题关键词，如 新能源/人工智能/房地产，非空时检索已入库历史政策",
				Required: false,
			},
			"limit": {
				Type:     "number",
				Desc:     "返回条数，默认20，最大100",
				Required: false,
			},
		},
		func(args string) (string, error) {
			department := gjson.Get(args, "department").String()
			keyword := gjson.Get(args, "keyword").String()
			limit := gjson.Get(args, "limit").Int()
			return newsapi.NewPolicyNewsApi().GetPolicyNewsToMarkdown(department, keyword, int(limit)), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetPolicyNewsDetail",
		"获取某条政策新闻的详情全文内容（抓取政策原文页面并提取正文，含标题与原文链接）。输入政策新闻列表（GetPolicyNewsList）或政策文件库检索（SearchGovPolicyLibrary）中返回的链接，用于深入分析具体政策条款、实施时间、适用范围等",
		map[string]*schema.ParameterInfo{
			"url": {
				Type:     "string",
				Desc:     "政策详情页链接，即 GetPolicyNewsList/SearchGovPolicyLibrary 返回的链接字段（*.gov.cn 域名）",
				Required: true,
			},
		},
		func(args string) (string, error) {
			rawurl := gjson.Get(args, "url").String()
			if rawurl == "" {
				return "参数 url 不能为空", nil
			}
			return newsapi.NewPolicyNewsApi().GetPolicyNewsDetail(rawurl), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchGovPolicyLibrary",
		"检索国务院政策文件库（官方权威库，含国务院/部门文件、公报数万份，可查文号/发文机关/发布日期），支持按发文机关过滤。查国家层面正式政策文件、红头文件原文时优先使用；部委新闻动态用 GetPolicyNewsList",
		map[string]*schema.ParameterInfo{
			"keyword": {
				Type:     "string",
				Desc:     "检索关键词，如 人工智能/新能源/住房公积金/新质生产力，为空则按发布时间返回最新文件",
				Required: false,
			},
			"department": {
				Type:     "string",
				Desc:     "发文机关：支持部门全名（如 商务部）及名称关键词（如 能源 命中 国家能源局，数据 命中 国家数据局）；含国务院时检索国务院本级文件（如 国务院办公厅）。为空则不过滤",
				Required: false,
			},
			"searchField": {
				Type:     "string",
				Desc:     "检索字段：title=按标题（默认），content=按正文全文",
				Required: false,
			},
			"category": {
				Type:     "string",
				Desc:     "文件类别：gongwen=国务院文件，bumenfile=部门文件，otherfile=其他文件（政策解读等），gongbao=国务院公报；为空合并全部类别",
				Required: false,
			},
			"sortBy": {
				Type:     "string",
				Desc:     "排序方式：score=按相关度（默认），pubtime=按发布时间倒序",
				Required: false,
			},
			"page": {
				Type:     "number",
				Desc:     "页码，默认 1，用于翻页获取更多结果",
				Required: false,
			},
			"limit": {
				Type:     "number",
				Desc:     "每页条数，默认 20，最大 50",
				Required: false,
			},
		},
		func(args string) (string, error) {
			keyword := gjson.Get(args, "keyword").String()
			searchField := gjson.Get(args, "searchField").String()
			department := gjson.Get(args, "department").String()
			category := gjson.Get(args, "category").String()
			sortBy := gjson.Get(args, "sortBy").String()
			page := gjson.Get(args, "page").Int()
			limit := gjson.Get(args, "limit").Int()
			if page < 1 {
				page = 1
			}
			if limit <= 0 {
				limit = 20
			}
			return newsapi.NewGovPolicyLibApi().SearchGovPolicyLibraryToMarkdown(keyword, searchField, department, category, sortBy, int(page), int(limit)), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetInvestCalendar",
		"获取投资日历，包括财报发布、股东大会、IPO等重要日期事件",
		map[string]*schema.ParameterInfo{
			"yearMonth": {
				Type:     "string",
				Desc:     "年月，格式：2026-03",
				Required: false,
			},
		},
		func(args string) (string, error) {
			yearMonth := gjson.Get(args, "yearMonth").String()
			if yearMonth == "" {
				yearMonth = time.Now().Format("2006-01")
			}
			calendarData := newsapi.NewMarketNewsApi().InvestCalendar(yearMonth)
			if len(calendarData) == 0 {
				return "当日暂无投资日历数据", nil
			}
			type calendarRow struct {
				Date      string `md:"日期"`
				Type      string `md:"事件类型"`
				StockCode string `md:"股票代码"`
				StockName string `md:"股票名称"`
				Title     string `md:"事件标题"`
			}
			var rows []calendarRow
			for _, item := range calendarData {
				if m, ok := item.(map[string]any); ok {
					date := convertor.ToString(m["date"])
					eventType := convertor.ToString(m["type"])
					title := convertor.ToString(m["title"])
					stockCode := ""
					stockName := ""
					if stock, ok := m["stock"].(map[string]any); ok {
						stockCode = convertor.ToString(stock["code"])
						stockName = convertor.ToString(stock["name"])
					}
					rows = append(rows, calendarRow{
						Date:      date,
						Type:      eventType,
						StockCode: stockCode,
						StockName: stockName,
						Title:     title,
					})
				}
			}
			return util.MarkdownTableWithTitle(yearMonth+" 投资日历", rows), nil
		},
	))

	// 财联社财经日历（财经日历查询的优先数据源）
	tools = append(tools, NewDataToolWrapper(
		"GetClsCalendar",
		"获取财联社财经日历，包含全球重要经济数据公布（公布值/预测值/前值/重要性星级）及财经事件，按日列示。财经日历查询优先使用此工具。数据来源：财联社(cls.cn)。",
		map[string]*schema.ParameterInfo{
			"date": {
				Type:     "string",
				Desc:     "指定日期，格式 YYYY-MM-DD，仅返回该日事件；留空返回今天及未来的财经日历",
				Required: false,
			},
		},
		func(args string) (string, error) {
			date := gjson.Get(args, "date").String()
			todayStr := time.Now().Format("2006-01-02")

			res := newsapi.NewMarketNewsApi().ClsCalendar()
			if len(res) == 0 {
				return "无符合条件的数据", nil
			}

			var b strings.Builder
			b.WriteString("\n## 财联社财经日历\n")
			count := 0
			for _, a := range res {
				bytes, err := json.Marshal(a)
				if err != nil {
					continue
				}
				day := gjson.Get(string(bytes), "calendar_day").String()
				if day == "" {
					continue
				}
				// 指定日期时仅保留该日；未指定时仅保留今天及未来（前瞻性财经日历）
				if date != "" {
					if day != date {
						continue
					}
				} else if day < todayStr {
					continue
				}

				week := gjson.Get(string(bytes), "week").String()
				b.WriteString(fmt.Sprintf("\n### %s %s\n", day, week))
				items := gjson.Get(string(bytes), "items")
				items.ForEach(func(_, value gjson.Result) bool {
					title := gjson.Get(value.String(), "title").String()
					if title == "" {
						return true
					}
					var tags []string
					eco := gjson.Get(value.String(), "economic")
					evt := gjson.Get(value.String(), "event")
					if evt.Exists() {
						tags = append(tags, "事件")
					}
					if eco.Exists() {
						tags = append(tags, "数据")
					}
					tagStr := ""
					if len(tags) > 0 {
						tagStr = "【" + strings.Join(tags, "/") + "】"
					}
					// 重要性星级
					star := 0
					if eco.Exists() && eco.Get("star").Exists() {
						star = int(eco.Get("star").Int())
					} else if evt.Exists() && evt.Get("star").Exists() {
						star = int(evt.Get("star").Int())
					}
					starStr := ""
					if star > 0 {
						starStr = " " + strings.Repeat("★", star)
					}
					line := fmt.Sprintf("- %s%s%s", tagStr, title, starStr)
					// 经济数据附加公布/预测/前值
					if eco.Exists() {
						actual := eco.Get("actual").String()
						consensus := eco.Get("consensus").String()
						front := eco.Get("front").String()
						var parts []string
						if actual != "" {
							parts = append(parts, "公布:"+actual)
						}
						if consensus != "" {
							parts = append(parts, "预测:"+consensus)
						}
						if front != "" {
							parts = append(parts, "前值:"+front)
						}
						if len(parts) > 0 {
							line += " | " + strings.Join(parts, " ")
						}
					}
					b.WriteString(line + "\n")
					count++
					return true
				})
			}
			if count == 0 {
				if date != "" {
					return fmt.Sprintf("%s 暂无财经日历数据", date), nil
				}
				return "近期暂无财经日历数据", nil
			}
			return b.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockNotice",
		"获取个股公告信息",
		map[string]*schema.ParameterInfo{
			"stockCodes": {
				Type:     "string",
				Desc:     "股票代码列表，逗号分隔，如：600519,000001",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCodes := gjson.Get(args, "stockCodes").String()
			if stockCodes == "" {
				return "请输入股票代码", nil
			}
			noticeData := newsapi.NewMarketNewsApi().StockNotice(stockCodes)
			if len(noticeData) == 0 {
				return "暂无公告数据", nil
			}
			type noticeRow struct {
				NoticeTime string `md:"公告时间"`
				Title      string `md:"公告标题"`
				Code       string `md:"股票代码"`
			}
			var rows []noticeRow
			for _, item := range noticeData {
				if m, ok := item.(map[string]any); ok {
					noticeTime := convertor.ToString(m["notice_time"])
					title := convertor.ToString(m["title"])
					code := convertor.ToString(m["secu_code"])
					rows = append(rows, noticeRow{
						NoticeTime: noticeTime,
						Title:      title,
						Code:       code,
					})
				}
			}
			return util.MarkdownTableWithTitle("个股公告", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchReport",
		"研报搜索。搜索主流投研机构发布的研究报告，获取专业分析逻辑、投资评级、目标价等重要投研决策信息。当用户询问研究报告、研报、投资评级、目标价、行业分析报告、公司深度分析等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "搜索关键词，如：人工智能行业研究报告、特斯拉投资评级、芯片行业深度分析等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入搜索关键词", nil
			}
			result := iwencaiapi.NewIwencaiAPI().SearchReportToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"QueryInsResearch",
		"机构研究与评级查询。查询研报评级、业绩预测、ESG评级、信用评级、主体评级、基金评级、券商金股等机构观点数据。支持自然语言问句输入。当用户询问研报评级、业绩预测、ESG评级、信用评级、主体评级、基金评级、券商金股等机构研究数据时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言查询语句，如：同花顺研报评级、业绩预测、券商金股、ESG评级等",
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
		"SearchNews",
		"财经新闻搜索。搜索财经领域新闻资讯，覆盖官媒、主流财经媒体、垂直行业网站等，帮助了解最新财经事件、政策动态、行业革新、企业业务进展。当用户询问财经新闻、最新动态、政策变化、行业趋势等新闻资讯问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "搜索关键词，如：人工智能最新动态、央行货币政策、芯片行业新闻等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入搜索关键词", nil
			}
			result := iwencaiapi.NewIwencaiAPI().SearchNewsToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchInvestor",
		"投资者关系活动搜索。搜索上市公司投资者关系活动记录，包括业绩说明会、路演活动、投资者调研、分析师会议等投关活动信息，获取公司管理层对业务发展、战略规划、行业前景等关键问题的回应。当用户询问投资者关系活动、业绩说明会、路演、投资者调研、分析师会议、投关活动等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "搜索关键词，如：贵州茅台投资者关系活动、宁德时代业绩说明会、芯片行业投资者调研等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入搜索关键词", nil
			}
			result := iwencaiapi.NewIwencaiAPI().SearchInvestorToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchAnnouncement",
		"公告搜索。搜索A股、港股、基金、ETF等金融标的公告，公告类型包括定期财务报告、分红派息、回购增持、资产重组等。当用户询问公司公告、分红公告、回购公告、重组公告、定期报告等公告信息时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "搜索关键词，如：贵州茅台分红公告、宁德时代回购公告、资产重组公告等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入搜索关键词", nil
			}
			result := iwencaiapi.NewIwencaiAPI().SearchAnnouncementToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"FinanceSearch",
		"金融资讯搜索。基于东方财富数据库，支持自然语言搜索全网最新公告、研报、财经新闻、交易所动态及官方政策等，覆盖全球市场标的。适用于热点捕捉、舆情监控、研报速览、公告精读及投资决策等场景。当用户需要搜索最新金融资讯、新闻、公告、研报等文本类信息时使用此工具。数据来源于东方财富妙想。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言搜索查询，如：格力电器最新研报与公告、商业航天板块近期新闻、美联储加息对A股影响等",
				Required: true,
			},
		},
		func(args string) (string, error) {
			query := gjson.Get(args, "query").String()
			if query == "" {
				return "请输入搜索内容", nil
			}
			result := emapi.NewEmAPI().FinanceSearchToMarkdown(query)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetUplimitLadder",
		"获取连板梯队数据，包括连板统计（各层级数量）和连板梯队详情（最高连板到首板各层级的股票列表，含代码、名称、封单比、成交额、市值、概念板块等）。适用于分析连板高度、市场情绪、龙头股识别等场景。当用户提到连板、梯队、连板高度、最高板等关键词时使用此工具。",
		map[string]*schema.ParameterInfo{
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
				Required: false,
			},
		},
		func(args string) (string, error) {
			date := gjson.Get(args, "date").String()
			dataMap, actualDate, err := fetchUplimitData(date)
			if err != nil {
				return err.Error(), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s 连板梯队\n\n", actualDate))
			if today, _ := dataMap["today"].(bool); today {
				sb.WriteString("> 数据为实时数据\n\n")
			}
			stocksStr, _ := dataMap["stocks"].(string)
			stockList := strings.Split(stocksStr, ",")
			ztCount := 0
			for _, s := range stockList {
				if strings.TrimSpace(s) != "" {
					ztCount++
				}
			}
			maxCount, _ := dataMap["max_count"].(float64)
			sb.WriteString(fmt.Sprintf("**涨停总数**: %d只 | **最高连板**: %d\n\n", ztCount, int(maxCount)))
			banInfo, _ := dataMap["ban_info"].(map[string]any)
			if len(banInfo) > 0 {
				sb.WriteString("## 连板统计\n\n")
				sb.WriteString("| 连板层级 | 数量 |\n|:---:|:---:|\n")
				for i := int(maxCount); i >= 1; i-- {
					if info, ok := banInfo[fmt.Sprintf("%d", i)].(map[string]any); ok {
						cnt, _ := info["count"].(float64)
						sb.WriteString(fmt.Sprintf("| %d连板 | %d |\n", i, int(cnt)))
					}
				}
				sb.WriteString("\n")
			}
			plateStocks, _ := dataMap["plate_stocks"].(map[string]any)
			stockInfo, _ := dataMap["stock_info"].(map[string]any)
			if len(banInfo) > 0 && len(plateStocks) > 0 {
				sb.WriteString("## 连板梯队详情\n\n")
				for i := int(maxCount); i >= 1; i-- {
					if info, ok := banInfo[fmt.Sprintf("%d", i)].(map[string]any); ok {
						cnt, _ := info["count"].(float64)
						if int(cnt) == 0 {
							continue
						}
						sb.WriteString(fmt.Sprintf("### %d连板（%d只）\n\n", i, int(cnt)))
						sb.WriteString("| 代码 | 名称 | 类型 | 描述 | 时间 | 封单比 | 收盘封单 | 成交额 | 市值 | 概念板块 |\n|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|\n")
						seen := make(map[string]bool)
						for _, pStocks := range plateStocks {
							for _, s := range pStocks.([]any) {
								sm, _ := s.(map[string]any)
								keepTimes, _ := sm["up_limit_keep_times"].(float64)
								if int(keepTimes) != i {
									continue
								}
								sCode, _ := sm["stock_code"].(string)
								if seen[sCode] {
									continue
								}
								seen[sCode] = true
								sName, _ := sm["stock_name"].(string)
								upType, _ := sm["up_limit_type"].(string)
								upDesc, _ := sm["up_limit_desc"].(string)
								upTime, _ := sm["up_limit_time"].(string)
								fdMax := floatOrDefault(sm["fd_max"])
								fdClose := floatOrDefault(sm["fd_close"])
								amount := floatOrDefault(sm["amount"])
								marketC := floatOrDefault(sm["market_c"])
								platesStr := getPlatesStr(stockInfo, sCode)
								sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s | %s | %.2f%% | %.2f%% | %.2f亿 | %.2f亿 | %s |\n",
									sCode, sName, upType, upDesc, upTime, fdMax, fdClose, amount, marketC, platesStr))
							}
						}
						sb.WriteString("\n")
					}
				}
			}
			return sb.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetWallstreetcnLives",
		"获取华尔街见闻实时快讯。支持全球7x24、A股、美股、港股、外汇、商品、黄金、原油、债券、加密货币等频道。数据来源：华尔街见闻(wallstreetcn.com)。",
		map[string]*schema.ParameterInfo{
			"channel": {
				Type:     "string",
				Desc:     "频道：global-channel=全球7x24, a-stock-channel=A股, us-stock-channel=美股, hk-stock-channel=港股, forex-channel=外汇, commodity-channel=商品, goldc-channel=黄金, oil-channel=原油, bond-channel=债券, crypto-channel=加密货币",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "条数，默认20，最大50",
				Required: false,
			},
		},
		func(args string) (string, error) {
			channel := gjson.Get(args, "channel").String()
			limit := int(gjson.Get(args, "limit").Int())
			if channel == "" {
				channel = "global-channel"
			}
			if limit <= 0 {
				limit = 20
			}
			return newsapi.NewWallstreetcnApi().GetLivesReadable(channel, limit), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetWallstreetcnCalendar",
		"获取华尔街见闻财经日历。包含全球重要经济数据公布时间、预期值、前值等。数据来源：华尔街见闻(wallstreetcn.com)。",
		map[string]*schema.ParameterInfo{
			"days": {
				Type:     "integer",
				Desc:     "查看未来几天内的财经日历，默认3天",
				Required: false,
			},
		},
		func(args string) (string, error) {
			days := int(gjson.Get(args, "days").Int())
			if days <= 0 {
				days = 3
			}
			return newsapi.NewWallstreetcnApi().GetCalendarReadable(days), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetUplimitHotPlates",
		"获取涨停热门板块排名和接力主线数据，包括板块热度得分、涨停数、炸板数、接力主线板块等。适用于分析板块轮动、市场热点方向、主线题材等场景。当用户提到热门板块、板块热度、板块轮动、主线题材、接力板块等关键词时使用此工具。",
		map[string]*schema.ParameterInfo{
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
				Required: false,
			},
		},
		func(args string) (string, error) {
			date := gjson.Get(args, "date").String()
			dataMap, actualDate, err := fetchUplimitData(date)
			if err != nil {
				return err.Error(), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s 热门板块\n\n", actualDate))
			if today, _ := dataMap["today"].(bool); today {
				sb.WriteString("> 数据为实时数据\n\n")
			}
			plateStocks, _ := dataMap["plate_stocks"].(map[string]any)
			plateStocksZb, _ := dataMap["plate_stocks_zb"].(map[string]any)
			plateArr, _ := dataMap["plate"].([]any)
			if len(plateArr) > 0 {
				sb.WriteString("## 热门板块TOP20\n\n")
				sb.WriteString("| 排名 | 板块 | 热度得分 | 涨停数 | 炸板数 |\n|:---:|:---:|:---:|:---:|:---:|\n")
				for idx, p := range plateArr {
					if arr, ok := p.([]any); ok && len(arr) >= 3 {
						name, _ := arr[0].(string)
						pCode, _ := arr[1].(string)
						score, _ := arr[2].(float64)
						ztN := 0
						if ps, ok := plateStocks[pCode].([]any); ok {
							ztN = len(ps)
						}
						zbN := 0
						if ps, ok := plateStocksZb[pCode].([]any); ok {
							zbN = len(ps)
						}
						sb.WriteString(fmt.Sprintf("| %d | %s | %d | %d | %d |\n", idx+1, name, int(score), ztN, zbN))
					}
				}
				sb.WriteString("\n")
			}
			plateInfo, _ := dataMap["plate_info"].(map[string]any)
			relay, _ := dataMap["relay"].(map[string]any)
			if area, ok := relay["area"].([]any); ok && len(area) > 0 {
				sb.WriteString("## 接力主线\n\n")
				sb.WriteString("| 板块 | 热度 | 涨停数 |\n|:---:|:---:|:---:|\n")
				for _, a := range area {
					am, _ := a.(map[string]any)
					pCode, _ := am["p_code"].(string)
					pScore, _ := am["p_score"].(float64)
					count, _ := am["count"].(float64)
					pName := pCode
					if pi, ok := plateInfo[pCode].(map[string]any); ok {
						pName, _ = pi["name"].(string)
					}
					sb.WriteString(fmt.Sprintf("| %s | %d | %d |\n", pName, int(pScore), int(count)))
				}
				sb.WriteString("\n")
			}
			return sb.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetUplimitHotStocks",
		"获取涨停个股热度排行数据，包括股票代码、名称、热度得分、概念板块等。适用于分析个股受关注程度、市场人气股、热门标的等场景。当用户提到个股热度、热门个股、人气股、关注度等关键词时使用此工具。",
		map[string]*schema.ParameterInfo{
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
				Required: false,
			},
			"limit": {
				Type:     "number",
				Desc:     "返回数量，默认30",
				Required: false,
			},
		},
		func(args string) (string, error) {
			date := gjson.Get(args, "date").String()
			limit := int(gjson.Get(args, "limit").Int())
			if limit <= 0 {
				limit = 30
			}
			dataMap, actualDate, err := fetchUplimitData(date)
			if err != nil {
				return err.Error(), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s 个股热度排行\n\n", actualDate))
			if today, _ := dataMap["today"].(bool); today {
				sb.WriteString("> 数据为实时数据\n\n")
			}
			stocksHot, _ := dataMap["stocks_hot"].(map[string]any)
			hotN, _ := dataMap["stocks_hot_n"].(float64)
			if len(stocksHot) == 0 {
				sb.WriteString("暂无个股热度数据\n")
				return sb.String(), nil
			}
			sb.WriteString(fmt.Sprintf("热度≥%d为超级热门\n\n", int(hotN)))
			type hotItem struct {
				code  string
				score float64
			}
			var hotList []hotItem
			for code, score := range stocksHot {
				s, _ := score.(float64)
				hotList = append(hotList, hotItem{code, s})
			}
			sort.Slice(hotList, func(i, j int) bool {
				return hotList[i].score > hotList[j].score
			})
			plateStocks, _ := dataMap["plate_stocks"].(map[string]any)
			stockInfo, _ := dataMap["stock_info"].(map[string]any)
			sb.WriteString("| 排名 | 代码 | 名称 | 热度 | 概念板块 |\n|:---:|:---:|:---:|:---:|:---:|\n")
			for idx, item := range hotList {
				if idx >= limit {
					break
				}
				platesStr := getPlatesStr(stockInfo, item.code)
				sName := getStockNameFromPlateStocks(plateStocks, item.code)
				sb.WriteString(fmt.Sprintf("| %d | %s | %s | %d | %s |\n", idx+1, item.code, sName, int(item.score), platesStr))
			}
			sb.WriteString("\n")
			return sb.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetUplimitExplodedStocks",
		"获取炸板股数据，即曾经涨停但未能封住的股票列表，包括代码、名称、炸板时间、概念板块等。适用于分析封板失败、市场分歧、抛压较重等场景。当用户提到炸板、封板失败、开板、破板等关键词时使用此工具。",
		map[string]*schema.ParameterInfo{
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
				Required: false,
			},
		},
		func(args string) (string, error) {
			date := gjson.Get(args, "date").String()
			dataMap, actualDate, err := fetchUplimitData(date)
			if err != nil {
				return err.Error(), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s 炸板股\n\n", actualDate))
			if today, _ := dataMap["today"].(bool); today {
				sb.WriteString("> 数据为实时数据\n\n")
			}
			plateStocksZb, _ := dataMap["plate_stocks_zb"].(map[string]any)
			stockInfo, _ := dataMap["stock_info"].(map[string]any)
			var zbTotal []map[string]any
			for _, stocks := range plateStocksZb {
				if arr, ok := stocks.([]any); ok {
					for _, s := range arr {
						if sm, ok := s.(map[string]any); ok {
							zbTotal = append(zbTotal, sm)
						}
					}
				}
			}
			if len(zbTotal) == 0 {
				sb.WriteString("今日无炸板股\n")
				return sb.String(), nil
			}
			sb.WriteString(fmt.Sprintf("共%d只炸板股\n\n", len(zbTotal)))
			sb.WriteString("| 代码 | 名称 | 时间 | 概念板块 |\n|:---:|:---:|:---:|:---:|\n")
			zbSeen := make(map[string]bool)
			for _, sm := range zbTotal {
				sCode, _ := sm["stock_code"].(string)
				if zbSeen[sCode] {
					continue
				}
				zbSeen[sCode] = true
				sName, _ := sm["stock_name"].(string)
				upTime, _ := sm["up_limit_time"].(string)
				platesStr := getPlatesStr(stockInfo, sCode)
				sb.WriteString(fmt.Sprintf("| %s | %s | %s | %s |\n", sCode, sName, upTime, platesStr))
			}
			sb.WriteString("\n")
			return sb.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetUplimitPlateStocks",
		"获取指定板块的涨停股详情，包括板块内所有涨停股票的代码、名称、连板数、封单比、成交额、市值、概念板块等。适用于深入分析某个板块的涨停个股情况。当用户想查看某个板块的涨停股明细时使用此工具，必须提供板块名称参数。",
		map[string]*schema.ParameterInfo{
			"plate_name": {
				Type:     "string",
				Desc:     "板块名称，如：人工智能、机器人、芯片等",
				Required: true,
			},
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式：2026-04-17；留空自动回退到最近有数据的交易日（非交易日无数据）",
				Required: false,
			},
		},
		func(args string) (string, error) {
			plateName := gjson.Get(args, "plate_name").String()
			if plateName == "" {
				return "请提供板块名称参数 plate_name", nil
			}
			date := gjson.Get(args, "date").String()
			dataMap, actualDate, err := fetchUplimitData(date)
			if err != nil {
				return err.Error(), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("# %s 板块【%s】涨停股详情\n\n", actualDate, plateName))
			if today, _ := dataMap["today"].(bool); today {
				sb.WriteString("> 数据为实时数据\n\n")
			}
			plateInfo, _ := dataMap["plate_info"].(map[string]any)
			plateStocks, _ := dataMap["plate_stocks"].(map[string]any)
			stockInfo, _ := dataMap["stock_info"].(map[string]any)
			var targetCode string
			for pCode, pi := range plateInfo {
				if piMap, ok := pi.(map[string]any); ok {
					name, _ := piMap["name"].(string)
					if name == plateName {
						targetCode = pCode
						break
					}
				}
			}
			if targetCode == "" {
				plateArr, _ := dataMap["plate"].([]any)
				for _, p := range plateArr {
					if arr, ok := p.([]any); ok && len(arr) >= 3 {
						name, _ := arr[0].(string)
						pCode, _ := arr[1].(string)
						if name == plateName {
							targetCode = pCode
							break
						}
					}
				}
			}
			if targetCode == "" {
				sb.WriteString(fmt.Sprintf("未找到板块【%s】，请检查板块名称是否正确\n", plateName))
				return sb.String(), nil
			}
			stocks, ok := plateStocks[targetCode].([]any)
			if !ok || len(stocks) == 0 {
				sb.WriteString(fmt.Sprintf("板块【%s】暂无涨停股\n", plateName))
				return sb.String(), nil
			}
			sb.WriteString(fmt.Sprintf("共%d只涨停股\n\n", len(stocks)))
			sb.WriteString("| 代码 | 名称 | 连板 | 类型 | 描述 | 时间 | 封单比 | 收盘封单 | 成交额 | 市值 | 概念板块 |\n|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|:---:|\n")
			for _, s := range stocks {
				sm, _ := s.(map[string]any)
				sCode, _ := sm["stock_code"].(string)
				sName, _ := sm["stock_name"].(string)
				keepTimes, _ := sm["up_limit_keep_times"].(float64)
				upType, _ := sm["up_limit_type"].(string)
				upDesc, _ := sm["up_limit_desc"].(string)
				upTime, _ := sm["up_limit_time"].(string)
				fdMax := floatOrDefault(sm["fd_max"])
				fdClose := floatOrDefault(sm["fd_close"])
				amount := floatOrDefault(sm["amount"])
				marketC := floatOrDefault(sm["market_c"])
				platesStr := getPlatesStr(stockInfo, sCode)
				sb.WriteString(fmt.Sprintf("| %s | %s | %d | %s | %s | %s | %.2f%% | %.2f%% | %.2f亿 | %.2f亿 | %s |\n",
					sCode, sName, int(keepTimes), upType, upDesc, upTime, fdMax, fdClose, amount, marketC, platesStr))
			}
			sb.WriteString("\n")
			return sb.String(), nil
		},
	))

	// ---------- 通达信 ICFQS：龙虎榜 / 游资 ----------

	// GetStockLHBDetail - 个股龙虎榜席位明细（含游资/营业部买卖金额）
	tools = append(tools, NewDataToolWrapper(
		"GetStockLHBDetail",
		"通过通达信ICFQS接口获取个股龙虎榜席位明细：上榜类型、买卖方向与排名、买入/卖出金额、营业部名称、游资名称。当用户询问某只股票的龙虎榜、游资席位、机构或营业部买卖金额时使用。支持一次查询多只，将逐只返回。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "股票代码，如：600519.SH。多只时可用英文逗号分隔。", Required: true},
			"startDate": {Type: "string", Desc: "可选，开始日期，格式 YYYY-MM-DD；不传则由接口按默认区间返回。"},
			"endDate":   {Type: "string", Desc: "可选，结束日期，格式 YYYY-MM-DD。"},
			"limit":     {Type: "integer", Desc: "可选，每只股票最多返回条数，默认 40，最大 500。"},
		},
		func(args string) (string, error) {
			codes := parseStockCodesFromArgs(args, "stockCode")
			if len(codes) == 0 {
				return "请提供股票代码参数 stockCode", nil
			}
			startDate := gjson.Get(args, "startDate").String()
			endDate := gjson.Get(args, "endDate").String()
			limit := agentIntArg(args, "limit", 40, 500)
			api := tdxapi.NewIcfqsApi()
			sections := make([]string, 0, len(codes))
			for _, code := range codes {
				columns, rows, err := api.GetStockLHBDetail(code, startDate, endDate)
				if err != nil {
					sections = append(sections, fmt.Sprintf("\n## %s 龙虎榜\n获取失败：%v\n", code, err))
					continue
				}
				sections = append(sections, tdxapi.IcfqsMarkdown(code+" 龙虎榜席位明细（ICFQS）", columns, rows, tdxapi.IcfqsLHBLabels, limit))
			}
			return strings.Join(sections, "\r\n\r\n"), nil
		},
	))

	// GetYYBLHBDetail - 营业部龙虎榜明细（按营业部名称反查其上榜个股）
	tools = append(tools, NewDataToolWrapper(
		"GetYYBLHBDetail",
		"通过通达信ICFQS接口按营业部名称查询该营业部的龙虎榜上榜记录，返回股票名称/代码、上榜类型、买卖方向与金额、游资名称。当用户询问某营业部/席位近期买卖了哪些股票时使用。",
		map[string]*schema.ParameterInfo{
			"yybName":   {Type: "string", Desc: "营业部全称（接口为精确匹配，不支持模糊搜索，简称会返回空），建议直接使用 GetStockLHBDetail 返回结果中的营业部名称原值。", Required: true},
			"startDate": {Type: "string", Desc: "可选，开始日期，格式 YYYY-MM-DD。"},
			"endDate":   {Type: "string", Desc: "可选，结束日期，格式 YYYY-MM-DD。"},
			"limit":     {Type: "integer", Desc: "可选，最多返回条数，默认 40，最大 500。"},
		},
		func(args string) (string, error) {
			yybName := strings.TrimSpace(gjson.Get(args, "yybName").String())
			if yybName == "" {
				return "请提供营业部名称参数 yybName", nil
			}
			limit := agentIntArg(args, "limit", 40, 500)
			columns, rows, err := tdxapi.NewIcfqsApi().GetYYBLHBDetail(yybName, gjson.Get(args, "startDate").String(), gjson.Get(args, "endDate").String())
			if err != nil {
				return fmt.Sprintf("营业部龙虎榜获取失败：%v", err), nil
			}
			return tdxapi.IcfqsMarkdown(yybName+" 营业部龙虎榜（ICFQS）", columns, rows, tdxapi.IcfqsLHBLabels, limit), nil
		},
	))

	// GetActiveCapitalDetail - 游资/席位买卖明细
	tools = append(tools, NewDataToolWrapper(
		"GetActiveCapitalDetail",
		"通过通达信ICFQS接口按游资/席位代码查询其交易明细，返回涉及的股票、买卖方向与金额、上榜日期。当用户询问某个知名游资（如某席位代码）近期买了什么股票时使用。",
		map[string]*schema.ParameterInfo{
			"code":      {Type: "string", Desc: "游资/席位代码或名称，来自龙虎榜数据中的游资标识。", Required: true},
			"startDate": {Type: "string", Desc: "可选，开始日期，格式 YYYY-MM-DD。"},
			"endDate":   {Type: "string", Desc: "可选，结束日期，格式 YYYY-MM-DD。"},
			"limit":     {Type: "integer", Desc: "可选，最多返回条数，默认 40，最大 500。"},
		},
		func(args string) (string, error) {
			code := strings.TrimSpace(gjson.Get(args, "code").String())
			if code == "" {
				return "请提供游资/席位代码参数 code", nil
			}
			limit := agentIntArg(args, "limit", 40, 500)
			columns, rows, err := tdxapi.NewIcfqsApi().GetActiveCapitalDetail(code, gjson.Get(args, "startDate").String(), gjson.Get(args, "endDate").String())
			if err != nil {
				return fmt.Sprintf("游资席位明细获取失败：%v", err), nil
			}
			return tdxapi.IcfqsMarkdown(code+" 游资席位明细（ICFQS）", columns, rows, tdxapi.IcfqsLHBLabels, limit), nil
		},
	))

	// GetICFQSDailyReview - ICFQS 每日复盘，复用数据层 ICFQSDailyReviewSection
	tools = append(tools, NewDataToolWrapper(
		"GetICFQSDailyReview",
		"通过通达信ICFQS接口获取每日复盘数据表格（含涨停/跌停/连板、板块轮动、市场情绪等复盘内容，具体列以接口返回为准）。date 不传时自动取最新可用复盘日期。用于盘后复盘与次日预案制定。",
		map[string]*schema.ParameterInfo{
			"date":       {Type: "string", Desc: "可选，复盘日期，格式 YYYYMMDD 或 YYYY-MM-DD。留空时自动取最新可用日期。"},
			"reviewType": {Type: "string", Desc: "可选，复盘类型编号文本（服务端约定，默认 jrpm=今日复盘）。"},
			"limit":      {Type: "integer", Desc: "可选，返回条数，默认 10，最大 200。"},
		},
		func(args string) (string, error) {
			date := strings.TrimSpace(gjson.Get(args, "date").String())
			reviewType := strings.TrimSpace(gjson.Get(args, "reviewType").String())
			limit := agentIntArg(args, "limit", 10, 200)
			return tdxapi.ICFQSDailyReviewSection(date, reviewType, limit), nil
		},
	))

	return tools
}
