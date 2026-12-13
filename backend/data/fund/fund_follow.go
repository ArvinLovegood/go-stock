package fund

import (
	"fmt"
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	"go-stock/backend/data/textutil"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"math"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/duke-git/lancet/v2/mathutil"
	"github.com/duke-git/lancet/v2/strutil"
)

func (f *FundApi) GetFollowedFund() []stockdata.FollowedFund {
	var funds []stockdata.FollowedFund
	db.Dao.Preload("FundBasic").Find(&funds)
	for i, fund := range funds {
		if fund.FundBasic.Code != "" && (fund.FundBasic.Company == "" || fund.FundBasic.NetGrowthYTD == nil) {
			if crawled, err := f.CrawlFundBasic(fund.Code); err == nil && crawled != nil {
				funds[i].FundBasic = *crawled
			}
		}
		f.CrawlFundNetUnitValue(fund.Code)
		f.CrawlFundNetEstimatedUnit(fund.Code)
		for i2 := range funds {
			if funds[i2].Code == fund.Code {
				var updated stockdata.FollowedFund
				db.Dao.Where("code=?", fund.Code).First(&updated)
				if updated.NetUnitValue != nil {
					funds[i2].NetUnitValue = updated.NetUnitValue
				}
				if updated.NetUnitValueDate != "" {
					funds[i2].NetUnitValueDate = updated.NetUnitValueDate
				}
				if updated.NetEstimatedUnit != nil {
					funds[i2].NetEstimatedUnit = updated.NetEstimatedUnit
				}
				if updated.NetEstimatedTime != "" {
					funds[i2].NetEstimatedTime = updated.NetEstimatedTime
				}
				if updated.NetUnitValuePrev != nil {
					funds[i2].NetUnitValuePrev = updated.NetUnitValuePrev
				}
				if updated.NetActualRate != nil {
					funds[i2].NetActualRate = updated.NetActualRate
				}
				break
			}
		}
		if fund.NetUnitValue == nil && fund.FundBasic.NetUnitValue != nil {
			funds[i].NetUnitValue = fund.FundBasic.NetUnitValue
		}
		if fund.NetUnitValueDate == "" && fund.FundBasic.NetUnitValueDate != "" {
			funds[i].NetUnitValueDate = fund.FundBasic.NetUnitValueDate
		}
		if fund.NetEstimatedUnit == nil && fund.FundBasic.NetEstimatedUnit != nil {
			funds[i].NetEstimatedUnit = fund.FundBasic.NetEstimatedUnit
		}
		if fund.NetEstimatedTime == "" && fund.FundBasic.NetEstimatedTime != "" {
			funds[i].NetEstimatedTime = fund.FundBasic.NetEstimatedTime
		}
		if fund.NetAccumulated == nil && fund.FundBasic.NetAccumulated != nil {
			funds[i].NetAccumulated = fund.FundBasic.NetAccumulated
		}
		if funds[i].NetEstimatedUnit != nil && funds[i].NetUnitValuePrev != nil && *funds[i].NetUnitValuePrev > 0 {
			netEstimatedRate := (*(funds[i].NetEstimatedUnit) - *(funds[i].NetUnitValuePrev)) / *(funds[i].NetUnitValuePrev) * 100
			netEstimatedRate = mathutil.RoundToFloat(netEstimatedRate, 2)
			funds[i].NetEstimatedRate = &netEstimatedRate
		} else if funds[i].NetUnitValue != nil && funds[i].NetEstimatedUnit != nil && *funds[i].NetUnitValue > 0 {
			netEstimatedRate := (*(funds[i].NetEstimatedUnit) - *(funds[i].NetUnitValue)) / *(funds[i].NetUnitValue) * 100
			netEstimatedRate = mathutil.RoundToFloat(netEstimatedRate, 2)
			funds[i].NetEstimatedRate = &netEstimatedRate
		}
		if funds[i].NetActualRate == nil && funds[i].NetUnitValue != nil && funds[i].NetUnitValuePrev != nil && *funds[i].NetUnitValuePrev > 0 {
			estimatedDate := ""
			if funds[i].NetEstimatedTime != "" {
				parts := strings.SplitN(funds[i].NetEstimatedTime, " ", 2)
				estimatedDate = parts[0]
			}
			isNetValueUpdated := false
			if estimatedDate != "" {
				isNetValueUpdated = funds[i].NetUnitValueDate >= estimatedDate
			} else {
				isNetValueUpdated = funds[i].NetUnitValueDate == time.Now().Format("2006-01-02")
			}
			if isNetValueUpdated {
				netActualRate := (*(funds[i].NetUnitValue) - *(funds[i].NetUnitValuePrev)) / *(funds[i].NetUnitValuePrev) * 100
				netActualRate = mathutil.RoundToFloat(netActualRate, 2)
				funds[i].NetActualRate = &netActualRate
			}
		}
	}
	return funds
}

var sinajsVarRe = regexp.MustCompile(`var\s+hq_str_([^\s=]+)\s*=\s*"([^"]*)"`)

type sinajsFData struct {
	Name             string
	NetUnitValue     *float64
	NetUnitValueDate string
}

type sinajsFuData struct {
	NetEstimatedUnit *float64
	NetEstimatedRate *float64
	NetUnitValuePrev *float64
	EstimatedTime    string
}

type sinajsStockData struct {
	NetEstimatedUnit *float64
	NetEstimatedRate *float64
	NetEstimatedTime string
	PrevClose        *float64
}

func (f *FundApi) parseSinajsBatchResponse(body string, parsedF map[string]*sinajsFData, parsedFu map[string]*sinajsFuData, parsedStock map[string]*sinajsStockData) {
	matches := sinajsVarRe.FindAllStringSubmatch(body, -1)
	for _, m := range matches {
		if len(m) < 3 {
			continue
		}
		key := m[1]
		value := m[2]
		if value == "" {
			continue
		}

		if strings.HasPrefix(key, "f_") && !strings.HasPrefix(key, "fu_") {
			code := key[2:]
			parts := strings.Split(value, ",")
			if len(parts) < 5 {
				continue
			}
			data := &sinajsFData{Name: strings.TrimSpace(parts[0])}
			if val, err := convertor.ToFloat(parts[1]); err == nil && val > 0 {
				data.NetUnitValue = &val
			}
			if len(parts) > 4 {
				data.NetUnitValueDate = strings.TrimSpace(parts[4])
			}
			if data.NetUnitValue != nil {
				parsedF[code] = data
			}
		} else if strings.HasPrefix(key, "fu_") {
			code := key[3:]
			parts := strings.Split(value, ",")
			if len(parts) < 8 {
				continue
			}
			data := &sinajsFuData{}
			if val, err := convertor.ToFloat(parts[2]); err == nil && val > 0 {
				data.NetEstimatedUnit = &val
			}
			if val, err := convertor.ToFloat(parts[3]); err == nil && val > 0 {
				data.NetUnitValuePrev = &val
			}
			if val, err := convertor.ToFloat(parts[6]); err == nil {
				data.NetEstimatedRate = &val
			}
			tm := strings.TrimSpace(parts[1])
			date := strings.TrimSpace(parts[7])
			if tm != "" && date != "" {
				data.EstimatedTime = date + " " + tm
			}
			if data.NetEstimatedUnit != nil {
				parsedFu[code] = data
			}
		} else if strings.HasPrefix(key, "sh") || strings.HasPrefix(key, "sz") {
			code := key[2:]
			parts := strings.Split(value, ",")
			if len(parts) < 32 {
				continue
			}
			data := &sinajsStockData{}
			currentPrice, err1 := convertor.ToFloat(parts[3])
			prevClose, err2 := convertor.ToFloat(parts[2])
			if err1 != nil || currentPrice == 0 || err2 != nil || prevClose == 0 {
				continue
			}
			data.NetEstimatedUnit = &currentPrice
			data.PrevClose = &prevClose
			changeRate := (currentPrice - prevClose) / prevClose * 100
			changeRate = mathutil.RoundToFloat(changeRate, 2)
			data.NetEstimatedRate = &changeRate
			if len(parts) > 31 {
				data.NetEstimatedTime = strings.TrimSpace(parts[31])
			}
			parsedStock[code] = data
		}
	}
}

func (f *FundApi) batchCrawlFundData(funds []stockdata.FollowedFund) {
	var sinajsList []string
	var offExchangeCodes []string
	var onExchangeCodes []string

	for _, fund := range funds {
		if stockcode.IsOnExchangeFund(fund.Code) {
			onExchangeCodes = append(onExchangeCodes, fund.Code)
			if len(fund.Code) >= 1 {
				switch fund.Code[0:1] {
				case "5", "6":
					sinajsList = append(sinajsList, "sh"+fund.Code)
				case "1", "2":
					sinajsList = append(sinajsList, "sz"+fund.Code)
				}
			}
		} else {
			offExchangeCodes = append(offExchangeCodes, fund.Code)
			sinajsList = append(sinajsList, "f_"+fund.Code, "fu_"+fund.Code)
		}
	}

	parsedF := make(map[string]*sinajsFData)
	parsedFu := make(map[string]*sinajsFuData)
	parsedStock := make(map[string]*sinajsStockData)

	if len(sinajsList) > 0 {
		listStr := strings.Join(sinajsList, ",")
		reqURL := fmt.Sprintf("http://hq.sinajs.cn/rn=%d&list=%s", time.Now().UnixMilli(), listStr)
		resp, err := f.client.SetTimeout(time.Duration(f.config.CrawlTimeOut)*time.Second).R().
			SetHeader("Host", "hq.sinajs.cn").
			SetHeader("User-Agent", stockdata.RandomUA()).
			SetHeader("Referer", "https://finance.sina.com.cn").
			Get(reqURL)
		if err == nil && resp.StatusCode() == 200 {
			body := string(textutil.GB18030ToUTF8(resp.Body()))
			f.parseSinajsBatchResponse(body, parsedF, parsedFu, parsedStock)
		}
	}

	for _, code := range offExchangeCodes {
		if data, ok := parsedF[code]; ok {
			fund := &stockdata.FollowedFund{
				Code:             code,
				NetUnitValue:     data.NetUnitValue,
				NetUnitValueDate: data.NetUnitValueDate,
			}
			if data.Name != "" {
				fund.Name = data.Name
			}
			db.Dao.Model(fund).Where("code=?", fund.Code).Updates(fund)
		}
		if data, ok := parsedFu[code]; ok {
			fund := &stockdata.FollowedFund{
				Code:             code,
				NetEstimatedUnit: data.NetEstimatedUnit,
				NetEstimatedRate: data.NetEstimatedRate,
				NetEstimatedTime: data.EstimatedTime,
			}
			if data.NetUnitValuePrev != nil {
				fund.NetUnitValuePrev = data.NetUnitValuePrev
			}
			db.Dao.Model(fund).Where("code=?", fund.Code).Updates(fund)
		}
	}

	for _, code := range onExchangeCodes {
		if data, ok := parsedStock[code]; ok {
			fund := &stockdata.FollowedFund{
				Code:             code,
				NetEstimatedUnit: data.NetEstimatedUnit,
				NetEstimatedRate: data.NetEstimatedRate,
				NetEstimatedTime: data.NetEstimatedTime,
			}
			if data.PrevClose != nil {
				fund.NetUnitValuePrev = data.PrevClose
			}
			db.Dao.Model(fund).Where("code=?", fund.Code).Updates(fund)
		}
	}

	var wg sync.WaitGroup
	for _, fund := range funds {
		code := fund.Code
		if fund.FundBasic.Code != "" && (fund.FundBasic.Company == "" || fund.FundBasic.NetGrowthYTD == nil) {
			wg.Add(1)
			go func(c string) {
				defer wg.Done()
				f.CrawlFundBasic(c)
			}(code)
		}
	}

	for _, code := range offExchangeCodes {
		if _, ok := parsedF[code]; !ok {
			wg.Add(1)
			go func(c string) {
				defer wg.Done()
				f.crawlFundNetUnitValueViaEastMoney(c)
			}(code)
		}
		if _, ok := parsedFu[code]; !ok {
			wg.Add(1)
			go func(c string) {
				defer wg.Done()
				f.CrawlFundNetEstimatedUnit(c)
			}(code)
		}
	}

	for _, code := range onExchangeCodes {
		wg.Add(1)
		go func(c string) {
			defer wg.Done()
			f.crawlOnExchangeFundNetUnitValue(c)
		}(code)
		if _, ok := parsedStock[code]; !ok {
			wg.Add(1)
			go func(c string) {
				defer wg.Done()
				f.crawlOnExchangeFundQuote(c)
			}(code)
		}
	}

	wg.Wait()
}

func computeFundRates(fund *stockdata.FollowedFund) {
	if fund.NetEstimatedUnit != nil && fund.NetUnitValuePrev != nil && *fund.NetUnitValuePrev > 0 {
		rate := (*(fund.NetEstimatedUnit) - *(fund.NetUnitValuePrev)) / *(fund.NetUnitValuePrev) * 100
		rate = mathutil.RoundToFloat(rate, 2)
		fund.NetEstimatedRate = &rate
	} else if fund.NetUnitValue != nil && fund.NetEstimatedUnit != nil && *fund.NetUnitValue > 0 {
		rate := (*(fund.NetEstimatedUnit) - *(fund.NetUnitValue)) / *(fund.NetUnitValue) * 100
		rate = mathutil.RoundToFloat(rate, 2)
		fund.NetEstimatedRate = &rate
	}
	if fund.NetActualRate == nil && fund.NetUnitValue != nil && fund.NetUnitValuePrev != nil && *fund.NetUnitValuePrev > 0 {
		estimatedDate := ""
		if fund.NetEstimatedTime != "" {
			parts := strings.SplitN(fund.NetEstimatedTime, " ", 2)
			estimatedDate = parts[0]
		}
		isNetValueUpdated := false
		if estimatedDate != "" {
			isNetValueUpdated = fund.NetUnitValueDate >= estimatedDate
		} else {
			isNetValueUpdated = fund.NetUnitValueDate == time.Now().Format("2006-01-02")
		}
		if isNetValueUpdated {
			rate := (*(fund.NetUnitValue) - *(fund.NetUnitValuePrev)) / *(fund.NetUnitValuePrev) * 100
			rate = mathutil.RoundToFloat(rate, 2)
			fund.NetActualRate = &rate
		}
	}
}

func mergeFundBasicDefaults(fund *stockdata.FollowedFund) {
	if fund.NetUnitValue == nil && fund.FundBasic.NetUnitValue != nil {
		fund.NetUnitValue = fund.FundBasic.NetUnitValue
	}
	if fund.NetUnitValueDate == "" && fund.FundBasic.NetUnitValueDate != "" {
		fund.NetUnitValueDate = fund.FundBasic.NetUnitValueDate
	}
	if fund.NetEstimatedUnit == nil && fund.FundBasic.NetEstimatedUnit != nil {
		fund.NetEstimatedUnit = fund.FundBasic.NetEstimatedUnit
	}
	if fund.NetEstimatedTime == "" && fund.FundBasic.NetEstimatedTime != "" {
		fund.NetEstimatedTime = fund.FundBasic.NetEstimatedTime
	}
	if fund.NetAccumulated == nil && fund.FundBasic.NetAccumulated != nil {
		fund.NetAccumulated = fund.FundBasic.NetAccumulated
	}
}

func (f *FundApi) GetFollowedFundPaged(pageIndex, pageSize int, keyword string) *stockdata.FollowedFundPagedResult {
	if pageIndex <= 0 {
		pageIndex = 1
	}
	if pageSize <= 0 {
		pageSize = 4
	}

	query := db.Dao.Model(&stockdata.FollowedFund{})
	if keyword != "" {
		kw := "%" + keyword + "%"
		query = query.Joins("LEFT JOIN fund_basic ON fund_basic.code = followed_fund.code").
			Where("followed_fund.code LIKE ? OR followed_fund.name LIKE ? OR fund_basic.full_name LIKE ?", kw, kw, kw)
	}

	var totalCount int64
	query.Count(&totalCount)

	totalPages := int(math.Ceil(float64(totalCount) / float64(pageSize)))
	if totalPages == 0 {
		totalPages = 1
	}

	var funds []stockdata.FollowedFund
	offset := (pageIndex - 1) * pageSize
	if keyword != "" {
		kw := "%" + keyword + "%"
		db.Dao.Preload("FundBasic").
			Joins("LEFT JOIN fund_basic ON fund_basic.code = followed_fund.code").
			Where("followed_fund.code LIKE ? OR followed_fund.name LIKE ? OR fund_basic.full_name LIKE ?", kw, kw, kw).
			Offset(offset).Limit(pageSize).Find(&funds)
	} else {
		db.Dao.Preload("FundBasic").Offset(offset).Limit(pageSize).Find(&funds)
	}

	if len(funds) > 0 {
		f.batchCrawlFundData(funds)

		var codes []string
		for _, fund := range funds {
			codes = append(codes, fund.Code)
		}
		var updatedFunds []stockdata.FollowedFund
		db.Dao.Preload("FundBasic").Where("code IN ?", codes).Find(&updatedFunds)

		for i := range updatedFunds {
			mergeFundBasicDefaults(&updatedFunds[i])
			computeFundRates(&updatedFunds[i])
		}
		funds = updatedFunds
	}

	if funds == nil {
		funds = []stockdata.FollowedFund{}
	}

	return &stockdata.FollowedFundPagedResult{
		Items:      funds,
		TotalCount: totalCount,
		PageIndex:  pageIndex,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}
}

func (f *FundApi) FollowFund(fundCode string) string {
	var fund stockdata.FundBasic
	db.Dao.Where("code=?", fundCode).First(&fund)
	if fund.Code == "" || fund.Company == "" {
		crawled, err := f.CrawlFundBasic(fundCode)
		if err != nil || crawled == nil {
			if fund.Code == "" {
				return "基金信息不存在或获取失败"
			}
		} else {
			fund = *crawled
		}
	}
	follow := &stockdata.FollowedFund{
		Code: fundCode,
		Name: fund.Name,
	}
	err := db.Dao.Model(follow).Where("code = ?", fundCode).FirstOrCreate(follow, "code", fund.Code).Error
	if err != nil {
		return "关注失败"
	}
	return "关注成功"
}

func (f *FundApi) UnFollowFund(fundCode string) string {
	var fund stockdata.FollowedFund
	db.Dao.Where("code=?", fundCode).First(&fund)
	if fund.Code != "" {
		err := db.Dao.Model(&fund).Delete(&fund).Error
		if err != nil {
			return "取消关注失败"
		}
		return "取消关注成功"
	} else {
		return "基金信息不存在"
	}
}

func (f *FundApi) AllFund() {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("AllFund panic: %v", r)
		}
	}()

	response, err := f.client.SetTimeout(time.Duration(f.config.CrawlTimeOut)*time.Second).R().
		SetHeader("User-Agent", stockdata.RandomUA()).
		SetHeader("Referer", "https://fund.eastmoney.com/").
		Get("https://fund.eastmoney.com/allfund.html")
	if err != nil {
		return
	}
	htmlContent := textutil.GB18030ToUTF8(response.Body())

	doc, err := goquery.NewDocumentFromReader(strings.NewReader(htmlContent))
	if err != nil {
		logger.SugaredLogger.Errorf("AllFund parse HTML error: %v", err)
		return
	}
	cnt := 0
	doc.Find("ul.num_right li").Each(func(i int, s *goquery.Selection) {
		text := strutil.SplitEx(s.Text(), "|", true)
		if len(text) > 0 {
			cnt++
			name := text[0]
			str := strutil.SplitAndTrim(name, "）", "（", "）")
			fund := &stockdata.FundBasic{
				Code: str[0],
				Name: str[1],
			}
			count := int64(0)
			db.Dao.Model(fund).Where("code=?", fund.Code).Count(&count)
			if count == 0 {
				db.Dao.Create(fund)
			}
		}
	})
}
