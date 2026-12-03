package crawler

// 爬虫域（浏览器池）：BrowserPool 基于 chromedp 的浏览器实例池。
// 依赖方向：crawler -> data（经 stockdata 别名取配置 GetSettingConfig），供本包 CrawlerApi 使用；
// data 根目录不得反向 import 本包（会成环）。

import (
	"context"
	"sync"
	"time"

	"github.com/chromedp/chromedp"

	stockdata "go-stock/backend/data"
	"go-stock/backend/logger"
)

// BrowserPool 浏览器池结构
type BrowserPool struct {
	pool chan *context.Context
	mu   sync.Mutex
	size int
}

// NewBrowserPool 创建新的浏览器池
func NewBrowserPool(size int) *BrowserPool {
	pool := make(chan *context.Context, size)
	for i := 0; i < size; i++ {
		path := stockdata.GetSettingConfig().BrowserPath
		crawlTimeOut := stockdata.GetSettingConfig().CrawlTimeOut
		if crawlTimeOut < 15 {
			crawlTimeOut = 30
		}
		if path != "" {
			ctx, cancel := context.WithTimeout(context.Background(), time.Duration(crawlTimeOut)*time.Second)
			// Note: cancel is intentionally not called here as chromedp handles
			// context cleanup via chromedp.Cancel() in Put/Close methods
			_ = cancel
			ctx, _ = chromedp.NewExecAllocator(
				ctx,
				chromedp.ExecPath(path),
				chromedp.Flag("headless", true),
				chromedp.Flag("blink-settings", "imagesEnabled=false"),
				chromedp.Flag("disable-javascript", false),
				chromedp.Flag("disable-gpu", true),
				//chromedp.UserAgent(""),
				chromedp.Flag("disable-background-networking", true),
				chromedp.Flag("enable-features", "NetworkService,NetworkServiceInProcess"),
				chromedp.Flag("disable-background-timer-throttling", true),
				chromedp.Flag("disable-backgrounding-occluded-windows", true),
				chromedp.Flag("disable-breakpad", true),
				chromedp.Flag("disable-client-side-phishing-detection", true),
				chromedp.Flag("disable-default-apps", true),
				chromedp.Flag("disable-dev-shm-usage", true),
				chromedp.Flag("disable-extensions", true),
				chromedp.Flag("disable-features", "site-per-process,Translate,BlinkGenPropertyTrees"),
				chromedp.Flag("disable-hang-monitor", true),
				chromedp.Flag("disable-ipc-flooding-protection", true),
				chromedp.Flag("disable-popup-blocking", true),
				chromedp.Flag("disable-prompt-on-repost", true),
				chromedp.Flag("disable-renderer-backgrounding", true),
				chromedp.Flag("disable-sync", true),
				chromedp.Flag("force-color-profile", "srgb"),
				chromedp.Flag("metrics-recording-only", true),
				chromedp.Flag("safebrowsing-disable-auto-update", true),
				chromedp.Flag("enable-automation", true),
				chromedp.Flag("password-store", "basic"),
				chromedp.Flag("use-mock-keychain", true),
			)
			ctx, _ = chromedp.NewContext(ctx, chromedp.WithLogf(logger.SugaredLogger.Infof))
			pool <- &ctx
		}
	}
	return &BrowserPool{
		pool: pool,
		size: size,
	}
}

// Get 从池中获取浏览器实例
func (pool *BrowserPool) Get() *context.Context {
	return <-pool.pool
}

// Put 将浏览器实例放回池中
func (pool *BrowserPool) Put(ctx *context.Context) {
	pool.mu.Lock()
	defer pool.mu.Unlock()
	// 检查池是否已满
	if len(pool.pool) >= pool.size {
		// 池已满，关闭并丢弃这个实例
		chromedp.Cancel(*ctx)
		return
	}
	chromedp.Cancel(*ctx)
	pool.pool <- ctx
}

// Close 关闭池中的所有浏览器实例
func (pool *BrowserPool) Close() {
	close(pool.pool)
	for ctx := range pool.pool {
		chromedp.Cancel(*ctx)
	}
}

// FetchPage 使用浏览器池获取页面内容
func (pool *BrowserPool) FetchPage(url, waitVisible string) (string, error) {
	// 从池中获取浏览器实例
	ctx := pool.Get()
	defer pool.Put(ctx) // 使用完毕后放回池中
	var htmlContent string
	err := chromedp.Run(*ctx,
		chromedp.Navigate(url),
		chromedp.WaitVisible(waitVisible, chromedp.ByQuery), // 确保  元素可见
		chromedp.WaitReady(waitVisible, chromedp.ByQuery),   // 确保  元素准备好
		chromedp.InnerHTML("body", &htmlContent),
		chromedp.Evaluate(`window.close()`, nil),
	)
	if err != nil {
		return "", err
	}
	return htmlContent, nil
}
