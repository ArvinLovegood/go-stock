package localapi

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/models"
)

// seedRecommendations 写入一组可控的推荐记录，返回 股票名称 → 记录 ID。
// 两份提示词刻意写成长文本，用来验证列表/详情默认不泄漏正文。
func seedRecommendations(t *testing.T) map[string]uint {
	t.Helper()
	ensureTestDB(t)

	systemPrompt := "【强制规则】" + strings.Repeat("系统提示词", 2000)
	userPrompt := "## 0 定价纪律" + strings.Repeat("用户提示词", 1500)

	base := time.Date(2026, 3, 1, 9, 30, 0, 0, time.Local)
	rows := []models.AiRecommendStocks{
		{
			ModelName: "model-a", ConfigName: "cfg-a", Rating: "买入",
			StockCode: "sz002456", StockName: "欧菲光", BkName: "机器人概念",
			StockPrice: "5.78", StockPrePrice: "5.78",
			RecommendReason:   "机器人主线首次发酵，封单比达标",
			RecommendBuyPrice: "5.55-6.07", RecommendBuyPriceMin: 5.55, RecommendBuyPriceMax: 6.07,
			RecommendStopProfitPrice: "6.10-6.36", RecommendStopProfitPriceMin: 6.10, RecommendStopProfitPriceMax: 6.36,
			RecommendStopLossPrice: "5.49", RiskRemarks: "PE为负，纯题材驱动", Remarks: "次日分时均价卖出",
			SystemPrompt: systemPrompt, UserPrompt: userPrompt,
			SysPromptId: 1, UserPromptId: 185, SysPromptVersion: 2, SkillId: "short-term",
		},
		{
			ModelName: "model-b", ConfigName: "cfg-b", Rating: "增持",
			StockCode: "sh600460", StockName: "士兰微", BkName: "芯片",
			StockPrice: "24.49", StockPrePrice: "24.49",
			RecommendReason: "芯片板块中军", RecommendBuyPrice: "24.49-25.71",
			SystemPrompt: systemPrompt, UserPrompt: userPrompt,
			SysPromptId: 1, UserPromptId: 178, SysPromptVersion: 2,
		},
		{
			ModelName: "model-a", ConfigName: "cfg-a", Rating: "买入",
			StockCode: "sz002456", StockName: "欧菲光", BkName: "机器人概念",
			StockPrice: "5.90", StockPrePrice: "5.78",
			RecommendReason: "同日第二次推荐，价位已修正",
			SystemPrompt:    systemPrompt, UserPrompt: userPrompt,
			SysPromptId: 1, UserPromptId: 178, SysPromptVersion: 2, EnableAlert: true,
		},
	}
	days := []int{1, 1, 3}
	ids := make(map[string]uint, len(rows))
	for i := range rows {
		rows[i].DataTime = ptrTime(base.AddDate(0, 0, days[i]-1))
		rows[i].CreatedAt = base.AddDate(0, 0, days[i]-1)
		if err := db.Dao.Create(&rows[i]).Error; err != nil {
			t.Fatalf("seed recommendation %d: %v", i, err)
		}
		ids[rows[i].StockName+"#"+strconv.Itoa(i)] = rows[i].ID
	}
	t.Cleanup(func() {
		db.Dao.Unscoped().Where("stock_code IN ?", []string{"sz002456", "sh600460"}).
			Delete(&models.AiRecommendStocks{})
	})
	return ids
}

func ptrTime(t time.Time) *time.Time { return &t }

func recommendationItems(t *testing.T, payload map[string]any) []map[string]any {
	t.Helper()
	data := dataOf(t, payload)
	raw, ok := data["items"].([]any)
	if !ok {
		t.Fatalf("payload has no items array: %#v", data)
	}
	out := make([]map[string]any, 0, len(raw))
	for _, v := range raw {
		if m, ok := v.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// 核心回归：列表绝不能把两份提示词正文带出来。
// 旧实现 limit=5 就产生 100KB+ 响应，超过 MCP 客户端 token 上限被截断。
func TestRecommendationsListNeverLeaksPrompts(t *testing.T) {
	seedRecommendations(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_recommendations",
		`{"page_size":20,"start_date":"2026-03-01","end_date":"2026-03-31"}`, testToken)

	text := mustJSON(t, payload)
	if strings.Contains(text, "系统提示词") || strings.Contains(text, "用户提示词") {
		t.Fatalf("list must not leak prompt content: %s", text[:min(500, len(text))])
	}
	items := recommendationItems(t, payload)
	if len(items) != 3 {
		t.Fatalf("want 3 items, got %d", len(items))
	}
	first := items[0]
	for _, key := range []string{"systemPromptLength", "userPromptLength", "userPromptId", "sysPromptVersion", "recommendBuyPriceMin", "rating"} {
		if _, ok := first[key]; !ok {
			t.Fatalf("list item missing %q: %#v", key, first)
		}
	}
	if intOf(t, first, "userPromptLength") < 1000 {
		t.Fatalf("userPromptLength should reflect full prompt: %#v", first["userPromptLength"])
	}
	if intOf(t, dataOf(t, payload), "total") != 3 {
		t.Fatalf("total mismatch: %#v", dataOf(t, payload))
	}
}

// 兼容旧参数：limit 等价于 page_size，stock_code 仍可筛选。
func TestRecommendationsListLegacyParams(t *testing.T) {
	seedRecommendations(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodGet,
		"/api/v1/ai/recommendations?limit=2&stock_code=sz002456&start_date=2026-03-01&end_date=2026-03-31", "", testToken)
	data := dataOf(t, payload)
	if intOf(t, data, "pageSize") != 2 {
		t.Fatalf("limit should map to page_size=2: %#v", data)
	}
	if got := len(recommendationItems(t, payload)); got != 2 {
		t.Fatalf("want 2 items for sz002456, got %d", got)
	}
}

func TestRecommendationGetAndPrompts(t *testing.T) {
	ids := seedRecommendations(t)
	_, ts := newTestServer(t)
	id := ids["欧菲光#0"]

	// 详情默认不含正文，但保留长度元信息。
	_, payload := doRequest(t, ts, http.MethodGet,
		"/api/v1/ai/recommendations/"+strconv.FormatUint(uint64(id), 10), "", testToken)
	d := dataOf(t, payload)
	if strings.Contains(mustJSON(t, payload), "系统提示词") {
		t.Fatal("detail must not include prompt by default")
	}
	if d["rating"] != "买入" || d["userPromptId"] != float64(185) {
		t.Fatalf("detail fields wrong: %#v", d)
	}

	// 单独取 user 提示词，并且只取预览。
	_, payload = doRequest(t, ts, http.MethodGet,
		"/api/v1/ai/recommendations/"+strconv.FormatUint(uint64(id), 10)+"/prompts?part=user&max_length=20", "", testToken)
	d = dataOf(t, payload)
	if _, ok := d["systemPrompt"]; ok {
		t.Fatalf("part=user should not return system prompt: %#v", d)
	}
	up, _ := d["userPrompt"].(string)
	if len([]rune(up)) > 25 {
		t.Fatalf("max_length not applied: %d runes", len([]rune(up)))
	}
	if d["userTruncated"] != true {
		t.Fatalf("userTruncated should be true: %#v", d["userTruncated"])
	}
	if d["userPromptId"] != float64(185) || d["sysPromptVersion"] != float64(2) {
		t.Fatalf("prompt meta missing: %#v", d)
	}

	// with_prompts=true 才给全文。
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_recommendation_get",
		`{"id":`+strconv.FormatUint(uint64(id), 10)+`,"with_prompts":true}`, testToken)
	if !strings.Contains(mustJSON(t, payload), "系统提示词") {
		t.Fatal("with_prompts should include system prompt")
	}

	// 不存在的 ID 必须报错。
	res, _ := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_recommendation_get",
		`{"id":99999999}`, testToken)
	if res.StatusCode == http.StatusOK {
		t.Fatal("missing recommendation should not be 200")
	}
}

func TestRecommendationStats(t *testing.T) {
	seedRecommendations(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodGet,
		"/api/v1/ai/recommendations/stats?date=2026-03-01&days=1", "", testToken)
	d := dataOf(t, payload)
	if intOf(t, d, "stockCount") != 2 {
		t.Fatalf("want 2 aggregated stocks on 03-01, got %#v", d["stockCount"])
	}
	if strings.Contains(mustJSON(t, payload), "系统提示词") {
		t.Fatal("stats must not include prompt content")
	}
	items := recommendationItems(t, payload)
	if len(items) != 2 {
		t.Fatalf("want 2 stat items, got %d", len(items))
	}
}

func TestRecommendationsToolsAreListed(t *testing.T) {
	_, ts := newTestServer(t)
	_, payload := doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", testToken)
	names := toolNames(t, payload)
	for _, want := range []string{
		"ai_recommendations", "ai_recommendation_get", "ai_recommendation_prompts", "ai_recommendation_stats",
	} {
		if !names[want] {
			t.Fatalf("tool %q not exposed", want)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(b)
}
