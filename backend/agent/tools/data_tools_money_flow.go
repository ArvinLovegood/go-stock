package tools

import (
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/tidwall/gjson"
	"go-stock/backend/data"
	emapi "go-stock/backend/data/eastmoney"
	newsapi "go-stock/backend/data/news"
	stockapi "go-stock/backend/data/stock"
	tdxapi "go-stock/backend/data/tdx"
	"go-stock/backend/util"
)

// getMoneyFlowTools 返回资金流组：龙虎榜与席位、南北向、板块资金流、两融排名、期货持仓。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getMoneyFlowTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"GetStockMoneyData",
		"今日股票资金流入排名",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			res := stockapi.NewStockDataApi().GetStockMoneyData()
			md := util.MarkdownTableWithTitle("今日个股资金流向Top50", res.Data.Diff)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetMutualTop10Deal",
		"获取北向资金/南向资金十大成交股数据",
		map[string]*schema.ParameterInfo{
			"mutualType": {
				Type:     "string",
				Desc:     "通道类型：001=沪股通，002=港股通(沪)，003=深股通，004=港股通(深)",
				Required: true,
			},
			"tradeDate": {
				Type:     "string",
				Desc:     "交易日期，格式：YYYY-MM-DD",
				Required: true,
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
			mutualType := gjson.Get(args, "mutualType").String()
			tradeDate := gjson.Get(args, "tradeDate").String()
			page := int(gjson.Get(args, "page").Int())
			pageSize := int(gjson.Get(args, "pageSize").Int())
			if page == 0 {
				page = 1
			}
			if pageSize == 0 {
				pageSize = 10
			}
			result := stockapi.NewStockDataApi().GetMutualTop10Deal(mutualType, tradeDate, page, pageSize)
			title := mutualTypeName(mutualType) + " " + tradeDate
			md := util.MarkdownTableWithTitle(title, result.Result.Data)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetStockHistoryMoneyData",
		"获取股票历史资金流向数据",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：601138.SH",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			result := stockapi.NewStockDataApi().GetStockHistoryMoneyData(stockCode)
			md := util.MarkdownTableWithTitle("股票"+stockCode+"历史资金流向数据", result)
			return md, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetIndustryMoneyRank",
		"获取行业资金流向排名（按行业分类）",
		map[string]*schema.ParameterInfo{
			"fenlei": {
				Type:     "string",
				Desc:     "行业分类：0=所有行业, 1=行业分类, 2=概念板块, 3=地域板块",
				Required: false,
			},
			"sort": {
				Type:     "string",
				Desc:     "排序字段：netamount=净流入, netbuy=主力净流入, change=涨跌幅",
				Required: false,
			},
			"limit": {
				Type:     "integer",
				Desc:     "返回条数",
				Required: false,
			},
		},
		func(args string) (string, error) {
			fenlei := gjson.Get(args, "fenlei").String()
			sort := gjson.Get(args, "sort").String()
			limit := int(gjson.Get(args, "limit").Int())
			if limit <= 0 {
				limit = 20
			}
			if fenlei == "" {
				fenlei = "1"
			}
			if sort == "" {
				sort = "netamount"
			}
			rankData := newsapi.NewMarketNewsApi().GetIndustryMoneyRankSina(fenlei, sort)
			if len(rankData) == 0 {
				return "暂无行业资金流向数据", nil
			}
			type industryRankRow struct {
				Rank       int     `md:"排名"`
				Name       string  `md:"板块名称"`
				NetAmount  float64 `md:"净流入(万)"`
				NetBuy     float64 `md:"主力净流入(万)"`
				ChangeRate float64 `md:"涨跌幅(%)"`
			}
			var rows []industryRankRow
			for i, item := range rankData {
				if i >= limit {
					break
				}
				netAmount, _ := convertor.ToFloat(item["netamount"])
				netBuy, _ := convertor.ToFloat(item["netbuy"])
				changeRate, _ := convertor.ToFloat(item["change_rate"])
				rows = append(rows, industryRankRow{
					Rank:       i + 1,
					Name:       convertor.ToString(item["name"]),
					NetAmount:  netAmount / 10000,
					NetBuy:     netBuy / 10000,
					ChangeRate: changeRate,
				})
			}
			fenleiName := map[string]string{"0": "所有行业", "1": "行业分类", "2": "概念板块", "3": "地域板块"}[fenlei]
			return util.MarkdownTableWithTitle(fenleiName+"资金流向排名", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetBkFundFlowRank",
		"获取板块/概念资金流向主力净流入排名TOP榜（如板块/概念资金流入流出前20名）。支持行业板块与概念板块、净流入榜与净流出榜；查询当天资金流向、板块轮动、主力资金动向时使用。返回板块代码与名称，可用 GetBkConstituentStocks 进一步查看成分股",
		map[string]*schema.ParameterInfo{
			"boardType": {
				Type:     "string",
				Desc:     "板块类型：industry=行业板块（默认），concept=概念板块，both=两者都查",
				Required: false,
			},
			"direction": {
				Type:     "string",
				Desc:     "方向：inflow=净流入榜，outflow=净流出榜，both=流入流出都查（默认）",
				Required: false,
			},
			"date": {
				Type:     "string",
				Desc:     "查询日期，格式：2026-09-08，为空取最新快照（非交易日自动回退最近交易日）",
				Required: false,
			},
			"topN": {
				Type:     "number",
				Desc:     "返回条数，默认20，最大100",
				Required: false,
			},
		},
		func(args string) (string, error) {
			boardType := gjson.Get(args, "boardType").String()
			direction := gjson.Get(args, "direction").String()
			date := gjson.Get(args, "date").String()
			topN := gjson.Get(args, "topN").Int()
			return emapi.GetBkFundFlowRankToMarkdown(boardType, date, direction, int(topN)), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetBkConstituentStocks",
		"获取板块/概念的成分股列表TOP N，支持按涨跌幅、量比、换手率、总市值、流通市值、主力净流入、主力净流入占比、成交额升序/降序排序（如某板块主力净流入前20的成分股、板块内涨幅榜/换手率榜/市值龙头）。输入板块代码（BK0475，可从 GetBkFundFlowRank 获取）或名称（如 银行、机器人概念）",
		map[string]*schema.ParameterInfo{
			"bkCodeOrName": {
				Type:     "string",
				Desc:     "板块/概念代码或名称，如 BK0475、银行、机器人概念",
				Required: true,
			},
			"sortBy": {
				Type:     "string",
				Desc:     "排序字段：mainNetInflow=主力净流入（默认）、changePercent=涨跌幅、volumeRatio=量比、turnoverRate=换手率、totalMarketCap=总市值、flowMarketCap=流通市值、mainNetInflowPct=主力净流入占比、dealAmount=成交额",
				Required: false,
			},
			"order": {
				Type:     "string",
				Desc:     "排序方向：desc=降序（默认）、asc=升序",
				Required: false,
			},
			"topN": {
				Type:     "number",
				Desc:     "返回条数，默认20，最大50",
				Required: false,
			},
		},
		func(args string) (string, error) {
			bkCodeOrName := gjson.Get(args, "bkCodeOrName").String()
			if bkCodeOrName == "" {
				return "请输入板块/概念代码或名称", nil
			}
			sortBy := gjson.Get(args, "sortBy").String()
			order := gjson.Get(args, "order").String()
			topN := gjson.Get(args, "topN").Int()
			return emapi.GetBkConstituentStocksToMarkdown(bkCodeOrName, sortBy, order, int(topN)), nil
		},
	))

	// GetMACCapitalFlow - 通过通达信MAC接口获取个股资金流向数据
	tools = append(tools, NewDataToolWrapper(
		"GetMACCapitalFlow",
		"通过通达信MAC接口获取个股资金流向数据，包括今日主力/散户流入流出及净流入、5日主力买卖净额与超大/大/中/小单净流入（单位：元）。主要支持A股。支持一次查询多只，将并行请求后合并结果。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码,如：600519.SH。上海证券交易所股票以.SH结尾，深圳证券交易所股票以.SZ结尾，北交所股票以.BJ结尾。多只时可用英文逗号分隔。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			codes := parseStockCodesFromArgs(args, "stockCode")
			if len(codes) == 0 {
				return "请提供股票代码参数 stockCode", nil
			}
			api := tdxapi.NewTdxKLineApi()
			sections := make([]string, 0, len(codes))
			for _, code := range codes {
				row := api.GetMACCapitalFlow(code)
				if row == nil {
					sections = append(sections, fmt.Sprintf("%s：获取资金流向数据失败或无数据", code))
					continue
				}
				sections = append(sections, util.MarkdownTableWithTitle(code+" 资金流向（通达信MAC）", []data.MACCapitalFlowData{*row}))
			}
			return strings.Join(sections, "\r\n\r\n"), nil
		},
	))

	// GetFuturesPosition - 获取股指期货前20会员多空单持仓趋势（对照大盘走势分析市场多空情绪）
	tools = append(tools, NewDataToolWrapper(
		"GetFuturesPosition",
		"获取股指期货（IF沪深300/IH上证50/IC中证500/IM中证1000）前20名会员的多空单持仓趋势，"+
			"包括多单/空单持仓量及增减、净持仓（多单-空单）、结算价、现货指数收盘价与基差，可判断期指多空情绪与大盘走势的背离或共振。"+
			"数据为盘后更新（约17:30后），主源东方财富，降级中金所官网。当用户询问期指多空单、股指期货持仓、净持仓、空头增减、市场多空情绪时使用。",
		map[string]*schema.ParameterInfo{
			"variety": {
				Type:     "string",
				Desc:     "期指品种：IF（沪深300）、IH（上证50）、IC（中证500）、IM（中证1000），也支持中文名如 沪深300。",
				Required: true,
			},
			"days": {
				Type: "integer",
				Desc: "可选，返回最近多少个交易日，默认 20，最大 120。",
			},
			"includeMembers": {
				Type: "boolean",
				Desc: "可选，是否附带最新交易日前20会员持仓明细龙虎榜（中金所），默认 false。",
			},
		},
		func(args string) (string, error) {
			variety := strings.TrimSpace(gjson.Get(args, "variety").String())
			if variety == "" {
				return "请提供期指品种参数 variety（IF/IH/IC/IM 或 沪深300 等中文名）", nil
			}
			days := int(gjson.Get(args, "days").Int())
			if days <= 0 {
				days = 20
			}
			if days > 120 {
				days = 120
			}
			api := stockapi.NewFuturesPositionApi()
			resp := api.GetFuturesPositionTrend(variety, "", days)
			if resp == nil || len(resp.Rows) == 0 {
				return fmt.Sprintf("未获取到 %s 期指持仓数据，请确认品种代码（IF/IH/IC/IM）", variety), nil
			}
			var sb strings.Builder
			sb.WriteString(fmt.Sprintf("## %s（主力合约 %s，数据源 %s）\r\n\r\n", resp.VarietyName, resp.ContractCode, resp.Source))
			// 最新一期概要
			sb.WriteString(util.MarkdownTableWithTitle("最新持仓概要", []data.FuturesPositionBrief{data.BuildFuturesPositionBrief(resp)}))
			sb.WriteString("\r\n\r\n")
			// 近 N 日趋势（升序，取尾部）
			trendRows := resp.Rows
			if len(trendRows) > days {
				trendRows = trendRows[len(trendRows)-days:]
			}
			sb.WriteString(util.MarkdownTableWithTitle("近"+fmt.Sprint(len(trendRows))+"日多空持仓趋势（手）", trendRows))
			// 多空解读提示
			last := trendRows[len(trendRows)-1]
			if last.NetPosition < 0 {
				sb.WriteString(fmt.Sprintf("\r\n\r\n> 解读参考：净持仓 %d 手为净空格局；", last.NetPosition))
			} else {
				sb.WriteString(fmt.Sprintf("\r\n\r\n> 解读参考：净持仓 +%d 手为净多格局；", last.NetPosition))
			}
			if last.NetPosition != 0 {
				sb.WriteString(fmt.Sprintf("多单增减 %d、空单增减 %d；指数收盘 %.2f、基差 %.2f。净空收窄/净多扩大通常偏多，反之偏空，需结合持仓量（增仓上涨趋势强化，减仓上涨空头回补）与指数走势对照验证。",
					last.LongChange, last.ShortChange, last.IndexClose, last.Basis))
			}
			// 可选：会员明细
			if gjson.Get(args, "includeMembers").Bool() {
				ranks := api.GetFuturesMemberRank(resp.Variety, "")
				if len(ranks) > 0 {
					sb.WriteString("\r\n\r\n")
					sb.WriteString(util.MarkdownTableWithTitle("前20会员持仓明细（中金所，手）", ranks))
				}
			}
			return sb.String(), nil
		},
	))

	// ---------- 通达信：逐笔成交 / 分时走势 ----------

	// GetTdxTickData - 逐笔成交统计与大单明细
	tools = append(tools, NewDataToolWrapper(
		"GetTdxTickData",
		"通过通达信接口获取个股逐笔成交数据，输出成交笔数、总量额、主动买卖金额与主动买占比，以及成交额最大的若干笔大单明细。适合分析盘中主力动向与大单方向。不传 tradeDate 为当日，传则取历史日期。",
		map[string]*schema.ParameterInfo{
			"stockCode": {Type: "string", Desc: "股票代码，如：600519.SH。多只时可用英文逗号分隔。", Required: true},
			"tradeDate": {Type: "string", Desc: "可选，交易日期，格式 YYYY-MM-DD；不传为当日。"},
			"topN":      {Type: "integer", Desc: "可选，输出成交额最大的前 N 笔，默认 15，最大 50。"},
		},
		func(args string) (string, error) {
			codes := parseStockCodesFromArgs(args, "stockCode")
			if len(codes) == 0 {
				return "请提供股票代码参数 stockCode", nil
			}
			tradeDate := strings.TrimSpace(gjson.Get(args, "tradeDate").String())
			topN := agentIntArg(args, "topN", 15, 50)
			api := tdxapi.NewTdxKLineApi()
			sections := make([]string, 0, len(codes))
			for _, code := range codes {
				section, err := tdxapi.TdxTickSection(api, code, tradeDate, topN)
				if err != nil {
					sections = append(sections, fmt.Sprintf("%s：%v", code, err))
					continue
				}
				sections = append(sections, section)
			}
			return strings.Join(sections, "\r\n\r\n"), nil
		},
	))

	return tools
}
