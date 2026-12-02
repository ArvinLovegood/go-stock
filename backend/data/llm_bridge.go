package data

import (
	"context"
	"encoding/json"

	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/logger"

	"github.com/duke-git/lancet/v2/convertor"
)

// LLM 域反向钩子（依赖倒置桥），模式同 OKXHooks（见 okx_bridge.go）。
//
// OpenAI 直连聊天客户端与 MCP 客户端/服务端逻辑已拆至子包 backend/data/llm（package llm），
// 依赖方向为 llm → data。data 包不得反向 import llm（会成环）。
// OpenAi 类型必须留在 data 包：Go 不允许在类型所属包之外声明方法，且 tools 子包（llm 依赖它）的
// ToolHandler 签名引用 *data.OpenAi。因此：
//   - OpenAi 类型、访问器与薄转发方法保留在 data 包（见 llm_models.go）；
//   - 流式对话的实现在 llm 包，data 侧通过本钩子表注入，由 llm 包在 init() 注册；
//   - NewOpenAiWithContext 供 llm 子包构造带会话上下文（未导出字段 ctx）的 OpenAi。
//
// 未注册时（llm 子包未被链接，例如单独运行 data 包测试）各入口返回零值并记录日志，不 panic。

// LlmHookSet llm 子包注入的回调集合；签名只使用 data 包可见的类型。
type LlmHookSet struct {
	NewChatStream                      func(o *OpenAi, stock, stockCode, userQuestion string, sysPromptId *int, tools []toolkit.Tool, thinking bool) <-chan map[string]any
	NewSummaryStockNewsStream          func(o *OpenAi, userQuestion string, sysPromptId *int, think bool, history []map[string]interface{}, images []string) <-chan map[string]any
	NewSummaryStockNewsStreamWithTools func(o *OpenAi, userQuestion string, sysPromptId *int, tools []toolkit.Tool, thinking bool, history []map[string]interface{}, images []string) <-chan map[string]any
	GetFinancialReportsByXUEQIU        func(stockCode string, crawlTimeOut int64) *[]string
}

// LlmHooks 全局钩子表；llm 包 init() 写入，data 侧只读。
var LlmHooks = &LlmHookSet{}

func llmHookMissing(name string) {
	logger.SugaredLogger.Warnf("llm 子包未链接（钩子 %s 未注册），返回空结果", name)
}

func (h *LlmHookSet) newChatStream(o *OpenAi, stock, stockCode, userQuestion string, sysPromptId *int, tools []toolkit.Tool, thinking bool) <-chan map[string]any {
	if h.NewChatStream == nil {
		llmHookMissing("NewChatStream")
		return nil
	}
	return h.NewChatStream(o, stock, stockCode, userQuestion, sysPromptId, tools, thinking)
}

func (h *LlmHookSet) newSummaryStockNewsStream(o *OpenAi, userQuestion string, sysPromptId *int, think bool, history []map[string]interface{}, images []string) <-chan map[string]any {
	if h.NewSummaryStockNewsStream == nil {
		llmHookMissing("NewSummaryStockNewsStream")
		return nil
	}
	return h.NewSummaryStockNewsStream(o, userQuestion, sysPromptId, think, history, images)
}

func (h *LlmHookSet) newSummaryStockNewsStreamWithTools(o *OpenAi, userQuestion string, sysPromptId *int, tools []toolkit.Tool, thinking bool, history []map[string]interface{}, images []string) <-chan map[string]any {
	if h.NewSummaryStockNewsStreamWithTools == nil {
		llmHookMissing("NewSummaryStockNewsStreamWithTools")
		return nil
	}
	return h.NewSummaryStockNewsStreamWithTools(o, userQuestion, sysPromptId, tools, thinking, history, images)
}

func (h *LlmHookSet) getFinancialReportsByXUEQIU(stockCode string, crawlTimeOut int64) *[]string {
	if h.GetFinancialReportsByXUEQIU == nil {
		llmHookMissing("GetFinancialReportsByXUEQIU")
		return nil
	}
	return h.GetFinancialReportsByXUEQIU(stockCode, crawlTimeOut)
}

// NewOpenAiWithContext 构造带会话上下文的 OpenAi。
// ctx 为未导出字段，供 llm 子包（NewDeepSeekOpenAi 等）构造 OpenAi 时使用。
func NewOpenAiWithContext(ctx context.Context) *OpenAi {
	return &OpenAi{ctx: ctx}
}

// thsResultToMarkdown 保留在 data 包（tools 子包经 tools_bridge.go 的 ThsResultToMarkdown 转发调用；
// 原定义于 openai_tools.go，该文件已迁至 llm 子包，而 llm 依赖 tools，不能由 tools 反向引用）。
// thsResultToMarkdown 将通联/同花顺搜索结果统一转换为 markdown 表格
func thsResultToMarkdown(res map[string]any, title string) string {
	if convertor.ToString(res["code"]) != "100" {
		return "无符合条件的数据"
	}

	resData, ok := res["data"].(map[string]any)
	if !ok {
		return "无符合条件的数据"
	}
	result, ok := resData["result"].(map[string]any)
	if !ok {
		return "无符合条件的数据"
	}

	dataList, ok := result["dataList"].([]any)
	if !ok {
		return "无符合条件的数据"
	}
	columns, ok := result["columns"].([]any)
	if !ok {
		return "无符合条件的数据"
	}

	headers := map[string]string{}
	for _, v := range columns {
		d := v.(map[string]any)
		colTitle := convertor.ToString(d["title"])
		if dm := convertor.ToString(d["dateMsg"]); dm != "" {
			colTitle += "[" + dm + "]"
		}
		if u := convertor.ToString(d["unit"]); u != "" {
			colTitle += "(" + u + ")"
		}
		headers[d["key"].(string)] = colTitle
	}

	table := &[]map[string]any{}
	for _, v := range dataList {
		d := v.(map[string]any)
		row := map[string]any{}
		for key, colTitle := range headers {
			row[colTitle] = convertor.ToString(d[key])
		}
		*table = append(*table, row)
	}

	jsonData, _ := json.Marshal(*table)
	markdownTable, _ := JSONToMarkdownTable(jsonData)
	return "\r\n### " + title + "：\r\n" + markdownTable + "\r\n"
}
