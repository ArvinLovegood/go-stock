package data

import (
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// 新闻域反向钩子（依赖倒置桥），模式同 OKXHooks（见 okx_bridge.go）。
//
// 市场资讯 / 政策新闻 / 华尔街见闻 / 彭博 / 财联社市场数据 / 国务院政策文件库 / 概念板块详情等逻辑
// 已拆至子包 backend/data/news（package news），依赖方向为 news → data。
// data 包不得反向 import news（会成环），因此 data 内部对新闻数据的调用通过本钩子表注入，
// 由 news 包在 init() 注册（tools / llm 子包直接 import news 包调用，不经本钩子表）。
//
// 未注册时（news 子包未被链接，例如单独运行 data 包测试）各入口返回零值并记录日志，不 panic。

// NewsHookSet news 子包注入的回调集合；签名只使用 data 包可见的类型（基本类型 / models 包类型）。
type NewsHookSet struct {
	// MarketNewsApi
	GetNews24HoursList func(source string, limit int) *[]*models.Telegraph
	GetNewsList2       func(source string, limit int) *[]*models.Telegraph
}

// NewsHooks 全局钩子表；news 包 init() 写入，data 侧只读。
var NewsHooks = &NewsHookSet{}

func newsHookMissing(name string) {
	logger.SugaredLogger.Warnf("news 子包未链接（钩子 %s 未注册），返回空结果", name)
}

func (h *NewsHookSet) getNews24HoursList(source string, limit int) *[]*models.Telegraph {
	if h.GetNews24HoursList == nil {
		newsHookMissing("GetNews24HoursList")
		return &[]*models.Telegraph{}
	}
	return h.GetNews24HoursList(source, limit)
}

func (h *NewsHookSet) getNewsList2(source string, limit int) *[]*models.Telegraph {
	if h.GetNewsList2 == nil {
		newsHookMissing("GetNewsList2")
		return &[]*models.Telegraph{}
	}
	return h.GetNewsList2(source, limit)
}
