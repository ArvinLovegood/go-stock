package news

import (
	"encoding/json"
	"fmt"
	stockdata "go-stock/backend/data"
	"go-stock/backend/logger"
	"io"
	"net/http"
	"strings"
	"time"
)

// ClsMarketApi 财联社市场数据接口
type ClsMarketApi struct{}

func NewClsMarketApi() *ClsMarketApi {
	return &ClsMarketApi{}
}

// GetMarketEmotion 获取市场情绪数据
func (a *ClsMarketApi) GetMarketEmotion() (*stockdata.MarketEmotion, error) {
	url := "https://x-quote.cls.cn/v2/quote/a/stock/emotion?app=CailianpressWeb&os=web&sv=8.7.9"
	body, err := a.httpGet(url)
	if err != nil {
		logger.SugaredLogger.Errorf("获取市场情绪数据失败: %v", err)
		return nil, err
	}
	var resp struct {
		Code int                     `json:"code"`
		Msg  string                  `json:"msg"`
		Data stockdata.MarketEmotion `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.SugaredLogger.Errorf("解析市场情绪数据失败: %v", err)
		return nil, err
	}
	return &resp.Data, nil
}

// GetIndexQuotes 获取A股主要指数行情（来源于财联社首页API）
func (a *ClsMarketApi) GetIndexQuotes() ([]stockdata.IndexQuoteItem, error) {
	url := "https://x-quote.cls.cn/quote/index/home?app=CailianpressWeb&os=web&sv=8.7.9"
	body, err := a.httpGet(url)
	if err != nil {
		logger.SugaredLogger.Errorf("获取指数行情失败: %v", err)
		return nil, err
	}
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
		Data struct {
			IndexQuote []stockdata.IndexQuoteItem `json:"index_quote"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		logger.SugaredLogger.Errorf("解析指数行情失败: %v", err)
		return nil, err
	}
	return resp.Data.IndexQuote, nil
}

// GetIndexTline 获取指数分时数据
// date 格式: "2026-07-22" 或 "20260722"
func (a *ClsMarketApi) GetIndexTline(date string) (*stockdata.IndexTlineResult, error) {
	dateStr := strings.ReplaceAll(date, "-", "")
	if len(dateStr) != 8 {
		dateStr = time.Now().Format("20060102")
	}

	// 尝试获取指定日期数据，若为空(非交易日)则回溯最近7天
	data, usedDateStr := a.fetchTlineDataWithFallback(dateStr)

	result := &stockdata.IndexTlineResult{
		Date:  fmt.Sprintf("%s-%s-%s", usedDateStr[:4], usedDateStr[4:6], usedDateStr[6:8]),
		Items: data,
	}
	for _, item := range data {
		result.TotalBalance += item.BusinessBalance
	}

	// 回溯查找上一交易日成交额
	if result.TotalBalance > 0 {
		parsedDate, pErr := time.Parse("20060102", usedDateStr)
		if pErr == nil {
			for i := 1; i <= 7; i++ {
				prevDate := parsedDate.AddDate(0, 0, -i)
				prevDateStr := prevDate.Format("20060102")
				prevBalance, ok := a.fetchTotalBalance(prevDateStr)
				if ok && prevBalance > 0 {
					result.PrevBalance = prevBalance
					result.BalanceChange = result.TotalBalance - prevBalance
					if prevBalance > 0 {
						result.BalanceChangePct = result.BalanceChange / prevBalance * 100
					}
					break
				}
			}
		}
	}

	return result, nil
}

// fetchTlineDataWithFallback 获取 tline 数据，若指定日期为空则回溯最近交易日
func (a *ClsMarketApi) fetchTlineDataWithFallback(dateStr string) ([]stockdata.IndexTlineItem, string) {
	// 先尝试指定日期
	data := a.fetchTlineData(dateStr)
	if len(data) > 0 {
		return data, dateStr
	}
	// 回溯最近7天
	parsedDate, err := time.Parse("20060102", dateStr)
	if err != nil {
		return nil, dateStr
	}
	for i := 1; i <= 7; i++ {
		prevDate := parsedDate.AddDate(0, 0, -i)
		prevDateStr := prevDate.Format("20060102")
		prevData := a.fetchTlineData(prevDateStr)
		if len(prevData) > 0 {
			return prevData, prevDateStr
		}
	}
	return nil, dateStr
}

// fetchTlineData 获取指定日期的 tline 数据
func (a *ClsMarketApi) fetchTlineData(dateStr string) []stockdata.IndexTlineItem {
	url := fmt.Sprintf(
		"https://x-quote.cls.cn/quote/index/tline?app=CailianpressWeb&date=%s&os=web&sv=8.7.9",
		dateStr,
	)
	body, err := a.httpGet(url)
	if err != nil {
		return nil
	}
	var resp struct {
		Code int                        `json:"code"`
		Data []stockdata.IndexTlineItem `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil
	}
	return resp.Data
}

// fetchTotalBalance 获取指定日期的总成交额
func (a *ClsMarketApi) fetchTotalBalance(dateStr string) (float64, bool) {
	data := a.fetchTlineData(dateStr)
	if len(data) == 0 {
		return 0, false
	}
	var total float64
	for _, item := range data {
		total += item.BusinessBalance
	}
	return total, total > 0
}

// GetSectorAnchors 获取板块异动时间点
// date 格式: "2026-07-22" 或 "20260722"
func (a *ClsMarketApi) GetSectorAnchors(date string) ([]stockdata.SectorAnchor, error) {
	dateStr := strings.ReplaceAll(date, "-", "")
	if len(dateStr) != 8 {
		dateStr = time.Now().Format("20060102")
	}

	// 尝试指定日期，若为空(非交易日)则回溯最近7天
	data := a.fetchSectorAnchors(dateStr)
	if len(data) > 0 {
		return data, nil
	}
	parsedDate, pErr := time.Parse("20060102", dateStr)
	if pErr == nil {
		for i := 1; i <= 7; i++ {
			prevDate := parsedDate.AddDate(0, 0, -i)
			prevDateStr := prevDate.Format("20060102")
			prevData := a.fetchSectorAnchors(prevDateStr)
			if len(prevData) > 0 {
				return prevData, nil
			}
		}
	}
	return nil, nil
}

// fetchSectorAnchors 获取指定日期的板块异动数据
func (a *ClsMarketApi) fetchSectorAnchors(dateStr string) []stockdata.SectorAnchor {
	dateFormatted := fmt.Sprintf("%s-%s-%s", dateStr[:4], dateStr[4:6], dateStr[6:8])
	url := fmt.Sprintf(
		"https://www.cls.cn/v3/transaction/anchor?app=CailianpressWeb&cdate=%s&os=web&sv=8.7.9",
		dateFormatted,
	)
	body, err := a.httpGet(url)
	if err != nil {
		return nil
	}
	var resp struct {
		Errno int                      `json:"errno"`
		Msg   string                   `json:"msg"`
		Data  []stockdata.SectorAnchor `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil
	}
	return resp.Data
}

func (a *ClsMarketApi) httpGet(url string) ([]byte, error) {
	client := &http.Client{Timeout: 10 * time.Second}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", stockdata.RandomUA())
	req.Header.Set("Referer", "https://www.cls.cn/finance")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	return io.ReadAll(resp.Body)
}
