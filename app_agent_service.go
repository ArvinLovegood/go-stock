package main

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/duke-git/lancet/v2/strutil"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
	"go-stock/backend/data"
	"go-stock/backend/data/assistant"
	httpclient "go-stock/backend/data/httpclient"
	db "go-stock/backend/db"
	llmapi "go-stock/backend/data/llm"
	markdownapi "go-stock/backend/data/markdown"
	toolkit "go-stock/backend/data/toolkit"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// AgentService 智能体域：AI 对话与模型配置、知识库/长期记忆/用户画像、技能与 MCP、助手会话与提示词模板。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
type AgentService struct {
	app *App
}

func (s *AgentService) getAiTools() []toolkit.Tool {
	s.app.toolsOnce.Do(func() {
		s.app.AiTools = toolsapi.Tools(s.app.AiTools)
	})
	return s.app.AiTools
}

// PromptPlazaRequest 以 Go 后端代理的方式请求提示词广场 API，
// 规避 macOS WKWebView 的 App Transport Security 对明文 HTTP 的限制，
// 前端不应直接 fetch 远程广场接口。
// 主地址网络层不可用（超时/连接失败）时自动回退备用地址重试，见 data.PromptPlazaApiBases。
// method: GET/POST/PUT/DELETE
// apiBase: 广场 API 根地址，如 https://go-stock.sparkmemory.top/api；为空时按默认主地址处理
// path: 接口路径，如 /auth/register
// query: URL 查询参数，可为 nil；nil 值与空字符串会被跳过，与前端原 fetch 行为一致
// body: 请求体 JSON 字符串，可为空
// token: 鉴权 token，可为空
// 返回响应体解析后的 map（含 code/message/data），网络或解析失败时 code != 0。
func (s *AgentService) PromptPlazaRequest(method, apiBase, path string, query map[string]any, body, token string) map[string]any {
	result := map[string]any{"code": -1, "message": "", "data": nil}
	params := make(map[string]string, len(query))
	for k, v := range query {
		if v == nil {
			continue
		}
		s := fmt.Sprintf("%v", v)
		if s == "" {
			continue
		}
		params[k] = s
	}

	bases := data.PromptPlazaApiBases(apiBase)
	client := httpclient.CreateHTTPClientWithTimeout(promptPlazaTryTimeout)
	var lastErr error
	for i, base := range bases {
		url := strings.TrimRight(base, "/") + path
		req := client.R().SetHeader("Content-Type", "application/json")
		if token != "" {
			req = req.SetHeader("Authorization", "Bearer "+token)
		}
		if len(params) > 0 {
			req = req.SetQueryParams(params)
		}
		if body != "" {
			req = req.SetBody(body)
		}

		resp, err := req.Execute(strings.ToUpper(method), url)
		if err != nil {
			// 网络层失败（超时/连接失败）：主地址不可用时回退备用地址重试
			lastErr = err
			if i+1 < len(bases) {
				logger.SugaredLogger.Warnf("广场请求失败，回退备用地址重试：%s | err=%v", url, err)
			}
			continue
		}

		var respData map[string]any
		if err := json.Unmarshal(resp.Body(), &respData); err != nil {
			result["message"] = "响应解析失败: " + err.Error()
			return result
		}
		if respData == nil {
			respData = map[string]any{}
		}
		if _, ok := respData["code"]; !ok {
			respData["code"] = -1
		}
		return respData
	}

	if lastErr != nil {
		result["message"] = lastErr.Error()
	}
	return result
}

func (s *AgentService) NewChatStream(stock, stockCode, question string, aiConfigId int, sysPromptId *int, enableTools bool, think bool) {
	defer func() {
		if err := recover(); err != nil {
			logger.SugaredLogger.Errorf("NewChatStream panic: %v", err)
			runtime.EventsEmit(s.app.ctx, "newChatStream", map[string]any{
				"code":    0,
				"content": fmt.Sprintf("AI分析异常: %v", err),
			})
			runtime.EventsEmit(s.app.ctx, "newChatStream", "DONE")
		}
	}()
	var msgs <-chan map[string]any
	if enableTools {
		msgs = llmapi.NewDeepSeekOpenAi(s.app.ctx, aiConfigId).NewChatStream(stock, stockCode, question, sysPromptId, s.app.getAiTools(), think)
	} else {
		msgs = llmapi.NewDeepSeekOpenAi(s.app.ctx, aiConfigId).NewChatStream(stock, stockCode, question, sysPromptId, []toolkit.Tool{}, think)
	}
	for msg := range msgs {
		runtime.EventsEmit(s.app.ctx, "newChatStream", msg)
	}
	runtime.EventsEmit(s.app.ctx, "newChatStream", "DONE")
}

// 资讯 AI 解读流：全局单活流，新流顶掉旧流；AbortNewsAI 通过取消 context 中断底层 HTTP 请求。
var (
	newsAIStreamMu      sync.Mutex
	newsAIStreamCancel  context.CancelFunc
	newsAIStreamSeq     int64 // 当前活跃流 ID，防止旧流结束时误清新流的取消句柄
)

// newsAIUserMessage 组装资讯解读的首轮用户消息。
func newsAIUserMessage(title, content, source, dataTime string) string {
	var sb strings.Builder
	sb.WriteString("请解读以下资讯：\n")
	if strings.TrimSpace(source) != "" {
		sb.WriteString("【来源】" + source + "\n")
	}
	if strings.TrimSpace(dataTime) != "" {
		sb.WriteString("【时间】" + dataTime + "\n")
	}
	if strings.TrimSpace(title) != "" {
		sb.WriteString("【标题】" + title + "\n")
	}
	sb.WriteString("【正文】" + content)
	return sb.String()
}

const newsAISystemPrompt = `你是一名资深A股投资分析师，擅长从海量资讯中快速识别投资信号，可以调用工具查询实时行情、板块与资金流数据来核实判断。
用户会给你一条市场资讯，请输出：
1. **资讯速读**：用 2~3 句话概括这条资讯的核心事实（是谁、做了什么、影响谁）。
2. **影响分析**：利好/利空哪些方向，逻辑链条是什么；区分短期情绪影响与中期基本面影响。
3. **潜在机会**：受益的行业/概念板块与代表性个股方向（如资讯中已提及个股则展开分析），并给出关注思路（事件驱动跟踪、逢低布局、等待确认等）。
4. **风险提示**：需要警惕的证伪条件与不确定性。

要求：
- 涉及具体行情/资金数据时优先调用工具核实，不要凭记忆编造；工具调用控制在 4 次以内，无关数据不要查询。
- 直接输出 Markdown，四个部分用小标题分隔；如资讯信息量过少，如实说明而不是强行编造。
- 涉及个股仅作分析参考，不构成投资建议，最后一行注明「以上分析由 AI 生成，仅供参考，不构成投资建议」。
- 语言简洁凝练，总长度控制在 500 字以内。`

// newsAIModelName 按配置 ID 取模型名（入库记录用）。
func newsAIModelName(aiConfigId int) string {
	settingConfig := data.GetSettingConfig()
	for _, cfg := range settingConfig.AiConfigs {
		if uint(aiConfigId) == cfg.ID {
			return cfg.ModelName
		}
	}
	return ""
}

// runNewsAIStream 资讯解读流的共享执行器：管理取消上下文、拉起 LLM、把增量转发到 newsAIStream 事件。
// onComplete 在流结束（含手动中止）后回调，参数为累计的完整回答文本，用于入库。
func (s *AgentService) runNewsAIStream(messages []map[string]interface{}, question string, aiConfigId int, onComplete func(answer string)) {
	event := "newsAIStream"
	newsAIStreamMu.Lock()
	if newsAIStreamCancel != nil {
		// 同一时刻只保留一条解读流：新请求取消旧请求
		newsAIStreamCancel()
	}
	streamCtx, cancel := context.WithCancel(s.app.ctx)
	newsAIStreamCancel = cancel
	newsAIStreamSeq++
	streamId := newsAIStreamSeq
	newsAIStreamMu.Unlock()

	ch := make(chan map[string]any, 512)
	o := llmapi.NewDeepSeekOpenAi(streamCtx, aiConfigId)
	go func() {
		defer func() {
			if err := recover(); err != nil {
				logger.SugaredLogger.Errorf("runNewsAIStream goroutine panic: %v", err)
			}
		}()
		// 挂载全局 AI 工具（行情/板块/资金流等）：模型可调用工具核实实时数据再下结论
		llmapi.AskAiWithTools(o, nil, messages, ch, question, s.app.getAiTools(), false)
		close(ch)
	}()
	go func() {
		defer func() {
			// 流结束后清理取消句柄；仅当仍是本流时才清空（避免旧流结束误清新流的句柄）
			newsAIStreamMu.Lock()
			if newsAIStreamSeq == streamId {
				newsAIStreamCancel = nil
			}
			newsAIStreamMu.Unlock()
		}()
		var answer strings.Builder
		for msg := range ch {
			// 用户手动中止后停止转发剩余增量
			if streamCtx.Err() != nil {
				break
			}
			if c, ok := msg["content"].(string); ok {
				answer.WriteString(c)
			}
			if c, ok := msg["reasoning_content"].(string); ok {
				answer.WriteString(c)
			}
			if c, ok := msg["extraContent"].(string); ok {
				answer.WriteString(c)
			}
			runtime.EventsEmit(s.app.ctx, event, msg)
		}
		if onComplete != nil {
			onComplete(answer.String())
		}
		runtime.EventsEmit(s.app.ctx, event, "DONE")
	}()
}

// InterpretNewsStream AI 解读单条资讯并挖掘潜在投资机会（流式输出）。
// 事件名 newsAIStream：增量消息为 map（content/reasoning_content/extraContent），结束时发送 "DONE"。
// 与 NewChatStream 的全局 newChatStream 事件相互独立，避免与个股 AI 分析监听互相串扰。
// 挂载全局 AI 工具（行情/板块/资金流等实时数据查询），模型可先取证再输出结论。
// 解读记录（news_ai_interpretation）在流开始时创建并返回 ID，流结束后回填 Answer（手动中止也保留已输出部分）。
func (s *AgentService) InterpretNewsStream(title, content, source, dataTime string, aiConfigId int) *models.NewsAIInterpretation {
	defer func() {
		if err := recover(); err != nil {
			logger.SugaredLogger.Errorf("InterpretNewsStream panic: %v", err)
			runtime.EventsEmit(s.app.ctx, "newsAIStream", map[string]any{
				"code":    0,
				"content": fmt.Sprintf("AI解读异常: %v", err),
			})
			runtime.EventsEmit(s.app.ctx, "newsAIStream", "DONE")
		}
	}()
	// 先落解读记录行（Answer 待流结束后回填），把 ID 返回给前端用于关联追问
	record := &models.NewsAIInterpretation{
		Title:       title,
		Source:      source,
		DataTime:    dataTime,
		NewsContent: content,
		ModelName:   newsAIModelName(aiConfigId),
		AiConfigId:  uint(aiConfigId),
	}
	if result := db.Dao.Create(record); result.Error != nil {
		logger.SugaredLogger.Errorf("save news AI interpretation failed: %v", result.Error)
		record.ID = 0
	}
	messages := []map[string]interface{}{
		{"role": "system", "content": newsAISystemPrompt},
		{"role": "user", "content": newsAIUserMessage(title, content, source, dataTime)},
	}
	recordId := record.ID
	s.runNewsAIStream(messages, title, aiConfigId, func(answer string) {
		if recordId == 0 || answer == "" {
			return
		}
		if err := db.Dao.Model(&models.NewsAIInterpretation{}).Where("id = ?", recordId).
			Update("answer", answer).Error; err != nil {
			logger.SugaredLogger.Errorf("update news AI interpretation answer failed: %v", err)
		}
	})
	return record
}

// InterpretNewsFollowUpStream 资讯解读追问（流式输出，带多轮上下文）。
// interpretationId 为解读记录 ID（InterpretNewsStream 返回），用于关联保存追问记录。
// historyJson 为此前对话轮次 JSON 数组（仅含 role=user/assistant 的 content 文本，不含 system），
// 例如 [{"role":"user","content":"请解读以下资讯：..."},{"role":"assistant","content":"...解读 Markdown..."}]。
// 事件流与 InterpretNewsStream 相同（newsAIStream），前端以同一监听处理。
// 追问记录（news_ai_follow_up）在流开始时创建并返回 ID，流结束后回填 Answer（手动中止也保留已输出部分）。
func (s *AgentService) InterpretNewsFollowUpStream(interpretationId uint, question, historyJson string, aiConfigId int) *models.NewsAIFollowUp {
	defer func() {
		if err := recover(); err != nil {
			logger.SugaredLogger.Errorf("InterpretNewsFollowUpStream panic: %v", err)
			runtime.EventsEmit(s.app.ctx, "newsAIStream", map[string]any{
				"code":    0,
				"content": fmt.Sprintf("AI解读异常: %v", err),
			})
			runtime.EventsEmit(s.app.ctx, "newsAIStream", "DONE")
		}
	}()
	// 先落追问记录行（Answer 待流结束后回填）
	followUp := &models.NewsAIFollowUp{
		InterpretationId: interpretationId,
		Question:         question,
		ModelName:        newsAIModelName(aiConfigId),
		AiConfigId:       uint(aiConfigId),
	}
	if result := db.Dao.Create(followUp); result.Error != nil {
		logger.SugaredLogger.Errorf("save news AI follow up failed: %v", result.Error)
		followUp.ID = 0
	}
	messages := []map[string]interface{}{
		{"role": "system", "content": newsAISystemPrompt},
	}
	var history []map[string]interface{}
	if err := json.Unmarshal([]byte(historyJson), &history); err != nil {
		logger.SugaredLogger.Warnf("InterpretNewsFollowUpStream invalid history json: %v", err)
	}
	for _, item := range history {
		role, _ := item["role"].(string)
		content, _ := item["content"].(string)
		if content == "" {
			continue
		}
		if role != "user" && role != "assistant" {
			continue
		}
		messages = append(messages, map[string]interface{}{"role": role, "content": content})
	}
	messages = append(messages, map[string]interface{}{
		"role":    "user",
		"content": "请基于以上解读与对话，回答我的追问：\n" + question,
	})
	followUpId := followUp.ID
	s.runNewsAIStream(messages, question, aiConfigId, func(answer string) {
		if followUpId == 0 || answer == "" {
			return
		}
		if err := db.Dao.Model(&models.NewsAIFollowUp{}).Where("id = ?", followUpId).
			Update("answer", answer).Error; err != nil {
			logger.SugaredLogger.Errorf("update news AI follow up answer failed: %v", err)
		}
	})
	return followUp
}

// AbortNewsAI 手动中止当前资讯解读流（取消底层 HTTP 请求与工具调用）。
func (s *AgentService) AbortNewsAI() {
	newsAIStreamMu.Lock()
	cancel := newsAIStreamCancel
	newsAIStreamCancel = nil
	newsAIStreamMu.Unlock()
	if cancel != nil {
		logger.SugaredLogger.Infof("AbortNewsAI: news AI stream canceled by user")
		cancel()
	}
}

// NewsAIHistory 资讯 AI 解读历史：解读记录 + 关联的追问问答。
type NewsAIHistory struct {
	Interpretation *models.NewsAIInterpretation `json:"interpretation"`
	FollowUps      []*models.NewsAIFollowUp     `json:"followUps"`
}

// GetNewsAIHistory 按资讯标识（标题+来源+时间+正文）查询已保存的 AI 解读与追问历史。
// 无历史记录时返回 nil（前端据此自动发起新解读）。
func (s *AgentService) GetNewsAIHistory(title, source, dataTime, content string) *NewsAIHistory {
	var rec models.NewsAIInterpretation
	q := db.Dao.Where("title = ? AND source = ? AND data_time = ?", title, source, dataTime)
	if content != "" {
		q = q.Where("news_content = ?", content)
	}
	if err := q.Order("created_at DESC").First(&rec).Error; err != nil {
		return nil
	}
	var followUps []*models.NewsAIFollowUp
	if err := db.Dao.Where("interpretation_id = ?", rec.ID).Order("created_at ASC").Find(&followUps).Error; err != nil {
		logger.SugaredLogger.Warnf("query news AI follow ups failed: %v", err)
	}
	return &NewsAIHistory{
		Interpretation: &rec,
		FollowUps:      followUps,
	}
}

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

// FetchAiModels
//
//	@Description: 根据接口地址与 apiKey 自动获取支持的模型列表（OpenAI/DeepSeek 兼容 /models 接口）
//	@receiver a
//	@param baseUrl 接口地址（如 https://api.deepseek.com）
//	@param apiKey  鉴权令牌
//	@param extraHeaders 自定义 HTTP Header（JSON 格式字符串，可为空）
//	@return []string 模型 ID 列表
func (s *AgentService) FetchAiModels(baseUrl, apiKey, extraHeaders string) []string {
	baseUrl = strutil.Trim(baseUrl)
	apiKey = strutil.Trim(apiKey)
	if baseUrl == "" || apiKey == "" {
		return []string{}
	}

	type modelItem struct {
		ID string `json:"id"`
	}
	var respData struct {
		Data []modelItem `json:"data"`
	}

	client := httpclient.SharedHTTPClient
	client.SetBaseURL(baseUrl)

	req := client.R().
		SetHeader("Authorization", "Bearer "+apiKey).
		SetHeader("Content-Type", "application/json").
		SetResult(&respData)
	if extra := llmapi.BuildExtraHeaders(extraHeaders, ""); len(extra) > 0 {
		req = req.SetHeaders(extra)
	}
	resp, err := req.Get("/models")
	if err != nil {
		logger.SugaredLogger.Errorf("FetchAiModels error: %v", err)
		return []string{}
	}
	if resp.IsError() {
		logger.SugaredLogger.Errorf("FetchAiModels http error: %s", resp.Status())
		return []string{}
	}

	modelsList := make([]string, 0, len(respData.Data))
	for _, m := range respData.Data {
		if strings.TrimSpace(m.ID) != "" {
			modelsList = append(modelsList, m.ID)
		}
	}
	return modelsList
}

func (s *AgentService) FetchAiModelInfo(baseUrl, apiKey, modelName, extraHeaders string) *AiModelInfo {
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

	if apiKey != "" {
		type modelDetail struct {
			ID             string `json:"id"`
			MaxContextLen  int    `json:"max_context_length"`
			ContextLength  int    `json:"context_length"`
			MaxOutputTok   int    `json:"max_output_tokens"`
			MaxTokensField int    `json:"max_tokens"`
		}
		var detail modelDetail

		client := httpclient.SharedHTTPClient
		client.SetBaseURL(baseUrl)

		req := client.R().
			SetHeader("Authorization", "Bearer "+apiKey).
			SetHeader("Content-Type", "application/json").
			SetResult(&detail)
		if extra := llmapi.BuildExtraHeaders(extraHeaders, ""); len(extra) > 0 {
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
func (s *AgentService) CreateKnowledgeBase(name, description string, aiConfigID uint, embeddingModel string) (*agent.KnowledgeBaseInfo, error) {
	return agent.NewKnowledgeBaseApi().CreateKB(name, description, aiConfigID, embeddingModel)
}

// ListAIServicesForKB 列出可用于知识库 embedding 的 AI 服务（前端下拉选择用）
func (s *AgentService) ListAIServicesForKB() ([]agent.KBAIServiceOption, error) {
	return agent.NewKnowledgeBaseApi().ListAIServicesForKB()
}

// GetLongTermMemoryAiConfigId 读取长期记忆绑定的向量服务 ID（0=自动）
func (s *AgentService) GetLongTermMemoryAiConfigId() int {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryAiConfigId()
}

// SetLongTermMemoryAiConfigId 设置长期记忆绑定的向量服务 ID
func (s *AgentService) SetLongTermMemoryAiConfigId(id int) error {
	return agent.NewKnowledgeBaseApi().SetLongTermMemoryAiConfigId(id)
}

// GetLongTermMemoryRetentionSetting 读取长期记忆保留策略设置（条数上限/保留天数，含默认值）
func (s *AgentService) GetLongTermMemoryRetentionSetting() *agent.LTMMemoryRetentionSetting {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryRetentionSetting()
}

// warmupVectorStore 后台预热向量库（startup 调用）：完成一次性迁移并加载持久化库，
// 使打开知识库/长期记忆页签及 Agent 首次检索零等待。异步执行，不阻塞启动。
func (s *AgentService) warmupVectorStore() {
	agent.WarmupVectorStores()
}

// SetLongTermMemoryRetentionSetting 设置长期记忆保留策略（任意一项 <=0 恢复默认），
// 保存后立即触发一次后台清理使新配置生效
func (s *AgentService) SetLongTermMemoryRetentionSetting(maxCount int, retentionDays int) error {
	return agent.NewKnowledgeBaseApi().SetLongTermMemoryRetentionSetting(maxCount, retentionDays)
}

// ListKnowledgeBases 列出所有知识库（按创建时间升序）
func (s *AgentService) ListKnowledgeBases() []*agent.KnowledgeBaseInfo {
	return agent.NewKnowledgeBaseApi().ListKB()
}

// GetKnowledgeBase 获取指定知识库的元信息
func (s *AgentService) GetKnowledgeBase(name string) (*agent.KnowledgeBaseInfo, error) {
	return agent.NewKnowledgeBaseApi().GetKB(name)
}

// DeleteKnowledgeBase 删除指定知识库（包括所有文档与 collection）
func (s *AgentService) DeleteKnowledgeBase(name string) error {
	return agent.NewKnowledgeBaseApi().DeleteKB(name)
}

// AddKBDocument 向指定 KB 添加一段文本（自动切片入库）
func (s *AgentService) AddKBDocument(kbName, content, source string) ([]string, error) {
	return agent.NewKnowledgeBaseApi().AddDocument(kbName, content, source)
}

// UploadKBFile 解析指定文件并入库到 KB（支持 .txt/.md）
func (s *AgentService) UploadKBFile(kbName, filePath string) ([]string, error) {
	return agent.NewKnowledgeBaseApi().UploadFile(kbName, filePath)
}

// UploadKBFiles 批量导入多个文件到 KB（异步后台处理，立即返回）
func (s *AgentService) UploadKBFiles(kbName string, filePaths []string) error {
	return agent.NewKnowledgeBaseApi().UploadFiles(kbName, filePaths)
}

// GetKBVectorizingStatus 查询指定 KB 的向量化状态
func (s *AgentService) GetKBVectorizingStatus(kbName string) (*agent.KBVectorizingStatus, error) {
	return agent.NewKnowledgeBaseApi().GetKBVectorizingStatus(kbName), nil
}

// GetAllKBVectorizingStatuses 查询所有 KB 的向量化状态（前端轮询用）
func (s *AgentService) GetAllKBVectorizingStatuses() (map[string]*agent.KBVectorizingStatus, error) {
	return agent.NewKnowledgeBaseApi().GetAllKBVectorizingStatuses(), nil
}

// SearchKnowledgeBase 在指定 KB 中检索语义相关文档
func (s *AgentService) SearchKnowledgeBase(kbName, query string, topK int) ([]agent.KnowledgeBaseSearchResult, error) {
	return agent.NewKnowledgeBaseApi().SearchKB(kbName, query, topK)
}

// ListKBDocuments 列出指定 KB 中的所有文档切片
func (s *AgentService) ListKBDocuments(kbName string) ([]agent.KnowledgeBaseDocument, error) {
	return agent.NewKnowledgeBaseApi().ListDocuments(kbName)
}

// ListKBDocumentsPaged 分页返回指定 KB 的文档列表（后台分页）
func (s *AgentService) ListKBDocumentsPaged(kbName string, page, pageSize int) (*agent.KBDocumentsPage, error) {
	return agent.NewKnowledgeBaseApi().ListDocumentsPaged(kbName, page, pageSize)
}

// DeleteKBDocument 从指定 KB 中删除单个文档
func (s *AgentService) DeleteKBDocument(kbName, docID string) error {
	return agent.NewKnowledgeBaseApi().DeleteDocument(kbName, docID)
}

// PickKBFilePath 弹出系统文件选择对话框，返回用户选择的文件绝对路径。
// 用于知识库文档上传场景：前端调用此方法获取路径后再调用 UploadKBFile。
// 用户取消选择时返回空字符串。
func (s *AgentService) PickKBFilePath() (string, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择知识库文档",
		Filters: []runtime.FileFilter{
			{DisplayName: "文本/Markdown (*.txt;*.md)", Pattern: "*.txt;*.md"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	return runtime.OpenFileDialog(s.app.ctx, dialogOptions)
}

// PickKBFilePaths 弹出系统多选文件对话框，返回用户选择的文件绝对路径数组。
// 用于知识库批量导入场景：前端调用此方法获取路径数组后再调用 UploadKBFiles。
// 用户取消选择时返回空数组。
func (s *AgentService) PickKBFilePaths() ([]string, error) {
	dialogOptions := runtime.OpenDialogOptions{
		Title: "选择知识库文档（可多选）",
		Filters: []runtime.FileFilter{
			{DisplayName: "文本/Markdown (*.txt;*.md)", Pattern: "*.txt;*.md"},
			{DisplayName: "所有文件 (*.*)", Pattern: "*.*"},
		},
	}
	return runtime.OpenMultipleFilesDialog(s.app.ctx, dialogOptions)
}

// BuildKBGraph 异步构建知识库的知识图谱（LLM 抽取实体关系）
// aiConfigID>0 用指定对话服务，=0 自动取首个 chat 类型
func (s *AgentService) BuildKBGraph(kbName string, aiConfigID uint) error {
	return agent.NewKnowledgeBaseApi().BuildKBGraph(kbName, aiConfigID)
}

// GetKBGraph 读取指定 KB 的知识图谱数据（未构建时返回 nil, nil）
func (s *AgentService) GetKBGraph(kbName string) (*agent.KBGraph, error) {
	return agent.NewKnowledgeBaseApi().GetKBGraph(kbName)
}

// GetKBGraphBuildStatus 查询指定 KB 的图谱构建状态
func (s *AgentService) GetKBGraphBuildStatus(kbName string) (*agent.KBGraphBuildStatus, error) {
	return agent.NewKnowledgeBaseApi().GetKBGraphBuildStatus(kbName), nil
}

// DeleteKBGraph 删除指定 KB 的知识图谱
func (s *AgentService) DeleteKBGraph(kbName string) error {
	return agent.NewKnowledgeBaseApi().DeleteKBGraph(kbName)
}

// GetLongTermMemoryInfo 获取长期记忆向量库信息（文档数、就绪状态、绑定服务）
func (s *AgentService) GetLongTermMemoryInfo() (*agent.LTMInfo, error) {
	return agent.NewKnowledgeBaseApi().GetLongTermMemoryInfo(), nil
}

// SearchLongTermMemory 检索长期记忆（语义召回历史问答）
func (s *AgentService) SearchLongTermMemory(query string, topK int) ([]agent.MemoryRecall, error) {
	return agent.NewKnowledgeBaseApi().SearchLongTermMemory(query, topK)
}

// SearchAllKnowledge 跨所有自定义知识库 + 长期记忆统一检索
func (s *AgentService) SearchAllKnowledge(query string, topK int) ([]agent.UnifiedKnowledgeHit, error) {
	return agent.NewKnowledgeBaseApi().SearchAllKnowledge(query, topK)
}

// SubmitAgentFeedback 提交用户对 Agent 回答的反馈（👍/👎 + 可选原因）
func (s *AgentService) SubmitAgentFeedback(fb *models.AgentFeedback) error {
	return agent.NewAgentFeedbackApi().SubmitFeedback(fb)
}

// ListAgentFeedback 分页查询反馈记录
func (s *AgentService) ListAgentFeedback(page, pageSize int) (agent.FeedbackPageData, error) {
	return agent.NewAgentFeedbackApi().ListFeedback(page, pageSize)
}

// GetAgentFeedbackStats 获取反馈聚合统计
func (s *AgentService) GetAgentFeedbackStats() (*agent.FeedbackStats, error) {
	return agent.NewAgentFeedbackApi().FeedbackStats()
}

// DeleteAgentFeedback 删除单条反馈
func (s *AgentService) DeleteAgentFeedback(id uint) error {
	return agent.NewAgentFeedbackApi().DeleteFeedback(id)
}

// ClearAgentFeedback 清空所有反馈
func (s *AgentService) ClearAgentFeedback() error {
	return agent.NewAgentFeedbackApi().ClearFeedback()
}

// GetUserProfile 读取当前用户画像（"Agent 对我的了解"页面预览）
func (s *AgentService) GetUserProfile() string {
	return agent.NewUserProfileApi().GetUserProfile()
}

func (s *AgentService) GetUserProfileUpdatedAt() string {
	return agent.NewUserProfileApi().GetUserProfileUpdatedAt()
}

func (s *AgentService) GetUserProfileSnapshot() *agent.UserProfileSnapshot {
	return agent.NewUserProfileApi().GetUserProfileSnapshot()
}

// GetUserProfileEnabled 获取用户画像是否注入 Agent
func (s *AgentService) GetUserProfileEnabled() bool {
	return agent.NewUserProfileApi().GetUserProfileEnabled()
}

// SetUserProfileEnabled 设置用户画像是否注入 Agent
func (s *AgentService) SetUserProfileEnabled(enabled bool) error {
	return agent.NewUserProfileApi().SetUserProfileEnabled(enabled)
}

// SaveUserProfile 手动覆盖用户画像
func (s *AgentService) SaveUserProfile(content string) error {
	return agent.NewUserProfileApi().SaveUserProfile(content)
}

// RelearnUserProfile 一键重新学习用户画像
func (s *AgentService) RelearnUserProfile() (string, error) {
	return agent.NewUserProfileApi().RelearnUserProfile()
}

// ClearUserProfile 清空用户画像
func (s *AgentService) ClearUserProfile() error {
	return agent.NewUserProfileApi().ClearUserProfile()
}

// GetProfileLearnAiConfigId 获取画像学习模型设置（0=自动模式）
func (s *AgentService) GetProfileLearnAiConfigId() int {
	return agent.NewUserProfileApi().GetProfileLearnAiConfigId()
}

// SetProfileLearnAiConfigId 设置画像学习模型（传 0 恢复自动模式）
func (s *AgentService) SetProfileLearnAiConfigId(aiConfigId int) error {
	return agent.NewUserProfileApi().SetProfileLearnAiConfigId(aiConfigId)
}

func (s *AgentService) CreateMCPServer(server *models.MCPServer) string {
	err := llmapi.NewMCPServerApi().Create(server)
	if err != nil {
		logger.SugaredLogger.Errorf("创建MCP服务器失败: %v", err)
		return "创建失败: " + err.Error()
	}
	return "创建成功"
}

func (s *AgentService) UpdateMCPServer(server *models.MCPServer) string {
	err := llmapi.NewMCPServerApi().Update(server)
	if err != nil {
		logger.SugaredLogger.Errorf("更新MCP服务器失败: %v", err)
		return "更新失败: " + err.Error()
	}
	return "更新成功"
}

func (s *AgentService) DeleteMCPServer(id uint) string {
	err := llmapi.NewMCPServerApi().Delete(id)
	if err != nil {
		logger.SugaredLogger.Errorf("删除MCP服务器失败: %v", err)
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

func (s *AgentService) GetMCPServerByID(id uint) *models.MCPServer {
	server, err := llmapi.NewMCPServerApi().GetByID(id)
	if err != nil {
		logger.SugaredLogger.Errorf("获取MCP服务器失败: %v", err)
		return nil
	}
	return server
}

func (s *AgentService) GetMCPServerList(query *models.MCPServerQuery) *models.MCPServerPageResp {
	return llmapi.NewMCPServerApi().List(query)
}

func (s *AgentService) EnableMCPServer(id uint, enable bool) string {
	err := llmapi.NewMCPServerApi().EnableServer(id, enable)
	if err != nil {
		logger.SugaredLogger.Errorf("启用/禁用MCP服务器失败: %v", err)
		return "操作失败: " + err.Error()
	}
	if enable {
		return "已启用"
	}
	return "已禁用"
}

func (s *AgentService) TestMCPServer(id uint) string {
	result, err := llmapi.NewMCPServerApi().TestConnection(id)
	if err != nil {
		logger.SugaredLogger.Errorf("测试MCP服务器连接失败: %v", err)
		return "测试失败: " + err.Error()
	}
	return result
}

// StartMCPOAuth 启动 MCP 服务器的 OAuth 授权流程：
// 后端完成元数据发现/客户端注册/loopback 监听，并自动打开系统浏览器。
// 授权结果通过服务器状态（status/testResult）反馈，前端刷新列表查看。
func (s *AgentService) StartMCPOAuth(id uint) string {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	authURL, err := llmapi.NewMCPServerApi().StartOAuth(ctx, id)
	if err != nil {
		logger.SugaredLogger.Errorf("启动MCP OAuth授权失败: %v", err)
		return "授权启动失败: " + err.Error()
	}

	// 拉起系统浏览器完成腾讯账号登录授权
	if s.app.ctx != nil {
		runtime.BrowserOpenURL(s.app.ctx, authURL)
	}
	return "已打开浏览器，请完成授权后回到 go-stock 点击「测试」验证连接"
}

func (s *AgentService) CreateSkill(skill *models.Skill) string {
	err := assistant.NewSkillApi().Create(skill)
	if err != nil {
		logger.SugaredLogger.Errorf("创建技能失败: %v", err)
		return "创建失败: " + err.Error()
	}
	return "创建成功"
}

func (s *AgentService) UpdateSkill(skill *models.Skill) string {
	err := assistant.NewSkillApi().Update(skill)
	if err != nil {
		logger.SugaredLogger.Errorf("更新技能失败: %v", err)
		return "更新失败: " + err.Error()
	}
	return "更新成功"
}

func (s *AgentService) DeleteSkill(id uint) string {
	err := assistant.NewSkillApi().Delete(id)
	if err != nil {
		logger.SugaredLogger.Errorf("删除技能失败: %v", err)
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

func (s *AgentService) GetSkillByID(id uint) *models.Skill {
	skill, err := assistant.NewSkillApi().GetByID(id)
	if err != nil {
		logger.SugaredLogger.Errorf("获取技能失败: %v", err)
		return nil
	}
	return skill
}

func (s *AgentService) GetSkillList(query *models.SkillQuery) *models.SkillPageResp {
	return assistant.NewSkillApi().List(query)
}

func (s *AgentService) EnableSkill(id uint, enable bool) string {
	err := assistant.NewSkillApi().EnableSkill(id, enable)
	if err != nil {
		logger.SugaredLogger.Errorf("启用/禁用技能失败: %v", err)
		return "操作失败: " + err.Error()
	}
	if enable {
		return "已启用"
	}
	return "已禁用"
}

func (s *AgentService) GetAllSkills() []models.Skill {
	return assistant.NewSkillApi().GetAll()
}

// ImportSkillPackage
//
//	@Description: 导入技能包（zip 格式）到本地 skills 目录。用户可从其他网站下载 skill 包后导入。
//	@receiver a
//	@return string 导入结果消息
func (s *AgentService) ImportSkillPackage() string {
	zipPath, err := runtime.OpenFileDialog(s.app.ctx, runtime.OpenDialogOptions{
		Title: "选择技能包（ZIP）",
		Filters: []runtime.FileFilter{
			{DisplayName: "ZIP 压缩包", Pattern: "*.zip"},
		},
	})
	if err != nil || zipPath == "" {
		return "未选择文件"
	}

	// 读取 zip 文件
	reader, err := zip.OpenReader(zipPath)
	if err != nil {
		return "打开 ZIP 文件失败: " + err.Error()
	}
	defer reader.Close()

	// 验证包含 SKILL.md，并确定技能目录名
	var skillDirName string
	hasSkillMd := false
	for _, f := range reader.File {
		// 防止 zip slip 路径穿越
		if strings.Contains(f.Name, "..") {
			return "压缩包包含非法路径: " + f.Name
		}
		base := filepath.Base(f.Name)
		if base == "SKILL.md" && !f.FileInfo().IsDir() {
			hasSkillMd = true
			// 如果 SKILL.md 在子目录中，用该子目录名作为技能名
			dir := filepath.Dir(f.Name)
			if dir == "." || dir == "" {
				// SKILL.md 在根目录，用 zip 文件名作为技能名
				skillDirName = strings.TrimSuffix(filepath.Base(zipPath), ".zip")
			} else {
				// 取第一级目录名
				skillDirName = strings.SplitN(filepath.ToSlash(dir), "/", 2)[0]
			}
			break
		}
	}
	if !hasSkillMd {
		return "压缩包中未找到 SKILL.md 文件，不是有效的技能包"
	}

	// 清理技能目录名（去除非法字符）
	skillDirName = sanitizeSkillDirName(skillDirName)
	if skillDirName == "" {
		skillDirName = "imported-skill"
	}

	targetDir := filepath.Join(skillsDir(), skillDirName)

	// 如果目录已存在，先删除（覆盖导入）
	if _, err := os.Stat(targetDir); err == nil {
		os.RemoveAll(targetDir)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "创建技能目录失败: " + err.Error()
	}

	// 解压所有文件
	const maxFileSize = 10 * 1024 * 1024 // 单文件 10MB 上限
	var totalSize int64
	const maxTotalSize = 100 * 1024 * 1024 // 总计 100MB 上限
	for _, f := range reader.File {
		// zip 顶层目录名与技能目录名一致时剥离前缀，避免嵌套结构包解压后双层嵌套
		name := filepath.ToSlash(f.Name)
		prefix := skillDirName + "/"
		if strings.HasPrefix(name, prefix) {
			name = strings.TrimPrefix(name, prefix)
		}
		if name == "" {
			continue
		}

		if f.FileInfo().IsDir() {
			fullPath := filepath.Join(targetDir, name)
			os.MkdirAll(fullPath, 0o755)
			continue
		}

		// 限制文件大小
		if f.UncompressedSize64 > maxFileSize {
			os.RemoveAll(targetDir)
			return "文件过大（超过10MB）: " + f.Name
		}
		totalSize += int64(f.UncompressedSize64)
		if totalSize > maxTotalSize {
			os.RemoveAll(targetDir)
			return "压缩包总大小超过 100MB 限制"
		}

		rc, err := f.Open()
		if err != nil {
			os.RemoveAll(targetDir)
			return "解压失败: " + err.Error()
		}

		fullPath := filepath.Join(targetDir, name)
		// 确保父目录存在
		os.MkdirAll(filepath.Dir(fullPath), 0o755)

		outFile, err := os.Create(fullPath)
		if err != nil {
			rc.Close()
			os.RemoveAll(targetDir)
			return "创建文件失败: " + err.Error()
		}

		_, err = io.Copy(outFile, rc)
		rc.Close()
		outFile.Close()
		if err != nil {
			os.RemoveAll(targetDir)
			return "写入文件失败: " + err.Error()
		}
	}

	logger.SugaredLogger.Infof("技能包导入成功: %s -> %s", skillDirName, targetDir)
	return "技能 '" + skillDirName + "' 导入成功"
}

// ListFilesystemSkills
//
//	@Description: 列出本地 skills 目录下的所有文件系统技能
//	@receiver a
//	@return []FilesystemSkillInfo
func (s *AgentService) ListFilesystemSkills() []FilesystemSkillInfo {
	dir := skillsDir()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return []FilesystemSkillInfo{}
	}

	var result []FilesystemSkillInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		// 优先读取启用态的 SKILL.md；不存在时读取停用态的 SKILL.md.disabled。
		// 停用的技能仍返回（带 disabled 标志）供技能管理页面展示与重新启用，
		// 前端 Agent 聊天侧（斜杠技能菜单）需按 disabled 过滤。
		var data []byte
		disabled := false
		enabledPath := filepath.Join(dir, entry.Name(), skillMdFileName)
		if _, statErr := os.Stat(enabledPath); statErr == nil {
			data, _ = os.ReadFile(enabledPath)
		} else {
			disabledPath := filepath.Join(dir, entry.Name(), skillMdDisabledName)
			if _, statErr := os.Stat(disabledPath); statErr == nil {
				data, _ = os.ReadFile(disabledPath)
				disabled = true
			} else {
				continue
			}
		}
		if len(data) == 0 {
			continue
		}
		info := parseSkillFrontmatter(string(data))
		info.DirName = entry.Name()
		info.Disabled = disabled
		result = append(result, info)
	}
	return result
}

// DeleteFilesystemSkill
//
//	@Description: 删除本地 skills 目录下的指定技能
//	@receiver a
//	@param dirName 技能目录名
//	@return string
func (s *AgentService) DeleteFilesystemSkill(dirName string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	target := filepath.Join(skillsDir(), dirName)
	if _, err := os.Stat(target); err != nil {
		return "技能目录不存在: " + dirName
	}
	if err := os.RemoveAll(target); err != nil {
		return "删除失败: " + err.Error()
	}
	return "技能 '" + dirName + "' 已删除"
}

// DisableFilesystemSkill
//
//	@Description: 停用文件系统技能（将 SKILL.md 重命名为 SKILL.md.disabled）。
//	停用后技能不再出现在 Agent 可用技能列表（DeepAgents 自动路由、/ 斜杠显式选择均不可见），
//	下次对话即实时生效（Agent 每次对话重建，技能列表每次重新扫描）。
//	@receiver a
//	@param dirName 技能目录名
//	@return string
func (s *AgentService) DisableFilesystemSkill(dirName string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	enabledPath := filepath.Join(skillsDir(), dirName, skillMdFileName)
	if _, err := os.Stat(enabledPath); err != nil {
		return "技能不存在或已处于停用状态: " + dirName
	}
	disabledPath := filepath.Join(skillsDir(), dirName, skillMdDisabledName)
	if _, err := os.Stat(disabledPath); err == nil {
		return "技能已处于停用状态: " + dirName
	}
	if err := os.Rename(enabledPath, disabledPath); err != nil {
		return "停用失败: " + err.Error()
	}
	logger.SugaredLogger.Infof("技能已停用: %s", dirName)
	return "技能 '" + dirName + "' 已停用"
}

// EnableFilesystemSkill
//
//	@Description: 启用文件系统技能（将 SKILL.md.disabled 恢复为 SKILL.md），下次对话即生效。
//	@receiver a
//	@param dirName 技能目录名
//	@return string
func (s *AgentService) EnableFilesystemSkill(dirName string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	disabledPath := filepath.Join(skillsDir(), dirName, skillMdDisabledName)
	if _, err := os.Stat(disabledPath); err != nil {
		return "技能不存在或已处于启用状态: " + dirName
	}
	enabledPath := filepath.Join(skillsDir(), dirName, skillMdFileName)
	if _, err := os.Stat(enabledPath); err == nil {
		return "技能已处于启用状态: " + dirName
	}
	if err := os.Rename(disabledPath, enabledPath); err != nil {
		return "启用失败: " + err.Error()
	}
	logger.SugaredLogger.Infof("技能已启用: %s", dirName)
	return "技能 '" + dirName + "' 已启用"
}

// UpdateFilesystemSkillDescription
//
//	@Description: 单独修改技能描述（仅改写 SKILL.md frontmatter 的 description 字段，
//	其余 frontmatter 字段与正文逐字节保持不变）。停用技能直接改写其 SKILL.md.disabled。
//	描述是 Agent 自动路由技能的核心依据，修改后下次对话即生效。
//	@receiver a
//	@param dirName 技能目录名
//	@param description 新描述
//	@return string
func (s *AgentService) UpdateFilesystemSkillDescription(dirName, description string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	dir := skillsDir()
	filePath := filepath.Join(dir, dirName, skillMdFileName)
	if _, err := os.Stat(filePath); err != nil {
		filePath = filepath.Join(dir, dirName, skillMdDisabledName)
		if _, err := os.Stat(filePath); err != nil {
			return "技能不存在: " + dirName
		}
	}
	data, err := os.ReadFile(filePath)
	if err != nil {
		return "读取技能文件失败: " + err.Error()
	}
	updated, err := replaceFrontmatterDescription(string(data), description, dirName)
	if err != nil {
		return "修改失败: " + err.Error()
	}
	if err := os.WriteFile(filePath, []byte(updated), 0644); err != nil {
		return "写入技能文件失败: " + err.Error()
	}
	logger.SugaredLogger.Infof("技能描述已更新: %s", dirName)
	return "描述已更新"
}

// ListSkillFiles
//
//	@Description: 递归列出指定技能目录下的所有文件
//	@receiver a
//	@param dirName 技能目录名
//	@return []SkillFileInfo
func (s *AgentService) ListSkillFiles(dirName string) []SkillFileInfo {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return []SkillFileInfo{}
	}
	skillPath := filepath.Join(skillsDir(), dirName)
	if _, err := os.Stat(skillPath); err != nil {
		return []SkillFileInfo{}
	}

	var result []SkillFileInfo
	relBase := filepath.Join(skillsDir(), dirName)
	_ = filepath.Walk(skillPath, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		relPath, _ := filepath.Rel(relBase, path)
		relPath = filepath.ToSlash(relPath)
		if relPath == "." {
			return nil
		}
		result = append(result, SkillFileInfo{
			Name:    info.Name(),
			Path:    relPath,
			IsDir:   info.IsDir(),
			Size:    info.Size(),
			ModTime: info.ModTime().Format("2006-01-02 15:04:05"),
		})
		return nil
	})
	return result
}

// ReadSkillFile
//
//	@Description: 读取技能目录中指定文件的内容
//	@receiver a
//	@param dirName 技能目录名
//	@param filePath 文件相对路径
//	@return string 文件内容（读取失败返回空字符串）
func (s *AgentService) ReadSkillFile(dirName, filePath string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return ""
	}
	filePath = strings.ReplaceAll(filePath, "..", "")
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	fullPath := filepath.Join(skillsDir(), dirName, filePath)
	fullPath = filepath.Clean(fullPath)
	// 校验路径仍在技能目录内
	skillBase := filepath.Join(skillsDir(), dirName)
	if !strings.HasPrefix(fullPath, skillBase+string(filepath.Separator)) && fullPath != skillBase {
		return ""
	}
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return ""
	}
	return string(data)
}

// WriteSkillFile
//
//	@Description: 写入技能目录中指定文件的内容
//	@receiver a
//	@param dirName 技能目录名
//	@param filePath 文件相对路径
//	@param content 文件内容
//	@return string 操作结果
func (s *AgentService) WriteSkillFile(dirName, filePath, content string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	filePath = strings.ReplaceAll(filePath, "..", "")
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	fullPath := filepath.Join(skillsDir(), dirName, filePath)
	fullPath = filepath.Clean(fullPath)
	// 校验路径仍在技能目录内
	skillBase := filepath.Join(skillsDir(), dirName)
	if !strings.HasPrefix(fullPath, skillBase+string(filepath.Separator)) && fullPath != skillBase {
		return "非法文件路径"
	}
	// 确保父目录存在
	os.MkdirAll(filepath.Dir(fullPath), 0o755)
	if err := os.WriteFile(fullPath, []byte(content), 0o644); err != nil {
		return "写入失败: " + err.Error()
	}
	return "保存成功"
}

// DeleteSkillFile
//
//	@Description: 删除技能目录中指定文件
//	@receiver a
//	@param dirName 技能目录名
//	@param filePath 文件相对路径
//	@return string 操作结果
func (s *AgentService) DeleteSkillFile(dirName, filePath string) string {
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		return "无效的技能目录名"
	}
	filePath = strings.ReplaceAll(filePath, "..", "")
	filePath = strings.ReplaceAll(filePath, "\\", "/")
	fullPath := filepath.Join(skillsDir(), dirName, filePath)
	fullPath = filepath.Clean(fullPath)
	skillBase := filepath.Join(skillsDir(), dirName)
	if !strings.HasPrefix(fullPath, skillBase+string(filepath.Separator)) && fullPath != skillBase {
		return "非法文件路径"
	}
	if err := os.RemoveAll(fullPath); err != nil {
		return "删除失败: " + err.Error()
	}
	return "删除成功"
}

// PackSkillToBase64
//
//	@Description: 将本地 skills 目录下的指定技能打包为 zip 并 base64 编码，用于分享到技能广场。
//	@receiver a
//	@param dirName 技能目录名
//	@return map[string]any {code, msg, data:{dirName, name, description, content, fileCount, packageSize}}
func (s *AgentService) PackSkillToBase64(dirName string) map[string]any {
	result := map[string]any{"code": -1, "msg": "", "data": nil}
	dirName = sanitizeSkillDirName(dirName)
	if dirName == "" {
		result["msg"] = "无效的技能目录名"
		return result
	}
	skillPath := filepath.Join(skillsDir(), dirName)
	if _, err := os.Stat(skillPath); err != nil {
		result["msg"] = "技能目录不存在: " + dirName
		return result
	}
	skillMdPath := filepath.Join(skillPath, "SKILL.md")
	if _, err := os.Stat(skillMdPath); err != nil {
		result["msg"] = "技能目录中缺少 SKILL.md，不是有效的技能"
		return result
	}

	// 收集技能目录下所有文件（zip 内使用 / 分隔的相对路径，顶层为技能目录名，便于对方导入）
	type fileItem struct {
		relPath string
		absPath string
	}
	var files []fileItem
	var totalSize int64
	err := filepath.Walk(skillPath, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		totalSize += info.Size()
		rel, _ := filepath.Rel(skillPath, path)
		files = append(files, fileItem{relPath: filepath.ToSlash(rel), absPath: path})
		return nil
	})
	if err != nil {
		result["msg"] = "遍历技能目录失败: " + err.Error()
		return result
	}
	const maxShareTotal = 2 * 1024 * 1024 // 与服务端技能包 2MB 限制保持一致
	if totalSize > maxShareTotal {
		result["msg"] = fmt.Sprintf("技能总大小 %.1fMB 超过分享上限 2MB", float64(totalSize)/1024/1024)
		return result
	}

	// 内存打包 zip
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range files {
		header := &zip.FileHeader{Name: dirName + "/" + f.relPath, Method: zip.Deflate}
		w, err := zw.CreateHeader(header)
		if err != nil {
			result["msg"] = "打包失败: " + err.Error()
			return result
		}
		src, err := os.Open(f.absPath)
		if err != nil {
			result["msg"] = "读取文件失败: " + err.Error()
			return result
		}
		_, err = io.Copy(w, src)
		src.Close()
		if err != nil {
			result["msg"] = "写入压缩包失败: " + err.Error()
			return result
		}
	}
	if err := zw.Close(); err != nil {
		result["msg"] = "完成压缩包失败: " + err.Error()
		return result
	}

	// 解析 SKILL.md 元数据，供前端预填分享表单
	info := FilesystemSkillInfo{DirName: dirName}
	if data, err := os.ReadFile(skillMdPath); err == nil {
		info = parseSkillFrontmatter(string(data))
		info.DirName = dirName
	}

	result["code"] = 0
	result["msg"] = "打包成功"
	result["data"] = map[string]any{
		"dirName":     dirName,
		"name":        info.Name,
		"description": info.Description,
		"content":     base64.StdEncoding.EncodeToString(buf.Bytes()),
		"fileCount":   len(files),
		"packageSize": int64(buf.Len()),
	}
	return result
}

// ImportSkillFromBase64
//
//	@Description: 从技能广场下载的 base64 技能包导入本地 skills 目录（内存 zip 解压，校验规则与导入 zip 文件一致）。
//	@receiver a
//	@param contentBase64 技能包 zip 的 base64 内容
//	@return string 导入结果消息
func (s *AgentService) ImportSkillFromBase64(contentBase64 string) string {
	raw, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return "技能包解码失败: " + err.Error()
	}
	if len(raw) == 0 {
		return "技能包内容为空"
	}

	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "技能包不是有效的 ZIP 文件: " + err.Error()
	}

	// 验证包含 SKILL.md，并确定技能目录名（与 ImportSkillPackage 规则一致）
	var skillDirName string
	hasSkillMd := false
	for _, f := range reader.File {
		if strings.Contains(f.Name, "..") {
			return "压缩包包含非法路径: " + f.Name
		}
		base := filepath.Base(f.Name)
		if base == "SKILL.md" && !f.FileInfo().IsDir() {
			hasSkillMd = true
			dir := filepath.Dir(f.Name)
			if dir == "." || dir == "" {
				skillDirName = "imported-skill"
			} else {
				skillDirName = strings.SplitN(filepath.ToSlash(dir), "/", 2)[0]
			}
			break
		}
	}
	if !hasSkillMd {
		return "技能包中未找到 SKILL.md 文件，不是有效的技能包"
	}

	skillDirName = sanitizeSkillDirName(skillDirName)
	if skillDirName == "" {
		skillDirName = "imported-skill"
	}

	targetDir := filepath.Join(skillsDir(), skillDirName)
	if _, err := os.Stat(targetDir); err == nil {
		os.RemoveAll(targetDir)
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return "创建技能目录失败: " + err.Error()
	}

	const maxFileSize = 10 * 1024 * 1024
	var totalSize int64
	const maxTotalSize = 100 * 1024 * 1024
	for _, f := range reader.File {
		// zip 顶层目录名与技能目录名一致时剥离前缀，避免解压后双层嵌套
		name := filepath.ToSlash(f.Name)
		prefix := skillDirName + "/"
		if strings.HasPrefix(name, prefix) {
			name = strings.TrimPrefix(name, prefix)
		}
		if name == "" {
			continue
		}

		if f.FileInfo().IsDir() {
			fullPath := filepath.Join(targetDir, name)
			os.MkdirAll(fullPath, 0o755)
			continue
		}

		if f.UncompressedSize64 > maxFileSize {
			os.RemoveAll(targetDir)
			return "文件过大（超过10MB）: " + f.Name
		}
		totalSize += int64(f.UncompressedSize64)
		if totalSize > maxTotalSize {
			os.RemoveAll(targetDir)
			return "压缩包总大小超过 100MB 限制"
		}

		rc, err := f.Open()
		if err != nil {
			os.RemoveAll(targetDir)
			return "解压失败: " + err.Error()
		}

		fullPath := filepath.Join(targetDir, name)
		os.MkdirAll(filepath.Dir(fullPath), 0o755)

		outFile, err := os.Create(fullPath)
		if err != nil {
			rc.Close()
			os.RemoveAll(targetDir)
			return "创建文件失败: " + err.Error()
		}

		// 限制实际解压字节数（zip 头声明大小可被伪造，不能仅信任 UncompressedSize64）
		written, err := io.Copy(outFile, io.LimitReader(rc, maxFileSize+1))
		rc.Close()
		outFile.Close()
		if err != nil {
			os.RemoveAll(targetDir)
			return "写入文件失败: " + err.Error()
		}
		if written > maxFileSize {
			os.RemoveAll(targetDir)
			return "文件过大（超过10MB）: " + f.Name
		}
	}

	logger.SugaredLogger.Infof("技能广场技能导入成功: %s -> %s", skillDirName, targetDir)
	return "技能 '" + skillDirName + "' 导入成功"
}

func (s *AgentService) GetMCPToolsByServerID(serverID uint) []models.MCPServerTool {
	return llmapi.NewMCPServerApi().GetToolsByServerID(serverID)
}

func (s *AgentService) GetAllMCPTools() []models.MCPServerTool {
	return llmapi.NewMCPServerApi().GetAllTools()
}
