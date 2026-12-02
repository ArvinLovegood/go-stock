package signal

import (
	stockdata "go-stock/backend/data"
	"go-stock/backend/models"
)

// init 向 data 包注册信号域钩子（钩子表定义见 data/signal_bridge.go）。
//
// 注册只是纯内存赋值，无初始化顺序依赖；各钩子在被调用时才构造 API 对象，
// init 阶段不读取数据库、不发起网络请求。情感分析的分词器由 InitAnalyzeSentiment 按需初始化，
// 这里仅转发入口，不在 init 阶段加载词典。
//
// 仅情感分析入口经钩子注入（供 main.go 初始化与新闻子包调用）；筹码分布与每日操作计划由 tools 子包直接 import 本包调用。
func init() {
	stockdata.SignalHooks.InitAnalyzeSentiment = func() {
		InitAnalyzeSentiment()
	}
	stockdata.SignalHooks.AnalyzeSentiment = func(text string) models.SentimentResult {
		return AnalyzeSentiment(text)
	}
}
