package data

// 子包拆分后仍需留在 data 包的股票 / 合约域桥接残留。
//
// 依赖方向：子包 → data；data 不得 import 业务子包（否则形成循环）。本文件只保留仍必须定义在 data 包内的内容：
//   - StockBinance* / StockBitget*：币安 / Bitget 合约行情经 BinanceHooks（见 binance_bridge.go）的导出入口。
//     stock 子包需要这些数据，但 stock 不能 import futures（futures → tools → stock 会成环），故经钩子表注入，
//     此处提供带 nil 保护的导出包装。
//   - JSONToMarkdownTable：被 data 留存代码（llm_bridge.go / tools_bridge.go）调用，同时被 tools / llm / futures 子包
//     及 backend/agent/tools 复用，故留在 data。
// 股票行情爬虫（SearchStockPriceInfo / SearchStockInfo）已迁至 llm 子包（唯一调用方），GB18030ToUTF8 已下沉至 textutil 子包。

import (
	"encoding/json"
	"fmt"
)

// ---- 币安 / Bitget 合约行情（经 BinanceHooks）----

// StockBinanceRealtimeStockInfo 币安合约实时行情（经 BinanceHooks）。
func StockBinanceRealtimeStockInfo(code string) *StockInfo {
	return BinanceHooks.binanceRealtimeStockInfo(code)
}

// StockBitgetRealtimeStockInfo bitget 合约实时行情（经 BinanceHooks）。
func StockBitgetRealtimeStockInfo(code string) *StockInfo {
	return BinanceHooks.bitgetRealtimeStockInfo(code)
}

// StockBinanceMinutePriceData 币安合约分时数据（经 BinanceHooks）。
func StockBinanceMinutePriceData(code string) *[]MinuteData {
	return BinanceHooks.binanceMinutePriceData(code)
}

// StockBitgetMinutePriceData bitget 合约分时数据（经 BinanceHooks）。
func StockBitgetMinutePriceData(code string) *[]MinuteData {
	return BinanceHooks.bitgetMinutePriceData(code)
}

// ---- 留在 data 的共享辅助 ----

// JSONToMarkdownTable 将JSON数据转换为Markdown表格
func JSONToMarkdownTable(jsonData []byte) (string, error) {
	var data []map[string]interface{}
	err := json.Unmarshal(jsonData, &data)
	if err != nil {
		return "", err
	}

	if len(data) == 0 {
		return "", nil
	}

	// 获取表头
	headers := []string{}
	for key := range data[0] {
		headers = append(headers, key)
	}

	// 构建表头行
	headerRow := "|"
	for _, header := range headers {
		headerRow += fmt.Sprintf(" %s |", header)
	}
	headerRow += "\n"

	// 构建分隔行
	separatorRow := "|"
	for range headers {
		separatorRow += " --- |"
	}
	separatorRow += "\n"

	// 构建数据行
	bodyRows := ""
	for _, rowData := range data {
		bodyRow := "|"
		for _, header := range headers {
			value := rowData[header]
			bodyRow += fmt.Sprintf(" %v |", value)
		}
		bodyRows += bodyRow + "\n"
	}

	return headerRow + separatorRow + bodyRows, nil
}
