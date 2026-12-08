package localapi

import (
	"context"
	"fmt"
	"strings"

	"go-stock/backend/data/assistant"
	"go-stock/backend/models"
)

// 本文件把「历史 AI 分析报告」暴露给外部客户端（REST + MCP）。
//
// 数据源是桌面端「研究中心」用的同一张表 ai_response_result，因此第三方读到的
// 与分析记录页、AI 自身通过 GetAIAnalysisHistory 看到的是同一份内容。
//
// 三个工具的分工刻意分清：
//   - ai_reports_list  列表 + 筛选，默认不返回正文（单篇最长超过 1MB）；
//   - ai_report_get    按 ID 取全文；
//   - ai_report_latest 按股票代码取最近一篇全文，省掉"先列表再取详情"两步。
//
// 这里全部只读：报告只能查，删除仍留在桌面端由人确认。

// reportContentPreviewLimit 是列表里正文摘要的长度，够判断内容主题又不撑爆响应。
const reportContentPreviewLimit = 200

// reportCodeHint 说明 stock_code 字段的双重语义，写进工具描述避免调用方误解。
const reportCodeHint = "也可直接传报告分类标签（历史数据里 stock_code 同时存放分类：" +
	"市场分析、市场资讯、盘前策略、每日复盘、agent）"

func reportReadTools() []*Tool {
	return []*Tool{
		aiReportsListTool(),
		aiReportGetTool(),
		aiReportLatestTool(),
	}
}

func aiReportsListTool() *Tool {
	return &Tool{
		Name:  "ai_reports_list",
		Title: "历史 AI 分析报告列表",
		Description: "分页查询 go-stock 生成的 AI 分析报告。默认只返回摘要（含正文长度与前 200 字），" +
			"需要全文用 ai_report_get 或把 with_content 设为 true。多个筛选条件之间是「且」的关系。",
		Schema: objectSchema(map[string]any{
			"stock_code":   propString("股票代码，支持 600519 / sh600519 / 600519.SH / hk00700；" + reportCodeHint),
			"stock_name":   propString("股票名称模糊匹配"),
			"question":     propString("问题关键词模糊匹配"),
			"model_name":   propString("模型名称模糊匹配"),
			"chat_id":      propString("会话 ID 模糊匹配"),
			"start_date":   propString("开始日期，YYYY-MM-DD 或 YYYY-MM-DD HH:mm:ss；可只传一端"),
			"end_date":     propString("结束日期，格式同上"),
			"page":         propInt("页码，从 1 开始", 1, 1, 10000),
			"page_size":    propInt("每页条数", 20, 1, 100),
			"with_content": propBool("是否连正文一起返回；为 true 时每页最多 20 条，避免响应过大", false),
		}),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			page := argInt(args, "page", 1, 1, 10000)
			pageSize := argInt(args, "page_size", 20, 1, 100)
			withContent := argBool(args, "with_content", false)
			if withContent && pageSize > 20 {
				pageSize = 20
			}

			res, err := assistant.NewAIResponseResultService().GetAIResponseResultListFiltered(models.AIResponseResultQuery{
				Page:      page,
				PageSize:  pageSize,
				ChatId:    argString(args, "chat_id"),
				ModelName: argString(args, "model_name"),
				StockCode: argString(args, "stock_code"),
				StockName: argString(args, "stock_name"),
				Question:  argString(args, "question"),
				StartDate: argString(args, "start_date"),
				EndDate:   argString(args, "end_date"),
			})
			if err != nil {
				return nil, fmt.Errorf("查询 AI 分析报告失败: %w", err)
			}

			svc := assistant.NewAIResponseResultService()
			items := make([]map[string]any, 0, len(res.List))
			for _, r := range res.List {
				item := reportSummary(r)
				if withContent {
					// 列表查询不取 content（可能是 1MB 的 text），需要时按主键补一次。
					if full, err := svc.GetAIResponseResultByID(r.ID); err == nil {
						item["content"] = full.Content
					}
				}
				items = append(items, item)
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

func aiReportGetTool() *Tool {
	return &Tool{
		Name:        "ai_report_get",
		Title:       "读取 AI 分析报告全文",
		Description: "按 ID 读取单篇 AI 分析报告的完整内容（Markdown 正文）。",
		Schema: objectSchema(map[string]any{
			"id": propInt("报告 ID", 0, 1, 0),
		}, "id"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			id := argID(args, "id")
			if id <= 0 {
				return nil, badRequestf("id 必须是正整数")
			}
			r, err := assistant.NewAIResponseResultService().GetAIResponseResultByID(uint(id))
			if err != nil {
				if isNotFoundErr(err) {
					return nil, fmt.Errorf("%w: 报告 %d 不存在", ErrNotFound, id)
				}
				return nil, fmt.Errorf("读取报告失败: %w", err)
			}
			return reportDetail(r), nil
		},
	}
}

func aiReportLatestTool() *Tool {
	return &Tool{
		Name:  "ai_report_latest",
		Title: "按股票代码取最新报告",
		Description: "取某只股票最近一篇 AI 分析报告的完整内容。" +
			"适合「这只票最近怎么看」这类问题，省去先翻列表再取详情。",
		Schema: objectSchema(map[string]any{
			"stock_code": propString("股票代码，支持 600519 / sh600519 / 600519.SH / hk00700；" + reportCodeHint),
		}, "stock_code"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			code := argString(args, "stock_code")
			if code == "" {
				return nil, badRequestf("stock_code 不能为空")
			}
			r, err := assistant.NewAIResponseResultService().GetLatestAIResponseResultByCode(code)
			if err != nil {
				if isNotFoundErr(err) {
					return nil, fmt.Errorf("%w: %s 还没有 AI 分析报告", ErrNotFound, code)
				}
				return nil, fmt.Errorf("读取报告失败: %w", err)
			}
			if r == nil {
				return nil, badRequestf("stock_code 不能为空")
			}
			return reportDetail(r), nil
		},
	}
}

// reportSummary 是列表项：不含正文，只给长度与摘要。
func reportSummary(r models.AIResponseResult) map[string]any {
	return map[string]any{
		"id":        r.ID,
		"stockCode": r.StockCode,
		"stockName": r.StockName,
		"modelName": r.ModelName,
		"chatId":    r.ChatId,
		// 只给截断预览：question 里常是整段策略提示词（实测单条约 4.8k 字），
		// 20 条列表就会膨胀到 110KB+。需要全文用 ai_report_get / reports/{id}。
		"questionPreview": truncateRunes(strings.TrimSpace(r.Question), reportContentPreviewLimit),
		"contentLength":   len(r.Content),
		"createdAt":       r.CreatedAt,
	}
}

// reportDetail 是单篇详情：含正文。
func reportDetail(r *models.AIResponseResult) map[string]any {
	return map[string]any{
		"id":            r.ID,
		"stockCode":     r.StockCode,
		"stockName":     r.StockName,
		"modelName":     r.ModelName,
		"chatId":        r.ChatId,
		"question":      r.Question,
		"content":       r.Content,
		"contentLength": len(r.Content),
		"createdAt":     r.CreatedAt,
		"updatedAt":     r.UpdatedAt,
	}
}
