package agent

import (
	"context"
	"errors"
	"fmt"
	"go-stock/backend/logger"
	"io"
	"strings"
	"sync"

	"github.com/cloudwego/eino/flow/agent"
	"github.com/cloudwego/eino/flow/agent/react"
	"github.com/cloudwego/eino/schema"
)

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
