package tools

import (
	"fmt"
	"strings"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/tidwall/gjson"
	"go-stock/backend/data/assistant"
	emapi "go-stock/backend/data/eastmoney"
	stockapi "go-stock/backend/data/stock"
	"go-stock/backend/db"
	"go-stock/backend/models"
	"go-stock/backend/util"
)

// getAIAnalysisTools 返回AI 分析组：AI 推荐股、历史 AI 分析记录、业绩点评、金融问答。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getAIAnalysisTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"AiRecommendStocks",
		"获取近期AI分析/推荐股票明细列表",
		map[string]*schema.ParameterInfo{
			"startDate": {
				Type:     "string",
				Desc:     "开始时间",
				Required: true,
			},
			"endDate": {
				Type:     "string",
				Desc:     "结束时间",
				Required: true,
			},
			"page": {
				Type:     "string",
				Desc:     "分页号",
				Required: true,
			},
			"pageSize": {
				Type:     "string",
				Desc:     "分页大小",
				Required: true,
			},
			"keyWord": {
				Type:     "string",
				Desc:     "搜索关键词",
				Required: false,
			},
		},
		func(args string) (string, error) {
			startDate := gjson.Get(args, "startDate").String()
			endDate := gjson.Get(args, "endDate").String()
			page := gjson.Get(args, "page").String()
			pageSize := gjson.Get(args, "pageSize").String()
			keyWord := gjson.Get(args, "keyWord").String()

			pageNo := int64(1)
			if page != "" {
				if d, err := parseInt(page); err == nil {
					pageNo = int64(d)
				}
			}
			pageSizeNum := int64(50)
			if pageSize != "" {
				if d, err := parseInt(pageSize); err == nil {
					pageSizeNum = int64(d)
				}
			}

			pageData, svcErr := stockapi.NewAiRecommendStocksService().GetAiRecommendStocksList(&models.AiRecommendStocksQuery{
				StartDate: startDate,
				EndDate:   endDate,
				Page:      int(pageNo),
				PageSize:  int(pageSizeNum),
				StockCode: keyWord,
				StockName: keyWord,
				BkName:    keyWord,
			})
			if svcErr != nil {
				return "", svcErr
			}

			var dataExport []models.AiRecommendStocksMdExport
			for _, v := range pageData.List {
				dataExport = append(dataExport, v.ToMdExportStruct())
			}
			content := util.MarkdownTableWithTitle("近期AI分析/推荐股票明细列表", dataExport)
			return content, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetAIAnalysisHistory",
		"查询历史AI分析报告。可以根据股票代码、股票名称、问题关键词、日期范围等条件筛选历史AI分析记录。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码筛选（可选）",
				Required: false,
			},
			"stockName": {
				Type:     "string",
				Desc:     "股票名称筛选（可选）",
				Required: false,
			},
			"question": {
				Type:     "string",
				Desc:     "问题关键词搜索（可选）",
				Required: false,
			},
			"modelName": {
				Type:     "string",
				Desc:     "AI模型名称筛选（可选）",
				Required: false,
			},
			"startDate": {
				Type:     "string",
				Desc:     "开始日期，格式：YYYY-MM-DD（可选）",
				Required: false,
			},
			"endDate": {
				Type:     "string",
				Desc:     "结束日期，格式：YYYY-MM-DD（可选）",
				Required: false,
			},
			"page": {
				Type:     "integer",
				Desc:     "页码，默认1",
				Required: false,
			},
			"pageSize": {
				Type:     "integer",
				Desc:     "每页条数，默认10",
				Required: false,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			stockName := gjson.Get(args, "stockName").String()
			question := gjson.Get(args, "question").String()
			modelName := gjson.Get(args, "modelName").String()
			startDate := gjson.Get(args, "startDate").String()
			endDate := gjson.Get(args, "endDate").String()
			page := int(gjson.Get(args, "page").Int())
			pageSize := int(gjson.Get(args, "pageSize").Int())

			if page <= 0 {
				page = 1
			}
			if pageSize <= 0 || pageSize > 50 {
				pageSize = 10
			}

			pageData, svcErr := assistant.NewAIResponseResultService().GetAIResponseResultList(models.AIResponseResultQuery{
				StockCode: stockCode,
				StockName: stockName,
				Question:  question,
				ModelName: modelName,
				StartDate: startDate,
				EndDate:   endDate,
				Page:      page,
				PageSize:  pageSize,
			})
			if svcErr != nil {
				return "", svcErr
			}

			if pageData == nil || len(pageData.List) == 0 {
				return "未找到符合条件的历史分析报告", nil
			}

			type historyRow struct {
				ID         uint   `md:"ID"`
				StockCode  string `md:"股票代码"`
				StockName  string `md:"股票名称"`
				Question   string `md:"问题"`
				ModelName  string `md:"模型"`
				CreateTime string `md:"创建时间"`
			}

			var rows []historyRow
			for _, item := range pageData.List {
				questionText := item.Question
				if len(questionText) > 50 {
					questionText = questionText[:50] + "..."
				}
				rows = append(rows, historyRow{
					ID:         item.ID,
					StockCode:  item.StockCode,
					StockName:  item.StockName,
					Question:   questionText,
					ModelName:  item.ModelName,
					CreateTime: item.CreatedAt.Format("2006-01-02 15:04:05"),
				})
			}

			summary := fmt.Sprintf("共找到 %d 条历史分析报告，当前第 %d/%d 页", pageData.Total, page, pageData.TotalPages)
			return summary + "\n\n" + util.MarkdownTableWithTitle("历史AI分析报告", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetAIAnalysisDetail",
		"根据ID获取历史AI分析报告的详细内容",
		map[string]*schema.ParameterInfo{
			"id": {
				Type:     "integer",
				Desc:     "分析报告ID",
				Required: true,
			},
		},
		func(args string) (string, error) {
			id := uint(gjson.Get(args, "id").Int())
			if id == 0 {
				return "请提供有效的分析报告ID", nil
			}

			var result models.AIResponseResult
			err := db.Dao.First(&result, id).Error
			if err != nil {
				return "未找到该分析报告", nil
			}

			var md strings.Builder
			md.WriteString(fmt.Sprintf("### AI分析报告详情\n\n"))
			md.WriteString(fmt.Sprintf("| 项目 | 内容 |\n| --- | --- |\n"))
			md.WriteString(fmt.Sprintf("| ID | %d |\n", result.ID))
			md.WriteString(fmt.Sprintf("| 股票代码 | %s |\n", result.StockCode))
			md.WriteString(fmt.Sprintf("| 股票名称 | %s |\n", result.StockName))
			md.WriteString(fmt.Sprintf("| 模型 | %s |\n", result.ModelName))
			md.WriteString(fmt.Sprintf("| 创建时间 | %s |\n", result.CreatedAt.Format("2006-01-02 15:04:05")))
			md.WriteString(fmt.Sprintf("\n#### 问题\n\n%s\n", result.Question))
			md.WriteString(fmt.Sprintf("\n#### AI分析结果\n\n%s\n", result.Content))

			return md.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetAIAnalysisContent",
		"根据股票代码获取最新的AI分析报告内容。直接返回该股票最近一次AI分析的完整内容。",
		map[string]*schema.ParameterInfo{
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：600519.SH、000001.SZ",
				Required: true,
			},
		},
		func(args string) (string, error) {
			stockCode := gjson.Get(args, "stockCode").String()
			if stockCode == "" {
				return "请提供股票代码", nil
			}

			var result models.AIResponseResult
			err := db.Dao.Where("stock_code = ?", stockCode).Order("created_at DESC").First(&result).Error
			if err != nil {
				return fmt.Sprintf("未找到 %s 的历史分析报告", stockCode), nil
			}

			var md strings.Builder
			md.WriteString(fmt.Sprintf("### %s (%s) AI分析报告\n\n", result.StockName, result.StockCode))
			md.WriteString(fmt.Sprintf("| 项目 | 内容 |\n| --- | --- |\n"))
			md.WriteString(fmt.Sprintf("| 报告ID | %d |\n", result.ID))
			md.WriteString(fmt.Sprintf("| 模型 | %s |\n", result.ModelName))
			md.WriteString(fmt.Sprintf("| 分析时间 | %s |\n", result.CreatedAt.Format("2006-01-02 15:04:05")))
			md.WriteString(fmt.Sprintf("\n#### 问题\n\n%s\n", result.Question))
			md.WriteString(fmt.Sprintf("\n#### AI分析结果\n\n%s\n", result.Content))

			return md.String(), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"FinancialQA",
		"金融智能问答。基于东方财富权威金融数据库，覆盖数据查询、资讯搜索、宏观分析、选股选基、金融百科、市场分析、热点解读等全链条智能问答服务。支持标准模式和深度思考模式。当用户提出自然语言金融问题，如'帮我查一下'、'分析一下'、'选股'、'XX怎么样'、'XX是什么'、'最新政策'、'宏观数据'等问答类请求时使用此工具。数据来源于东方财富AI。",
		map[string]*schema.ParameterInfo{
			"question": {
				Type:     "string",
				Desc:     "用户自然语言问题，如：今天A股市场表现如何、贵州茅台最新估值、近三年ROE最高的消费股有哪些等",
				Required: true,
			},
			"deepThink": {
				Type:     "boolean",
				Desc:     "是否开启深度思考模式，当用户明确要求深度分析、详细分析、仔细想想时设为true",
				Required: false,
			},
		},
		func(args string) (string, error) {
			question := gjson.Get(args, "question").String()
			deepThink := gjson.Get(args, "deepThink").Bool()
			if question == "" {
				return "请输入您想问的问题", nil
			}
			result := emapi.NewEmAPI().FinancialQAToMarkdown(question, deepThink)
			return result, nil
		},
	))

	return tools
}
