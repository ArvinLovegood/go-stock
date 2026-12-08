package tools

import (
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/tidwall/gjson"
	"go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	emapi "go-stock/backend/data/eastmoney"
	httpclient "go-stock/backend/data/httpclient"
)

// getF10Tools 返回东方财富 F10 表驱动工具：12 个个股财务/资料类工具共用同一份参数与向量化逻辑。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getF10Tools() []tool.BaseTool {
	var tools []tool.BaseTool

	f10Tools := []struct {
		name      string
		desc      string
		paramDesc string
		handler   func(string) string
	}{
		{"GetStockLatestFinance", "获取A股股票最新财务主要数据，包括每股收益(EPS)、每股净资产(BPS)、净资产收益率(ROE)、营业收入、净利润及同比/环比增速等。数据来源于东方财富F10（HSF10，沪深京A股市场）。仅适用于A股，港股请使用 GetHKStockLatestFinance。", "A股股票代码，如 600519、000001.SZ、600000.SH", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockLatestFinanceToMarkdown},
		{"GetHKStockLatestFinance", "获取港股最新财务主要指标，包括基本/稀释每股收益、TTM每股收益、每股净资产、每股经营现金流、营业总收入、毛利润、归母净利润、同比/环比增速、平均/年化净资产收益率、毛利率、净利率、资产负债率、流动比率等。数据来源于东方财富港股F10（HKF10）。仅适用于港股（.HK 后缀）。", "港股股票代码，如 00700.HK、00700、hk00700", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetHKStockLatestFinanceToMarkdown},
		{"GetStockQtrMainFinance", "获取股票季度主要财务指标，包括EPS、BPS、营业收入、净利润、同比增长率、ROE、毛利率等按季度列示。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockQtrMainFinanceToMarkdown},
		{"GetStockOrgPredict", "获取股票机构预测数据，包括各券商/机构对未来数年的EPS和PE预测明细。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockOrgPredictToMarkdown},
		{"GetStockPredictSummary", "获取股票机构预测汇总，按年度汇总多家机构的EPS预测均值、增长率和PE估值。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockPredictSummaryToMarkdown},
		{"GetStockValuationPercentile", "获取股票估值百分位数据，展示当前PE在历史30%/50%/70%分位的值，判断估值高低。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockValuationPercentileToMarkdown},
		{"GetStockMarginTrading", "获取股票融资融券数据，包括融资买入额、融资余额、融券卖出量、融券余额等按日列示。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockMarginTradingToMarkdown},
		{"GetStockBlockTrade", "获取股票大宗交易数据，包括成交价、溢价率、成交金额、买方/卖方营业部等。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockBlockTradeToMarkdown},
		{"GetStockHolderTrend", "获取股票户均持股趋势数据，展示股东户数和户均持股数量随时间的变化趋势。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockHolderTrendToMarkdown},
		{"GetStockBillboard", "获取股票龙虎榜数据，包括上榜日期、上榜原因、买入/卖出总额等。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockBillboardToMarkdown},
		{"GetStockOperationDeptTrade", "获取股票营业部买卖明细，展示各营业部在龙虎榜上的买入/卖出金额和占比。数据来源于东方财富F10。", "股票代码，如 600519、000001.SZ", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockOperationDeptTradeToMarkdown},
		{"GetStockOrgBasicInfo", "获取A股上市公司基础资料，包括公司全称/英文名、上市交易所、所属行业(东财/证监会/申万)、董事长/总经理/董秘/法人代表/独立董事/证券事务代表、控股股东及实际控制人持股比例、注册资本、成立/上市日期、发行价、主营业务、经营范围、公司简介、最赚钱产品及毛利率、收入构成、雇员/管理人员人数、联系方式(电话/传真/邮箱/网址/办公地址/注册地址/邮编)、会计师事务所/律师事务所、概念板块/地域板块/所属省份等。数据来源于东方财富F10公司概况(RPT_F10_ORG_BASICINFO)。\n\n调用示例：GetStockOrgBasicInfo(stockCode=\"002008\")\n返回格式：## {股票简称} 公司基础资料\\n| 指标 | 数值 |\\n| --- | --- |\\n| 股票代码 | 002008 |\\n| 公司全称 | ... |\\n... （约 50 个字段平铺为两列表格）", "A股股票代码，如 600519、000001.SZ、002008", emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetStockOrgBasicInfoToMarkdown},
	}

	for _, t := range f10Tools {
		tool := t
		tools = append(tools, NewDataToolWrapper(
			tool.name,
			tool.desc,
			map[string]*schema.ParameterInfo{
				"stockCode": {
					Type:     "string",
					Desc:     tool.paramDesc,
					Required: true,
				},
			},
			func(args string) (string, error) {
				stockCode := gjson.Get(args, "stockCode").String()
				if stockCode == "" {
					return "请输入股票代码", nil
				}
				// GetStockLatestFinance 收到港股代码时自动路由到港股专用接口
				// 支持纯 5 位数字（如 00700）、.HK 后缀、HK 前缀等格式
				if tool.name == "GetStockLatestFinance" && stockcode.IsHKCodeForRoute(stockCode) {
					return emapi.NewF10Api(httpclient.SharedHTTPClient, data.GetSettingConfig()).GetHKStockLatestFinanceToMarkdown(stockCode), nil
				}
				result := tool.handler(stockCode)
				// "不经常变化"的 F10 数据自动向量化到"A股基础数据"知识库
				// （已入库则跳过，未入库则后台异步）。所有数据共用同一 KB，通过 sourceKey
				// 前缀区分类型并去重。每日变化的数据（最新财务/估值百分位/融资融券/大宗交易/
				// 龙虎榜/营业部买卖）不入库。
				if MaybeVectorizeStockDataFn != nil {
					code := normalizeStockCodeForVector(stockCode)
					switch tool.name {
					case "GetStockOrgBasicInfo":
						MaybeVectorizeStockDataFn("basicinfo:"+code, result, "公司基础资料")
					case "GetStockQtrMainFinance":
						MaybeVectorizeStockDataFn("qtrfinance:"+code, result, "季度主要财务")
					case "GetStockOrgPredict":
						MaybeVectorizeStockDataFn("orgpredict:"+code, result, "机构预测明细")
					case "GetStockPredictSummary":
						MaybeVectorizeStockDataFn("predictsummary:"+code, result, "机构预测汇总")
					case "GetStockHolderTrend":
						MaybeVectorizeStockDataFn("holdertrend:"+code, result, "户均持股趋势")
					}
				}
				return result, nil
			},
		))
	}

	return tools
}
