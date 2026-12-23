package agent

import (
	"context"
	"errors"
	"fmt"
	"go-stock/backend/logger"
	"io"
	"strings"
	"sync"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/flow/agent"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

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
			triggerPostTaskReflection(question, final, React, deepAgentRootDir(), AgentTurnTraceFromContext(ctx).SuccessfulToolCallCount())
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
