package tools

import (
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"go-stock/backend/data/futures"
)

// 币安（Binance USDT-M 合约）交易的 Agent 工具。
// 与 OKX（okx_tool.go）同模式：与 OpenAI 直连模式的同名工具共用 data 层导出函数，
// 保证两条链路输出一致。参数 schema 与 backend/data/tools/tools.go 中的定义保持同步。
// 下单/撤单受设置页「币安交易」开关控制；未配置凭证时由 IsToolKeyConfigured 过滤。

func GetBinanceTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"GetBinanceAccount",
		"查询用户币安（Binance）USDT-M 合约账户余额：总权益（USDT）、各币种钱包/保证金/可用余额与持仓模式（单向/双向）。"+
			"用 env 参数选择账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。testnet 与主网是两套独立密钥与独立账户。"+
			"需先在设置页配置对应环境的币安 API 凭证。当用户问「我的币安余额/账户/资产/权益」时使用。",
		map[string]*schema.ParameterInfo{
			"env": {
				Type:     "string",
				Desc:     "账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，只读查询不产生交易）。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BinanceAccountMarkdown(args)
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetBinancePositions",
		"查询用户币安（Binance）USDT-M 合约当前持仓：合约、方向（多/空）、数量（基础币数量）、开仓均价、标记价、"+
			"未实现盈亏、收益率、杠杆、保证金模式与预估强平价。用 env 参数选择账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。"+
			"两环境账户独立、持仓互不可见。当用户问「我的币安持仓/仓位/浮盈浮亏」时使用。",
		map[string]*schema.ParameterInfo{
			"symbol": {
				Type:     "string",
				Desc:     "可选，合约标识（如 btc、BTCUSDT、bn:btcusdt），为空查全部持仓。",
				Required: false,
			},
			"env": {
				Type:     "string",
				Desc:     "账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，只读查询不产生交易）。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BinancePositionsMarkdown(args)
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetBinanceOrders",
		"查询用户币安（Binance）USDT-M 合约订单：待成交委托或历史订单（含成交均价、成交量、状态）。"+
			"用 env 参数选择账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金），两环境订单互不可见。",
		map[string]*schema.ParameterInfo{
			"status": {
				Type:     "string",
				Desc:     "pending=待成交（默认），history=历史订单（含已成交/已撤销）。",
				Required: false,
			},
			"symbol": {
				Type:     "string",
				Desc:     "可选，合约标识（如 btc、BTCUSDT），为空查全部。",
				Required: false,
			},
			"limit": {
				Type:     "number",
				Desc:     "返回条数，默认 20，最大 100。",
				Required: false,
			},
			"env": {
				Type:     "string",
				Desc:     "账户环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，只读查询不产生交易）。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BinanceOrdersMarkdown(args)
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"PlaceBinanceOrder",
		"在用户币安（Binance）USDT-M 合约账户下单，交易环境由 env 参数显式指定：sim=模拟盘 testnet（默认，不动真实资金），"+
			"live=实盘（真实资金！下单前必须与用户二次确认）。支持限价/市价、只减仓与附带止盈止损（触发后市价全平）。"+
			"注意：数量单位是基础币数量（BTCUSDT 的 0.01 即 0.01 BTC）；"+
			"下单前应与用户确认合约/方向/数量/价格/环境，并先查余额或行情辅助决策。需在设置页开启「币安交易」开关。",
		map[string]*schema.ParameterInfo{
			"symbol": {
				Type:     "string",
				Desc:     "合约标识，如 btc、BTCUSDT、bn:btcusdt。",
				Required: true,
			},
			"env": {
				Type:     "string",
				Desc:     "交易环境：sim=模拟盘 testnet（默认），live=实盘（真实资金，谨慎！下单前必须与用户确认）。",
				Required: false,
			},
			"side": {
				Type:     "string",
				Desc:     "buy=买入/开多，sell=卖出/开空。",
				Required: true,
			},
			"type": {
				Type:     "string",
				Desc:     "limit=限价（默认，需传 price），market=市价。",
				Required: false,
			},
			"quantity": {
				Type:     "string",
				Desc:     "下单数量：基础币数量（如 BTCUSDT 的 0.01 即 0.01 BTC）。",
				Required: true,
			},
			"price": {
				Type:     "string",
				Desc:     "限价单价格；市价单不传。",
				Required: false,
			},
			"positionSide": {
				Type:     "string",
				Desc:     "可选，LONG=开多，SHORT=开空；双向持仓账户必传其一，单向持仓账户无需传递。",
				Required: false,
			},
			"reduceOnly": {
				Type:     "string",
				Desc:     "可选，true=只减仓（单向持仓模式有效，平仓不反向开新仓）。",
				Required: false,
			},
			"tpTriggerPx": {
				Type:     "string",
				Desc:     "可选，止盈触发价（主单成交后追加 TAKE_PROFIT_MARKET，触发后市价全平）。",
				Required: false,
			},
			"slTriggerPx": {
				Type:     "string",
				Desc:     "可选，止损触发价（主单成交后追加 STOP_MARKET，触发后市价全平）。",
				Required: false,
			},
			"workingType": {
				Type:     "string",
				Desc:     "可选，触发价类型：CONTRACT_PRICE=最新成交价（默认），MARK_PRICE=标记价格。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BinancePlaceOrderMarkdown(args)
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"CancelBinanceOrder",
		"撤销用户币安（Binance）USDT-M 合约账户的待成交订单，用 env 参数选择环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。"+
			"两环境订单互不可见，撤单必须用下单时相同的环境。需提供合约与订单号（可先调用 GetBinanceOrders status=pending 获取）。",
		map[string]*schema.ParameterInfo{
			"symbol": {
				Type:     "string",
				Desc:     "合约标识，如 BTCUSDT。",
				Required: true,
			},
			"orderId": {
				Type:     "string",
				Desc:     "订单号（GetBinanceOrders 返回的订单号字段）。",
				Required: true,
			},
			"env": {
				Type:     "string",
				Desc:     "交易环境：sim=模拟盘 testnet（默认），live=实盘（真实资金）。须与下单时的环境一致。",
				Required: false,
			},
		},
		func(args string) (string, error) {
			return futures.BinanceCancelOrderMarkdown(args)
		},
	))

	return tools
}
