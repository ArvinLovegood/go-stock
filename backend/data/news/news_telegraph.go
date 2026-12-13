package news

import (
	"encoding/json"
	"fmt"
	stockdata "go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strconv"
	"strings"
	"time"

	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/robertkrimen/otto"
	"github.com/samber/lo"
)

func clsTelegraphURL(news map[string]any) string {
	if u, ok := news["assocArticleUrl"].(string); ok && u != "" {
		return u
	}
	if su, ok := news["shareurl"].(string); ok && su != "" {
		return su
	}
	if id, _ := convertor.ToInt(news["id"]); id > 0 {
		return fmt.Sprintf("https://www.cls.cn/detail/%v", id)
	}
	return ""
}

func (m MarketNewsApi) TelegraphList(crawlTimeOut int64) *[]models.Telegraph {
	//https://www.cls.cn/api/cache?app=CailianpressWeb&name=telegraph&os=web&sv=8.7.9
	clsURL := "https://www.cls.cn/api/cache?app=CailianpressWeb&name=telegraph&os=web&sv=8.7.9"
	res := map[string]any{}
	_, _ = httpclient.SharedHTTPClient.SetTimeout(time.Duration(crawlTimeOut)*time.Second).R().
		SetHeader("Referer", "https://www.cls.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0").
		SetResult(&res).
		Get(clsURL)
	var telegraphs []models.Telegraph

	if v, _ := convertor.ToInt(res["errno"]); v == 0 {
		if res["data"] == nil {
			return m.GetNewTelegraph(crawlTimeOut)
		}
		data, ok := res["data"].(map[string]any)
		if !ok {
			return m.GetNewTelegraph(crawlTimeOut)
		}
		rollData, ok := data["roll_data"].([]any)
		if !ok || len(rollData) == 0 {
			return m.GetNewTelegraph(crawlTimeOut)
		}
		for _, v := range rollData {
			news, ok := v.(map[string]any)
			if !ok {
				continue
			}
			ctime, _ := convertor.ToInt(news["ctime"])
			dataTime := time.Unix(ctime, 0).Local()

			shareURL := clsTelegraphURL(news)

			title, _ := news["title"].(string)
			content, _ := news["content"].(string)
			level, _ := news["level"].(string)

			telegraph := models.Telegraph{
				Title:           title,
				Content:         content,
				Time:            dataTime.Format("15:04:05"),
				DataTime:        &dataTime,
				Url:             shareURL,
				Source:          "财联社电报",
				IsRed:           level != "C",
				SentimentResult: stockdata.AnalyzeSentiment(content).Description,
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
			telegraphs = append(telegraphs, telegraph)
			db.Dao.Model(&models.Telegraph{}).Create(&telegraph)
			if news["subjects"] == nil {
				continue
			}
			subjects, ok := news["subjects"].([]any)
			if !ok {
				continue
			}
			for _, subject := range subjects {
				subMap, ok := subject.(map[string]any)
				if !ok {
					continue
				}
				name, ok := subMap["subject_name"].(string)
				if !ok || name == "" {
					continue
				}
				tag := &models.Tags{
					Name: name,
					Type: "subject",
				}
				db.Dao.Model(tag).Where("name=? and type=?", name, "subject").FirstOrCreate(&tag)
				db.Dao.Model(models.TelegraphTags{}).Where("telegraph_id=? and tag_id=?", telegraph.ID, tag.ID).FirstOrCreate(&models.TelegraphTags{
					TelegraphId: telegraph.ID,
					TagId:       tag.ID,
				})
			}
		}
	} else {
		return m.GetNewTelegraph(crawlTimeOut)
	}

	return &telegraphs
}

func (m MarketNewsApi) GetNewTelegraph(crawlTimeOut int64) *[]models.Telegraph {
	clsURL := "https://www.cls.cn/api/cache?app=CailianpressWeb&name=telegraphList&os=web&sv=8.7.9"
	res := map[string]any{}
	_, _ = httpclient.SharedHTTPClient.SetTimeout(time.Duration(crawlTimeOut)*time.Second).R().
		SetHeader("Referer", "https://www.cls.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/120.0.0.0 Safari/537.36 Edg/120.0.0.0").
		SetResult(&res).
		Get(clsURL)
	var telegraphs []models.Telegraph

	if v, _ := convertor.ToInt(res["errno"]); v == 0 {
		if res["data"] == nil {
			return &telegraphs
		}
		data, ok := res["data"].(map[string]any)
		if !ok {
			return &telegraphs
		}
		rollData, ok := data["roll_data"].([]any)
		if !ok {
			return &telegraphs
		}
		for _, v := range rollData {
			news, ok := v.(map[string]any)
			if !ok {
				continue
			}
			ctime, _ := convertor.ToInt(news["ctime"])
			dataTime := time.Unix(ctime, 0).Local()

			shareURL := clsTelegraphURL(news)

			title, _ := news["title"].(string)
			content, _ := news["content"].(string)
			level, _ := news["level"].(string)

			telegraph := models.Telegraph{
				Title:           title,
				Content:         content,
				Time:            dataTime.Format("15:04:05"),
				DataTime:        &dataTime,
				Url:             shareURL,
				Source:          "财联社电报",
				IsRed:           level != "C",
				SentimentResult: stockdata.AnalyzeSentiment(content).Description,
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
			telegraphs = append(telegraphs, telegraph)
			db.Dao.Model(&models.Telegraph{}).Create(&telegraph)
			if news["subjects"] == nil {
				continue
			}
			subjects, ok := news["subjects"].([]any)
			if !ok {
				continue
			}
			for _, subject := range subjects {
				subMap, ok := subject.(map[string]any)
				if !ok {
					continue
				}
				name, ok := subMap["subject_name"].(string)
				if !ok || name == "" {
					continue
				}
				tag := &models.Tags{
					Name: name,
					Type: "subject",
				}
				db.Dao.Model(tag).Where("name=? and type=?", name, "subject").FirstOrCreate(&tag)
				db.Dao.Model(models.TelegraphTags{}).Where("telegraph_id=? and tag_id=?", telegraph.ID, tag.ID).FirstOrCreate(&models.TelegraphTags{
					TelegraphId: telegraph.ID,
					TagId:       tag.ID,
				})
			}
		}
	}
	return &telegraphs
}
func (m MarketNewsApi) GetNewsList(source string, limit int) *[]*models.Telegraph {
	news := &[]*models.Telegraph{}
	if source != "" {
		db.Dao.Model(news).Preload("TelegraphTags").Where("source=?", source).Order("data_time desc,time desc").Limit(limit).Find(news)
	} else {
		db.Dao.Model(news).Preload("TelegraphTags").Order("data_time desc,time desc").Limit(limit).Find(news)
	}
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
	}
	return news
}

// SearchNewsList 分页检索本地快讯库（AI QueryMarketNews 工具数据源）。
// keyword 搜索标题与正文（模糊匹配），source 过滤来源（财联社电报/新浪财经/外媒/格隆汇），
// 二者均可选；返回当前页数据与匹配总条数，便于 AI 决定是否翻页。
func (m MarketNewsApi) SearchNewsList(keyword, source string, page, pageSize int) (*[]*models.Telegraph, int64) {
	news := &[]*models.Telegraph{}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 50 {
		pageSize = 20
	}
	// Count 与 Find 分别构建查询链：GORM 语句链不可复用，先 Count 再 Find 会导致第二次查询被污染返回空
	countQ := db.Dao.Model(&models.Telegraph{})
	findQ := db.Dao.Model(news).Preload("TelegraphTags")
	if source != "" {
		countQ = countQ.Where("source=?", source)
		findQ = findQ.Where("source=?", source)
	}
	if keyword != "" {
		kw := "%" + keyword + "%"
		countQ = countQ.Where("(title LIKE ? OR content LIKE ?)", kw, kw)
		findQ = findQ.Where("(title LIKE ? OR content LIKE ?)", kw, kw)
	}
	var total int64
	countQ.Count(&total)
	findQ.Order("data_time desc,time desc").Offset((page - 1) * pageSize).Limit(pageSize).Find(news)

	for _, item := range *news {
		tags := &[]models.Tags{}
		db.Dao.Model(&models.Tags{}).Where("id in ?", lo.Map(item.TelegraphTags, func(item models.TelegraphTags, index int) uint {
			return item.TagId
		})).Find(&tags)
		item.SubjectTags = lo.Map(*tags, func(item models.Tags, index int) string {
			return item.Name
		})
	}
	return news, total
}

func (m MarketNewsApi) GetNewsList2(source string, limit int) *[]*models.Telegraph {
	NewMarketNewsApi().TelegraphList(30)
	news := &[]*models.Telegraph{}
	if source != "" {
		db.Dao.Model(news).Preload("TelegraphTags").Where("source=?", source).Order("data_time desc,is_red desc").Limit(limit).Find(news)
	} else {
		db.Dao.Model(news).Preload("TelegraphTags").Order("data_time desc,is_red desc").Limit(limit).Find(news)
	}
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
	}
	return news
}

func (m MarketNewsApi) GetTelegraphList(source string) *[]*models.Telegraph {
	news := &[]*models.Telegraph{}
	if source != "" {
		db.Dao.Model(news).Where("source=?", source).Order("data_time desc,time desc").Limit(50).Find(news)
	} else {
		db.Dao.Model(news).Order("data_time desc,time desc").Limit(50).Find(news)
	}
	fillTelegraphTags(*news)
	return news
}

// fillTelegraphTags 批量补齐快讯的标签名。
// 原实现逐条查询 Tags（50 条 = 50 次查询），这里改为两条批量查询：
// 先取这些快讯的全部标签关联，再一次性取出标签名，避免 N+1。
func fillTelegraphTags(news []*models.Telegraph) {
	ids := make([]uint, 0, len(news))
	for _, item := range news {
		if item != nil {
			ids = append(ids, item.ID)
		}
	}
	if len(ids) == 0 {
		return
	}

	var links []models.TelegraphTags
	db.Dao.Model(&models.TelegraphTags{}).Where("telegraph_id in ?", ids).Find(&links)

	tagIds := lo.Uniq(lo.Map(links, func(item models.TelegraphTags, _ int) uint {
		return item.TagId
	}))
	tagNames := map[uint]string{}
	if len(tagIds) > 0 {
		var tags []models.Tags
		db.Dao.Model(&models.Tags{}).Where("id in ?", tagIds).Find(&tags)
		for _, tag := range tags {
			tagNames[tag.ID] = tag.Name
		}
	}

	byTelegraph := make(map[uint][]string, len(ids))
	for _, link := range links {
		if name, ok := tagNames[link.TagId]; ok {
			byTelegraph[link.TelegraphId] = append(byTelegraph[link.TelegraphId], name)
		}
	}
	for _, item := range news {
		if item == nil {
			continue
		}
		if names, ok := byTelegraph[item.ID]; ok {
			item.SubjectTags = names
		} else {
			// 保持与逐条查询时一致的 JSON 形态（空数组而非 null）
			item.SubjectTags = []string{}
		}
	}
}

// CleanOldTelegraph 清理指定天数之前的快讯及其标签关联，返回删除的快讯数与关联数。
// 快讯表只增不减，而页面只展示每个源最新 50 条，历史数据会持续拖慢排序扫描并占用磁盘。
// 使用 Unscoped 做物理删除，否则 GORM 只会写 deleted_at 标记，表仍然膨胀。
func (m MarketNewsApi) CleanOldTelegraph(days int) (int64, int64) {
	if days <= 0 {
		return 0, 0
	}
	cutoff := time.Now().AddDate(0, 0, -days)
	// 部分历史快讯（约 13 万行）data_time 为空，仅按 data_time 比较会永远漏掉它们，
	// 这类记录用入库时间兜底判断。
	cond := "(data_time IS NOT NULL AND data_time < ?) OR (data_time IS NULL AND created_at < ?)"
	sub := db.Dao.Model(&models.Telegraph{}).Select("id").Where(cond, cutoff, cutoff)
	linkRes := db.Dao.Unscoped().Where("telegraph_id in (?)", sub).Delete(&models.TelegraphTags{})
	newsRes := db.Dao.Unscoped().Where(cond, cutoff, cutoff).Delete(&models.Telegraph{})
	return newsRes.RowsAffected, linkRes.RowsAffected
}
func (m MarketNewsApi) GetTelegraphListWithPaging(source string, page, pageSize int) *[]*models.Telegraph {
	// 计算偏移量
	offset := (page - 1) * pageSize

	news := &[]*models.Telegraph{}
	if source != "" {
		db.Dao.Model(news).Preload("TelegraphTags").Where("source=?", source).Order("data_time desc,time desc").Limit(pageSize).Offset(offset).Find(news)
	} else {
		db.Dao.Model(news).Preload("TelegraphTags").Order("data_time desc,time desc").Limit(pageSize).Offset(offset).Find(news)
	}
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
	}
	return news
}

func (m MarketNewsApi) GetSinaNews(crawlTimeOut uint) *[]models.Telegraph {
	news := &[]models.Telegraph{}
	response, _ := httpclient.SharedHTTPClient.SetTimeout(time.Duration(crawlTimeOut)*time.Second).R().
		SetHeader("Referer", "https://finance.sina.com.cn").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/117.0.0.0 Safari/537.36 Edg/117.0.2045.60").
		Get("https://zhibo.sina.com.cn/api/zhibo/feed?callback=callback&page=1&page_size=20&zhibo_id=152&tag_id=0&dire=f&dpc=1&pagesize=20&id=4161089&type=0&_=" + strconv.FormatInt(time.Now().Unix(), 10))
	js := string(response.Body())
	js = strutil.ReplaceWithMap(js, map[string]string{
		"try{callback(":  "var data=",
		");}catch(e){};": ";",
	})
	//logger.SugaredLogger.Info(js)
	vm := otto.New()
	_, err := vm.Run(js)
	if err != nil {
		logger.SugaredLogger.Error(err)
	}
	vm.Run("var result = data.result;")
	//vm.Run("var resultStr =JSON.stringify(data);")
	vm.Run("var resultData = result.data;")
	vm.Run("var feed = resultData.feed;")
	vm.Run("var feedStr = JSON.stringify(feed);")

	value, _ := vm.Get("feedStr")
	//resultStr, _ := vm.Get("resultStr")

	//logger.SugaredLogger.Info(resultStr)
	feed := make(map[string]any)
	err = json.Unmarshal([]byte(value.String()), &feed)
	if err != nil {
		logger.SugaredLogger.Errorf("json.Unmarshal error:%v", err.Error())
	}
	var telegraphs []models.Telegraph

	if feed["list"] != nil {
		for _, item := range feed["list"].([]any) {
			telegraph := models.Telegraph{Source: "新浪财经"}
			data := item.(map[string]any)
			//logger.SugaredLogger.Infof("%s:%s", data["create_time"], data["rich_text"])
			telegraph.Content = data["rich_text"].(string)
			telegraph.Title = strutil.SubInBetween(data["rich_text"].(string), "【", "】")
			telegraph.Time = strings.Split(data["create_time"].(string), " ")[1]
			dataTime, _ := time.ParseInLocation("2006-01-02 15:04:05", data["create_time"].(string), time.Local)
			if &dataTime != nil {
				telegraph.DataTime = &dataTime
			}
			tags := data["tag"].([]any)
			telegraph.SubjectTags = lo.Map(tags, func(tagItem any, index int) string {
				name := tagItem.(map[string]any)["name"].(string)
				tag := &models.Tags{
					Name: name,
					Type: "sina_subject",
				}
				db.Dao.Model(tag).Where("name=? and type=?", name, "sina_subject").FirstOrCreate(&tag)
				return name
			})
			if _, ok := lo.Find(telegraph.SubjectTags, func(item string) bool { return item == "焦点" }); ok {
				telegraph.IsRed = true
			}
			//logger.SugaredLogger.Infof("telegraph.SubjectTags:%v %s", telegraph.SubjectTags, telegraph.Content)

			if telegraph.Content != "" {
				telegraph.SentimentResult = stockdata.AnalyzeSentiment(telegraph.Content).Description
				cnt := int64(0)
				if telegraph.Title == "" {
					db.Dao.Model(telegraph).Where("content=?", telegraph.Content).Count(&cnt)
				} else {
					db.Dao.Model(telegraph).Where("title=?", telegraph.Title).Count(&cnt)
				}
				if cnt == 0 {
					db.Dao.Create(&telegraph)
					telegraphs = append(telegraphs, telegraph)
					for _, tag := range telegraph.SubjectTags {
						tagInfo := &models.Tags{}
						db.Dao.Model(models.Tags{}).Where("name=? and type=?", tag, "sina_subject").First(&tagInfo)
						if tagInfo.ID > 0 {
							db.Dao.Model(models.TelegraphTags{}).Where("telegraph_id=? and tag_id=?", telegraph.ID, tagInfo.ID).FirstOrCreate(&models.TelegraphTags{
								TelegraphId: telegraph.ID,
								TagId:       tagInfo.ID,
							})
						}
					}
				}
			}
		}
		return &telegraphs
	}

	return news

}
