package tools

import (
	stockdata "go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
	"strings"

	"github.com/samber/lo"
)

// ToolHandler 统一的工具处理函数签名
type ToolHandler func(o *stockdata.OpenAi, args string, ctx *toolkit.ToolContext) error

var toolHandlers = map[string]ToolHandler{}

// RegisterToolHandler 注册一个工具处理函数
func RegisterToolHandler(name string, handler ToolHandler) {
	toolHandlers[name] = handler
}

// LookupToolHandler 按工具名查找已注册的处理函数（供 llm 子包的 OpenAI 直连工具调用循环使用）。
func LookupToolHandler(name string) (ToolHandler, bool) {
	h, ok := toolHandlers[name]
	return h, ok
}

// UnregisterToolHandler 注销一个工具处理函数（供 llm 子包的测试清理 mock 工具使用）。
func UnregisterToolHandler(name string) {
	delete(toolHandlers, name)
}

// toolRequiredKey 工具名与所需 API Key 类型的映射
// key 为工具名，value 为所需的 API Key 类型标识
var toolRequiredKey = map[string]string{
	// IwencaiApiKey 依赖的工具（同花顺问财）
	"QueryIwencai":          "IwencaiApiKey",
	"QueryInsResearch":      "IwencaiApiKey",
	"QueryZhishu":           "IwencaiApiKey",
	"QueryEvent":            "IwencaiApiKey",
	"SelectAStock":          "IwencaiApiKey",
	"QueryMacro":            "IwencaiApiKey",
	"SelectSector":          "IwencaiApiKey",
	"QueryBasicInfo":        "IwencaiApiKey",
	"QueryFinance":          "IwencaiApiKey",
	"QueryIndustry":         "IwencaiApiKey",
	"QueryFutures":          "IwencaiApiKey",
	"SelectETF":             "IwencaiApiKey",
	"QueryManagement":       "IwencaiApiKey",
	"QueryStockConnect":     "IwencaiApiKey",
	"SelectFundManager":     "IwencaiApiKey",
	"SelectConvertibleBond": "IwencaiApiKey",
	"SelectFundCompany":     "IwencaiApiKey",
	"SelectFund":            "IwencaiApiKey",
	"SelectFuturesOption":   "IwencaiApiKey",
	"SelectHKStock":         "IwencaiApiKey",
	"SelectUSStock":         "IwencaiApiKey",
	"QueryFundFinance":      "IwencaiApiKey",
	"QueryBusinessData":     "IwencaiApiKey",

	// EmApiKey 依赖的工具（东方财富妙想）
	"StockEarningsReview":       "EmApiKey",
	"FinancialQA":               "EmApiKey",
	"IndustryResearch":          "EmApiKey",
	"TrackingReport":            "EmApiKey",
	"FinanceDataQuery":          "EmApiKey",
	"FinanceSearch":             "EmApiKey",
	"ComparableCompanyAnalysis": "EmApiKey",
	"HotspotDiscovery":          "EmApiKey",

	// QgqpBId 依赖的工具（东财用户标识，SearchStock系列）
	"SearchStockByIndicators": "QgqpBId",
	"SearchBk":                "QgqpBId",
	"SearchETF":               "QgqpBId",

	// DingRobot+DingPushEnable 依赖的工具（钉钉推送）
	"SendDingDingMessage": "DingRobot",
	"SendToDingDing":      "DingRobot",

	// FeishuRobot+FeishuPushEnable 依赖的工具（飞书推送）
	"SendFeishuMessage": "FeishuRobot",
	"SendToFeishu":      "FeishuRobot",

	// OKXApiKey 依赖的工具（OKX 交易，查询与下单撤单均需凭证）
	"GetOKXAccount":   "OKXApiKey",
	"GetOKXPositions": "OKXApiKey",
	"GetOKXOrders":    "OKXApiKey",
	"PlaceOKXOrder":   "OKXApiKey",
	"CancelOKXOrder":  "OKXApiKey",

	// BinanceTradeCredential 依赖的工具（币安合约交易；实盘或 testnet 任一凭证配置即视为可用）
	"GetBinanceAccount":   "BinanceTradeCredential",
	"GetBinancePositions": "BinanceTradeCredential",
	"GetBinanceOrders":    "BinanceTradeCredential",
	"PlaceBinanceOrder":   "BinanceTradeCredential",
	"CancelBinanceOrder":  "BinanceTradeCredential",
}

// isApiKeyConfigured 检查指定类型的 API Key 是否已配置
func isApiKeyConfigured(keyType string) bool {
	config := stockdata.GetSettingConfig()
	if config == nil || config.Settings == nil {
		return false
	}
	switch keyType {
	case "IwencaiApiKey":
		return strings.TrimSpace(config.IwencaiApiKey) != ""
	case "EmApiKey":
		return strings.TrimSpace(config.EmApiKey) != ""
	case "QgqpBId":
		return strings.TrimSpace(config.QgqpBId) != ""
	case "DingRobot":
		return config.DingPushEnable && strings.TrimSpace(config.DingRobot) != ""
	case "FeishuRobot":
		return config.FeishuPushEnable && strings.TrimSpace(config.FeishuRobot) != ""
	case "OKXApiKey":
		return strings.TrimSpace(config.OKXApiKey) != ""
	case "BinanceTradeCredential":
		return strings.TrimSpace(config.BinanceApiKey) != "" || strings.TrimSpace(config.BinanceTestApiKey) != ""
	}
	return true
}

// FilterToolsByApiKey 过滤掉未配置 API Key 的工具 Schema（用于 OpenAI 直连模式）
func FilterToolsByApiKey(tools []toolkit.Tool) []toolkit.Tool {
	return lo.Filter(tools, func(t toolkit.Tool, _ int) bool {
		requiredKey, exists := toolRequiredKey[t.Function.Name]
		if !exists {
			return true // 无 Key 要求的工具保留
		}
		return isApiKeyConfigured(requiredKey)
	})
}

// tempDisabledToolNames 临时屏蔽的慢工具名单。
// 背景：这些工具依赖的外部接口或库内查询响应较慢，AI 总结场景下串行调用会显著拉长等待时间。
// 恢复方式：删除对应行（或整体清空）即可，无需改动其它代码。
var tempDisabledToolNames = map[string]bool{
	"GetBkFundFlowRank":        true,
	"GetUplimitLadder":         true,
	"GetUplimitHotPlates":      true,
	"GetUplimitHotStocks":      true,
	"GetUplimitExplodedStocks": true,
}

// FilterTempDisabledTools 过滤掉临时屏蔽的慢工具，返回新切片，不修改入参
func FilterTempDisabledTools(tools []toolkit.Tool) []toolkit.Tool {
	return lo.Filter(tools, func(t toolkit.Tool, _ int) bool {
		return !tempDisabledToolNames[t.Function.Name]
	})
}

// IsToolKeyConfigured 检查单个工具所需的 API Key 是否已配置（用于 Eino Agent 模式）
func IsToolKeyConfigured(toolName string) bool {
	requiredKey, exists := toolRequiredKey[toolName]
	if !exists {
		return true
	}
	return isApiKeyConfigured(requiredKey)
}

// ExtractSystemPrompt 从消息列表中提取第一条 system 角色的消息内容，
// 用于在工具调用时关联保存推荐记录所使用的系统提示词。
func ExtractSystemPrompt(messages *[]map[string]any) string {
	if messages == nil {
		return ""
	}
	for _, m := range *messages {
		role, _ := m["role"].(string)
		if role != "system" {
			continue
		}
		if c, ok := m["content"].(string); ok && c != "" {
			return c
		}
	}
	return ""
}
