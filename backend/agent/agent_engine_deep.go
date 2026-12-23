package agent

import (
	"context"
	"errors"
	"fmt"
	"go-stock/backend/data"
	"go-stock/backend/logger"
	"strings"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
	"github.com/samber/lo"
)

// - 无 plan JSON 编码错误降级（DeepAgents 不产生 plan JSON）
// - 阶段检测不同：write_todos→规划、task→委派、其他工具→执行
// - 错误处理：记录日志并提示用户，不自动降级到 React（用户显式选择了 DeepAgents）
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
		triggerPostTaskReflection(question, final, DeepAgents, deepAgentRootDir(), AgentTurnTraceFromContext(ctx).SuccessfulToolCallCount())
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
		triggerPostTaskReflection(question, final, PlanExecute, deepAgentRootDir(), AgentTurnTraceFromContext(ctx).SuccessfulToolCallCount())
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
