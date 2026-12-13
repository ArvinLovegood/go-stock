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
	"strconv"
	"sync"
	"time"

	"github.com/samber/lo"
)

func (m MarketNewsApi) TradingViewNews() *[]models.Telegraph {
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
		logger.SugaredLogger.Errorf("TradingViewNews err:%s", err.Error())
		return news
	}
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
		logger.SugaredLogger.Errorf("TradingViewNewsDetail err:%s", err.Error())
		return newsDetail
	}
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
