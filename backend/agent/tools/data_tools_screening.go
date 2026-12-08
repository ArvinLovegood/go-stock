package tools

import (
	"fmt"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/random"
	"github.com/tidwall/gjson"
	emapi "go-stock/backend/data/eastmoney"
	iwencaiapi "go-stock/backend/data/iwencai"
	newsapi "go-stock/backend/data/news"
	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/models"
	"go-stock/backend/util"
)

// getScreeningTools 返回选股筛选组：条件选股、指标选股、板块/ETF 筛选，以及常驻白名单里的入口级工具。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getScreeningTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"FilterStocks",
		"按结构化条件筛选股票（东方财富数据中心）。条件可精确映射为参数开关时优先用本工具；财务指标/概念板块等条件用 SearchStockByIndicators。支持 MACD/KDJ 金叉、均线排列、K线形态、资金流向、人气排名、连涨/连跌天数等。",
		map[string]*schema.ParameterInfo{
			"keyword": {
				Type:     "string",
				Desc:     "股票名称或代码关键词搜索（可选）",
				Required: false,
			},
			"page": {
				Type:     "integer",
				Desc:     "页码，默认1",
				Required: false,
			},
			"pageSize": {
				Type:     "integer",
				Desc:     "每页条数，默认20",
				Required: false,
			},
			"macdGoldenFork": {
				Type:     "boolean",
				Desc:     "MACD金叉",
				Required: false,
			},
			"kdjGoldenFork": {
				Type:     "boolean",
				Desc:     "KDJ金叉",
				Required: false,
			},
			"breakThrough": {
				Type:     "boolean",
				Desc:     "放量突破",
				Required: false,
			},
			"lowFundsInflow": {
				Type:     "boolean",
				Desc:     "低位资金净流入",
				Required: false,
			},
			"highFundsOutflow": {
				Type:     "boolean",
				Desc:     "高位资金净流出",
				Required: false,
			},
			"breakUpMa5Days": {
				Type:     "boolean",
				Desc:     "向上突破5日均线",
				Required: false,
			},
			"longAvgArray": {
				Type:     "boolean",
				Desc:     "均线多头排列",
				Required: false,
			},
			"shortAvgArray": {
				Type:     "boolean",
				Desc:     "均线空头排列",
				Required: false,
			},
			"upperLargeVolume": {
				Type:     "boolean",
				Desc:     "连涨放量",
				Required: false,
			},
			"downNarrowVolume": {
				Type:     "boolean",
				Desc:     "下跌无量",
				Required: false,
			},
			"oneDayangLine": {
				Type:     "boolean",
				Desc:     "一根大阳线",
				Required: false,
			},
			"twoDayangLines": {
				Type:     "boolean",
				Desc:     "两根大阳线",
				Required: false,
			},
			"riseSun": {
				Type:     "boolean",
				Desc:     "旭日东升",
				Required: false,
			},
			"powerFulgun": {
				Type:     "boolean",
				Desc:     "强势多方炮",
				Required: false,
			},
			"restoreJustice": {
				Type:     "boolean",
				Desc:     "拨云见日",
				Required: false,
			},
			"down7Days": {
				Type:     "boolean",
				Desc:     "七仙女下凡(七连阴)",
				Required: false,
			},
			"upper8Days": {
				Type:     "boolean",
				Desc:     "八仙过海(八连阳)",
				Required: false,
			},
			"upper9Days": {
				Type:     "boolean",
				Desc:     "九阳神功(九连阳)",
				Required: false,
			},
			"upper4Days": {
				Type:     "boolean",
				Desc:     "四串阳",
				Required: false,
			},
			"heavenRule": {
				Type:     "boolean",
				Desc:     "天量法则",
				Required: false,
			},
			"upsideVolume": {
				Type:     "boolean",
				Desc:     "放量上攻",
				Required: false,
			},
			"bearishEngulfing": {
				Type:     "boolean",
				Desc:     "穿头破脚",
				Required: false,
			},
			"reversingHammer": {
				Type:     "boolean",
				Desc:     "倒转锤头",
				Required: false,
			},
			"shootingStar": {
				Type:     "boolean",
				Desc:     "射击之星",
				Required: false,
			},
			"eveningStar": {
				Type:     "boolean",
				Desc:     "黄昏之星",
				Required: false,
			},
			"firstDawn": {
				Type:     "boolean",
				Desc:     "曙光初现",
				Required: false,
			},
			"pregnant": {
				Type:     "boolean",
				Desc:     "身怀六甲",
				Required: false,
			},
			"blackCloudTops": {
				Type:     "boolean",
				Desc:     "乌云盖顶",
				Required: false,
			},
			"morningStar": {
				Type:     "boolean",
				Desc:     "早晨之星",
				Required: false,
			},
			"narrowFinish": {
				Type:     "boolean",
				Desc:     "窄幅整理",
				Required: false,
			},
			"uppDays": {
				Type:     "integer",
				Desc:     "人气排名连涨天数：3/5/7天及以上",
				Required: false,
			},
			"concernRank7Days": {
				Type:     "integer",
				Desc:     "7日关注排名：10/50/100名以内",
				Required: false,
			},
			"upNday": {
				Type:     "integer",
				Desc:     "连涨天数：3/5/8天及以上",
				Required: false,
			},
			"downNday": {
				Type:     "integer",
				Desc:     "连跌天数：3/5/8/10/14天及以上",
				Required: false,
			},
		},
		func(args string) (string, error) {
			keyword := gjson.Get(args, "keyword").String()
			page := int(gjson.Get(args, "page").Int())
			pageSize := int(gjson.Get(args, "pageSize").Int())
			if page <= 0 {
				page = 1
			}
			if pageSize <= 0 {
				pageSize = 20
			}

			indicators := models.TechnicalIndicators{
				MACDGOLDENFORK:     gjson.Get(args, "macdGoldenFork").Bool(),
				KDJGOLDENFORK:      gjson.Get(args, "kdjGoldenFork").Bool(),
				BREAKTHROUGH:       gjson.Get(args, "breakThrough").Bool(),
				LOWFUNDSINFLOW:     gjson.Get(args, "lowFundsInflow").Bool(),
				HIGHFUNDSOUTFLOW:   gjson.Get(args, "highFundsOutflow").Bool(),
				BREAKUPMA5DAYS:     gjson.Get(args, "breakUpMa5Days").Bool(),
				LONGAVGARRAY:       gjson.Get(args, "longAvgArray").Bool(),
				SHORTAVGARRAY:      gjson.Get(args, "shortAvgArray").Bool(),
				UPPERLARGEVOLUME:   gjson.Get(args, "upperLargeVolume").Bool(),
				DOWNNARROWVOLUME:   gjson.Get(args, "downNarrowVolume").Bool(),
				ONEDAYANGLINE:      gjson.Get(args, "oneDayangLine").Bool(),
				TWODAYANGLINES:     gjson.Get(args, "twoDayangLines").Bool(),
				RISESUN:            gjson.Get(args, "riseSun").Bool(),
				POWERFULGUN:        gjson.Get(args, "powerFulgun").Bool(),
				RESTOREJUSTICE:     gjson.Get(args, "restoreJustice").Bool(),
				DOWN7DAYS:          gjson.Get(args, "down7Days").Bool(),
				UPPER8DAYS:         gjson.Get(args, "upper8Days").Bool(),
				UPPER9DAYS:         gjson.Get(args, "upper9Days").Bool(),
				UPPER4DAYS:         gjson.Get(args, "upper4Days").Bool(),
				HEAVENRULE:         gjson.Get(args, "heavenRule").Bool(),
				UPSIDEVOLUME:       gjson.Get(args, "upsideVolume").Bool(),
				BEARISHENGULFING:   gjson.Get(args, "bearishEngulfing").Bool(),
				REVERSINGHAMMER:    gjson.Get(args, "reversingHammer").Bool(),
				SHOOTINGSTAR:       gjson.Get(args, "shootingStar").Bool(),
				EVENINGSTAR:        gjson.Get(args, "eveningStar").Bool(),
				FIRSTDAWN:          gjson.Get(args, "firstDawn").Bool(),
				PREGNANT:           gjson.Get(args, "pregnant").Bool(),
				BLACKCLOUDTOPS:     gjson.Get(args, "blackCloudTops").Bool(),
				MORNINGSTAR:        gjson.Get(args, "morningStar").Bool(),
				NARROWFINISH:       gjson.Get(args, "narrowFinish").Bool(),
				UPP_DAYS:           int(gjson.Get(args, "uppDays").Int()),
				CONCERN_RANK_7DAYS: int(gjson.Get(args, "concernRank7Days").Int()),
				UPNDAY:             int(gjson.Get(args, "upNday").Int()),
				DOWNNDAY:           int(gjson.Get(args, "downNday").Int()),
			}

			result := stockapi.NewStockDataApi().GetAllStocks(page, pageSize, keyword, indicators)
			if result == nil || len(result.Result.Data) == 0 {
				return "未找到符合条件的股票", nil
			}

			type stockRow struct {
				SECUCODE         string  `md:"股票代码"`
				SECURITYNAMEABBR string  `md:"股票名称"`
				NEWPRICE         float64 `md:"最新价"`
				CHANGERATE       float64 `md:"涨跌幅(%)"`
				HIGHPRICE        float64 `md:"最高价"`
				LOWPRICE         float64 `md:"最低价"`
				VOLUME           string  `md:"成交量"`
				DEALAMOUNT       float64 `md:"成交额"`
				TURNOVERRATE     float64 `md:"换手率(%)"`
				VOLUMERATIO      float64 `md:"量比"`
				INDUSTRY         string  `md:"所属行业"`
			}

			var rows []stockRow
			for _, s := range result.Result.Data {
				newPrice, _ := convertor.ToFloat(s.NEWPRICE)
				changeRate, _ := convertor.ToFloat(s.CHANGERATE)
				highPrice, _ := convertor.ToFloat(s.HIGHPRICE)
				lowPrice, _ := convertor.ToFloat(s.LOWPRICE)
				dealAmount, _ := convertor.ToFloat(s.DEALAMOUNT)
				turnoverRate, _ := convertor.ToFloat(s.TURNOVERRATE)
				volumeRatio, _ := convertor.ToFloat(s.VOLUMERATIO)

				rows = append(rows, stockRow{
					SECUCODE:         s.SECUCODE,
					SECURITYNAMEABBR: s.SECURITYNAMEABBR,
					NEWPRICE:         newPrice,
					CHANGERATE:       changeRate,
					HIGHPRICE:        highPrice,
					LOWPRICE:         lowPrice,
					VOLUME:           convertor.ToString(s.VOLUME),
					DEALAMOUNT:       dealAmount,
					TURNOVERRATE:     turnoverRate,
					VOLUMERATIO:      volumeRatio,
					INDUSTRY:         s.INDUSTRY,
				})
			}

			summary := fmt.Sprintf("共找到 %d 只符合条件的股票，当前显示第 %d 页（每页 %d 条）", result.Result.Count, page, pageSize)
			return summary + "\n\n" + util.MarkdownTableWithTitle("股票筛选结果", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchStockByIndicators",
		"根据自然语言问句筛选股票（东方财富AI选股，问财回退）。问句语义覆盖面极广，支持：范围（市场板块、上市时间、概念风格、行业、地区、指数成份、企业性质等）；基本面（估值、每股指标、盈利能力、成长能力、资产负债、股东户数、分红等各类财务指标）；行情技术面（MACD/KDJ/RSI/BOLL等技术指标，各类K线形态、量价形态，主力净流入/沪深股通/DDX等资金流向，换手率、量比、创阶段新高/新低、涨停、竞价异动等）；消息面（限售解禁、定增重组、股权质押、商誉、业绩预告、机构调研评级、龙虎榜、融资融券、监管函/风险警示等）；人气&涨停（人气排名、连板、N天M板、涨停方式、封单强度、曾涨停等）。同一时段多条件用「且」连接，支持相对时间表述（今日/近3日/上周/近一月等）。\n\n调用示例：SearchStockByIndicators(words=\"macd金叉 且 kdj超卖 且 市盈率小于30\")\n返回格式：### 工具筛选出的相关股票数据：\\n| <动态列名> | ... |\\n（列名由选股接口按筛选条件返回，通常含股票代码、名称、价格等）",
		map[string]*schema.ParameterInfo{
			"words": {
				Type:     "string",
				Desc:     "选股问句，可组合范围/基本面/行情技术面/消息面/人气涨停等各大类条件；同一时段多条件用「且」连接，支持相对时间表述，如：上周涨停且放量 且 市盈率小于30。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			words := gjson.Get(args, "words").String()
			res := emapi.NewSearchStockApi(words).SearchStock(random.RandInt(50, 120))
			content := thsResultToMarkdown(res, "工具筛选出的相关股票数据")
			return content, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchBk",
		"根据自然语言问句查询板块/概念/指数整体数据（东方财富AI选股）。支持按涨幅排名、资金流向、市盈率等条件筛选板块。\n\n调用示例：SearchBk(words=\"今日资金净流入前十的板块\")",
		map[string]*schema.ParameterInfo{
			"words": {
				Type:     "string",
				Desc:     "板块/概念/指数问句，多条件用「且」连接，如：半导体概念 且 今日涨幅大于1%。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			words := gjson.Get(args, "words").String()
			res := emapi.NewSearchStockApi(words).SearchBk(random.RandInt(50, 120))
			content := thsResultToMarkdown(res, "工具筛选出的相关板块/概念数据")
			return content, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SearchETF",
		"根据自然语言问句查询ETF数据（东方财富AI选股）。支持按涨幅、规模、行业主题等条件筛选ETF。\n\n调用示例：SearchETF(words=\"近一月涨幅超过10%的行业ETF\")",
		map[string]*schema.ParameterInfo{
			"words": {
				Type:     "string",
				Desc:     "ETF问句，多条件用「且」连接，如：科创50ETF 且 规模大于100亿。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			words := gjson.Get(args, "words").String()
			res := emapi.NewSearchStockApi(words).SearchETF(random.RandInt(50, 120))
			content := thsResultToMarkdown(res, "工具筛选出的相关ETF数据")
			return content, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"HotStrategyTable",
		"获取当前热门选股策略排行榜（东方财富选股热榜，含各策略近期收益表现），用于了解市场当前有效的选股思路。无需参数，无需额外API Key。",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			result := emapi.NewSearchStockApi("").HotStrategyTable()
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"HotStockTable",
		"当前热门股票排名",
		map[string]*schema.ParameterInfo{
			"pageSize": {
				Type:     "string",
				Desc:     "分页大小",
				Required: true,
			},
		},
		func(args string) (string, error) {
			pageSize := gjson.Get(args, "pageSize").String()
			pageSizeNum := int64(50)
			if pageSize != "" {
				if d, err := parseInt(pageSize); err == nil {
					pageSizeNum = int64(d)
				}
			}
			res := newsapi.NewMarketNewsApi().XUEQIUHotStock(int(pageSizeNum), "10")
			md := util.MarkdownTableWithTitle("当前热门股票排名", res)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SelectAStock",
		"A股智能选股。通过自然语言查询进行A股股票筛选，支持行情指标（股价、涨跌幅、成交量等）、技术形态（均线多头、突破新高、K线形态等）、财务指标（营收、利润、PE、PB等）、行业概念（科技、医药、消费等）等多条件组合筛选。当用户需要进行股票筛选、选股、条件选股时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言选股条件，如：今日涨跌幅超过5%的A股、均线多头的科技股、PE小于20且营收增长超过30%的股票等",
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
				return "请输入选股条件", nil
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
		"SelectSector",
		"板块智能筛选。通过自然语言查询筛选市场板块，支持行业估值（PE、PB、估值分位等）、资金流向（主力资金净流入、北向资金等）、涨跌幅、板块类型（行业板块、概念板块、地域板块等）、成交量等多条件组合筛选。当用户需要进行板块筛选、选板块、板块排行时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：今日涨幅最大的板块、主力资金净流入的板块、PE最低的行业板块等",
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
				return "请输入筛选条件", nil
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
		"SelectETF",
		"ETF智能筛选。通过自然语言查询筛选ETF，支持行情指标（价格、涨跌幅、成交量、换手率等）、跟踪指数（沪深300、中证500、上证50、创业板指等）、基本面（估值、费率、跟踪误差等）、规模（资产规模、份额变化等）、风格类型（成长、价值、平衡等）多条件组合筛选。当用户需要筛选ETF、选ETF、查询ETF时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：沪深300ETF有哪些、规模最大的ETF、创业板ETF等",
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
				return "请输入筛选条件", nil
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
		"SelectFundManager",
		"智能选基金经理。根据历史业绩、管理规模、投资风格、风险控制等维度筛选公募基金经理，返回符合条件的相关基金经理数据。当用户询问基金经理筛选、基金经理排名、基金经理业绩等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：管理规模最大的基金经理、近三年业绩最好的基金经理、投资风格偏价值的基金经理等",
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
				return "请输入筛选条件", nil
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
		"SelectConvertibleBond",
		"智能选可转债。通过转股溢价率、正股表现、评级、剩余期限等多条件组合筛选可转债，返回符合条件的相关可转债数据。当用户询问可转债筛选、可转债溢价率、可转债评级等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：转股溢价率低于10%的可转债、AAA级可转债、剩余期限3年内的可转债等",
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
				return "请输入筛选条件", nil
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
		"SelectFundCompany",
		"智能选基金公司。根据管理规模、旗下产品业绩、投研实力、风险评级等维度筛选公募基金公司，返回符合条件的相关基金公司数据。当用户询问基金公司筛选、基金公司排名、基金公司规模等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：规模最大的基金公司、业绩最好的基金公司、头部基金公司等",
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
				return "请输入筛选条件", nil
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
		"SelectFund",
		"智能选基金。根据基金类型、业绩、基金经理、风险、持仓、资产配置等维度筛选公募基金，返回符合条件的相关基金数据。当用户询问基金筛选、选基金、基金排名等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：股票型基金有哪些、近一年收益率最高的基金、百亿规模基金等",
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
				return "请输入筛选条件", nil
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
		"SelectFuturesOption",
		"智能选期货期权。通过行情、波动率、产销、会员持仓、会员榜单、行权等多条件组合筛选期货期权，返回符合条件的相关期货期权数据。当用户询问期货筛选、期权筛选、期货期权组合等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：原油期货有哪些、黄金期货行情、多头持仓的期货等",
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
				return "请输入筛选条件", nil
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
		"SelectHKStock",
		"智能选港股。通过自然语言查询进行港股筛选，支持行情指标、财务指标、行业概念、陆港通等多条件组合筛选，返回符合条件的相关港股数据。当用户询问港股筛选、选港股、港股排行等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：港股科技股有哪些、港股银行股、北向资金增持的港股等",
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
				return "请输入筛选条件", nil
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
		"SelectUSStock",
		"智能选美股。通过自然语言查询进行美股筛选，支持行情指标、财务指标、行业概念、业绩预测、研报评级等多条件组合筛选，返回符合条件的相关美股数据。当用户询问美股筛选、选美股、美股排行等问题时使用此工具。数据来源于同花顺问财。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "自然语言筛选条件，如：美股科技股有哪些、评级买入的美股、美股市盈率低于20等",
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
				return "请输入筛选条件", nil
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

	return tools
}
