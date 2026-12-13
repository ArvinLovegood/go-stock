package agent

import (
	"context"
	"errors"
	"fmt"
	"go-stock/backend/logger"
	"io"
	"strings"

	"github.com/cloudwego/eino/schema"
)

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
