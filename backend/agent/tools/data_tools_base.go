package tools

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/tidwall/gjson"
	"go-stock/backend/data/assistant"
	newsapi "go-stock/backend/data/news"
	"go-stock/backend/data/notify"
	stockapi "go-stock/backend/data/stock"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/db"
	"go-stock/backend/models"
	"go-stock/backend/util"
)

// getBaseTools 返回基础组：当前时间、交易日、代码归一、关注列表、消息推送等每次对话都可见的通用能力。
//
// 本文件由 data_tools_wrapper.go 的 GetAllDataTools 拆分而来：工具定义逐字保留，
// 仅按 tool_groups.go 中的注入分组归位，使「改某组工具」与「该组何时被注入」在同一处对照。
func getBaseTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, NewDataToolWrapper(
		"GetCurrentTime",
		"获取当前本地时间（含星期几）及全球市场开盘状态",
		map[string]*schema.ParameterInfo{},
		func(args string) (string, error) {
			now := time.Now()
			weekday := toolsapi.WeekdayCN(now.Weekday())
			marketStatus := newsapi.NewMarketNewsApi().GlobalStockIndexesReadable(30)
			return "当前本地时间是：" + now.Format("2006-01-02 15:04:05") + " " + weekday + "\n\n" + marketStatus, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SendDingDingMessage",
		"发送消息到钉钉机器人",
		map[string]*schema.ParameterInfo{
			"message": {
				Type:     "string",
				Desc:     "要发送的消息内容，支持 Markdown 格式",
				Required: true,
			},
		},
		func(args string) (string, error) {
			message := gjson.Get(args, "message").String()
			if message == "" {
				return "消息内容不能为空", nil
			}
			result := notify.NewDingDingAPI().SendToDingDing("通知", message)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SendToDingDing",
		"将指定标题和内容以 Markdown 形式发送到钉钉机器人",
		map[string]*schema.ParameterInfo{
			"title": {
				Type:     "string",
				Desc:     "消息标题，会显示为「go-stock {title}」",
				Required: true,
			},
			"message": {
				Type:     "string",
				Desc:     "消息正文，支持 Markdown 格式，通知内容需尽可能精简",
				Required: true,
			},
		},
		func(args string) (string, error) {
			title := gjson.Get(args, "title").String()
			message := gjson.Get(args, "message").String()
			if title == "" || message == "" {
				return "标题和消息内容不能为空", nil
			}
			result := notify.NewDingDingAPI().SendToDingDing(title, message)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SendFeishuMessage",
		"发送消息到飞书自定义机器人",
		map[string]*schema.ParameterInfo{
			"message": {
				Type:     "string",
				Desc:     "要发送的消息内容，支持 Markdown 格式",
				Required: true,
			},
		},
		func(args string) (string, error) {
			message := gjson.Get(args, "message").String()
			if message == "" {
				return "消息内容不能为空", nil
			}
			result := notify.NewFeishuAPI().SendToFeishu("通知", message)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SendToFeishu",
		"将指定标题和内容以 Markdown 卡片形式发送到飞书自定义机器人",
		map[string]*schema.ParameterInfo{
			"title": {
				Type:     "string",
				Desc:     "消息标题，会显示为卡片标题「go-stock {title}」",
				Required: true,
			},
			"message": {
				Type:     "string",
				Desc:     "消息正文，支持 Markdown 格式，通知内容需尽可能精简",
				Required: true,
			},
		},
		func(args string) (string, error) {
			title := gjson.Get(args, "title").String()
			message := gjson.Get(args, "message").String()
			if title == "" || message == "" {
				return "标题和消息内容不能为空", nil
			}
			result := notify.NewFeishuAPI().SendToFeishu(title, message)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"CreateAiRecommendStocks",
		"创建/保存AI推荐股票记录",
		map[string]*schema.ParameterInfo{
			"modelName": {
				Type:     "string",
				Desc:     "模型名称",
				Required: true,
			},
			"rating": {
				Type:     "string",
				Desc:     "评级(买入/增持/中性/减持/卖出)",
				Required: true,
			},
			"stockCode": {
				Type:     "string",
				Desc:     "股票代码，如：601138.SH",
				Required: true,
			},
			"stockName": {
				Type:     "string",
				Desc:     "股票名称",
				Required: true,
			},
			"bkName": {
				Type:     "string",
				Desc:     "板块/概念/行业名称",
				Required: true,
			},
			"stockPrice": {
				Type:     "string",
				Desc:     "推荐时股票价格",
				Required: true,
			},
			"recommendReason": {
				Type:     "string",
				Desc:     "推荐理由/驱动因素/逻辑",
				Required: true,
			},
			"recommendBuyPrice": {
				Type:     "string",
				Desc:     "ai建议买入价区间最低价和最高价之间用`-`分隔",
				Required: true,
			},
			"recommendBuyPriceMin": {
				Type:     "number",
				Desc:     "ai建议最低买入价",
				Required: true,
			},
			"recommendBuyPriceMax": {
				Type:     "number",
				Desc:     "ai建议最高买入价",
				Required: true,
			},
			"recommendStopProfitPrice": {
				Type:     "string",
				Desc:     "ai建议止盈价区间最低价和最高价之间用`-`分隔",
				Required: true,
			},
			"recommendStopProfitPriceMin": {
				Type:     "number",
				Desc:     "ai建议最低止盈价",
				Required: true,
			},
			"recommendStopProfitPriceMax": {
				Type:     "number",
				Desc:     "ai建议最高止盈价",
				Required: true,
			},
			"recommendStopLossPrice": {
				Type:     "string",
				Desc:     "ai建议止损价",
				Required: true,
			},
			"riskRemarks": {
				Type:     "string",
				Desc:     "风险提示",
				Required: true,
			},
			"remarks": {
				Type:     "string",
				Desc:     "操作总结/备注",
				Required: true,
			},
		},
		func(args string) (string, error) {
			var recommend models.AiRecommendStocks
			if err := json.Unmarshal([]byte(args), &recommend); err != nil {
				return "", err
			}
			if err := stockapi.NewAiRecommendStocksService().CreateAiRecommendStocks(&recommend); err != nil {
				return "保存股票推荐失败: " + err.Error(), nil
			}
			return "保存股票推荐成功", nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"BatchCreateAiRecommendStocks",
		"批量创建/保存AI推荐股票记录，建议每次批量保存5条记录",
		map[string]*schema.ParameterInfo{
			"stocks": {
				Type:     "array",
				Desc:     "股票推荐列表",
				Required: true,
				ElemInfo: &schema.ParameterInfo{
					Type:     "object",
					Required: true,
					SubParams: map[string]*schema.ParameterInfo{
						"modelName": {
							Type:     "string",
							Desc:     "模型名称",
							Required: true,
						},
						"rating": {
							Type:     "string",
							Desc:     "评级(买入/增持/中性/减持/卖出)",
							Required: true,
						},
						"stockCode": {
							Type:     "string",
							Desc:     "股票代码，如：601138.SH",
							Required: true,
						},
						"stockName": {
							Type:     "string",
							Desc:     "股票名称",
							Required: true,
						},
						"bkName": {
							Type:     "string",
							Desc:     "板块/概念/行业名称",
							Required: true,
						},
						"stockPrice": {
							Type:     "string",
							Desc:     "推荐时股票价格",
							Required: true,
						},
						"recommendReason": {
							Type:     "string",
							Desc:     "推荐理由/驱动因素/逻辑",
							Required: true,
						},
						"recommendBuyPrice": {
							Type:     "string",
							Desc:     "ai建议买入价区间最低价和最高价之间用`-`分隔",
							Required: true,
						},
						"recommendBuyPriceMin": {
							Type:     "number",
							Desc:     "ai建议最低买入价",
							Required: true,
						},
						"recommendBuyPriceMax": {
							Type:     "number",
							Desc:     "ai建议最高买入价",
							Required: true,
						},
						"recommendStopProfitPrice": {
							Type:     "string",
							Desc:     "ai建议止盈价区间最低价和最高价之间用`-`分隔",
							Required: true,
						},
						"recommendStopProfitPriceMin": {
							Type:     "number",
							Desc:     "ai建议最低止盈价",
							Required: true,
						},
						"recommendStopProfitPriceMax": {
							Type:     "number",
							Desc:     "ai建议最高止盈价",
							Required: true,
						},
						"recommendStopLossPrice": {
							Type:     "string",
							Desc:     "ai建议止损价",
							Required: true,
						},
						"riskRemarks": {
							Type:     "string",
							Desc:     "风险提示",
							Required: true,
						},
						"remarks": {
							Type:     "string",
							Desc:     "操作总结/备注",
							Required: true,
						},
					},
				},
			},
		},
		func(args string) (string, error) {
			stocks := gjson.Get(args, "stocks").String()
			var recommends []*models.AiRecommendStocks
			if err := json.Unmarshal([]byte(stocks), &recommends); err != nil {
				return "", err
			}
			if err := stockapi.NewAiRecommendStocksService().BatchCreateAiRecommendStocks(recommends); err != nil {
				return "批量保存股票推荐失败: " + err.Error(), nil
			}
			return "批量保存股票推荐成功，共保存 " + convertor.ToString(len(recommends)) + " 条记录", nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetFollowedStocks",
		"获取用户关注/自选的股票列表",
		map[string]*schema.ParameterInfo{
			"groupId": {
				Type:     "integer",
				Desc:     "股票分组ID，不传则返回所有关注/自选的股票",
				Required: false,
			},
		},
		func(args string) (string, error) {
			type followedRow struct {
				StockCode string  `md:"股票代码"`
				Name      string  `md:"股票名称"`
				CostPrice float64 `md:"成本价格"`
				Volume    int64   `md:"持仓数量"`
			}
			groupId := int(gjson.Get(args, "groupId").Int())
			var rows []followedRow
			if groupId > 0 {
				groupStocks := stockapi.NewStockGroupApi(db.Dao).GetGroupStockByGroupId(groupId)
				for _, gs := range groupStocks {
					stockInfo := stockapi.NewStockDataApi().GetFollowedStockByStockCode(gs.StockCode)
					if stockInfo.StockCode != "" {
						rows = append(rows, followedRow{
							StockCode: stockInfo.StockCode,
							Name:      stockInfo.Name,
							CostPrice: stockInfo.CostPrice,
							Volume:    stockInfo.Volume,
						})
					}
				}
			} else {
				list := stockapi.NewStockDataApi().GetFollowList(0)
				if list != nil {
					for _, s := range *list {
						rows = append(rows, followedRow{
							StockCode: s.StockCode,
							Name:      s.Name,
							CostPrice: s.CostPrice,
							Volume:    s.Volume,
						})
					}
				}
			}
			if len(rows) == 0 {
				return "暂无关注/自选的股票", nil
			}
			return util.MarkdownTableWithTitle("关注/自选的股票", rows), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"CleanupStockCodes",
		"扫描 followed_stock 和 group_stock_info 表，把不规范的 stock_code（后缀格式 600938.SH、纯数字 600938、大写 SH600938 等）"+
			"归一化为前缀小写格式（sh600938）。遇到同一只股票两种格式都存在的重复记录，会合并 cost_price/volume 后删除重复。"+
			"建议先以 dryRun=true 预览，确认后再以 dryRun=false 执行实际清理。",
		map[string]*schema.ParameterInfo{
			"dryRun": {
				Type:     "boolean",
				Desc:     "是否仅预览不修改数据库。true=只扫描返回报告；false=执行实际清理（默认 false）",
				Required: false,
			},
		},
		func(args string) (string, error) {
			dryRun := gjson.Get(args, "dryRun").Bool()
			result := toolsapi.CleanupStockCodesTable(dryRun)

			var sb strings.Builder
			if dryRun {
				sb.WriteString("🔍 **【预览模式】** 仅扫描不规范记录，不修改数据库。\n\n")
			} else {
				sb.WriteString("🧹 **【执行模式】** 开始清理不规范的股票代码...\n\n")
			}

			sb.WriteString(fmt.Sprintf("📋 **followed_stock 表**\n"))
			sb.WriteString(fmt.Sprintf("- 归一化记录：%d 条\n", result.FollowedFixed))
			sb.WriteString(fmt.Sprintf("- 合并删除重复：%d 条\n", result.FollowedDeleted))
			sb.WriteString(fmt.Sprintf("- 跳过（已是规范格式）：%d 条\n\n", result.FollowedSkipped))

			sb.WriteString(fmt.Sprintf("📋 **group_stock_info 表**\n"))
			sb.WriteString(fmt.Sprintf("- 归一化记录：%d 条\n", result.GroupFixed))
			sb.WriteString(fmt.Sprintf("- 合并删除重复：%d 条\n", result.GroupDeleted))
			sb.WriteString(fmt.Sprintf("- 跳过（已是规范格式）：%d 条\n\n", result.GroupSkipped))

			if dryRun {
				sb.WriteString("💡 如需执行实际清理，请再次调用本工具并设置 dryRun=false。")
			} else {
				sb.WriteString("✅ 清理完成。所有 stock_code 已统一为前缀小写格式。")
			}
			return sb.String(), nil
		},
	))

	// ==================== 提示词模板管理（4 个工具） ====================
	tools = append(tools, NewDataToolWrapper(
		"ListPromptTemplates",
		"查询提示词模板列表。可按名称关键词模糊搜索（如传\"龙头\"可命中\"龙头战法复盘\"）、按类型筛选，为空则返回全部。返回摘要列表（content 截断为 200 字预览）。当用户想查看已有提示词模板、查找某个模板时使用。",
		map[string]*schema.ParameterInfo{
			"name": {
				Type:     "string",
				Desc:     "可选，按模板名称关键词模糊筛选（支持部分匹配）",
				Required: false,
			},
			"type": {
				Type:     "string",
				Desc:     "可选，按模板类型筛选（如 system/user）",
				Required: false,
			},
		},
		func(args string) (string, error) {
			name := gjson.Get(args, "name").String()
			promptType := gjson.Get(args, "type").String()
			templates := assistant.NewPromptTemplateApi().GetPromptTemplates(name, promptType)
			type summary struct {
				ID        int    `json:"id"`
				Name      string `json:"name"`
				Type      string `json:"type"`
				Content   string `json:"content"`
				UpdatedAt string `json:"updatedAt"`
			}
			var list []summary
			for _, t := range *templates {
				preview := t.Content
				if len(preview) > 200 {
					preview = preview[:200] + "..."
				}
				list = append(list, summary{
					ID: t.ID, Name: t.Name, Type: t.Type,
					Content:   preview,
					UpdatedAt: t.UpdatedAt.Format("2006-01-02 15:04:05"),
				})
			}
			if len(list) == 0 {
				return "未找到匹配的提示词模板", nil
			}
			bytes, _ := json.Marshal(list)
			return string(bytes), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"GetPromptTemplate",
		"按 ID 获取单个提示词模板的完整内容。当需要查看模板全文时使用。",
		map[string]*schema.ParameterInfo{
			"id": {
				Type:     "integer",
				Desc:     "模板 ID",
				Required: true,
			},
		},
		func(args string) (string, error) {
			id := gjson.Get(args, "id").Int()
			if id <= 0 {
				return "参数 id 不能为空且必须为正整数", nil
			}
			content := assistant.NewPromptTemplateApi().GetPromptTemplateByID(int(id))
			if content == "" {
				return fmt.Sprintf("未找到 id=%d 的提示词模板", id), nil
			}
			result := map[string]any{"id": id, "content": content}
			bytes, _ := json.Marshal(result)
			return string(bytes), nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"SavePromptTemplate",
		"创建或更新提示词模板。id > 0 时为更新已有模板，否则为新建。当用户想保存、创建或修改提示词模板时使用。",
		map[string]*schema.ParameterInfo{
			"id": {
				Type:     "integer",
				Desc:     "可选，模板 ID。提供时为更新，不提供时为新建",
				Required: false,
			},
			"name": {
				Type:     "string",
				Desc:     "模板名称",
				Required: true,
			},
			"content": {
				Type:     "string",
				Desc:     "模板内容",
				Required: true,
			},
			"type": {
				Type:     "string",
				Desc:     "可选，模板类型（如 system/user）",
				Required: false,
			},
		},
		func(args string) (string, error) {
			name := gjson.Get(args, "name").String()
			content := gjson.Get(args, "content").String()
			if name == "" {
				return "参数 name 不能为空", nil
			}
			if content == "" {
				return "参数 content 不能为空", nil
			}
			template := models.PromptTemplate{
				Name:    name,
				Content: content,
				Type:    gjson.Get(args, "type").String(),
			}
			if id := gjson.Get(args, "id").Int(); id > 0 {
				template.ID = int(id)
			}
			result := assistant.NewPromptTemplateApi().AddPrompt(template)
			return result, nil
		},
	))

	tools = append(tools, NewDataToolWrapper(
		"DeletePromptTemplate",
		"按 ID 删除提示词模板。",
		map[string]*schema.ParameterInfo{
			"id": {
				Type:     "integer",
				Desc:     "模板 ID",
				Required: true,
			},
		},
		func(args string) (string, error) {
			id := gjson.Get(args, "id").Int()
			if id <= 0 {
				return "参数 id 不能为空且必须为正整数", nil
			}
			result := assistant.NewPromptTemplateApi().DelPrompt(uint(id))
			return result, nil
		},
	))

	return tools
}
