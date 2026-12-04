package futures

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/tidwall/gjson"

	stockdata "go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
)

// 币安交易的 AI 工具 handler 与共享 markdown 构建。
// 与 OKX（tool_okx.go）同模式：供 OpenAI 直连工具（data.RegisterToolHandler）与
// eino Agent 工具（agent/tools）共用；进度提示与结果追加复用 OKX 侧通用实现
//（okxToolProgress/okxAppendResult），两条链路输出一致。

// binanceEnvCredMissing 指定环境凭证未配置的提示（testnet 与主网是两套独立密钥）。
func binanceEnvCredMissing(envTag string) string {
	return fmt.Sprintf("未配置币安%s环境的 API 凭证。模拟盘（testnet）与实盘是两套独立密钥，请在设置页币安区块填写对应的 API Key/Secret Key 后再操作。",
		envTag)
}

// binanceErrorMarkdown 统一的失败提示。
func binanceErrorMarkdown(what string, err error) (string, error) {
	return fmt.Sprintf("获取币安%s失败：%v。请检查设置页对应环境的币安 API 凭证（模拟盘 testnet 与实盘两套）与网络（国内可能需要配置合约代理）。", what, err), nil
}

func binanceTable(items []map[string]any) (string, error) {
	return okxTable(items) // 复用 OKX 侧表格构建（JSON→markdown table）
}

func binanceResolveSymbolRaw(raw string) (string, string) {
	if symbol, ok := ResolveBinanceSymbol(raw); ok {
		return symbol, ""
	}
	return "", raw
}

// ===== GetBinanceAccount =====

// BinanceAccountMarkdown 生成币安账户余额 markdown（入参为工具 JSON 参数）。
// env 参数指定账户环境：sim=模拟盘 testnet（默认），live=实盘。
func BinanceAccountMarkdown(funcArguments string) (string, error) {
	simulated, envTag := okxParseEnv(funcArguments)
	if binanceTradeGetCredentialsForEnv(simulated) == nil {
		return binanceEnvCredMissing(envTag), nil
	}

	bal, err := GetBinanceBalanceForEnv(simulated)
	if err != nil {
		return binanceErrorMarkdown("账户余额（"+envTag+"）", err)
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\r\n ### 币安账户余额（%s）：\r\n", envTag))
	sb.WriteString(fmt.Sprintf("- 总权益：约 %s USDT\r\n", strconv.FormatFloat(bal.TotalEq, 'f', 4, 64)))
	if cfg, err := GetBinanceAccountConfigForEnv(simulated); err == nil && cfg != nil {
		if cfg.DualSidePosition {
			sb.WriteString("- 持仓模式：双向持仓（下单需指定 LONG/SHORT）\r\n")
		} else {
			sb.WriteString("- 持仓模式：单向持仓（BOTH）\r\n")
		}
	}

	items := make([]map[string]any, 0, len(bal.Details))
	for _, d := range bal.Details {
		items = append(items, map[string]any{
			"币种":     d.Asset,
			"钱包余额":   strconv.FormatFloat(d.Balance.F(), 'f', -1, 64),
			"保证金余额":  strconv.FormatFloat(d.MarginBalance.F(), 'f', -1, 64),
			"可用":      strconv.FormatFloat(d.AvailableBalance.F(), 'f', -1, 64),
			"未实现盈亏":  strconv.FormatFloat(d.CrossUnPnl.F(), 'f', -1, 64),
		})
	}
	if len(items) > 0 {
		table, err := binanceTable(items)
		if err != nil {
			return "", err
		}
		sb.WriteString("\r\n" + table + "\r\n")
	}
	sb.WriteString("\r\n提示：如需查看杠杆仓位与未实现盈亏，可继续调用 GetBinancePositions。\r\n")
	return sb.String(), nil
}

func handleGetBinanceAccount(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	okxToolProgress(ctx, funcArguments, "查询币安账户余额")
	res, err := BinanceAccountMarkdown(funcArguments)
	return okxAppendResult(ctx, funcArguments, res, err)
}

// ===== GetBinancePositions =====

// BinancePositionsMarkdown 生成币安持仓 markdown（入参为工具 JSON 参数）。
// env 参数指定账户环境：sim=模拟盘 testnet（默认），live=实盘。
func BinancePositionsMarkdown(funcArguments string) (string, error) {
	simulated, envTag := okxParseEnv(funcArguments)
	symbol := ""
	if raw := strings.TrimSpace(gjson.Get(funcArguments, "symbol").String()); raw != "" {
		resolved, bad := binanceResolveSymbolRaw(raw)
		if bad != "" {
			return fmt.Sprintf("%s：无法识别的币安合约标识（如 btc、BTCUSDT、bn:btcusdt）。", raw), nil
		}
		symbol = resolved
	}

	if binanceTradeGetCredentialsForEnv(simulated) == nil {
		return binanceEnvCredMissing(envTag), nil
	}
	positions, err := GetBinancePositionListForEnv(simulated, symbol)
	if err != nil {
		return binanceErrorMarkdown("持仓（"+envTag+"）", err)
	}
	if len(positions) == 0 {
		return envTag + "账户当前无持仓（或该合约无持仓）。", nil
	}

	items := make([]map[string]any, 0, len(positions))
	for _, p := range positions {
		direction := binancePosSideText(p.PositionSide)
		if p.PositionSide == "BOTH" {
			if p.PositionAmt > 0 {
				direction = "多"
			} else if p.PositionAmt < 0 {
				direction = "空"
			}
		}
		lever := "-"
		if p.Leverage > 0 {
			lever = strconv.FormatFloat(p.Leverage.F(), 'f', -1, 64) + "x"
		}
		items = append(items, map[string]any{
			"品种":      SymbolName(p.Symbol),
			"标识":      p.Symbol,
			"方向":      direction,
			"数量":      strconv.FormatFloat(p.PositionAmt.F(), 'f', -1, 64),
			"开仓均价":    strconv.FormatFloat(p.EntryPrice.F(), 'f', -1, 64),
			"标记价":     strconv.FormatFloat(p.MarkPrice.F(), 'f', -1, 64),
			"未实现盈亏":   strconv.FormatFloat(p.UnRealizedProfit.F(), 'f', -1, 64),
			"收益率(%)":  convertor.ToString(stockdata.Round4(p.UplRatio())),
			"杠杆":      lever,
			"保证金模式":   binanceMarginTypeText(p.MarginType),
			"预估强平价":   strconv.FormatFloat(p.LiquidationPrice.F(), 'f', -1, 64),
			"名义价值(USDT)": strconv.FormatFloat(p.Notional.F(), 'f', -1, 64),
		})
	}
	table, err := binanceTable(items)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("\r\n ### 币安当前持仓 · %s（共 %d 条）：\r\n%s\r\n", envTag, len(items), table), nil
}

func handleGetBinancePositions(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	okxToolProgress(ctx, funcArguments, "查询币安持仓")
	res, err := BinancePositionsMarkdown(funcArguments)
	return okxAppendResult(ctx, funcArguments, res, err)
}

// ===== GetBinanceOrders =====

// BinanceOrdersMarkdown 生成币安订单 markdown（入参为工具 JSON 参数）。
// env 参数指定账户环境：sim=模拟盘 testnet（默认），live=实盘。
func BinanceOrdersMarkdown(funcArguments string) (string, error) {
	simulated, envTag := okxParseEnv(funcArguments)
	status := strings.ToLower(strings.TrimSpace(gjson.Get(funcArguments, "status").String()))
	if status == "" {
		status = "pending"
	}
	pending := status == "pending" || status == "live" || status == "待成交" || status == "当前"

	symbol := ""
	if raw := strings.TrimSpace(gjson.Get(funcArguments, "symbol").String()); raw != "" {
		resolved, bad := binanceResolveSymbolRaw(raw)
		if bad != "" {
			return fmt.Sprintf("%s：无法识别的币安合约标识（如 btc、BTCUSDT、bn:btcusdt）。", raw), nil
		}
		symbol = resolved
	}
	limit := int(gjson.Get(funcArguments, "limit").Int())
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}

	if binanceTradeGetCredentialsForEnv(simulated) == nil {
		return binanceEnvCredMissing(envTag), nil
	}
	var orders []BinanceOrder
	var err error
	if pending {
		orders, err = GetBinanceOpenOrdersForEnv(simulated)
		// 按合约过滤（openOrders 支持 symbol 参数，但已合并查询，此处本地过滤）
		if err == nil && symbol != "" {
			filtered := make([]BinanceOrder, 0, len(orders))
			for _, od := range orders {
				if strings.EqualFold(od.Symbol, symbol) {
					filtered = append(filtered, od)
				}
			}
			orders = filtered
		}
	} else {
		orders, err = GetBinanceHistoryOrdersForEnv(simulated, symbol, limit)
	}
	if err != nil {
		return binanceErrorMarkdown("订单（"+envTag+"）", err)
	}
	if len(orders) == 0 {
		return envTag + "账户未查询到" + mapOrderScope(pending) + "订单。", nil
	}

	items := make([]map[string]any, 0, len(orders))
	for _, od := range orders {
		items = append(items, map[string]any{
			"时间":   binanceMsToTime(od.UpdateTime),
			"品种":   SymbolName(od.Symbol),
			"标识":   od.Symbol,
			"方向":   binancePosSideText(od.PositionSide) + "·" + binanceSideText(od.Side),
			"类型":   binanceOrdTypeText(od.Type),
			"委托价":  trimNumStr(od.Price),
			"数量":   trimNumStr(od.OrigQty),
			"已成交":  trimNumStr(od.ExecutedQty),
			"成交均价": trimNumStr(od.AvgPrice),
			"状态":   binanceStateText(od.Status),
			"只减仓":  od.ReduceOnly,
			"订单号":  od.OrderId,
		})
	}
	table, err := binanceTable(items)
	if err != nil {
		return "", err
	}
	title := mapOrderScope(pending)
	return fmt.Sprintf("\r\n ### 币安 %s订单 · %s（共 %d 条）：\r\n%s\r\n", title, envTag, len(items), table), nil
}

func trimNumStr(s string) string {
	if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return s
}

func handleGetBinanceOrders(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	okxToolProgress(ctx, funcArguments, "查询币安订单")
	res, err := BinanceOrdersMarkdown(funcArguments)
	return okxAppendResult(ctx, funcArguments, res, err)
}

// ===== PlaceBinanceOrder =====

// BinancePlaceOrderMarkdown 执行下单并生成结果 markdown（入参为工具 JSON 参数）。
// env 参数指定交易环境：sim=模拟盘 testnet（默认，不动真实资金），live=实盘（真实资金，下单前必须与用户确认）。
func BinancePlaceOrderMarkdown(funcArguments string) (string, error) {
	simulated, envTag := okxParseEnv(funcArguments)
	symbolRaw := strings.TrimSpace(gjson.Get(funcArguments, "symbol").String())
	if symbolRaw == "" {
		return "参数 symbol 不能为空，请传入合约标识（如 btc、BTCUSDT、bn:btcusdt）。", nil
	}
	symbol, bad := binanceResolveSymbolRaw(symbolRaw)
	if bad != "" {
		return fmt.Sprintf("%s：无法识别的币安合约标识（如 btc、BTCUSDT、bn:btcusdt）。", symbolRaw), nil
	}

	side := strings.ToLower(strings.TrimSpace(gjson.Get(funcArguments, "side").String()))
	if side != "buy" && side != "sell" {
		return "参数 side 必须为 buy（买入/开多）或 sell（卖出/开空）。", nil
	}
	quantity := strings.TrimSpace(gjson.Get(funcArguments, "quantity").String())
	if quantity == "" {
		quantity = strings.TrimSpace(gjson.Get(funcArguments, "sz").String())
	}
	if quantity == "" {
		return "参数 quantity（下单数量）不能为空。注意：数量单位是基础币数量（如 BTCUSDT 的 0.01 即 0.01 BTC），不是张。", nil
	}

	req := &BinanceOrderRequest{
		Symbol:   symbol,
		Side:     side,
		Quantity: quantity,
		Type:     strings.ToLower(strings.TrimSpace(gjson.Get(funcArguments, "type").String())),
		Price:    strings.TrimSpace(gjson.Get(funcArguments, "price").String()),
	}
	if v := strings.TrimSpace(gjson.Get(funcArguments, "positionSide").String()); v != "" {
		req.PositionSide = strings.ToUpper(v)
	}
	if gjson.Get(funcArguments, "reduceOnly").Exists() {
		ro := gjson.Get(funcArguments, "reduceOnly").Bool()
		req.ReduceOnly = &ro
	}
	req.TpTriggerPx = strings.TrimSpace(gjson.Get(funcArguments, "tpTriggerPx").String())
	req.SlTriggerPx = strings.TrimSpace(gjson.Get(funcArguments, "slTriggerPx").String())
	if v := strings.TrimSpace(gjson.Get(funcArguments, "workingType").String()); v != "" {
		req.WorkingType = strings.ToUpper(v)
	}

	res, err := SubmitBinanceOrderEnv(simulated, req)
	if err != nil {
		return fmt.Sprintf("币安下单失败（%s，%s %s %s）：%v。"+
			"常见原因：%s环境未配置凭证、交易开关未开启、API Key 无合约交易权限、双向持仓账户未传 positionSide（LONG/SHORT）、数量或价格不符合规格（步进/最小下单量）、保证金不足。",
			envTag, symbol, binanceSideText(side), quantity, err, envTag), nil
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\r\n ### ✅ 币安下单成功（%s，订单号 %s）\r\n", envTag, res.OrderId))
	sb.WriteString(fmt.Sprintf("- 合约：%s（%s）\r\n", SymbolName(symbol), symbol))
	sb.WriteString(fmt.Sprintf("- 方向：%s\r\n", binanceSideText(side)))
	if req.PositionSide != "" {
		sb.WriteString(fmt.Sprintf("- 持仓方向：%s\r\n", binancePosSideText(req.PositionSide)))
	}
	sb.WriteString(fmt.Sprintf("- 类型：%s\r\n", binanceOrdTypeText(req.Type)))
	sb.WriteString(fmt.Sprintf("- 数量：%s（基础币数量）\r\n", quantity))
	if req.Price != "" {
		sb.WriteString(fmt.Sprintf("- 委托价：%s\r\n", req.Price))
	}
	if envTag == "实盘" {
		sb.WriteString("- ⚠️ 本次下单使用**实盘真实资金**\r\n")
	}
	if res.TpOrderId != "" {
		sb.WriteString(fmt.Sprintf("- 止盈条件单：%s（触发后市价全平）\r\n", res.TpOrderId))
	}
	if res.SlOrderId != "" {
		sb.WriteString(fmt.Sprintf("- 止损条件单：%s（触发后市价全平）\r\n", res.SlOrderId))
	}
	if res.Warning != "" {
		sb.WriteString(fmt.Sprintf("- ⚠️ %s\r\n", res.Warning))
	}
	if req.ReduceOnly != nil && *req.ReduceOnly {
		sb.WriteString("- 只减仓：是\r\n")
	}
	sb.WriteString("\r\n可调用 GetBinanceOrders（status=pending）查看委托，或 GetBinancePositions 查看持仓。\r\n")
	return sb.String(), nil
}

func handlePlaceBinanceOrder(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	okxToolProgress(ctx, funcArguments, "币安下单")
	res, err := BinancePlaceOrderMarkdown(funcArguments)
	return okxAppendResult(ctx, funcArguments, res, err)
}

// ===== CancelBinanceOrder =====

// BinanceCancelOrderMarkdown 执行撤单并生成结果 markdown（入参为工具 JSON 参数）。
// env 参数指定交易环境：sim=模拟盘 testnet（默认），live=实盘。
func BinanceCancelOrderMarkdown(funcArguments string) (string, error) {
	simulated, envTag := okxParseEnv(funcArguments)
	symbolRaw := strings.TrimSpace(gjson.Get(funcArguments, "symbol").String())
	orderId := strings.TrimSpace(gjson.Get(funcArguments, "orderId").String())
	if symbolRaw == "" || orderId == "" {
		return "撤单需要 symbol 与 orderId 两个参数。可先调用 GetBinanceOrders（status=pending）获取待成交订单号。", nil
	}
	symbol, bad := binanceResolveSymbolRaw(symbolRaw)
	if bad != "" {
		return fmt.Sprintf("%s：无法识别的币安合约标识。", symbolRaw), nil
	}

	res, err := CancelBinanceOrderEnv(simulated, symbol, orderId)
	if err != nil {
		return fmt.Sprintf("币安撤单失败（%s，symbol=%s orderId=%s）：%v。常见原因：%s环境未配置凭证、交易开关未开启、订单已成交/已撤销、API Key 无效。",
			envTag, symbol, orderId, err, envTag), nil
	}
	return fmt.Sprintf("\r\n ### ✅ 币安撤单请求已提交（%s）\r\n- 合约：%s\r\n- 订单号：%s\r\n\r\n可调用 GetBinanceOrders（status=history）确认最终状态。\r\n",
		envTag, SymbolName(symbol), res.OrderId), nil
}

func handleCancelBinanceOrder(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	okxToolProgress(ctx, funcArguments, "币安撤单")
	res, err := BinanceCancelOrderMarkdown(funcArguments)
	return okxAppendResult(ctx, funcArguments, res, err)
}
