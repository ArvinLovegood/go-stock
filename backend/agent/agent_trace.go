package agent

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"go-stock/backend/logger"

	"github.com/cloudwego/eino/schema"
)

type agentTurnTraceKey struct{}

// ToolCallRecord 单次工具调用记录。
type ToolCallRecord struct {
	Name       string
	Status     string
	At         time.Time
	ArgPreview string
	Elapsed    time.Duration // 工具调用耗时（含预告/摘要发送）
}

// AgentTurnTrace 单轮对话工具调用链路，用于可观测性（日志记录）。
//
// 注意：工具由 eino ToolsNode 默认并行执行，多个 tool_calls 会在不同 goroutine
// 中同时调用 RecordToolCall / AccumulateUsage，因此所有读写共享字段的路径都必须加锁。
type AgentTurnTrace struct {
	mu sync.Mutex

	Question  string
	StartedAt time.Time
	ToolCalls []ToolCallRecord
	// InputTokens 累计输入 token（来自模型响应的 ResponseMeta.Usage.PromptTokens）
	InputTokens int
	// OutputTokens 累计输出 token（来自模型响应的 ResponseMeta.Usage.CompletionTokens）
	OutputTokens int
	// CachedTokens 累计前缀缓存命中 token（Usage.PromptTokenDetails.CachedTokens）。
	// 用于度量 system prompt 前缀稳定化优化的实际缓存命中率（缓存命中价约为未命中的 1/10）。
	CachedTokens int
	// CacheWriteTokens 累计缓存写入 token（Usage.PromptTokenDetails.CacheWriteTokens），
	// 部分提供商（如 Claude）对缓存写入单独计费。
	CacheWriteTokens int
	// FinishReasons 按出现顺序记录每次模型响应回传的 finish_reason（空值忽略）。
	// 为空表示提供商全程没有回传结束标记，此时无法据此判断回复是否被截断。
	FinishReasons []string
	// StreamErrors 非 io.EOF 的流接收错误次数（连接重置、超时、SSE 半截）。
	StreamErrors int
}

func NewAgentTurnTrace(ctx context.Context, question string) (context.Context, *AgentTurnTrace) {
	trace := &AgentTurnTrace{
		Question:  question,
		StartedAt: time.Now(),
	}
	return context.WithValue(ctx, agentTurnTraceKey{}, trace), trace
}

// AccumulateUsage 累计单次模型响应的 token 用量。
// 多次模型调用（ReAct 多步、PlanExecute 规划/执行/重规划）会累加。
// usage 为 nil 时静默跳过。
func (t *AgentTurnTrace) AccumulateUsage(usage *schema.TokenUsage) {
	if t == nil || usage == nil {
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.InputTokens += usage.PromptTokens
	t.OutputTokens += usage.CompletionTokens
	t.CachedTokens += usage.PromptTokenDetails.CachedTokens
	t.CacheWriteTokens += usage.PromptTokenDetails.CacheWriteTokens
}

func AgentTurnTraceFromContext(ctx context.Context) *AgentTurnTrace {
	if ctx == nil {
		return nil
	}
	trace, _ := ctx.Value(agentTurnTraceKey{}).(*AgentTurnTrace)
	return trace
}

// RecordFinishReason 记录一次模型响应回传的 finish_reason（空值忽略，并发安全）。
func (t *AgentTurnTrace) RecordFinishReason(reason string) {
	if t == nil || reason == "" {
		return
	}
	t.mu.Lock()
	t.FinishReasons = append(t.FinishReasons, reason)
	t.mu.Unlock()
}

// LastFinishReason 返回最近一次记录的 finish_reason，没有记录时返回空串。
func (t *AgentTurnTrace) LastFinishReason() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := len(t.FinishReasons); n > 0 {
		return t.FinishReasons[n-1]
	}
	return ""
}

// RecordStreamError 记录一次流接收错误，并把最近一次 finish_reason 一并打进日志。
// 只有把「断了」和「有没有结束标记」放在同一行，才能事后区分网络掐断与输出预算耗尽。
func (t *AgentTurnTrace) RecordStreamError(err error) {
	if t == nil || err == nil {
		return
	}
	t.mu.Lock()
	t.StreamErrors++
	count := t.StreamErrors
	last := ""
	if n := len(t.FinishReasons); n > 0 {
		last = t.FinishReasons[n-1]
	}
	t.mu.Unlock()
	logger.SugaredLogger.Warnf("agent stream recv error: err=%v last_finish=%q stream_errors=%d question=%q",
		err, last, count, truncateForLog(t.Question, 80))
}

func (t *AgentTurnTrace) RecordToolCall(name, status, args string) {
	t.RecordToolCallWithElapsed(name, status, args, 0)
}

// RecordToolCallWithElapsed 记录工具调用，含耗时。
// 该方法在工具并行执行的 goroutine 中被并发调用，必须加锁。
func (t *AgentTurnTrace) RecordToolCallWithElapsed(name, status, args string, elapsed time.Duration) {
	if t == nil || name == "" {
		return
	}
	preview := strings.TrimSpace(args)
	if len(preview) > 120 {
		preview = preview[:120] + "..."
	}
	rec := ToolCallRecord{
		Name:       name,
		Status:     status,
		At:         time.Now(),
		ArgPreview: preview,
		Elapsed:    elapsed,
	}
	t.mu.Lock()
	t.ToolCalls = append(t.ToolCalls, rec)
	t.mu.Unlock()
}

// SuccessfulToolCallCount 返回本轮成功工具调用数，供最终事实校验使用。
func (t *AgentTurnTrace) SuccessfulToolCallCount() int {
	if t == nil {
		return 0
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	count := 0
	for _, call := range t.ToolCalls {
		if call.Status == "ok" {
			count++
		}
	}
	return count
}

func (t *AgentTurnTrace) LogSummary(mode string) {
	if t == nil {
		return
	}
	t.mu.Lock()
	duration := time.Since(t.StartedAt)
	toolCalls := len(t.ToolCalls)
	inTokens := t.InputTokens
	outTokens := t.OutputTokens
	cachedTokens := t.CachedTokens
	cacheWriteTokens := t.CacheWriteTokens
	lastFinish := ""
	if n := len(t.FinishReasons); n > 0 {
		lastFinish = t.FinishReasons[n-1]
	}
	finishCount := len(t.FinishReasons)
	streamErrors := t.StreamErrors
	// 调用次数多（>10）时逐条明细过长，改用按工具聚合的统计；少量调用保留逐条明细。
	var toolDesc string
	if toolCalls > 10 {
		toolDesc = t.aggregatedToolStatsLocked()
	} else {
		toolDesc = strings.Join(t.ToolNamesLocked(), ", ")
	}
	t.mu.Unlock()
	logger.SugaredLogger.Infof(
		"agent turn trace: mode=%s question=%q duration=%s tools=%d tokens(in=%d/out=%d/cached=%d/cache_write=%d/total=%d cached_pct=%d%%) finish=%q finish_count=%d stream_errors=%d [%s]",
		mode,
		truncateForLog(t.Question, 80),
		duration.Round(time.Millisecond),
		toolCalls,
		inTokens,
		outTokens,
		cachedTokens,
		cacheWriteTokens,
		inTokens+outTokens,
		cachedPct(inTokens, cachedTokens),
		lastFinish,
		finishCount,
		streamErrors,
		toolDesc,
	)
}

// cachedPct 计算缓存命中率（cached / in），输入为 0 时返回 0。
func cachedPct(inTokens, cachedTokens int) int {
	if inTokens <= 0 {
		return 0
	}
	return cachedTokens * 100 / inTokens
}

// aggregatedToolStatsLocked 按工具名聚合调用统计：次数、ok/error/cached 分布、
// 平均与最大耗时，按调用次数降序。用于定位慢工具与高失败率工具。
// 调用方必须已持有 t.mu。
func (t *AgentTurnTrace) aggregatedToolStatsLocked() string {
	type agg struct {
		calls, okCount, errCount, cachedCount int
		totalElapsed, maxElapsed              time.Duration
	}
	stats := make(map[string]*agg)
	var order []string
	for _, tc := range t.ToolCalls {
		a := stats[tc.Name]
		if a == nil {
			a = &agg{}
			stats[tc.Name] = a
			order = append(order, tc.Name)
		}
		a.calls++
		switch tc.Status {
		case "ok", "empty":
			a.okCount++
		case "cached":
			a.cachedCount++
		default:
			a.errCount++
		}
		a.totalElapsed += tc.Elapsed
		if tc.Elapsed > a.maxElapsed {
			a.maxElapsed = tc.Elapsed
		}
	}
	sort.SliceStable(order, func(i, j int) bool {
		return stats[order[i]].calls > stats[order[j]].calls
	})
	parts := make([]string, 0, len(order))
	for _, name := range order {
		a := stats[name]
		avg := time.Duration(0)
		if a.calls > 0 {
			avg = a.totalElapsed / time.Duration(a.calls)
		}
		parts = append(parts, fmt.Sprintf("%s×%d(ok=%d,err=%d,cached=%d avg=%s max=%s)",
			name, a.calls, a.okCount, a.errCount, a.cachedCount,
			avg.Round(time.Millisecond), a.maxElapsed.Round(time.Millisecond)))
	}
	return strings.Join(parts, ", ")
}

// ToolNamesLocked 返回工具名列表，调用方必须已持有 t.mu。
func (t *AgentTurnTrace) ToolNamesLocked() []string {
	names := make([]string, 0, len(t.ToolCalls))
	for _, tc := range t.ToolCalls {
		if tc.Elapsed > 0 {
			names = append(names, fmt.Sprintf("%s(%s,%s)", tc.Name, tc.Status, tc.Elapsed.Round(time.Millisecond)))
		} else {
			names = append(names, fmt.Sprintf("%s(%s)", tc.Name, tc.Status))
		}
	}
	return names
}

// StatsMessage 生成面向前端的统计摘要消息（通过 ReasoningContent 发送）。
// 包含：工具调用次数、累计 token、总耗时。
func (t *AgentTurnTrace) StatsMessage() string {
	if t == nil {
		return ""
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	duration := time.Since(t.StartedAt).Round(time.Millisecond)
	return fmt.Sprintf("[STATS]📊 本轮统计：工具调用 %d 次｜输入 %d token（缓存命中 %d）｜输出 %d token｜耗时 %s\n",
		len(t.ToolCalls), t.InputTokens, t.CachedTokens, t.OutputTokens, duration)
}

func truncateForLog(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "..."
}
