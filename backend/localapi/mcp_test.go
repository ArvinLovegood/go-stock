package localapi

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

func newMCPClient(t *testing.T, url string, headers map[string]string) *client.Client {
	t.Helper()
	var opts []transport.StreamableHTTPCOption
	if len(headers) > 0 {
		opts = append(opts, transport.WithHTTPHeaders(headers))
	}
	cli, err := client.NewStreamableHttpClient(url, opts...)
	if err != nil {
		t.Fatalf("new mcp client: %v", err)
	}
	t.Cleanup(func() { _ = cli.Close() })
	return cli
}

func initialize(t *testing.T, cli *client.Client) *mcp.InitializeResult {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req := mcp.InitializeRequest{}
	req.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = mcp.Implementation{Name: "localapi-test", Version: "1.0.0"}
	res, err := cli.Initialize(ctx, req)
	if err != nil {
		t.Fatalf("initialize: %v", err)
	}
	return res
}

func TestMCPInitializeListAndCall(t *testing.T) {
	_, ts := newTestServer(t)
	cli := newMCPClient(t, ts.URL+"/mcp", map[string]string{"Authorization": "Bearer " + testToken})

	init := initialize(t, cli)
	if init.ServerInfo.Name != "go-stock" {
		t.Fatalf("serverInfo.name = %q, want go-stock", init.ServerInfo.Name)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	tools, err := cli.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	var found bool
	for _, tool := range tools.Tools {
		if tool.Name == "echo" {
			found = true
			if tool.InputSchema.Type != "object" {
				t.Fatalf("echo schema type = %q", tool.InputSchema.Type)
			}
			if _, ok := tool.InputSchema.Properties["text"]; !ok {
				t.Fatalf("echo schema missing text property: %#v", tool.InputSchema.Properties)
			}
		}
	}
	if !found {
		t.Fatalf("echo tool not listed: %#v", tools.Tools)
	}

	res, err := cli.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{
		Name:      "echo",
		Arguments: map[string]any{"text": "你好"},
	}})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}
	if res.IsError || len(res.Content) == 0 {
		t.Fatalf("unexpected tool result: %#v", res)
	}
	text, ok := res.Content[0].(mcp.TextContent)
	if !ok {
		t.Fatalf("content type = %T", res.Content[0])
	}
	if !strings.Contains(text.Text, "你好") {
		t.Fatalf("tool output = %q, want contains 你好", text.Text)
	}
}

// MCP 的工具表是启动时注册的快照，运行期切换写权限必须同步增删。
// 这里用同一个已建立的会话验证：切换后 tools/list 立即反映，不需要重连。
func TestMCPWriteToolsFollowRuntimeSwitch(t *testing.T) {
	s, ts := newTestServerWithOptions(t, false)
	cli := newMCPClient(t, ts.URL+"/mcp", map[string]string{"Authorization": "Bearer " + testToken})
	initialize(t, cli)

	listNames := func() map[string]bool {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := cli.ListTools(ctx, mcp.ListToolsRequest{})
		if err != nil {
			t.Fatalf("list tools: %v", err)
		}
		names := make(map[string]bool, len(res.Tools))
		for _, tool := range res.Tools {
			names[tool.Name] = true
		}
		return names
	}

	names := listNames()
	if !names["echo"] {
		t.Fatalf("只读工具 echo 缺失: %#v", names)
	}
	if names["skill_create"] {
		t.Fatalf("只读模式下写工具不应出现在 tools/list: %#v", names)
	}

	s.SetWriteEnabled(true)
	names = listNames()
	if !names["skill_create"] {
		t.Fatalf("开启写权限后 MCP 仍看不到写工具: %#v", names)
	}

	s.SetWriteEnabled(false)
	names = listNames()
	if names["skill_create"] {
		t.Fatalf("关闭写权限后 MCP 仍能看到写工具: %#v", names)
	}
}

func TestMCPRequiresToken(t *testing.T) {
	_, ts := newTestServer(t)
	cli := newMCPClient(t, ts.URL+"/mcp", nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	req := mcp.InitializeRequest{}
	req.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	req.Params.ClientInfo = mcp.Implementation{Name: "localapi-test", Version: "1.0.0"}
	if _, err := cli.Initialize(ctx, req); err == nil {
		t.Fatal("expected initialize to fail without token")
	}
}

func TestMCPToolBusinessErrorIsReturnedAsResult(t *testing.T) {
	_, ts := newTestServer(t)
	cli := newMCPClient(t, ts.URL+"/mcp", map[string]string{"X-API-Key": testToken})
	initialize(t, cli)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := cli.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "echo", Arguments: map[string]any{}}})
	if err != nil {
		t.Fatalf("call tool: %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected isError result, got %#v", res)
	}
}

// 报告查询是第三方最常用的能力，必须在 MCP 通道上真正可用，
// 而不只是出现在 REST 的工具表里。
func TestMCPReportsListAndLatest(t *testing.T) {
	ids := seedReports(t)
	_, ts := newTestServer(t)
	cli := newMCPClient(t, ts.URL+"/mcp", map[string]string{"Authorization": "Bearer " + testToken})
	initialize(t, cli)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	tools, err := cli.ListTools(ctx, mcp.ListToolsRequest{})
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	listed := map[string]bool{}
	for _, tool := range tools.Tools {
		listed[tool.Name] = true
	}
	for _, want := range []string{"ai_reports_list", "ai_report_get", "ai_report_latest"} {
		if !listed[want] {
			t.Fatalf("MCP 未暴露 %q: %#v", want, listed)
		}
	}

	// latest：按股票代码取最近一篇。
	res, err := cli.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{
		Name:      "ai_report_latest",
		Arguments: map[string]any{"stock_code": "600519"},
	}})
	if err != nil {
		t.Fatalf("call latest: %v", err)
	}
	if res.IsError {
		t.Fatalf("latest returned error: %#v", res.Content)
	}
	text := toolResultText(t, res)
	if !strings.Contains(text, "茅台正文-新") {
		t.Fatalf("latest content missing: %s", text)
	}

	// list：默认不带正文，但要有 contentLength。
	res, err = cli.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{
		Name:      "ai_reports_list",
		Arguments: map[string]any{"stock_code": "600519"},
	}})
	if err != nil {
		t.Fatalf("call list: %v", err)
	}
	text = toolResultText(t, res)
	if strings.Contains(text, "茅台正文-新") {
		t.Fatalf("list must not leak content by default: %s", text)
	}
	if !strings.Contains(text, "contentLength") {
		t.Fatalf("list should report contentLength: %s", text)
	}

	// get：按 ID 取全文。
	res, err = cli.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{
		Name:      "ai_report_get",
		Arguments: map[string]any{"id": ids["茅台估值分析"]},
	}})
	if err != nil {
		t.Fatalf("call get: %v", err)
	}
	if !strings.Contains(toolResultText(t, res), "茅台正文-新") {
		t.Fatalf("get content missing: %s", toolResultText(t, res))
	}

	// 不存在的 ID 必须是 isError，让模型能看到原因。
	res, err = cli.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{
		Name:      "ai_report_get",
		Arguments: map[string]any{"id": 99999999},
	}})
	if err != nil {
		t.Fatalf("call get missing: %v", err)
	}
	if !res.IsError {
		t.Fatalf("missing report should be isError, got %#v", res.Content)
	}
}

// 并发名额占满时，MCP 仍要走 JSON-RPC：初始化成功，工具调用返回 isError。
// 若被中间件打成普通 429，客户端会当成传输层断开并整段重连。
func TestMCPBusyReturnsToolErrorNotTransportFailure(t *testing.T) {
	s, ts := newTestServer(t)
	for i := 0; i < cap(s.sem); i++ {
		s.sem <- struct{}{}
	}
	t.Cleanup(func() {
		for i := 0; i < cap(s.sem); i++ {
			<-s.sem
		}
	})

	cli := newMCPClient(t, ts.URL+"/mcp", map[string]string{"Authorization": "Bearer " + testToken})
	initialize(t, cli)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	res, err := cli.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{
		Name:      "echo",
		Arguments: map[string]any{"text": "busy"},
	}})
	if err != nil {
		t.Fatalf("call tool transport error (client would reconnect): %v", err)
	}
	if !res.IsError {
		t.Fatalf("expected isError, got %#v", res)
	}
	if !strings.Contains(toolResultText(t, res), "并发") {
		t.Fatalf("error text = %q", toolResultText(t, res))
	}
}

// 监听流必须在没有业务消息时也持续有心跳，否则客户端的空闲超时会拆掉连接。
func TestMCPListeningHeartbeat(t *testing.T) {
	prev := mcpHeartbeatInterval
	mcpHeartbeatInterval = 200 * time.Millisecond
	t.Cleanup(func() { mcpHeartbeatInterval = prev })

	_, ts := newTestServer(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/mcp", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.Header.Set("Authorization", "Bearer "+testToken)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("GET /mcp: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("status = %d, body = %s", resp.StatusCode, body)
	}

	buf := make([]byte, 0, 1024)
	tmp := make([]byte, 512)
	for !strings.Contains(string(buf), `"method":"ping"`) {
		n, err := resp.Body.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if strings.Contains(string(buf), `"method":"ping"`) {
			break
		}
		if err != nil {
			t.Fatalf("SSE ended before heartbeat: %v body=%s", err, buf)
		}
	}
}

// toolResultText 取出 MCP 结果里的第一段文本。
func toolResultText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	for _, c := range res.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			return tc.Text
		}
	}
	t.Fatalf("no text content in result: %#v", res.Content)
	return ""
}
