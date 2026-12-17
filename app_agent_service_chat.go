package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/cloudwego/eino/schema"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"go-stock/backend/agent"
	"go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"
	llmapi "go-stock/backend/data/llm"
	toolkit "go-stock/backend/data/toolkit"
	toolsapi "go-stock/backend/data/tools"
	db "go-stock/backend/db"
	"go-stock/backend/logger"
	"go-stock/backend/models"
	"os"
	"path/filepath"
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

// NewChatStream 启动传统股票分析流。
// 根据 enableTools 控制是否向模型暴露桌面端工具集，并通过 Wails "newChatStream" 事件输出增量内容。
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

// ==================== K线AI分析流（专用事件 klineAIStream，与资讯解读/通用对话互不干扰） ====================

var (
	klineAIStreamMu      sync.Mutex
	klineAIStreamCancels = map[int64]context.CancelFunc{} // 多任务并行：taskId → 取消句柄
	klineAIStreamSeq     int64
)

// AbortKlineAI 手动中止指定 K线AI分析任务（取消底层 HTTP 请求与工具调用）；taskId<=0 时中止全部。
func (s *AgentService) AbortKlineAI(taskId int64) {
	klineAIStreamMu.Lock()
	if taskId <= 0 {
		for id, cancel := range klineAIStreamCancels {
			logger.SugaredLogger.Infof("AbortKlineAI: cancel kline AI stream task %d by user", id)
			cancel()
		}
		klineAIStreamCancels = map[int64]context.CancelFunc{}
		klineAIStreamMu.Unlock()
		return
	}
	cancel, ok := klineAIStreamCancels[taskId]
	if ok {
		delete(klineAIStreamCancels, taskId)
	}
	klineAIStreamMu.Unlock()
	if ok {
		logger.SugaredLogger.Infof("AbortKlineAI: cancel kline AI stream task %d by user", taskId)
		cancel()
	}
}

// runKlineAIStream K线AI分析流执行器：启动一条新的分析流并返回任务 ID。
// 多任务并行：新任务不取消旧任务；事件增量携带 taskId 供前端路由，任务结束发送 {taskId, done:true}。
func (s *AgentService) runKlineAIStream(messages []map[string]interface{}, aiConfigId int, enableTools bool, think bool) int64 {
	klineAIStreamMu.Lock()
	klineAIStreamSeq++
	taskId := klineAIStreamSeq
	streamCtx, cancel := context.WithCancel(s.app.ctx)
	klineAIStreamCancels[taskId] = cancel
	klineAIStreamMu.Unlock()

	ch := make(chan map[string]any, 512)
	o := llmapi.NewDeepSeekOpenAi(streamCtx, aiConfigId)
	go func() {
		defer func() {
			if err := recover(); err != nil {
				logger.SugaredLogger.Errorf("runKlineAIStream goroutine panic: %v", err)
			}
		}()
		tools := []toolkit.Tool{}
		if enableTools {
			// 挂载全局 AI 工具（行情/板块/资金流等），模型可调用工具核实实时数据再下结论
			tools = s.app.getAiTools()
		}
		llmapi.AskAiWithTools(o, nil, messages, ch, "", tools, think)
		close(ch)
	}()
	go func() {
		defer func() {
			// 流结束后移除本任务的取消句柄
			klineAIStreamMu.Lock()
			delete(klineAIStreamCancels, taskId)
			klineAIStreamMu.Unlock()
		}()
		for msg := range ch {
			// 用户手动中止后停止转发剩余增量
			if streamCtx.Err() != nil {
				break
			}
			out := make(map[string]any, len(msg)+1)
			for k, v := range msg {
				out[k] = v
			}
			out["taskId"] = taskId
			runtime.EventsEmit(s.app.ctx, "klineAIStream", out)
		}
		runtime.EventsEmit(s.app.ctx, "klineAIStream", map[string]any{"taskId": taskId, "done": true})
	}()
	return taskId
}

// AskAIAnalysisStream K线AI分析流式输出（K线弹窗专用，事件名 klineAIStream，多任务并行）。
// mode 决定执行引擎：
//   - summary:   直调 LLM（不带工具）
//   - tools:     直调 LLM + 全局行情工具
//   - deep:      直调 LLM + 工具 + 深度思考
//   - deepagent: Agent 引擎 DeepAgents 深度智能体模式（规划+委派+反思，深度思考）
//
// historyJson 为空：首轮分析，messages 仅含 question（数据快照提示词）。
// historyJson 非空：多轮追问，按此前对话轮次续聊，question 为本轮追问。
// historyJson 为 JSON 数组（仅含 role=user/assistant 的 content 文本，不含 system）。
func (s *AgentService) AskAIAnalysisStream(stock, stockCode, question, historyJson string, aiConfigId int, mode string) int64 {
	defer func() {
		if err := recover(); err != nil {
			logger.SugaredLogger.Errorf("AskAIAnalysisStream panic: %v", err)
			runtime.EventsEmit(s.app.ctx, "klineAIStream", map[string]any{
				"code":    0,
				"content": fmt.Sprintf("AI分析异常: %v", err),
				"done":    true,
			})
		}
	}()
	var history []map[string]interface{}
	if strings.TrimSpace(historyJson) != "" {
		var parsed []map[string]interface{}
		if err := json.Unmarshal([]byte(historyJson), &parsed); err != nil {
			logger.SugaredLogger.Warnf("AskAIAnalysisStream invalid history json: %v", err)
		}
		for _, item := range parsed {
			role, _ := item["role"].(string)
			content, _ := item["content"].(string)
			if content == "" || (role != "user" && role != "assistant") {
				continue
			}
			history = append(history, map[string]interface{}{"role": role, "content": content})
		}
	}
	// Agent 引擎模式：DeepAgents 深度智能体，复用悬浮助手全链路（规划、委派、工具、进度注入）
	if mode == "deepagent" {
		return s.runKlineAIAgentStream(question, history, aiConfigId, "deepagents", true)
	}
	// LLM 直调模式（summary/tools/deep）
	messages := make([]map[string]interface{}, 0, len(history)+1)
	messages = append(messages, history...)
	if len(messages) == 0 {
		messages = []map[string]interface{}{{"role": "user", "content": question}}
	} else {
		messages = append(messages, map[string]interface{}{"role": "user", "content": question})
	}
	return s.runKlineAIStream(messages, aiConfigId, mode != "summary", mode == "deep")
}

// runKlineAIAgentStream K线AI分析 Agent 引擎执行器（plan=plan_execute / deepagent=deepagents）。
// 复用悬浮助手的 ChatWithContext 全链路（任务规划、子 Agent 委派、工具调用、进度注入），
// 仅 assistant 增量转发到 klineAIStream 事件并携带 taskId；取消复用 AbortKlineAI。
// Agent 引擎不做外部多轮记忆，追问历史以内联对话文本拼进本轮提问。
func (s *AgentService) runKlineAIAgentStream(question string, history []map[string]interface{}, aiConfigId int, agentMode string, think bool) int64 {
	klineAIStreamMu.Lock()
	klineAIStreamSeq++
	taskId := klineAIStreamSeq
	streamCtx, cancel := context.WithCancel(s.app.ctx)
	klineAIStreamCancels[taskId] = cancel
	klineAIStreamMu.Unlock()

	prompt := question
	if len(history) > 0 {
		var sb strings.Builder
		sb.WriteString("此前对话轮次：\n")
		for _, item := range history {
			role, _ := item["role"].(string)
			content, _ := item["content"].(string)
			if content == "" || (role != "user" && role != "assistant") {
				continue
			}
			if role == "user" {
				sb.WriteString("【用户】")
			} else {
				sb.WriteString("【助手】")
			}
			sb.WriteString(content)
			sb.WriteString("\n")
		}
		sb.WriteString("\n请基于以上对话与可用工具，回答本轮追问：")
		sb.WriteString(question)
		prompt = sb.String()
	}

	ch := agent.NewStockAiAgentApi().ChatWithContext(streamCtx, agent.ChatRequest{
		Question:    prompt,
		AIConfigID:  aiConfigId,
		MemoryMode:  false,
		ThinkingMode: think,
		AgentMode:   agentMode,
	})
	go func() {
		defer func() {
			if err := recover(); err != nil {
				logger.SugaredLogger.Errorf("runKlineAIAgentStream goroutine panic: %v", err)
			}
			klineAIStreamMu.Lock()
			delete(klineAIStreamCancels, taskId)
			klineAIStreamMu.Unlock()
		}()
		for msg := range ch {
			// 用户手动中止后停止转发剩余增量
			if streamCtx.Err() != nil {
				break
			}
			if msg == nil {
				continue
			}
			out := agentMessageToFrontendMap(msg)
			if role, _ := out["role"].(string); role != "" && role != "assistant" {
				continue
			}
			content, _ := out["content"].(string)
			if content == "agent-DONE" {
				break
			}
			reasoning, _ := out["reasoning_content"].(string)
			if content == "" && reasoning == "" {
				continue
			}
			out["taskId"] = taskId
			runtime.EventsEmit(s.app.ctx, "klineAIStream", out)
		}
		runtime.EventsEmit(s.app.ctx, "klineAIStream", map[string]any{"taskId": taskId, "done": true})
	}()
	return taskId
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

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) ExportSessionMarkdown(defaultName, content string) string {
	filePath, err := runtime.SaveFileDialog(s.app.ctx, runtime.SaveDialogOptions{
		Title:           "导出会话为 Markdown",
		DefaultFilename: defaultName + ".md",
		Filters: []runtime.FileFilter{
			{DisplayName: "Markdown 文档", Pattern: "*.md"},
		},
	})
	if err != nil {
		logger.SugaredLogger.Errorf("ExportSessionMarkdown SaveFileDialog error: %v", err)
		return "无法打开保存对话框：" + err.Error()
	}
	// 用户取消保存
	if filePath == "" {
		return "cancelled"
	}
	if err = os.WriteFile(filepath.Clean(filePath), []byte(content), os.ModePerm); err != nil {
		logger.SugaredLogger.Errorf("ExportSessionMarkdown WriteFile error: %v", err)
		return "保存失败：" + err.Error()
	}
	return ""
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) ChatWithAgent(question string, aiConfigId int, sysPromptId *int, memoryMode bool, memoryCount int, thinkingMode bool, agentMode string, sessionId string, skillDirName string, imagesJSON string) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("ChatWithAgent panic: %v", r)
		}
	}()

	// 会话级取消：以 sessionId 为 key 注册，仅取消同一会话的上一个 run；
	// 不同会话互不取消，从而支持多会话并行运行（悬浮助手可同时开多个会话）。
	ctx, cancel := context.WithCancel(context.Background())
	run := &agentRunSession{cancel: cancel}
	s.app.agentMu.Lock()
	if prev := s.app.agentSessions[sessionId]; prev != nil {
		prev.cancel()
	}
	s.app.agentSessions[sessionId] = run
	s.app.agentMu.Unlock()

	// 仅当自己仍是该 sessionId 的当前 run 时才清空，避免误清后来新起的 run
	defer func() {
		s.app.agentMu.Lock()
		if s.app.agentSessions[sessionId] == run {
			delete(s.app.agentSessions, sessionId)
		}
		s.app.agentMu.Unlock()
	}()

	// emit 在消息载荷上附加 sessionId，供前端按会话路由（多会话并行的关键）；
	// agent-DONE 哨兵同样带 sessionId，前端据此判定对应会话本轮结束。
	emit := func(msg *schema.Message) {
		m := agentMessageToFrontendMap(msg)
		m["sessionId"] = sessionId
		runtime.EventsEmit(s.app.ctx, "agent-message", m)
	}

	// 技能选择（支持逗号分隔多选）：用户选定技能后构建
	//   - SysPromptOverride：技能全文 + 激活纪律（强制主 Agent 应用方法论并在委派时传播）
	//   - SkillQuestionBlock：随用户消息提交的激活块，经 task 委派描述触达子 Agent
	//   - ImagesJSON：当前提问携带的图片列表 JSON（http(s) 外链或 base64 data URL），
	//     仅视觉模型生效，参考 https://api-docs.deepseek.com/zh-cn/guides/vision/
	// 并将 SysPromptID 置空以彻底忽略用户选择的系统提示词。
	// SessionIDOverride 使记忆按前端会话隔离：新对话生成新 sessionId，切换模型保持同一 sessionId。
	// 前端同时会把已选技能名以 @技能名 形式拼入提问文本一起提交。
	effectiveSysPromptId := sysPromptId
	skillPromptOverride := ""
	skillQuestionBlock := ""
	if strings.TrimSpace(skillDirName) != "" {
		skillPromptOverride, skillQuestionBlock = buildSkillContext(skillDirName)
		if skillPromptOverride == "" {
			logger.SugaredLogger.Warnf("ChatWithAgent: 技能 %q 全部加载失败，回退到默认系统提示词", skillDirName)
		} else {
			effectiveSysPromptId = nil
		}
	}
	ch := agent.NewStockAiAgentApi().ChatWithContext(ctx, agent.ChatRequest{
		Question:           question,
		AIConfigID:         aiConfigId,
		SysPromptID:        effectiveSysPromptId,
		MemoryMode:         memoryMode,
		MemoryCount:        memoryCount,
		ThinkingMode:       thinkingMode,
		AgentMode:          agentMode,
		SysPromptOverride:  skillPromptOverride,
		SessionIDOverride:  sessionId,
		SkillQuestionBlock: skillQuestionBlock,
		ImagesJSON:         strings.TrimSpace(imagesJSON),
		SkillDirName:       strings.TrimSpace(skillDirName),
	})
	for msg := range ch {
		emit(msg)
	}
	emit(&schema.Message{
		Role:    schema.Assistant,
		Content: "agent-DONE",
	})
}

// UpdateDailyOperationPlanAlert 快速切换操作计划的盘中预警开关
// ChatWithAgentKBQA 「知识库问答」专用 Agent 调用。
//
// 与 ChatWithAgent 的区别：
//   - 将前端已检索到的统一命中片段（hitsJSON）注入为系统提示词（sysPromptOverride），
//     引导 Agent 基于这些知识库内容综合回答，避免重复调用知识库检索工具
//   - 不带历史记忆（memoryMode=false），每次问答独立
//   - 流式输出在独立事件 "kb-qa-message" 上，避免与主聊天 "agent-message" 冲突
//   - 以保留 key（agentRunKeyKBQA）注册取消句柄，与悬浮助手各会话并行互不干扰
//
// 参数：
//   - question: 用户问题（原样作为 user message）
//   - aiConfigId: AI 服务 ID
//   - agentMode: Agent 模式（""=默认, react/plan_execute/deepagents）
//   - hitsJSON: 前端 SearchAllKnowledge 返回结果的 JSON 字符串（[]UnifiedKnowledgeHit）
//
// 前端可通过 AbortChatWithAgent（全停）或 AbortChatWithAgentBySession(agentRunKeyKBQA) 中止。
// agentMessageToFrontendMap 用标准 JSON 将 schema.Message 转为 map 再 EventsEmit，
// 保证与 json 标签一致（如 reasoning_content、extra），避免 Wails 直接传结构体时前端字段名不一致。
// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) ChatWithAgentKBQA(question string, aiConfigId int, agentMode, hitsJSON string) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("ChatWithAgentKBQA panic: %v", r)
			runtime.EventsEmit(s.app.ctx, "kb-qa-message", agentMessageToFrontendMap(&schema.Message{
				Role:    schema.Assistant,
				Content: fmt.Sprintf("❌ 知识库问答异常: %v", r),
			}))
			runtime.EventsEmit(s.app.ctx, "kb-qa-message", agentMessageToFrontendMap(&schema.Message{
				Role:    schema.Assistant,
				Content: "agent-DONE",
			}))
		}
	}()

	ctx, cancel := context.WithCancel(context.Background())
	run := &agentRunSession{cancel: cancel}
	s.app.agentMu.Lock()
	if prev := s.app.agentSessions[agentRunKeyKBQA]; prev != nil {
		prev.cancel()
	}
	s.app.agentSessions[agentRunKeyKBQA] = run
	s.app.agentMu.Unlock()

	defer func() {
		s.app.agentMu.Lock()
		if s.app.agentSessions[agentRunKeyKBQA] == run {
			delete(s.app.agentSessions, agentRunKeyKBQA)
		}
		s.app.agentMu.Unlock()
	}()

	// 解析前端传入的命中片段，构造知识库问答系统提示词
	var hits []agent.UnifiedKnowledgeHit
	if strings.TrimSpace(hitsJSON) != "" {
		if err := json.Unmarshal([]byte(hitsJSON), &hits); err != nil {
			logger.SugaredLogger.Warnf("ChatWithAgentKBQA: 解析 hitsJSON 失败，将以无上下文方式回答: %v", err)
			hits = nil
		}
	}
	sysPromptOverride := agent.BuildKBQASystemPrompt(hits)

	// SysPromptID=nil（使用 override）, MemoryMode=false, ThinkingMode=false, 无会话覆盖
	ch := agent.NewStockAiAgentApi().ChatWithContext(ctx, agent.ChatRequest{
		Question:          question,
		AIConfigID:        aiConfigId,
		AgentMode:         agentMode,
		SysPromptOverride: sysPromptOverride,
	})
	for msg := range ch {
		runtime.EventsEmit(s.app.ctx, "kb-qa-message", agentMessageToFrontendMap(msg))
	}
	runtime.EventsEmit(s.app.ctx, "kb-qa-message", agentMessageToFrontendMap(&schema.Message{
		Role:    schema.Assistant,
		Content: "agent-DONE",
	}))
}

// AbortChatWithAgentBySession 仅取消指定会话正在进行的 Agent 运行（多会话并行下的会话级中断）。
// AbortChatWithAgent 取消全部正在进行的 Agent 运行（含知识库问答），保持“全停”语义。
// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) AbortChatWithAgentBySession(sessionId string) {
	s.app.agentMu.Lock()
	defer s.app.agentMu.Unlock()
	if run := s.app.agentSessions[sessionId]; run != nil {
		run.cancel()
		delete(s.app.agentSessions, sessionId)
	}
}

// 拆分自 app_common.go（方法体逐字保留，接收者 a 换成 s）
func (s *AgentService) AbortChatWithAgent() {
	s.app.agentMu.Lock()
	defer s.app.agentMu.Unlock()
	for key, run := range s.app.agentSessions {
		run.cancel()
		delete(s.app.agentSessions, key)
	}
}
