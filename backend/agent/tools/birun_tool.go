package tools

import (
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"go-stock/backend/data/futures"
)

// 币润（bi.run）快讯的 Agent 工具。
// 与 OKX/币安工具同模式：与 OpenAI 直连模式的同名工具共用 data 层导出函数，
// 保证两条链路输出一致。bi.run 为免密钥公开接口，无凭证门槛，
// 标准版与定制版均注册（资讯类工具，不属于合约交易功能）。

func GetBiRunTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"GetBiRunNews",
		"查询币润（bi.run）加密快讯与资讯：交易所公告（支持按 Binance/OKX/Bybit 等交易所筛选）、要闻、上新、" +
			"价格异动、OI 异动、巨鲸链上、行情监测、宏观、美股、AI 行业等频道；也支持关键词搜索近 30 天快讯与文章。" +
			"当用户问「加密最新消息/币圈快讯/交易所公告/币安或OKX公告/巨鲸动向/上新信息/宏观与美股快讯」或想按关键词搜资讯时使用。",
		map[string]*schema.ParameterInfo{
			"query": {
				Type:     "string",
				Desc:     "可选，关键词搜索（近 30 天快讯 + 最新文章）；传了 query 则忽略 channel/exchange/coin。",
				Required: false,
			},
			"channel": {
				Type:     "string",
				Desc:     "可选，频道筛选：important=要闻, primary=一手信源, exchange=交易所公告, listing=上新, price=价格异动, oi=OI异动, monitor=行情监测, whale=巨鲸链上, macro=宏观, stocks=美股, ai=AI行业。为空查全部。",
				Required: false,
			},
			"exchange": {
				Type:     "string",
				Desc:     "可选，交易所筛选（仅 channel=exchange 时生效）：binance, okx, bybit, bitget, upbit, bithumb, kucoin, kraken, htx, gate, bitfinex, mexc。",
				Required: false,
			},
			"coin": {
				Type:     "string",
				Desc:     "可选，币种筛选（如 BTC、ETH）。",
				Required: false,
			},
			"limit": {
				Type:     "number",
				Desc:     "返回条数，默认 20，最大 50。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BiRunNewsMarkdown(args)
		},
	))

	return tools
}
