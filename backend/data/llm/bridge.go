package llm

import (
	stockdata "go-stock/backend/data"
)

// LLM 域（backend/data/llm，package llm）与 data 包之间的桥接，依赖方向为 llm → data。
//
// OpenAi 类型及其方法必须留在 data 包（Go 不允许在类型所属包之外声明方法，且 tools 子包的
// ToolHandler 签名引用 *data.OpenAi），因此 OpenAi 的流式方法在 data 侧只保留薄转发，
// 实现在本包，通过 data.LlmHooks 注入（见 data/llm_bridge.go）。
// 本包对 news / eastmoney / futures 子包数据的调用为直接 import 对应子包，不经 data 侧钩子表。

func init() {
	stockdata.LlmHooks.NewChatStream = NewChatStream
	stockdata.LlmHooks.NewSummaryStockNewsStream = NewSummaryStockNewsStream
	stockdata.LlmHooks.NewSummaryStockNewsStreamWithTools = NewSummaryStockNewsStreamWithTools
	stockdata.LlmHooks.GetFinancialReportsByXUEQIU = GetFinancialReportsByXUEQIU
}
