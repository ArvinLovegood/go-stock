package main

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/duke-git/lancet/v2/strutil"
	"github.com/go-resty/resty/v2"
	"go-stock/backend/agent"
	"go-stock/backend/data"
	"go-stock/backend/data/assistant"
	httpclient "go-stock/backend/data/httpclient"
	llmapi "go-stock/backend/data/llm"
	markdownapi "go-stock/backend/data/markdown"
	signalapi "go-stock/backend/data/signal"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// AI 模型配置、提示词模板、分析结果与会话存取（从 app_agent_service.go 拆分，同包同名方法，函数体逐字保留）

func (s *AgentService) SaveAIResponseResult(stockCode, stockName, result, chatId, question string, aiConfigId int) {
	llmapi.NewDeepSeekOpenAi(s.app.ctx, aiConfigId).SaveAIResponseResult(stockCode, stockName, result, chatId, question)
}

func (s *AgentService) GetAIResponseResult(stock string) *models.AIResponseResult {
	return llmapi.NewDeepSeekOpenAi(s.app.ctx, 0).GetAIResponseResult(stock)
}

func (s *AgentService) GetPromptTemplates(name, promptType string) *[]models.PromptTemplate {
	return assistant.NewPromptTemplateApi().GetPromptTemplates(name, promptType)
}

func (s *AgentService) AddPrompt(prompt models.Prompt) string {
	promptTemplate := models.PromptTemplate{
		ID:      prompt.ID,
		Content: prompt.Content,
		Name:    prompt.Name,
		Type:    prompt.Type,
	}
	return assistant.NewPromptTemplateApi().AddPrompt(promptTemplate)
}

func (s *AgentService) DelPrompt(id uint) string {
	return assistant.NewPromptTemplateApi().DelPrompt(id)
}

// GetAiConfigs
//
//	@Description: // 获取 AiConfig 列表
//	@receiver a
//	@return error
func (s *AgentService) GetAiConfigs() []*data.AIConfig {
	return data.GetSettingConfig().AiConfigs
}

// UpdateAiConfigs 仅更新 AI 模型服务配置，供独立的 AI 模型服务管理页面调用
func (s *AgentService) UpdateAiConfigs(aiConfigs []*data.AIConfig) string {
	return data.UpdateAiConfigsOnly(aiConfigs)
}

// GetAiAssistantSession 获取 AI 助手会话消息列表，sessionId 为空时获取最新的
func (s *AgentService) GetAiAssistantSession(sessionId string) (*models.AiAssistantSessionResp, error) {
	return assistant.GetAiAssistantSession(sessionId)
}

// UploadImageToImageBed 将 base64 图片上传到免费图床（img.scdn.io），返回外链 URL。
// AI 助手视觉对话默认走外链 URL 模式：本地图先托管到图床转成 URL 再发送。
func (s *AgentService) UploadImageToImageBed(base64Data string, filename string) (string, error) {
	return markdownapi.UploadImageToImageBed(base64Data, filename)
}

// SaveAiAssistantSession 保存 AI 助手会话消息到数据库
func (s *AgentService) SaveAiAssistantSession(sessionId string, messages []models.AiAssistantMessage) error {
	return assistant.SaveAiAssistantSession(sessionId, messages)
}

// ListAiAssistantSessions 获取 AI 助手会话的元信息（sessionId/标题/更新时间/置顶），置顶优先、其余按更新时间倒序。
// keyword 非空时为搜索模式（匹配会话标题与内容），否则仅返回最近 limit 条。
func (s *AgentService) ListAiAssistantSessions(keyword string, limit int) []models.AiAssistantSessionMeta {
	list, err := assistant.ListAiAssistantSessions(keyword, limit)
	if err != nil {
		logger.SugaredLogger.Errorf("ListAiAssistantSessions failed: %v", err)
		return []models.AiAssistantSessionMeta{}
	}
	return list
}

// RenameAiAssistantSession 设置会话自定义标题；标题为空时清除自定义，回退为正文派生标题
func (s *AgentService) RenameAiAssistantSession(sessionId string, title string) error {
	return assistant.RenameAiAssistantSession(sessionId, title)
}

// SetAiAssistantSessionPinned 设置会话置顶标记，置顶会话在列表中排在最前
func (s *AgentService) SetAiAssistantSessionPinned(sessionId string, pinned bool) error {
	return assistant.SetAiAssistantSessionPinned(sessionId, pinned)
}

// DeleteAiAssistantSession 删除指定 AI 助手会话（含其对话记忆）：
// 先中断该会话正在进行的 Agent 运行，避免删除后后台仍在写入。
func (s *AgentService) DeleteAiAssistantSession(sessionId string) error {
	s.app.AbortChatWithAgentBySession(sessionId)
	return assistant.DeleteAiAssistantSession(sessionId)
}

// resolveAIConfigFetchProxy 解析配置页测试/拉取模型时应使用的代理地址。
// 与对话请求一致：仅当该 AI 配置开启 HTTP 代理且填写了地址时走代理，不回退全局爬虫代理。
func resolveAIConfigFetchProxy(httpProxyEnabled bool, httpProxy string) string {
	if !httpProxyEnabled {
		return ""
	}
	return strings.TrimSpace(httpProxy)
}

func newAIConfigFetchClient(baseUrl string, httpProxyEnabled bool, httpProxy string) *resty.Client {
	client := httpclient.CreateProxiedHTTPClient(30*time.Second, resolveAIConfigFetchProxy(httpProxyEnabled, httpProxy))
	client.SetBaseURL(baseUrl)
	return client
}

// aiModelItem /models 接口返回的单个模型。除 ID 外的字段目前仅用于 TrustedRouter。
type aiModelItem struct {
	ID            string `json:"id"`
	ContextLength int    `json:"context_length"`
	Architecture  struct {
		OutputModalities []string `json:"output_modalities"`
	} `json:"architecture"`
}

// isChatOrEmbedding 判断模型是否输出文本或向量（图片、视频、语音模型无法用于本应用）。
func (m aiModelItem) isChatOrEmbedding() bool {
	return slices.Contains(m.Architecture.OutputModalities, "text") ||
		slices.Contains(m.Architecture.OutputModalities, "embeddings")
}

func fetchAiModelItems(baseUrl, apiKey, extraHeaders string, httpProxyEnabled bool, httpProxy string) ([]aiModelItem, error) {
	baseUrl = strutil.Trim(baseUrl)
	apiKey = strutil.Trim(apiKey)
	if baseUrl == "" || apiKey == "" {
		return nil, fmt.Errorf("请先填写接口地址和 apiKey")
	}

	var respData struct {
		Data []aiModelItem `json:"data"`
	}

	isTrustedRouter := llmapi.IsTrustedRouterBaseURL(baseUrl)
	client := newAIConfigFetchClient(baseUrl, httpProxyEnabled, httpProxy)
	req := client.R().
		SetHeader("Content-Type", "application/json").
		SetResult(&respData)
	if isTrustedRouter {
		// 模型列表是公开接口，无需携带 apiKey；compact 视图体积更小，便于在超时前取回
		req = req.SetQueryParam("view", "compact")
	} else {
		req = req.SetHeader("Authorization", "Bearer "+apiKey)
	}
	if extra := llmapi.BuildExtraHeaders(baseUrl, extraHeaders, ""); len(extra) > 0 {
		req = req.SetHeaders(extra)
	}
	resp, err := req.Get("/models")
	if err != nil {
		logger.SugaredLogger.Errorf("FetchAiModels error: %v", err)
		return nil, err
	}
	if resp.IsError() {
		logger.SugaredLogger.Errorf("FetchAiModels http error: %s", resp.Status())
		return nil, fmt.Errorf("HTTP %s", resp.Status())
	}
	if isTrustedRouter {
		return slices.DeleteFunc(respData.Data, func(m aiModelItem) bool { return !m.isChatOrEmbedding() }), nil
	}
	return respData.Data, nil
}

func fetchAiModels(baseUrl, apiKey, extraHeaders string, httpProxyEnabled bool, httpProxy string) ([]string, error) {
	items, err := fetchAiModelItems(baseUrl, apiKey, extraHeaders, httpProxyEnabled, httpProxy)
	if err != nil {
		return []string{}, err
	}

	modelsList := make([]string, 0, len(items))
	for _, m := range items {
		if strings.TrimSpace(m.ID) != "" {
			modelsList = append(modelsList, m.ID)
		}
	}
	return modelsList, nil
}

// FetchAiModels
//
//	@Description: 根据接口地址与 apiKey 自动获取支持的模型列表（OpenAI/DeepSeek 兼容 /models 接口）
//	@receiver a
//	@param baseUrl 接口地址（如 https://api.deepseek.com）
//	@param apiKey  鉴权令牌
//	@param extraHeaders 自定义 HTTP Header（JSON 格式字符串，可为空）
//	@param httpProxyEnabled 该 AI 配置是否启用 HTTP 代理
//	@param httpProxy 该 AI 配置的 HTTP 代理地址
//	@return []string 模型 ID 列表
func (s *AgentService) FetchAiModels(baseUrl, apiKey, extraHeaders string, httpProxyEnabled bool, httpProxy string) []string {
	modelsList, err := fetchAiModels(baseUrl, apiKey, extraHeaders, httpProxyEnabled, httpProxy)
	if err != nil {
		return []string{}
	}
	return modelsList
}

// TestAiAPI 测试模型服务接口连通性。启用 HTTP 代理时走该配置的代理地址。
func (s *AgentService) TestAiAPI(baseUrl, apiKey, extraHeaders string, httpProxyEnabled bool, httpProxy string) string {
	if httpProxyEnabled && strings.TrimSpace(httpProxy) == "" {
		return "已启用 HTTP 代理，请填写代理地址"
	}
	modelsList, err := fetchAiModels(baseUrl, apiKey, extraHeaders, httpProxyEnabled, httpProxy)
	proxyHint := "直连"
	if proxyURL := resolveAIConfigFetchProxy(httpProxyEnabled, httpProxy); proxyURL != "" {
		proxyHint = "代理 " + proxyURL
	}
	if err != nil {
		return fmt.Sprintf("测试失败（%s）：%v", proxyHint, err)
	}
	if len(modelsList) == 0 {
		return fmt.Sprintf("接口已连通（%s），但未返回可用模型", proxyHint)
	}
	return fmt.Sprintf("测试成功（%s）：获取到 %d 个模型", proxyHint, len(modelsList))
}

func (s *AgentService) FetchAiModelInfo(baseUrl, apiKey, modelName, extraHeaders string, httpProxyEnabled bool, httpProxy string) *AiModelInfo {
	baseUrl = strutil.Trim(baseUrl)
	modelName = strutil.Trim(modelName)
	if baseUrl == "" || modelName == "" {
		return nil
	}

	info := &AiModelInfo{
		ModelName:     modelName,
		MaxTokens:     0,
		ContextWindow: 0,
		Source:        "",
	}

	if llmapi.IsTrustedRouterBaseURL(baseUrl) {
		// TrustedRouter 没有 /models/{id} 接口，上下文窗口从模型列表读取
		items, _ := fetchAiModelItems(baseUrl, apiKey, extraHeaders, httpProxyEnabled, httpProxy)
		for _, m := range items {
			if m.ID == modelName && m.ContextLength > 0 {
				info.ContextWindow = m.ContextLength
				info.Source = "api"
				break
			}
		}
	} else if apiKey != "" {
		type modelDetail struct {
			ID             string `json:"id"`
			MaxContextLen  int    `json:"max_context_length"`
			ContextLength  int    `json:"context_length"`
			MaxOutputTok   int    `json:"max_output_tokens"`
			MaxTokensField int    `json:"max_tokens"`
		}
		var detail modelDetail

		client := newAIConfigFetchClient(baseUrl, httpProxyEnabled, httpProxy)
		req := client.R().
			SetHeader("Authorization", "Bearer "+apiKey).
			SetHeader("Content-Type", "application/json").
			SetResult(&detail)
		if extra := llmapi.BuildExtraHeaders(baseUrl, extraHeaders, ""); len(extra) > 0 {
			req = req.SetHeaders(extra)
		}
		resp, err := req.Get("/models/" + modelName)

		if err == nil && !resp.IsError() && detail.ID != "" {
			// 上下文窗口：优先 max_context_length，其次 context_length
			if detail.MaxContextLen > 0 {
				info.ContextWindow = detail.MaxContextLen
				info.Source = "api"
			} else if detail.ContextLength > 0 {
				info.ContextWindow = detail.ContextLength
				info.Source = "api"
			}
			// 输出上限：优先 max_output_tokens，其次 max_tokens
			if detail.MaxOutputTok > 0 {
				info.MaxTokens = detail.MaxOutputTok
				info.Source = "api"
			} else if detail.MaxTokensField > 0 {
				info.MaxTokens = detail.MaxTokensField
				info.Source = "api"
			}
		}
	}

	// 兜底：从内置模型表补全未获取到的字段
	if info.ContextWindow == 0 {
		if cw := agent.GetBuiltinModelContextWindow(modelName); cw > 0 {
			info.ContextWindow = cw
			if info.Source == "" {
				info.Source = "builtin"
			}
		}
	}
	if info.MaxTokens == 0 {
		if mo := agent.GetBuiltinModelMaxOutput(modelName); mo > 0 {
			info.MaxTokens = mo
			if info.Source == "" {
				info.Source = "builtin"
			}
		}
	}

	return info
}

// CreateKnowledgeBase 创建知识库

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) AnalyzeSentiment(text string) models.SentimentResult {
	return signalapi.AnalyzeSentiment(text)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) AnalyzeSentimentWithFreqWeight(text string) map[string]any {
	result, cleanFrequencies := signalapi.NewsAnalyze(text, false)
	return map[string]any{
		"result":      result,
		"frequencies": cleanFrequencies,
	}
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) GetAIResponseResultList(query models.AIResponseResultQuery) *models.AIResponseResultPageData {
	page, err := assistant.NewAIResponseResultService().GetAIResponseResultList(query)
	if err != nil {
		return &models.AIResponseResultPageData{}
	}
	return page
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) DeleteAIResponseResult(id uint) string {
	err := assistant.NewAIResponseResultService().DeleteAIResponseResult(id)
	if err != nil {
		return "删除失败"
	}
	return "删除成功"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) BatchDeleteAIResponseResult(ids []uint) string {
	err := assistant.NewAIResponseResultService().BatchDeleteAIResponseResult(ids)
	if err != nil {
		return "删除失败"
	}
	return "删除成功"
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) GetPromptTemplateList(query models.PromptTemplateQuery) *models.PromptTemplatePageData {
	page, err := assistant.NewPromptTemplateApi().GetPromptTemplateList(&query)
	if err != nil {
		return &models.PromptTemplatePageData{}
	}
	return page
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) AddPromptTemplate(template models.PromptTemplate) string {
	return assistant.NewPromptTemplateApi().AddPrompt(template)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) UpdatePromptTemplate(template models.PromptTemplate) string {
	return assistant.NewPromptTemplateApi().AddPrompt(template)
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) DeletePromptTemplate(id uint) string {
	return assistant.NewPromptTemplateApi().DelPrompt(id)
}
