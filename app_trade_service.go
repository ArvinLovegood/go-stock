package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/data"
	stockapi "go-stock/backend/data/stock"
	"os"
)

// TradeService 交易域：交易记录增删改查与统计、Excel 导入导出、频繁交易校验。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type TradeService struct {
	app *App
}

// AddTradingRecord 添加交易记录
// 参数:
//   - record: 交易记录结构体
//
// 返回值:
//   - uint: 新添加的交易记录ID
//   - error: 错误信息
func (s *TradeService) AddTradingRecord(record data.TradingRecord) (uint, error) {
	return stockapi.NewStockDataApi().AddTradingRecord(record)
}

// GetTradingRecordList 获取交易记录列表（分页与筛选，返回结构与 AI 推荐列表一致）
func (s *TradeService) GetTradingRecordList(query data.TradingRecordListQuery) *data.TradingRecordPageData {
	page, err := stockapi.NewStockDataApi().GetTradingRecordList(query)
	if err != nil {
		return &data.TradingRecordPageData{}
	}
	return page
}

// GetTradingRecordById 根据ID获取单个交易记录
// 参数:
//   - id: 交易记录ID
//
// 返回值:
//   - *data.TradingRecord: 交易记录指针
//   - error: 错误信息
func (s *TradeService) GetTradingRecordById(id uint) (*data.TradingRecord, error) {
	return stockapi.NewStockDataApi().GetTradingRecordById(id)
}

// GetTradingRecordStatistics 获取交易记录统计数据
// 统计始终基于全部历史记录，确保总盈亏与当日盈亏真实准确，不受列表筛选条件影响
//
// 返回值:
//   - *data.TradingRecordStatistics: 统计数据指针
func (s *TradeService) GetTradingRecordStatistics() *data.TradingRecordStatistics {
	stats, err := stockapi.NewStockDataApi().GetTradingRecordStatistics()
	if err != nil {
		return &data.TradingRecordStatistics{}
	}
	return stats
}

// UpdateTradingRecord 更新交易记录
// 参数:
//   - record: 交易记录结构体
//
// 返回值:
//   - error: 错误信息
func (s *TradeService) UpdateTradingRecord(record data.TradingRecord) error {
	return stockapi.NewStockDataApi().UpdateTradingRecord(record)
}

// DeleteTradingRecord 删除交易记录
// 参数:
//   - id: 交易记录ID
//
// 返回值:
//   - error: 错误信息
func (s *TradeService) DeleteTradingRecord(id uint) error {
	return stockapi.NewStockDataApi().DeleteTradingRecord(id)
}

// ImportTradingRecordsFromExcel 弹出文件选择框选择券商导出的成交记录文件并批量导入交易日志。
// 支持 GBK/UTF-8 编码的 Tab 分隔文本（扩展名可为 .xls/.xlsx/.txt/.csv）。
// 用户取消选择时返回 nil, nil。
//
// 返回值:
//   - *data.TradingRecordImportResult: 导入结果汇总
//   - error: 错误信息
func (s *TradeService) ImportTradingRecordsFromExcel() (*data.TradingRecordImportResult, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择券商导出的成交记录文件",
		Filters: []runtime.FileFilter{
			{DisplayName: "Excel/文本 (*.xls;*.xlsx;*.txt;*.csv)", Pattern: "*.xls;*.xlsx;*.txt;*.csv"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	filePath, err := runtime.OpenFileDialog(s.app.ctx, dialogOptions)
	if err != nil {
		return nil, err
	}
	if filePath == "" {
		// 用户取消选择
		return nil, nil
	}
	return stockapi.NewStockDataApi().ImportTradingRecords(filePath)
}

// ExportTradingRecordTemplate 弹出保存对话框，将交易记录导入模板保存为 Excel（.xlsx）文件。
// 用户取消保存时返回空字符串，不报错。
func (s *TradeService) ExportTradingRecordTemplate() (string, error) {
	dialogOptions := runtime.SaveDialogOptions{
		Title:           "保存交易记录导入模板",
		DefaultFilename: "交易记录导入模板.xlsx",
		Filters: []runtime.FileFilter{
			{DisplayName: "Excel (*.xlsx)", Pattern: "*.xlsx"},
		},
	}
	filePath, err := runtime.SaveFileDialog(s.app.ctx, dialogOptions)
	if err != nil {
		return "", err
	}
	if filePath == "" {
		// 用户取消保存
		return "", nil
	}
	xlsxData, err := stockapi.NewStockDataApi().TradingRecordTemplateXLSX()
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filePath, xlsxData, 0644); err != nil {
		return "", err
	}
	return filePath, nil
}

// CheckFrequentTrading 检查是否频繁交易
// 参数:
//   - stockCode: 股票代码
//
// 返回值:
//   - map[string]any: 包含 canTrade (bool) 和 msg (string)
func (s *TradeService) CheckFrequentTrading(stockCode string) map[string]any {
	canTrade, msg := stockapi.NewStockDataApi().CheckFrequentTrading(stockCode)
	return map[string]any{
		"canTrade": canTrade,
		"msg":      msg,
	}
}
