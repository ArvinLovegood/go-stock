package localapi

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const testToken = "test-token-0123456789"

func newTestServer(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	return newTestServerWithOptions(t, false)
}

// newTestServerWithOptions 组装一个接近真实启动形态的服务：
// 数据/管理读工具常驻，管理写工具按 allowWrite 决定是否可调用。
func newTestServerWithOptions(t *testing.T, allowWrite bool) (*Server, *httptest.Server) {
	t.Helper()
	reg := NewRegistry()
	reg.Add(&Tool{
		Name:        "echo",
		Title:       "回显",
		Description: "测试用只读工具",
		Schema:      objectSchema(map[string]any{"text": propString("要回显的文本")}, "text"),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			text := argString(args, "text")
			if text == "" {
				return nil, badRequestf("text 不能为空")
			}
			return map[string]any{"echo": text}, nil
		},
	})
	for _, tool := range managementReadTools() {
		reg.Add(tool)
	}
	for _, tool := range reportReadTools() {
		reg.Add(tool)
	}
	for _, tool := range recommendationReadTools() {
		reg.Add(tool)
	}
	writeReg := NewRegistry()
	for _, tool := range managementWriteTools() {
		writeReg.Add(tool)
	}

	s := &Server{
		registry:      reg,
		writeRegistry: writeReg,
		version:       "test-version",
		token:         testToken,
		statePath:     filepath.Join(t.TempDir(), "local-api.json"),
		addr:          "127.0.0.1:0",
		startedAt:     time.Now(),
		sem:           make(chan struct{}, 4),
	}
	s.SetWriteEnabled(allowWrite)
	ts := httptest.NewServer(s.middleware(s.routes()))
	t.Cleanup(ts.Close)
	return s, ts
}

func doRequest(t *testing.T, ts *httptest.Server, method, path, body, token string) (*http.Response, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	payload := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &payload)
	}
	return resp, payload
}

func TestHealthNeedsNoToken(t *testing.T) {
	_, ts := newTestServer(t)
	resp, payload := doRequest(t, ts, http.MethodGet, "/health", "", "")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if payload["status"] != "ok" || payload["readOnly"] != true {
		t.Fatalf("unexpected health payload: %#v", payload)
	}
}

func TestAPIRoutesRequireToken(t *testing.T) {
	_, ts := newTestServer(t)
	resp, _ := doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401", resp.StatusCode)
	}
	if got := resp.Header.Get("WWW-Authenticate"); !strings.Contains(got, "Bearer") {
		t.Fatalf("WWW-Authenticate = %q, want Bearer challenge", got)
	}
}

func TestXAPIKeyIsAccepted(t *testing.T) {
	_, ts := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/tools", nil)
	req.Header.Set("X-API-Key", testToken)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
}

func TestQueryTokenRejected(t *testing.T) {
	_, ts := newTestServer(t)
	resp, _ := doRequest(t, ts, http.MethodGet, "/api/v1/tools?token="+testToken, "", "")
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (query token must not be accepted)", resp.StatusCode)
	}
}

func TestToolCallEcho(t *testing.T) {
	_, ts := newTestServer(t)
	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/echo", `{"text":"你好"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %#v", resp.StatusCode, payload)
	}
	data, _ := payload["data"].(map[string]any)
	if data["echo"] != "你好" {
		t.Fatalf("data = %#v, want echo=你好", payload)
	}
}

func TestToolCallAcceptsArgumentsWrapper(t *testing.T) {
	_, ts := newTestServer(t)
	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/echo", `{"arguments":{"text":"wrapped"}}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %#v", resp.StatusCode, payload)
	}
	data, _ := payload["data"].(map[string]any)
	if data["echo"] != "wrapped" {
		t.Fatalf("data = %#v, want echo=wrapped", payload)
	}
}

func TestBadRequestMapsTo400(t *testing.T) {
	_, ts := newTestServer(t)
	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/echo", `{}`, testToken)
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", resp.StatusCode)
	}
	errObj, _ := payload["error"].(map[string]any)
	if errObj["code"] != "bad_request" {
		t.Fatalf("error = %#v, want code=bad_request", payload)
	}
}

func TestUnknownToolMapsTo404(t *testing.T) {
	_, ts := newTestServer(t)
	resp, _ := doRequest(t, ts, http.MethodPost, "/api/v1/tools/nope", `{}`, testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
}

func TestWriteMethodsRejected(t *testing.T) {
	_, ts := newTestServer(t)
	resp, _ := doRequest(t, ts, http.MethodPut, "/api/v1/tools/echo", `{"text":"x"}`, testToken)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("PUT status = %d, want 405", resp.StatusCode)
	}
	resp, _ = doRequest(t, ts, http.MethodDelete, "/api/v1/tools/echo", "", testToken)
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE status = %d, want 405", resp.StatusCode)
	}
}

func TestNonLoopbackHostRejected(t *testing.T) {
	_, ts := newTestServer(t)
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/v1/tools", nil)
	req.Host = "evil.example.com"
	req.Header.Set("Authorization", "Bearer "+testToken)
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
}

func TestNonLoopbackRemoteRejected(t *testing.T) {
	s, _ := newTestServer(t)
	// 客户端请求的 RemoteAddr 由 Transport 覆盖，这里直接调用处理器以模拟外部来源。
	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1/api/v1/tools", nil)
	req.RemoteAddr = "203.0.113.9:5000"
	req.Host = "127.0.0.1"
	req.Header.Set("Authorization", "Bearer "+testToken)
	rec := httptest.NewRecorder()
	s.middleware(s.routes()).ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", rec.Code)
	}
}

func TestBodyTooLarge(t *testing.T) {
	_, ts := newTestServer(t)
	huge := `{"text":"` + strings.Repeat("a", maxBodyBytes+16) + `"}`
	resp, _ := doRequest(t, ts, http.MethodPost, "/api/v1/tools/echo", huge, testToken)
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want 413", resp.StatusCode)
	}
}

func TestConcurrencyLimitReturns429(t *testing.T) {
	s, ts := newTestServer(t)
	for i := 0; i < cap(s.sem); i++ {
		s.sem <- struct{}{}
	}
	defer func() {
		for i := 0; i < cap(s.sem); i++ {
			<-s.sem
		}
	}()
	resp, _ := doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", testToken)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", resp.StatusCode)
	}
}

func TestStartWritesStateFile(t *testing.T) {
	t.Setenv(envEnabled, "on")
	t.Setenv(envAddr, "127.0.0.1:0")
	// 显式固定写入开关，避免开发机上的环境变量影响断言。
	t.Setenv(envWrite, "0")
	statePath := filepath.Join(t.TempDir(), "local-api.json")

	s, err := start("test-version", statePath)
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if s == nil {
		t.Fatal("server is nil")
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = s.Stop(ctx)
	}()

	raw, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatalf("read state file: %v", err)
	}
	var st stateFile
	if err := json.Unmarshal(raw, &st); err != nil {
		t.Fatalf("parse state file: %v", err)
	}
	if st.Token == "" || !st.ReadOnly || st.Addr != s.Addr() {
		t.Fatalf("unexpected state file: %#v", st)
	}
	if st.MCPURL != "http://"+s.Addr()+"/mcp" {
		t.Fatalf("mcpUrl = %q", st.MCPURL)
	}
	if s.httpSrv.ReadTimeout != 0 || s.httpSrv.WriteTimeout != 0 {
		t.Fatalf("streaming timeouts = read %s write %s, want 0", s.httpSrv.ReadTimeout, s.httpSrv.WriteTimeout)
	}
	if s.httpSrv.IdleTimeout != localAPIIdleTimeout {
		t.Fatalf("IdleTimeout = %s, want %s", s.httpSrv.IdleTimeout, localAPIIdleTimeout)
	}

	resp, err := http.Get("http://" + s.Addr() + "/health")
	if err != nil {
		t.Fatalf("health request: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d", resp.StatusCode)
	}
}

func TestListenWithFallbackMovesToNextPort(t *testing.T) {
	blocker, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen blocker: %v", err)
	}
	defer blocker.Close()

	ln, actual, err := listenWithFallback(blocker.Addr().String(), 3)
	if err != nil {
		t.Fatalf("listenWithFallback: %v", err)
	}
	defer ln.Close()
	if actual == blocker.Addr().String() {
		t.Fatalf("expected fallback port, got %s", actual)
	}
}
