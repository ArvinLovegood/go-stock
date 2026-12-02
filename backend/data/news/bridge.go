package news

import (
	stockdata "go-stock/backend/data"
	"go-stock/backend/models"
)

// init 向 data 包注册新闻域钩子（见 data/news_bridge.go）。
//
// 注册是纯内存赋值，无初始化顺序依赖；钩子内部按次构造 API 对象，避免在 init 阶段读取设置。
// 仅 data 包内部仍需的入口经钩子注入；其余新闻能力由 tools / llm 子包直接 import 本包调用。
func init() {
	stockdata.NewsHooks.GetNews24HoursList = func(source string, limit int) *[]*models.Telegraph {
		return NewMarketNewsApi().GetNews24HoursList(source, limit)
	}
	stockdata.NewsHooks.GetNewsList2 = func(source string, limit int) *[]*models.Telegraph {
		return NewMarketNewsApi().GetNewsList2(source, limit)
	}
}
