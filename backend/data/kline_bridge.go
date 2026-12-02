package data

import (
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	browser "go-stock/backend/data/browser"
	"go-stock/backend/logger"

	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/chromedp"
)

// K 线域在 data 侧的桥接残留（原 KlineHooks 钩子表已移除：新浪 / 腾讯单源 K 线由 fund 子包直接 import kline 调用）。
//
// 依赖方向：kline → data；data 不得 import kline / tdx / futures（否则形成循环）。本文件只保留仍必须定义在 data 包内的内容：
//   - 通用 Cookie 缓存结构（cookieCache / cookieCacheItem / getURLCacheKey）：同时被 xueqiu_chromedp.go 使用；
//   - 东财 Cookie 缓存层：导出版 FetchEastMoneyCookiesViaChromedp 被 main.go 的 cacheCookies 调用；单次 chromedp 拉取
//     eastMoneyCookiesViaChromedpOnce 仅服务于该缓存层，故一并放在 data（原先位于 kline 子包并经钩子注入，现无需钩子）；
//   - TdxHookSet / BinanceHookSet 的导出访问器：kline 子包的 K 线降级链需要调用通达信 / 合约行情，但 kline 不能 import
//     tdx / futures（会成环），故经钩子表注入，此处提供带 nil 保护的导出方法。
// 随机 User-Agent（getRandomUA / RandomUA）见 subpackage_bridge.go。

// ---- Cookie 缓存层（cookieCache / cookieCacheItem / getURLCacheKey 与 xueqiu_chromedp.go 共用）----

const EastMoneyCookieCacheTTL = 12 * time.Minute

const quoteEastMoneyPage = "https://quote.eastmoney.com/"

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

var eastMoneyCookieCache = &cookieCache{
	items: make(map[string]*cookieCacheItem),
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

// 仅拉 Cookie 时仍需冷启动浏览器，但不必等 K 线 JSON 整页渲染，超时可略短于原「整页抓取」
const eastMoneyCookieChromedpMinTimeout = 2 * time.Minute

// eastMoneyCookiesViaChromedpOnce 单次 chromedp 拉 Cookie（无缓存）
// pageURL: 需要访问的页面 URL（可以包含查询参数），用于获取该页面的 Cookie
// 注意：Cookie 缓存键为 URL 路径部分（排除查询参数），但实际访问时使用完整的 pageURL
func eastMoneyCookiesViaChromedpOnce(browserPath string, timeout time.Duration, pageURL string) (cookieHeader string, err error) {
	if timeout < eastMoneyCookieChromedpMinTimeout {
		timeout = eastMoneyCookieChromedpMinTimeout
	}

	parent, cancelParent := context.WithTimeout(context.Background(), timeout)
	defer cancelParent()

	// 1. 构建无特征的Chrome启动选项
	opts := append(
		chromedp.DefaultExecAllocatorOptions[:],
		//chromedp.ExecPath(browserPath),
		// 禁用自动化扩展
		chromedp.Flag("disable-extensions", true),
		chromedp.Flag("disable-extensions-except", ""),
		chromedp.Flag("disable-extensions-file-access-check", true),
		// 禁用自动化提示条
		chromedp.Flag("disable-infobars", true),
		// 禁用开发者工具
		chromedp.Flag("disable-dev-shm-usage", true),
		chromedp.Flag("disable-popup-blocking", true),
		// 禁用图片加载（可选，提升速度）
		chromedp.Flag("blink-settings", "imagesEnabled=false"),
		// 模拟真实用户代理（替换为最新的Chrome UA）
		chromedp.UserAgent(getRandomUA()),
		// 禁用WebDriver特征
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		// 启用图片解码（避免指纹异常）
		chromedp.Flag("enable-features", "NetworkService,NetworkServiceInProcess"),
		// 禁用GPU（避免部分环境报错）
		chromedp.Flag("disable-gpu", true),
		// 禁用沙箱（部分Linux环境需要）
		chromedp.Flag("no-sandbox", true),
		chromedp.Flag("disable-webgl", true),
		chromedp.Flag("headless", "new"), // 新版无头模式（更接近真实浏览器）
		// 设置窗口大小（模拟真实屏幕）
		chromedp.WindowSize(1920, 1080),
	)

	allocCtx, cancelAlloc := chromedp.NewExecAllocator(parent, opts...)
	defer cancelAlloc()

	ctx, cancelCtx := chromedp.NewContext(allocCtx,
		chromedp.WithLogf(logger.SugaredLogger.Infof),
		chromedp.WithErrorf(logger.SugaredLogger.Errorf),
	)
	defer cancelCtx()

	var cookies []*network.Cookie
	err = chromedp.Run(ctx,
		chromedp.ActionFunc(func(actx context.Context) error {
			return network.Enable().Do(actx)
		}),
		chromedp.Navigate(quoteEastMoneyPage),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1000*time.Millisecond),
		chromedp.Navigate(pageURL),
		chromedp.WaitReady("body", chromedp.ByQuery),
		chromedp.Sleep(1000*time.Millisecond),
		chromedp.ActionFunc(func(actx context.Context) error {
			var inner error
			cookies, inner = network.GetCookies().WithURLs([]string{
				pageURL,
			}).Do(actx)
			return inner
		}),
	)
	if err != nil {
		return "", err
	}
	if len(cookies) == 0 {
		return "", nil
	}
	var b strings.Builder
	first := true
	for _, c := range cookies {
		if c == nil || c.Name == "" {
			continue
		}
		if !first {
			b.WriteString("; ")
		}
		first = false
		b.WriteString(c.Name)
		b.WriteByte('=')
		b.WriteString(c.Value)
	}
	return b.String(), nil
}

// FetchEastMoneyCookiesViaChromedp 带缓存：命中则直接返回已缓存的 Cookie 头，不启动浏览器。
// 该函数为导出版本，供 main.go 的 cacheCookies 调用。
// pageURL: 需要访问的页面 URL，用于获取该页面的 Cookie（例如：https://quote.eastmoney.com/）
func FetchEastMoneyCookiesViaChromedp(browserPath string, timeout time.Duration, pageURL string) (cookieHeader string, err error) {
	return fetchEastMoneyCookiesViaChromedp(browserPath, timeout, pageURL)
}

// fetchEastMoneyCookiesViaChromedp 带缓存：命中则直接返回已缓存的 Cookie 头，不启动浏览器；
// browserPath 为空时自动检测系统浏览器（Edge/Chrome/Firefox）
// pageURL: 需要访问的页面 URL，用于获取该页面的 Cookie
// 缓存键为 pageURL 的路径部分（排除查询参数），例如：
//   - https://quote.eastmoney.com/sz000001.html?foo=bar 和 https://quote.eastmoney.com/sz000001.html 共用同一缓存
//   - https://quote.eastmoney.com/ 和 https://quote.eastmoney.com/sz000001.html 使用不同缓存
//
// 支持同时缓存多个页面的 Cookie
func fetchEastMoneyCookiesViaChromedp(browserPath string, timeout time.Duration, pageURL string) (cookieHeader string, err error) {
	browserPath = strings.TrimSpace(browserPath)
	if browserPath == "" {
		// 自动检测系统浏览器
		browserPath, _ = browser.CheckBrowser()
		if browserPath == "" {
			return "", fmt.Errorf("chromedp: 未配置浏览器路径且未检测到系统浏览器 (Edge/Chrome/Firefox)")
		}
		logger.SugaredLogger.Infof("chromedp: 自动检测到浏览器路径：%s", browserPath)
	}
	//logger.SugaredLogger.Debugf("chromedp: 获取 Cookie，浏览器路径：%s，URL：%s", browserPath, pageURL)

	now := time.Now()
	// 使用 URL 路径部分作为缓存键（排除查询参数）
	urlCacheKey := getURLCacheKey(pageURL)
	// 组合键：浏览器路径 + URL 路径，确保不同浏览器和不同页面的 Cookie 独立缓存
	cacheKey := browserPath + "||" + urlCacheKey

	eastMoneyCookieCache.mu.Lock()
	if item, ok := eastMoneyCookieCache.items[cacheKey]; ok && now.Before(item.expiry) {
		eastMoneyCookieCache.mu.Unlock()
		//logger.SugaredLogger.Debugf("东财 Cookie 使用缓存（URL: %s），至 %s 失效", urlCacheKey, item.expiry.Format(time.RFC3339))
		return item.header, nil
	}
	eastMoneyCookieCache.mu.Unlock()

	h, err := eastMoneyCookiesViaChromedpOnce(browserPath, timeout, pageURL)
	if err != nil {
		return "", err
	}

	eastMoneyCookieCache.mu.Lock()
	eastMoneyCookieCache.items[cacheKey] = &cookieCacheItem{
		header: h,
		expiry: now.Add(EastMoneyCookieCacheTTL),
	}
	eastMoneyCookieCache.mu.Unlock()

	//logger.SugaredLogger.Debugf("东财 Cookie 已缓存（URL: %s），至 %s 失效", urlCacheKey, now.Add(EastMoneyCookieCacheTTL).Format(time.RFC3339))

	return h, nil
}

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
