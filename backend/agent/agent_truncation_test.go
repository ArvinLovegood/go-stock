package agent

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
)

// TestTruncationReason 覆盖「像被截断」的全部判定分支。
// 这些组合对应线上真实故障：正文只写一半却记为 complete，收尾时据此决定是否续跑。
func TestTruncationReason(t *testing.T) {
	cases := []struct {
		name    string
		run     adkRunOutcome
		want    bool
		wantNot string
	}{
		{
			name: "无正文不判截断（交给上层空回复逻辑）",
			run:  adkRunOutcome{StreamErrors: 1, Err: errors.New("unexpected EOF")},
			want: false,
		},
		{
			name: "finish=stop 正常收尾",
			run:  adkRunOutcome{ContentBytes: 2048, SawFinish: true, FinishReason: "stop"},
			want: false,
		},
		{
			name: "流中断（最硬信号）",
			run:  adkRunOutcome{ContentBytes: 308, SawFinish: true, FinishReason: "stop", StreamErrors: 1, Err: errors.New("unexpected EOF")},
			want: true,
		},
		{
			name: "输出预算耗尽 length",
			run:  adkRunOutcome{ContentBytes: 900, SawFinish: true, FinishReason: "length"},
			want: true,
		},
		{
			name: "输出预算耗尽 max_tokens",
			run:  adkRunOutcome{ContentBytes: 900, SawFinish: true, FinishReason: "max_tokens"},
			want: true,
		},
		{
			name: "停在工具调用上没给结论",
			run:  adkRunOutcome{ContentBytes: 120, SawFinish: true, FinishReason: "tool_calls"},
			want: true,
		},
		{
			name: "全程没有 finish_reason（无法证明正常收尾）",
			run:  adkRunOutcome{ContentBytes: 500},
			want: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.run.looksTruncated(); got != c.want {
				t.Fatalf("looksTruncated=%v want %v (reason=%q)", got, c.want, c.run.truncationReason())
			}
			if c.want && c.run.truncationReason() == "" {
				t.Fatal("判定为截断时必须给出原因，否则前端提示为空")
			}
		})
	}
}

// TestAdkRunOutcomeMerge 验证多轮流式输出汇总：最后的 finish_reason 覆盖前面的，
// 累计正文按字节累加，错误只记最后一次但计数保留。
func TestAdkRunOutcomeMerge(t *testing.T) {
	var run adkRunOutcome
	run.merge(adkMessageOutcome{Chunks: 10, ContentBytes: 100, FinishReason: "tool_calls", SawFinish: true})
	run.merge(adkMessageOutcome{Chunks: 5, ContentBytes: 40}) // 空 finish 的流不应抹掉已知状态
	if run.FinishReason != "tool_calls" || !run.SawFinish {
		t.Fatalf("空 finish 不应清空已有状态: %+v", run)
	}
	run.merge(adkMessageOutcome{Chunks: 3, ContentBytes: 60, FinishReason: "stop", SawFinish: true})
	if run.FinishReason != "stop" {
		t.Fatalf("后续 finish 应覆盖前值: %+v", run)
	}
	if run.ContentBytes != 200 || run.Streams != 3 {
		t.Fatalf("累计异常: bytes=%d streams=%d", run.ContentBytes, run.Streams)
	}

	interrupted := adkRunOutcome{Streams: 1, ContentBytes: 80}
	interrupted.merge(adkMessageOutcome{Chunks: 4, ContentBytes: 20, Err: errors.New("io: read/write on closed pipe")})
	if interrupted.StreamErrors != 1 || interrupted.Err == nil {
		t.Fatalf("流错误未记录: %+v", interrupted)
	}
	if !interrupted.looksTruncated() {
		t.Fatal("流错误 + 有正文 必须判定为截断")
	}
}

// TestAdkRunOutcomeIgnoresEmptyMerge 空 outcome（Chunks/Content/Err/Finish 全空）不计入统计。
func TestAdkRunOutcomeIgnoresEmptyMerge(t *testing.T) {
	var run adkRunOutcome
	run.merge(adkMessageOutcome{})
	if run.Streams != 0 || run.ContentBytes != 0 {
		t.Fatalf("空 outcome 不应计入: %+v", run)
	}
}

// TestAgentTurnTraceFinishReasons 验证 trace 侧记录：空值忽略、取最后一个、错误计数。
func TestAgentTurnTraceFinishReasons(t *testing.T) {
	trace := &AgentTurnTrace{}
	trace.RecordFinishReason("")
	trace.RecordFinishReason("tool_calls")
	trace.RecordFinishReason("stop")
	if got := trace.LastFinishReason(); got != "stop" {
		t.Fatalf("LastFinishReason=%q want stop", got)
	}
	if len(trace.FinishReasons) != 2 {
		t.Fatalf("空 finish_reason 不应入库，实际 %v", trace.FinishReasons)
	}
	trace.RecordStreamError(errors.New("unexpected EOF"))
	if trace.StreamErrors != 1 {
		t.Fatalf("StreamErrors=%d want 1", trace.StreamErrors)
	}
	// nil trace 与 nil error 都必须安全（trace 可能不存在）
	var nilTrace *AgentTurnTrace
	nilTrace.RecordFinishReason("stop")
	nilTrace.RecordStreamError(errors.New("x"))
	if nilTrace.LastFinishReason() != "" {
		t.Fatal("nil trace 应返回空串")
	}
	trace.RecordStreamError(nil)
	if trace.StreamErrors != 1 {
		t.Fatal("nil error 不应计数")
	}
}

// TestProcessAdkMessageStreamReportsInterruption 走完整的流处理函数：
// 首个分片带正文，第二个分片注入非 EOF 错误（模拟 SSE 半截断开）。
// 修复前这里静默 break，正文照常归档为「成功」；修复后必须同时拿到
// 错误、字节数、trace 记录，且已收到的正文不丢。
func TestProcessAdkMessageStreamReportsInterruption(t *testing.T) {
	sr, sw := schema.Pipe[*schema.Message](4)
	sw.Send(&schema.Message{
		Role:         schema.Assistant,
		Content:      "已核验 3 只候选，接下来筛选A型底部止跌",
		ResponseMeta: &schema.ResponseMeta{FinishReason: "tool_calls"},
	}, nil)
	sw.Send(nil, errors.New("unexpected EOF"))
	sw.Close()

	ctx, trace := NewAgentTurnTrace(context.Background(), "测试问题")
	ch := make(chan *schema.Message, 16)
	var full strings.Builder
	out := processAdkMessageStream(ctx, sr, schema.Assistant, "", ch, &full)

	if out.Err == nil {
		t.Fatal("非 EOF 的 Recv 错误必须上报，不能再静默吞掉")
	}
	if out.ContentBytes != len("已核验 3 只候选，接下来筛选A型底部止跌") {
		t.Fatalf("ContentBytes=%d，未按实际接收字节统计", out.ContentBytes)
	}
	if out.FinishReason != "tool_calls" || !out.SawFinish {
		t.Fatalf("中断前的 finish_reason 应保留: %+v", out)
	}
	if trace.StreamErrors != 1 || trace.LastFinishReason() != "tool_calls" {
		t.Fatalf("trace 未记录流错误/finish_reason: errors=%d last=%q",
			trace.StreamErrors, trace.LastFinishReason())
	}
	if full.String() != "已核验 3 只候选，接下来筛选A型底部止跌" {
		t.Fatalf("中断不应丢失已收到的正文: %q", full.String())
	}

	var run adkRunOutcome
	run.merge(out)
	if !run.looksTruncated() || run.truncationReason() == "" {
		t.Fatal("流中断 + 有正文必须判定为截断并给出原因")
	}
}

// TestProcessAdkMessageStreamNormalEOF 正常收尾（io.EOF + finish_reason=stop）不得误判为截断。
func TestProcessAdkMessageStreamNormalEOF(t *testing.T) {
	sr, sw := schema.Pipe[*schema.Message](4)
	sw.Send(&schema.Message{
		Role:         schema.Assistant,
		Content:      "分析完成，结论如下。",
		ResponseMeta: &schema.ResponseMeta{FinishReason: "stop"},
	}, nil)
	sw.Close()

	ctx, trace := NewAgentTurnTrace(context.Background(), "测试问题")
	ch := make(chan *schema.Message, 16)
	var full strings.Builder
	out := processAdkMessageStream(ctx, sr, schema.Assistant, "", ch, &full)

	if out.Err != nil {
		t.Fatalf("io.EOF 是正常结束，不应记为错误: %v", out.Err)
	}
	if !out.SawFinish || out.FinishReason != "stop" {
		t.Fatalf("正常收尾应记录 finish_reason=stop: %+v", out)
	}
	if trace.StreamErrors != 0 {
		t.Fatalf("正常结束不应计入流错误: %d", trace.StreamErrors)
	}

	var run adkRunOutcome
	run.merge(out)
	if run.looksTruncated() {
		t.Fatalf("finish=stop 的正常收尾被误判为截断: %q", run.truncationReason())
	}
}
