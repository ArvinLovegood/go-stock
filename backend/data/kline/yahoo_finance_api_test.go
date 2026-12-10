package kline

import (
	"os"
	"testing"
	"time"

	httpclient "go-stock/backend/data/httpclient"
)

func TestYahooSymbolForGlobalIndex(t *testing.T) {
	cases := []struct {
		code    string
		want    string
		wantOK  bool
	}{
		{"100.HSI", "^HSI", true},
		{"100.DJIA", "^DJI", true},
		{"100.SPX", "^GSPC", true},
		{"100.IXIC", "^IXIC", true},
		{"100.NDX", "^NDX", true},
		{"100.FTSE", "^FTSE", true},
		{"100.GDAXI", "^GDAXI", true},
		// 未收录的按 "^"+后缀 兜底
		{"100.STI", "^STI", true},
		// IsGlobalIndexCode 不识别含数字的后缀（如日经 N225），不处理
		{"100.N225", "", false},
		// 非海外指数代码不处理
		{"000001.SH", "", false},
		{"600519.SH", "", false},
		{"100.000300", "", false},
		{"930599.CSI", "", false},
	}
	for _, c := range cases {
		got, ok := yahooSymbolForGlobalIndex(c.code)
		if ok != c.wantOK || got != c.want {
			t.Errorf("yahooSymbolForGlobalIndex(%q) = (%q, %v), want (%q, %v)", c.code, got, ok, c.want, c.wantOK)
		}
	}
}

func TestSupportsYahooDailyFallbackGlobalIndex(t *testing.T) {
	if !supportsYahooDailyFallback("100.HSI", "101", "") {
		t.Error("100.HSI 日线应支持 Yahoo 兜底")
	}
	if !supportsYahooDailyFallback("100.DJIA", "101", "none") {
		t.Error("100.DJIA 不复权日线应支持 Yahoo 兜底")
	}
	if supportsYahooDailyFallback("100.HSI", "60", "") {
		t.Error("分钟级 K 线不应走 Yahoo 日线兜底")
	}
	if supportsYahooDailyFallback("100.HSI", "101", "qfq") {
		t.Error("复权请求不应走 Yahoo 日线兜底（Yahoo 仅未复权）")
	}
	if supportsYahooDailyFallback("000001.SH", "101", "") {
		t.Error("A股不应走 Yahoo 日线兜底")
	}
}

// TestLiveYahooDailyKLineGlobalIndex 联调测试：真实请求 Yahoo（走代理），验证 100.XXX 海外指数日线兜底。
// 默认跳过，设置 GO_STOCK_LIVE_TEST=1 运行：GO_STOCK_LIVE_TEST=1 GO_STOCK_LIVE_PROXY=http://localhost:10809 go test -run TestLiveYahoo ./backend/data/kline/
func TestLiveYahooDailyKLineGlobalIndex(t *testing.T) {
	if os.Getenv("GO_STOCK_LIVE_TEST") == "" {
		t.Skip("联调测试需设置 GO_STOCK_LIVE_TEST=1")
	}
	proxy := os.Getenv("GO_STOCK_LIVE_PROXY")
	api := &YahooFinanceAPI{client: httpclient.CreateProxiedHTTPClient(20*time.Second, proxy), baseURL: yahooFinanceBaseURL}
	for _, code := range []string{"100.HSI", "100.DJIA", "100.SPX", "100.NDX"} {
		rows, err := api.DailyKLine(code, 20, "")
		if err != nil {
			t.Errorf("DailyKLine(%s) 失败: %v", code, err)
			continue
		}
		if len(rows) == 0 {
			t.Errorf("DailyKLine(%s) 返回空数据", code)
			continue
		}
		last := rows[len(rows)-1]
		t.Logf("%s => %d 条，最新 %s close=%s", code, len(rows), last.Day, last.Close)
	}
}
