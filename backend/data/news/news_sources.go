package news

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	stockdata "go-stock/backend/data"
	"go-stock/backend/data/crawler"
	httpclient "go-stock/backend/data/httpclient"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/samber/lo"
)

// tradingViewBreaker TradingView 熔断器：连续失败达到阈值后进入退避窗口，期间直接跳过请求。
// 无代理环境下 TradingView 直连必然失败（EOF/TLS 握手超时），不熔断会随同步周期高频重试并刷屏错误日志；
// 配置代理、网络恢复或退避窗口过后自动恢复探测。
var tradingViewBreaker = &tradingViewCircuitBreaker{threshold: 5, backoff: 10 * time.Minute}

type tradingViewCircuitBreaker struct {
	mu          sync.Mutex
	consecutive int
	openedUntil time.Time
	threshold   int
	backoff     time.Duration
}

func (b *tradingViewCircuitBreaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return !b.openedUntil.After(time.Now())
}

func (b *tradingViewCircuitBreaker) success() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.consecutive = 0
	b.openedUntil = time.Time{}
}

func (b *tradingViewCircuitBreaker) fail(source string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.consecutive++
	if b.consecutive >= b.threshold && b.openedUntil.Before(time.Now()) {
		b.openedUntil = time.Now().Add(b.backoff)
		logger.SugaredLogger.Warnf("TradingView 连续失败 %d 次，熔断 %s（期间跳过请求，窗口过后自动恢复）", b.consecutive, b.backoff)
	}
}

func (m MarketNewsApi) TradingViewNews() *[]models.Telegraph {
	// 熔断打开期间跳过请求，直接返回空列表（返回空与请求失败对调用方语义一致）
	if !tradingViewBreaker.allow() {
		return &[]models.Telegraph{}
	}
	// 代理回退链：全局设置代理 → 环境变量代理；TradingView 直连会被墙挂起超时
	proxy := stockdata.GlobalProxyURL()
	if proxy == "" {
		proxy = httpclient.EnvProxyFallback()
	}
	client := httpclient.CreateProxiedHTTPClient(15*time.Second, proxy)
	TVNews := &[]models.TVNews{}
	news := &[]models.Telegraph{}
	//	url := "https://news-mediator.tradingview.com/news-flow/v2/news?filter=lang:zh-Hans&filter=area:WLD&client=screener&streaming=false"
	//url := "https://news-mediator.tradingview.com/news-flow/v2/news?filter=area%3AWLD&filter=lang%3Azh-Hans&client=screener&streaming=false"
	url := "https://news-mediator.tradingview.com/news-flow/v2/news?filter=lang%3Azh-Hans&client=screener&streaming=false"

	resp, err := client.SetTimeout(time.Duration(15)*time.Second).R().
		SetHeader("Host", "news-mediator.tradingview.com").
		SetHeader("Origin", "https://cn.tradingview.com").
		SetHeader("Referer", "https://cn.tradingview.com/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		Get(url)
	if err != nil {
		tradingViewBreaker.fail("TradingViewNews")
		logger.SugaredLogger.Errorf("TradingViewNews err:%s", err.Error())
		return news
	}
	tradingViewBreaker.success()
	respMap := map[string]any{}
	err = json.Unmarshal(resp.Body(), &respMap)
	if err != nil {
		return news
	}
	items, err := json.Marshal(respMap["items"])
	if err != nil {
		return news
	}
	json.Unmarshal(items, TVNews)

	newsList := *TVNews
	// 新闻流一次返回 200 条，只保留最新 30 条
	if len(newsList) > 30 {
		newsList = newsList[:30]
	}

	// 先按标题去重，仅对新增条目抓取详情，避免每个刷新周期重复请求
	pending := make([]models.TVNews, 0, len(newsList))
	for _, a := range newsList {
		if a.Title == "" {
			continue
		}
		cnt := int64(0)
		db.Dao.Model(&models.Telegraph{}).Where("title=?", a.Title).Count(&cnt)
		if cnt > 0 {
			continue
		}
		pending = append(pending, a)
	}

	// 并发抓取详情（并发 6），按索引回填保持顺序
	details := make([]*models.TVNewsDetail, len(pending))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 6)
	for i := range pending {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			details[idx] = NewMarketNewsApi().TradingViewNewsDetail(pending[idx].Id)
		}(i)
	}
	wg.Wait()

	for i, a := range pending {
		dataTime := time.Unix(int64(a.Published), 0).Local()
		description := ""
		sentimentResult := ""
		if details[i] != nil {
			description = details[i].ShortDescription
			sentimentResult = stockdata.AnalyzeSentiment(description).Description
		}
		// is_flash 为 TradingView「快讯/突发」标记，红色高亮展示
		// relatedSymbols 为新闻关联标的（如 SSE:000001、NASDAQ:TSLA），仅内存填充不落库（gorm "-:all"），实时推送时前端展示
		stocksTags := make([]string, 0, len(a.RelatedSymbols))
		for _, s := range a.RelatedSymbols {
			if s.Symbol != "" {
				stocksTags = append(stocksTags, s.Symbol)
			}
		}
		telegraph := &models.Telegraph{
			Title:           a.Title,
			Content:         description,
			DataTime:        &dataTime,
			IsRed:           a.IsFlash,
			Time:            dataTime.Format("15:04:05"),
			Source:          "外媒",
			Url:             fmt.Sprintf("https://cn.tradingview.com/news/%s", a.Id),
			SentimentResult: sentimentResult,
			SubjectTags:     []string{},
			StocksTags:      stocksTags,
		}
		// 来源媒体名作为主题标签持久化（仿新浪模式），刷新后由 fillTelegraphTags 回填展示
		providerName := a.Provider.Name
		if providerName != "" {
			telegraph.SubjectTags = []string{providerName}
		}
		db.Dao.Model(&models.Telegraph{}).Where("time=? and title=? and source=?", telegraph.Time, telegraph.Title, "外媒").FirstOrCreate(&telegraph)
		if providerName != "" && telegraph.ID > 0 {
			tag := &models.Tags{
				Name: providerName,
				Type: "tradingview_provider",
			}
			db.Dao.Model(tag).Where("name=? and type=?", providerName, "tradingview_provider").FirstOrCreate(&tag)
			if tag.ID > 0 {
				db.Dao.Model(models.TelegraphTags{}).Where("telegraph_id=? and tag_id=?", telegraph.ID, tag.ID).FirstOrCreate(&models.TelegraphTags{
					TelegraphId: telegraph.ID,
					TagId:       tag.ID,
				})
			}
		}
		*news = append(*news, *telegraph)
	}
	return news
}
func (m MarketNewsApi) TradingViewNewsDetail(id string) *models.TVNewsDetail {
	// 熔断打开期间跳过请求（与 TradingViewNews 共用熔断器）
	if !tradingViewBreaker.allow() {
		return &models.TVNewsDetail{}
	}
	//https://news-headlines.tradingview.com/v3/story?id=panews%3A9be7cf057e3f9%3A0&lang=zh-Hans
	newsDetail := &models.TVNewsDetail{}
	newsUrl := fmt.Sprintf("https://news-headlines.tradingview.com/v3/story?id=%s&lang=zh-Hans", url.QueryEscape(id))

	// 代理回退链：全局设置代理 → 环境变量代理（与 TradingViewNews 一致）
	proxy := stockdata.GlobalProxyURL()
	if proxy == "" {
		proxy = httpclient.EnvProxyFallback()
	}
	client := httpclient.CreateProxiedHTTPClient(5*time.Second, proxy)
	request := client.R()
	_, err := request.
		SetHeader("Host", "news-headlines.tradingview.com").
		SetHeader("Origin", "https://cn.tradingview.com").
		SetHeader("Referer", "https://cn.tradingview.com/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:146.0) Gecko/20100101 Firefox/146.0").
		//SetHeader("TE", "trailers").
		//SetHeader("Priority", "u=4").
		//SetHeader("Connection", "keep-alive").
		SetResult(newsDetail).
		Get(newsUrl)
	if err != nil {
		tradingViewBreaker.fail("TradingViewNewsDetail")
		logger.SugaredLogger.Errorf("TradingViewNewsDetail err:%s", err.Error())
		return newsDetail
	}
	tradingViewBreaker.success()
	//logger.SugaredLogger.Infof("resp:%+v", newsDetail)
	return newsDetail
}

// GetGelonghuiNews 抓取格隆汇快讯（https://www.gelonghui.com/live）。
// 官方 JSON 接口国内可直连，无需代理。入库去重模式与财联社电报一致：
// title/content 查重后 Create，StockList 以标签形式随推送返回（不落库）。
func (m MarketNewsApi) GetGelonghuiNews() *[]models.Telegraph {
	news := &[]models.Telegraph{}
	glhResp := &models.GelonghuiResp{}
	_, err := httpclient.SharedHTTPClient.SetTimeout(15*time.Second).R().
		SetHeader("Referer", "https://www.gelonghui.com/live/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36").
		SetResult(glhResp).
		Get("https://www.gelonghui.com/api/live-channels/all/lives?limit=30")
	if err != nil {
		logger.SugaredLogger.Errorf("GetGelonghuiNews err:%s", err.Error())
		return news
	}
	if glhResp.StatusCode != 200 || len(glhResp.Result) == 0 {
		logger.SugaredLogger.Errorf("GetGelonghuiNews 响应异常: code=%d, message=%s", glhResp.StatusCode, glhResp.Message)
		return news
	}

	for _, a := range glhResp.Result {
		dataTime := time.Unix(a.CreateTime, 0).Local()
		telegraph := &models.Telegraph{
			Title:           a.Title,
			Content:         a.Content,
			DataTime:        &dataTime,
			Time:            dataTime.Format("15:04:05"),
			IsRed:           a.Level == 1,
			Url:             a.Link,
			Source:          "格隆汇",
			SentimentResult: stockdata.AnalyzeSentiment(a.Content).Description,
			StocksTags: lo.Map(a.StockList, func(stock struct {
				StockType string `json:"stockType"`
				StockCode string `json:"stockCode"`
				StockName string `json:"stockName"`
			}, _ int) string {
				return fmt.Sprintf("%s(%s)", stock.StockName, stock.StockCode)
			}),
		}
		if telegraph.Url == "" {
			telegraph.Url = fmt.Sprintf("https://www.gelonghui.com/live/%v", a.Id)
		}
		cnt := int64(0)
		if telegraph.Title == "" {
			db.Dao.Model(telegraph).Where("content=?", telegraph.Content).Count(&cnt)
		} else {
			db.Dao.Model(telegraph).Where("title=?", telegraph.Title).Count(&cnt)
		}
		if cnt > 0 {
			continue
		}
		*news = append(*news, *telegraph)
		db.Dao.Model(&models.Telegraph{}).Create(telegraph)
	}
	return news
}

func (m MarketNewsApi) XUEQIUHotStock(size int, marketType string) *[]models.HotItem {
	url := fmt.Sprintf("https://stock.xueqiu.com/v5/stock/hot_stock/list.json?page=1&size=%d&_type=%s&type=%s", size, marketType, marketType)
	empty := &[]models.HotItem{}

	const maxRetries = 2
	for attempt := 0; attempt < maxRetries; attempt++ {
		cookieHeader, cookieErr := crawler.FetchXueqiuCookiesViaChromedp("", 30*time.Second, "https://xueqiu.com/hq#hot")
		if cookieErr != nil {
			logger.SugaredLogger.Warnf("雪球 chromedp 获取 cookie 失败 (attempt %d): %v", attempt+1, cookieErr)
		}

		res := &models.XUEQIUHot{}
		request := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30) * time.Second).R()
		request.SetHeader("Host", "stock.xueqiu.com").
			SetHeader("Origin", "https://xueqiu.com").
			SetHeader("Referer", "https://xueqiu.com/").
			SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0")
		if cookieErr == nil && cookieHeader != "" {
			request.SetHeader("Cookie", cookieHeader)
		}
		_, err := request.SetResult(res).Get(url)
		if err != nil {
			logger.SugaredLogger.Errorf("XUEQIUHotStock err (attempt %d):%s", attempt+1, err.Error())
			if attempt < maxRetries-1 {
				crawler.InvalidateXueqiuCookieCache()
				time.Sleep(time.Second)
				continue
			}
			return empty
		}
		if res.ErrorCode != 0 {
			logger.SugaredLogger.Errorf("XUEQIUHotStock API error (attempt %d): code=%d, desc=%s", attempt+1, res.ErrorCode, res.ErrorDescription)
			if attempt < maxRetries-1 {
				crawler.InvalidateXueqiuCookieCache()
				time.Sleep(time.Second)
				continue
			}
			return empty
		}
		return &res.Data.Items
	}
	return empty
}

// ---------- 东方财富股吧人气榜：免 Cookie 的热门股票备选/主源 ----------
//
// 排行接口 emappdata.eastmoney.com/stockrank/getAllCurrentList 仅覆盖沪深A股（北交所前端
// K线弹窗无市场映射，过滤），无绝对热度值：rk=当前排名、rc=实时变化、hisRc=昨日排名；
// 现价/涨跌幅/名称用 push2 ulist 行情接口批量补齐。当日实时数据，不落库缓存。

type emHotRankItem struct {
	Sc    string `json:"sc"`    // 带交易所前缀的证券代码：SH600418 / SZ002119 / BJ832566
	Rk    int    `json:"rk"`    // 当前排名
	Rc    int    `json:"rc"`    // 实时排名变化
	HisRc int    `json:"hisRc"` // 昨日排名
}

type emHotRankResp struct {
	Status int             `json:"status"`
	Data   []emHotRankItem `json:"data"`
}

// emToFloat 兼容 push2 停牌时返回 "-" 字符串的情况
func emToFloat(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case string:
		f, _ := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f
	}
	return 0
}

func (m MarketNewsApi) EMHotStock(size int) *[]models.HotItem {
	empty := &[]models.HotItem{}
	if size <= 0 {
		size = 100
	}
	res := &emHotRankResp{}
	request := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30) * time.Second).R()
	request.SetHeader("Origin", "https://guba.eastmoney.com").
		SetHeader("Referer", "https://guba.eastmoney.com/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0")
	_, err := request.SetBody(map[string]any{
		"appId":     "appId01",
		"globalId":  "c1a2d3e4-5b6f-4a7c-8d9e-0f1a2b3c4d5e",
		"marketType": "",
		"pageNo":    1,
		"pageSize":  size,
		"sort":      "popularity",
	}).SetResult(res).Post("https://emappdata.eastmoney.com/stockrank/getAllCurrentList")
	if err != nil {
		logger.SugaredLogger.Errorf("EMHotStock rank err:%s", err.Error())
		return empty
	}
	if res.Status != 0 || len(res.Data) == 0 {
		logger.SugaredLogger.Errorf("EMHotStock rank error: status=%d, count=%d", res.Status, len(res.Data))
		return empty
	}

	items := make([]models.HotItem, 0, len(res.Data))
	secids := make([]string, 0, len(res.Data))
	for _, it := range res.Data {
		if len(it.Sc) < 3 {
			continue
		}
		exchange := it.Sc[:2]
		code := it.Sc[2:]
		// 仅沪深：北交所（BJ）前端 K线弹窗无对应市场映射
		if exchange != "SH" && exchange != "SZ" {
			continue
		}
		market := "0"
		if exchange == "SH" {
			market = "1"
		}
		secids = append(secids, market+"."+code)
		items = append(items, models.HotItem{
			Code:       code,
			Exchange:   exchange,
			Value:      float64(it.Rk), // 东财无绝对热度值，value 存排名，前端展示"第N名"
			Increment:  it.Rc,
			RankChange: it.HisRc - it.Rk, // 较昨日排名变化，正=上升
			Source:     "em",
		})
	}
	if len(items) == 0 {
		return empty
	}

	// push2 批量补齐名称/现价/涨跌幅
	quoteURL := "https://push2.eastmoney.com/api/qt/ulist.np/get?fltt=2&fields=f2,f3,f12,f14&secids=" + strings.Join(secids, ",")
	quoteRes := &struct {
		Data struct {
			Diff []struct {
				F2  any    `json:"f2"`
				F3  any    `json:"f3"`
				F12 string `json:"f12"`
				F14 string `json:"f14"`
			} `json:"diff"`
		} `json:"data"`
	}{}
	_, qerr := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30) * time.Second).R().
		SetHeader("Referer", "https://quote.eastmoney.com/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		SetResult(quoteRes).Get(quoteURL)
	if qerr != nil {
		logger.SugaredLogger.Errorf("EMHotStock quote err:%s", qerr.Error())
		return &items
	}
	quotes := make(map[string]struct {
		f2, f3 float64
		name   string
	}, len(quoteRes.Data.Diff))
	for _, d := range quoteRes.Data.Diff {
		quotes[d.F12] = struct {
			f2, f3 float64
			name   string
		}{f2: emToFloat(d.F2), f3: emToFloat(d.F3), name: d.F14}
	}
	for i := range items {
		if q, ok := quotes[items[i].Code]; ok {
			items[i].Current = q.f2
			items[i].Percent = q.f3
			items[i].Name = q.name
		}
	}
	return &items
}

// ---------- 同花顺热股榜：A股/港股/美股统一主源（免 Cookie，含绝对热度值） ----------
//
// 接口 dq.10jqka.com.cn/fuyao/hot_list_data/out/hot_list/v1/stock，旧 flying/popularity 路径已下线。
// stock_type：a=沪深、hk=港股、usa=美股（注意 us 是非法值）；type=hour/day 榜单周期；list_type=normal 大家都在看。
// 字段：rate=绝对热度值、rise_and_fall=涨跌幅、hot_rank_chg=排名变化、tag.popularity_tag=人气标签。
// 榜单不带现价，用东财 push2 批量补齐（A股 1./0.、港股 116.、美股 105/106/107 三市场一起发，无效市场自动忽略）。

type thsHotTag struct {
	ConceptTags   []string `json:"concept_tag"`
	PopularityTag string   `json:"popularity_tag"`
}

type thsHotStockItem struct {
	Market      int     `json:"market"` // 17=沪 33=深 177=港 185=美
	Code        string  `json:"code"`
	Rate        any     `json:"rate"` // 字符串数值，如 "243274.0"
	RiseAndFall float64 `json:"rise_and_fall"`
	Name        string  `json:"name"`
	HotRankChg  int     `json:"hot_rank_chg"`
	Order       int     `json:"order"`
	Tag         *thsHotTag `json:"tag"`
}

func (m MarketNewsApi) THSHotStock(size int, marketType string) *[]models.HotItem {
	empty := &[]models.HotItem{}
	if size <= 0 {
		size = 100
	}
	// marketType → stock_type 映射；"10" 全球为 A/HK/US 三榜合并（按热度值降序截取）
	var stockTypes []string
	switch marketType {
	case "12":
		stockTypes = []string{"a"}
	case "13":
		stockTypes = []string{"hk"}
	case "11":
		stockTypes = []string{"usa"}
	case "10":
		stockTypes = []string{"a", "hk", "usa"}
	default:
		return empty
	}

	fetchTHS := func(stockType string) []thsHotStockItem {
		timeType := "day"
		if stockType == "a" {
			timeType = "hour"
		}
		url := fmt.Sprintf("https://dq.10jqka.com.cn/fuyao/hot_list_data/out/hot_list/v1/stock?stock_type=%s&type=%s&list_type=normal", stockType, timeType)
		res := &struct {
			StatusCode int `json:"status_code"`
			Data       struct {
				StockList []thsHotStockItem `json:"stock_list"`
			} `json:"data"`
		}{}
		_, err := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30) * time.Second).R().
			SetHeader("Referer", "https://dq.10jqka.com.cn/").
			SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
			SetResult(res).Get(url)
		if err != nil {
			logger.SugaredLogger.Errorf("THSHotStock(%s) err:%s", stockType, err.Error())
			return nil
		}
		if res.StatusCode != 0 {
			logger.SugaredLogger.Errorf("THSHotStock(%s) error: status_code=%d", stockType, res.StatusCode)
			return nil
		}
		return res.Data.StockList
	}

	type thsParsed struct {
		item   models.HotItem
		secids []string // 美股 105/106/107 三个市场并行试探，无效市场东财侧自动忽略
	}
	parsed := make([]thsParsed, 0, size)
	for _, st := range stockTypes {
		list := fetchTHS(st)
		for _, it := range list {
			if len(parsed) >= size && st != "a" && marketType != "10" {
				break
			}
			var exchange, code string
			var secids []string
			switch it.Market {
			case 17:
				exchange, code = "SH", it.Code
				secids = []string{"1." + code}
			case 33:
				exchange, code = "SZ", it.Code
				secids = []string{"0." + code}
			case 177:
				c := strings.TrimPrefix(it.Code, "HK")
				for len(c) < 5 {
					c = "0" + c // THS 4位港股代码 → 雪球/东财口径的5位
				}
				exchange, code = "HK", c
				secids = []string{"116." + c}
			case 185:
				exchange, code = "US", it.Code
				secids = []string{"105." + code, "106." + code, "107." + code}
			default:
				continue
			}
			popTag := ""
			if it.Tag != nil {
				popTag = it.Tag.PopularityTag
			}
			parsed = append(parsed, thsParsed{
				item: models.HotItem{
					Code:          code,
					Name:          it.Name,
					Exchange:      exchange,
					Value:         emToFloat(it.Rate),
					RankChange:    it.HotRankChg,
					Percent:       it.RiseAndFall,
					Source:        "ths",
					PopularityTag: popTag,
				},
				secids: secids,
			})
		}
	}
	if len(parsed) == 0 {
		return empty
	}
	// 全球榜：三市场合并后按热度值降序截取
	if len(stockTypes) > 1 {
		sort.SliceStable(parsed, func(i, j int) bool { return parsed[i].item.Value > parsed[j].item.Value })
		if len(parsed) > size {
			parsed = parsed[:size]
		}
	}
	items := make([]models.HotItem, len(parsed))
	secids := make([]string, 0, len(parsed)*3)
	for i, p := range parsed {
		items[i] = p.item
		secids = append(secids, p.secids...)
	}

	// push2 批量补齐现价（名称用同花顺自带，缺失时回退行情接口名称）
	quoteURL := "https://push2.eastmoney.com/api/qt/ulist.np/get?fltt=2&fields=f2,f3,f12,f14&secids=" + strings.Join(secids, ",")
	quoteRes := &struct {
		Data struct {
			Diff []struct {
				F2  any    `json:"f2"`
				F12 string `json:"f12"`
				F14 string `json:"f14"`
			} `json:"diff"`
		} `json:"data"`
	}{}
	_, qerr := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30) * time.Second).R().
		SetHeader("Referer", "https://quote.eastmoney.com/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		SetResult(quoteRes).Get(quoteURL)
	if qerr != nil {
		logger.SugaredLogger.Errorf("THSHotStock quote err:%s", qerr.Error())
		return &items
	}
	quotes := make(map[string]struct {
		f2   float64
		name string
	}, len(quoteRes.Data.Diff))
	for _, d := range quoteRes.Data.Diff {
		if _, ok := quotes[d.F12]; ok {
			continue
		}
		quotes[d.F12] = struct {
			f2   float64
			name string
		}{f2: emToFloat(d.F2), name: d.F14}
	}
	for i := range items {
		if q, ok := quotes[items[i].Code]; ok {
			items[i].Current = q.f2
			if items[i].Name == "" {
				items[i].Name = q.name
			}
		}
	}
	return &items
}

func (m MarketNewsApi) HotEvent(size int) *[]models.HotEvent {
	cookieHeader, cookieErr := crawler.FetchXueqiuCookiesViaChromedp("", 30*time.Second, "https://xueqiu.com/hq#hot")
	if cookieErr != nil {
		logger.SugaredLogger.Warnf("雪球 chromedp 获取 cookie 失败: %v", cookieErr)
	}

	events := &[]models.HotEvent{}
	sprintf := fmt.Sprintf("https://xueqiu.com/hot_event/list.json?count=%d", size)
	request := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30) * time.Second).R()
	request.SetHeader("Host", "xueqiu.com").
		SetHeader("Referer", "https://xueqiu.com/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0")
	if cookieErr == nil && cookieHeader != "" {
		request.SetHeader("Cookie", cookieHeader)
	}
	resp, err := request.Get(sprintf)
	if err != nil {
		logger.SugaredLogger.Errorf("HotEvent err:%s", err.Error())
		return events
	}
	respMap := map[string]any{}
	err = json.Unmarshal(resp.Body(), &respMap)
	if err != nil {
		logger.SugaredLogger.Errorf("HotEvent json unmarshal err:%s", err.Error())
		return events
	}
	items, err := json.Marshal(respMap["list"])
	if err != nil {
		return events
	}
	json.Unmarshal(items, events)
	return events
}

func (m MarketNewsApi) HotTopic(size int) []any {
	url := "https://gubatopic.eastmoney.com/interface/GetData.aspx?path=newtopic/api/Topic/HomePageListRead"
	resp, err := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30)*time.Second).R().
		SetHeader("Host", "gubatopic.eastmoney.com").
		SetHeader("Origin", "https://gubatopic.eastmoney.com").
		SetHeader("Referer", "https://gubatopic.eastmoney.com/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		SetFormData(map[string]string{
			"param": fmt.Sprintf("ps=%d&p=1&type=0", size),
			"path":  "newtopic/api/Topic/HomePageListRead",
			"env":   "2",
		}).
		Post(url)
	if err != nil {
		logger.SugaredLogger.Errorf("HotTopic err:%s", err.Error())
		return []any{}
	}
	//logger.SugaredLogger.Infof("HotTopic:%s", resp.Body())
	respMap := map[string]any{}
	err = json.Unmarshal(resp.Body(), &respMap)
	return respMap["re"].([]any)

}

func (m MarketNewsApi) InvestCalendar(yearMonth string) []any {
	if yearMonth == "" {
		yearMonth = time.Now().Format("2006-01")
	}

	// 韭研公社网站 JS 逆向：token = md5("Uu0KfOB8iUP69d3c:" + timestamp)
	// 无需 SESSION cookie，匿名访问即可
	timestamp := strconv.FormatInt(time.Now().UnixMilli(), 10)
	signSrc := "Uu0KfOB8iUP69d3c:" + timestamp
	md5Sum := md5.Sum([]byte(signSrc))
	token := hex.EncodeToString(md5Sum[:])

	url := "https://app.jiuyangongshe.com/jystock-app/api/v1/timeline/list"
	resp, err := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30)*time.Second).R().
		SetHeader("Host", "app.jiuyangongshe.com").
		SetHeader("Origin", "https://www.jiuyangongshe.com").
		SetHeader("Referer", "https://www.jiuyangongshe.com/timeline").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		SetHeader("Content-Type", "application/json").
		SetHeader("platform", "3").
		SetHeader("Accept-Language", "en-US, zh; q=0.9, en; q=0.8").
		SetHeader("X-Requested-With", "XMLHttpRequest").
		SetHeader("timestamp", timestamp).
		SetHeader("token", token).
		SetBody(map[string]string{
			"date":  yearMonth,
			"grade": "0",
		}).
		Post(url)
	if err != nil {
		logger.SugaredLogger.Errorf("InvestCalendar err:%s", err.Error())
		return []any{}
	}
	respMap := map[string]any{}
	err = json.Unmarshal(resp.Body(), &respMap)
	if err != nil {
		logger.SugaredLogger.Errorf("InvestCalendar unmarshal err:%s,body:%s", err.Error(), resp.Body())
		return []any{}
	}
	// errCode != 0 时 data 为空对象 {}，需类型断言保护避免 panic
	if data, ok := respMap["data"].([]any); ok {
		return data
	}
	logger.SugaredLogger.Errorf("InvestCalendar unexpected response:%s", resp.Body())
	return []any{}

}

func (m MarketNewsApi) ClsCalendar() []any {
	url := "https://www.cls.cn/api/calendar/web/list?app=CailianpressWeb&flag=0&os=web&sv=8.4.6&type=0&sign=4b839750dc2f6b803d1c8ca00d2b40be"
	resp, err := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30)*time.Second).R().
		SetHeader("Host", "www.cls.cn").
		SetHeader("Origin", "https://www.cls.cn").
		SetHeader("Referer", "https://www.cls.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		Get(url)
	if err != nil {
		logger.SugaredLogger.Errorf("ClsCalendar err:%s", err.Error())
		return []any{}
	}
	respMap := map[string]any{}
	err = json.Unmarshal(resp.Body(), &respMap)
	return respMap["data"].([]any)
}

// ConceptEventList 获取同花顺每日炒作题材事件列表
// date 格式: 2006-01-02，为空时默认当天，接口会返回该日及之前若干天的数据
func (m MarketNewsApi) ConceptEventList(date string) *[]models.ConceptEventDay {
	url := "https://news.10jqka.com.cn/app/concept_v2_api/open/api/concept/event/jtcsm/v1/event/list"
	if date != "" {
		url += "?date=" + date
	}
	resp, err := httpclient.SharedHTTPClient.SetTimeout(time.Duration(30)*time.Second).R().
		SetHeader("Host", "news.10jqka.com.cn").
		SetHeader("Origin", "https://news.10jqka.com.cn").
		SetHeader("Referer", "https://news.10jqka.com.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		Get(url)
	if err != nil {
		logger.SugaredLogger.Errorf("ConceptEventList err:%s", err.Error())
		return &[]models.ConceptEventDay{}
	}
	respMap := struct {
		StatusCode int    `json:"status_code"`
		StatusMsg  string `json:"status_msg"`
		Data       []models.ConceptEventDay
	}{}
	if err := json.Unmarshal(resp.Body(), &respMap); err != nil {
		logger.SugaredLogger.Errorf("ConceptEventList unmarshal err:%s,body:%s", err.Error(), resp.Body())
		return &[]models.ConceptEventDay{}
	}
	return &respMap.Data
}
