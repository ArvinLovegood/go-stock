package tools

import (
	"fmt"
	stockdata "go-stock/backend/data"
	newsapi "go-stock/backend/data/news"
	toolkit "go-stock/backend/data/toolkit"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

func init() {
	RegisterToolHandler("GetWallstreetcnLives", handleGetWallstreetcnLives)
	RegisterToolHandler("GetWallstreetcnMarketReal", handleGetWallstreetcnMarketReal)
	RegisterToolHandler("GetWallstreetcnKline", handleGetWallstreetcnKline)
	RegisterToolHandler("GetWallstreetcnCalendar", handleGetWallstreetcnCalendar)
}

func handleGetWallstreetcnLives(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	ctx.Ch <- map[string]any{
		"code":              1,
		"question":          ctx.Question,
		"chatId":            ctx.StreamResponseID,
		"model":             ctx.Model,
		"reasoning_content": fmt.Sprintf("\r\n```\r\n🔧 开始调用工具：GetWallstreetcnLives，\n参数：%s\r\n```\r\n", funcArguments),
		"time":              time.Now().Format(time.DateTime),
	}

	channel := gjson.Get(funcArguments, "channel").String()
	limit := int(gjson.Get(funcArguments, "limit").Int())
	if channel == "" {
		channel = "global-channel"
	}
	if limit <= 0 {
		limit = 20
	}

	res := newsapi.NewWallstreetcnApi().GetLivesReadable(channel, limit)

	toolkit.AppendToolMessages(
		ctx.Messages,
		ctx.CurrentAIContent.String(),
		ctx.ReasoningContentText.String(),
		ctx.CurrentCallID,
		ctx.FuncName,
		funcArguments,
		res,
	)
	return nil
}

func handleGetWallstreetcnMarketReal(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	ctx.Ch <- map[string]any{
		"code":              1,
		"question":          ctx.Question,
		"chatId":            ctx.StreamResponseID,
		"model":             ctx.Model,
		"reasoning_content": fmt.Sprintf("\r\n```\r\n🔧 开始调用工具：GetWallstreetcnMarketReal，\n参数：%s\r\n```\r\n", funcArguments),
		"time":              time.Now().Format(time.DateTime),
	}

	prodCodesStr := gjson.Get(funcArguments, "prodCodes").String()
	var prodCodes []string
	if prodCodesStr != "" {
		prodCodes = strings.Split(prodCodesStr, ",")
	}

	res := newsapi.NewWallstreetcnApi().GetMarketRealReadable(prodCodes)

	toolkit.AppendToolMessages(
		ctx.Messages,
		ctx.CurrentAIContent.String(),
		ctx.ReasoningContentText.String(),
		ctx.CurrentCallID,
		ctx.FuncName,
		funcArguments,
		res,
	)
	return nil
}

func handleGetWallstreetcnKline(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	ctx.Ch <- map[string]any{
		"code":              1,
		"question":          ctx.Question,
		"chatId":            ctx.StreamResponseID,
		"model":             ctx.Model,
		"reasoning_content": fmt.Sprintf("\r\n```\r\n🔧 开始调用工具：GetWallstreetcnKline，\n参数：%s\r\n```\r\n", funcArguments),
		"time":              time.Now().Format(time.DateTime),
	}

	prodCode := gjson.Get(funcArguments, "prodCode").String()
	periodType := int(gjson.Get(funcArguments, "periodType").Int())
	limit := int(gjson.Get(funcArguments, "limit").Int())
	if prodCode == "" {
		prodCode = "XAUUSD.OTC"
	}
	if periodType <= 0 {
		periodType = 300
	}
	if limit <= 0 {
		limit = 50
	}

	res := newsapi.NewWallstreetcnApi().GetKlineReadable(prodCode, periodType, limit)

	toolkit.AppendToolMessages(
		ctx.Messages,
		ctx.CurrentAIContent.String(),
		ctx.ReasoningContentText.String(),
		ctx.CurrentCallID,
		ctx.FuncName,
		funcArguments,
		res,
	)
	return nil
}

func handleGetWallstreetcnCalendar(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	ctx.Ch <- map[string]any{
		"code":              1,
		"question":          ctx.Question,
		"chatId":            ctx.StreamResponseID,
		"model":             ctx.Model,
		"reasoning_content": fmt.Sprintf("\r\n```\r\n🔧 开始调用工具：GetWallstreetcnCalendar，\n参数：%s\r\n```\r\n", funcArguments),
		"time":              time.Now().Format(time.DateTime),
	}

	days := int(gjson.Get(funcArguments, "days").Int())
	if days <= 0 {
		days = 3
	}

	res := newsapi.NewWallstreetcnApi().GetCalendarReadable(days)

	toolkit.AppendToolMessages(
		ctx.Messages,
		ctx.CurrentAIContent.String(),
		ctx.ReasoningContentText.String(),
		ctx.CurrentCallID,
		ctx.FuncName,
		funcArguments,
		res,
	)
	return nil
}
