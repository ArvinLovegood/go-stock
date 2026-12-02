package futures

// OKX 交易所公告（v5 announcements）与「欧易星球」快讯（orbit/news SSR 抓取）。
// 原位于 data/exchange_news_api.go；因依赖 OKX 客户端底层（凭证/直连-代理双通道/风控降级），
// 整体随 OKX 域拆至本包。data 包的 FetchExchangeAnnouncements 经 OKXHooks 调用这里的实现。

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-resty/resty/v2"

	"go-stock/backend/data"
	"go-stock/backend/logger"
)

// okxAnnTypeNames OKX 公告分类（annType → 中文名，实测有效值）。
var okxAnnTypeNames = map[string]string{
	"announcements-new-listings":                             "新币上线",
	"announcements-trading-updates":                          "交易更新",
	"announcements-api":                                      "API 公告",
	"announcements-web3":                                     "Web3",
	"announcements-deposit-withdrawal-suspension-resumption": "充提暂停/恢复",
	"announcements-p2p-trading":                              "P2P 交易",
	"announcements-others":                                   "其他",
}

// ===== OKX v5 公告 =====

type okxAnnResp struct {
	Code string `json:"code"`
	Data []struct {
		Details []struct {
			AnnType string `json:"annType"`
			Title   string `json:"title"`
			URL     string `json:"url"`
			PTime   string `json:"pTime"` // 毫秒时间戳（字符串）
		} `json:"details"`
		TotalPage int `json:"totalPage"`
	} `json:"data"`
}

func fetchOKXAnnouncements(ctx context.Context, annType string, page int) []data.ExchangeAnnouncement {
	params := url.Values{}
	params.Set("page", strconv.Itoa(page))
	if t := strings.TrimSpace(annType); t != "" {
		params.Set("annType", t)
	}
	body, err := doOKXRequest(ctx, http.MethodGet, "/api/v5/support/announcements", params, nil, false)
	if err != nil {
		logger.SugaredLogger.Warnf("获取 OKX 公告失败: %v", err)
		return []data.ExchangeAnnouncement{}
	}
	var resp okxAnnResp
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.SugaredLogger.Warnf("解析 OKX 公告失败: %v", err)
		return []data.ExchangeAnnouncement{}
	}
	out := make([]data.ExchangeAnnouncement, 0, 32)
	for _, g := range resp.Data {
		for _, d := range g.Details {
			ts, _ := strconv.ParseInt(strings.TrimSpace(d.PTime), 10, 64)
			name := d.AnnType
			if zh, ok := okxAnnTypeNames[d.AnnType]; ok {
				name = zh
			}
			out = append(out, data.ExchangeAnnouncement{
				Source:      "okx",
				Title:       strings.TrimSpace(d.Title),
				URL:         strings.TrimSpace(d.URL),
				Catalog:     name,
				PublishedAt: ts,
			})
		}
	}
	return out
}

// ===== OKX 欧易星球快讯（orbit/news，聚合 Odaily/PANews/ChainCatcher 等媒体） =====
//
// 数据来源：https://www.okx.com/zh-hans/orbit/news 页面 SSR 内嵌 JSON
// （<script id="appState" type="application/json"> → appContext.initialProps.orbit.feedNewsData）。
// 页面翻页走 priapi newsFlash 接口，但该接口对非浏览器环境返回空（有风控指纹校验），
// 因此只取 SSR 首屏（约 10 条，轮询即可持续获得最新快讯）。

const okxOrbitNewsURL = "https://www.okx.com/zh-hans/orbit/news"

// okxAppStateScript SSR 数据 script 标签前缀。
const okxAppStateScript = `<script data-id="__app_data_for_ssr__" type="application/json" id="appState">`

type okxOrbitState struct {
	AppContext struct {
		InitialProps struct {
			Orbit struct {
				FeedNewsData struct {
					ContentDataList []struct {
						ContentID         string `json:"contentId"`
						Title             string `json:"title"`
						TranslatedTitle   string `json:"translatedTitle"`
						Content           string `json:"content"`
						TranslatedContent string `json:"translatedContent"`
						PublishTime       string `json:"publishTime"` // 毫秒时间戳（字符串）
						ShareURL          string `json:"shareUrl"`
						SourcePlatform    string `json:"sourcePlatform"`
						Author            struct {
							NickName string `json:"nickName"`
						} `json:"author"`
					} `json:"contentDataList"`
				} `json:"feedNewsData"`
			} `json:"orbit"`
		} `json:"initialProps"`
	} `json:"appContext"`
}

// okxPageGet 双通道获取 OKX 页面 HTML（复用 OKX 合约客户端的直连/代理通道状态）。
func okxPageGet(ctx context.Context, pageURL string) ([]byte, error) {
	doOnce := func(cli *resty.Client) ([]byte, error) {
		if cli == nil {
			return nil, errors.New("OKX HTTP 客户端不可用")
		}
		resp, err := cli.R().SetContext(ctx).
			SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36").
			SetHeader("Accept-Language", "zh-CN,zh;q=0.9").
			Get(pageURL)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode() != http.StatusOK {
			return nil, &okxHTTPError{statusCode: resp.StatusCode(), body: data.TruncateForLog(resp.String())}
		}
		return resp.Body(), nil
	}

	attemptDirectFirst := !okxPreferProxy()
	var lastErr error
	if attemptDirectFirst {
		body, err := doOnce(okxDirectClient())
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !isOKXChannelFailure(err) {
			return nil, err
		}
		okxMarkDirectFailed()
	}
	if proxyCli := okxProxyClient(); proxyCli != nil {
		body, err := doOnce(proxyCli)
		if err == nil {
			return body, nil
		}
		lastErr = err
	}
	if !attemptDirectFirst {
		body, err := doOnce(okxDirectClient())
		if err == nil {
			okxMarkDirectOK()
			return body, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = errors.New("OKX 页面请求失败：直连不可达且未配置「合约代理」")
	}
	return nil, lastErr
}

// extractSSRState 从页面 HTML 中提取 id="appState" 的 SSR JSON。
func extractSSRState(html []byte) ([]byte, error) {
	start := bytes.Index(html, []byte(okxAppStateScript))
	if start < 0 {
		return nil, errors.New("未找到 OKX SSR 数据节点（appState）")
	}
	start += len(okxAppStateScript)
	end := bytes.Index(html[start:], []byte("</script>"))
	if end < 0 {
		return nil, errors.New("OKX SSR 数据节点未闭合")
	}
	return html[start : start+end], nil
}

// fetchOKXOrbitNews 抓取 OKX 欧易星球快讯（中文优先标题/内容）。
func fetchOKXOrbitNews(ctx context.Context) []data.ExchangeAnnouncement {
	html, err := okxPageGet(ctx, okxOrbitNewsURL)
	if err != nil {
		logger.SugaredLogger.Warnf("获取 OKX 快讯页面失败: %v", err)
		return []data.ExchangeAnnouncement{}
	}
	stateJSON, err := extractSSRState(html)
	if err != nil {
		logger.SugaredLogger.Warnf("提取 OKX 快讯 SSR 数据失败: %v", err)
		return []data.ExchangeAnnouncement{}
	}
	var state okxOrbitState
	if err := json.Unmarshal(stateJSON, &state); err != nil {
		logger.SugaredLogger.Warnf("解析 OKX 快讯 SSR 数据失败: %v", err)
		return []data.ExchangeAnnouncement{}
	}
	out := make([]data.ExchangeAnnouncement, 0, len(state.AppContext.InitialProps.Orbit.FeedNewsData.ContentDataList))
	for _, n := range state.AppContext.InitialProps.Orbit.FeedNewsData.ContentDataList {
		title := strings.TrimSpace(n.TranslatedTitle)
		if title == "" {
			title = strings.TrimSpace(n.Title)
		}
		summary := strings.TrimSpace(n.TranslatedContent)
		if summary == "" {
			summary = strings.TrimSpace(n.Content)
		}
		// 正文按 rune 截断，避免前端 tooltip 过长
		if r := []rune(summary); len(r) > 200 {
			summary = string(r[:200]) + "…"
		}
		ts, _ := strconv.ParseInt(strings.TrimSpace(n.PublishTime), 10, 64)
		source := strings.TrimSpace(n.Author.NickName)
		if source == "" {
			source = n.SourcePlatform
		}
		out = append(out, data.ExchangeAnnouncement{
			Source:      "okxorbit",
			ID:          strings.TrimSpace(n.ContentID),
			Title:       title,
			URL:         strings.TrimSpace(n.ShareURL),
			Catalog:     source,
			Summary:     summary,
			PublishedAt: ts,
		})
	}
	return out
}
