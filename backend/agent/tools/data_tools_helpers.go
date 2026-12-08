package tools

import (
	"fmt"
	"strings"

	fakeUserAgent "github.com/lib4u/fake-useragent"
	"github.com/tidwall/gjson"
	httpclient "go-stock/backend/data/httpclient"
	newsapi "go-stock/backend/data/news"
	"go-stock/backend/logger"
)

// 本文件汇总 GetAllDataTools 拆分后各组共用的辅助函数与内部数据结构。
// 它们被多个注入组调用，因此不随某一组走。

// fetchUplimitData 拉取涨停梯队数据；date 为空时自动回退到最近有数据的交易日。
// 返回值二参为实际数据日期（回退后可能与入参 date 不同），调用方须用它标注输出。
func fetchUplimitData(date string) (map[string]any, string, error) {
	result, actualDate := newsapi.NewMarketNewsApi().GetUplimitHotSmart(date, 20)
	if result == nil || result["code"] == nil {
		return nil, actualDate, fmt.Errorf("获取涨停梯队数据失败")
	}
	code, _ := result["code"].(float64)
	if int(code) != 20000 {
		msg, _ := result["message"].(string)
		return nil, actualDate, fmt.Errorf("获取涨停梯队数据失败: %s", msg)
	}
	dataMap, ok := result["data"].(map[string]any)
	if !ok {
		return nil, actualDate, fmt.Errorf("涨停梯队数据格式异常")
	}
	return dataMap, actualDate, nil
}

func floatOrDefault(val any) float64 {
	if f, ok := val.(float64); ok {
		return f
	}
	return 0
}

func getPlatesStr(stockInfo map[string]any, code string) string {
	if si, ok := stockInfo[code].(map[string]any); ok {
		if pa, ok := si["plates"].([]any); ok {
			var ps []string
			for _, p := range pa {
				ps = append(ps, fmt.Sprintf("%v", p))
			}
			return strings.Join(ps, ",")
		}
	}
	return ""
}

func getStockNameFromPlateStocks(plateStocks map[string]any, code string) string {
	for _, pStocks := range plateStocks {
		if arr, ok := pStocks.([]any); ok {
			for _, s := range arr {
				if sm, ok := s.(map[string]any); ok {
					if sm["stock_code"] == code {
						name, _ := sm["stock_name"].(string)
						return name
					}
				}
			}
		}
	}
	return ""
}

func marketSentiment(upCount, downCount int) string {
	ratio := float64(upCount) / float64(upCount+downCount)
	if ratio > 0.7 {
		return "极度乐观"
	} else if ratio > 0.6 {
		return "乐观"
	} else if ratio > 0.4 {
		return "中性"
	} else if ratio > 0.3 {
		return "悲观"
	} else {
		return "极度悲观"
	}
}

func parseStockCodesFromArgs(args string, mainField string) []string {
	var codes []string
	mainCode := gjson.Get(args, mainField).String()
	if mainCode != "" {
		for _, c := range strings.Split(mainCode, ",") {
			c = strings.TrimSpace(c)
			if c != "" {
				codes = append(codes, c)
			}
		}
	}
	codesArr := gjson.Get(args, "stockCodes").Array()
	for _, c := range codesArr {
		code := strings.TrimSpace(c.String())
		if code != "" {
			codes = append(codes, code)
		}
	}
	return codes
}

func parseInt(s string) (int, error) {
	var result int
	for _, c := range s {
		if c >= '0' && c <= '9' {
			result = result*10 + int(c-'0')
		}
	}
	return result, nil
}

// agentIntArg 解析工具参数中的整型字段：<=0 时取默认值，超过 maxValue（>0 时）则截断。
func agentIntArg(args, key string, defaultValue, maxValue int) int {
	value := int(gjson.Get(args, key).Int())
	if value <= 0 {
		value = defaultValue
	}
	if maxValue > 0 && value > maxValue {
		value = maxValue
	}
	return value
}

type APIResponse struct {
	Code int     `json:"code"`
	Msg  string  `json:"msg"`
	Data APIData `json:"data"`
}

type APIData struct {
	IndexQuote    []APIIndexQuote `json:"index_quote"`
	UpDownDis     APIUpDownDis    `json:"up_down_dis"`
	PurchaseToday []APIPurchase   `json:"purchase_today"`
}

type APIIndexQuote struct {
	SecuCode string  `json:"secu_code" md:"指数代码"`
	SecuName string  `json:"secu_name" md:"指数名称"`
	LastPx   float64 `json:"last_px" md:"最新价格"`
	Change   float64 `json:"change" md:"涨跌"`
	ChangePx float64 `json:"change_px" md:"涨跌点数"`
	UpNum    int     `json:"up_num" md:"上涨家数"`
	DownNum  int     `json:"down_num" md:"下跌家数"`
	FlatNum  int     `json:"flat_num" md:"平盘家数"`
}

type APIUpDownDis struct {
	UpNum       int     `json:"up_num" md:"涨停家数"`
	DownNum     int     `json:"down_num" md:"跌停家数"`
	AverageRise float64 `json:"average_rise" md:"平均涨幅"`
	RiseNum     int     `json:"rise_num" md:"上涨家数总计"`
	FallNum     int     `json:"fall_num" md:"下跌家数总计"`
	Down10      int     `json:"down_10" md:"跌幅8%~10%家数"`
	Down8       int     `json:"down_8" md:"跌幅6%~8%家数"`
	Down6       int     `json:"down_6" md:"跌幅4%~6%家数"`
	Down4       int     `json:"down_4" md:"跌幅2%~4%家数"`
	Down2       int     `json:"down_2" md:"跌幅0%~2%家数"`
	FlatNum     int     `json:"flat_num" md:"平盘家数"`
	Up2         int     `json:"up_2" md:"涨幅0%~2%家数"`
	Up4         int     `json:"up_4" md:"涨幅2%~4%家数"`
	Up6         int     `json:"up_6" md:"涨幅4%~6%家数"`
	Up8         int     `json:"up_8" md:"涨幅6%~8%家数"`
	Up10        int     `json:"up_10" md:"涨幅8%~10%家数"`
	SuspendNum  int     `json:"suspend_num" md:"停牌家数"`
	Status      bool    `json:"status" md:"状态"`
}

type APIPurchase struct {
	SecuCode     string   `json:"secu_code"`
	SecuName     string   `json:"secu_name"`
	SecuCodeFull string   `json:"SecuCode"`
	IPOPrice     float64  `json:"ipo_price"`
	IPOPE        float64  `json:"ipo_pe"`
	AllotMax     int      `json:"allot_max"`
	LotRate      *float64 `json:"lot_rate"`
}

func getMarketDataContent() (string, error) {
	client := httpclient.SharedHTTPClient
	apiURL := "https://x-quote.cls.cn/quote/index/home?app=CailianpressWeb&os=web&sv=8.4.6"

	uaGen, err := fakeUserAgent.New()
	if err != nil {
		uaGen, _ = fakeUserAgent.New()
	}
	ua := uaGen.GetRandom()

	var apiResp APIResponse
	resp, err := client.R().
		SetHeader("User-Agent", ua).
		SetResult(&apiResp).
		Get(apiURL)

	if err != nil {
		return "", fmt.Errorf("调用API失败: %v", err)
	}

	if resp.StatusCode() != 200 || apiResp.Code != 200 {
		return "", fmt.Errorf("API返回错误: 状态码=%d, 错误信息=%s", resp.StatusCode(), apiResp.Msg)
	}

	content := strings.Builder{}
	content.WriteString("# 市场行情数据\r\n\r\n")

	content.WriteString("## 指数行情\r\n\r\n")
	content.WriteString("| 指数代码 | 指数名称 | 最新价格 | 涨跌(%) | 涨跌点数 | 上涨家数 | 下跌家数 | 平盘家数 |\r\n")
	content.WriteString("|----------|----------|----------|---------|----------|----------|----------|----------|\r\n")
	for _, index := range apiResp.Data.IndexQuote {
		content.WriteString(fmt.Sprintf("| %s | %s | %.2f | %.2f | %.2f | %d | %d | %d |\r\n",
			index.SecuCode, index.SecuName, index.LastPx, index.Change*100, index.ChangePx,
			index.UpNum, index.DownNum, index.FlatNum))
	}

	content.WriteString("\r\n## 涨跌分布\r\n\r\n")
	content.WriteString("| 涨停家数 | 跌停家数 | 平均涨幅(%) | 上涨家数总计 | 下跌家数总计 |\r\n")
	content.WriteString("|----------|----------|-------------|--------------|--------------|\r\n")
	content.WriteString(fmt.Sprintf("| %d | %d | %.2f | %d | %d |\r\n",
		apiResp.Data.UpDownDis.UpNum, apiResp.Data.UpDownDis.DownNum, apiResp.Data.UpDownDis.AverageRise*100,
		apiResp.Data.UpDownDis.RiseNum, apiResp.Data.UpDownDis.FallNum))

	content.WriteString("\r\n### 跌幅分布\r\n\r\n")
	content.WriteString("| 跌幅8%~10% | 跌幅6%~8% | 跌幅4%~6% | 跌幅2%~4% | 跌幅0%~2% |\r\n")
	content.WriteString("|-----------|-----------|-----------|-----------|-----------|\r\n")
	content.WriteString(fmt.Sprintf("| %d | %d | %d | %d | %d |\r\n",
		apiResp.Data.UpDownDis.Down10, apiResp.Data.UpDownDis.Down8, apiResp.Data.UpDownDis.Down6,
		apiResp.Data.UpDownDis.Down4, apiResp.Data.UpDownDis.Down2))

	content.WriteString("\r\n### 涨幅分布\r\n\r\n")
	content.WriteString("| 涨幅0%~2% | 涨幅2%~4% | 涨幅4%~6% | 涨幅6%~8% | 涨幅8%~10% |\r\n")
	content.WriteString("|-----------|-----------|-----------|-----------|------------|\r\n")
	content.WriteString(fmt.Sprintf("| %d | %d | %d | %d | %d |\r\n",
		apiResp.Data.UpDownDis.Up2, apiResp.Data.UpDownDis.Up4, apiResp.Data.UpDownDis.Up6,
		apiResp.Data.UpDownDis.Up8, apiResp.Data.UpDownDis.Up10))

	content.WriteString("\r\n### 其他统计\r\n\r\n")
	content.WriteString(fmt.Sprintf("- 平盘家数: %d\r\n", apiResp.Data.UpDownDis.FlatNum))
	content.WriteString(fmt.Sprintf("- 停牌家数: %d\r\n", apiResp.Data.UpDownDis.SuspendNum))

	content.WriteString("\r\n## 今日申购\r\n\r\n")
	if len(apiResp.Data.PurchaseToday) > 0 {
		content.WriteString("| 股票代码 | 股票名称 | 申购价格 | 申购PE | 最大申购数量 | 中签率(%) |\r\n")
		content.WriteString("|----------|----------|----------|--------|--------------|-----------|\r\n")
		for _, purchase := range apiResp.Data.PurchaseToday {
			lotRate := "-"
			if purchase.LotRate != nil {
				lotRate = fmt.Sprintf("%.2f", *purchase.LotRate)
			}
			content.WriteString(fmt.Sprintf("| %s | %s | %.2f | %.2f | %d | %s |\r\n",
				purchase.SecuCode, purchase.SecuName, purchase.IPOPrice, purchase.IPOPE,
				purchase.AllotMax, lotRate))
		}
	} else {
		content.WriteString("今日无新股申购\r\n")
	}

	logger.SugaredLogger.Debug("%s", content.String())
	return content.String(), nil
}

// mutualTypeName 将 MUTUAL_TYPE 代码翻译为中文名称
// 001=沪股通十大成交股, 002=港股通(沪)十大成交股, 003=深股通十大成交股, 004=港股通(深)十大成交股
func mutualTypeName(code string) string {
	switch code {
	case "001":
		return "沪股通十大成交股"
	case "002":
		return "港股通(沪)十大成交股"
	case "003":
		return "深股通十大成交股"
	case "004":
		return "港股通(深)十大成交股"
	default:
		return code
	}
}
