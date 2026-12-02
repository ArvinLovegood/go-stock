package data

import (
	"fmt"
	"strings"

	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/logger"
)

// 通达信（tdx）域反向钩子（依赖倒置桥），模式同 OKXHooks（见 okx_bridge.go）。
//
// 通达信行情 / ICFQS / 异动统计逻辑已拆至子包 backend/data/tdx（package tdx），依赖方向为 tdx → data。
// data 包不得反向 import tdx（会成环），因此 data 内部对通达信数据的调用（K 线降级链、全市场列表扫描、
// F10 / 资金流向等留存工具处理函数）通过本钩子表注入，由 tdx 包在 init() 注册。
//
// 未注册时（tdx 子包未被链接，例如单独运行 data 包测试）各入口返回与 API 失败时相同的空结果并记录日志，不 panic。

// TdxHookSet tdx 子包注入的回调集合；签名只使用 data 包可见的类型。
type TdxHookSet struct {
	GetKLineData            func(stockCode, klt string, limit int, adjustFlag ...string) *[]KLineData
	GetKLineDataBefore      func(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]KLineData
	GetMACKLineData         func(stockCode, klt string, limit int, adjustFlag ...string) *[]KLineData
	GetMACKLineDataBefore   func(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]KLineData
	GetAllStockList         func() *[]TdxStockBasic
	GetF10Data              func(stockCode string) *TdxCompanyInfoBundle
	GetF10CategoryList      func(stockCode string) *[]TdxCompanyCategory
	GetF10CategoryContent   func(stockCode, categoryName string) *TdxCompanyInfoSection
	GetFinanceInfo          func(stockCode string) *TdxFinanceInfo
	GetXDXRInfo             func(stockCode string) *[]TdxXDXRItem
	GetMACSymbolBelongBoard func(stockCode string) *[]MACBelongBoardItem
	GetMACCapitalFlow       func(stockCode string) *MACCapitalFlowData
}

// TdxHooks 全局钩子表；tdx 包 init() 写入，data 侧只读。
var TdxHooks = &TdxHookSet{}

func tdxHookMissing(name string) {
	logger.SugaredLogger.Warnf("tdx 子包未链接（钩子 %s 未注册），返回空结果", name)
}

func (h *TdxHookSet) getKLineData(stockCode, klt string, limit int, adjustFlag ...string) *[]KLineData {
	if h.GetKLineData == nil {
		tdxHookMissing("GetKLineData")
		return &[]KLineData{}
	}
	return h.GetKLineData(stockCode, klt, limit, adjustFlag...)
}

func (h *TdxHookSet) getKLineDataBefore(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]KLineData {
	if h.GetKLineDataBefore == nil {
		tdxHookMissing("GetKLineDataBefore")
		return &[]KLineData{}
	}
	return h.GetKLineDataBefore(stockCode, klt, limit, end, adjustFlag...)
}

func (h *TdxHookSet) getMACKLineData(stockCode, klt string, limit int, adjustFlag ...string) *[]KLineData {
	if h.GetMACKLineData == nil {
		tdxHookMissing("GetMACKLineData")
		return &[]KLineData{}
	}
	return h.GetMACKLineData(stockCode, klt, limit, adjustFlag...)
}

func (h *TdxHookSet) getMACKLineDataBefore(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]KLineData {
	if h.GetMACKLineDataBefore == nil {
		tdxHookMissing("GetMACKLineDataBefore")
		return &[]KLineData{}
	}
	return h.GetMACKLineDataBefore(stockCode, klt, limit, end, adjustFlag...)
}

func (h *TdxHookSet) getAllStockList() *[]TdxStockBasic {
	if h.GetAllStockList == nil {
		tdxHookMissing("GetAllStockList")
		return &[]TdxStockBasic{}
	}
	return h.GetAllStockList()
}

func (h *TdxHookSet) getF10Data(stockCode string) *TdxCompanyInfoBundle {
	if h.GetF10Data == nil {
		tdxHookMissing("GetF10Data")
		return &TdxCompanyInfoBundle{}
	}
	return h.GetF10Data(stockCode)
}

func (h *TdxHookSet) getF10CategoryList(stockCode string) *[]TdxCompanyCategory {
	if h.GetF10CategoryList == nil {
		tdxHookMissing("GetF10CategoryList")
		return &[]TdxCompanyCategory{}
	}
	return h.GetF10CategoryList(stockCode)
}

func (h *TdxHookSet) getF10CategoryContent(stockCode, categoryName string) *TdxCompanyInfoSection {
	if h.GetF10CategoryContent == nil {
		tdxHookMissing("GetF10CategoryContent")
		return &TdxCompanyInfoSection{}
	}
	return h.GetF10CategoryContent(stockCode, categoryName)
}

func (h *TdxHookSet) getFinanceInfo(stockCode string) *TdxFinanceInfo {
	if h.GetFinanceInfo == nil {
		tdxHookMissing("GetFinanceInfo")
		return nil
	}
	return h.GetFinanceInfo(stockCode)
}

func (h *TdxHookSet) getXDXRInfo(stockCode string) *[]TdxXDXRItem {
	if h.GetXDXRInfo == nil {
		tdxHookMissing("GetXDXRInfo")
		return &[]TdxXDXRItem{}
	}
	return h.GetXDXRInfo(stockCode)
}

func (h *TdxHookSet) getMACSymbolBelongBoard(stockCode string) *[]MACBelongBoardItem {
	if h.GetMACSymbolBelongBoard == nil {
		tdxHookMissing("GetMACSymbolBelongBoard")
		return &[]MACBelongBoardItem{}
	}
	return h.GetMACSymbolBelongBoard(stockCode)
}

func (h *TdxHookSet) getMACCapitalFlow(stockCode string) *MACCapitalFlowData {
	if h.GetMACCapitalFlow == nil {
		tdxHookMissing("GetMACCapitalFlow")
		return nil
	}
	return h.GetMACCapitalFlow(stockCode)
}

// ---- 供 tdx 子包使用的包内函数导出包装（模式同 subpackage_bridge.go；放在本域自己的文件里，便于多域并行拆分）----

// SendToolCallLog 向前端推送一次工具调用日志（包内实现见 sendToolCallLog）。
func SendToolCallLog(ctx *toolkit.ToolContext, toolName, args string) {
	sendToolCallLog(ctx, toolName, args)
}

// ParallelStockToolSections 多只股票并行执行 fn 并按原顺序拼接非空片段（包内实现见 parallelStockToolSections）。
func ParallelStockToolSections(codes []string, fn func(code string) string) string {
	return parallelStockToolSections(codes, fn)
}

// ParseStockCodesFromToolArgs 解析工具参数中的股票代码（包内实现见 parseStockCodesFromToolArgs）。
func ParseStockCodesFromToolArgs(funcArguments string, singleKey string) []string {
	return parseStockCodesFromToolArgs(funcArguments, singleKey)
}

// AdjustFlagFromVariadic 从 variadic 参数中提取第一个复权标识（包内实现见 adjustFlagFromVariadic）。
func AdjustFlagFromVariadic(adjustFlag ...string) string {
	return adjustFlagFromVariadic(adjustFlag...)
}

// KlineCutoffKey 把 K 线 day 字段或 end 参数归一为可比较的时间键（包内实现见 klineCutoffKey）。
func KlineCutoffKey(v string) string {
	return klineCutoffKey(v)
}

// ---- K 线通用小工具（原样迁入自 tdx_kline_api.go）----
// 以下两个纯函数并非通达信专有：klineCutoffKey 同时被 Yahoo 日线（yahoo_finance_api.go）与通达信分页使用，
// adjustFlagFromVariadic 同时被 K 线降级链 FetchKLineWithFallback 与通达信使用，属于多数据源共用的 K 线基础设施，
// 故留在 data 包；tdx 子包经上面的导出包装调用。

// adjustFlagFromVariadic 从 variadic 参数中提取第一个复权标识，未提供时返回空串。
func adjustFlagFromVariadic(adjustFlag ...string) string {
	if len(adjustFlag) > 0 {
		return adjustFlag[0]
	}
	return ""
}

// klineCutoffKey 把 K 线 day 字段或 end 参数归一为可比较的 "YYYY-MM-DD HH:MM" 键（无法识别返回空串）。
// 同时支持：
//   - MAC/东财 day 字段：2026-10-27、2026-10-27 14:35（MAC 分钟线到分钟精度）
//   - 东财 end 参数：20261027（8 位）、20261027143500（14 位）
func klineCutoffKey(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return ""
	}
	// 形态一：已带分隔符的日期/时间
	if len(s) >= 10 && s[4] == '-' && s[7] == '-' {
		date := s[:10]
		if len(s) >= 16 && (s[10] == ' ' || s[10] == 'T') {
			return date + " " + s[11:16]
		}
		return date + " 00:00"
	}
	// 形态二：紧凑数字
	digits := make([]byte, 0, 14)
	for i := 0; i < len(s) && len(digits) < 14; i++ {
		if s[i] >= '0' && s[i] <= '9' {
			digits = append(digits, s[i])
		}
	}
	switch len(digits) {
	case 8:
		return fmt.Sprintf("%s-%s-%s 00:00", digits[0:4], digits[4:6], digits[6:8])
	case 14:
		return fmt.Sprintf("%s-%s-%s %s:%s", digits[0:4], digits[4:6], digits[6:8], digits[8:10], digits[10:12])
	}
	return ""
}
