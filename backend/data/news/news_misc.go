package news

import (
	"encoding/json"
	"fmt"
	stockdata "go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
	"sync"
	"time"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/samber/lo"
)

func (m MarketNewsApi) ReutersNew() *models.ReutersNews {
	config := stockdata.GetSettingConfig()
	proxy := ""
	if config.HttpProxyEnabled && config.HttpProxy != "" {
		proxy = config.HttpProxy
	}
	client := httpclient.CreateProxiedHTTPClient(5*time.Second, proxy)
	news := &models.ReutersNews{}
	//url := "https://www.reuters.com/pf/api/v3/content/fetch/articles-by-section-alias-or-id-v1?query={\"arc-site\":\"reuters\",\"fetch_type\":\"collection\",\"offset\":0,\"section_id\":\"/world/\",\"size\":9,\"uri\":\"/world/\",\"website\":\"reuters\"}&d=300&mxId=00000000&_website=reuters"
	url := "https://www.reuters.com/pf/api/v3/content/fetch/recent-stories-by-sections-v1?query=%7B%22section_ids%22%3A%22%2Fworld%2F%22%2C%22size%22%3A4%2C%22website%22%3A%22reuters%22%7D&d=334&mxId=00000000&_website=reuters"
	_, err := client.SetTimeout(time.Duration(5)*time.Second).R().
		SetHeader("Host", "www.reuters.com").
		SetHeader("Origin", "https://www.reuters.com").
		SetHeader("Referer", "https://www.reuters.com/world/china/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		SetResult(news).
		Get(url)
	if err != nil {
		logger.SugaredLogger.Errorf("ReutersNew err:%s", err.Error())
		return news
	}
	//logger.SugaredLogger.Infof("Articles:%+v", news.Result.Articles)
	return news
}

func (m MarketNewsApi) InteractiveAnswer(page int, pageSize int, keyWord string) *models.InteractiveAnswer {
	config := stockdata.GetSettingConfig()
	proxy := ""
	if config.HttpProxyEnabled && config.HttpProxy != "" {
		proxy = config.HttpProxy
	}
	client := httpclient.CreateProxiedHTTPClient(5*time.Second, proxy)
	url := fmt.Sprintf("https://irm.cninfo.com.cn/newircs/index/search?_t=%d", time.Now().Unix())
	answers := &models.InteractiveAnswer{}
	//logger.SugaredLogger.Infof("请求url:%s", url)
	_, err := client.SetTimeout(time.Duration(5)*time.Second).R().
		SetHeader("Host", "irm.cninfo.com.cn").
		SetHeader("Origin", "https://irm.cninfo.com.cn").
		SetHeader("Referer", "https://irm.cninfo.com.cn/views/interactiveAnswer").
		SetHeader("handleError", "true").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:142.0) Gecko/20100101 Firefox/142.0").
		SetFormData(map[string]string{
			"pageNo":      convertor.ToString(page),
			"pageSize":    convertor.ToString(pageSize),
			"searchTypes": "11",
			"highLight":   "true",
			"keyWord":     keyWord,
		}).
		SetResult(answers).
		Post(url)
	if err != nil {
		logger.SugaredLogger.Errorf("InteractiveAnswer-err:%+v", err)
	}
	//logger.SugaredLogger.Debugf("InteractiveAnswer-resp:%s", resp.Body())
	return answers

}

func (m MarketNewsApi) CailianpressWeb(searchWords string) *models.CailianpressWeb {
	res := &models.CailianpressWeb{}
	_, err := httpclient.SharedHTTPClient.SetTimeout(time.Second*10).R().
		SetHeader("Content-Type", "application/json").
		SetHeader("Host", "www.cls.cn").
		SetHeader("Origin", "https://www.cls.cn").
		SetHeader("Referer", "https://www.cls.cn/telegraph").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/117.0.0.0 Safari/537.36 Edg/117.0.2045.60").
		SetBody(fmt.Sprintf(`{"app":"CailianpressWeb","os":"web","sv":"8.4.6","category":"","keyword":"%s"}`, searchWords)).
		SetResult(res).
		Post("https://www.cls.cn/api/csw?app=CailianpressWeb&os=web&sv=8.4.6&sign=9f8797a1f4de66c2370f7a03990d2737")
	if err != nil {
		return nil
	}
	logger.SugaredLogger.Debug(res)

	return res
}

func (m MarketNewsApi) GetNews24HoursList(source string, limit int) *[]*models.Telegraph {
	news := &[]*models.Telegraph{}
	if source != "" {
		db.Dao.Model(news).Preload("TelegraphTags").Where("source=? and created_at>?", source, time.Now().Add(-24*time.Hour)).Order("data_time desc,is_red desc").Limit(limit).Find(news)
	} else {
		db.Dao.Model(news).Preload("TelegraphTags").Where("created_at>?", time.Now().Add(-24*time.Hour)).Order("data_time desc,is_red desc").Limit(limit).Find(news)
	}
	// 内容去重
	uniqueNews := make([]*models.Telegraph, 0)
	seenContent := make(map[string]bool)
	for _, item := range *news {
		tags := &[]models.Tags{}
		db.Dao.Model(&models.Tags{}).Where("id in ?", lo.Map(item.TelegraphTags, func(item models.TelegraphTags, index int) uint {
			return item.TagId
		})).Find(&tags)
		tagNames := lo.Map(*tags, func(item models.Tags, index int) string {
			return item.Name
		})
		item.SubjectTags = tagNames
		//logger.SugaredLogger.Infof("tagNames %v ，SubjectTags：%s", tagNames, item.SubjectTags)
		// 使用内容作为去重键值，可以考虑只使用内容的前几个字符或哈希值
		contentKey := strings.TrimSpace(item.Content)
		if contentKey != "" && !seenContent[contentKey] {
			seenContent[contentKey] = true
			uniqueNews = append(uniqueNews, item)
		}
	}
	return &uniqueNews
}

// GetNewsListData 分页获取新闻列表，page 从 1 开始，pageSize 为每页条数（<=0 时默认 20）。返回本页去重后的列表与总条数。
func (m MarketNewsApi) GetNewsListData(keyWord string, startTime time.Time, page, pageSize int) (*[]*models.Telegraph, int64) {
	if pageSize <= 0 {
		pageSize = 20
	}
	if page < 1 {
		page = 1
	}
	whereCond := "created_at>? and (title like ? or content like ?)"
	args := []any{startTime, "%" + keyWord + "%", "%" + keyWord + "%"}
	var total int64
	db.Dao.Model(&models.Telegraph{}).Where(whereCond, args...).Count(&total)
	offset := (page - 1) * pageSize
	news := &[]*models.Telegraph{}
	db.Dao.Model(news).Preload("TelegraphTags").Where(whereCond, args...).Order("data_time desc,is_red desc").Offset(offset).Limit(pageSize).Find(news)
	// 内容去重
	uniqueNews := make([]*models.Telegraph, 0)
	seenContent := make(map[string]bool)
	for _, item := range *news {
		contentKey := strings.TrimSpace(item.Content)
		if item.Title != "" {
			contentKey = strings.TrimSpace(item.Title)
		}
		if contentKey != "" && !seenContent[contentKey] {
			seenContent[contentKey] = true
			uniqueNews = append(uniqueNews, item)
		}
	}
	return &uniqueNews, total
}

// 涨停梯队查询短缓存：AI 会话中多个涨停工具（板块/个股/炸板）与回退循环会重复请求同一外部 API，
// 用 60s TTL 缓存原始响应，避免重复的慢请求。
var (
	uplimitHotCacheMu sync.Mutex
	uplimitHotCache   = map[string]uplimitHotCacheEntry{}
)

type uplimitHotCacheEntry struct {
	body     []byte
	expireAt time.Time
}

const uplimitHotCacheTTL = 60 * time.Second

func (m MarketNewsApi) GetUplimitHot(date string, limit int) map[string]any {
	if limit <= 0 {
		limit = 20
	}
	if date == "" {
		loc, _ := time.LoadLocation("Asia/Shanghai")
		date = time.Now().In(loc).Format("2006-01-02")
	}
	cacheKey := fmt.Sprintf("%s:%d", date, limit)
	uplimitHotCacheMu.Lock()
	if entry, ok := uplimitHotCache[cacheKey]; ok && time.Now().Before(entry.expireAt) {
		uplimitHotCacheMu.Unlock()
		var cached map[string]any
		if err := json.Unmarshal(entry.body, &cached); err == nil {
			return cached
		}
	} else {
		uplimitHotCacheMu.Unlock()
	}
	apiUrl := fmt.Sprintf("https://api.zizizaizai.com/v3/open/review/uplimit/hot?date1=%s&limit=%d", date, limit)
	resp, err := httpclient.SharedHTTPClient.SetTimeout(15*time.Second).R().
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/117.0.0.0 Safari/537.36").
		SetHeader("Accept", "application/json").
		Get(apiUrl)
	if err != nil {
		logger.SugaredLogger.Errorf("GetUplimitHot error: %v", err)
		return map[string]any{"code": 50000, "message": "请求失败"}
	}
	var result map[string]any
	if err := json.Unmarshal(resp.Body(), &result); err != nil {
		logger.SugaredLogger.Errorf("GetUplimitHot unmarshal error: %v", err)
		return map[string]any{"code": 50000, "message": "数据解析失败"}
	}
	uplimitHotCacheMu.Lock()
	uplimitHotCache[cacheKey] = uplimitHotCacheEntry{body: resp.Body(), expireAt: time.Now().Add(uplimitHotCacheTTL)}
	uplimitHotCacheMu.Unlock()
	return result
}

// GetUplimitHotSmart 带回退的涨停梯队查询（AI 工具用）：
// date 为空时从今天起逐日向前回退（最多 6 天），返回最近一个有数据的交易日结果，
// 避免周末/节假日查询当天拿到空数据；返回值二参为实际数据日期，供 AI 工具标注。
func (m MarketNewsApi) GetUplimitHotSmart(date string, limit int) (map[string]any, string) {
	if date == "" {
		loc, _ := time.LoadLocation("Asia/Shanghai")
		now := time.Now().In(loc)
		var last map[string]any
		for i := 0; i <= 6; i++ {
			t := now.AddDate(0, 0, -i)
			// 周末无涨停数据，直接跳过，减少无效的慢请求
			if t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
				continue
			}
			try := t.Format("2006-01-02")
			res := m.GetUplimitHot(try, limit)
			if code, _ := res["code"].(float64); int(code) != 20000 {
				last = res
				continue
			}
			dataMap, _ := res["data"].(map[string]any)
			stocks, _ := dataMap["stocks"].(string)
			if strings.TrimSpace(stocks) != "" {
				return res, try
			}
			last = res
		}
		return last, now.Format("2006-01-02")
	}
	return m.GetUplimitHot(date, limit), date
}

// RzrqRank 获取同花顺融资融券排名数据
// rzrqType: hyList(行业) / gnList(概念) / ggList(个股)
// sortKey: jmr(净买入额) 等
// sortType: desc/asc
// length: 返回条数
func (m MarketNewsApi) RzrqRank(rzrqType, sortKey, sortType, date string, length, offset int) *models.RzrqRankData {
	res := &models.RzrqRankData{Type: rzrqType}
	if rzrqType == "" {
		return res
	}
	if sortKey == "" {
		sortKey = "jmr"
	}
	if sortType == "" {
		sortType = "desc"
	}
	if length <= 0 {
		length = 5
	}
	if offset < 0 {
		offset = 0
	}
	apiUrl := fmt.Sprintf("https://eq.10jqka.com.cn/rzrqEnhance/index.php?op=getRankData&type=%s&sortKey=%s&sortType=%s&length=%d&offset=%d", rzrqType, sortKey, sortType, length, offset)
	if date != "" {
		apiUrl += "&date=" + date
	}
	resp, err := httpclient.SharedHTTPClient.SetTimeout(15*time.Second).R().
		SetHeader("Host", "eq.10jqka.com.cn").
		SetHeader("Referer", "https://eq.10jqka.com.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		Get(apiUrl)
	if err != nil {
		logger.SugaredLogger.Errorf("RzrqRank err:%s", err.Error())
		return res
	}
	respMap := struct {
		ErrorCode int                   `json:"errorCode"`
		Data      []models.RzrqRankItem `json:"data"`
		ErrorMsg  string                `json:"errorMsg"`
	}{}
	if err := json.Unmarshal(resp.Body(), &respMap); err != nil {
		logger.SugaredLogger.Errorf("RzrqRank unmarshal err:%s,body:%s", err.Error(), resp.Body())
		return res
	}
	res.List = respMap.Data
	return res
}

// RzrqTrend 获取融资融券走势数据
// rzrqType: hyList(行业) / gnList(概念) / ggList(个股)
// code: 板块代码或股票代码，空字符串表示全市场汇总
func (m MarketNewsApi) RzrqTrend(rzrqType, code string) *models.RzrqTrendData {
	res := &models.RzrqTrendData{Type: rzrqType, Code: code}
	apiUrl := "https://eq.10jqka.com.cn/rzrqEnhance/index.php?op=newIndexData"
	resp, err := httpclient.SharedHTTPClient.SetTimeout(15*time.Second).R().
		SetHeader("Host", "eq.10jqka.com.cn").
		SetHeader("Referer", "https://eq.10jqka.com.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:140.0) Gecko/20100101 Firefox/140.0").
		Get(apiUrl)
	if err != nil {
		logger.SugaredLogger.Errorf("RzrqTrend err:%s", err.Error())
		return res
	}
	respMap := struct {
		ErrorCode int    `json:"errorCode"`
		ErrorMsg  string `json:"errorMsg"`
		Data      struct {
			Chart struct {
				RzyeUnit  string   `json:"rzyeUnit"`
				SpjUnit   string   `json:"spjUnit"`
				RzjlrUnit string   `json:"rzjlrUnit"`
				SpzfUnit  string   `json:"spzfUnit"`
				Date      []string `json:"date"`
				Rzye      []string `json:"rzye"`
				Rzjlr     []string `json:"rzjlr"`
				Spj       []string `json:"spj"`
				Spzf      []string `json:"spzf"`
			} `json:"chart"`
			UpdateTime string `json:"updateTime"`
		} `json:"data"`
	}{}
	if err := json.Unmarshal(resp.Body(), &respMap); err != nil {
		logger.SugaredLogger.Errorf("RzrqTrend unmarshal err:%s,body:%s", err.Error(), resp.Body())
		return res
	}
	c := respMap.Data.Chart
	res.RzyeUnit = c.RzyeUnit
	res.RzjlrUnit = c.RzjlrUnit
	res.SpjUnit = c.SpjUnit
	res.SpzfUnit = c.SpzfUnit
	res.UpdateTime = respMap.Data.UpdateTime
	n := len(c.Date)
	for i := 0; i < n; i++ {
		item := models.RzrqTrendItem{Date: c.Date[i]}
		if i < len(c.Rzye) {
			item.Rzye = c.Rzye[i]
		}
		if i < len(c.Rzjlr) {
			item.Rzjlr = c.Rzjlr[i]
		}
		if i < len(c.Spj) {
			item.Spj = c.Spj[i]
		}
		if i < len(c.Spzf) {
			item.Spzf = c.Spzf[i]
		}
		res.Items = append(res.Items, item)
	}
	return res
}
