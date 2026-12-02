package kline

import (
	"fmt"
	"strings"

	stockdata "go-stock/backend/data"

	"github.com/go-resty/resty/v2"
)

// K 线数据源共用的小工具（原定义在 data 包的 kline_bridge.go，仅被 kline / tdx / stock 子包使用，故下沉到本包）：
// truncateStr 仅本包使用；ParseFloatToFloat 另被 tdx 子包的 AggregateKLineEveryN 使用；
// SetEastMoneyKlineBrowserHeaders 另被 stock 子包的东财资金流请求使用。

// SetEastMoneyKlineBrowserHeaders 为东财行情请求设置浏览器特征请求头（Enhanced headers with more realistic browser characteristics）。
func SetEastMoneyKlineBrowserHeaders(r *resty.Request, referer string) {
	r.SetHeader("User-Agent", stockdata.RandomUA())
	r.SetHeader("Accept", "*/*")
	r.SetHeader("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	r.SetHeader("Connection", "keep-alive")
	r.SetHeader("Referer", referer)
}

func truncateStr(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// ParseFloatToFloat 将 K 线价格字符串转为 float64
func ParseFloatToFloat(s string) (float64, error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "-" || s == "null" {
		return 0, nil
	}
	var f float64
	_, err := fmt.Sscanf(s, "%f", &f)
	return f, err
}
