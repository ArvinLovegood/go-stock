package data

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/tidwall/gjson"

	toolkit "go-stock/backend/data/toolkit"
)

// OpenAI 直连模式 AI 工具域（backend/data/tools，package tools）的桥接文件。
//
// 工具 Schema（Tools / ToolsForQuestion）、工具处理函数注册表（RegisterToolHandler）及各 tool_*.go 处理函数
// 已拆至子包 backend/data/tools，依赖方向为 tools → data；data 包不得反向 import tools（会成环）。
//   - tools 子包无法调用 data 的未导出符号：本文件提供导出转发（模式同 subpackage_bridge.go / tdx_bridge.go）。
//   - 工具处理函数对 news / eastmoney / fund / kline / signal 子包的调用为直接 import 对应子包；
//     仅 tdx 域因 tools → tdx 会成环（tdx 依赖 tools 注册工具处理器），仍经 TdxHooks 钩子表调用，
//     并以「钩子表名 + 未导出方法名首字母大写」命名的导出函数转发，行为与包内调用完全一致（未注册时告警并返回零值，不 panic）。

// ---- 原定义在 tool_agent_extra.go / tool_stock_codes_parallel.go、同时被 data 留存代码使用的通用辅助 ----
// tdx_bridge.go 的导出包装 SendToolCallLog / ParallelStockToolSections / ParseStockCodesFromToolArgs 依赖这些未导出实现，
// 故实现保留在 data 包；tools 子包经 tdx_bridge.go 既有的导出包装调用。

// toolStockParallelWorkers 多只股票并行查询时的并发上限，避免对外部接口造成过大压力。
const toolStockParallelWorkers = 3

func dedupeStockCodesKeepOrder(codes []string) []string {
	seen := make(map[string]struct{}, len(codes))
	out := make([]string, 0, len(codes))
	for _, c := range codes {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		if _, ok := seen[c]; ok {
			continue
		}
		seen[c] = struct{}{}
		out = append(out, c)
	}
	return out
}

// parseStockCodesFromToolArgs 解析工具参数中的股票代码：
// 优先使用 stockCodes 数组；否则将 singleKey 对应字段按英文逗号拆分为多只。
// 若两者都有内容，合并后按出现顺序去重。
func parseStockCodesFromToolArgs(funcArguments string, singleKey string) []string {
	root := gjson.Parse(funcArguments)
	var raw []string
	if arr := root.Get("stockCodes"); arr.IsArray() {
		for _, item := range arr.Array() {
			s := strings.TrimSpace(item.String())
			if s != "" {
				raw = append(raw, s)
			}
		}
	}
	single := strings.TrimSpace(root.Get(singleKey).String())
	if single != "" {
		for _, p := range strings.Split(single, ",") {
			p = strings.TrimSpace(p)
			if p != "" {
				raw = append(raw, p)
			}
		}
	}
	return dedupeStockCodesKeepOrder(raw)
}

// parallelStockToolSections 对多只股票并行执行 fn，按 codes 原始顺序拼接非空结果。
func parallelStockToolSections(codes []string, fn func(code string) string) string {
	n := len(codes)
	if n == 0 {
		return ""
	}
	if n == 1 {
		return fn(codes[0])
	}
	results := make([]string, n)
	w := toolStockParallelWorkers
	if w > n {
		w = n
	}
	sem := make(chan struct{}, w)
	var wg sync.WaitGroup
	for i := range codes {
		i, code := i, codes[i]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			results[i] = fn(code)
		}()
	}
	wg.Wait()
	var b strings.Builder
	for _, s := range results {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\r\n\r\n")
		}
		b.WriteString(s)
	}
	return b.String()
}

func sendToolCallLog(ctx *toolkit.ToolContext, toolName, args string) {
	ctx.Ch <- map[string]any{
		"code":              1,
		"question":          ctx.Question,
		"chatId":            ctx.StreamResponseID,
		"model":             ctx.Model,
		"reasoning_content": fmt.Sprintf("\r\n```\r\n🔧 调用工具：%s\n参数：%s\r\n```\r\n", toolName, args),
		"time":              time.Now().Format(time.DateTime),
	}
}

// ---- 供 tools 子包使用的包内函数导出包装 ----

// ThsResultToMarkdown 将通联/同花顺搜索结果统一转换为 markdown 表格，供 tools 子包使用。
// 唯一调用方为 tools 子包的 SearchBk / SearchETF / SearchStockByIndicators 处理函数；原实现位于 openai_tools.go，
// 随 llm 拆分后 llm 包内已无调用方，故实现迁入本文件（data 对 tools 与 llm 均可见，避免 tools → llm 的反向依赖）。
func ThsResultToMarkdown(res map[string]any, title string) string {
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

// ---- TdxHooks nil 保护包装的导出转发（供 tools 子包调用；tools → tdx 会成环，故 tdx 域仍经钩子表）----

// TdxHooksGetF10Data 通达信 F10 公司资料（经 TdxHooks 转发，包内实现见 TdxHooks.getF10Data）。
func TdxHooksGetF10Data(stockCode string) *TdxCompanyInfoBundle {
	return TdxHooks.getF10Data(stockCode)
}

// TdxHooksGetF10CategoryList 通达信 F10 分类列表（经 TdxHooks 转发，包内实现见 TdxHooks.getF10CategoryList）。
func TdxHooksGetF10CategoryList(stockCode string) *[]TdxCompanyCategory {
	return TdxHooks.getF10CategoryList(stockCode)
}

// TdxHooksGetF10CategoryContent 通达信 F10 分类内容（经 TdxHooks 转发，包内实现见 TdxHooks.getF10CategoryContent）。
func TdxHooksGetF10CategoryContent(stockCode, categoryName string) *TdxCompanyInfoSection {
	return TdxHooks.getF10CategoryContent(stockCode, categoryName)
}

// TdxHooksGetFinanceInfo 通达信财务信息（经 TdxHooks 转发，包内实现见 TdxHooks.getFinanceInfo）。
func TdxHooksGetFinanceInfo(stockCode string) *TdxFinanceInfo {
	return TdxHooks.getFinanceInfo(stockCode)
}

// TdxHooksGetXDXRInfo 通达信除权除息信息（经 TdxHooks 转发，包内实现见 TdxHooks.getXDXRInfo）。
func TdxHooksGetXDXRInfo(stockCode string) *[]TdxXDXRItem {
	return TdxHooks.getXDXRInfo(stockCode)
}

// TdxHooksGetMACSymbolBelongBoard MAC 标的所属板块（经 TdxHooks 转发，包内实现见 TdxHooks.getMACSymbolBelongBoard）。
func TdxHooksGetMACSymbolBelongBoard(stockCode string) *[]MACBelongBoardItem {
	return TdxHooks.getMACSymbolBelongBoard(stockCode)
}

// TdxHooksGetMACCapitalFlow MAC 资金流向（经 TdxHooks 转发，包内实现见 TdxHooks.getMACCapitalFlow）。
func TdxHooksGetMACCapitalFlow(stockCode string) *MACCapitalFlowData {
	return TdxHooks.getMACCapitalFlow(stockCode)
}
