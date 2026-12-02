package data

import (
	_ "embed"
	"errors"

	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// 信号域反向钩子（依赖倒置桥），模式同 OKXHooks（见 okx_bridge.go）。
//
// 买卖点算法、全市场买卖点 / MASS 预警扫描、MASS 回测、筹码分布计算、信号流水、情感分析、
// 自定义策略与每日操作计划的逻辑已拆至子包 backend/data/signal（package signal），依赖方向为 signal → data。
// data 包不得反向 import signal（会成环），因此 data 内部（main.go 的情感分析初始化；tools 子包直接 import signal，不经本钩子表）
// 对这些能力的调用通过本钩子表注入，由 signal 包在 init() 注册。
//
// 未注册时（signal 子包未被链接，例如单独运行 data 包测试）各入口返回与调用失败一致的结果并记录日志，不 panic。

// SignalHookSet signal 子包注入的回调集合；签名只使用 data 包可见的类型。
type SignalHookSet struct {
	// 情感分析（main.go / ai-assistant-web 经 InitAnalyzeSentiment 初始化；新闻子包经 AnalyzeSentiment 调用）
	InitAnalyzeSentiment func()
	AnalyzeSentiment     func(text string) models.SentimentResult
}

// SignalHooks 全局钩子表；signal 包 init() 写入，data 侧只读。
var SignalHooks = &SignalHookSet{}

func signalHookMissing(name string) error {
	msg := "signal 子包未链接（钩子 " + name + " 未注册）"
	logger.SugaredLogger.Warn(msg)
	return errors.New(msg)
}

// InitAnalyzeSentiment 初始化情感分析分词器（实现已拆至 backend/data/signal，经 SignalHooks 转发）。
// 未注册时记录日志并跳过，不 panic；main.go 与留存测试代码无需改动。
func InitAnalyzeSentiment() {
	if SignalHooks.InitAnalyzeSentiment == nil {
		logger.SugaredLogger.Warn("signal 子包未链接（钩子 InitAnalyzeSentiment 未注册），跳过情感分析初始化")
		return
	}
	SignalHooks.InitAnalyzeSentiment()
}

// AnalyzeSentiment 判断文本的情感（实现已拆至 backend/data/signal，经 SignalHooks 转发）。
// 新闻子包（backend/data/news）经本入口调用；未注册时返回零值并记录日志，不 panic。
func AnalyzeSentiment(text string) models.SentimentResult {
	if SignalHooks.AnalyzeSentiment == nil {
		signalHookMissing("AnalyzeSentiment")
		return models.SentimentResult{}
	}
	return SignalHooks.AnalyzeSentiment(text)
}

// ---- 供 signal 子包使用的包内函数导出包装（模式同 tdx_bridge.go；放在本域自己的文件里，便于多域并行拆分）----

// IsAShareStock 判断通达信标的是否为 A 股个股（包内实现见 isAShareStock）。
func IsAShareStock(st TdxStockBasic) bool {
	return isAShareStock(st)
}

// BoardOfStock 返回 A 股个股所属板块：main/gem/star/bj（包内实现见 boardOf）。
func BoardOfStock(st TdxStockBasic) string {
	return boardOf(st)
}

// TdxAllStockList 通达信全市场列表（含 tdx 钩子未注册时的空值保护，包内实现见 TdxHooks.getAllStockList）。
func TdxAllStockList() *[]TdxStockBasic {
	return TdxHooks.getAllStockList()
}

// TdxKLineData 通达信 K 线取数（含 tdx 钩子未注册时的空值保护，包内实现见 TdxHooks.getKLineData）。
func TdxKLineData(stockCode, klt string, limit int, adjustFlag ...string) *[]KLineData {
	return TdxHooks.getKLineData(stockCode, klt, limit, adjustFlag...)
}

// ---- 情感分析分词词典（go:embed 只能引用包目录内的文件，故嵌入仍留在 data 包）----

//go:embed data/dict/base.txt
var signalBaseDict string

// signalZhDict 原文件同样嵌入但未被使用的简体中文词典，原样保留以保证二进制内容不变。
//
//go:embed data/dict/zh/s_1.txt
var signalZhDict string

// SignalBaseDict 默认分词词典内容（原 stock_sentiment_analysis.go 的 baseDict）。
func SignalBaseDict() string {
	return signalBaseDict
}

// ---- 新闻数据（归新闻域所有，已拆至 backend/data/news；情感分析的默认语料经新闻域钩子取得）----

// MarketNews24HoursList 近 24 小时快讯列表（经 NewsHooks 转发，source 为空；包内实现见 news.MarketNewsApi.GetNews24HoursList）。
func MarketNews24HoursList(limit int) *[]*models.Telegraph {
	return NewsHooks.getNews24HoursList("", limit)
}

// MarketNewsList2 快讯列表（经 NewsHooks 转发，source 为空；包内实现见 news.MarketNewsApi.GetNewsList2）。
func MarketNewsList2(limit int) *[]*models.Telegraph {
	return NewsHooks.getNewsList2("", limit)
}
