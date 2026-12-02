package tdx

import (
	stockdata "go-stock/backend/data"
)

// init 向 data 包注册通达信域钩子（钩子表定义见 data/tdx_bridge.go）。
//
// 注册只是纯内存赋值，无初始化顺序依赖；TdxKLineApi 在钩子被调用时才构造（NewTdxKLineApi 为懒加载，
// 首次调用才建立连接），init 阶段不发起任何网络请求。
//
// 工具处理函数（龙虎榜 / ICFQS / MAC 扩展行情）仍由本包各文件的 init() 通过 stockdata.RegisterToolHandler 注册。
func init() {
	stockdata.TdxHooks.GetKLineData = func(stockCode, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
		return NewTdxKLineApi().GetKLineData(stockCode, klt, limit, adjustFlag...)
	}
	stockdata.TdxHooks.GetKLineDataBefore = func(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]stockdata.KLineData {
		return NewTdxKLineApi().GetKLineDataBefore(stockCode, klt, limit, end, adjustFlag...)
	}
	stockdata.TdxHooks.GetMACKLineData = func(stockCode, klt string, limit int, adjustFlag ...string) *[]stockdata.KLineData {
		return NewTdxKLineApi().GetMACKLineData(stockCode, klt, limit, adjustFlag...)
	}
	stockdata.TdxHooks.GetMACKLineDataBefore = func(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]stockdata.KLineData {
		return NewTdxKLineApi().GetMACKLineDataBefore(stockCode, klt, limit, end, adjustFlag...)
	}
	stockdata.TdxHooks.GetAllStockList = func() *[]stockdata.TdxStockBasic {
		return NewTdxKLineApi().GetAllStockList()
	}
	stockdata.TdxHooks.GetF10Data = func(stockCode string) *stockdata.TdxCompanyInfoBundle {
		return NewTdxKLineApi().GetF10Data(stockCode)
	}
	stockdata.TdxHooks.GetF10CategoryList = func(stockCode string) *[]stockdata.TdxCompanyCategory {
		return NewTdxKLineApi().GetF10CategoryList(stockCode)
	}
	stockdata.TdxHooks.GetF10CategoryContent = func(stockCode, categoryName string) *stockdata.TdxCompanyInfoSection {
		return NewTdxKLineApi().GetF10CategoryContent(stockCode, categoryName)
	}
	stockdata.TdxHooks.GetFinanceInfo = func(stockCode string) *stockdata.TdxFinanceInfo {
		return NewTdxKLineApi().GetFinanceInfo(stockCode)
	}
	stockdata.TdxHooks.GetXDXRInfo = func(stockCode string) *[]stockdata.TdxXDXRItem {
		return NewTdxKLineApi().GetXDXRInfo(stockCode)
	}
	stockdata.TdxHooks.GetMACSymbolBelongBoard = func(stockCode string) *[]stockdata.MACBelongBoardItem {
		return NewTdxKLineApi().GetMACSymbolBelongBoard(stockCode)
	}
	stockdata.TdxHooks.GetMACCapitalFlow = func(stockCode string) *stockdata.MACCapitalFlowData {
		return NewTdxKLineApi().GetMACCapitalFlow(stockCode)
	}
}
