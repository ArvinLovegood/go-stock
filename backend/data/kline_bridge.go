package data

// K 线域在 data 侧的桥接残留（原 KlineHooks 钩子表已移除：新浪 / 腾讯单源 K 线由 fund 子包直接 import kline 调用）。
//
// 依赖方向：kline → data；data 不得 import kline / tdx / futures（否则形成循环）。本文件只保留仍必须定义在 data 包内的内容：
//   - TdxHookSet / BinanceHookSet 的导出访问器：kline 子包的 K 线降级链需要调用通达信 / 合约行情，但 kline 不能 import
//     tdx / futures（会成环），故经钩子表注入，此处提供带 nil 保护的导出方法。
// 原位于本文件的通用 Cookie 缓存结构（cookieCache / cookieCacheItem / getURLCacheKey）及东财 / 雪球 Cookie 缓存层
// 已随爬虫域迁至 crawler 子包（backend/data/crawler/cookie_cache.go、xueqiu_chromedp.go）；
// 东财 Cookie 缓存层因唯一调用方 main.go 的 cacheCookies 已随死代码删除而不迁移。
// 随机 User-Agent（getRandomUA / RandomUA）见 subpackage_bridge.go。

// ---- 供 kline 子包使用的钩子访问器（kline 不得 import tdx / futures，经钩子表 + 下列导出方法调用）----

// FetchKLineData / FetchKLineDataBefore / FetchMACKLineData / FetchMACKLineDataBefore
// 导出 tdx_bridge.go 中带 nil 保护的未导出钩子包装，供 kline 子包的 K 线降级链调用。
func (h *TdxHookSet) FetchKLineData(stockCode, klt string, limit int, adjustFlag ...string) *[]KLineData {
	return h.getKLineData(stockCode, klt, limit, adjustFlag...)
}

func (h *TdxHookSet) FetchKLineDataBefore(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]KLineData {
	return h.getKLineDataBefore(stockCode, klt, limit, end, adjustFlag...)
}

func (h *TdxHookSet) FetchMACKLineData(stockCode, klt string, limit int, adjustFlag ...string) *[]KLineData {
	return h.getMACKLineData(stockCode, klt, limit, adjustFlag...)
}

func (h *TdxHookSet) FetchMACKLineDataBefore(stockCode, klt string, limit int, end string, adjustFlag ...string) *[]KLineData {
	return h.getMACKLineDataBefore(stockCode, klt, limit, end, adjustFlag...)
}

// FetchFromBinanceFutures / FetchFromBitgetFutures 导出 binance_bridge.go 中带 nil 保护的未导出钩子包装
// （恒返回非 nil 结果），供 kline 子包的 K 线降级链调用。
func (h *BinanceHookSet) FetchFromBinanceFutures(stockCode, klt string, limit int, end string) *KLineSourceResult {
	return h.fetchFromBinanceFutures(stockCode, klt, limit, end)
}

func (h *BinanceHookSet) FetchFromBitgetFutures(stockCode, klt string, limit int, end string) *KLineSourceResult {
	return h.fetchFromBitgetFutures(stockCode, klt, limit, end)
}
