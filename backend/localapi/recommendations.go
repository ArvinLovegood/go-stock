package localapi

import (
	"context"
	"fmt"

	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/models"
)

// 本文件把「本地 AI 选股推荐记录」暴露给外部客户端（REST + MCP），对应表 ai_recommend_stocks。
//
// 为什么要拆成四个工具：单条记录同时存了 system_prompt（实测约 11.4k 字符）与
// user_prompt（约 8.1k 字符），旧版 ai_recommendations 直接把整行吐出来，
// limit=5 就能产生 100KB+ 响应，超过 MCP 客户端的 token 上限被截断落盘。
// 因此按「读多少」分层，任何一次调用都不会意外拖回两份完整提示词：
//   - ai_recommendations        列表 + 多条件筛选 + 分页，只给摘要与提示词长度；
//   - ai_recommendation_get     按 ID 取单条完整决策字段，默认仍不含提示词正文；
//   - ai_recommendation_prompts 按 ID 单独取提示词全文，可指定 system/user/both 与预览长度；
//   - ai_recommendation_stats   按股票聚合的推荐池（复用桌面端「当日统计」口径），不含提示词。
//
// 全部只读：推荐记录的增删改仍留在桌面端由人确认。

// recommendationTextPreviewLimit 控制列表里长文本字段的截断长度。
// 推荐理由/风险提示/备注实测在 50~150 字之间，取 160 既够判断主题又不会撑大响应。
const recommendationTextPreviewLimit = 160

// recommendationCodeHint 说明关键词的实际匹配范围，避免调用方以为是精确等值过滤。
const recommendationCodeHint = "底层为模糊匹配，且代码/名称/板块/模型四列共用同一个关键词（OR 关系）"

func recommendationReadTools() []*Tool {
	return []*Tool{
		aiRecommendationsListTool(),
		aiRecommendationGetTool(),
		aiRecommendationPromptsTool(),
		aiRecommendationStatsTool(),
	}
}

func aiRecommendationsListTool() *Tool {
	return &Tool{
		Name:  "ai_recommendations",
		Title: "AI 推荐记录列表",
		Description: "分页查询本地 AI 选股推荐记录。返回评级、建议买卖价、推荐理由摘要与提示词元信息（含长度），" +
			"**不返回 system_prompt / user_prompt 正文**；需要单条全字段用 ai_recommendation_get，需要提示词正文用 ai_recommendation_prompts。" +
			"不带任何筛选条件时默认只查今天。",
		Schema: objectSchema(map[string]any{
			"keyword":      propString("通用关键词，命中股票代码/名称/板块名称/模型名称；" + recommendationCodeHint + "。优先级高于下面四个单独筛选"),
			"stock_code":   propString("按股票代码筛选（兼容旧参数，会归并到通用关键词）"),
			"stock_name":   propString("按股票名称筛选（兼容旧参数，会归并到通用关键词）"),
			"bk_name":      propString("按板块名称筛选（会归并到通用关键词）"),
			"model_name":   propString("按模型名称筛选（会归并到通用关键词）"),
			"start_date":   propString("开始日期，YYYY-MM-DD；可只传一端"),
			"end_date":     propString("结束日期，YYYY-MM-DD；与 start_date 组成闭区间"),
			"enable_alert": propBool("按是否开启预警筛选；不传则不限", false),
			"page":         propInt("页码，从 1 开始", 1, 1, 10000),
			"page_size":    propInt("每页条数", 20, 1, 100),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			page := argInt(args, "page", 1, 1, 10000)
			pageSize := argInt(args, "page_size", 20, 1, 100)

			query := &models.AiRecommendStocksQuery{
				Page:      page,
				PageSize:  pageSize,
				StartDate: argString(args, "start_date"),
				EndDate:   argString(args, "end_date"),
			}
			// 数据层只接收一个 keyword，并按 StockCode→StockName→BkName→ModelName
			// 取第一个非空值，四列 OR 匹配。这里显式按同一优先级归并，行为与桌面端一致。
			query.StockCode = recommendationKeyword(args)
			if hasArg(args, "enable_alert") {
				v := argBool(args, "enable_alert", false)
				query.EnableAlert = &v
			}

			res, err := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksList(query)
			if err != nil {
				return nil, fmt.Errorf("读取 AI 推荐记录失败: %w", err)
			}

			items := make([]map[string]any, 0, len(res.List))
			for i := range res.List {
				items = append(items, recommendationSummary(&res.List[i]))
			}
			return map[string]any{
				"source":     "local-db",
				"total":      res.Total,
				"page":       res.Page,
				"pageSize":   res.PageSize,
				"totalPages": res.TotalPages,
				"items":      items,
			}, nil
		},
	}
}

// recommendationKeyword 按数据层的优先级把多个筛选参数归并为一个关键词。
func recommendationKeyword(args map[string]any) string {
	if v := argString(args, "keyword"); v != "" {
		return v
	}
	for _, key := range []string{"stock_code", "stock_name", "bk_name", "model_name"} {
		if v := argString(args, key); v != "" {
			return v
		}
	}
	return ""
}

func aiRecommendationGetTool() *Tool {
	return &Tool{
		Name:  "ai_recommendation_get",
		Title: "读取单条 AI 推荐记录",
		Description: "按 ID 读取一条 AI 推荐记录的全部决策字段（评级、三档价位、理由、风险、备注、提示词元信息）。" +
			"默认仍不含提示词正文；置 with_prompts=true 才会附带，需要单独看正文时更推荐 ai_recommendation_prompts。",
		Schema: objectSchema(map[string]any{
			"id":           propInt("推荐记录 ID", 0, 1, 0),
			"with_prompts": propBool("是否附带 system_prompt / user_prompt 全文；单条约 20k 字符，非必要不开", false),
		}, "id"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			r, err := loadRecommendation(args)
			if err != nil {
				return nil, err
			}
			return recommendationDetail(r, argBool(args, "with_prompts", false)), nil
		},
	}
}

func aiRecommendationPromptsTool() *Tool {
	return &Tool{
		Name:  "ai_recommendation_prompts",
		Title: "读取推荐记录的提示词",
		Description: "按 ID 单独读取某条 AI 推荐记录用到的 system_prompt / user_prompt。" +
			"可用 part 指定只取其中一份，或用 max_length 只取预览，避免一次拉回 20k 字符。" +
			"同时返回提示词模板 ID 与版本，便于追溯是哪版策略产出的。",
		Schema: objectSchema(map[string]any{
			"id":         propInt("推荐记录 ID", 0, 1, 0),
			"part":       propStringEnum("取哪一份提示词：system / user / both", "both", "system", "user", "both"),
			"max_length": propInt("每份提示词最多返回多少字符（按 rune 计），0 表示全文", 0, 0, 100000),
		}, "id"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			r, err := loadRecommendation(args)
			if err != nil {
				return nil, err
			}
			part := argStringDefault(args, "part", "both")
			if part != "system" && part != "user" && part != "both" {
				return nil, badRequestf("part 只能是 system / user / both，当前 %q", part)
			}
			maxLen := argInt(args, "max_length", 0, 0, 100000)

			out := map[string]any{
				"id":               r.ID,
				"createdAt":        r.CreatedAt,
				"modelName":        r.ModelName,
				"configName":       r.ConfigName,
				"sysPromptId":      r.SysPromptId,
				"sysPromptVersion": r.SysPromptVersion,
				"userPromptId":     r.UserPromptId,
				"promptHash":       r.PromptHash,
				"skillId":          r.SkillId,
			}
			systemFull, userFull := r.SystemPrompt, r.UserPrompt
			out["systemPromptLength"] = len([]rune(systemFull))
			out["userPromptLength"] = len([]rune(userFull))
			if part == "system" || part == "both" {
				out["systemPrompt"] = recommendationPromptText(systemFull, maxLen)
				out["systemTruncated"] = maxLen > 0 && len([]rune(systemFull)) > maxLen
			}
			if part == "user" || part == "both" {
				out["userPrompt"] = recommendationPromptText(userFull, maxLen)
				out["userTruncated"] = maxLen > 0 && len([]rune(userFull)) > maxLen
			}
			return out, nil
		},
	}
}

func aiRecommendationStatsTool() *Tool {
	return &Tool{
		Name:  "ai_recommendation_stats",
		Title: "AI 推荐池统计",
		Description: "按股票聚合近 N 天的 AI 推荐记录（同一只股票多次推荐只保留最近一次的评级与价位），" +
			"并补充实时行情。这是桌面端「当日推荐统计」的同一口径，适合看推荐池全貌，不含提示词正文。",
		Schema: objectSchema(map[string]any{
			"date": propString("截止日期，YYYY-MM-DD；留空为今天"),
			"days": propInt("统计天数（含截止日），<=1 表示只统计当天", 1, 1, 30),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			res, err := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksTodayStats(
				argString(args, "date"), argInt(args, "days", 1, 1, 30))
			if err != nil {
				return nil, fmt.Errorf("统计 AI 推荐池失败: %w", err)
			}
			return map[string]any{
				"source":     "local-db",
				"date":       res.Date,
				"stockCount": res.StockCount,
				"totalCount": res.TotalCount,
				"modelCount": res.ModelCount,
				"items":      res.Items,
			}, nil
		},
	}
}

// loadRecommendation 集中处理 ID 校验与「不存在」到 ErrNotFound 的转换。
func loadRecommendation(args map[string]any) (*models.AiRecommendStocks, error) {
	id := argID(args, "id")
	if id <= 0 {
		return nil, badRequestf("id 必须是正整数")
	}
	r, err := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksByID(uint(id))
	if err != nil {
		if isNotFoundErr(err) {
			return nil, fmt.Errorf("%w: 推荐记录 %d 不存在", ErrNotFound, id)
		}
		return nil, fmt.Errorf("读取推荐记录失败: %w", err)
	}
	if r == nil {
		return nil, fmt.Errorf("%w: 推荐记录 %d 不存在", ErrNotFound, id)
	}
	return r, nil
}

// recommendationSummary 是列表项：字段齐全但不含两份提示词正文，长文本给截断预览。
func recommendationSummary(r *models.AiRecommendStocks) map[string]any {
	item := recommendationDetail(r, false)
	item["recommendReason"] = contentPreview(r.RecommendReason, recommendationTextPreviewLimit)
	item["riskRemarks"] = contentPreview(r.RiskRemarks, recommendationTextPreviewLimit)
	item["remarks"] = contentPreview(r.Remarks, recommendationTextPreviewLimit)
	return item
}

// recommendationDetail 是单条详情：不含提示词正文，但带上两份正文的长度，
// 让调用方自己判断是否值得再调 ai_recommendation_prompts。
func recommendationDetail(r *models.AiRecommendStocks, withPrompts bool) map[string]any {
	out := map[string]any{
		"id":                          r.ID,
		"createdAt":                   r.CreatedAt,
		"updatedAt":                   r.UpdatedAt,
		"dataTime":                    r.DataTime,
		"modelName":                   r.ModelName,
		"configName":                  r.ConfigName,
		"rating":                      r.Rating,
		"stockCode":                   r.StockCode,
		"stockName":                   r.StockName,
		"bkCode":                      r.BkCode,
		"bkName":                      r.BkName,
		"stockPrice":                  r.StockPrice,
		"stockCurrentPrice":           r.StockCurrentPrice,
		"stockCurrentPriceTime":       r.StockCurrentPriceTime,
		"stockClosePrice":             r.StockClosePrice,
		"stockPrePrice":               r.StockPrePrice,
		"recommendReason":             r.RecommendReason,
		"recommendBuyPrice":           r.RecommendBuyPrice,
		"recommendBuyPriceMin":        r.RecommendBuyPriceMin,
		"recommendBuyPriceMax":        r.RecommendBuyPriceMax,
		"recommendStopProfitPrice":    r.RecommendStopProfitPrice,
		"recommendStopProfitPriceMin": r.RecommendStopProfitPriceMin,
		"recommendStopProfitPriceMax": r.RecommendStopProfitPriceMax,
		"recommendStopLossPrice":      r.RecommendStopLossPrice,
		"riskRemarks":                 r.RiskRemarks,
		"remarks":                     r.Remarks,
		"sysPromptId":                 r.SysPromptId,
		"userPromptId":                r.UserPromptId,
		"sysPromptVersion":            r.SysPromptVersion,
		"promptHash":                  r.PromptHash,
		"skillId":                     r.SkillId,
		"enableAlert":                 r.EnableAlert,
		"systemPromptLength":          len([]rune(r.SystemPrompt)),
		"userPromptLength":            len([]rune(r.UserPrompt)),
	}
	if withPrompts {
		out["systemPrompt"] = r.SystemPrompt
		out["userPrompt"] = r.UserPrompt
	}
	return out
}

// recommendationPromptText 按 rune 截断提示词，避免把多字节汉字切出半个编码。
func recommendationPromptText(s string, maxLen int) string {
	if maxLen <= 0 {
		return s
	}
	runes := []rune(s)
	if len(runes) <= maxLen {
		return s
	}
	return string(runes[:maxLen]) + "…"
}
