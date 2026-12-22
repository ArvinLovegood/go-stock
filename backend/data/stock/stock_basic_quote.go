package stock

import (
	"encoding/json"
	"fmt"
	stockdata "go-stock/backend/data"
	stockcode "go-stock/backend/data/code"
	klineapi "go-stock/backend/data/kline"
	textutil "go-stock/backend/data/textutil"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"io/ioutil"
	"strings"
	"time"

	"github.com/duke-git/lancet/v2/slice"
	"github.com/duke-git/lancet/v2/strutil"
)

func (receiver StockDataApi) GetIndexBasic() {
	res := &stockdata.TushareStockBasicResponse{}
	fields := "ts_code,name,market,publisher,category,base_date,base_point,list_date,fullname,index_type,weight_rule,desc"
	_, err := receiver.client.R().
		SetHeader("content-type", "application/json").
		SetBody(&stockdata.TushareRequest{
			ApiName: "index_basic",
			Token:   receiver.config.TushareToken,
			Params:  nil,
			Fields:  fields}).
		SetResult(res).
		Post(tushareApiUrl)
	if err != nil {
		logger.SugaredLogger.Error(err.Error())
		return
	}
	if res.Code != 0 {
		logger.SugaredLogger.Error(res.Msg)
		return
	}
	//ioutil.WriteFile("index_basic.json", resp.Body(), 0666)

	for _, item := range res.Data.Items {
		data := map[string]any{}
		for _, field := range strings.Split(fields, ",") {
			idx := slice.IndexOf(res.Data.Fields, field)
			if idx == -1 {
				continue
			}
			data[field] = item[idx]
		}
		index := &stockdata.IndexBasic{}
		jsonData, _ := json.Marshal(data)
		err := json.Unmarshal(jsonData, index)
		if err != nil {
			continue
		}
		index.ID = 0
		db.Dao.Model(&stockdata.IndexBasic{}).FirstOrCreate(index, &stockdata.IndexBasic{TsCode: index.TsCode}).Where("ts_code = ?", index.TsCode).Updates(index)
	}

}

// map转换为结构体

func (receiver StockDataApi) GetStockBaseInfo() {
	res := &stockdata.TushareStockBasicResponse{}
	fields := "ts_code,symbol,name,area,industry,cnspell,market,list_date,act_name,act_ent_type,fullname,exchange,list_status,curr_type,enname,delist_date,is_hs"
	resp, err := receiver.client.R().
		SetHeader("content-type", "application/json").
		SetBody(&stockdata.TushareRequest{
			ApiName: "stock_basic",
			Token:   receiver.config.TushareToken,
			Params:  nil,
			Fields:  fields,
		}).
		SetResult(res).
		Post(tushareApiUrl)
	//logger.SugaredLogger.Infof("GetStockBaseInfo %s", string(resp.Body()))
	ioutil.WriteFile("stock_basic.json", resp.Body(), 0666)
	//logger.SugaredLogger.Infof("GetStockBaseInfo %+v", res)
	if err != nil {
		logger.SugaredLogger.Error(err.Error())
		return
	}
	if res.Code != 0 {
		logger.SugaredLogger.Error(res.Msg)
		return
	}
	for _, item := range res.Data.Items {
		stock := &stockdata.StockBasic{}
		data := map[string]any{}
		for _, field := range strings.Split(fields, ",") {
			//logger.SugaredLogger.Infof("field: %s", field)
			idx := slice.IndexOf(res.Data.Fields, field)
			if idx == -1 {
				continue
			}
			data[field] = item[idx]
		}
		jsonData, _ := json.Marshal(data)
		err := json.Unmarshal(jsonData, stock)
		if err != nil {
			continue
		}
		stock.ID = 0
		db.Dao.Model(&stockdata.StockBasic{}).FirstOrCreate(stock, &stockdata.StockBasic{TsCode: stock.TsCode}).Where("ts_code = ?", stock.TsCode).Updates(stock)
	}

}

func (receiver StockDataApi) GetStockCodeRealTimeData(StockCodes ...string) (*[]stockdata.StockInfo, error) {
	StockCodes = stockcode.ConvertTushareCodeToStockCodes(StockCodes)

	stockInfos := make([]stockdata.StockInfo, 0)

	// 币安 USDT-M 永续合约：独立数据源，不参与腾讯/新浪行情批取
	restCodes := make([]string, 0, len(StockCodes))
	for _, code := range StockCodes {
		if stockcode.IsBinanceFuturesCode(code) {
			if info := stockdata.StockBinanceRealtimeStockInfo(code); info != nil {
				stockInfos = append(stockInfos, *info)
				go func(si stockdata.StockInfo) {
					var count int64
					db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", si.Code).Count(&count)
					if count == 0 {
						db.Dao.Model(&stockdata.StockInfo{}).Create(&si)
					} else {
						db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", si.Code).Updates(&si)
					}
				}(*info)
			}
			continue
		}
		// Bitget 美股永续合约：独立数据源，同样不参与腾讯/新浪行情批取
		if stockcode.IsBitgetFuturesCode(code) {
			if info := stockdata.StockBitgetRealtimeStockInfo(code); info != nil {
				stockInfos = append(stockInfos, *info)
				go func(si stockdata.StockInfo) {
					var count int64
					db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", si.Code).Count(&count)
					if count == 0 {
						db.Dao.Model(&stockdata.StockInfo{}).Create(&si)
					} else {
						db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", si.Code).Updates(&si)
					}
				}(*info)
			}
			continue
		}
		restCodes = append(restCodes, code)
	}
	StockCodes = restCodes
	if len(StockCodes) == 0 {
		return &stockInfos, nil
	}

	hkcodes := slice.Filter(StockCodes, func(i int, s string) bool {
		return strutil.HasPrefixAny(s, []string{"hk", "HK", "sh", "sz", "bj", "BJ"})
	})

	if hkcodes != nil && len(hkcodes) > 0 {
		hkcodesStr := slice.JoinFunc(hkcodes, ",", func(s string) string {
			if strutil.HasPrefixAny(s, []string{"hk", "HK"}) {
				return "r_" + strings.ToLower(s)
			} else {
				return strings.ToLower(s)
			}
		})
		url := fmt.Sprintf(txStockUrl, time.Now().Unix(), hkcodesStr)
		resp, err := receiver.client.R().
			SetHeader("Host", "qt.gtimg.cn").
			SetHeader("Referer", "https://gu.qq.com/").
			SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Safari/537.36 Edg/119.0.0.0").
			Get(url)
		//logger.SugaredLogger.Infof("GetStockCodeRealTimeData %s", url)
		if err != nil {
			logger.SugaredLogger.Error(err.Error())
			return &[]stockdata.StockInfo{}, err
		}
		str := textutil.GB18030ToUTF8(resp.Body())
		dataStr := strutil.SplitAndTrim(strings.Trim(str, "\n"), ";")

		for _, data := range dataStr {
			stockData, err := ParseTxStockData(data)
			if err != nil {
				logger.SugaredLogger.Error(err.Error())
				continue
			}
			if stockData == nil {
				continue
			}
			stockInfos = append(stockInfos, *stockData)
			go func() {
				var count int64
				db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", stockData.Code).Count(&count)
				if count == 0 {
					db.Dao.Model(&stockdata.StockInfo{}).Create(stockData)
				} else {
					db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", stockData.Code).Updates(stockData)
				}
			}()
		}
	}

	szzsusCodes := slice.Filter(StockCodes, func(i int, s string) bool {
		return !strutil.HasPrefixAny(s, []string{"hk", "HK", "sh", "sz", "bj", "BJ"})
	})

	codes := slice.JoinFunc(szzsusCodes, ",", func(s string) string {
		if strings.HasPrefix(s, "us") {
			s = strings.Replace(s, "us", "gb_", 1)
		}
		if strings.HasPrefix(s, "US") {
			s = strings.Replace(s, "US", "gb_", 1)
		}
		return strings.ToLower(s)
	})

	url := fmt.Sprintf(sinaStockUrl, time.Now().Unix(), codes)
	//logger.SugaredLogger.Infof("GetStockCodeRealTimeData %s", url)
	resp, err := receiver.client.R().
		SetHeader("Host", "hq.sinajs.cn").
		SetHeader("Referer", "https://finance.sina.com.cn/").
		SetHeader("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/119.0.0.0 Safari/537.36 Edg/119.0.0.0").
		Get(url)
	if err != nil {
		logger.SugaredLogger.Error(err.Error())
	}

	if err == nil {
		str := textutil.GB18030ToUTF8(resp.Body())
		dataStr := strutil.SplitEx(str, "\n", true)

		for _, data := range dataStr {
			//logger.SugaredLogger.Info(data)
			stockData, err := ParseFullSingleStockData(data)
			//logger.SugaredLogger.Infof("GetStockCodeRealTimeData %v", stockData)
			if err != nil {
				logger.SugaredLogger.Error(err.Error())
				continue
			}
			if stockData == nil {
				continue
			}
			stockInfos = append(stockInfos, *stockData)

			go func() {
				var count int64
				db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", stockData.Code).Count(&count)
				if count == 0 {
					db.Dao.Model(&stockdata.StockInfo{}).Create(stockData)
				} else {
					db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", stockData.Code).Updates(stockData)
				}
			}()

		}
	}

	// 新浪失败或美股缺数时，用 Yahoo Finance 兜底补齐（走全球代理客户端）
	infos, retErr := receiver.fallbackUSStockInfos(StockCodes, stockInfos, err)
	return &infos, retErr
}

// normalizeUSInternalCode 美股内部代码归一：usAAPL / usaapl / gb_AAPL → gb_aapl，与新浪美股解析（hq_str_gb_xxx）口径一致
func normalizeUSInternalCode(code string) string {
	code = strings.ToLower(strings.TrimSpace(code))
	if strings.HasPrefix(code, "gb_") {
		return code
	}
	if strings.HasPrefix(code, "us") && len(code) > 2 {
		return "gb_" + code[2:]
	}
	return code
}

// isUSInternalCode 判断是否为美股内部代码（us/gb_ 前缀且带实际代码体），避免误伤同批次的 A 股代码
func isUSInternalCode(code string) bool {
	lower := strings.ToLower(strings.TrimSpace(code))
	return (strings.HasPrefix(lower, "gb_") && len(lower) > 3) || (strings.HasPrefix(lower, "us") && len(lower) > 2)
}

// fallbackUSStockInfos 新浪行情失败或美股代码缺数时，用 Yahoo Finance 批量兜底补齐。
// 兜底成功时不再向上游返回新浪的错误；两级都失败时返回新浪的原始错误。
func (receiver StockDataApi) fallbackUSStockInfos(codes []string, infos []stockdata.StockInfo, sinaErr error) ([]stockdata.StockInfo, error) {
	usCodes := slice.Filter(codes, func(i int, s string) bool {
		return isUSInternalCode(s)
	})
	if len(usCodes) == 0 {
		return infos, sinaErr
	}
	have := make(map[string]struct{}, len(infos))
	for _, info := range infos {
		have[strings.ToLower(info.Code)] = struct{}{}
	}
	missing := slice.Filter(usCodes, func(i int, s string) bool {
		_, ok := have[normalizeUSInternalCode(s)]
		return !ok
	})
	if len(missing) == 0 {
		return infos, sinaErr
	}
	// 防御性上限，避免异常代码列表打爆兜底源
	if len(missing) > 50 {
		missing = missing[:50]
	}
	yahooInfos, err := klineapi.NewYahooFinanceAPI().RealtimeQuotes(missing)
	if err != nil {
		logger.SugaredLogger.Errorf("Yahoo Finance 美股行情兜底失败: %s", err.Error())
		return infos, sinaErr
	}
	infos = append(infos, yahooInfos...)
	logger.SugaredLogger.Warnf("新浪行情缺数，已用 Yahoo Finance 兜底 %d 只美股", len(yahooInfos))
	for i := range yahooInfos {
		info := yahooInfos[i]
		go func() {
			var count int64
			db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", info.Code).Count(&count)
			if count == 0 {
				db.Dao.Model(&stockdata.StockInfo{}).Create(&info)
			} else {
				db.Dao.Model(&stockdata.StockInfo{}).Where("code = ?", info.Code).Updates(&info)
			}
		}()
	}
	return infos, nil
}
