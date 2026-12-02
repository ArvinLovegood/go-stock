package futures

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	stockdata "go-stock/backend/data"
	"go-stock/backend/logger"

	"github.com/go-resty/resty/v2"
)

// 交易所公告/资讯聚合：币安官方公告（CMS）+ 币安广场新闻 + OKX 官方公告 + 欧易星球快讯。
//
// 数据源均公开、无需 API Key：
//   - OKX（官方 v5 公共接口）:
//     GET https://www.okx.com/api/v5/support/announcements?page=N[&annType=<分类>]
//   - 币安（官网公告中心同款接口，未官方文档化，存在变动风险）:
//     GET https://www.binance.com/bapi/composite/v1/public/cms/article/list/query
//     ?type=1&pageNo=N&pageSize=20[&catalogId=<分类>]
//     必须走 GET（POST 会被 WAF 403）；返回无 url 字段，需按 code 构造跳转链接。
//   - 币安广场新闻（square/news/all 页面同款接口，未官方文档化，存在变动风险）:
//     GET https://www.binance.com/bapi/composite/v4/friendly/pgc/feed/news/list?strategy=10
//     固定返回约 40 条最新文章、无分页参数；内容为英文原文（页面中文翻译依赖前端登录态）。
//
// 网络策略：复用合约客户端的双通道（直连优先，失败自动降级设置中的「合约代理」），
// 币安 CMS/广场与 fapi 行情共用 binanceChannel 通道状态。

const binanceCmsBase = "https://www.binance.com"

// binanceCatalogNames 币安公告分类（catalogId → 中文名，实测有效）。
var binanceCatalogNames = map[int]string{
	48:  "新币上线",
	49:  "最新新闻",
	93:  "最新活动",
	161: "下架",
	51:  "API 更新",
	128: "空投",
	157: "维护更新",
}

// FetchExchangeAnnouncements 拉取交易所公告。
// source: all/binance/binancenews/okx/okxorbit；catalog: 币安为分类ID（如 48 新币上线），OKX 为 annType
// （如 announcements-new-listings），空为全部；page 从 1 开始。
// 各源独立容错：单源失败不影响其他源，失败时返回空列表并记日志。
func FetchExchangeAnnouncements(source, catalog string, page int) []stockdata.ExchangeAnnouncement {
	if page < 1 {
		page = 1
	}
	source = strings.ToLower(strings.TrimSpace(source))
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	switch source {
	case "binance":
		return fetchBinanceAnnouncements(ctx, catalog, page)
	case "binancenews":
		return fetchBinanceSquareNews(ctx)
	case "okx":
		return stockdata.OKXFetchAnnouncements(ctx, catalog, page)
	case "okxorbit":
		return stockdata.OKXFetchOrbitNews(ctx)
	default:
		var (
			mu  sync.Mutex
			wg  sync.WaitGroup
			out []stockdata.ExchangeAnnouncement
		)
		appendFn := func(list []stockdata.ExchangeAnnouncement) {
			mu.Lock()
			out = append(out, list...)
			mu.Unlock()
		}
		wg.Add(4)
		go func() {
			defer wg.Done()
			appendFn(fetchBinanceAnnouncements(ctx, "", page))
		}()
		go func() {
			defer wg.Done()
			appendFn(fetchBinanceSquareNews(ctx))
		}()
		go func() {
			defer wg.Done()
			appendFn(stockdata.OKXFetchAnnouncements(ctx, "", page))
		}()
		go func() {
			defer wg.Done()
			appendFn(stockdata.OKXFetchOrbitNews(ctx))
		}()
		wg.Wait()
		sort.Slice(out, func(i, j int) bool { return out[i].PublishedAt > out[j].PublishedAt })
		return out
	}
}

// ===== 币安 CMS 公告 =====

type binanceCmsResp struct {
	Code    string `json:"code"`
	Success bool   `json:"success"`
	Data    struct {
		Catalogs []struct {
			CatalogId   int    `json:"catalogId"`
			CatalogName string `json:"catalogName"`
			Articles    []struct {
				ID          int64  `json:"id"`
				Code        string `json:"code"`
				Title       string `json:"title"`
				ReleaseDate int64  `json:"releaseDate"` // 毫秒
			} `json:"articles"`
		} `json:"catalogs"`
	} `json:"data"`
}

func fetchBinanceAnnouncements(ctx context.Context, catalogId string, page int) []stockdata.ExchangeAnnouncement {
	params := url.Values{}
	params.Set("type", "1")
	params.Set("pageNo", strconv.Itoa(page))
	params.Set("pageSize", "20")
	if strings.TrimSpace(catalogId) != "" {
		params.Set("catalogId", strings.TrimSpace(catalogId))
	}
	body, err := doBinanceCmsRequest(ctx, "/bapi/composite/v1/public/cms/article/list/query", params)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币安公告失败: %v", err)
		return []stockdata.ExchangeAnnouncement{}
	}
	var resp binanceCmsResp
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.SugaredLogger.Warnf("解析币安公告失败: %v", err)
		return []stockdata.ExchangeAnnouncement{}
	}
	out := make([]stockdata.ExchangeAnnouncement, 0, 32)
	for _, c := range resp.Data.Catalogs {
		name := c.CatalogName
		if zh, ok := binanceCatalogNames[c.CatalogId]; ok {
			name = zh
		}
		for _, a := range c.Articles {
			link := ""
			if a.Code != "" {
				link = binanceCmsBase + "/en/support/announcement/" + a.Code
			}
			out = append(out, stockdata.ExchangeAnnouncement{
				Source:      "binance",
				ID:          strconv.FormatInt(a.ID, 10),
				Title:       strings.TrimSpace(a.Title),
				URL:         link,
				Catalog:     name,
				PublishedAt: a.ReleaseDate,
			})
		}
	}
	return out
}

// binanceCmsDoOnce 币安 CMS（www.binance.com）单次 GET。
func binanceCmsDoOnce(ctx context.Context, cli *resty.Client, path string, params url.Values) ([]byte, error) {
	if cli == nil {
		return nil, errors.New("币安 HTTP 客户端不可用")
	}
	req := cli.R().SetContext(ctx).
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36")
	if len(params) > 0 {
		req.SetQueryParamsFromValues(params)
	}
	resp, err := req.Get(binanceCmsBase + path)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode() != http.StatusOK {
		return nil, &binanceHTTPError{statusCode: resp.StatusCode(), body: stockdata.TruncateForLog(resp.String())}
	}
	return resp.Body(), nil
}

// doBinanceCmsRequest 公告接口双通道：直连优先，失败走「合约代理」；
// 代理优先期间仍失败时兜底回试直连。与 fapi 行情共用 binanceChannel 通道状态。
func doBinanceCmsRequest(ctx context.Context, path string, params url.Values) ([]byte, error) {
	attemptDirectFirst := !binancePreferProxy()
	var lastErr error

	if attemptDirectFirst {
		body, err := binanceCmsDoOnce(ctx, binanceDirectClient(), path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !isBinanceChannelFailure(err) {
			return nil, err
		}
		binanceMarkDirectFailed()
		logger.SugaredLogger.Warnf("币安 CMS 直连失败，尝试代理通道: path=%s err=%v", path, err)
	}

	if proxyCli := binanceProxyClient(); proxyCli != nil {
		body, err := binanceCmsDoOnce(ctx, proxyCli, path, params)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}

	if !attemptDirectFirst {
		body, err := binanceCmsDoOnce(ctx, binanceDirectClient(), path, params)
		if err == nil {
			binanceMarkDirectOK()
			return body, nil
		}
		lastErr = err
	}

	if lastErr == nil {
		lastErr = errors.New("币安公告请求失败：直连不可达且未配置「合约代理」")
	}
	return nil, lastErr
}

// ===== 币安广场新闻（square/news/all，聚合 Binance News 及合作媒体文章） =====
//
// 数据来源：GET /bapi/composite/v4/friendly/pgc/feed/news/list?strategy=10
// 固定返回约 40 条最新文章，无分页参数（轮询即可获得最新内容）；
// 内容为英文原文（zh-CN 页面的中文翻译依赖前端登录态，接口侧无法直接获取）。

type binanceSquareResp struct {
	Code string `json:"code"`
	Data struct {
		Vos []struct {
			ID         string `json:"id"`
			Title      string `json:"title"`
			SubTitle   string `json:"subTitle"` // 正文摘要
			AuthorName string `json:"authorName"`
			WebLink    string `json:"webLink"`
			Date       int64  `json:"date"` // Unix 秒级时间戳
		} `json:"vos"`
	} `json:"data"`
}

// fetchBinanceSquareNews 抓取币安广场新闻文章列表。
func fetchBinanceSquareNews(ctx context.Context) []stockdata.ExchangeAnnouncement {
	params := url.Values{}
	params.Set("strategy", "10")
	body, err := doBinanceCmsRequest(ctx, "/bapi/composite/v4/friendly/pgc/feed/news/list", params)
	if err != nil {
		logger.SugaredLogger.Warnf("获取币安广场新闻失败: %v", err)
		return []stockdata.ExchangeAnnouncement{}
	}
	var resp binanceSquareResp
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.SugaredLogger.Warnf("解析币安广场新闻失败: %v", err)
		return []stockdata.ExchangeAnnouncement{}
	}
	out := make([]stockdata.ExchangeAnnouncement, 0, len(resp.Data.Vos))
	for _, n := range resp.Data.Vos {
		summary := strings.TrimSpace(n.SubTitle)
		// 正文按 rune 截断，避免前端 tooltip 过长
		if r := []rune(summary); len(r) > 200 {
			summary = string(r[:200]) + "…"
		}
		out = append(out, stockdata.ExchangeAnnouncement{
			Source:      "binancenews",
			ID:          strings.TrimSpace(n.ID),
			Title:       strings.TrimSpace(n.Title),
			URL:         strings.TrimSpace(n.WebLink),
			Catalog:     strings.TrimSpace(n.AuthorName),
			Summary:     summary,
			PublishedAt: n.Date * 1000, // 秒 → 毫秒
		})
	}
	return out
}
