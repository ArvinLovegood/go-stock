package futures

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/tidwall/gjson"

	stockdata "go-stock/backend/data"
	toolkit "go-stock/backend/data/toolkit"
)

// 币润（bi.run）快讯 AI 工具 handler 与共享 markdown 构建。
// 与 OKX/币安（tool_okx.go/tool_binance.go）同模式：供 OpenAI 直连工具（data.RegisterToolHandler）
// 与 eino Agent 工具（agent/tools）共用，两条链路输出一致。
// bi.run 为免密钥公开接口，无需凭证门槛；输出标注数据来源与时效。

// BiRunNewsMarkdown 生成币润快讯 markdown（入参为工具 JSON 参数）。
// query 非空走关键词搜索（近 30 天快讯 + 最新文章）；否则按 频道/交易所/币种 拉最新快讯。
func BiRunNewsMarkdown(funcArguments string) (string, error) {
	query := strings.TrimSpace(gjson.Get(funcArguments, "query").String())
	channel := strings.ToLower(strings.TrimSpace(gjson.Get(funcArguments, "channel").String()))
	exchange := strings.ToLower(strings.TrimSpace(gjson.Get(funcArguments, "exchange").String()))
	coin := strings.ToUpper(strings.TrimSpace(gjson.Get(funcArguments, "coin").String()))
	limit := int(gjson.Get(funcArguments, "limit").Int())
	if limit <= 0 {
		limit = 20
	}
	if limit > 50 {
		limit = 50
	}

	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	if query != "" {
		return birunSearchMarkdown(ctx, query, limit)
	}
	return birunListMarkdown(ctx, channel, exchange, coin, limit)
}

// birunListMarkdown 最新快讯列表。
func birunListMarkdown(ctx context.Context, channel, exchange, coin string, limit int) (string, error) {
	list := birunFetchNews(ctx, channel, exchange, coin, limit)
	if len(list) == 0 {
		return "币润快讯暂无数据（可稍后重试，或检查网络：国内可能需要配置合约代理）。", nil
	}

	var sb strings.Builder
	filterDesc := buildBirunFilterDesc(channel, exchange, coin)
	sb.WriteString(fmt.Sprintf("\r\n ### 币润快讯（%s，共 %d 条，来源 bi.run 币润开放平台）：\r\n", filterDesc, len(list)))

	items := make([]map[string]any, 0, len(list))
	for _, a := range list {
		items = append(items, map[string]any{
			"时间":  birunShortTime(a.PublishedAt),
			"分类":  a.Catalog,
			"标题":  birunMarkdownLink(a.Title, a.URL),
			"要点":  birunOneLine(a.Summary, 120),
		})
	}
	table, err := okxTable(items)
	if err != nil {
		return "", err
	}
	sb.WriteString("\r\n" + table + "\r\n")
	sb.WriteString("\r\n提示：频道可传 important/exchange/listing/price/oi/monitor/whale/macro/stocks/ai；" +
		"「交易所公告」频道下可用 exchange 参数筛选交易所；关键词请改用 query 参数搜索。\r\n")
	return sb.String(), nil
}

// birunSearchMarkdown 关键词搜索（快讯 + 文章）。
func birunSearchMarkdown(ctx context.Context, query string, limit int) (string, error) {
	news, articles, err := birunSearch(ctx, query, limit)
	if err != nil {
		return fmt.Sprintf("币润搜索「%s」失败：%v。", query, err), nil
	}
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\r\n ### 币润搜索「%s」（近 30 天快讯 %d 条 + 最新文章 %d 篇，来源 bi.run）：\r\n", query, len(news), len(articles)))

	if len(news) > 0 {
		items := make([]map[string]any, 0, len(news))
		for _, n := range news {
			items = append(items, map[string]any{
				"时间":  birunShortTime(birunParsePublishedAt(n.PublishedAt)),
				"频道":  birunChannelText(n.Channel),
				"来源":  strings.TrimSpace(n.Source.Name),
				"标题":  birunMarkdownLink(n.Title, n.Permalink),
				"要点":  birunOneLine(n.Content, 120),
			})
		}
		table, terr := okxTable(items)
		if terr != nil {
			return "", terr
		}
		sb.WriteString("\r\n**相关快讯：**\r\n\r\n" + table + "\r\n")
	}
	if len(articles) > 0 {
		items := make([]map[string]any, 0, len(articles))
		for _, art := range articles {
			summary := strings.TrimSpace(art.Summary)
			if summary == "" {
				summary = strings.TrimSpace(art.Author)
			}
			items = append(items, map[string]any{
				"标题":  birunMarkdownLink(art.Title, art.Permalink),
				"作者":  strings.TrimSpace(art.Author),
				"发布":  birunShortTime(birunParsePublishedAt(art.PublishedAt)),
				"摘要":  birunOneLine(summary, 120),
			})
		}
		table, terr := okxTable(items)
		if terr != nil {
			return "", terr
		}
		sb.WriteString("\r\n**相关文章：**\r\n\r\n" + table + "\r\n")
	}
	if len(news) == 0 && len(articles) == 0 {
		sb.WriteString("\r\n未找到相关内容，可尝试更换关键词。\r\n")
	}
	return sb.String(), nil
}

// buildBirunFilterDesc 筛选条件描述。
func buildBirunFilterDesc(channel, exchange, coin string) string {
	parts := make([]string, 0, 3)
	if name, ok := birunChannelNames[channel]; ok {
		parts = append(parts, "频道="+name)
	} else if channel != "" {
		parts = append(parts, "频道="+channel)
	}
	if exchange != "" {
		parts = append(parts, "交易所="+strings.ToUpper(exchange))
	}
	if coin != "" {
		parts = append(parts, "币种="+coin)
	}
	if len(parts) == 0 {
		return "全部频道"
	}
	return strings.Join(parts, ", ")
}

// birunChannelText 频道 key → 中文名。
func birunChannelText(channel string) string {
	if name, ok := birunChannelNames[strings.TrimSpace(channel)]; ok {
		return name
	}
	return strings.TrimSpace(channel)
}

// birunShortTime 毫秒时间戳 → MM-DD HH:MM。
func birunShortTime(ms int64) string {
	if ms <= 0 {
		return "-"
	}
	d := time.UnixMilli(ms)
	return fmt.Sprintf("%02d-%02d %02d:%02d", int(d.Month()), d.Day(), d.Hour(), d.Minute())
}

// birunOneLine 单行摘要：去换行并截断。
func birunOneLine(s string, maxRunes int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if r := []rune(s); len(r) > maxRunes {
		return string(r[:maxRunes]) + "…"
	}
	return s
}

// birunMarkdownLink 标题加原文链接（无链接时返回纯标题）。
func birunMarkdownLink(title, url string) string {
	title = birunOneLine(title, 80)
	if strings.TrimSpace(url) == "" {
		return title
	}
	return fmt.Sprintf("[%s](%s)", title, url)
}

func handleGetBiRunNews(o *stockdata.OpenAi, funcArguments string, ctx *toolkit.ToolContext) error {
	okxToolProgress(ctx, funcArguments, "查询币润快讯")
	res, err := BiRunNewsMarkdown(funcArguments)
	return okxAppendResult(ctx, funcArguments, res, err)
}
