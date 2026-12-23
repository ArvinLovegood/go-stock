package tools

import (
	futures "go-stock/backend/data/futures"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

// Bitget 美股永续合约（RWA，24/7 交易的美股映射合约）的 Agent 工具。
// 与数据层 OpenAI 工具共用 futures 包导出的 Markdown 函数，保证两条链路输出一致。
// 参数 schema 与 backend/data/tools/tools_calendar_crypto.go 中的定义保持同步。

func GetBitgetFuturesTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"GetBitgetFuturesMarket",
		"获取 Bitget 美股永续合约（RWA，24/7 交易的美股映射合约）行情榜单。返回标的、最新价、24h涨跌幅、24h成交额、标记价、当期资金费率。"+
			"symbol 参数支持中文别名容错（如「苹果」「AAPL」「aapl/usdt」均可）；仅覆盖 Bitget 美股永续，不含加密币合约。",
		map[string]*schema.ParameterInfo{
			"sort": {
				Type:     "string",
				Desc:     "排序方式：percent=按24h涨跌幅（默认），amount=按24h成交额，funding=按当期资金费率绝对值。",
				Required: false,
			},
			"limit": {
				Type:     "number",
				Desc:     "返回条数，默认 20，最大 100。",
				Required: false,
			},
			"symbols": {
				Type:     "string",
				Desc:     "可选，指定合约并忽略排序，如 aapl,tsla,nvda 或 bt:aaplusdt，英文逗号分隔。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BitgetFuturesMarketMarkdown(args), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetBitgetFuturesKLine",
		"获取 Bitget 美股永续合约 K 线数据。注意：Bitget K 线以 UTC 为界（日K 为 UTC 00:00），与 A股/港股交易日不同。symbol 支持中文别名，如「苹果」「AAPL」。",
		map[string]*schema.ParameterInfo{
			"symbol": {
				Type:     "string",
				Desc:     "合约标识，如 aapl、苹果、aapl/usdt、AAPLUSDT、bt:aaplusdt。",
				Required: true,
			},
			"interval": {
				Type:     "string",
				Desc:     "K 线周期：day/日/101=日K，week/周/102=周K，month/月/103=月K，quarter/季/104、halfYear/半年/105、year/年/106 均归为月K；分钟线：1/5/15/30/60/120/240。",
				Required: false,
			},
			"limit": {
				Type:     "number",
				Desc:     "K 线根数，默认 90，最大 1000。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BitgetFuturesKLineMarkdown(args), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetBitgetFuturesDerivatives",
		"获取 Bitget 美股永续合约的衍生指标：资金费率（当期/近期均值/年化）、标记价与指数价（基差）、当前未平仓量 OI。"+
			"注意：Bitget 美股永续**不提供多空持仓比**，也**无 OI 历史序列**，故只能得到当前值。symbol 支持中文别名。",
		map[string]*schema.ParameterInfo{
			"symbol": {
				Type:     "string",
				Desc:     "合约标识，如 aapl、苹果、aapl/usdt、AAPLUSDT、bt:aaplusdt。",
				Required: true,
			},
		},
		func(args string) (string, error) {
			return futures.BitgetFuturesDerivativesMarkdown(args), nil
		},
	))

	return tools
}
