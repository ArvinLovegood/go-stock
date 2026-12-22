package kline

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-resty/resty/v2"
)

func TestUSMarketRankingParse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/finance/screener/predefined/saved" {
			t.Errorf("请求路径错误: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if got := r.URL.Query().Get("scrIds"); got != "day_gainers" {
			t.Errorf("scrIds = %q, want day_gainers", got)
		}
		if got := r.URL.Query().Get("formatted"); got != "false" {
			t.Errorf("formatted = %q, want false", got)
		}
		_, _ = w.Write([]byte(`{"finance":{"result":[{"quotes":[
			{"symbol":"AAPL","shortName":"Apple Inc.","regularMarketPrice":170.2,"regularMarketChange":2.57,"regularMarketChangePercent":1.53,"regularMarketVolume":25930485,"marketCap":2074859900000},
			{"symbol":"","regularMarketPrice":0},
			{"symbol":"TSLA","shortName":"Tesla","regularMarketPrice":0}
		]}]}}`))
	}))
	defer server.Close()

	api := &YahooFinanceAPI{client: resty.New(), baseURL: server.URL}
	items, err := api.USMarketRanking("gainer", 10)
	if err != nil {
		t.Fatalf("USMarketRanking error: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("有效条目数 = %d, want 1（空代码与零价格应被过滤）", len(items))
	}
	item := items[0]
	if item.Symbol != "AAPL" || item.Name != "Apple Inc." {
		t.Errorf("Symbol/Name = %s/%s", item.Symbol, item.Name)
	}
	if item.Code != "gb_aapl" {
		t.Errorf("内部代码 = %q, want gb_aapl", item.Code)
	}
	if item.Rank != 1 {
		t.Errorf("Rank = %d, want 1", item.Rank)
	}
	if item.ChangePercent != 1.53 || item.Price != 170.2 {
		t.Errorf("Price/ChangePercent = %v/%v", item.Price, item.ChangePercent)
	}
}

func TestUSMarketRankingInvalidArgs(t *testing.T) {
	api := &YahooFinanceAPI{client: resty.New(), baseURL: "http://127.0.0.1:1"}
	if _, err := api.USMarketRanking("unknown", 10); err == nil {
		t.Error("不支持的榜单类型应返回错误")
	}
	if _, err := api.USMarketRanking("gainer", 0); err == nil {
		t.Error("limit=0 应返回错误")
	}
	if _, err := api.USMarketRanking("gainer", 101); err == nil {
		t.Error("limit>100 应返回错误")
	}
}

func TestRealtimeQuotesParse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v7/finance/quote" {
			t.Errorf("请求路径错误: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		got := r.URL.Query().Get("symbols")
		// usAAPL → AAPL、gb_TSLA → TSLA；无效代码不参与请求
		if got != "AAPL,TSLA" {
			t.Errorf("symbols = %q, want AAPL,TSLA", got)
		}
		_, _ = w.Write([]byte(`{"quoteResponse":{"result":[
			{"symbol":"AAPL","shortName":"Apple Inc.","regularMarketPrice":170.21,"regularMarketChange":-4.49,"regularMarketChangePercent":-2.57,"regularMarketOpen":175.94,"regularMarketDayHigh":176.59,"regularMarketDayLow":169.75,"regularMarketPreviousClose":174.7,"regularMarketVolume":25930485,"regularMarketTime":1740678000},
			{"symbol":"UNKNOWN","regularMarketPrice":10}
		],"error":null}}`))
	}))
	defer server.Close()

	api := &YahooFinanceAPI{client: resty.New(), baseURL: server.URL}
	infos, err := api.RealtimeQuotes([]string{"usAAPL", "gb_TSLA"})
	if err != nil {
		t.Fatalf("RealtimeQuotes error: %v", err)
	}
	if len(infos) != 1 {
		t.Fatalf("返回条目数 = %d, want 1（未请求的 symbol 应被丢弃）", len(infos))
	}
	info := infos[0]
	if info.Code != "gb_aapl" {
		t.Errorf("Code = %q, want gb_aapl", info.Code)
	}
	if info.Name != "Apple Inc." || info.Price != "170.21" {
		t.Errorf("Name/Price = %s/%s", info.Name, info.Price)
	}
	if info.PreClose != "174.7" || info.Open != "175.94" {
		t.Errorf("PreClose/Open = %s/%s", info.PreClose, info.Open)
	}
	if info.ChangePercent != -2.57 || info.ChangePrice != -4.49 {
		t.Errorf("ChangePercent/ChangePrice = %v/%v", info.ChangePercent, info.ChangePrice)
	}
	if info.Date == "" || info.Time == "" {
		t.Errorf("行情时间未填充: %s %s", info.Date, info.Time)
	}
}

func TestRealtimeQuotesEmpty(t *testing.T) {
	api := &YahooFinanceAPI{client: resty.New(), baseURL: "http://127.0.0.1:1"}
	if _, err := api.RealtimeQuotes([]string{"", " "}); err == nil {
		t.Error("空代码列表应返回错误")
	}
}
