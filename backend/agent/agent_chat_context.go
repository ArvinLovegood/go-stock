package agent

import (
	"context"
	"fmt"
	"go-stock/backend/agent/tools"
	"go-stock/backend/data"
	"go-stock/backend/data/assistant"
	"go-stock/backend/logger"
	"runtime/debug"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/samber/lo"
)

func (receiver StockAiAgent) ChatWithContext(ctx context.Context, req ChatRequest) chan *schema.Message {
	ch := make(chan *schema.Message, 1024)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				// panic 值（如 "slice bounds out of range [:64] with capacity 60"）
				// 不含出错位置，必须连同完整调用栈一起落日志才能定位具体切片点。
				logger.SugaredLogger.Errorf("panic in ChatWithContext: %v\n%s", r, debug.Stack())
				ch <- &schema.Message{
					Role:    schema.Assistant,
					Content: fmt.Sprintf("❌ 内部错误: %v", r),
				}
				close(ch)
			}
		}()

		question := req.Question
		aiConfigId := req.AIConfigID
		sysPromptId := req.SysPromptID
		memoryMode := req.MemoryMode
		memoryCount := req.MemoryCount
		thinkingMode := req.ThinkingMode
		agentMode := req.AgentMode
		sysPromptOverride := req.SysPromptOverride
		sessionIDOverride := req.SessionIDOverride
		resumeContextOverride := req.ResumeContextOverride
		skillQuestionBlock := req.SkillQuestionBlock
		imagesJSON := req.ImagesJSON
		skillDirName := strings.TrimSpace(req.SkillDirName)

		// 提示词线索必须在 Agent 构建前算好（工具清单在此定档），且只取配置侧文本：
		// 完整 sysPrompt 的组装在后面，含依赖 instance.Mode 的运行时片段，无法整体提前。
		sysPromptHint := mcpPromptHint(sysPromptOverride, sysPromptId)
		stockAiAgent, agentErr := receiver.newStockAiAgent(&ctx, aiConfigId, thinkingMode, question, agentMode, sysPromptHint)
		if agentErr != nil || stockAiAgent == nil {
			// 直接透传错误原因，避免固定文案掩盖真实问题（如正则 panic、配置缺失、模型创建失败等）。
			// newStockAiAgent 已通过 defer recover 把 panic 转为 error，此处不会再次 panic。
			reason := "未知原因"
			if agentErr != nil {
				reason = agentErr.Error()
			}
			logger.SugaredLogger.Errorf("newStockAiAgent failed: %v", agentErr)
			ch <- &schema.Message{
				Role:    schema.Assistant,
				Content: fmt.Sprintf("❌ Agent 初始化失败：%s", reason),
			}
			close(ch)
			return
		}

		if sessionIDOverride != "" {
			stockAiAgent.sessionID = sessionIDOverride
		}

		var memoryService *ChatMemoryService
		var historyMessages []*schema.Message
		if memoryMode && stockAiAgent.sessionID != "" {
			memoryService = NewChatMemoryService(stockAiAgent.sessionID, memoryCount)
			var err error
			historyMessages, err = memoryService.GetHistoryMessages()
			if err != nil {
				logger.SugaredLogger.Errorf("failed to get history messages: %v", err)
				historyMessages = nil
			}
		}

		// ============================================================
		// sysPrompt 组装：静态前缀 + 运行时后缀 两段式（provider 前缀缓存友好）。
		// 静态前缀（byte 级稳定）：persona/模板 + 全部静态规则段 + 模式段。
		// 运行时后缀：项目指令 / 用户偏好 / 自我进化文件层在前，时间、大盘、本轮召回、会话标的在后。
		// 易变内容必须统一放末尾，否则 DeepSeek/Claude/硅基流动等 provider 的
		// 前缀缓存（命中价约为全价的 1/10）每轮全量失效。
		// ============================================================
		sysPrompt := ""
		metaSysPromptVersion := 0
		if sysPromptOverride != "" {
			sysPrompt = sysPromptOverride
		} else if sysPromptId == nil || *sysPromptId == 0 {
			sysPrompt = defaultStockPersonaPrompt
		} else {
			// 走 5 分钟 TTL 缓存，同时取回模板版本号用于推荐/回测归因，详见 sysprompt_cache.go
			sysPrompt, metaSysPromptVersion = getCachedPromptTemplateWithVersion(*sysPromptId)
		}
		// strategyPrompt 仅取"策略提示词"部分（模板内容/override/默认人格），用于计算 PromptHash 归因；
		// 不含随后拼接的静态规则与时间上下文，避免哈希随日期/时间漂移。
		strategyPrompt := sysPrompt

		// ---- 运行时后缀：稳定段在前，易变段在后，保证前缀缓存能盖住文件层 ----
		// 稳定：项目指令、用户偏好、SOUL/MEMORY/LEARNINGS（与问题、时钟无关）。
		// 易变：当前时间与大盘、按问题召回。会话标的在后面单独追加。
		evolution, recall := buildSelfEvolutionParts(deepAgentRootDir(), question)
		runtimeSections := assembleRuntimeSuffix(
			loadProjectInstructions(""),
			loadUserProfile(),
			evolution,
			buildAgentTimeContext(),
			recall,
		)

		// 推荐记录保存规则（默认开启）：提示词回测调用跳过。
		// 优先取显式标记 req.IsPromptBacktest（不可伪造）；字符串启发式匹配仅作
		// 兼容旧调用方的兜底，见 isPromptBacktestCall 注释。
		// 匹配内容为静态规则段 + 运行时段（不含 RecommendSave 自身），与重组前语义等价
		//（Contains 判定与段落顺序无关）。
		staticRulesOnly := strategyPrompt + staticRulesHead + staticRulesCompliance +
			staticRulesTail + staticRulesParallel + staticRulesRetrieval + staticRulesOutput
		isBacktest := req.IsPromptBacktest || isPromptBacktestCall(question, staticRulesOnly+runtimeSections)
		planExecuteMode := stockAiAgent.instance != nil && stockAiAgent.instance.Mode == PlanExecute

		// ---- 静态前缀：全部静态规则段 + 模式段（进程级常量，byte 级稳定）----
		sysPrompt = assembleStaticSysPromptPrefix(strategyPrompt, isBacktest, planExecuteMode, thinkingMode)
		// ---- 运行时后缀统一追加到末尾 ----
		sysPrompt += runtimeSections

		// 会话状态跟踪：从用户问题中提取股票代码，注入当前分析标的
		sysPrompt += buildSessionContext(question)
		if resumeContextOverride != "" {
			sysPrompt += resumeContextOverride
		}

		settingConfig := data.GetSettingConfig()
		aiConfig, _ := lo.Find(settingConfig.AiConfigs, func(item *data.AIConfig) bool {
			return uint(aiConfigId) == item.ID
		})
		maxInputTokens := 0
		if aiConfig != nil {
			cw := resolveContextWindow(*aiConfig)
			out := resolveOutputMaxTokens(*aiConfig, cw)
			maxInputTokens = getMaxInputTokens(cw, out)
		}

		sysPromptTokens := estimateTokens(sysPrompt)
		questionTokens := estimateTokens(question)
		// 工具 schema 由 eino 注入到每次模型请求，需从历史预算中扣除，
		// 否则 DeepAgents/React 大量工具时会把历史塞满导致上下文超限。
		toolTokens := 0
		if stockAiAgent.instance != nil {
			toolTokens = estimateToolsTokens(stockAiAgent.instance.Tools)
		}
		historyBudget := getChatHistoryBudget(maxInputTokens, sysPromptTokens, questionTokens, toolTokens)
		if historyBudget < 0 {
			historyBudget = 0
		}
		historyRawTokens := estimateMessagesTokens(historyMessages)
		if len(historyMessages) > 0 && historyBudget > 0 {
			historyMessages = trimHistoryMessages(historyMessages, historyBudget)
		}
		// 拆分静态前缀与运行时后缀 token，用于验证前缀缓存命中率（P0-2 前缀稳定化）。
		logger.SugaredLogger.Infof("token 预算: maxInput=%d sysPrompt=%d(sysPrefixStatic=%d runtimeSuffix=%d) question=%d tools=%d historyRaw=%d historyTrimmed=%d historyBudget=%d",
			maxInputTokens, sysPromptTokens, sysPromptTokens-estimateTokens(runtimeSections), estimateTokens(runtimeSections), questionTokens, toolTokens, historyRawTokens, estimateMessagesTokens(historyMessages), historyBudget)

		var messages []*schema.Message
		messages = append(messages, &schema.Message{
			Role:    schema.System,
			Content: sysPrompt,
		})
		messages = append(messages, historyMessages...)
		// 技能激活块仅注入用户消息内容：上游的模式分类、工具选择、会话上下文、记忆与归档
		// 均使用原始 question，不受激活块文本干扰（避免字数/关键词误触发模式与工具变更）。
		// 用户消息是唯一能经 DeepAgents task 委派描述传播到子 Agent 的通道，激活块必须随消息下发。
		userContent := question
		if skillQuestionBlock != "" {
			userContent = skillQuestionBlock + question
		}
		// 视觉理解：解析当前提问携带的图片（http(s) 外链或 base64 data URL）。
		// 仅视觉模型（AI 配置开启 SupportVision）生效，图片以 OpenAI 兼容 image_url 内容块
		// 随用户消息下发（含 DeepSeek-Vision / GLM-4V / Qwen-VL 等，参考
		// https://api-docs.deepseek.com/zh-cn/guides/vision/）；历史消息中的图片不重发。
		images := parseImagesJSON(imagesJSON)
		if len(images) > 0 {
			if aiConfig == nil || !aiConfig.SupportVision {
				logger.SugaredLogger.Warnf("model does not support vision, dropping %d image(s)", len(images))
				safeSend(ch, &schema.Message{
					Role:    schema.Assistant,
					Content: "❗当前模型未开启视觉理解，图片已被忽略。请在「AI模型服务配置」中为支持视觉的模型开启该选项。",
				})
				images = nil
			}
		}
		userMsg := &schema.Message{
			Role:    schema.User,
			Content: userContent,
		}
		if len(images) > 0 {
			if userContent == "" {
				userContent = "请分析这些图片"
				userMsg.Content = userContent
			}
			// eino OpenAI 兼容实现：UserInputMultiContent 转为 content 内容块数组
			// （text + image_url）。按模型提供商适配图片字段：
			//   - OpenAI 系（含 DeepSeek/Qwen/Ark/OpenRouter/硅基流动等）：URL 字段直传
			//     http(s) 外链或 data URL（OpenAI 兼容 image_url 原生支持两者）；
			//   - Claude（Anthropic）：http URL 直传，data URL 需拆解为 raw base64 + MIMEType；
			//   - Gemini / Ollama：不支持 http URL（Gemini 视作 File URI、Ollama 直接报错），
			//     http 外链需后端下载转 base64，data URL 拆解后填 Base64Data。
			imageParts, imgErr := buildVisionImageParts(images, aiConfig)
			if imgErr != nil {
				logger.SugaredLogger.Errorf("build vision image parts failed: %v", imgErr)
				safeSend(ch, &schema.Message{
					Role:    schema.Assistant,
					Content: "❗图片处理失败：" + imgErr.Error(),
				})
				images = nil
			} else {
				parts := make([]schema.MessageInputPart, 0, len(imageParts)+1)
				parts = append(parts, schema.MessageInputPart{
					Type: schema.ChatMessagePartTypeText,
					Text: userContent,
				})
				parts = append(parts, imageParts...)
				// 关键：Content 与 UserInputMultiContent 必须互斥。openai SDK 的
				// ChatCompletionMessage 序列化在 Content 与 MultiContent 同时非空时直接报错
				// （"can't use both Content and MultiContent properties simultaneously"），
				// 文本已作为第一个 text 块存在于 parts 中，此处必须清空 Content。
				userMsg.Content = ""
				userMsg.UserInputMultiContent = parts
				logger.SugaredLogger.Infof("vision: 下发 %d 张图片（config=%s, model=%s）",
					len(imageParts), aiConfig.Name, aiConfig.ModelName)
			}
		}
		messages = append(messages, userMsg)

		if memoryService != nil {
			// 注意：用户消息不再在此处提前保存，改为在各 Agent 执行成功后与助手消息一起保存，
			// 避免 Agent 失败时产生孤立的 user 消息（无对应 assistant 回复）。
		}

		messages = validateAndFixMessages(messages)

		// 注意：以下三段 ctx 注入必须在 NewAgentRunner 之前完成。AgentRunner 在创建时
		// 捕获当前 ctx（r.ctx），Executor 与工具中间件均使用该 ctx；若在 NewAgentRunner
		// 之后注入，WithValue 生成的新链只存在于局部变量，实际执行链中取不到这些值。
		// 注入实际模型名与系统/用户提示词，供推荐工具（CreateAiRecommendStocks 等）在
		// InvokableRun 中提取，确保保存的推荐记录关联真实的模型与提示词，而非 AI 自填值。
		actualModelName := ""
		actualConfigName := ""
		if aiConfig != nil {
			actualModelName = aiConfig.ModelName
			actualConfigName = aiConfig.Name
		}
		// 快照提示词模板 ID：直接取 sysPromptId 参数（复盘/盘前策略等 override 场景下
		// 调用方同样把模板 ID 作为 sysPromptId 传入）；内置默认提示词为 0。
		metaSysPromptId := 0
		if sysPromptId != nil {
			metaSysPromptId = *sysPromptId
		}
		// 用户提示词模板 ID：前端把选中模板内容原样作为 question 下发，此处按内容
		// 前缀反查并快照，供「提示词模板 → 回测」统计归因使用（含定时任务等无前端参数的路径）。
		metaUserPromptId := matchUserPromptTemplateID(question)
		ctx = tools.WithAgentMeta(ctx, tools.AgentMeta{
			ModelName:        actualModelName,
			ConfigName:       actualConfigName,
			SystemPrompt:     sysPrompt,
			UserPrompt:       question,
			SysPromptId:      metaSysPromptId,
			UserPromptId:     metaUserPromptId,
			SysPromptVersion: metaSysPromptVersion,
			SysPromptHash:    assistant.ShortPromptHash(strategyPrompt),
			SkillId:          skillDirName,
			IsPromptBacktest: isBacktest,
		})
		// 注入前端进度反馈 channel：工具调用前后通过 ReasoningContent 发送预告与结果摘要
		ctx = WithProgressChannel(ctx, ch)
		// 注入摘要模型：trimToolResult 对超长工具结果调用 LLM 生成摘要
		if stockAiAgent.instance != nil && stockAiAgent.instance.ChatModel != nil {
			ctx = WithSummaryModel(ctx, stockAiAgent.instance.ChatModel)
		}
		// 注入本轮推荐保存跟踪器：推荐工具调用后置位，收尾自动保存据此去重（见 auto_recommend_saver.go）
		ctx = tools.WithRecommendSavedTracker(ctx)

		ctx, turnTrace := NewAgentTurnTrace(ctx, question)
		mode := React
		if stockAiAgent.instance != nil {
			mode = stockAiAgent.instance.Mode
		}
		budget := estimateAgentRunBudget(question, mode)
		durationLabel := "不限时"
		if budget.MaxDuration > 0 {
			durationLabel = budget.MaxDuration.String()
		}
		logger.SugaredLogger.Infof("运行预算: mode=%s duration=%s maxToolCalls=%d", mode, durationLabel, budget.MaxToolCalls)
		ctx, runner := NewAgentRunner(ctx, question, stockAiAgent.sessionID, budget, deepAgentRootDir())
		runner.Start(mode)
		run := runner.Run()
		run.SetAIConfigID(aiConfigId)
		defer func() {
			runner.Finish()
			turnTrace.LogSummary(string(mode))
			logger.SugaredLogger.Infof("agent run completed: run_id=%s mode=%s state=%s tools=%d elapsed=%s",
				run.ID, mode, run.State(), run.ToolCalls(), run.Elapsed().Round(time.Millisecond))
		}()

		runner.Execute(AgentExecutionInput{
			StockAgent:      stockAiAgent,
			Messages:        messages,
			Channel:         ch,
			MemoryService:   memoryService,
			HistoryMessages: historyMessages,
			SystemPrompt:    sysPrompt,
			Question:        question,
			AIConfigID:      aiConfigId,
			ThinkingMode:    thinkingMode,
		})
	}()

	return ch
}

// optimisticFlushThreshold 乐观直通阈值（runes）：当前轮缓冲超过该长度且尚未见到
