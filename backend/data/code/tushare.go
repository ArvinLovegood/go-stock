package code

import (
	"strings"

	"github.com/duke-git/lancet/v2/slice"
	"github.com/duke-git/lancet/v2/strutil"

	"go-stock/backend/data/textutil"
)

// ConvertStockCodeToTushareCode 将股票代码转换为tushare的股票代码
func ConvertStockCodeToTushareCode(stockCode string) string {
	//提取非数字
	if strutil.HasPrefixAny(stockCode, []string{"SH", "sh", "SZ", "sz", "BJ", "bj", "HK", "hk"}) {
		stockCode = textutil.RemoveAllNonDigitChar(stockCode) + "." + strings.ToUpper(textutil.RemoveAllDigitChar(stockCode))
	}
	return stockCode
}

// ConvertTushareCodeToStockCode 将tushare股票代码转换为的普通股票代码
func ConvertTushareCodeToStockCode(stockCode string) string {
	//提取非数字
	stockCode = strings.ToLower(textutil.RemoveAllDigitChar(stockCode)) + textutil.RemoveAllNonDigitChar(stockCode)
	return strings.ReplaceAll(stockCode, ".", "")
}

func ConvertTushareCodeToStockCodes(a []string) []string {
	return slice.Map(a, func(i int, s string) string {
		return ConvertTushareCodeToStockCode(s)
	})
}
