package crawler

// 爬虫域（共享 Cookie 缓存结构）：cookieCache / cookieCacheItem / getURLCacheKey，
// 由本包 xueqiu_chromedp.go 的雪球 Cookie 缓存使用。
// 原 data 根目录的东财 Cookie 缓存层（唯一调用方 main.go 的 cacheCookies）为死代码，随爬虫域迁移一并删除。

import (
	"net/url"
	"sync"
	"time"
)

// cookieCacheItem 单个 Cookie 缓存项
type cookieCacheItem struct {
	header string
	expiry time.Time
}

// cookieCache 多页面 Cookie 缓存结构
type cookieCache struct {
	mu    sync.Mutex
	items map[string]*cookieCacheItem // key: cacheKey (browserPath + urlCacheKey)
}

// getURLCacheKey 从 URL 中提取缓存键（排除查询参数和片段）
// 例如：https://quote.eastmoney.com/sz000001.html?foo=bar#top -> https://quote.eastmoney.com/sz000001.html
func getURLCacheKey(pageURL string) string {
	u, err := url.Parse(pageURL)
	if err != nil {
		// 如果解析失败，返回原始 URL
		return pageURL
	}
	// 重建不含查询参数和片段的 URL
	result := u.Scheme + "://" + u.Host + u.Path
	return result
}
