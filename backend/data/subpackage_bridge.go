package data

import (
	uaFake "github.com/lib4u/fake-useragent"
)

// 供业务子包（backend/data/<domain>，依赖方向为 子包 → data）使用的包内函数导出包装。
// 子包无法访问 data 的未导出符号，且 data 不能反向 import 子包，故在此提供只读转发。
//
// 随机 User-Agent：包内实现 getRandomUA 同时被 data 留存的 xueqiu_chromedp.go 使用，故留在 data；
// fund / kline / news / stock 子包经导出版 RandomUA 调用。

// getRandomUA 随机返回一个 User-Agent（使用 fake-useragent 库）
func getRandomUA() string {
	ua, _ := uaFake.New()
	if ua != nil {
		randomUA := ua.Filter().Platform("desktop").Get()
		//logger.SugaredLogger.Infof("User-Agent: %s", randomUA)
		return randomUA
	}
	// 如果库获取失败，返回备用 UA
	return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
}

// RandomUA 返回随机 User-Agent（包内实现见 getRandomUA）。
func RandomUA() string {
	return getRandomUA()
}
