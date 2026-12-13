package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"
	llmapi "go-stock/backend/data/llm"
	toolkit "go-stock/backend/data/toolkit"
	toolsapi "go-stock/backend/data/tools"
	db "go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"strings"
	"sync"
)

// AI 对话流式调用与新闻 AI 解读（从 app_agent_service.go 拆分，同包同名方法，函数体逐字保留）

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
	newsAIStreamMu     sync.Mutex
	newsAIStreamCancel context.CancelFunc
	newsAIStreamSeq    int64 // 当前活跃流 ID，防止旧流结束时误清新流的取消句柄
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
