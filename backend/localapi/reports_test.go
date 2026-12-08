package localapi

import (
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"go-stock/backend/db"
	"go-stock/backend/models"
)

// seedReports 写入一组可控的报告记录，返回 问题 → 记录 ID 的映射。
//
// 数据刻意覆盖真实库里的几种形态：
//   - 标准 A 股前缀代码（sh600519 / sz000001）；
//   - 分类标签塞在 stock_code 里的历史数据（市场分析）；
//   - 同一只股票多篇报告、且跨天分布，用于验证 latest 排序与日期筛选。
func seedReports(t *testing.T) map[string]uint {
	t.Helper()
	ensureTestDB(t)

	rows := []models.AIResponseResult{
		{StockCode: "sh600519", StockName: "贵州茅台", ModelName: "model-a", Question: "茅台还能拿吗", Content: "茅台正文-旧"},
		{StockCode: "sh600519", StockName: "贵州茅台", ModelName: "model-b", Question: "茅台估值分析", Content: "茅台正文-新"},
		{StockCode: "sz000001", StockName: "平安银行", ModelName: "model-a", Question: "银行板块怎么看", Content: "平安正文"},
		{StockCode: "市场分析", StockName: "市场分析", ModelName: "model-a", Question: "今日大盘", Content: "市场分析正文"},
	}
	// 分散到 3/1 ~ 3/4，覆盖「跨天日期筛选」与「latest 取最新」两个断言。
	days := []int{1, 3, 2, 4}
	base := time.Date(2026, 3, 1, 9, 30, 0, 0, time.Local)

	ids := make(map[string]uint, len(rows))
	for i := range rows {
		rows[i].CreatedAt = base.AddDate(0, 0, days[i]-1)
		if err := db.Dao.Create(&rows[i]).Error; err != nil {
			t.Fatalf("seed report %d: %v", i, err)
		}
		ids[rows[i].Question] = rows[i].ID
	}
	t.Cleanup(func() {
		db.Dao.Where("stock_code IN ?", []string{"sh600519", "sz000001", "市场分析"}).
			Delete(&models.AIResponseResult{})
	})
	return ids
}

func reportItems(t *testing.T, payload map[string]any) []map[string]any {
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

// 多个筛选条件必须是「且」。旧实现用 OR 拼接，按股票代码筛选会把模型名/问题
// 命中的无关记录一并捞出来——这是本次接入最需要锁死的行为差异。
func TestReportsListFiltersWithAnd(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	// stock_code=sh600519 且 model_name=model-b：只有一条同时满足。
	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"stock_code":"sh600519","model_name":"model-b"}`, testToken)

	items := reportItems(t, payload)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1 (AND semantics); got %#v", len(items), items)
	}
	if items[0]["modelName"] != "model-b" {
		t.Fatalf("modelName = %#v, want model-b", items[0]["modelName"])
	}
	// total 必须与筛选条件一致：Count 之后复用同一查询链时，Select/Offset 不能污染它。
	if total := intOf(t, dataOf(t, payload), "total"); total != 1 {
		t.Fatalf("total = %d, want 1", total)
	}
}

// 分页的总数必须是「筛选后的总数」，而不是全表行数。
func TestReportsListTotalRespectsFilters(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"page_size":1}`, testToken)
	data := dataOf(t, payload)
	if items := reportItems(t, payload); len(items) != 1 {
		t.Fatalf("items = %d, want 1 (page_size=1)", len(items))
	}
	if total := intOf(t, data, "total"); total < 4 {
		t.Fatalf("total = %d, want >= 4", total)
	}
	if tp := intOf(t, data, "totalPages"); tp < 4 {
		t.Fatalf("totalPages = %d, want >= 4", tp)
	}
}

// 裸代码必须能命中前缀格式，否则第三方按 600519 查会全部落空。
func TestReportsListNormalizesStockCode(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	for _, code := range []string{"600519", "sh600519", "600519.SH"} {
		_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
			`{"stock_code":"`+code+`"}`, testToken)
		items := reportItems(t, payload)
		if len(items) != 2 {
			t.Fatalf("code %q: items = %d, want 2", code, len(items))
		}
	}
}

// stock_code 字段历史上也存分类标签，这类输入不能被归一化逻辑吃掉。
func TestReportsListMatchesCategoryLabel(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"stock_code":"市场分析"}`, testToken)
	items := reportItems(t, payload)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	if items[0]["stockCode"] != "市场分析" {
		t.Fatalf("stockCode = %#v", items[0]["stockCode"])
	}
}

// 日期只传一端也要生效（旧实现要求成对出现才加条件）。
func TestReportsListAcceptsSingleSidedDate(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	// 种子分布在 3/1、3/3、3/2、3/4；从 3/3 起算是 2 条。
	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"start_date":"2026-03-03"}`, testToken)
	if items := reportItems(t, payload); len(items) != 2 {
		t.Fatalf("items = %d, want 2 after start_date; got %#v", len(items), items)
	}

	// 截止 3/2（含当天）是 2 条。
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"end_date":"2026-03-02"}`, testToken)
	if items := reportItems(t, payload); len(items) != 2 {
		t.Fatalf("items = %d, want 2 before end_date; got %#v", len(items), items)
	}

	// 两端都给时按区间取交集，只剩 3/2 一条。
	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"start_date":"2026-03-02","end_date":"2026-03-02"}`, testToken)
	if items := reportItems(t, payload); len(items) != 1 {
		t.Fatalf("items = %d, want 1 within one day; got %#v", len(items), items)
	}
}

// 列表默认不返回正文：单篇正文可能超过 1MB，把正文塞进列表会让响应失控。
func TestReportsListOmitsContentByDefault(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"stock_code":"sz000001"}`, testToken)
	items := reportItems(t, payload)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	if _, has := items[0]["content"]; has {
		t.Fatalf("list must not include content by default: %#v", items[0])
	}
	if _, has := items[0]["contentLength"]; !has {
		t.Fatalf("list should report contentLength: %#v", items[0])
	}

	_, payload = doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"stock_code":"sz000001","with_content":true}`, testToken)
	items = reportItems(t, payload)
	if items[0]["content"] != "平安正文" {
		t.Fatalf("with_content should include content, got %#v", items[0]["content"])
	}
}

// with_content 会拉正文，页大小必须收紧，避免一次返回上百篇长文。
func TestReportsListClampsPageSizeWithContent(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"with_content":true,"page_size":100}`, testToken)
	data := dataOf(t, payload)
	if ps := intOf(t, data, "pageSize"); ps > 20 {
		t.Fatalf("pageSize = %d, want <= 20 when with_content", ps)
	}
}

func TestReportGetReturnsFullContent(t *testing.T) {
	ids := seedReports(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_report_get",
		`{"id":`+strconv.Itoa(int(ids["茅台估值分析"]))+`}`, testToken)
	data := dataOf(t, payload)
	if data["content"] != "茅台正文-新" {
		t.Fatalf("content = %#v", data["content"])
	}
	if data["stockCode"] != "sh600519" {
		t.Fatalf("stockCode = %#v", data["stockCode"])
	}
}

func TestReportGetNotFound(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	resp, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_report_get",
		`{"id":99999999}`, testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	errObj, _ := payload["error"].(map[string]any)
	if errObj["code"] != "not_found" {
		t.Fatalf("error code = %#v", errObj["code"])
	}
}

// latest 必须按 created_at 倒序，而不是按 ID 或插入顺序。
func TestReportLatestPicksNewest(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodGet,
		"/api/v1/reports/latest?stock_code=600519", "", testToken)
	data := dataOf(t, payload)
	if data["content"] != "茅台正文-新" {
		t.Fatalf("latest content = %#v, want 茅台正文-新", data["content"])
	}
	if data["question"] != "茅台估值分析" {
		t.Fatalf("latest question = %#v", data["question"])
	}
}

func TestReportLatestNotFound(t *testing.T) {
	seedReports(t)
	_, ts := newTestServer(t)

	resp, payload := doRequest(t, ts, http.MethodGet,
		"/api/v1/reports/latest?stock_code=601398", "", testToken)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", resp.StatusCode)
	}
	errObj, _ := payload["error"].(map[string]any)
	if errObj["code"] != "not_found" {
		t.Fatalf("error code = %#v", errObj["code"])
	}
}

// 便捷路径 /reports/latest 与通配 /reports/{id} 不能互相遮蔽。
func TestReportConvenienceRoutesDoNotCollide(t *testing.T) {
	ids := seedReports(t)
	_, ts := newTestServer(t)

	resp, payload := doRequest(t, ts, http.MethodGet, "/api/v1/reports?stock_code=市场分析", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list status = %d", resp.StatusCode)
	}
	if items := reportItems(t, payload); len(items) != 1 {
		t.Fatalf("list items = %d, want 1", len(items))
	}

	resp, payload = doRequest(t, ts, http.MethodGet,
		"/api/v1/reports/"+strconv.Itoa(int(ids["银行板块怎么看"])), "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("detail status = %d", resp.StatusCode)
	}
	if dataOf(t, payload)["content"] != "平安正文" {
		t.Fatalf("detail content = %#v", dataOf(t, payload)["content"])
	}

	resp, payload = doRequest(t, ts, http.MethodGet, "/api/v1/reports/latest?stock_code=sz000001", "", testToken)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("latest status = %d", resp.StatusCode)
	}
	if dataOf(t, payload)["content"] != "平安正文" {
		t.Fatalf("latest routed to wrong handler: %#v", dataOf(t, payload))
	}
}

// 报告工具是只读的，不能跟着写开关变化，也必须默认可见。
func TestReportToolsAlwaysAvailable(t *testing.T) {
	ensureTestDB(t)
	_, ts := newTestServer(t)

	_, payload := doRequest(t, ts, http.MethodGet, "/api/v1/tools", "", testToken)
	names := toolNames(t, payload)
	for _, want := range []string{"ai_reports_list", "ai_report_get", "ai_report_latest"} {
		if !names[want] {
			t.Fatalf("tool %q missing from registry: %#v", want, names)
		}
	}
}

// 摘要必须按「字符」截断而不是按字节，否则中文会被切出半个 UTF-8 序列。
func TestReportsListPreviewKeepsRunesIntact(t *testing.T) {
	ensureTestDB(t)
	long := strings.Repeat("半导体", 200)
	rec := models.AIResponseResult{StockCode: "sz300750", StockName: "宁德时代", Question: long, Content: "x"}
	if err := db.Dao.Create(&rec).Error; err != nil {
		t.Fatalf("seed: %v", err)
	}
	t.Cleanup(func() { db.Dao.Where("id = ?", rec.ID).Delete(&models.AIResponseResult{}) })

	_, ts := newTestServer(t)
	_, payload := doRequest(t, ts, http.MethodPost, "/api/v1/tools/ai_reports_list",
		`{"stock_code":"sz300750"}`, testToken)
	items := reportItems(t, payload)
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1", len(items))
	}
	preview, _ := items[0]["questionPreview"].(string)
	if !strings.HasSuffix(preview, "…") {
		t.Fatalf("preview should be truncated with ellipsis: %q", preview)
	}
	if !utf8.ValidString(preview) {
		t.Fatalf("preview broke utf-8: %q", preview)
	}
	// 列表只给预览：question 常是整段策略提示词，带上全文会让列表响应膨胀。
	if _, ok := items[0]["question"]; ok {
		t.Fatalf("list item must not carry full question: %#v", items[0])
	}
}
