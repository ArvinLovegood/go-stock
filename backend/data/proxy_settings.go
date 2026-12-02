package data

import (
	"net/url"
	"strings"
	"time"

	"github.com/go-resty/resty/v2"

	httpclient "go-stock/backend/data/httpclient"
)

// 以下代理函数依赖用户设置（GetSettingConfig），故留在 data 包；httpclient 子包本身不读取设置。

// GlobalProxyURL 返回全局「国外站点」（爬虫）代理地址；未启用或为空时返回空串（表示直连）。
// 仅用于抓取网页数据与调非 AI 大模型接口的海外场景（海外新闻源、图床、GitHub 下载等）。
// AI/模型请求不使用该值——AI 请求只看 AI 配置项的代理开关（见 agent.resolveAIProxyForConfig）。
func GlobalProxyURL() string {
	cfg := GetSettingConfig()
	if cfg == nil || cfg.Settings == nil || !cfg.HttpProxyEnabled {
		return ""
	}
	return strings.TrimSpace(cfg.HttpProxy)
}

// ResolveProxyURLForEndpoint 按目标 URL 解析抓取类请求应使用的代理地址（空串表示直连）。
// 爬虫代理（全局）仅作用于海外目标：国内/本地目标恒直连，海外目标在全局代理启用时走代理。
func ResolveProxyURLForEndpoint(rawURL string) string {
	proxy := GlobalProxyURL()
	if proxy == "" {
		return ""
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}
	if httpclient.IsDomesticHost(u.Hostname()) {
		return ""
	}
	return proxy
}

func ConfigureFromSettings(config *SettingConfig) {
	if config == nil {
		return
	}

	// 全局 HttpProxy 作用范围（HttpProxyMode）：
	//   - overseas（默认）：共享客户端恒直连，仅海外抓取场景（海外新闻源、图床、
	//     GitHub 下载、TradingView/Reuters 等）通过 GlobalProxyURL() + CreateProxiedHTTPClient
	//     显式走代理；AI/模型请求不在此列（只看 AI 配置项的代理开关）。
	//   - global：所有经 sharedTransport 的请求都走代理（兼容旧行为，用户显式选择）。
	proxyURL := GlobalProxyURL()
	if proxyURL != "" && config.HttpProxyMode == "global" {
		httpclient.SetSharedProxy(proxyURL)
	} else {
		httpclient.SetSharedProxy("")
	}

	if config.CrawlTimeOut > 0 {
		httpclient.UpdateHTTPClientTimeout(time.Duration(config.CrawlTimeOut) * time.Second)
	} else {
		httpclient.UpdateHTTPClientTimeout(300 * time.Second)
	}
}

// CreateGlobalProxiedHTTPClient 创建「国外站点」客户端：启用全局 HttpProxy 时走代理，否则直连。
func CreateGlobalProxiedHTTPClient(timeout time.Duration) *resty.Client {
	return httpclient.CreateProxiedHTTPClient(timeout, GlobalProxyURL())
}
