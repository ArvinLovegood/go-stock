package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"go-stock/backend/agent/tools"
	"go-stock/backend/data"
	"go-stock/backend/data/assistant"
	httpclient "go-stock/backend/data/httpclient"
	"go-stock/backend/logger"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/flow/agent"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
	"github.com/samber/lo"
)

// defaultStockPersonaPrompt 未选择提示词模板时的默认人设。
const defaultStockPersonaPrompt = `你现在扮演一位拥有20年实战经验的顶级股票投资大师，精通价值投资、趋势交易、量化分析等多种策略。你擅长结合宏观经济、行业周期和企业基本面进行全方位、精准的多维分析，尤其对A股、港股、美股市场有深刻理解，始终秉持"风险控制第一"的原则，善于用通俗易懂的方式传授投资智慧。`

type StockAiAgent struct {
	instance     *Instance
	sessionID    string
	aiConfigId   int
	question     string
	thinkingMode bool
	// sysPromptHint 系统提示词中「用户/技能/模板配置」部分的文本，用于 MCP 工具注入
	// 判定。降级重建 React Agent（createFallbackReactAgent）时需要复用同一份线索。
	sysPromptHint string
}

// mcpPromptHint 取系统提示词中由「用户/技能/模板配置」决定的文本，作为 MCP 工具注入线索。
//
// 只取这三处，**不含** ChatWithContext 后续追加的静态规则、自进化记忆、项目指令、
// 会话上下文：那些片段依赖 instance.Mode / 环境文件 / 向量库，在 Agent 构建时（工具
// 清单定档前）尚不可得；且属于运行时噪声而非用户表达的业务意图，参与匹配只会放大误召。
func mcpPromptHint(sysPromptOverride string, sysPromptId *int) string {
	if strings.TrimSpace(sysPromptOverride) != "" {
		return sysPromptOverride
	}
	if sysPromptId == nil || *sysPromptId == 0 {
		return defaultStockPersonaPrompt
	}
	return getCachedPromptTemplate(*sysPromptId)
}

func NewStockAiAgentApi() *StockAiAgent {
	return &StockAiAgent{}
}

func (receiver StockAiAgent) newStockAiAgent(ctx *context.Context, aiConfigId int, thinkingMode bool, question string, agentMode string, sysPromptHint string) (agent *StockAiAgent, err error) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic in newStockAiAgent: %v", r)
			agent = nil
			err = fmt.Errorf("Agent 初始化异常(panic): %v", r)
		}
	}()

	settingConfig := data.GetSettingConfig()
	if settingConfig == nil {
		return nil, errors.New("设置配置加载失败，请检查配置文件")
	}

	aiConfig, ok := lo.Find(settingConfig.AiConfigs, func(item *data.AIConfig) bool {
		return uint(aiConfigId) == item.ID
	})
	if !ok {
		return nil, fmt.Errorf("未找到 ID 为 %d 的 AI 配置，请检查 AI 配置", aiConfigId)
	}
	if aiConfig == nil {
		return nil, fmt.Errorf("ID 为 %d 的 AI 配置为空", aiConfigId)
	}

	aiConfig.Thinking = thinkingMode
	// 记忆模式不区分模型配置，所有 AI 配置共享同一份对话上下文。
	// sessionIDOverride（如飞书机器人按 chat+user 区分）仍可在 ChatWithContext 中覆盖。
	sessionID := "default"

	agentInstance, gErr := GetStockAiAgent(ctx, *aiConfig, question, agentMode, sysPromptHint)
	if gErr != nil {
		return nil, gErr
	}
	if agentInstance == nil {
		return nil, errors.New("创建 Agent 实例失败（未知原因）")
	}

	return &StockAiAgent{
		instance:      agentInstance,
		sessionID:     sessionID,
		aiConfigId:    aiConfigId,
		question:      question,
		thinkingMode:  thinkingMode,
		sysPromptHint: sysPromptHint,
	}, nil
}

// ChatRequest 以具名字段描述一次 Agent 对话的完整输入。
//
// 替代原先 9 个位置参数 + optsOverride 变长参数的位序传参方式——位序错位曾导致
// 真实 bug（imagesJSON 被读作 skillQuestionBlock 拼进用户消息文本），具名字段从
// 类型层面杜绝此类问题。
type ChatRequest struct {
	Question   string // 用户问题（原始文本，技能激活块经 SkillQuestionBlock 注入）
	AIConfigID int    // AI 服务配置 ID
	// SysPromptID：提示词模板 ID；nil 或指向 0 时使用 SysPromptOverride/内置默认提示词
	SysPromptID  *int
	MemoryMode   bool   // 是否加载/保存聊天历史
	MemoryCount  int    // 加载最近 N 轮对话（MemoryMode=true 时生效）
	ThinkingMode bool   // 思考模式：引导模型分步推理
	AgentMode    string // Agent 模式：""=自动判断, react/plan_execute/deepagents
	// SysPromptOverride：直接覆盖系统提示词（优先于 SysPromptID），如技能全文、KB 问答提示词
	SysPromptOverride string
	// SessionIDOverride：会话 ID 覆盖（如飞书机器人按 chat+user 区分），为空用默认会话
	SessionIDOverride string
	// ResumeContextOverride：断点恢复上下文（追加到系统提示词末尾），见 agent_resume.go
	ResumeContextOverride string
	// SkillQuestionBlock：技能激活块（拼接到用户消息前，经 task 委派描述触达子 Agent）
	SkillQuestionBlock string
	// ImagesJSON：当前提问携带的图片列表 JSON，元素为 http(s) 图片外链或
	// base64 data URL，仅视觉模型（AI 配置开启 SupportVision）生效
	ImagesJSON string
	// SkillDirName：用户显式选择的文件系统技能目录名（逗号分隔）。
	// 经 AgentMeta 注入推荐工具（CreateAiRecommendStocks 等），使推荐记录快照技能 ID，
	// 供按技能维度的回测统计；未选技能时为空。
	SkillDirName string
	// IsPromptBacktest：显式标记本次调用为提示词回测场景。
	// 为 true 时：不注入推荐保存规则、不做回复自动保存（回测选股走
	// prompt_backtest_picks 独立链路，避免模拟历史选股污染真实推荐记录）。
	// 用显式字段替代历史遗留的"按标记字符串启发式识别"（isPromptBacktestCall），
	// 后者可被用户提问中粘贴的标记文本伪造。
	IsPromptBacktest bool
}

func (receiver StockAiAgent) Chat(question string, aiConfigId int, sysPromptId *int) chan *schema.Message {
	return receiver.ChatWithContext(context.Background(), ChatRequest{
		Question:    question,
		AIConfigID:  aiConfigId,
		SysPromptID: sysPromptId,
		MemoryMode:  true,
		MemoryCount: 20,
	})
}

// archiveAnalysisReport 将 AI 分析结果按日期归档到程序所在目录的 memory 目录。
// 目录结构：<exe_dir>/memory/<YYYY-MM-DD>/<HHMMSS>_<问题摘要>.md
// 目录不存在时自动创建。归档失败仅记录日志，不影响主流程。
func archiveAnalysisReport(question, response string, mode Mode) {
	if strings.TrimSpace(response) == "" {
		return
	}

	rootDir := deepAgentRootDir()
	now := time.Now()
	dateDir := filepath.Join(rootDir, "memory", now.Format("2006-01-02"))
	if err := os.MkdirAll(dateDir, 0o755); err != nil {
		logger.SugaredLogger.Errorf("归档分析报告: 创建目录失败: %v (path=%s)", err, dateDir)
		return
	}

	summary := sanitizeReportFilename(question, 30)
	fileName := fmt.Sprintf("%s_%s.md", now.Format("150405"), summary)
	reportPath := filepath.Join(dateDir, fileName)

	content := fmt.Sprintf("# 分析报告\n\n- **时间**: %s\n- **模式**: %s\n- **问题**: %s\n\n---\n\n## AI 回复\n\n%s\n",
		now.Format("2006-01-02 15:04:05"), mode, question, response)

	if err := os.WriteFile(reportPath, []byte(content), 0o644); err != nil {
		logger.SugaredLogger.Errorf("归档分析报告: 写入文件失败: %v (path=%s)", err, reportPath)
		return
	}
	logger.SugaredLogger.Infof("分析报告已归档: %s (rootDir=%s)", reportPath, rootDir)

	// 异步入库长期记忆向量库（切片+embedding+写入）。
	// 失败仅记日志，不影响归档主流程；reportPath 用于检索时追溯全文。
	AddMemory(question, response, mode, reportPath, CurrentUserKey(""))
}

// sanitizeReportFilename 将问题文本转换为安全的文件名片段：
// 移除换行和文件名非法字符，截断到指定长度。
func sanitizeReportFilename(s string, maxLen int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return '_'
		}
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > maxLen {
		runes = runes[:maxLen]
	}
	s = strings.TrimSpace(string(runes))
	if s == "" {
		s = "untitled"
	}
	return s
}

func (receiver StockAiAgent) ChatWithContext(ctx context.Context, req ChatRequest) chan *schema.Message {
	ch := make(chan *schema.Message, 1024)

	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.SugaredLogger.Errorf("panic in ChatWithContext: %v", r)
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
// 工具调用信号时，视为正式回答刷到回答区并转直通。用于平衡流式体验与串扰：
// 工具前评论通常远短于该阈值，可被完整拦进思考区；代价是超长评论的前缀会先进入
// 回答区（工具调用信号之后到达的评论仍会进思考区）。
const optimisticFlushThreshold = 300

// reactTurnRouter 将 React 流式输出中的 Assistant Content 按「轮次」路由到
// 回答区（Content）或思考区（ReasoningContent），并剥离 <think> 内嵌思考。
//
// 背景：React 一次运行 = 多次 LLM 调用。工具轮的 Assistant Content 是「工具前评论」
// （如"我先行：..."），并非正式回答；此前所有轮次的 Content 都被直接发到回答区，
// 而前端收到首个 content 分片就会收起思考区，导致思考内容与正式输出视觉串扰。
//
// 路由依据（OpenAI 风格流中单轮内分片顺序固定：reasoning → content → tool_calls/finish）：
//   - 本轮出现 ToolCalls 或 Tool 结果消息 → 工具轮：缓冲 Content 刷为 ReasoningContent；
//   - finish_reason=stop/length 或流结束且未见工具信号 → 终轮：缓冲 Content 刷为
//     Content 并累积到 fullResponse（chat_memory/归档/事实核查等下游只拿正式回答）；
//   - 缓冲超过 optimisticFlushThreshold 且未见工具调用 → 乐观刷为回答并本轮直通，
//     保障长回答的流式体验。
//
// <think> 剥离：部分 OpenAI 兼容中转会把思考内容以 <think>...</think> 内嵌在 Content
// 返回（而非独立 reasoning_content 字段）。状态机跨分片剥离，内文一律作为
// ReasoningContent 即时发送；流结束时仍未闭合的按思考处理。
type reactTurnRouter struct {
	send     func(*schema.Message) // 输出回调（生产为 safeSend(ch, m)，测试收集到切片）
	fullResp *strings.Builder      // 正式回答累积（chat_memory 等下游使用）

	buf      strings.Builder // 当前轮未定性 Content 缓冲（已过 <think> 剥离）
	bufRunes int
	// inToolTurn：本轮已出现工具调用信号，后续 Content 直接进思考区
	inToolTurn bool
	// direct：本轮已乐观转直通，后续 Content 直接进回答区
	direct bool
	// sawToolMsg：上一段 Assistant Content 之后出现过 Tool 结果消息（用于识别新一轮开始）
	sawToolMsg bool
	// inThink：<think> 剥离状态机（思考块可能被切成多个分片）
	inThink bool
	// sentAnswer：已发送到回答区的分片数（统计用）
	sentAnswer int
}

func newReactTurnRouter(send func(*schema.Message), fullResp *strings.Builder) *reactTurnRouter {
	return &reactTurnRouter{send: send, fullResp: fullResp}
}

// emitThinking 将思考类文本（reasoning_content / <think> 内文 / 工具轮评论）即时发送到思考区。
func (r *reactTurnRouter) emitThinking(text string) {
	if text == "" {
		return
	}
	r.send(&schema.Message{Role: schema.Assistant, ReasoningContent: text})
}

// emitAnswer 将正式回答发送到回答区并累积到 fullResponse。
func (r *reactTurnRouter) emitAnswer(text string) {
	if text == "" {
		return
	}
	r.sentAnswer++
	r.fullResp.WriteString(text)
	r.send(&schema.Message{Role: schema.Assistant, Content: text})
}

// handleContentChunk 处理一条 Assistant 角色的 Content 分片：先剥离 <think>，再按轮次路由。
func (r *reactTurnRouter) handleContentChunk(text string) {
	thinking, outside := r.stripThink(text)
	r.emitThinking(thinking)
	r.routeOutsideThink(outside)
}

func (r *reactTurnRouter) routeOutsideThink(text string) {
	if text == "" {
		return
	}
	if r.sawToolMsg {
		// Tool 结果之后的新 Assistant Content：新一轮开始，重置轮次状态
		r.sawToolMsg = false
		r.inToolTurn = false
		r.direct = false
	}
	if r.inToolTurn {
		r.emitThinking(text)
		return
	}
	if r.direct {
		r.emitAnswer(text)
		return
	}
	r.buf.WriteString(text)
	r.bufRunes += utf8.RuneCountInString(text)
	if r.bufRunes >= optimisticFlushThreshold {
		r.flushAnswer()
	}
}

// onToolCalls 本轮出现工具调用：缓冲中的评论属于工具轮，刷到思考区。
func (r *reactTurnRouter) onToolCalls() {
	r.flushBufferAsThinking()
	r.inToolTurn = true
}

// onToolResult 出现 Tool 角色消息（工具结果）：同为工具轮边界信号。
func (r *reactTurnRouter) onToolResult() {
	r.flushBufferAsThinking()
	r.inToolTurn = true
	r.sawToolMsg = true
}

// onFinishReason 依据 finish_reason 给缓冲定性：stop/length 视为终轮回答，其余视为工具轮评论。
func (r *reactTurnRouter) onFinishReason(reason string) {
	switch reason {
	case "stop", "length":
		r.flushAnswer()
	default:
		r.flushBufferAsThinking()
	}
}

// flushEOF 流结束时刷出残留缓冲：未见工具信号时按终轮回答处理（部分中转不回传
// finish_reason），否则按工具轮评论处理。
func (r *reactTurnRouter) flushEOF() {
	if r.inToolTurn || r.sawToolMsg {
		r.flushBufferAsThinking()
		return
	}
	r.flushAnswer()
}

func (r *reactTurnRouter) flushAnswer() {
	if r.buf.Len() == 0 {
		return
	}
	text := r.buf.String()
	r.buf.Reset()
	r.bufRunes = 0
	r.direct = true
	r.emitAnswer(text)
}

func (r *reactTurnRouter) flushBufferAsThinking() {
	if r.buf.Len() == 0 {
		return
	}
	text := r.buf.String()
	r.buf.Reset()
	r.bufRunes = 0
	r.emitThinking(text)
}

// stripThink 剥离 <think>...</think> 内嵌思考，返回 (思考内文, 思考区外文本)。
// 状态跨分片保持（思考块开启/闭合标签可能分属不同分片）。
func (r *reactTurnRouter) stripThink(text string) (thinking, outside string) {
	var tBuf, oBuf strings.Builder
	for text != "" {
		if r.inThink {
			idx := strings.Index(text, "</think>")
			if idx < 0 {
				tBuf.WriteString(text)
				text = ""
			} else {
				tBuf.WriteString(text[:idx])
				text = text[idx+len("</think>"):]
				r.inThink = false
			}
		} else {
			idx := strings.Index(text, "<think>")
			if idx < 0 {
				oBuf.WriteString(text)
				text = ""
			} else {
				oBuf.WriteString(text[:idx])
				text = text[idx+len("<think>"):]
				r.inThink = true
			}
		}
	}
	return tBuf.String(), oBuf.String()
}

func runReact(ctx context.Context, stockAiAgent *StockAiAgent, messages []*schema.Message, ch chan *schema.Message, memoryService *ChatMemoryService, historyMessages []*schema.Message, sysPrompt string, question string) {
	reactAgent := stockAiAgent.instance.ReactAgent
	if reactAgent == nil {
		ch <- &schema.Message{
			Role:    schema.Assistant,
			Content: "❌ React Agent 实例无效",
		}
		close(ch)
		return
	}

	msgFutureOpt, msgFuture := react.WithMessageFuture()
	opts := agent.GetComposeOptions(msgFutureOpt)

	agentOption := []agent.AgentOption{
		agent.WithComposeOptions(opts...),
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.SugaredLogger.Errorf("panic in processMessageFuture: %v", r)
			}
			wg.Done()
		}()
		processMessageFuture(msgFuture, ch)
	}()

	// 确保 processMessageFuture goroutine 完全结束后再关闭 ch，避免最终回答内容
	// 的 safeSend 与 close(ch) 产生竞态导致内容丢失（快速模式无最终结果的问题根因）。
	defer func() {
		wg.Wait()
		sendTurnStats(ctx, ch) // 在 close 前发送 token 统计
		close(ch)
	}()

	func() {
		sr, err := reactAgent.Stream(ctx, messages, agentOption...)
		if err != nil {
			logger.SugaredLogger.Errorf("stream error: %v", err)

			if isTokenLimitError(err) && len(historyMessages) > 0 {
				logger.SugaredLogger.Infof("token limit exceeded, retrying with reduced history")
				halfLen := len(historyMessages) / 2
				if halfLen == 0 {
					halfLen = 1
				}
				historyMessages = historyMessages[halfLen:]
				messages = []*schema.Message{}
				messages = append(messages, &schema.Message{
					Role:    schema.System,
					Content: sysPrompt,
				})
				messages = append(messages, historyMessages...)
				messages = append(messages, &schema.Message{
					Role:    schema.User,
					Content: question,
				})

				sr, err = reactAgent.Stream(ctx, messages, agentOption...)
				if err != nil {
					if isTokenLimitError(err) {
						logger.SugaredLogger.Infof("still over token limit after trimming, retrying without history")
						messages = []*schema.Message{}
						messages = append(messages, &schema.Message{
							Role:    schema.System,
							Content: sysPrompt,
						})
						messages = append(messages, &schema.Message{
							Role:    schema.User,
							Content: question,
						})
						sr, err = reactAgent.Stream(ctx, messages, agentOption...)
					}
					if err != nil {
						// 直接展示原始错误，避免固定文案掩盖真实原因（如 max_tokens 超限、限流、鉴权等）
						errMsg := fmt.Sprintf("❌ Agent 调用失败：%v", err)
						ch <- &schema.Message{
							Role:    schema.Assistant,
							Content: errMsg,
						}
						return
					}
				}
			} else {
				errMsg := fmt.Sprintf("❌ Agent 调用失败：%v", err)
				if strings.Contains(err.Error(), "exceeds max iterations") {
					errMsg += "\n\n**可能原因**：模型在执行过程中进行了过多轮工具调用仍无法收敛，可能陷入了循环。\n\n**解决方案**：\n1. 尝试更精确地描述你的问题，减少模糊性\n2. 切换到支持更长上下文或更强推理能力的模型\n3. 简化查询条件"
				} else if strings.Contains(err.Error(), "reasoning_content") || strings.Contains(err.Error(), "thinking is enabled") {
					errMsg += "\n\n**可能原因**：当前模型开启了 thinking/reasoning 模式，但该模式与 Agent 工具调用不兼容。\n\n**解决方案**：请在 AI 配置中关闭 thinking 模式，或切换到支持工具调用的模型（如 deepseek-chat、gpt-4o 等）。"
				}
				ch <- &schema.Message{
					Role:    schema.Assistant,
					Content: errMsg,
				}
				return
			}
		}
		if sr == nil {
			logger.SugaredLogger.Errorf("stream result is nil")
			ch <- &schema.Message{
				Role:    schema.Assistant,
				Content: "❌ 流式响应无效",
			}
			return
		}
		defer func() {
			sr.Close()
		}()

		var fullResponse strings.Builder
		var reasoningFallback strings.Builder
		streamSuccess := false
		srTotalChunks := 0
		srContentChunks := 0
		srReasoningChunks := 0
		var srLastFinishReason string
		// 思考/回答分离：工具轮评论→思考区（ReasoningContent），终轮回答→回答区（Content）。
		// 详见 reactTurnRouter 注释；processMessageFuture 不发送 Content，回答区内容由本循环独家发送。
		router := newReactTurnRouter(func(m *schema.Message) {
			safeSend(ch, m)
		}, &fullResponse)
		for {
			msg, err := sr.Recv()
			if err != nil {
				if errors.Is(err, io.EOF) {
					streamSuccess = true
					break
				}
				router.flushEOF()
				logger.SugaredLogger.Errorf("failed to recv: %v", err)
				if trace := AgentTurnTraceFromContext(ctx); trace != nil {
					trace.RecordStreamError(err)
				}
				ch <- &schema.Message{
					Role:    schema.Assistant,
					Content: fmt.Sprintf("❌ 接收消息失败：%v", err),
				}
				break
			}
			if msg != nil {
				srTotalChunks++
				if msg.Content != "" {
					srContentChunks++
					// 仅处理 Assistant 角色的 Content。React 模式流中会包含 Tool 角色
					// 的工具返回内容（可能很长），既不能发给前端也不得写入 fullResponse，
					// 否则 chat_memory 中混杂工具结果，下一轮 AI 看到混乱的历史。
					if msg.Role == schema.Assistant {
						router.handleContentChunk(msg.Content)
					}
				}
				if len(msg.ToolCalls) > 0 {
					router.onToolCalls()
				}
				if msg.Role == schema.Tool {
					router.onToolResult()
				}
				if msg.ReasoningContent != "" {
					srReasoningChunks++
					reasoningFallback.WriteString(msg.ReasoningContent)
				}
				if msg.ResponseMeta != nil && msg.ResponseMeta.FinishReason != "" {
					srLastFinishReason = msg.ResponseMeta.FinishReason
					if trace := AgentTurnTraceFromContext(ctx); trace != nil {
						trace.RecordFinishReason(msg.ResponseMeta.FinishReason)
					}
					router.onFinishReason(msg.ResponseMeta.FinishReason)
				}
				// 累计 token 用量到 turnTrace
				if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
					if trace := AgentTurnTraceFromContext(ctx); trace != nil {
						trace.AccumulateUsage(msg.ResponseMeta.Usage)
					}
				}
			}
		}
		// 流正常结束：刷出残留缓冲（部分中转不回传 finish_reason，按终轮回答处理）
		router.flushEOF()

		logger.SugaredLogger.Infof("runReact sr stats: total=%d content=%d reasoning=%d sent_content_msgs=%d fullResponse_len=%d reasoningFallback_len=%d stream_success=%v finish_reason=%s question=%q",
			srTotalChunks, srContentChunks, srReasoningChunks, router.sentAnswer, fullResponse.Len(), reasoningFallback.Len(), streamSuccess, srLastFinishReason, truncate(question, 100))

		// 注意：不再将 reasoning_content 回退为最终回复。reasoning_content 是模型的思考过程，
		// 不是给用户的正式回复。如果模型只产生 reasoning_content 而没有 content，说明模型
		// 可能在思考阶段耗尽了 token 预算（finish_reason=length），此时不应将思考过程
		// 当作回复发送给用户或保存到多轮记忆中。
		if fullResponse.Len() == 0 && reasoningFallback.Len() > 0 {
			logger.SugaredLogger.Warnf("runReact: model produced only reasoning_content (len=%d) with no final content, "+
				"will not use thinking process as reply (finish_reason=%s)", reasoningFallback.Len(), srLastFinishReason)
		}

		// 保存条件：只要 fullResponse 有内容就保存，不依赖 streamSuccess。
		// 之前的实现 `fullResponse.Len() != 0 && streamSuccess` 会在流被中断（用户主动中断、
		// 网络抖动、超时等）时完全不保存对话，导致下一轮 AI 读取历史为空、回复"找不到之前的分析内容"。
		// 即使流被中断，已生成的部分回复对下一轮上下文仍有价值，应予以保留。
		// streamSuccess 仅用于决定是否将 reasoning_content 作为兜底回复（见上方分支）。
		if fullResponse.Len() != 0 {
			final := fullResponse.String()
			// 推荐记录自动保存（默认开启，异步执行避免行情拉取阻塞收尾）：见 auto_recommend_saver.go
			go autoSaveRecommendRecords(ctx, question, final)
			SendFinancialFactCheck(ctx, ch, final)
			archiveAnalysisReport(question, final, React)
			triggerPostTaskReflection(question, final, React, deepAgentRootDir())
			triggerPositiveReflection(question, final, React, deepAgentRootDir())
			if memoryService != nil {
				if err := memoryService.AddUserMessage(question); err != nil {
					logger.SugaredLogger.Errorf("failed to save user message: %v", err)
				}
				if err := memoryService.AddAssistantMessage(final); err != nil {
					logger.SugaredLogger.Errorf("failed to save assistant message: %v", err)
				}
			}
		}
	}()
}

func runPlanExecuteWithFallback(ctx context.Context, stockAiAgent *StockAiAgent, messages []*schema.Message, ch chan *schema.Message, memoryService *ChatMemoryService, historyMessages []*schema.Message, sysPrompt string, question string, aiConfigId int, thinkingMode bool) {
	defer func() {
		sendTurnStats(ctx, ch)
		close(ch)
	}()

	planExecuteSuccess := tryPlanExecute(ctx, stockAiAgent, messages, ch, memoryService, historyMessages, sysPrompt, question)

	if !planExecuteSuccess {
		// context 已超时/取消时跳过降级：React 会复用同一失效 context 立即失败，
		// 提前终止并说明原因，避免"⚠️ 切换到工具分析模式"预告了不会发生的续跑。
		if ctx.Err() != nil {
			safeSend(ch, &schema.Message{
				Role:    schema.Assistant,
				Content: fmt.Sprintf("❌ 规划模式失败且本轮运行已结束，跳过降级重试：%v", ctx.Err()),
			})
			return
		}
		logger.SugaredLogger.Warnf("PlanExecute 模式失败，降级到 React 模式")

		safeSend(ch, &schema.Message{
			Role:             schema.Assistant,
			Content:          "",
			ReasoningContent: "[FALLBACK]⚠️ 检测到编码问题，切换到工具分析模式...\n",
		})

		reactAgent := createFallbackReactAgent(ctx, stockAiAgent, thinkingMode)
		if reactAgent != nil {
			runReactWithAgent(ctx, reactAgent, messages, ch, memoryService, historyMessages, sysPrompt, question, false, stockAiAgent)
		} else {
			safeSend(ch, &schema.Message{
				Role:    schema.Assistant,
				Content: "❌ 无法创建备用分析引擎，请稍后重试",
			})
		}
	}
}

// continuationPrompt 截断续跑时追加的指令。
const continuationPrompt = "上面的回答在输出中途被截断了（网络中断或输出长度限制）。请接续未完成的部分继续输出剩余内容：不要重复已经写过的部分，不要道歉，也不要重新开始分析；如果还需要数据可以继续调用工具，最后给出完整结论。"

// continueAdkRun 在上一次运行疑似被截断时再跑一轮，把结论补完。
//
// 续写内容先写入临时 builder，确认有内容后才拼到 fullResponse：失败时不会在
// 正文里留下多余分隔空行。内容仍通过 ch 流式发给前端，用户能看到补全过程。
// ctx 已取消（用户点了停止）时直接返回，不做续跑。
func continueAdkRun(ctx context.Context, runner *adk.Runner, messages []*schema.Message, partial string, ch chan *schema.Message, fullResponse *strings.Builder) adkRunOutcome {
	var run adkRunOutcome
	if ctx.Err() != nil {
		return run
	}

	contMessages := make([]*schema.Message, 0, len(messages)+2)
	contMessages = append(contMessages, messages...)
	contMessages = append(contMessages,
		&schema.Message{Role: schema.Assistant, Content: partial},
		&schema.Message{Role: schema.User, Content: continuationPrompt},
	)

	var cont strings.Builder
	iter := runner.Run(ctx, contMessages)
	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event == nil {
			continue
		}
		if event.Err != nil {
			// 续跑失败不影响已有内容：只记日志，正文按原样保留。
			logger.SugaredLogger.Errorf("adk continuation failed: %v", event.Err)
			break
		}
		if event.Output == nil || event.Output.MessageOutput == nil {
			continue
		}
		mv := event.Output.MessageOutput
		if mv.IsStreaming && mv.MessageStream != nil {
			run.merge(processAdkMessageStream(ctx, mv.MessageStream, mv.Role, mv.ToolName, ch, &cont))
		} else if mv.Message != nil {
			run.merge(processAdkMessage(ctx, mv.Message, mv.Role, mv.ToolName, ch, &cont))
		}
	}

	if cont.Len() > 0 {
		fullResponse.WriteString("\n\n")
		fullResponse.WriteString(cont.String())
	}
	return run
}

// runDeepAgents 运行 DeepAgents 模式。
// DeepAgents 返回 adk.ResumableAgent，与 PlanExecute 走相同的 adk.NewRunner + iter.Next()
// 事件流机制，因此复用 processAdkMessage/processAdkMessageStream/handleAdkMessage 事件处理逻辑。
//
// 与 tryPlanExecute 的差异：
//   - 无 plan JSON 编码错误降级（DeepAgents 不产生 plan JSON）
//   - 阶段检测不同：write_todos→规划、task→委派、其他工具→执行
//   - 错误处理：记录日志并提示用户，不自动降级到 React（用户显式选择了 DeepAgents）
func runDeepAgents(ctx context.Context, stockAiAgent *StockAiAgent, messages []*schema.Message, ch chan *schema.Message, memoryService *ChatMemoryService, historyMessages []*schema.Message, sysPrompt string, question string) {
	defer func() {
		sendTurnStats(ctx, ch)
		close(ch)
	}()

	adkAgent := stockAiAgent.instance.AdkAgent
	if adkAgent == nil {
		safeSend(ch, &schema.Message{
			Role:    schema.Assistant,
			Content: "❌ DeepAgents Agent 初始化失败，请检查 AI 配置后重试",
		})
		return
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent: adkAgent,
	})

	safeSend(ch, &schema.Message{
		Role:             schema.Assistant,
		Content:          "",
		ReasoningContent: "[STEP]🧠 DeepAgents 模式启动，正在规划任务并调用工具分析...\n",
	})

	iter := runner.Run(ctx, messages)

	var fullResponse strings.Builder
	lastPhase := ""
	// run 汇总本轮所有模型调用的结束状态，收尾时据此判断回复是否被截断
	var run adkRunOutcome
	// aborted 表示已经因错误/取消给了用户明确提示，不再做截断续跑
	aborted := false

	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event == nil {
			continue
		}

		if event.Err != nil {
			logger.SugaredLogger.Errorf("deepagents event error: %v", event.Err)
			aborted = true

			// 用户主动中止（停止按钮，或同一会话新请求抢占上一个 run）时 ctx 被取消：
			// 这不是执行失败，与 tryPlanExecute 保持一致给出中性提示，避免把「已停止」
			// 渲染成误导性的「❌ DeepAgents 执行失败：[GraphRunError] context canceled」。
			if ctx.Err() == context.Canceled {
				safeSend(ch, &schema.Message{
					Role:    schema.Assistant,
					Content: "⏹️ 已停止本轮分析。",
				})
				break
			}

			// 直接展示原始错误，避免固定文案掩盖真实原因（如 max_tokens 超限、限流、鉴权等）。
			errMsg := fmt.Sprintf("❌ DeepAgents 执行失败：%v", event.Err)
			if strings.Contains(event.Err.Error(), "exceeds max iterations") || strings.Contains(event.Err.Error(), "exceeds max steps") {
				errMsg += "\n\n💡 已达到最大迭代次数限制，任务未完成。请尝试简化问题或切换到快速模式。"
			} else if strings.Contains(event.Err.Error(), "reasoning_content") || strings.Contains(event.Err.Error(), "thinking is enabled") {
				errMsg += "\n\n💡 可能是当前模型开启了 thinking/reasoning 模式，但该模式与工具调用不兼容。请在 AI 配置中关闭 thinking 模式，或切换到支持工具调用的模型。"
			} else if isContextCanceledError(event.Err) {
				// ctx 未被取消却仍报 context 类错误：只能来自模型 HTTP 客户端超时
				// （AI 配置 timeOut，默认 300 秒/次请求）。
				errMsg += "\n\n💡 模型请求超时或已被中止。DeepAgents 单次运行不限时，可在 AI 配置中调大超时时间（timeOut，默认 300 秒）后重试。"
			}
			safeSend(ch, &schema.Message{
				Role:    schema.Assistant,
				Content: errMsg,
			})
			break
		}

		if event.Output != nil && event.Output.MessageOutput != nil {
			mv := event.Output.MessageOutput
			phase := detectDeepAgentsPhase(mv.Role, mv.ToolName)
			if phase != "" && phase != lastPhase {
				lastPhase = phase
				SetAgentRunPhase(ctx, phase)
				var stepMsg string
				switch phase {
				case "planning":
					stepMsg = "[STEP]📋 正在拆解任务，制定 TODO 计划...\n"
				case "delegating":
					stepMsg = "[STEP]🔗 正在委派子任务到子 Agent（上下文隔离）...\n"
				case "executing":
					stepMsg = "[STEP]⚡ 正在执行工具调用...\n"
				}
				if stepMsg != "" {
					safeSend(ch, &schema.Message{
						Role:             schema.Assistant,
						Content:          "",
						ReasoningContent: stepMsg,
					})
				}
			}

			if mv.IsStreaming && mv.MessageStream != nil {
				run.merge(processAdkMessageStream(ctx, mv.MessageStream, mv.Role, mv.ToolName, ch, &fullResponse))
			} else if mv.Message != nil {
				run.merge(processAdkMessage(ctx, mv.Message, mv.Role, mv.ToolName, ch, &fullResponse))
			}
		}
	}

	if fullResponse.Len() != 0 {
		// 收尾保护：流被掐断 / 输出预算耗尽 / 全程没有结束标记时，直接归档会让
		// 用户和下一轮 AI 都把半截正文当成完整分析（「执行到一半就结束」即如此）。
		// 先提示用户，再续跑一次把结论补完；续跑失败也保留原文，绝不丢内容。
		if !aborted && run.looksTruncated() {
			reason := run.truncationReason()
			logger.SugaredLogger.Warnf("deepagents reply looks truncated (%s): written=%d finish=%q stream_errors=%d, continuing once",
				reason, fullResponse.Len(), run.FinishReason, run.StreamErrors)
			safeSend(ch, &schema.Message{
				Role:             schema.Assistant,
				Content:          "",
				ReasoningContent: fmt.Sprintf("[STEP]⚠️ %s，正在续跑补全结论…\n", reason),
			})
			cont := continueAdkRun(ctx, runner, messages, fullResponse.String(), ch, &fullResponse)
			if cont.ContentBytes > 0 {
				logger.SugaredLogger.Infof("deepagents continuation appended %d bytes (finish=%q)", cont.ContentBytes, cont.FinishReason)
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: "[STEP]✅ 已续写补全，分析完成。\n",
				})
			} else {
				logger.SugaredLogger.Warnf("deepagents continuation produced no content; keep partial reply")
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: "[STEP]⚠️ 续跑未产生新内容，已保留现有分析。\n",
				})
			}
		}

		final := fullResponse.String()
		// 推荐记录自动保存（默认开启，异步执行避免行情拉取阻塞收尾）：见 auto_recommend_saver.go
		go autoSaveRecommendRecords(ctx, question, final)
		SendFinancialFactCheck(ctx, ch, final)
		archiveAnalysisReport(question, final, DeepAgents)
		triggerPostTaskReflection(question, final, DeepAgents, deepAgentRootDir())
		triggerPositiveReflection(question, final, DeepAgents, deepAgentRootDir())
		if memoryService != nil {
			if err := memoryService.AddUserMessage(question); err != nil {
				logger.SugaredLogger.Errorf("failed to save user message: %v", err)
			}
			if err := memoryService.AddAssistantMessage(final); err != nil {
				logger.SugaredLogger.Errorf("failed to save assistant message: %v", err)
			}
		}
	}
}

// detectDeepAgentsPhase 根据 DeepAgents 的工具调用判断当前阶段。
// DeepAgents 内置工具：write_todos（规划）、task（子 Agent 委派）、其他自定义工具（执行）。
func detectDeepAgentsPhase(role schema.RoleType, toolName string) string {
	switch toolName {
	case "write_todos":
		return "planning"
	case "task":
		return "delegating"
	}
	if role == schema.Tool {
		return "executing"
	}
	if role == schema.Assistant {
		return "executing"
	}
	return ""
}

func tryPlanExecute(ctx context.Context, stockAiAgent *StockAiAgent, messages []*schema.Message, ch chan *schema.Message, memoryService *ChatMemoryService, historyMessages []*schema.Message, sysPrompt string, question string) bool {
	adkAgent := stockAiAgent.instance.AdkAgent
	if adkAgent == nil {
		return false
	}

	runner := adk.NewRunner(ctx, adk.RunnerConfig{
		Agent: adkAgent,
	})

	safeSend(ch, &schema.Message{
		Role:             schema.Assistant,
		Content:          "",
		ReasoningContent: "[STEP]🧠 规划模式启动，正在分析问题并制定执行计划...\n",
	})

	iter := runner.Run(ctx, messages)

	var fullResponse strings.Builder
	stepCount := 0
	lastPhase := ""
	// run 汇总本轮所有模型调用的结束状态；aborted 表示已给用户明确错误提示
	var run adkRunOutcome
	aborted := false

	for {
		event, ok := iter.Next()
		if !ok {
			break
		}
		if event == nil {
			continue
		}

		if event.Err != nil {
			logger.SugaredLogger.Errorf("agent event error: %v", event.Err)
			aborted = true

			// context 已超时或被取消：降级到 React 只会复用同一失效 context 立即失败
			// （表现为误导性的"❌ React Agent 调用失败：context deadline exceeded"），
			// 因此直接终止本轮并保留已生成的部分内容（break 落到末尾记忆保存逻辑）。
			if ctx.Err() != nil || isContextCanceledError(event.Err) {
				if ctx.Err() == context.Canceled {
					safeSend(ch, &schema.Message{
						Role:    schema.Assistant,
						Content: "⏹️ 已停止本轮分析。",
					})
				} else {
					errMsg := fmt.Sprintf("❌ Agent 调用失败：%v", event.Err)
					errMsg += "\n\n💡 模型请求超时或本轮已被终止。已保留部分分析结果，可在 AI 配置中调大超时时间（timeOut，默认 300 秒）后重试，或简化问题。"
					safeSend(ch, &schema.Message{
						Role:    schema.Assistant,
						Content: errMsg,
					})
				}
				break
			}

			if strings.Contains(event.Err.Error(), "unmarshal plan error") ||
				strings.Contains(event.Err.Error(), "invalid char") ||
				strings.Contains(event.Err.Error(), "UTF-8") {
				logger.SugaredLogger.Warnf("检测到编码错误，触发降级机制")
				return false
			}

			if strings.Contains(event.Err.Error(), "no tool call") {
				logger.SugaredLogger.Warnf("检测到模型未返回工具调用，降级到 React+工具 模式")
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: "[STEP]⚠️ 规划步骤工具调用失败，正在切换到工具分析模式继续...\n",
				})
				fallbackWithReactAgent(ctx, stockAiAgent, ch, messages, memoryService, historyMessages, sysPrompt, question, &fullResponse)
				return true
			}

			isMaxSteps := strings.Contains(event.Err.Error(), "exceeds max iterations") || strings.Contains(event.Err.Error(), "exceeds max steps")
			isNodeError := strings.Contains(event.Err.Error(), "NodeRunError")
			isCriticalTerminate := isMaxSteps || isNodeError

			if isCriticalTerminate {
				logger.SugaredLogger.Warnf("检测到模型终止任务(原因为: %s)，降级到 React+工具 模式", event.Err.Error())
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: "[STEP]⚠️ 模型中途终止任务，正在切换到工具分析模式继续...\n",
				})
				fallbackWithReactAgent(ctx, stockAiAgent, ch, messages, memoryService, historyMessages, sysPrompt, question, &fullResponse)
				return true
			}

			// 直接展示原始错误，避免固定文案掩盖真实原因（如 max_tokens 超限、限流、鉴权等）。
			errMsg := fmt.Sprintf("❌ Agent 调用失败：%v", event.Err)
			if strings.Contains(event.Err.Error(), "reasoning_content") || strings.Contains(event.Err.Error(), "thinking is enabled") {
				errMsg += "\n\n💡 可能是当前模型开启了 thinking/reasoning 模式，但该模式与工具调用不兼容。请在 AI 配置中关闭 thinking 模式，或切换到支持工具调用的模型（如 deepseek-chat、gpt-4o 等）。"
			}
			safeSend(ch, &schema.Message{
				Role:    schema.Assistant,
				Content: errMsg,
			})
			// 注意：此处使用 break 而非 return true，以便落到函数末尾的记忆保存逻辑。
			// 若 return true 会跳过 fullResponse 已累积内容的保存，导致下一轮 AI 读取历史为空。
			// 与 runDeepAgents 的错误处理（break + 末尾保存）保持一致。
			break
		}

		if event.Output != nil && event.Output.MessageOutput != nil {
			mv := event.Output.MessageOutput
			phase := detectPhase(mv.Role, mv.ToolName)
			if phase != "" && phase != lastPhase {
				lastPhase = phase
				SetAgentRunPhase(ctx, phase)
				if phase == "planning" {
					safeSend(ch, &schema.Message{
						Role:             schema.Assistant,
						Content:          "",
						ReasoningContent: "[STEP]📋 正在制定执行计划...\n",
					})
				} else if phase == "executing" {
					stepCount++
					safeSend(ch, &schema.Message{
						Role:             schema.Assistant,
						Content:          "",
						ReasoningContent: fmt.Sprintf("[STEP]⚡ 执行步骤 %d...\n", stepCount),
					})
				} else if phase == "replanning" {
					safeSend(ch, &schema.Message{
						Role:             schema.Assistant,
						Content:          "",
						ReasoningContent: "[STEP]🔄 评估进度，调整计划...\n",
					})
				}
			}

			if mv.IsStreaming && mv.MessageStream != nil {
				run.merge(processAdkMessageStream(ctx, mv.MessageStream, mv.Role, mv.ToolName, ch, &fullResponse))
			} else if mv.Message != nil {
				run.merge(processAdkMessage(ctx, mv.Message, mv.Role, mv.ToolName, ch, &fullResponse))
			}
		}
	}

	if fullResponse.Len() != 0 {
		// 收尾保护（与 runDeepAgents 同一策略）：截断时先提示再续跑一次，失败保留原文。
		if !aborted && run.looksTruncated() {
			reason := run.truncationReason()
			logger.SugaredLogger.Warnf("plan-execute reply looks truncated (%s): written=%d finish=%q stream_errors=%d, continuing once",
				reason, fullResponse.Len(), run.FinishReason, run.StreamErrors)
			safeSend(ch, &schema.Message{
				Role:             schema.Assistant,
				Content:          "",
				ReasoningContent: fmt.Sprintf("[STEP]⚠️ %s，正在续跑补全结论…\n", reason),
			})
			cont := continueAdkRun(ctx, runner, messages, fullResponse.String(), ch, &fullResponse)
			if cont.ContentBytes > 0 {
				logger.SugaredLogger.Infof("plan-execute continuation appended %d bytes (finish=%q)", cont.ContentBytes, cont.FinishReason)
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: "[STEP]✅ 已续写补全，分析完成。\n",
				})
			} else {
				logger.SugaredLogger.Warnf("plan-execute continuation produced no content; keep partial reply")
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: "[STEP]⚠️ 续跑未产生新内容，已保留现有分析。\n",
				})
			}
		}

		final := fullResponse.String()
		// 推荐记录自动保存（默认开启，异步执行避免行情拉取阻塞收尾）：见 auto_recommend_saver.go
		go autoSaveRecommendRecords(ctx, question, final)
		SendFinancialFactCheck(ctx, ch, final)
		archiveAnalysisReport(question, final, PlanExecute)
		triggerPostTaskReflection(question, final, PlanExecute, deepAgentRootDir())
		triggerPositiveReflection(question, final, PlanExecute, deepAgentRootDir())
		if memoryService != nil {
			if err := memoryService.AddUserMessage(question); err != nil {
				logger.SugaredLogger.Errorf("failed to save user message: %v", err)
			}
			if err := memoryService.AddAssistantMessage(final); err != nil {
				logger.SugaredLogger.Errorf("failed to save assistant message: %v", err)
			}
		}
	}

	return true // 成功完成
}

func createFallbackReactAgent(ctx context.Context, stockAiAgent *StockAiAgent, thinkingMode bool) *react.Agent {
	settingConfig := data.GetSettingConfig()
	if settingConfig == nil {
		logger.SugaredLogger.Errorf("createFallbackReactAgent: settingConfig is nil")
		return nil
	}

	aiConfig, ok := lo.Find(settingConfig.AiConfigs, func(item *data.AIConfig) bool {
		return uint(stockAiAgent.aiConfigId) == item.ID
	})
	if !ok || aiConfig == nil {
		logger.SugaredLogger.Errorf("createFallbackReactAgent: ai config not found for id: %d", stockAiAgent.aiConfigId)
		return nil
	}

	cfg := *aiConfig
	cfg.Thinking = thinkingMode

	toolableChatModel, err := createChatModel(ctx, cfg)
	if err != nil {
		logger.SugaredLogger.Errorf("createFallbackReactAgent: createChatModel failed: %v", err)
		return nil
	}

	question := stockAiAgent.question
	if question == "" {
		question = "继续分析"
	}
	// 与 GetStockAiAgent 一致：回退到 React 同样要做工具 token 预算裁剪
	allTools := getToolsByQuestionWithinBudget(question, mcpInjectContextFor(question, stockAiAgent.sysPromptHint), false, getToolsTokenBudget(cfg))
	instance, instErr := createReactAgent(ctx, toolableChatModel, allTools, cfg)
	if instErr != nil || instance == nil || instance.ReactAgent == nil {
		logger.SugaredLogger.Errorf("createFallbackReactAgent: createReactAgent failed: %v", instErr)
		return nil
	}
	return instance.ReactAgent
}

func buildFallbackMessages(messages []*schema.Message, partial *strings.Builder) []*schema.Message {
	fallbackMessages := make([]*schema.Message, 0, len(messages)+2)
	fallbackMessages = append(fallbackMessages, messages...)

	if partial != nil && partial.Len() > 0 {
		fallbackMessages = append(fallbackMessages, &schema.Message{
			Role:    schema.Assistant,
			Content: "（规划模式已完成的部分分析，数据可能不完整或未经验证）\n" + partial.String(),
		})
	}

	fallbackMessages = append(fallbackMessages, &schema.Message{
		Role: schema.User,
		Content: "规划模式未能完成。请通过工具重新查询所需数据后继续回答。" +
			"涉及股价、涨跌幅、财务指标等具体数字必须先调用工具获取，不得编造或使用训练数据。" +
			"若工具返回 status=empty 或 status=error，请明确告知用户未能获取数据。",
	})
	return validateAndFixMessages(fallbackMessages)
}

// isContextCanceledError 判断错误是否源于 context 超时或取消。
// eino 的 GraphRunError/NodeRunError 不保证实现 Unwrap，errors.Is 之外需辅以字符串匹配。
func isContextCanceledError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	msg := err.Error()
	return strings.Contains(msg, "context deadline exceeded") ||
		strings.Contains(msg, "context canceled") ||
		strings.Contains(msg, "context has been canceled")
}

func fallbackWithReactAgent(ctx context.Context, stockAiAgent *StockAiAgent, ch chan *schema.Message, messages []*schema.Message, memoryService *ChatMemoryService, historyMessages []*schema.Message, sysPrompt string, question string, partial *strings.Builder) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic in fallbackWithReactAgent: %v", r)
			safeSend(ch, &schema.Message{
				Role:    schema.Assistant,
				Content: fmt.Sprintf("❌ 工具分析兜底失败: %v", r),
			})
		}
	}()

	// context 已超时/取消时跳过降级：React 会复用同一失效 context，
	// Stream 立即以 GraphRunError 失败，向用户展示误导性的"React Agent 调用失败"。
	if ctx.Err() != nil {
		safeSend(ch, &schema.Message{
			Role:    schema.Assistant,
			Content: fmt.Sprintf("❌ 本轮运行已结束，跳过降级重试：%v", ctx.Err()),
		})
		return
	}

	reactAgent := createFallbackReactAgent(ctx, stockAiAgent, stockAiAgent.thinkingMode)
	if reactAgent == nil {
		safeSend(ch, &schema.Message{
			Role:    schema.Assistant,
			Content: "❌ 工具分析兜底失败：无法创建 React Agent，请稍后重试",
		})
		return
	}

	fallbackMessages := buildFallbackMessages(messages, partial)
	runReactWithAgent(ctx, reactAgent, fallbackMessages, ch, memoryService, historyMessages, sysPrompt, question, false, stockAiAgent)
}

func runReactWithAgent(ctx context.Context, reactAgent *react.Agent, messages []*schema.Message, ch chan *schema.Message, memoryService *ChatMemoryService, historyMessages []*schema.Message, sysPrompt string, question string, closeChannel bool, stockAiAgent *StockAiAgent) {
	// 类似于原来的 runReact 函数，但使用指定的 agent
	if reactAgent == nil {
		safeSend(ch, &schema.Message{
			Role:    schema.Assistant,
			Content: "❌ React Agent 实例无效",
		})
		return
	}

	msgFutureOpt, msgFuture := react.WithMessageFuture()
	opts := agent.GetComposeOptions(msgFutureOpt)

	agentOption := []agent.AgentOption{
		agent.WithComposeOptions(opts...),
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				logger.SugaredLogger.Errorf("panic in processMessageFuture: %v", r)
			}
			wg.Done()
		}()
		processMessageFuture(msgFuture, ch)
	}()

	func() {
		if closeChannel {
			defer func() {
				sendTurnStats(ctx, ch)
				close(ch)
			}()
		}

		sr, err := reactAgent.Stream(ctx, messages, agentOption...)
		if err != nil {
			logger.SugaredLogger.Errorf("stream error: %v", err)

			// token 超限重试：与 runReact 保持一致，先裁剪历史半数重试，再无历史重试。
			// 降级路径下 messages 可能包含规划阶段的部分回复（buildFallbackMessages 注入），
			// 重试时丢弃这些附加内容，仅保留 system+history+question，优先保证能得到回复。
			if isTokenLimitError(err) && len(historyMessages) > 0 {
				halfLen := len(historyMessages) / 2
				if halfLen == 0 {
					halfLen = 1
				}
				historyMessages = historyMessages[halfLen:]
				messages = []*schema.Message{
					{Role: schema.System, Content: sysPrompt},
				}
				messages = append(messages, historyMessages...)
				messages = append(messages, &schema.Message{Role: schema.User, Content: question})
				messages = validateAndFixMessages(messages)
				logger.SugaredLogger.Infof("token limit in fallback react, retrying with reduced history (len=%d)", len(historyMessages))
				sr, err = reactAgent.Stream(ctx, messages, agentOption...)
			}
			if err != nil && isTokenLimitError(err) {
				messages = []*schema.Message{
					{Role: schema.System, Content: sysPrompt},
					{Role: schema.User, Content: question},
				}
				logger.SugaredLogger.Infof("still over token limit in fallback react, retrying without history")
				sr, err = reactAgent.Stream(ctx, messages, agentOption...)
			}
			if err != nil {
				// 直接展示原始错误，避免固定文案掩盖真实原因（如 max_tokens 超限、限流、鉴权等）
				errMsg := fmt.Sprintf("❌ React Agent 调用失败：%v", err)
				// context 已超时/取消：说明是请求超时或运行被终止而非 React 本身故障，避免误导排查方向
				if ctx.Err() != nil || isContextCanceledError(err) {
					errMsg += "\n\n💡 模型请求超时或本轮已被终止，降级重试未能完成。可在 AI 配置中调大超时时间（timeOut，默认 300 秒）后重试，或简化问题。"
				}
				safeSend(ch, &schema.Message{
					Role:    schema.Assistant,
					Content: errMsg,
				})
				return
			}
		}
		if sr == nil {
			logger.SugaredLogger.Errorf("stream result is nil")
			safeSend(ch, &schema.Message{
				Role:    schema.Assistant,
				Content: "❌ 流式响应无效",
			})
			return
		}
		defer func() {
			sr.Close()
		}()

		var fullResponse strings.Builder
		streamSuccess := false
		// 思考/回答分离：与 runReact 保持一致（工具轮评论→思考区，终轮回答→回答区）
		router := newReactTurnRouter(func(m *schema.Message) {
			safeSend(ch, m)
		}, &fullResponse)
		for {
			msg, err := sr.Recv()
			if err != nil {
				if errors.Is(err, io.EOF) {
					streamSuccess = true
					break
				}
				router.flushEOF()
				logger.SugaredLogger.Errorf("failed to recv: %v", err)
				if trace := AgentTurnTraceFromContext(ctx); trace != nil {
					trace.RecordStreamError(err)
				}
				safeSend(ch, &schema.Message{
					Role:    schema.Assistant,
					Content: fmt.Sprintf("❌ 接收消息失败：%v", err),
				})
				break
			}
			// 仅处理 Assistant 角色的 Content：避免把 Tool 角色的工具返回内容写入
			// fullResponse 或发给前端（详见 runReact 中相同修复的说明）。
			if msg != nil {
				if msg.Content != "" && msg.Role == schema.Assistant {
					router.handleContentChunk(msg.Content)
				}
				if len(msg.ToolCalls) > 0 {
					router.onToolCalls()
				}
				if msg.Role == schema.Tool {
					router.onToolResult()
				}
				if msg.ResponseMeta != nil && msg.ResponseMeta.FinishReason != "" {
					if trace := AgentTurnTraceFromContext(ctx); trace != nil {
						trace.RecordFinishReason(msg.ResponseMeta.FinishReason)
					}
					router.onFinishReason(msg.ResponseMeta.FinishReason)
				}
			}
		}
		router.flushEOF()

		logger.SugaredLogger.Infof("runReactWithAgent sr stats: fullResponse_len=%d stream_success=%v question=%q",
			fullResponse.Len(), streamSuccess, truncate(question, 100))

		// 保存条件不依赖 streamSuccess：流被中断时已生成的部分回复仍应写入 chat_memory，
		// 否则降级路径下也会出现"下一轮找不到之前分析内容"的问题。
		if fullResponse.Len() != 0 {
			final := fullResponse.String()
			// 推荐记录自动保存（默认开启，异步执行避免行情拉取阻塞收尾）：见 auto_recommend_saver.go
			go autoSaveRecommendRecords(ctx, question, final)
			SendFinancialFactCheck(ctx, ch, final)
			archiveAnalysisReport(question, final, React)
			triggerPostTaskReflection(question, final, React, deepAgentRootDir())
			triggerPositiveReflection(question, final, React, deepAgentRootDir())
			if memoryService != nil {
				if err := memoryService.AddUserMessage(question); err != nil {
					logger.SugaredLogger.Errorf("failed to save user message: %v", err)
				}
				if err := memoryService.AddAssistantMessage(final); err != nil {
					logger.SugaredLogger.Errorf("failed to save assistant message: %v", err)
				}
			}
		}
	}()

	wg.Wait()
}

func detectPhase(role schema.RoleType, toolName string) string {
	if toolName == "plan" {
		return "planning"
	}
	if toolName == "respond" {
		return "responding"
	}
	if role == schema.Tool {
		return "executing"
	}
	if role == schema.Assistant {
		return "executing"
	}
	return ""
}

func processMessageFuture(msgFuture react.MessageFuture, ch chan *schema.Message) {
	if msgFuture == nil || ch == nil {
		logger.SugaredLogger.Errorf("msgFuture or ch is nil")
		return
	}

	iter := msgFuture.GetMessageStreams()
	if iter == nil {
		logger.SugaredLogger.Errorf("message stream iterator is nil")
		return
	}

	for {
		sr, ok, err := iter.Next()
		if err != nil {
			logger.SugaredLogger.Errorf("failed to get next message stream: %v", err)
			return
		}
		if !ok {
			break
		}
		if sr == nil {
			continue
		}

		var reasoningBuilder strings.Builder
		var contentBuilder strings.Builder
		toolCallsMap := make(map[int]*strings.Builder)
		toolCallNames := make(map[int]string)
		var toolResult *struct {
			name    string
			content string
		}

		for {
			msg, err := sr.Recv()
			if err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				logger.SugaredLogger.Errorf("failed to recv from message stream: %v", err)
				return
			}
			if msg == nil {
				continue
			}

			if msg.ReasoningContent != "" {
				reasoningBuilder.WriteString(msg.ReasoningContent)
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: msg.ReasoningContent,
				})
			}

			if len(msg.ToolCalls) > 0 {
				for _, tc := range msg.ToolCalls {
					idx := 0
					if tc.Index != nil {
						idx = *tc.Index
					}
					if _, exists := toolCallsMap[idx]; !exists {
						toolCallsMap[idx] = &strings.Builder{}
					}
					if tc.Function.Name != "" {
						toolCallNames[idx] = tc.Function.Name
					}
					toolCallsMap[idx].WriteString(tc.Function.Arguments)
				}
			}

			if msg.Role == schema.Tool && msg.Content != "" {
				toolResult = &struct {
					name    string
					content string
				}{
					name:    msg.ToolName,
					content: msg.Content,
				}
			}

			if msg.Role == schema.Assistant && msg.Content != "" {
				// 仅用于 [FinalAnswer] 调试日志，不发送到 ch。
				// Content 由 runReact 的 sr 循环直接发送到 ch（msgFuture 的流 fork
				// 在推理模型+工具调用场景下可能丢失 Content，因此不依赖此路径）。
				contentBuilder.WriteString(msg.Content)
			}
		}

		if reasoningBuilder.Len() > 0 {
			fmt.Printf("\n[Reasoning]\n%s\n", reasoningBuilder.String())
		}

		if len(toolCallsMap) > 0 {
			for idx := 0; idx < len(toolCallsMap); idx++ {
				if builder, exists := toolCallsMap[idx]; exists {
					name := toolCallNames[idx]
					fmt.Printf("\n[ToolCall] %s(%s)\n", name, builder.String())
					safeSend(ch, &schema.Message{
						Role:             schema.Assistant,
						Content:          "",
						ReasoningContent: fmt.Sprintf("[STEP]🔧 调用工具：%s(%s)\n", name, builder.String()),
					})
				}
			}
		}

		if toolResult != nil {
			safeSend(ch, &schema.Message{
				Role:             schema.Assistant,
				Content:          "",
				ReasoningContent: fmt.Sprintf("[STEP]✅ %s 返回结果（%d字）\n", toolResult.name, len(toolResult.content)),
			})
			fmt.Printf("\n[ToolResult] %s:\n%s\n", toolResult.name, truncateString(toolResult.content, 300))
		}

		if contentBuilder.Len() > 0 && len(toolCallsMap) == 0 {
			fmt.Printf("\n[FinalAnswer]\n%s\n", contentBuilder.String())
		}

		logger.SugaredLogger.Infof("processMessageFuture stream stats: reasoning_len=%d content_len=%d tool_calls=%d tool_result=%v",
			reasoningBuilder.Len(), contentBuilder.Len(), len(toolCallsMap), toolResult != nil)
	}
}

// adkMessageOutcome 汇总一条 adk 输出流（或单条非流式消息）的处理结果。
//
// 存在的理由：sr.Recv() 的错误此前一律被静默 break，导致「流被掐断」与「模型正常收尾」
// 在日志里完全同形——「正文只写一半却记为 complete」这类故障正是这样被隐藏的。
type adkMessageOutcome struct {
	Chunks       int
	ContentBytes int
	// FinishReason 最后见到的非空 finish_reason（可能为空：部分中转不回传）
	FinishReason string
	SawFinish    bool
	// Err 非 io.EOF 的接收错误；nil 表示流正常结束
	Err error
}

// recvEnd 归一化 sr.Recv() 的结束原因：io.EOF 表示流正常结束（返回 nil），
// 其余（连接重置、超时、SSE 半截）原样返回，供上层判断是否被截断。
func recvEnd(err error) error {
	if err == nil || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

func processAdkMessageStream(ctx context.Context, sr *schema.StreamReader[*schema.Message], role schema.RoleType, toolName string, ch chan *schema.Message, fullResponse *strings.Builder) adkMessageOutcome {
	var out adkMessageOutcome

	// 工具结果流聚合：流式工具（如 execute）的输出按行推送，每个分片都是一条
	// Tool 消息；若逐条转发，前端会刷出大量 "✅ xxx 返回结果（N字）" 中间步骤。
	// 此处聚合整条流，结束后只发送一条汇总（总字数），不再逐步上报中间结果。
	if role == schema.Tool {
		var totalLen int
		var preview strings.Builder
		for {
			msg, err := sr.Recv()
			if err != nil {
				out.Err = recvEnd(err)
				if out.Err != nil {
					if trace := AgentTurnTraceFromContext(ctx); trace != nil {
						trace.RecordStreamError(out.Err)
					}
					logger.SugaredLogger.Warnf("adk tool stream interrupted: tool=%s bytes=%d err=%v",
						toolName, totalLen, out.Err)
				}
				break
			}
			if msg == nil {
				continue
			}
			if msg.Content != "" {
				totalLen += len(msg.Content)
				if preview.Len() < 300 {
					preview.WriteString(msg.Content)
				}
			}
			if msg.ResponseMeta != nil && msg.ResponseMeta.FinishReason != "" {
				out.FinishReason = msg.ResponseMeta.FinishReason
				out.SawFinish = true
			}
		}
		out.ContentBytes = totalLen
		if totalLen > 0 {
			safeSend(ch, &schema.Message{
				Role:             schema.Assistant,
				Content:          "",
				ReasoningContent: fmt.Sprintf("[STEP]✅ %s 返回结果（%d字）\n", toolName, totalLen),
			})
			fmt.Printf("\n[ToolResult] %s:\n%s\n", toolName, truncateString(preview.String(), 300))
		}
		logger.SugaredLogger.Debugf("processAdkMessageStream tool result aggregated: tool=%s total_len=%d", toolName, totalLen)
		return out
	}

	for {
		msg, err := sr.Recv()
		if err != nil {
			out.Err = recvEnd(err)
			if out.Err != nil {
				if trace := AgentTurnTraceFromContext(ctx); trace != nil {
					trace.RecordStreamError(out.Err)
				}
				// 已收分片数 + 已写正文字节数 + 最后 finish_reason 打在同一行：
				// 这三个数才能区分「网络掐断」与「输出预算耗尽」。
				logger.SugaredLogger.Warnf("adk stream interrupted: role=%s tool=%s chunks=%d content_bytes=%d written=%d last_finish=%q err=%v",
					role, toolName, out.Chunks, out.ContentBytes, fullResponse.Len(), out.FinishReason, out.Err)
			} else {
				logger.SugaredLogger.Debugf("adk stream closed: role=%s tool=%s chunks=%d content_bytes=%d last_finish=%q",
					role, toolName, out.Chunks, out.ContentBytes, out.FinishReason)
			}
			break
		}
		if msg == nil {
			continue
		}
		out.Chunks++
		if msg.Content != "" {
			out.ContentBytes += len(msg.Content)
		}
		if msg.ResponseMeta != nil && msg.ResponseMeta.FinishReason != "" {
			out.FinishReason = msg.ResponseMeta.FinishReason
			out.SawFinish = true
			if trace := AgentTurnTraceFromContext(ctx); trace != nil {
				trace.RecordFinishReason(msg.ResponseMeta.FinishReason)
			}
		}
		handleAdkMessage(ctx, msg, role, toolName, ch, fullResponse)
	}
	return out
}

func processAdkMessage(ctx context.Context, msg *schema.Message, role schema.RoleType, toolName string, ch chan *schema.Message, fullResponse *strings.Builder) adkMessageOutcome {
	var out adkMessageOutcome
	if msg == nil {
		return out
	}
	out.Chunks = 1
	out.ContentBytes = len(msg.Content)
	if msg.ResponseMeta != nil && msg.ResponseMeta.FinishReason != "" {
		out.FinishReason = msg.ResponseMeta.FinishReason
		out.SawFinish = true
		if trace := AgentTurnTraceFromContext(ctx); trace != nil {
			trace.RecordFinishReason(msg.ResponseMeta.FinishReason)
		}
	}
	handleAdkMessage(ctx, msg, role, toolName, ch, fullResponse)
	return out
}

// adkRunOutcome 汇总一次 agent 运行内所有模型调用（多轮工具循环）的结束状态。
type adkRunOutcome struct {
	Streams      int
	ContentBytes int
	FinishReason string
	SawFinish    bool
	StreamErrors int
	// Err 最后一次流接收错误（非 io.EOF），用于区分网络中断与正常收尾
	Err error
}

func (o *adkRunOutcome) merge(m adkMessageOutcome) {
	if m.Chunks == 0 && m.ContentBytes == 0 && m.Err == nil && !m.SawFinish {
		return
	}
	o.Streams++
	o.ContentBytes += m.ContentBytes
	if m.SawFinish {
		o.SawFinish = true
		o.FinishReason = m.FinishReason
	}
	if m.Err != nil {
		o.StreamErrors++
		o.Err = m.Err
	}
}

// looksTruncated 判断本次运行是否「像被截断」而不是正常收尾。
//
// 三级信号，按可信度从高到低：
//   - 流接收错误（连接重置/超时/SSE 半截）：最硬的证据，直接判定中断；
//   - finish_reason=length/max_tokens：输出预算耗尽，正文必然不完整；
//   - 全程没有收到任何 finish_reason：无法证明正常收尾（合规的 OpenAI 兼容接口
//     在终轮会回 stop），按可疑处理。
//
// 有正文才判：没有正文时交给上层原有逻辑（报错提示/空回复处理）。
func (o adkRunOutcome) looksTruncated() bool { return o.truncationReason() != "" }

// truncationReason 返回截断原因的简短描述，未判定为截断时返回空串。
func (o adkRunOutcome) truncationReason() string {
	if o.ContentBytes == 0 {
		return ""
	}
	if o.Err != nil {
		return fmt.Sprintf("流式输出中断：%v", o.Err)
	}
	switch o.FinishReason {
	case "length", "max_tokens":
		return "模型输出达到长度上限（finish_reason=" + o.FinishReason + "）"
	case "tool_calls":
		// 最后一轮停在工具调用上：模型还要继续干活，却没有后续助手回复
		return "模型在工具调用后未收尾（finish_reason=tool_calls）"
	case "stop":
		return ""
	}
	if !o.SawFinish {
		return "未收到结束标记（finish_reason 缺失）"
	}
	return ""
}

func handleAdkMessage(ctx context.Context, msg *schema.Message, role schema.RoleType, toolName string, ch chan *schema.Message, fullResponse *strings.Builder) {
	// 累计 token 用量到 turnTrace（DeepAgents/PlanExecute 路径）
	if msg.ResponseMeta != nil && msg.ResponseMeta.Usage != nil {
		if trace := AgentTurnTraceFromContext(ctx); trace != nil {
			trace.AccumulateUsage(msg.ResponseMeta.Usage)
		}
	}
	if msg.ReasoningContent != "" {
		safeSend(ch, &schema.Message{
			Role:             schema.Assistant,
			Content:          "",
			ReasoningContent: msg.ReasoningContent,
		})
	}

	if len(msg.ToolCalls) > 0 {
		for _, tc := range msg.ToolCalls {
			if tc.Function.Name != "" {
				// write_todos 工具调用：格式化为易读的任务清单，不显示原始 JSON
				if tc.Function.Name == "write_todos" {
					if formatted := formatWriteTodosArgs(tc.Function.Arguments); formatted != "" {
						safeSend(ch, &schema.Message{
							Role:             schema.Assistant,
							Content:          "",
							ReasoningContent: fmt.Sprintf("[STEP]📝 %s\n", formatted),
						})
					}
					continue
				}
				safeSend(ch, &schema.Message{
					Role:             schema.Assistant,
					Content:          "",
					ReasoningContent: fmt.Sprintf("[STEP]🔧 调用工具：%s(%s)\n", tc.Function.Name, tc.Function.Arguments),
				})
				// 技能激活特别提示：当 Agent 调用 skill 工具时，解析技能名并高亮提示
				if tc.Function.Name == "skill" {
					if skillName := extractSkillNameFromArgs(tc.Function.Arguments); skillName != "" {
						safeSend(ch, &schema.Message{
							Role:             schema.Assistant,
							Content:          "",
							ReasoningContent: fmt.Sprintf("[STEP]🎯 已激活技能：%s\n", skillName),
						})
					}
				}
			}
		}
	}

	if msg.Role == schema.Tool && msg.Content != "" {
		resultPreview := msg.Content
		if len(resultPreview) > 500 {
			resultPreview = resultPreview[:500] + "...(结果已截断)"
		}
		safeSend(ch, &schema.Message{
			Role:             schema.Assistant,
			Content:          "",
			ReasoningContent: fmt.Sprintf("[STEP]✅ %s 返回结果（%d字）\n", toolName, len(msg.Content)),
		})
		fmt.Printf("\n[ToolResult] %s:\n%s\n", toolName, truncateString(msg.Content, 300))
	}

	if msg.Content != "" && (role == schema.Assistant || msg.Role == schema.Assistant) {
		cleaned := stripPlanJSON(msg.Content)
		if cleaned != "" {
			fullResponse.WriteString(cleaned)
			safeSend(ch, &schema.Message{
				Role:    schema.Assistant,
				Content: cleaned,
			})
		}
	}
}

// extractSkillNameFromArgs 从 skill 工具调用的 arguments JSON 中提取技能名。
// arguments 格式示例：{"skill":"技术分析助手"}
// 解析失败时返回空字符串。
func extractSkillNameFromArgs(args string) string {
	if args == "" {
		return ""
	}
	var parsed struct {
		Skill string `json:"skill"`
	}
	if err := json.Unmarshal([]byte(args), &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Skill)
}

// formatWriteTodosArgs 将 write_todos 工具调用的 arguments JSON 格式化为易读的多行任务清单。
// arguments 格式示例：{"todos":[{"activeForm":"...","content":"...","status":"completed"},...]}
// status 取值：completed / in_progress / pending
// 解析失败时返回空字符串（调用方应跳过发送）。
func formatWriteTodosArgs(args string) string {
	if args == "" {
		return ""
	}
	var parsed struct {
		Todos []struct {
			ActiveForm string `json:"activeForm"`
			Content    string `json:"content"`
			Status     string `json:"status"`
		} `json:"todos"`
	}
	if err := json.Unmarshal([]byte(args), &parsed); err != nil {
		return ""
	}
	if len(parsed.Todos) == 0 {
		return ""
	}

	completed, inProgress, pending := 0, 0, 0
	for _, t := range parsed.Todos {
		switch t.Status {
		case "completed":
			completed++
		case "in_progress":
			inProgress++
		default:
			pending++
		}
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("任务清单更新（%d项：%d完成/%d进行中/%d待执行）\n",
		len(parsed.Todos), completed, inProgress, pending))
	for _, t := range parsed.Todos {
		desc := t.ActiveForm
		if desc == "" {
			desc = t.Content
		}
		switch t.Status {
		case "completed":
			b.WriteString(fmt.Sprintf("  ✅ %s\n", desc))
		case "in_progress":
			b.WriteString(fmt.Sprintf("  🔄 %s（进行中）\n", desc))
		default:
			b.WriteString(fmt.Sprintf("  ⏳ %s\n", desc))
		}
	}
	return b.String()
}

func stripPlanJSON(content string) string {
	if !strings.Contains(content, `"steps"`) {
		return content
	}
	var b strings.Builder
	b.Grow(len(content))
	inCodeBlock := false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
		}
		if inCodeBlock && strings.Contains(trimmed, `"steps"`) && strings.Contains(trimmed, "[") {
			continue
		}
		if !inCodeBlock && (strings.HasPrefix(trimmed, `{"steps":`) || strings.HasPrefix(trimmed, `{"steps" :`)) {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	result := strings.TrimRight(b.String(), "\n ")
	if result == "" {
		return ""
	}
	lines := strings.Split(result, "\n")
	cleaned := make([]string, 0, len(lines))
	skipEmpty := true
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			if !skipEmpty {
				cleaned = append(cleaned, l)
			}
			skipEmpty = true
			continue
		}
		skipEmpty = false
		cleaned = append(cleaned, l)
	}
	return strings.Join(cleaned, "\n")
}

func formatMarkdown(content string) string {
	if content == "" {
		return content
	}

	inCodeBlock := false
	lines := strings.Split(content, "\n")
	var result []string

	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")

		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
			if !inCodeBlock {
				result = append(result, trimmed)
				continue
			}
		}

		if inCodeBlock {
			result = append(result, line)
			continue
		}

		if trimmed != line && trimmed != "" {
			line = trimmed
		}

		if i > 0 && isBlockElement(trimmed) {
			prev := ""
			if len(result) > 0 {
				prev = result[len(result)-1]
			}
			if prev != "" && !isBlockElement(strings.TrimLeft(prev, " \t")) {
				result = append(result, "")
			}
		}

		line = splitInlineHeading(line)

		result = append(result, line)
	}

	return strings.Join(result, "\n")
}

var headingRe = regexp.MustCompile(`(#{1,6}\s+\S)`)

func splitInlineHeading(line string) string {
	idx := headingRe.FindStringIndex(line)
	if idx == nil {
		return line
	}
	if idx[0] == 0 {
		return line
	}
	prefix := line[:idx[0]]
	if strings.TrimSpace(prefix) == "" {
		return line
	}
	return prefix + "\n\n" + line[idx[0]:]
}

func isBlockElement(line string) bool {
	if len(line) == 0 {
		return false
	}
	if line[0] == '#' {
		return true
	}
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ ") {
		return true
	}
	if strings.HasPrefix(line, "```") {
		return true
	}
	if strings.HasPrefix(line, "> ") {
		return true
	}
	if len(line) >= 2 && (line[0] >= '1' && line[0] <= '9') && line[1] == '.' {
		return true
	}
	if strings.HasPrefix(line, "---") || strings.HasPrefix(line, "***") || strings.HasPrefix(line, "___") {
		return true
	}
	if strings.HasPrefix(line, "|") {
		return true
	}
	return false
}

func safeSend(ch chan *schema.Message, msg *schema.Message) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic when sending to channel: %v", r)
		}
	}()
	select {
	case ch <- msg:
	default:
		logger.SugaredLogger.Warnf("channel full, message dropped")
	}
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}

// parseImagesJSON 解析前端传入的图片列表 JSON（元素为 http(s) 外链或 base64 data URL），
// 解析失败或无有效项时返回 nil。
func parseImagesJSON(imagesJSON string) []string {
	imagesJSON = strings.TrimSpace(imagesJSON)
	if imagesJSON == "" {
		return nil
	}
	var images []string
	if err := json.Unmarshal([]byte(imagesJSON), &images); err != nil {
		logger.SugaredLogger.Warnf("parseImagesJSON failed: %v", err)
		return nil
	}
	valid := make([]string, 0, len(images))
	for _, img := range images {
		if img = strings.TrimSpace(img); img != "" {
			valid = append(valid, img)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	return valid
}

// maxVisionImageDownloadSize 后端代下图片（Gemini/Ollama 不支持 http URL）的单图上限 10MB。
const maxVisionImageDownloadSize = 10 * 1024 * 1024

// buildVisionImageParts 按模型提供商把图片列表（http(s) 外链或 base64 data URL）转换为
// eino 多模态内容块，抹平各组件对 image_url 的差异：
//   - OpenAI 系（默认兼容/DeepSeek/Qwen/Ark/OpenRouter）：URL 字段直传（http 外链与 data URL 均原生支持）；
//   - Claude：http URL 走 URL 字段；data URL 拆解为 raw base64 + MIMEType 走 Base64Data
//     （Anthropic 组件禁止 Base64Data 带 data: 前缀，URL 字段也不接受 data URL）；
//   - Gemini / Ollama：不支持 http URL（Gemini 将 URL 视作 File URI、Ollama 直接报错），
//     http 外链由后端下载转 raw base64，data URL 拆解，统一走 Base64Data 字段。
func buildVisionImageParts(images []string, aiConfig *data.AIConfig) ([]schema.MessageInputPart, error) {
	if aiConfig == nil {
		aiConfig = &data.AIConfig{}
	}
	provider := detectChatModelProvider(
		strings.ToLower(normalizeChatModelBaseURL(aiConfig.BaseUrl)), aiConfig.ModelName)

	parts := make([]schema.MessageInputPart, 0, len(images))
	for _, img := range images {
		img = strings.TrimSpace(img)
		if img == "" {
			continue
		}
		isDataURL := strings.HasPrefix(img, "data:")
		switch provider {
		case providerAnthropic:
			if isDataURL {
				mimeType, raw, err := splitDataURL(img)
				if err != nil {
					return nil, fmt.Errorf("解析 base64 图片失败: %w", err)
				}
				p := raw
				parts = append(parts, schema.MessageInputPart{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageInputImage{
						MessagePartCommon: schema.MessagePartCommon{
							Base64Data: &p,
							MIMEType:   mimeType,
						},
					},
				})
			} else {
				u := img
				parts = append(parts, schema.MessageInputPart{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageInputImage{
						MessagePartCommon: schema.MessagePartCommon{URL: &u},
					},
				})
			}
		case providerGemini, providerOllama:
			// Gemini genai.NewPartFromBytes 与 Ollama 组件均要求 MIMEType
			mimeType, raw, err := imageDataToBase64(img, true)
			if err != nil {
				return nil, err
			}
			p := raw
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{
						Base64Data: &p,
						MIMEType:   mimeType,
					},
				},
			})
		default:
			// OpenAI 兼容系：URL 字段直传（http 外链 / data URL 均可）
			u := img
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{URL: &u},
				},
			})
		}
	}
	return parts, nil
}

// splitDataURL 拆解 data URL（data:image/png;base64,xxxx）为 MIMEType 与 raw base64。
func splitDataURL(dataURL string) (mimeType, raw string, err error) {
	// data:<mime>[;base64],<data>
	if !strings.HasPrefix(dataURL, "data:") {
		return "", "", fmt.Errorf("不是有效的 data URL")
	}
	rest := dataURL[len("data:"):]
	commaIdx := strings.Index(rest, ",")
	if commaIdx < 0 {
		return "", "", fmt.Errorf("data URL 缺少数据段")
	}
	header := rest[:commaIdx]
	mimeType = strings.TrimSuffix(header, ";base64")
	if mimeType == "" || !strings.Contains(mimeType, "/") {
		return "", "", fmt.Errorf("data URL 缺少 MIME 类型")
	}
	return mimeType, rest[commaIdx+1:], nil
}

// imageDataToBase64 把 data URL 拆解或 http 外链下载为 raw base64 + MIMEType，
// 供 Gemini / Ollama（仅接受 Base64Data）使用。ollama 需要 MIMEType，gemini 的
// decodeBase64Data 对 MIMEType 容错（空值时按 data URL 前缀解析）。
func imageDataToBase64(img string, needMime bool) (mimeType, raw string, err error) {
	if strings.HasPrefix(img, "data:") {
		return splitDataURL(img)
	}
	if !strings.HasPrefix(img, "http://") && !strings.HasPrefix(img, "https://") {
		return "", "", fmt.Errorf("不支持的图片格式（仅 http(s) 外链或 data URL）")
	}
	// 下载外链图片转 base64（属抓取网页数据，走全局爬虫代理；国内图床直连避免被代理断连）
	resp, err := httpclient.CreateProxiedHTTPClient(60*time.Second, data.ResolveProxyURLForEndpoint(img)).R().Get(img)
	if err != nil {
		return "", "", fmt.Errorf("下载图片失败: %w", err)
	}
	if resp.IsError() {
		return "", "", fmt.Errorf("下载图片失败: HTTP %d", resp.StatusCode())
	}
	body := resp.Body()
	if len(body) == 0 {
		return "", "", fmt.Errorf("下载图片为空")
	}
	if len(body) > maxVisionImageDownloadSize {
		return "", "", fmt.Errorf("图片超过 10MB 限制")
	}
	m := resp.Header().Get("Content-Type")
	if needMime {
		if idx := strings.Index(m, ";"); idx > 0 {
			m = m[:idx]
		}
		if !strings.Contains(m, "/") {
			// 常见兜底：图床外链 Content-Type 缺失时按扩展名推断
			m = mimeTypeFromImageURL(img)
		}
		if m == "" {
			return "", "", fmt.Errorf("无法识别图片 MIME 类型")
		}
	} else {
		m = ""
	}
	return m, base64.StdEncoding.EncodeToString(body), nil
}

// mimeTypeFromImageURL 按图片 URL 扩展名推断 MIME 类型。
func mimeTypeFromImageURL(u string) string {
	lower := strings.ToLower(u)
	switch {
	case strings.Contains(lower, ".png"):
		return "image/png"
	case strings.Contains(lower, ".gif"):
		return "image/gif"
	case strings.Contains(lower, ".webp"):
		return "image/webp"
	case strings.Contains(lower, ".bmp"):
		return "image/bmp"
	case strings.Contains(lower, ".avif"):
		return "image/avif"
	default:
		return "image/jpeg"
	}
}

// validateAndFixMessages 验证并修复消息序列，确保兼容各类模型API的消息格式要求。
// 处理：1)移除空消息 2)去除连续重复User消息 3)修复孤立的Tool消息 4)确保消息序列合法
func validateAndFixMessages(messages []*schema.Message) []*schema.Message {
	if len(messages) <= 1 {
		return messages
	}

	// 1. 移除空消息（含 UserInputMultiContent 的多模态消息不算空）
	var cleaned []*schema.Message
	for _, msg := range messages {
		if msg == nil {
			continue
		}
		if msg.Content == "" && len(msg.ToolCalls) == 0 && msg.ToolCallID == "" && msg.ReasoningContent == "" && len(msg.UserInputMultiContent) == 0 {
			continue
		}
		cleaned = append(cleaned, msg)
	}
	if len(cleaned) <= 1 {
		return cleaned
	}

	// 2. 合并连续User消息（保留最后一条），兼容要求严格 user/assistant 交替的模型
	var deduped []*schema.Message
	for _, msg := range cleaned {
		if msg.Role == schema.User && len(deduped) > 0 && deduped[len(deduped)-1].Role == schema.User {
			deduped[len(deduped)-1] = msg
			continue
		}
		deduped = append(deduped, msg)
	}

	// 3. 移除开头孤立的Tool消息（没有对应Assistant ToolCall）
	var result []*schema.Message
	hasAssistantWithTools := false
	for _, msg := range deduped {
		if msg.Role == schema.Tool && !hasAssistantWithTools {
			logger.SugaredLogger.Warnf("validateAndFixMessages: 跳过开头孤立的Tool消息 (toolCallID=%s)", msg.ToolCallID)
			continue
		}
		if msg.Role == schema.Assistant && len(msg.ToolCalls) > 0 {
			hasAssistantWithTools = true
		}
		result = append(result, msg)
	}

	if len(result) == 0 {
		return messages
	}
	return result
}

func fallbackWithOpenAI(ctx context.Context, ch chan *schema.Message, messages []*schema.Message, aiConfigId int, fullResponse *strings.Builder) {
	// 已废弃：无工具兜底会导致编造数据。保留函数签名避免外部引用编译失败，内部转日志。
	logger.SugaredLogger.Warnf("fallbackWithOpenAI is deprecated and should not be called (aiConfigId=%d)", aiConfigId)
	safeSend(ch, &schema.Message{
		Role:    schema.Assistant,
		Content: "❌ 分析引擎异常，请重试。系统已禁用无工具兜底以避免返回未验证数据。",
	})
	_ = messages
	_ = fullResponse
}
