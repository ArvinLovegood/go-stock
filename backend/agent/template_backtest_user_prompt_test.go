package agent

// template_backtest_user_prompt_test.go — 用户提示词模板回测归因守护测试。

import (
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"go-stock/backend/db"
	"go-stock/backend/models"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"

	// 项目统一使用 modernc 纯 Go 驱动（注册名 sqlite），与 backend/db 保持一致。
	_ "modernc.org/sqlite"
)

const (
	testSysTemplateContent = "你是一名A股分析师，请按以下规则回答"
	testUsrTemplateContent = "# 任务：超短线自适应精选（v7·模式自动选择）\n请按情绪周期与封单质量打分，输出候选标的与置信度。"
)

// templateBacktestDBSeq 给每个用例实例一个独立的内存库名。
// 只用 t.Name() 不够：同一进程内 -count=N 重跑同名用例会落在同一个共享缓存库上，
// 固定 ID 的种子数据第二次插入直接 UNIQUE 冲突（这就是此前 -count>=2 必挂的原因）。
var templateBacktestDBSeq atomic.Uint64

// setupTemplateBacktestDB 用一次性内存库替换全局 db.Dao，测试结束后恢复并关库。
func setupTemplateBacktestDB(t *testing.T) {
	t.Helper()
	dsn := fmt.Sprintf("file:template_backtest_user_%s_%d?mode=memory&cache=shared", t.Name(), templateBacktestDBSeq.Add(1))
	gdb, err := gorm.Open(sqlite.New(sqlite.Config{
		DriverName: "sqlite",
		DSN:        dsn,
	}), &gorm.Config{})
	if err != nil {
		t.Fatalf("打开内存库失败: %v", err)
	}
	if err := gdb.AutoMigrate(&models.PromptTemplate{}, &models.AiRecommendBacktest{}); err != nil {
		t.Fatalf("建表失败: %v", err)
	}
	oldDao := db.Dao
	db.Dao = gdb
	promptTemplateListCache.Lock()
	oldItems, oldAt := promptTemplateListCache.items, promptTemplateListCache.loadedAt
	promptTemplateListCache.items, promptTemplateListCache.loadedAt = nil, time.Time{}
	promptTemplateListCache.Unlock()
	t.Cleanup(func() {
		db.Dao = oldDao
		promptTemplateListCache.Lock()
		promptTemplateListCache.items, promptTemplateListCache.loadedAt = oldItems, oldAt
		promptTemplateListCache.Unlock()
		// 关掉连接池，共享缓存的内存库随之释放，不给下一轮留残局。
		if sqlDB, err := gdb.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
}

func TestUserPromptTemplateIDMatching(t *testing.T) {
	setupTemplateBacktestDB(t)
	templates := []models.PromptTemplate{
		{ID: 1, Name: "系统模板", Type: promptTemplateTypeSystem, Content: testSysTemplateContent},
		{ID: 164, Name: "v7用户模板", Type: promptTemplateTypeUser, Content: testUsrTemplateContent},
	}
	if err := db.Dao.Create(&templates).Error; err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	// 用户模板内容原样下发（或前置技能块）都应命中用户模板；系统提示词不应命中用户模板。
	for _, q := range []string{testUsrTemplateContent, "## 技能块\n" + testUsrTemplateContent} {
		if id := matchUserPromptTemplateID(q); id != 164 {
			t.Errorf("用户提示词应命中模板 164，实际 %d", id)
		}
	}
	if id := matchUserPromptTemplateID(testSysTemplateContent); id != 0 {
		t.Errorf("系统模板内容不应命中用户模板，实际 %d", id)
	}
	if id := matchPromptTemplateID(testSysTemplateContent + "\n静态规则"); id != 1 {
		t.Errorf("系统模板内容应命中模板 1，实际 %d", id)
	}
	if id := matchPromptTemplateID(testUsrTemplateContent); id != 0 {
		t.Errorf("用户模板内容不应命中系统模板，实际 %d", id)
	}
}

func TestTemplateBacktestDetailUserPrompt(t *testing.T) {
	setupTemplateBacktestDB(t)
	templates := []models.PromptTemplate{
		{ID: 1, Name: "系统模板", Type: promptTemplateTypeSystem, Content: testSysTemplateContent},
		{ID: 164, Name: "v7用户模板", Type: promptTemplateTypeUser, Content: testUsrTemplateContent},
	}
	if err := db.Dao.Create(&templates).Error; err != nil {
		t.Fatalf("写入模板失败: %v", err)
	}

	d1 := time.Date(2026, 11, 26, 10, 0, 0, 0, time.Local)
	d2 := d1.AddDate(0, 0, 1)
	rows := []models.AiRecommendBacktest{
		// 新数据：系统模板 ID=1 + 用户模板 ID=164
		{RecommendID: 1, StockCode: "000001", PeriodDays: 5, RecommendTime: d1, ReturnPct: 10, ExcessPct: 3,
			SysPromptId: 1, UserPromptId: 164, PromptHash: "sys-a", SystemPrompt: testSysTemplateContent, UserPrompt: testUsrTemplateContent},
		// 存量数据：无模板 ID，靠提示词快照前缀兜底
		{RecommendID: 2, StockCode: "000002", PeriodDays: 5, RecommendTime: d2, ReturnPct: -4, ExcessPct: -2,
			SysPromptId: 0, UserPromptId: 0, PromptHash: "sys-b", SystemPrompt: testSysTemplateContent + "\n静态规则", UserPrompt: testUsrTemplateContent},
		// 仅系统模板 + 自定义提问
		{RecommendID: 3, StockCode: "000003", PeriodDays: 5, RecommendTime: d2, ReturnPct: 20, ExcessPct: 5,
			SysPromptId: 1, UserPromptId: 0, PromptHash: "sys-c", SystemPrompt: testSysTemplateContent, UserPrompt: "帮我看下股票"},
	}
	if err := db.Dao.Create(&rows).Error; err != nil {
		t.Fatalf("写入回测行失败: %v", err)
	}

	api := NewRecommendBacktestApi()
	usr, err := api.TemplateBacktestDetail(164, 5)
	if err != nil {
		t.Fatalf("用户模板详情查询失败: %v", err)
	}
	if usr.Total != 2 || usr.Win != 1 {
		t.Errorf("用户模板 164 应统计 2 条/1 胜，实际 %d 条/%d 胜（%+v）", usr.Total, usr.Win, usr)
	}
	if usr.WinRate != 50 {
		t.Errorf("用户模板胜率应为 50%%，实际 %v", usr.WinRate)
	}

	sys, err := api.TemplateBacktestDetail(1, 5)
	if err != nil {
		t.Fatalf("系统模板详情查询失败: %v", err)
	}
	if sys.Total != 3 {
		t.Errorf("系统模板 1 应统计 3 条（含存量兜底），实际 %d", sys.Total)
	}

	builtin, err := api.TemplateBacktestDetail(0, 5)
	if err != nil {
		t.Fatalf("内置分组查询失败: %v", err)
	}
	if builtin.Total != 0 {
		t.Errorf("内置分组不应混入模板数据，实际 %d 条", builtin.Total)
	}

	// 分页明细同样应命中用户模板
	page, err := api.ListBacktestByTemplate(1, 20, 164, 5)
	if err != nil {
		t.Fatalf("用户模板明细查询失败: %v", err)
	}
	if page.Total != 2 {
		t.Errorf("用户模板明细应为 2 条，实际 %d", page.Total)
	}
}

func TestDedupKeyIncludesUserPrompt(t *testing.T) {
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.Local)
	base := models.AiRecommendBacktest{
		PromptHash: "same-sys", PeriodDays: 5, RecommendTime: now, StockCode: "600519",
		SystemPrompt: testSysTemplateContent,
	}
	a := base
	a.UserPrompt = testUsrTemplateContent
	b := base
	b.UserPrompt = "# 任务：另一个用户模板\n完全不同的指令内容"
	b.UserPromptId = 165
	if backtestDedupKey(a) == backtestDedupKey(b) {
		t.Errorf("不同用户提示词不应被折叠为同一条: %s", backtestDedupKey(a))
	}
	if backtestDedupKey(a) != backtestDedupKey(a) {
		t.Error("相同回测行的去重键应稳定")
	}
}
