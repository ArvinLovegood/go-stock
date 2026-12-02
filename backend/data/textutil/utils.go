package textutil

import (
	"bytes"
	_ "embed"
	"go-stock/backend/logger"
	"io"
	"regexp"
	"strings"

	"github.com/PuerkitoBio/goquery"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/transform"
)

// @Author spark
// @Date 2025/2/13 13:08
// @Desc
//-----------------------------------------------------------------------------------

// SensitiveWords 敏感词，词库来自同目录 sensitive_words.txt（构建时嵌入）
//
//go:embed sensitive_words.txt
var sensitiveWordsTxt string

var SensitiveWords = strings.Split(sensitiveWordsTxt, "\n")

// ReplaceSensitiveWords 过滤敏感词
func ReplaceSensitiveWords(text string) string {
	for _, word := range SensitiveWords {
		if strings.Contains(text, word) {
			text = strings.ReplaceAll(text, word, "")
		}
	}
	return text
}

// RemoveAllBlankChar  使用正则表达式移除字符串中的空白字符
func RemoveAllBlankChar(s string) string {
	return removeAllSpaces(s)
}
func removeAllSpaces(s string) string {
	re := regexp.MustCompile(`\s`)
	return re.ReplaceAllString(s, "")
}

// RemoveAllNonDigitChar 去除所有非数字字符
func RemoveAllNonDigitChar(s string) string {
	re := regexp.MustCompile(`\D`)
	return re.ReplaceAllString(s, "")
}

// RemoveAllDigitChar 去除所有数字字符
func RemoveAllDigitChar(s string) string {
	re := regexp.MustCompile(`\d`)
	return re.ReplaceAllString(s, "")
}

func GetTableMarkdown(document *goquery.Document, waitVisible string, markdown *strings.Builder) {
	document.Find(waitVisible).First().Find("tr").Each(func(index int, item *goquery.Selection) {
		row := ""
		item.Find("th, td").Each(func(i int, cell *goquery.Selection) {
			text := cell.Children().FilterFunction(func(i int, s *goquery.Selection) bool {
				return isVisible(s)
			}).Text()
			if text == "" {
				text = cell.Text()
			}

			row += "|" + text
		})
		row += "|"

		if index == 0 {
			// Header row
			markdown.WriteString(row + "\n")
			// Separator row
			separator := ""
			item.Find("th, td").Each(func(i int, cell *goquery.Selection) {
				separator += "|---"
			})
			markdown.WriteString(separator + "|\n")
		} else {
			// Data row
			markdown.WriteString(row + "\n")
		}
	})
	logger.SugaredLogger.Infof("\n%s", markdown.String())
}

// isVisible 函数用于判断元素是否可见
func isVisible(s *goquery.Selection) bool {
	// 检查 display 属性
	display, _ := s.Attr("style")
	if strings.Contains(strings.ToLower(display), "display: none") {
		return false
	}
	// 检查 visibility 属性
	if strings.Contains(strings.ToLower(display), "visibility: hidden") {
		return false
	}
	// 检查 opacity 属性
	if strings.Contains(strings.ToLower(display), "opacity: 0") {
		return false
	}
	return true
}

// GB18030ToUTF8 GB18030 转换为 UTF8（新浪 / 腾讯 / 东方财富等行情接口响应体的解码）
func GB18030ToUTF8(bs []byte) string {
	reader := transform.NewReader(bytes.NewReader(bs), simplifiedchinese.GB18030.NewDecoder())
	d, err := io.ReadAll(reader)
	if err != nil {
		panic(err)
	}
	return string(d)
}
