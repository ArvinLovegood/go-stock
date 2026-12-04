package futures

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	stockdata "go-stock/backend/data"
	"go-stock/backend/logger"

	"github.com/go-resty/resty/v2"
)

// 交易所公告/资讯聚合：统一使用币润开放平台（bi.run）公开数据接口。
//
// 数据来源：GET https://bi.run/open-api/v1/tools/list_news（免密钥免注册，限流 30 次/10 秒/IP），
// 频道与交易所目录见 https://bi.run/open-api/v1/tools/list_channels。
//
// 网络策略：复用合约客户端的双通道（直连优先，失败自动降级设置中的「合约代理」）。

// FetchExchangeAnnouncements 拉取公告资讯（币润快讯）。
// catalog: 频道 key（如 important 要闻/exchange 交易所公告/listing 上新），可带交易所筛选
// "exchange:binance"（仅频道为 exchange 时有意义），空为全部；page 从 1 开始
//（bi.run 按 max_id 游标翻页，此处固定拉最新 50 条，page>1 返回空）。
// source 参数保留兼容历史签名（前端固定传 birun），不再区分来源。
func FetchExchangeAnnouncements(source, catalog string, page int) []stockdata.ExchangeAnnouncement {
	if page < 1 {
		page = 1
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	return fetchBiRunNews(ctx, catalog)
}

// ===== 币润快讯（bi.run 开放平台） =====
//
// GET https://bi.run/open-api/v1/tools/list_news?limit=50[&channel=<频道>][&exchange=<交易所>]
// 统一响应 {"code":0,"data":{"items":[...],"has_more":…}}；items 字段：
// id/title/content/channel/permalink/source{name,url}/published_at（ISO8601 UTC 字符串）。
// 频道（list_channels）：important 要闻/primary 一手信源/exchange 交易所公告/listing 上新/
// price 价格异动/oi OI异动/monitor 行情监测/whale 巨鲸链上/macro 宏观/stocks 美股/ai AI 行业。
// 交易所（exchange 参数）：binance/okx/bybit/bitget/upbit/bithumb/kucoin/kraken/htx/gate/bitfinex/mexc。
// 注意：topic 类频道按标题规则打标，早期未回填的条目只出现在不筛选频道的结果里。

const biRunBase = "https://bi.run"

// birunChannelNames 币润频道 → 中文名（前端筛选与列表「分类」列展示）。
var birunChannelNames = map[string]string{
	"important": "要闻",
	"primary":   "一手信源",
	"exchange":  "交易所公告",
	"listing":   "上新",
	"price":     "价格异动",
	"oi":        "OI异动",
	"monitor":   "行情监测",
	"whale":     "巨鲸链上",
	"macro":     "宏观",
	"stocks":    "美股",
	"ai":        "AI行业",
}

type birunNewsItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	Channel     string `json:"channel"`
	Coins       string `json:"coins"`
	Topics      []string `json:"topics"`
	Permalink   string `json:"permalink"`
	Source      struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"source"`
	PublishedAt string `json:"published_at"` // ISO8601（UTC）
}

type birunArticleItem struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	Summary     string `json:"summary"`
	Author      string `json:"author"`
	Category    string `json:"category"`
	Permalink   string `json:"permalink"`
	Source      struct {
		Name string `json:"name"`
		URL  string `json:"url"`
	} `json:"source"`
	PublishedAt string `json:"published_at"`
}

type birunNewsResp struct {
	Code int `json:"code"`
	Data struct {
		Items []birunNewsItem `json:"items"`
	} `json:"data"`
}

type birunSearchResp struct {
	Code int `json:"code"`
	Data struct {
		Query    string             `json:"query"`
		News     []birunNewsItem    `json:"news"`
		Articles []birunArticleItem `json:"articles"`
	} `json:"data"`
}

// birunDoOnce bi.run 单次 GET（免鉴权）。
func birunDoOnce(ctx context.Context, cli *resty.Client, path string, params url.Values) ([]byte, error) {
	if cli == nil {
		return nil, errors.New("HTTP 客户端不可用")
	}
	req := cli.R().SetContext(ctx)
	if len(params) > 0 {
		req.SetQueryParamsFromValues(params)
	}
	resp, err := req.Get(biRunBase + path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, &binanceHTTPError{statusCode: resp.StatusCode(), body: stockdata.TruncateForLog(resp.String())}
	}
	return resp.Body(), nil
}

// doBiRunRequest 币润请求双通道：直连优先，失败走「合约代理」，代理优先期间兜底回试直连。
func doBiRunRequest(ctx context.Context, path string, params url.Values) ([]byte, error) {
	attemptDirectFirst := !binancePreferProxy()
	var lastErr error

	if attemptDirectFirst {
		body, err := birunDoOnce(ctx, binanceDirectClient(), path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !isBinanceChannelFailure(err) {
			return nil, err
		}
		binanceMarkDirectFailed()
		logger.SugaredLogger.Warnf("币润直连失败，尝试代理通道: path=%s err=%v", path, err)
	}

	if proxyCli := binanceProxyClient(); proxyCli != nil {
		body, err := birunDoOnce(ctx, proxyCli, path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}

	if !attemptDirectFirst {
		body, err := birunDoOnce(ctx, binanceDirectClient(), path, params)
		if err == nil {
			binanceMarkDirectOK()
			return body, nil
		}
		lastErr = err
	}

	if lastErr == nil {
		lastErr = errors.New("币润快讯请求失败：直连不可达且未配置「合约代理」")
	}
	return nil, lastErr
}

// birunParsePublishedAt ISO8601 时间字符串 → 毫秒时间戳；解析失败返回 0。
func birunParsePublishedAt(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02 15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UnixMilli()
		}
	}
	return 0
}

// fetchBiRunNews 拉取币润快讯（面板用）。catalog 协议："频道" 或 "频道:交易所"（仅 exchange 频道支持交易所筛选）。
func fetchBiRunNews(ctx context.Context, catalog string) []stockdata.ExchangeAnnouncement {
	channel, exchange := "", ""
	if c := strings.TrimSpace(catalog); c != "" {
		parts := strings.SplitN(c, ":", 2)
		channel = strings.ToLower(strings.TrimSpace(parts[0]))
		if len(parts) == 2 {
			exchange = strings.ToLower(strings.TrimSpace(parts[1]))
		}
	}
	return birunFetchNews(ctx, channel, exchange, "", 50)
}

// birunFetchNews 币润快讯通用获取（AI 工具与面板共用）：list_news 接口。
// channel/exchange/coin 可为空；limit 建议 ≤50。失败返回空列表。
func birunFetchNews(ctx context.Context, channel, exchange, coin string, limit int) []stockdata.ExchangeAnnouncement {
	params := url.Values{}
	if limit <= 0 || limit > 50 {
		limit = 50
	}
	params.Set("limit", strconv.Itoa(limit))
	if channel != "" {
		params.Set("channel", channel)
	}
	if exchange != "" {
		params.Set("exchange", exchange)
	}
	if coin != "" {
		params.Set("coin", coin)
	}
	body, err := doBiRunRequest(ctx, "/open-api/v1/tools/list_news", params)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币润快讯失败: %v", err)
		return []stockdata.ExchangeAnnouncement{}
	}
	var resp birunNewsResp
	if err := json.Unmarshal(body, &resp); err != nil || resp.Code != 0 {
		logger.SugaredLogger.Warnf("解析币润快讯失败: err=%v code=%d", err, resp.Code)
		return []stockdata.ExchangeAnnouncement{}
	}
	out := make([]stockdata.ExchangeAnnouncement, 0, len(resp.Data.Items))
	for _, n := range resp.Data.Items {
		out = append(out, birunNewsItemToAnnouncement(n))
	}
	return out
}

// birunNewsItemToAnnouncement 快讯条目 → 公告结构（「分类」列展示 频道·原始来源）。
func birunNewsItemToAnnouncement(n birunNewsItem) stockdata.ExchangeAnnouncement {
	summary := strings.TrimSpace(n.Content)
	if r := []rune(summary); len(r) > 200 {
		summary = string(r[:200]) + "…"
	}
	catalogName := birunChannelNames[strings.TrimSpace(n.Channel)]
	if catalogName == "" {
		catalogName = strings.TrimSpace(n.Channel)
	}
	// 「分类」列展示 频道·原始来源
	srcName := strings.TrimSpace(n.Source.Name)
	if srcName != "" {
		catalogName = strings.TrimSpace(catalogName + "·" + srcName)
	}
	return stockdata.ExchangeAnnouncement{
		Source:      "birun",
		ID:          strconv.FormatInt(n.ID, 10),
		Title:       strings.TrimSpace(n.Title),
		URL:         strings.TrimSpace(n.Permalink),
		Catalog:     catalogName,
		Summary:     summary,
		PublishedAt: birunParsePublishedAt(n.PublishedAt),
	}
}

// birunSearch 币润关键词搜索（近 30 天快讯 + 最新文章）。
func birunSearch(ctx context.Context, query string, limit int) ([]birunNewsItem, []birunArticleItem, error) {
	params := url.Values{}
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	params.Set("query", query)
	params.Set("limit", strconv.Itoa(limit))
	body, err := doBiRunRequest(ctx, "/open-api/v1/tools/search", params)
	if err != nil {
		return nil, nil, err
	}
	var resp birunSearchResp
	if err := json.Unmarshal(body, &resp); err != nil || resp.Code != 0 {
		return nil, nil, fmt.Errorf("解析币润搜索失败: err=%v code=%d", err, resp.Code)
	}
	return resp.Data.News, resp.Data.Articles, nil
}
