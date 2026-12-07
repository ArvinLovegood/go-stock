package agent

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"go-stock/backend/data"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// 手动端到端测试：用本机 go-stock 数据库里保存的 Gemini key 走本地代理，
// 真实调用 Gemini 原生 API，覆盖基础对话、DeepAgents 多 system 场景与工具调用。
//
// 运行方式（key 不写入源码，仅经环境变量注入）：
//
//	GOSTOCK_TEST_GEMINI_KEY=<key> \
//	GOSTOCK_TEST_GEMINI_MODEL=gemini-4-hydrogen \
//	GOSTOCK_TEST_GEMINI_PROXY=http://localhost:10809 \
//	go test ./backend/agent/ -run TestManualGeminiE2E -v -count=1 -timeout 300s
//
// 三个环境变量缺省值分别为：key 必填（否则 Skip）、模型 gemini-4-hydrogen、代理 http://localhost:10809。
func geminiE2EEnv(t *testing.T) (key, modelName, proxy string) {
	t.Helper()
	key = os.Getenv("GOSTOCK_TEST_GEMINI_KEY")
	if key == "" {
		t.Skip("跳过: GOSTOCK_TEST_GEMINI_KEY 未设置")
	}
	modelName = os.Getenv("GOSTOCK_TEST_GEMINI_MODEL")
	if modelName == "" {
		modelName = "gemini-4-hydrogen"
	}
	proxy = os.Getenv("GOSTOCK_TEST_GEMINI_PROXY")
	if proxy == "" {
		proxy = "http://localhost:10809"
	}
	return
}

// geminiE2ERetryDelay 对 503（高负载）/429（免费层 RPM 限流）做有限次等待重试。
// 免费层默认 5 次/分钟，全套测试请求较多，需按错误里给出的 retryDelay 退避。
func geminiE2ERetryDelay(t *testing.T, ctx context.Context, attempt int, err error) {
	t.Helper()
	isRateLimit := strings.Contains(err.Error(), "503") || strings.Contains(err.Error(), "429")
	if !isRateLimit {
		t.Fatalf("Generate failed (attempt %d): %v", attempt, err)
	}
	// 免费层每日配额耗尽（retryDelay 以小时计）无法在测试内等待，直接跳过并说明。
	if strings.Contains(err.Error(), "per day limit exceeded") || strings.Contains(err.Error(), "retryDelay:65") {
		t.Skipf("Gemini 免费层配额已耗尽，跳过真实调用（非代码问题）: %v", err)
	}
	if attempt >= 5 {
		t.Fatalf("Generate failed after %d attempts: %v", attempt, err)
	}
	wait := 12 * time.Second
	t.Logf("限流(503/429)，第 %d 次重试，等待 %v", attempt, wait)
	select {
	case <-ctx.Done():
		t.Fatalf("Generate 超时: %v", ctx.Err())
	case <-time.After(wait):
	}
}

func geminiE2EModel(t *testing.T, ctx context.Context, key, baseURL, modelName, proxy string) model.ToolCallingChatModel {
	t.Helper()
	aiCfg := data.AIConfig{
		Name:        "e2e-gemini",
		BaseUrl:     baseURL,
		ModelName:   modelName,
		ApiKey:      key,
		Temperature: 0.1,
		TimeOut:     90,
		// gemini-4-hydrogen 等思考模型的输出预算会被思考 token 占用，
		// 256 可能全被 thoughts 吃光导致 Content 为空（finishReason=MAX_TOKENS），
		// 验证内容需留足预算。
		MaxTokens:        1024,
		HttpProxy:        proxy,
		HttpProxyEnabled: proxy != "",
		ModelType:        "chat",
	}
	m, err := createChatModel(ctx, aiCfg)
	if err != nil {
		t.Fatalf("createChatModel failed: %v", err)
	}
	return m
}

func geminiGen(t *testing.T, ctx context.Context, m model.ToolCallingChatModel, messages []*schema.Message) string {
	t.Helper()
	var resp *schema.Message
	var err error
	// Gemini 偶发 503（高负载）/429（免费层 RPM 限流），做有限重试避免误判为代码问题。
	for attempt := 1; attempt <= 5; attempt++ {
		resp, err = m.Generate(ctx, messages)
		if err == nil {
			break
		}
		geminiE2ERetryDelay(t, ctx, attempt, err)
	}
	content := strings.TrimSpace(resp.Content)
	if content == "" {
		content = strings.TrimSpace(resp.ReasoningContent)
	}
	if content == "" {
		t.Fatal("Generate returned empty content")
	}
	return content
}

// TestManualGeminiE2E_Basic 验证连通性：原生根地址、旧 OpenAI 兼容预设地址（应被归一化）、
// 用户实际使用的 gemini-4-hydrogen 模型。
func TestManualGeminiE2E_Basic(t *testing.T) {
	key, modelName, proxy := geminiE2EEnv(t)
	cases := []struct {
		name    string
		baseURL string
	}{
		{"原生根地址", "https://generativelanguage.googleapis.com"},
		{"旧预设-OpenAI兼容地址(应自动归一化)", "https://generativelanguage.googleapis.com/v1beta/openai"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			m := geminiE2EModel(t, ctx, key, tc.baseURL, modelName, proxy)
			got := geminiGen(t, ctx, m, []*schema.Message{schema.UserMessage("只回复两个字：成功")})
			t.Logf("baseURL=%s model=%s -> %q", tc.baseURL, modelName, got)
		})
	}
}

// TestManualGeminiE2E_MultiSystem 是本次修复的核心回归测试：
// 复现 DeepAgents 的「内置 Instruction + 业务系统提示 + 用户消息」多 system 场景。
// 对照组用未包装的 eino 原生组件（预期 400），实验组用修复后的包装器（预期成功）。
func TestManualGeminiE2E_MultiSystem(t *testing.T) {
	key, modelName, proxy := geminiE2EEnv(t)
	messages := []*schema.Message{
		schema.SystemMessage("你是一个任务规划助手，请把任务拆解为步骤。"),
		schema.SystemMessage("你是一个股票分析助手，回答需简洁，只回复两个字：成功。"),
		schema.UserMessage("分析 600519 并只回复两个字：成功"),
	}

	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	m := geminiE2EModel(t, ctx, key, "https://generativelanguage.googleapis.com", modelName, proxy)

	// 对照组：直接取包装器底层的 eino 原生组件，验证修复前确实会 400。
	wrapped, ok := m.(*geminiSystemMessageNormalizer)
	if !ok {
		t.Fatalf("期望 Gemini 包装器，实际 %T（provider 路由可能异常）", m)
	}
	t.Run("对照组-原生组件多system预期400", func(t *testing.T) {
		_, err := wrapped.ToolCallingChatModel.Generate(ctx, messages)
		if err == nil {
			t.Log("原生组件未报错（该 Gemini 版本可能已宽松），不影响修复有效性验证")
			return
		}
		if strings.Contains(err.Error(), "system") || strings.Contains(err.Error(), "400") {
			t.Logf("已复现修复前报错: %v", err)
		} else {
			t.Logf("原生组件返回其它错误: %v", err)
		}
	})

	// 实验组：修复后的包装器应正常返回。
	t.Run("修复后-包装器多system预期成功", func(t *testing.T) {
		got := geminiGen(t, ctx, wrapped, messages)
		t.Logf("model=%s multi-system -> %q", modelName, got)
	})

	// 多轮历史：system 散落在 user/assistant 之间，也应被规整。
	t.Run("多轮历史-system散落中间", func(t *testing.T) {
		msgs := []*schema.Message{
			schema.UserMessage("我叫小参谋，请记住。"),
			schema.AssistantMessage("好的，小参谋。", nil),
			schema.SystemMessage("用户昵称是小参谋。回答时只回复两个字：成功。"),
			schema.UserMessage("我叫什么？只回复两个字：成功"),
		}
		got := geminiGen(t, ctx, wrapped, msgs)
		t.Logf("model=%s scattered-system -> %q", modelName, got)
	})
}

// simpleWeatherTool 供工具调用测试使用。
func simpleWeatherTool() *schema.ToolInfo {
	return &schema.ToolInfo{
		Name: "get_weather",
		Desc: "查询指定城市的天气",
		ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
			"city": {Type: schema.String, Desc: "城市名", Required: true},
		}),
	}
}

// TestManualGeminiE2E_WithTools 验证包装器不破坏 ToolCallingChatModel 的工具能力：
// WithTools 后仍带 system 规整，且模型能返回合法 tool call。
func TestManualGeminiE2E_WithTools(t *testing.T) {
	key, modelName, proxy := geminiE2EEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	base := geminiE2EModel(t, ctx, key, "https://generativelanguage.googleapis.com", modelName, proxy)

	withTools, err := base.WithTools([]*schema.ToolInfo{simpleWeatherTool()})
	if err != nil {
		t.Fatalf("WithTools failed: %v", err)
	}
	if _, ok := withTools.(*geminiSystemMessageNormalizer); !ok {
		t.Fatalf("WithTools 后丢失包装器，实际 %T", withTools)
	}

	messages := []*schema.Message{
		schema.SystemMessage("你是股票助手。需要天气时必须调用 get_weather 工具。"),
		schema.SystemMessage("回答简洁。"),
		schema.UserMessage("北京天气怎么样？请调用工具查询。"),
	}
	var resp *schema.Message
	for attempt := 1; attempt <= 5; attempt++ {
		resp, err = withTools.Generate(ctx, messages)
		if err == nil {
			break
		}
		geminiE2ERetryDelay(t, ctx, attempt, err)
	}
	if len(resp.ToolCalls) == 0 {
		t.Fatalf("期望模型返回工具调用，实际 content=%q reasoning=%q", resp.Content, resp.ReasoningContent)
	}
	call := resp.ToolCalls[0]
	if call.Function.Name != "get_weather" || !strings.Contains(call.Function.Arguments, "北京") {
		t.Fatalf("工具调用不正确: name=%s args=%s", call.Function.Name, call.Function.Arguments)
	}
	t.Logf("model=%s tool call -> name=%s args=%s", modelName, call.Function.Name, call.Function.Arguments)
}

// TestManualGeminiE2E_DuplicateTools 验证重名工具修复：
// 多台 MCP server 暴露同名工具（如 search 同时来自 BiRun 与 websearch-mcp）时，
// 裸 eino 组件会触发 400 "Duplicate function declaration found"，包装器去重后应正常。
func TestManualGeminiE2E_DuplicateTools(t *testing.T) {
	key, modelName, proxy := geminiE2EEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Second)
	defer cancel()
	base := geminiE2EModel(t, ctx, key, "https://generativelanguage.googleapis.com", modelName, proxy)

	dupTools := []*schema.ToolInfo{
		{
			Name:        "search",
			Desc:        "来自 BiRun 的搜索",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{"q": {Type: schema.String, Desc: "关键词"}}),
		},
		{
			Name:        "search",
			Desc:        "来自 websearch-mcp 的搜索",
			ParamsOneOf: schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{"q": {Type: schema.String, Desc: "关键词"}}),
		},
	}

	// 对照组：裸 eino 组件直接绑两个同名工具，真实 API 应返回 400 duplicate。
	wrapped, ok := base.(*geminiSystemMessageNormalizer)
	if !ok {
		t.Fatalf("期望 Gemini 包装器，实际 %T", base)
	}
	raw, err := wrapped.ToolCallingChatModel.WithTools(dupTools)
	if err != nil {
		t.Fatalf("裸组件 WithTools failed: %v", err)
	}
	_, rawErr := raw.Generate(ctx, []*schema.Message{schema.UserMessage("hi")})
	if rawErr == nil {
		t.Log("裸组件未报重复工具错误（该模型版本可能宽松），不影响修复验证")
	} else if strings.Contains(rawErr.Error(), "Duplicate") || strings.Contains(rawErr.Error(), "duplicate") {
		t.Logf("已复现修复前报错: %v", rawErr)
	} else {
		t.Logf("裸组件返回其它错误: %v", rawErr)
	}

	// 实验组：包装器按名去重后应正常返回。
	fixed, err := base.WithTools(dupTools)
	if err != nil {
		t.Fatalf("包装器 WithTools failed: %v", err)
	}
	got := geminiGen(t, ctx, fixed, []*schema.Message{schema.UserMessage("只回复两个字：成功")})
	t.Logf("model=%s duplicate-tools -> %q", modelName, got)
}
