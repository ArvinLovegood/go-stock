package localapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"go-stock/backend/data/assistant"
	"go-stock/backend/db"
	"go-stock/backend/models"
)

var testDBOnce struct {
	sync.Once
	err error
}

// ensureTestDB 为管理类测试准备一个临时 SQLite 库。
// 只有涉及模板/技能的用例才会触发，避免给纯 HTTP 用例增加启动开销。
func ensureTestDB(t *testing.T) {
	t.Helper()
	testDBOnce.Do(func() {
		dir, err := os.MkdirTemp("", "go-stock-localapi-test-")
		if err != nil {
			testDBOnce.err = err
			return
		}
		db.Init(filepath.ToSlash(filepath.Join(dir, "stock.db")))
		// 生产环境由根包 AutoMigrate 建这几张表，测试里需要显式补上。
		if err := db.Dao.AutoMigrate(&models.PromptTemplate{}, &models.Skill{}, &models.AIResponseResult{}, &models.AiRecommendStocks{}); err != nil {
			testDBOnce.err = err
			return
		}
	})
	if testDBOnce.err != nil {
		t.Fatalf("init test db: %v", testDBOnce.err)
	}
	if db.Dao == nil {
		t.Fatal("db.Dao is nil")
	}
}

func dataOf(t *testing.T, payload map[string]any) map[string]any {
	t.Helper()
	data, ok := payload["data"].(map[string]any)
	if !ok {
		t.Fatalf("payload has no data object: %#v", payload)
	}
	return data
}

func intOf(t *testing.T, m map[string]any, key string) int {
	t.Helper()
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	t.Fatalf("field %q is not a number: %#v", key, m[key])
	return 0
}

func toolNames(t *testing.T, payload map[string]any) map[string]bool {
	t.Helper()
	raw, ok := payload["data"].([]any)
	if !ok {
		t.Fatalf("payload has no data array: %#v", payload)
	}
	out := make(map[string]bool, len(raw))
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if name, _ := m["name"].(string); name != "" {
			out[name] = true
		}
	}
	return out
}

// 写工具默认必须不可用：连上连接器不等于获得改 AI 行为的授权。
func TestWriteToolsDisabledByDefault(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServer(t)

	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"name":"默认不可写","content":"x"}`, testToken)
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("status = %d, want 403", resp.StatusCode)
	}
	errObj, _ := payload["error"].(map[string]any)
	if errObj["code"] != "write_disabled" {
		t.Fatalf("error code = %#v, want write_disabled", errObj["code"])
	}

	_, payload = doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", testToken)
	names := toolNames(t, payload)
	if names["prompt_template_save"] || names["skill_create"] {
		t.Fatalf("write tools must not be listed by default: %#v", names)
	}
	if !names["prompt_templates_list"] || !names["skills_list"] {
		t.Fatalf("management read tools should stay available: %#v", names)
	}

	_, payload = doRequest(t, ts, http.MethodGet, "/api/v1/meta", "", testToken)
	meta := dataOf(t, payload)
	if meta["writeEnabled"] != false {
		t.Fatalf("writeEnabled = %#v, want false", meta["writeEnabled"])
	}
	disabled, _ := meta["disabledWriteTools"].([]any)
	if len(disabled) == 0 {
		t.Fatalf("disabledWriteTools should hint at available write tools: %#v", meta)
	}

	_, health := doRequest(t, ts, http.MethodGet, "/health", "", "")
	if health["writeEnabled"] != false || health["readOnly"] != true {
		t.Fatalf("health should report read-only: %#v", health)
	}
}

func TestPromptTemplateLifecycle(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServerWithOptions(t, true)

	// 新建
	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"name":"单测模板","content":"第一版","type":"模型系统Prompt"}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d, body = %#v", resp.StatusCode, payload)
	}
	created := dataOf(t, payload)
	id := intOf(t, created, "id")
	if id <= 0 {
		t.Fatalf("created id = %d", id)
	}
	if v := intOf(t, created, "version"); v != 1 {
		t.Fatalf("initial version = %d, want 1", v)
	}

	// 列表能看到，且只返回摘要不返回全文
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_templates_list",
		`{"name":"单测模板"}`, testToken)
	list := dataOf(t, payload)
	items, _ := list["items"].([]any)
	if len(items) == 0 {
		t.Fatalf("template not listed: %#v", list)
	}
	first, _ := items[0].(map[string]any)
	if _, hasFull := first["content"]; hasFull {
		t.Fatalf("list should not return full content: %#v", first)
	}
	if first["contentPreview"] != "第一版" {
		t.Fatalf("contentPreview = %#v", first["contentPreview"])
	}

	// 内容不变 → 版本不变
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"id":`+strconv.Itoa(id)+`,"content":"第一版"}`, testToken)
	if v := intOf(t, dataOf(t, payload), "version"); v != 1 {
		t.Fatalf("version changed without content change: %d", v)
	}

	// 内容变化 → 版本自增
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"id":`+strconv.Itoa(id)+`,"content":"第二版"}`, testToken)
	updated := dataOf(t, payload)
	if v := intOf(t, updated, "version"); v != 2 {
		t.Fatalf("version = %d, want 2", v)
	}
	if updated["content"] != "第二版" {
		t.Fatalf("content = %#v", updated["content"])
	}

	// 只改名称不应清空正文
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"id":`+strconv.Itoa(id)+`,"name":"单测模板改名"}`, testToken)
	renamed := dataOf(t, payload)
	if renamed["content"] != "第二版" {
		t.Fatalf("content lost after rename: %#v", renamed["content"])
	}
	if renamed["name"] != "单测模板改名" {
		t.Fatalf("name = %#v", renamed["name"])
	}

	// 读取详情
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_get",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)
	got := dataOf(t, payload)
	if got["content"] != "第二版" || intOf(t, got, "version") != 2 {
		t.Fatalf("get payload = %#v", got)
	}

	// 删除后再读 → 404
	resp, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_delete",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("delete status = %d, body = %#v", resp.StatusCode, payload)
	}
	resp, _ = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_get",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, want 404", resp.StatusCode)
	}
}

func TestSkillCrudKeepsUntouchedFields(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServerWithOptions(t, true)

	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/skill_create",
		`{"name":"单测技能A","description":"描述A","category":"测试","system_prompt":"你是助手","trigger_keywords":"光模块,CPO","sort_order":7}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("create status = %d, body = %#v", resp.StatusCode, payload)
	}
	created := dataOf(t, payload)
	id := intOf(t, created, "id")
	if id <= 0 {
		t.Fatalf("created id = %d", id)
	}
	if created["enable"] != true {
		t.Fatalf("enable default = %#v, want true", created["enable"])
	}

	// 只改名称：其余字段必须保留（SkillApi.Update 是整行覆盖，这里验的是工具层的合并逻辑）
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/skill_update",
		`{"id":`+strconv.Itoa(id)+`,"name":"单测技能B"}`, testToken)
	updated := dataOf(t, payload)
	if updated["name"] != "单测技能B" {
		t.Fatalf("name = %#v", updated["name"])
	}
	if updated["description"] != "描述A" || updated["triggerKeywords"] != "光模块,CPO" || updated["systemPrompt"] != "你是助手" {
		t.Fatalf("untouched fields were cleared: %#v", updated)
	}
	if intOf(t, updated, "sortOrder") != 7 {
		t.Fatalf("sortOrder = %#v", updated["sortOrder"])
	}

	// 禁用后按 enable=false 能筛到
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/skill_set_enabled",
		`{"id":`+strconv.Itoa(id)+`,"enable":false}`, testToken)
	if dataOf(t, payload)["enable"] != false {
		t.Fatalf("enable = %#v", dataOf(t, payload)["enable"])
	}
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/skills_list",
		`{"name":"单测技能B","enable":false}`, testToken)
	list := dataOf(t, payload)
	if intOf(t, list, "total") < 1 {
		t.Fatalf("disabled skill not found by enable=false filter: %#v", list)
	}

	// 删除后读取 404
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/skill_delete",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)
	if dataOf(t, payload)["deleted"] != true {
		t.Fatalf("delete payload = %#v", payload)
	}
	resp, _ = doRequest(t, ts, http.MethodPost, "/api/v1/tools/skill_get",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("get after delete status = %d, want 404", resp.StatusCode)
	}
}

// 模板写操作必须触发缓存失效钩子，否则 AI 会在 TTL 内继续用旧提示词。
func TestPromptTemplateMutationsFireCacheHook(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServerWithOptions(t, true)

	var mu sync.Mutex
	var notified []int
	assistant.OnPromptTemplateChanged = func(id int) {
		mu.Lock()
		notified = append(notified, id)
		mu.Unlock()
	}
	t.Cleanup(func() { assistant.OnPromptTemplateChanged = nil })

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"name":"钩子测试","content":"v1"}`, testToken)
	id := intOf(t, dataOf(t, payload), "id")
	doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"id":`+strconv.Itoa(id)+`,"content":"v2"}`, testToken)
	doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_delete",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)

	mu.Lock()
	defer mu.Unlock()
	if len(notified) != 3 {
		t.Fatalf("hook fired %d times, want 3: %v", len(notified), notified)
	}
	for _, got := range notified {
		if got != id {
			t.Fatalf("hook id = %d, want %d", got, id)
		}
	}
}

// 正文必须原样保存：提示词的首尾换行/缩进被 trim 掉会污染后续 diff。
func TestPromptContentKeepsWhitespace(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServerWithOptions(t, true)

	raw := "  第一段\\n第二段\\n"
	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"name":"空白保留","content":"`+raw+`"}`, testToken)
	id := intOf(t, dataOf(t, payload), "id")

	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_get",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)
	got, _ := dataOf(t, payload)["content"].(string)
	if got != "  第一段\n第二段\n" {
		t.Fatalf("content = %q, want whitespace preserved", got)
	}
}

// 非法 ID 必须报错，不能被夹取成 1 后误删/误改 1 号记录。
func TestInvalidIDIsRejectedNotClamped(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServerWithOptions(t, true)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"name":"误删保护","content":"保留"}`, testToken)
	id := intOf(t, dataOf(t, payload), "id")

	for _, bad := range []string{`{"id":-5}`, `{"id":0}`, `{"id":"abc"}`} {
		resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_delete", bad, testToken)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("delete %s status = %d, want 400 (body %#v)", bad, resp.StatusCode, payload)
		}
	}

	resp, _ := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_get",
		`{"id":`+strconv.Itoa(id)+`}`, testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("record was touched by invalid id: status = %d", resp.StatusCode)
	}
}

// 端到端验证开关链路：环境变量 → Server.allowWrite → 状态文件 → HTTP 可见性。
func TestStartWithWriteEnabled(t *testing.T) {
	ensureTestDB(t)
	t.Setenv(envEnabled, "on")
	t.Setenv(envAddr, "127.0.0.1:0")
	t.Setenv(envWrite, "1")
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
	if st.ReadOnly || !st.WriteEnabled {
		t.Fatalf("state file should mark write enabled: %#v", st)
	}

	req, _ := http.NewRequest(http.MethodGet, "http://"+s.Addr()+"/api/v1/tools", nil)
	req.Header.Set("Authorization", "Bearer "+s.Token())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("list tools: %v", err)
	}
	defer resp.Body.Close()
	var payload struct {
		WriteEnabled bool             `json:"writeEnabled"`
		Data         []map[string]any `json:"data"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode tools: %v", err)
	}
	if !payload.WriteEnabled {
		t.Fatal("tools response should report writeEnabled=true")
	}
	var found bool
	for _, tool := range payload.Data {
		if tool["name"] == "prompt_template_save" {
			found = true
			if tool["mutating"] != true {
				t.Fatalf("write tool should be marked mutating: %#v", tool)
			}
		}
	}
	if !found {
		t.Fatalf("write tool missing when enabled: %#v", payload.Data)
	}
}

// 便捷 GET 端点与工具注册表必须指向同一份数据。
func TestManagementConvenienceEndpoints(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServerWithOptions(t, true)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/prompt_template_save",
		`{"name":"便捷端点模板","content":"正文"}`, testToken)
	id := intOf(t, dataOf(t, payload), "id")

	resp, payload := doRequest(t, ts, http.MethodGet, "/api/v1/prompts/"+strconv.Itoa(id), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/prompts/{id} status = %d, body = %#v", resp.StatusCode, payload)
	}
	if dataOf(t, payload)["content"] != "正文" {
		t.Fatalf("convenience get payload = %#v", payload)
	}

	resp, payload = doRequest(t, ts, http.MethodGet, "/api/v1/prompts?name="+url.QueryEscape("便捷端点模板"), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/prompts status = %d", resp.StatusCode)
	}
	if intOf(t, dataOf(t, payload), "total") < 1 {
		t.Fatalf("list payload = %#v", payload)
	}

	resp, payload = doRequest(t, ts, http.MethodGet, "/api/v1/skills?enable=false", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/v1/skills status = %d, body = %#v", resp.StatusCode, payload)
	}
}

// 写工具在 MCP 侧也应随开关出现/消失，而不是"列出来但调用失败"。
func TestMCPWriteToolsFollowSwitch(t *testing.T) {
	ensureTestDB(t)

	listNames := func(t *testing.T, allowWrite bool) map[string]bool {
		t.Helper()
		_, ts := newTestServerWithOptions(t, allowWrite)
		cli := newMCPClient(t, ts.URL+"/mcp", map[string]string{"Authorization": "Bearer " + testToken})
		initialize(t, cli)
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		res, err := cli.ListTools(ctx, mcp.ListToolsRequest{})
		if err != nil {
			t.Fatalf("list tools: %v", err)
		}
		out := make(map[string]bool, len(res.Tools))
		for _, tool := range res.Tools {
			out[tool.Name] = true
		}
		return out
	}

	off := listNames(t, false)
	if off["prompt_template_save"] || off["skill_create"] {
		t.Fatalf("write tools should be hidden when disabled: %#v", off)
	}
	if !off["prompt_templates_list"] {
		t.Fatalf("read tool missing in MCP list: %#v", off)
	}

	on := listNames(t, true)
	if !on["prompt_template_save"] || !on["skill_update"] {
		t.Fatalf("write tools should appear when enabled: %#v", on)
	}
}
