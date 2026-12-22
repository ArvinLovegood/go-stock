package kline

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	stockdata "go-stock/backend/data"

	"github.com/duke-git/lancet/v2/slice"
)

// YahooRankItem 美股榜单条目。Code 为应用内部代码（gb_xxx 小写），可直接用于自选、行情轮询与 K 线组件。
type YahooRankItem struct {
	Rank          int     `json:"rank"`
	Symbol        string  `json:"symbol"`
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Price         float64 `json:"price"`
	ChangePercent float64 `json:"changePercent"`
	ChangePrice   float64 `json:"changePrice"`
	Volume        int64   `json:"volume"`
	MarketCap     float64 `json:"marketCap"`
}

// yahooRankingScrIds Yahoo 预定义筛选器 ID 映射。
var yahooRankingScrIds = map[string]string{
	"gainer": "day_gainers",
	"loser":  "day_losers",
	"active": "most_actives",
}

// USMarketRanking 美股榜单：kind 取 gainer（涨幅榜）/ loser（跌幅榜）/ active（活跃榜），limit 1~100。
// Yahoo 预定义筛选器接口，formatted=false 返回原始数值。
func (a *YahooFinanceAPI) USMarketRanking(kind string, limit int) ([]YahooRankItem, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	scrId, ok := yahooRankingScrIds[kind]
	if !ok {
		return nil, fmt.Errorf("不支持的榜单类型: %q（可选 gainer/loser/active）", kind)
	}
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("榜单数量必须在 1 至 100 之间")
	}
	var response struct {
		Finance struct {
			Error *struct {
				Code        string `json:"code"`
				Description string `json:"description"`
			} `json:"error"`
			Result []struct {
				Quotes []struct {
					Symbol                     string  `json:"symbol"`
					ShortName                  string  `json:"shortName"`
					RegularMarketPrice         float64 `json:"regularMarketPrice"`
					RegularMarketChange        float64 `json:"regularMarketChange"`
					RegularMarketChangePercent float64 `json:"regularMarketChangePercent"`
					RegularMarketVolume        int64   `json:"regularMarketVolume"`
					MarketCap                  float64 `json:"marketCap"`
				} `json:"quotes"`
			} `json:"result"`
		} `json:"finance"`
	}
	err := a.get("/v1/finance/screener/predefined/saved", map[string]string{
		"scrIds": scrId, "count": strconv.Itoa(limit), "formatted": "false",
	}, &response)
	if err != nil {
		return nil, err
	}
	if response.Finance.Error != nil {
		return nil, fmt.Errorf("Yahoo Finance 榜单错误: %s: %s", response.Finance.Error.Code, response.Finance.Error.Description)
	}
	items := make([]YahooRankItem, 0, limit)
	for _, res := range response.Finance.Result {
		for _, q := range res.Quotes {
			if q.Symbol == "" || q.RegularMarketPrice <= 0 {
				continue
			}
			items = append(items, YahooRankItem{
				Symbol:        q.Symbol,
				Code:          "gb_" + strings.ToLower(q.Symbol),
				Name:          q.ShortName,
				Price:         q.RegularMarketPrice,
				ChangePercent: q.RegularMarketChangePercent,
				ChangePrice:   q.RegularMarketChange,
				Volume:        q.RegularMarketVolume,
				MarketCap:     q.MarketCap,
			})
		}
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("Yahoo Finance 未返回 %s 榜单数据", scrId)
	}
	for i := range items {
		items[i].Rank = i + 1
	}
	return items, nil
}

type yahooQuoteItem struct {
	Symbol                     string  `json:"symbol"`
	ShortName                  string  `json:"shortName"`
	RegularMarketPrice         float64 `json:"regularMarketPrice"`
	RegularMarketChange        float64 `json:"regularMarketChange"`
	RegularMarketChangePercent float64 `json:"regularMarketChangePercent"`
	RegularMarketOpen          float64 `json:"regularMarketOpen"`
	RegularMarketDayHigh       float64 `json:"regularMarketDayHigh"`
	RegularMarketDayLow        float64 `json:"regularMarketDayLow"`
	RegularMarketPreviousClose float64 `json:"regularMarketPreviousClose"`
	RegularMarketVolume        int64   `json:"regularMarketVolume"`
	RegularMarketTime          int64   `json:"regularMarketTime"`
}

type yahooQuote struct {
	QuoteResponse struct {
		Error *struct {
			Code        string `json:"code"`
			Description string `json:"description"`
		} `json:"error"`
		Result []yahooQuoteItem `json:"result"`
	} `json:"quoteResponse"`
}

// RealtimeQuotes 美股实时行情快照批量接口（新浪 gb_ 行情的兜底源）。
// codes 为应用内部代码（usAAPL / gb_aapl / AAPL.US 均可），返回与新浪解析一致的 StockInfo 结构。
func (a *YahooFinanceAPI) RealtimeQuotes(codes []string) ([]stockdata.StockInfo, error) {
	codes = slice.Filter(codes, func(i int, s string) bool {
		return strings.TrimSpace(s) != ""
	})
	if len(codes) == 0 {
		return nil, fmt.Errorf("股票代码列表为空")
	}
	// Yahoo quote 接口单次可承载数百个代码，这里按 100 一批稳妥拆分
	batches := slice.Chunk(codes, 100)
	infos := make([]stockdata.StockInfo, 0, len(codes))
	for _, batch := range batches {
		symbols := make([]string, 0, len(batch))
		// symbolUpper -> 内部代码（gb_xxx 小写）
		codeMap := make(map[string]string, len(batch))
		for _, code := range batch {
			symbol, err := yahooSymbol(code)
			if err != nil {
				continue
			}
			symbols = append(symbols, symbol)
			codeMap[strings.ToUpper(symbol)] = yahooInternalCode(symbol)
		}
		if len(symbols) == 0 {
			continue
		}
		var response yahooQuote
		err := a.get("/v7/finance/quote", map[string]string{
			"symbols": strings.Join(symbols, ","), "formatted": "false", "lang": "en-US", "region": "US",
		}, &response)
		if err != nil {
			return infos, err
		}
		if response.QuoteResponse.Error != nil {
			return infos, fmt.Errorf("Yahoo Finance 行情错误: %s: %s", response.QuoteResponse.Error.Code, response.QuoteResponse.Error.Description)
		}
		for _, q := range response.QuoteResponse.Result {
			code, ok := codeMap[strings.ToUpper(q.Symbol)]
			if !ok || q.RegularMarketPrice <= 0 {
				continue
			}
			infos = append(infos, buildYahooStockInfo(code, q))
		}
	}
	if len(infos) == 0 {
		return nil, fmt.Errorf("Yahoo Finance 未返回行情数据")
	}
	return infos, nil
}

// yahooInternalCode 应用内部代码统一为 gb_ + 小写符号，与新浪美股解析（hq_str_gb_xxx）保持一致。
func yahooInternalCode(symbol string) string {
	return "gb_" + strings.ToLower(strings.TrimSpace(symbol))
}

func buildYahooStockInfo(code string, q yahooQuoteItem) stockdata.StockInfo {
	format := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	info := stockdata.StockInfo{
		Code:          code,
		Name:          q.ShortName,
		Price:         format(q.RegularMarketPrice),
		Open:          format(q.RegularMarketOpen),
		PreClose:      format(q.RegularMarketPreviousClose),
		High:          format(q.RegularMarketDayHigh),
		Low:           format(q.RegularMarketDayLow),
		Volume:        strconv.FormatInt(q.RegularMarketVolume, 10),
		ChangePercent: q.RegularMarketChangePercent,
		ChangePrice:   q.RegularMarketChange,
		Market:        "美股",
	}
	// 行情时间按美东时区展示，与新浪美股 gb_ 数据的时间口径一致
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		loc = time.UTC
	}
	t := time.Unix(q.RegularMarketTime, 0).In(loc)
	info.Date = t.Format("2006-01-02")
	info.Time = t.Format("15:04:05")
	return info
}
