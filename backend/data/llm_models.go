package data

import (
	"context"
	"fmt"

	toolkit "go-stock/backend/data/toolkit"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// @Author spark
// @Date 2025/1/16 13:19
// @Desc
// -----------------------------------------------------------------------------------
// OpenAi 类型保留在 data 包：Go 不允许在类型所属包之外声明方法，且 tools 子包（llm 子包依赖它）的
// ToolHandler 签名引用 *data.OpenAi。OpenAI 直连聊天客户端逻辑已拆至子包 backend/data/llm，
// 流式对话方法在此仅做薄转发，实现经 LlmHooks（见 llm_bridge.go）由 llm 包在 init() 注入。
type OpenAi struct {
	ctx              context.Context
	BaseUrl          string  `json:"base_url"`
	ApiKey           string  `json:"api_key"`
	Model            string  `json:"model"`
	MaxTokens        int     `json:"max_tokens"`
	Temperature      float64 `json:"temperature"`
	Prompt           string  `json:"prompt"`
	TimeOut          int     `json:"time_out"`
	QuestionTemplate string  `json:"question_template"`
	CrawlTimeOut     int64   `json:"crawl_time_out"`
	KDays            int64   `json:"kDays"`
	BrowserPath      string  `json:"browser_path"`
	HttpProxy        string  `json:"httpProxy"`
	HttpProxyEnabled bool    `json:"httpProxyEnabled"`
	ExtraHeaders     string  `json:"extra_headers"`
	// SupportVision 模型是否支持视觉理解（图片输入）。仅视觉模型可将图片作为 image_url 内容块发送。
	SupportVision bool `json:"support_vision"`
	// ConfigName 用户自定义 AI 配置名（如"四维共振策略"），与真实模型名 Model 分开记录，
	// 避免配置名混入模型维度统计。
	ConfigName string `json:"config_name"`
	// ContextWindow 模型上下文窗口（输入+输出总容量，token），来自 AI 配置的 context_window；
	// 0 表示未知。老链路据此给工具 schema 做 token 预算裁剪（见 tools.FitToolsForQuestion）。
	ContextWindow int    `json:"context_window"`
	ChatSource    string `json:"-"`
}

func (o *OpenAi) Ctx() context.Context     { return o.ctx }
func (o *OpenAi) GetBaseURL() string       { return o.BaseUrl }
func (o *OpenAi) GetAPIKey() string        { return o.ApiKey }
func (o *OpenAi) GetModel() string         { return o.Model }
func (o *OpenAi) GetMaxTokens() int        { return o.MaxTokens }
func (o *OpenAi) GetTemperature() float64  { return o.Temperature }
func (o *OpenAi) GetTimeout() int          { return o.TimeOut }
func (o *OpenAi) IsHttpProxyEnabled() bool { return o.HttpProxyEnabled }
func (o *OpenAi) GetHttpProxy() string     { return o.HttpProxy }

func (o OpenAi) String() string {
	return fmt.Sprintf("OpenAi{BaseUrl: %s, Model: %s, MaxTokens: %d, Temperature: %.2f, Prompt: %s, TimeOut: %d, QuestionTemplate: %s, CrawlTimeOut: %d, KDays: %d, BrowserPath: %s, ApiKey: [MASKED]}",
		o.BaseUrl, o.Model, o.MaxTokens, o.Temperature, o.Prompt, o.TimeOut, o.QuestionTemplate, o.CrawlTimeOut, o.KDays, o.BrowserPath)
}

func (o *OpenAi) NewSummaryStockNewsStreamWithTools(userQuestion string, sysPromptId *int, tools []toolkit.Tool, thinking bool, history []map[string]interface{}, images []string) <-chan map[string]any {
	return LlmHooks.newSummaryStockNewsStreamWithTools(o, userQuestion, sysPromptId, tools, thinking, history, images)
}

func (o *OpenAi) NewSummaryStockNewsStream(userQuestion string, sysPromptId *int, think bool, history []map[string]interface{}, images []string) <-chan map[string]any {
	return LlmHooks.newSummaryStockNewsStream(o, userQuestion, sysPromptId, think, history, images)
}

func (o *OpenAi) NewChatStream(stock, stockCode, userQuestion string, sysPromptId *int, tools []toolkit.Tool, thinking bool) <-chan map[string]any {
	return LlmHooks.newChatStream(o, stock, stockCode, userQuestion, sysPromptId, tools, thinking)
}

func (o *OpenAi) SaveAIResponseResult(stockCode, stockName, result, chatId, question string) {
	err := db.Dao.Create(&models.AIResponseResult{
		StockCode: stockCode,
		StockName: stockName,
		ModelName: o.Model,
		Content:   result,
		ChatId:    chatId,
		Question:  question,
	}).Error
	if err != nil {
		logger.SugaredLogger.Errorf("failed to save ai response result: %v", err)
	}
}

func (o *OpenAi) GetAIResponseResult(stock string) *models.AIResponseResult {
	var result models.AIResponseResult
	db.Dao.Where("stock_code = ?", stock).Order("id desc").Limit(1).Find(&result)
	return &result
}
