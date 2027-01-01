package llm

import (
	"net/url"
	"strings"
)

// trustedRouterAppTitle 发送给 TrustedRouter 的应用名（X-Title），固定值，不含任何用户信息。
const trustedRouterAppTitle = "go-stock"

// IsTrustedRouterBaseURL 判断接口地址是否为 TrustedRouter（按主机名匹配，避免误判相似域名）。
func IsTrustedRouterBaseURL(baseURL string) bool {
	u, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "trustedrouter.com" || strings.HasSuffix(host, ".trustedrouter.com")
}

// ParseAIHeaders 解析 AIConfig.ExtraHeaders，并为 TrustedRouter 补充 X-Title 应用标识。
// 用户在自定义 Header 中已填写 X-Title 时以用户为准；其他平台的 Header 保持不变。
func ParseAIHeaders(baseURL, extraHeadersStr string) map[string]string {
	headers := ParseHeaders(extraHeadersStr)
	if !IsTrustedRouterBaseURL(baseURL) {
		return headers
	}
	for k := range headers {
		if strings.EqualFold(k, "X-Title") {
			return headers
		}
	}
	if headers == nil {
		headers = map[string]string{}
	}
	headers["X-Title"] = trustedRouterAppTitle
	return headers
}
