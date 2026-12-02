package tools

import (
	"fmt"
	stockdata "go-stock/backend/data"
	newsapi "go-stock/backend/data/news"
	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/logger"

	"github.com/tidwall/gjson"
)

func init() {
	RegisterToolHandler("GetBloombergMarketNews", handleBloombergMarketNews)
}

func handleBloombergMarketNews(o *stockdata.OpenAi, args string, ctx *toolkit.ToolContext) error {
	stockdata.SendToolCallLog(ctx, "GetBloombergMarketNews", args)
	limit := 0
	value := gjson.Get(args, "limit")
	if value.Exists() {
		limit = int(value.Int())
		if limit == 0 {
			toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, args, "新闻条数必须在 1 至 20 之间")
			return nil
		}
	}
	result, err := newsapi.NewBloombergNewsAPI().MarketNewsForAI(limit)
	if err != nil {
		logger.SugaredLogger.Warnf("获取彭博市场新闻失败: %v", err)
		result = fmt.Sprintf("获取彭博市场新闻失败: %v", err)
	}
	toolkit.AppendToolMessages(ctx.Messages, ctx.CurrentAIContent.String(), ctx.ReasoningContentText.String(), ctx.CurrentCallID, ctx.FuncName, args, result)
	return nil
}
