package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestSeedSoulIfMissing 验证内置 SOUL.md 种子的落盘与幂等行为：
//  1. SOUL.md 不存在时落盘内置种子
//  2. 已存在（含用户自定义/清空）时绝不覆盖
func TestSeedSoulIfMissing(t *testing.T) {
	dir := t.TempDir()
	soulPath := filepath.Join(dir, soulFileName)

	// 1) 不存在 → 落盘种子
	seedSoulIfMissing(dir)
	data, err := os.ReadFile(soulPath)
	if err != nil {
		t.Fatalf("期望 SOUL.md 已落盘: %v", err)
	}
	if string(data) != soulSeedContent {
		t.Fatalf("落盘内容应与内置种子一致（长度 %d vs %d）", len(data), len(soulSeedContent))
	}

	// 2) 用户自定义 → 不覆盖
	custom := "# 我的自定义 SOUL"
	if err := os.WriteFile(soulPath, []byte(custom), 0o644); err != nil {
		t.Fatal(err)
	}
	seedSoulIfMissing(dir)
	data, err = os.ReadFile(soulPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != custom {
		t.Fatalf("已存在的 SOUL.md 不应被覆盖，实际: %q", string(data))
	}

	// 3) 用户清空（禁用）→ 不覆盖
	if err := os.WriteFile(soulPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	seedSoulIfMissing(dir)
	if fi, err := os.Stat(soulPath); err != nil || fi.Size() != 0 {
		t.Fatalf("清空的 SOUL.md 不应被重新写入 (err=%v size=%d)", err, fi.Size())
	}

	// 4) 空 rootDir → 安全跳过
	seedSoulIfMissing("")
	seedSoulIfMissing(".")
}

// TestBuildSelfEvolutionPromptWithSeed 验证 SOUL.md 缺失时 buildSelfEvolutionPrompt
// 自动落盘种子并注入进化规则（自进化层开箱即用，不再是休眠空串）。
func TestBuildSelfEvolutionPromptWithSeed(t *testing.T) {
	dir := t.TempDir()

	prompt := buildSelfEvolutionPrompt(dir, "")
	if prompt == "" {
		t.Fatal("SOUL.md 种子落盘后，自进化 prompt 不应为空")
	}
	for _, want := range []string{"【自我进化层】", "进化规则", "P0", "不确定 → 立即查证"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("自进化 prompt 应包含 %q，实际:\n%s", want, prompt)
		}
	}

	// SOUL.md 应已落盘
	if _, err := os.Stat(filepath.Join(dir, soulFileName)); err != nil {
		t.Fatalf("期望 SOUL.md 已自动落盘: %v", err)
	}
}

func TestRecallDoesNotChangeStableEvolution(t *testing.T) {
	dir := t.TempDir()
	stable := assembleSelfEvolutionPrompt(strings.Repeat("规则\n", 10), 200, "", 100, 0, dir)
	longRecall := formatRecallSection(strings.Repeat("召回内容。", 800), 120)
	if !strings.HasPrefix(stable+longRecall, stable) {
		t.Fatal("召回不应改写稳定段")
	}
	if formatRecallSection("", 120) != "" {
		t.Fatal("空召回不应产生段落")
	}
	if strings.Contains(stable, "召回内容") {
		t.Fatal("稳定段不应含召回正文")
	}
	if tok := estimateTokens(longRecall); tok > 150 {
		t.Fatalf("召回应限制在剩余额度内, tokens=%d", tok)
	}
}

func TestAssembleRuntimeSuffixPutsVolatileLast(t *testing.T) {
	got := assembleRuntimeSuffix("【项目指令】", "【用户偏好】", "【自我进化层】", "【当前环境】", "【历史相关经验】")
	order := []string{"【项目指令】", "【用户偏好】", "【自我进化层】", "【当前环境】", "【历史相关经验】"}
	last := -1
	for _, section := range order {
		idx := strings.Index(got, section)
		if idx <= last {
			t.Fatalf("段落顺序应为稳定段在前、易变段在后: %s", got)
		}
		last = idx
	}
}

// TestLoadRecentLearningsCompactView 验证 LEARNINGS 注入为压缩单行视图：
// 保留 ID/信号/问题/复发次数，丢弃簿记模板（病理键/元信息/建议行动等）。
func TestLoadRecentLearningsCompactView(t *testing.T) {
	dir := t.TempDir()
	rec := formatLearning("分析下星网锐捷", strings.Repeat("长回复", 800), DeepAgents, []string{"long_response_no_tool"}, 2, time.Now())
	learnDir := filepath.Join(dir, learningsDirName)
	if err := os.MkdirAll(learnDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# LEARNINGS.md — 经验沉淀库\n\n" + rec + "\n" + learningsMarker + "\n"
	if err := os.WriteFile(filepath.Join(learnDir, learningsFileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	got := loadRecentLearnings(dir, 3)
	if got == "" {
		t.Fatal("应注入最近经验")
	}
	for _, want := range []string{"[LRN-", "长回复未经工具查证", "分析下星网锐捷", "已复发 2 次"} {
		if !strings.Contains(got, want) {
			t.Fatalf("注入视图应包含 %q，实际:\n%s", want, got)
		}
	}
	// 簿记字段不得注入
	for _, banned := range []string{"Dedup-Key", "Pattern-Key", "病理键", "元信息", "建议行动", "优先级", "VFM"} {
		if strings.Contains(got, banned) {
			t.Fatalf("注入视图不应包含簿记字段 %q，实际:\n%s", banned, got)
		}
	}
	// 压缩后单条应为单行（除换行分隔外）
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if len(lines) != 1 {
		t.Fatalf("单条记录应压成一行，实际 %d 行:\n%s", len(lines), got)
	}
}

// TestLoadRecentLearningsFallbackForHandEdited 验证手工编辑的记录无法结构化提取时回退原文截断。
func TestLoadRecentLearningsFallbackForHandEdited(t *testing.T) {
	dir := t.TempDir()
	learnDir := filepath.Join(dir, learningsDirName)
	if err := os.MkdirAll(learnDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# LEARNINGS.md\n\n## [LRN-20260101-000000] 手写经验\n\n这是手工记录的自由文本，没有标准字段。\n"
	if err := os.WriteFile(filepath.Join(learnDir, learningsFileName), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	got := loadRecentLearnings(dir, 3)
	if !strings.Contains(got, "手工记录的自由文本") {
		t.Fatalf("手工记录应回退原文注入，实际:\n%s", got)
	}
}

// TestDetectReflectionSignalsToolFact 验证长回复编造风险信号以真实工具调用为准：
// 本轮成功调用过工具则不再触发；一次都没调用才触发。
func TestDetectReflectionSignalsToolFact(t *testing.T) {
	resp := strings.Repeat("深度分析内容。", 500) // >2000 字符且不含 工具/查询/调用
	if got := detectReflectionSignals("分析下星网锐捷", resp, 5); len(got) != 0 {
		t.Fatalf("已成功调用工具时不应触发任何信号，实际: %v", got)
	}
	if got := detectReflectionSignals("分析下星网锐捷", resp, 0); !containsSignal(got, "long_response_no_tool") {
		t.Fatalf("未调用工具且长回复应触发 long_response_no_tool，实际: %v", got)
	}
}

// TestComputeDedupKeyPatternLevel 验证去重键为模式级：问题不同、模式与信号相同 → 键相同。
func TestComputeDedupKeyPatternLevel(t *testing.T) {
	a := computeDedupKey(DeepAgents, []string{"error_recovery"})
	b := computeDedupKey(DeepAgents, []string{"error_recovery"})
	if a != b {
		t.Fatalf("同模式同信号的去重键应相同: %q vs %q", a, b)
	}
	if strings.Contains(a, "分析") {
		t.Fatalf("去重键不应包含问题文本: %q", a)
	}
	c := computeDedupKey(DeepAgents, []string{"uncertainty_overuse"})
	if a == c {
		t.Fatalf("不同失败根因的去重键应不同: %q", a)
	}
}

func containsSignal(signals []string, want string) bool {
	for _, s := range signals {
		if s == want {
			return true
		}
	}
	return false
}

// TestBuildSelfEvolutionPartsBudgetPriority 验证超预算收束按价值升序：
// 先丢 LEARNINGS，再减半 MEMORY，SOUL（用户核心规则）最后动；最终不超发。
func TestBuildSelfEvolutionPartsBudgetPriority(t *testing.T) {
	dir := t.TempDir()
	soul := strings.Repeat("P0 不确定立即查证，这是用户核心进化规则细节。\n", 220)
	memory := strings.Repeat("- 记忆条目内容示例，包含一些历史数据与结论。\n", 120)
	if err := os.WriteFile(filepath.Join(dir, soulFileName), []byte(soul), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, memoryFileName), []byte(memory), 0o644); err != nil {
		t.Fatal(err)
	}
	var lr strings.Builder
	lr.WriteString("# LEARNINGS.md\n\n")
	for i := 0; i < 5; i++ {
		lr.WriteString(formatLearning(fmt.Sprintf("唯一经验问题标记%d", i), "回复", React, []string{"error_recovery"}, 1, time.Now()))
	}
	learnDir := filepath.Join(dir, learningsDirName)
	if err := os.MkdirAll(learnDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(learnDir, learningsFileName), []byte(lr.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	stable, _ := buildSelfEvolutionParts(dir, "测试问题")
	if tok := estimateTokens(stable); tok > selfEvolutionMaxTokens {
		t.Fatalf("稳定段应不超过预算 %d，实际 %d", selfEvolutionMaxTokens, tok)
	}
	if !strings.Contains(stable, "P0") {
		t.Fatal("收束后应保留 SOUL 核心规则")
	}
	if strings.Contains(stable, "唯一经验问题标记") {
		t.Fatal("超预算时应最先丢弃 LEARNINGS 噪音")
	}
}

// TestFilterRecallsBySimilarity 验证低相似度召回被过滤，不相关历史不再注入。
func TestFilterRecallsBySimilarity(t *testing.T) {
	recalls := []MemoryRecall{
		{Question: "相关", Similarity: 0.82},
		{Question: "弱相关", Similarity: 0.40},
		{Question: "无关", Similarity: 0.12},
	}
	kept := filterRecallsBySimilarity(recalls, memoryRecallMinSimilarity)
	if len(kept) != 2 {
		t.Fatalf("应保留 2 条（≥%v），实际 %d 条: %+v", memoryRecallMinSimilarity, len(kept), kept)
	}
	if kept[0].Question != "相关" || kept[1].Question != "弱相关" {
		t.Fatalf("保留结果错误: %+v", kept)
	}
	// 门槛 <=0 时不过滤
	if got := filterRecallsBySimilarity(recalls, 0); len(got) != 3 {
		t.Fatalf("门槛为 0 应不过滤，实际 %d 条", len(got))
	}
}

// TestAppendMemoryIfCriticalFormatAndDedup 验证关键经验写入为模式级对策行：
// 含教训与问题示例、不含簿记信息；同模式重复触发去重；非严重信号不写入。
func TestAppendMemoryIfCriticalFormatAndDedup(t *testing.T) {
	dir := t.TempDir()

	// 1) 首次写入
	if err := appendMemoryIfCritical(dir, DeepAgents, []string{"long_response_no_tool"}, "分析下星网锐捷"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, memoryFileName))
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	want := "- [deep_agents] 长回复未经工具查证（编造风险） → 先取数后落笔，关键数字标注来源与时间"
	if !strings.Contains(content, want) {
		t.Fatalf("关键经验应为模式级对策行 %q，实际:\n%s", want, content)
	}
	if strings.Contains(content, "回复长度") || strings.Contains(content, "任务后反思自动触发") {
		t.Fatalf("不应写入流水账簿记信息:\n%s", content)
	}

	// 2) 同模式重复触发 → 去重
	if err := appendMemoryIfCritical(dir, DeepAgents, []string{"long_response_no_tool"}, "分析下东方精工"); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(filepath.Join(dir, memoryFileName))
	if got := strings.Count(string(data), "- [deep_agents] 长回复未经工具查证"); got != 1 {
		t.Fatalf("同模式应去重为 1 条，实际 %d 条:\n%s", got, string(data))
	}

	// 3) 非严重信号 → 不写入
	before, _ := os.ReadFile(filepath.Join(dir, memoryFileName))
	if err := appendMemoryIfCritical(dir, DeepAgents, []string{"error_recovery"}, "测试"); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(filepath.Join(dir, memoryFileName))
	if string(before) != string(after) {
		t.Fatal("非严重信号不应写入 MEMORY.md")
	}
}

// TestLoadRecentLearningsValueFilter 验证注入价值过滤：
// 复发 1 次的一次性信号与纯正向风格记录不注入；复发 ≥2 的失败模式注入；
// 混合信号（正向+严重）按严重经验注入。
func TestLoadRecentLearningsValueFilter(t *testing.T) {
	dir := t.TempDir()
	learnDir := filepath.Join(dir, learningsDirName)
	if err := os.MkdirAll(learnDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	var sb strings.Builder
	sb.WriteString("# LEARNINGS.md\n\n")
	sb.WriteString(formatLearning("一次性误报", "回复", DeepAgents, []string{"error_recovery"}, 1, now))
	sb.WriteString(formatLearning("用户夸了一句", "回复", DeepAgents, []string{"positive_satisfaction"}, 5, now))
	sb.WriteString(formatLearning("重复复发的编造风险", "回复", DeepAgents, []string{"long_response_no_tool"}, 2, now))
	sb.WriteString(formatLearning("复发的知识缺口", "回复", DeepAgents, []string{"uncertainty_overuse"}, 3, now))
	if err := os.WriteFile(filepath.Join(learnDir, learningsFileName), []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	got := loadRecentLearnings(dir, 3)
	if strings.Contains(got, "一次性误报") {
		t.Fatalf("复发 1 次的一次性信号不应注入:\n%s", got)
	}
	if strings.Contains(got, "用户夸了一句") {
		t.Fatalf("纯正向风格记录不应注入:\n%s", got)
	}
	for _, want := range []string{"重复复发的编造风险", "复发的知识缺口"} {
		if !strings.Contains(got, want) {
			t.Fatalf("复发 ≥2 的失败模式应注入，缺少 %q:\n%s", want, got)
		}
	}
}

// TestPruneLearningsIfNeeded 验证记录数超上限时最旧记录被归档、文件只保留最近 N 条。
func TestPruneLearningsIfNeeded(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, learningsDirName, learningsFileName)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	sb.WriteString("# LEARNINGS.md\n\n")
	total := maxLearningsRecords + 2
	for i := 0; i < total; i++ {
		sb.WriteString(fmt.Sprintf("## [LRN-20260101-%04d] reflection\n\n正文%d\n\n", i, i))
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o644); err != nil {
		t.Fatal(err)
	}

	pruneLearningsIfNeeded(path)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(data), "## [LRN-"); got != maxLearningsRecords {
		t.Fatalf("修剪后应保留 %d 条，实际 %d 条", maxLearningsRecords, got)
	}
	if !strings.Contains(string(data), fmt.Sprintf("[LRN-20260101-%04d]", total-1)) {
		t.Fatal("最新记录应保留")
	}
	archPath := filepath.Join(dir, learningsDirName, "archive", fmt.Sprintf("LEARNINGS-pruned-%s.md", time.Now().Format("20060102")))
	arch, err := os.ReadFile(archPath)
	if err != nil {
		t.Fatalf("应生成归档文件 %s: %v", archPath, err)
	}
	if got := strings.Count(string(arch), "## [LRN-"); got != 2 {
		t.Fatalf("归档应包含最旧 2 条，实际 %d 条", got)
	}
}
