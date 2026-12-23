package agent

// agent_self_evolution.go — Agent 自我审视与持续进化核心模块。
//
// 对标 Hermes Agent 的核心能力：将 SOUL.md / MEMORY.md / .learnings/LEARNINGS.md
// 注入到系统提示词，并在任务完成后基于规则检测触发反思，自动沉淀经验。
//
// 设计原则：
//   - 零额外 API 成本：反思触发用规则检测（关键词/信号），不调 LLM
//   - 不阻断主流程：所有文件操作失败仅记录日志，不影响 ChatWithContext
//   - 容错：文件不存在 / 读取失败 / 写入失败均安全降级
//   - 全量覆盖铁律：MEMORY.md 修改走 read → write 全量覆盖
//   - 容量约束：SOUL ≤ 200 行 / MEMORY ≤ 80 行（不主动突破）/ LEARNINGS 注入为每条一行的压缩视图
//
// 接入点：
//   - ChatWithContext（agent_api.go）：sysPrompt += buildSelfEvolutionPrompt(rootDir)
//   - runReact / runDeepAgents / tryPlanExecute：archiveAnalysisReport 后调用
//     triggerPostTaskReflection

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"go-stock/backend/logger"
	"go-stock/backend/models"
)

const (
	soulFileName       = "SOUL.md"
	memoryFileName     = "MEMORY.md"
	learningsDirName   = ".learnings"
	learningsFileName  = "LEARNINGS.md"
	memoryDirName      = "memory"
	learningsMarker    = "<!-- 新记录追加在此处上方 -->"
	memoryCriticalHead = "## 关键经验"

	maxSoulLines       = 200
	maxMemoryLines     = 100
	maxRecentLearnings = 3
	maxLearningLines   = 30
	memoryHardLimit    = 80
	recallMaxQuestions = 5

	// maxLearningsRecords LEARNINGS.md 记录数上限，超过时把最旧记录归档到
	// .learnings/archive/，防止异常信号风暴把文件刷到 MB 级（历史上曾达 1.7MB/456 条）。
	maxLearningsRecords = 200

	// selfEvolutionMaxTokens 自进化层注入系统提示词的总预算（token 估算）。
	// 先把 SOUL/MEMORY/LEARNINGS 收到预算内（收束顺序固定：LEARNINGS→MEMORY→SOUL，
	// 按价值升序，与本轮召回无关），召回只占用剩下的额度，
	// 避免不同问题把稳定文件层裁成不同字节。
	selfEvolutionMaxTokens = 2500
)

// recallCacheEntry 向量召回结果单条缓存：相同归一化问题在 TTL 内跨轮复用，
// 避免 ReAct 重试/重复提问时重复执行向量检索（检索在 sysPrompt 组装关键路径上）。
type recallCacheEntry struct {
	question string
	result   string
	expire   time.Time
}

var (
	recallCacheMu  sync.Mutex
	recallCacheVal recallCacheEntry
	recallCacheTTL = 60 * time.Second
)

// selfEvolutionMu 保护 .learnings/LEARNINGS.md 与 MEMORY.md 的并发写入。
// go-stock 通常单会话使用，但飞书机器人等场景可能并发，加锁保险。
var selfEvolutionMu sync.Mutex

// soulSeedContent 内置 SOUL.md 种子（对标 self-evolution skill 的进化规则 P0-P6，
// 适配股票投资助手语境）。SOUL.md 不存在时自动落盘，保证自进化层开箱即用。
// 用户约定：直接编辑 SOUL.md = 自定义；清空内容 = 禁用；删除文件 = 恢复内置默认。
//
//go:embed soul_seed.md
var soulSeedContent string

// seedSoulIfMissing 在 rootDir 下不存在 SOUL.md 时落盘内置种子。
// 幂等：文件已存在（含用户清空的空文件）则不做任何事，绝不覆盖用户自定义内容。
// 并发安全：多 goroutine 同时首次触发时重复写入相同内容，结果幂等无害。
// 失败仅记日志，不阻断 buildSelfEvolutionPrompt 主流程。
func seedSoulIfMissing(rootDir string) {
	if rootDir == "" || rootDir == "." {
		return
	}
	path := filepath.Join(rootDir, soulFileName)
	if _, err := os.Stat(path); err == nil {
		return
	} else if !os.IsNotExist(err) {
		logger.SugaredLogger.Warnf("检查 SOUL.md 失败: %v (path=%s)", err, path)
		return
	}
	if err := os.WriteFile(path, []byte(soulSeedContent), 0o644); err != nil {
		logger.SugaredLogger.Warnf("落盘内置 SOUL.md 失败（自进化规则不注入）: %v (path=%s)", err, path)
		return
	}
	logger.SugaredLogger.Infof("已落盘内置 SOUL.md 进化规则 (path=%s)", path)
}

// buildSelfEvolutionPrompt 组装自进化片段，注入到系统提示词末尾。
//
// 内容来源（任一缺失则跳过该段，不影响其他段）：
//  1. SOUL.md 全量（进化规则 P0-P6；文件不存在时自动落盘内置种子 soul_seed.md）
//  2. MEMORY.md 全量（长期记忆 + 工作区 + 进化系统参数）
//  3. .learnings/LEARNINGS.md 最近 3 条记录（压缩为单行注入视图）
//  4. 历史相关经验：优先用向量检索（SearchRelevant）按当前问题语义召回 Top-K；
//     向量库未就绪或无结果时降级到 memory/YYYY-MM-DD/ 文件名扫描
//
// 全部内容缺失时返回空字符串，不向系统提示词注入空段落。
//
// question 参数：当前用户问题，用于向量检索语义匹配；为空时跳过向量检索，直接走文件名扫描。
//
// 预算封顶：SOUL / MEMORY / LEARNINGS 先按 selfEvolutionMaxTokens 收束，且截断不看本轮召回。
// 召回只使用剩余额度，避免「召回一长就把 SOUL 改短」导致同一份文件在不同问题上字节不同，
// 从而打穿前缀缓存。返回值是稳定段 + 召回段，供仍需要整段文本的调用方使用。
func buildSelfEvolutionPrompt(rootDir, question string) string {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic in buildSelfEvolutionPrompt: %v", r)
		}
	}()

	if rootDir == "" {
		rootDir = deepAgentRootDir()
	}
	if rootDir == "" || rootDir == "." {
		return ""
	}

	// SOUL.md 不存在时先落盘内置种子（幂等，不覆盖用户自定义），再读取。
	seedSoulIfMissing(rootDir)

	stable, recall := buildSelfEvolutionParts(rootDir, question)
	return stable + recall
}

// buildSelfEvolutionParts 把自进化层拆成稳定段和本轮召回。
// 稳定段只依赖文件，相同文件内容下逐字相同；召回按问题变化，调用方应把它放在时间等易变段之后。
func buildSelfEvolutionParts(rootDir, question string) (stable, recall string) {
	if rootDir == "" {
		rootDir = deepAgentRootDir()
	}
	if rootDir == "" || rootDir == "." {
		return "", ""
	}
	seedSoulIfMissing(rootDir)

	soul := loadSoul(rootDir)
	memory := loadMemory(rootDir)
	soulLines, memoryLines := maxSoulLines, maxMemoryLines
	learnCount := maxRecentLearnings
	stable = assembleSelfEvolutionPrompt(soul, soulLines, memory, memoryLines, learnCount, rootDir)
	// 超预算时按价值升序收束：先砍 LEARNINGS（auto-reflection 噪音，价值最低），
	// 再减半 MEMORY，最后才动 SOUL（用户核心规则，最后砍）。
	// 空内容段不参与收束，避免无意义迭代；全部收束仍超预算时硬截断兜底，
	// 保证注入量绝不超发（硬截断会破坏段落结构，仅作最后防线）。
	for estimateTokens(stable) > selfEvolutionMaxTokens {
		switch {
		case learnCount > 0:
			learnCount--
		case memory != "" && memoryLines > 20:
			memoryLines /= 2
		case soul != "" && soulLines > 40:
			soulLines /= 2
		default:
			return truncateToTokens(stable, selfEvolutionMaxTokens), ""
		}
		stable = assembleSelfEvolutionPrompt(soul, soulLines, memory, memoryLines, learnCount, rootDir)
	}
	leftover := selfEvolutionMaxTokens - estimateTokens(stable)
	recall = formatRecallSection(loadLastSessionRecallCached(rootDir, question), leftover)
	return stable, recall
}

// assembleSelfEvolutionPrompt 拼装不随问题变化的自进化层（SOUL / MEMORY / LEARNINGS）。
// learnings 按条数动态读取（mtime 缓存，零成本）。本轮召回不在这里，避免改变稳定前缀。
func assembleSelfEvolutionPrompt(soul string, soulLines int, memory string, memoryLines int, learnCount int, rootDir string) string {
	var sb strings.Builder
	sb.WriteString("\n\n【自我进化层】\n")
	hasContent := false

	if soul != "" {
		sb.WriteString("## 进化规则（SOUL.md，按优先级 P0→P6 执行）\n")
		sb.WriteString(truncateLines(soul, soulLines))
		sb.WriteString("\n")
		hasContent = true
	}

	if memory != "" {
		sb.WriteString("## 长期记忆（MEMORY.md，跨会话生效）\n")
		sb.WriteString(truncateLines(memory, memoryLines))
		sb.WriteString("\n")
		hasContent = true
	}

	if learnCount > 0 {
		if learnings := loadRecentLearnings(rootDir, learnCount); learnings != "" {
			sb.WriteString("## 最近经验（LEARNINGS.md）\n")
			sb.WriteString(learnings)
			sb.WriteString("\n")
			hasContent = true
		}
	}

	if !hasContent {
		return ""
	}

	sb.WriteString("\n---\n")
	if soul != "" {
		sb.WriteString("**自进化约束**：以上规则与记忆必须在下一次行为中调用；不确定→查证（L1/L2/L3）；任务完成后会自动内省；新会话已回顾上次教训。\n")
	} else {
		// SOUL.md 被用户清空（禁用）时，用一条自包含的最小行动约束兜底，
		// 不引用已不存在的 L1/L2/L3 分层（引用失效概念同样是对模型的误导）。
		sb.WriteString("**自进化约束**：行情/财务/新闻等实时事实不确定时，先调用工具查证再回答，不凭记忆编造；以上记忆必须落实到本次回答。\n")
	}
	return sb.String()
}

// formatRecallSection 把本轮召回收进剩余 token 额度。额度不够时整段省略，不回头改稳定段。
func formatRecallSection(raw string, maxTokens int) string {
	body := truncateToTokens(raw, maxTokens)
	if body == "" {
		return ""
	}
	return "\n\n【历史相关经验】\n" + body + "\n"
}

// truncateToTokens 按 token 估算截断，保留结尾标记。估算已在额度内时原样返回。
func truncateToTokens(s string, maxTokens int) string {
	s = strings.TrimSpace(s)
	if s == "" || maxTokens <= 0 {
		return ""
	}
	if estimateTokens(s) <= maxTokens {
		return s
	}
	const marker = "\n... (已截断)"
	runes := []rune(s)
	lo, hi := 0, len(runes)
	best := 0
	for lo <= hi {
		mid := (lo + hi) / 2
		if estimateTokens(string(runes[:mid])+marker) <= maxTokens {
			best = mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best == 0 {
		return ""
	}
	return string(runes[:best]) + marker
}

// loadLastSessionRecallCached loadLastSessionRecall 的单条 TTL 缓存包装：
// 相同归一化问题在 TTL 内跨轮复用召回结果，避免重复提问/ReAct 重试时
// 重复执行向量检索（检索同步执行，超时会拖慢 sysPrompt 组装）。
// 空召回不缓存（下次可能因向量库就绪而命中）。
func loadLastSessionRecallCached(rootDir, question string) string {
	if noSysPromptCache {
		return loadLastSessionRecall(rootDir, question)
	}
	norm := strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(question))), " ")
	if norm != "" {
		recallCacheMu.Lock()
		hit := recallCacheVal.result != "" && recallCacheVal.question == norm && time.Now().Before(recallCacheVal.expire)
		recallCacheMu.Unlock()
		if hit {
			return recallCacheVal.result
		}
	}
	result := loadLastSessionRecall(rootDir, question)
	if result != "" && norm != "" {
		recallCacheMu.Lock()
		recallCacheVal = recallCacheEntry{question: norm, result: result, expire: time.Now().Add(recallCacheTTL)}
		recallCacheMu.Unlock()
	}
	return result
}

// loadSoul 读取 SOUL.md 全量内容。文件不存在返回空字符串。
// 走文件级 mtime 缓存（sysprompt_cache.go），文件未修改时免读盘。
func loadSoul(rootDir string) string {
	if rootDir == "" {
		return ""
	}
	content, _, _ := globalFileCache.readCachedFile(filepath.Join(rootDir, soulFileName))
	return strings.TrimSpace(content)
}

// loadMemory 读取 MEMORY.md 全量内容。文件不存在返回空字符串。
// 走文件级 mtime 缓存（sysprompt_cache.go），文件未修改时免读盘。
func loadMemory(rootDir string) string {
	if rootDir == "" {
		return ""
	}
	content, _, _ := globalFileCache.readCachedFile(filepath.Join(rootDir, memoryFileName))
	return strings.TrimSpace(content)
}

// loadRecentLearnings 读取 LEARNINGS.md，按价值过滤后取最近 n 条注入。
//
// 注入铁律：只有对下次分析有行动价值的经验才占注入额度——
//  1. 复发 ≥ learningMinRecurrenceForInject 的模式（一次性信号多为误报，重演才算真规律）
//  2. 纯正向风格记录（用户夸一句）不注入：对分析无指导意义，仍保留在文件中供画像统计
//  3. 手工编辑的非标准记录视为用户主动沉淀的经验，回退原文注入
//
// 注入视图只保留对模型有行动价值的字段（记录 ID、触发信号、问题摘要、复发次数），
// 每条压成一行；记录时间/优先级/病理键/元信息等簿记字段一律丢弃。
// 文件不存在或无可注入记录返回空字符串。
// 走文件级 mtime 缓存（sysprompt_cache.go），文件未修改时免读盘。
func loadRecentLearnings(rootDir string, n int) string {
	if rootDir == "" || n <= 0 {
		return ""
	}
	content, _, _ := globalFileCache.readCachedFile(filepath.Join(rootDir, learningsDirName, learningsFileName))
	if content == "" {
		return ""
	}

	records := splitLearnings(content)
	if len(records) == 0 {
		return ""
	}

	// 价值过滤后再取最近 n 条：低价值记录不占注入额度
	var injectable []string
	for _, r := range records {
		if isInjectableLearning(r) {
			injectable = append(injectable, r)
		}
	}
	if len(injectable) == 0 {
		return ""
	}
	start := len(injectable) - n
	if start < 0 {
		start = 0
	}

	var sb strings.Builder
	for _, r := range injectable[start:] {
		line := compactLearningLine(r)
		if line == "" {
			line = strings.TrimSpace(truncateLines(r, maxLearningLines))
		}
		if line == "" {
			continue
		}
		sb.WriteString("- ")
		sb.WriteString(line)
		sb.WriteString("\n")
	}
	return sb.String()
}

// learningMinRecurrenceForInject 经验注入的最低复发次数。
// 模式级去重后 Recurrence-Count 代表该失败模式真实重演的次数：
// 复发 1 次多为一次性误报（如客套回复中的"抱歉"），注入对下次分析无增益。
const learningMinRecurrenceForInject = 2

// isInjectableLearning 判断一条经验是否值得注入系统提示词（价值过滤）。
func isInjectableLearning(rec string) bool {
	var signalsRaw string
	if m := learningSignalsRe.FindStringSubmatch(rec); len(m) == 2 {
		signalsRaw = m[1]
	}
	if signalsRaw == "" {
		// 非标准结构（手工编辑的经验）→ 交给原文回退注入，用户手写即有价值
		return true
	}
	hasNonPositive := false
	for _, s := range strings.Split(signalsRaw, ",") {
		if s = strings.TrimSpace(s); s != "" && s != "positive_satisfaction" {
			hasNonPositive = true
		}
	}
	if !hasNonPositive {
		// 纯正向风格记录：对分析无指导意义，不注入
		return false
	}
	if m := learningRecurrenceRe.FindStringSubmatch(rec); len(m) == 2 {
		cnt, _ := strconv.Atoi(m[1])
		return cnt >= learningMinRecurrenceForInject
	}
	// 无 Recurrence-Count 字段的手工/旧记录 → 注入
	return true
}

// learningSignalLabels 触发信号 → 注入用中文短标签，模型无需认识英文信号名即可行动。
var learningSignalLabels = map[string]string{
	"uncertainty_overuse":   "不确定表述过多",
	"error_recovery":        "出现纠错痕迹",
	"user_emotion":          "用户不满情绪",
	"long_response_no_tool": "长回复未经工具查证（编造风险）",
	"positive_satisfaction": "用户认可该输出风格",
}

var (
	learningIDRe         = regexp.MustCompile(`## \[(LRN-[^\]]+)\]`)
	learningSignalsRe    = regexp.MustCompile(`(?m)^- 触发信号: (.+)$`)
	learningQuestionRe   = regexp.MustCompile(`(?m)^- 问题摘要: (.+)$`)
	learningRecurrenceRe = regexp.MustCompile(`(?m)^- Recurrence-Count: (\d+)$`)
)

// compactLearningLine 从一条 LRN 记录提取有效信息拼成单行：
// [LRN-xxx] 信号: …；问题: …（复发 N 次）。提取不到信号或问题时返回空串
//（仅有 ID 对模型没有行动价值，交由调用方回退原文注入，兼容手工编辑的记录）。
func compactLearningLine(rec string) string {
	var id, question string
	if m := learningIDRe.FindStringSubmatch(rec); len(m) == 2 {
		id = m[1]
	}
	if m := learningQuestionRe.FindStringSubmatch(rec); len(m) == 2 {
		question = strings.TrimSpace(m[1])
	}
	recurrence := 1
	if m := learningRecurrenceRe.FindStringSubmatch(rec); len(m) == 2 {
		if v, err := strconv.Atoi(m[1]); err == nil && v > recurrence {
			recurrence = v
		}
	}
	var labels []string
	var rawSignals []string
	if m := learningSignalsRe.FindStringSubmatch(rec); len(m) == 2 {
		for _, s := range strings.Split(m[1], ",") {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			rawSignals = append(rawSignals, s)
			if label := learningSignalLabels[s]; label != "" {
				labels = append(labels, label)
			} else {
				labels = append(labels, s)
			}
		}
	}
	if len(labels) == 0 && question == "" {
		return ""
	}

	var sb strings.Builder
	if id != "" {
		sb.WriteString("[" + id + "] ")
	}
	if len(labels) > 0 {
		sb.WriteString("信号: " + strings.Join(labels, "/"))
		// 附上"下次怎么做"的对策：只有信号没有行动指导的经验不值得注入
		if lesson := whyLessons[whyFromSignals(rawSignals)]; lesson != "" {
			sb.WriteString(" → " + lesson)
		}
		sb.WriteString("；")
	}
	if question != "" {
		sb.WriteString("问题: " + question + "；")
	}
	if recurrence > 1 {
		sb.WriteString(fmt.Sprintf("已复发 %d 次", recurrence))
	}
	return strings.TrimRight(sb.String(), "；")
}

// splitLearnings 将 LEARNINGS.md 内容按记录分隔符拆分。
// 记录以 "## [LRN-" 开头，第一段是文件头部（分类目录等），不计入。
func splitLearnings(content string) []string {
	_, records := splitLearningsHead(content)
	return records
}

// splitLearningsHead 将 LEARNINGS.md 内容拆分为头部（首个记录之前的内容）与记录列表。
// 记录以 "## [LRN-" 开头并保留前缀。文件无记录时返回 (原内容, nil)。
func splitLearningsHead(content string) (head string, records []string) {
	idx := strings.Index(content, "## [LRN-")
	if idx < 0 {
		return content, nil
	}
	head = content[:idx]
	rest := content[idx:]
	parts := strings.Split(rest, "## [LRN-")
	records = make([]string, 0, len(parts)-1)
	for i := 1; i < len(parts); i++ {
		records = append(records, "## [LRN-"+parts[i])
	}
	return head, records
}

// rebuildLearnings 由头部与记录列表重新拼装 LEARNINGS.md 全文。
func rebuildLearnings(head string, records []string) string {
	return head + strings.Join(records, "")
}

// loadLastSessionRecall 召回与当前问题相关的历史经验。
//
// 主路径：向量检索（SearchRelevant）按 question 语义召回 Top-K 历史问答片段，
//   - 命中时返回格式化后的"历史相关经验"文本（含相似度、日期、模式、问题、回复摘要）
//   - 向量库未初始化、无结果或 question 为空时，降级到文件名扫描 fallback
//
// Fallback：扫描 memory/ 目录下最近的（早于今天的）日期目录，
//
//	提取该目录下所有分析报告的"问题摘要"作为上次对话回顾。
//	文件名格式：HHMMSS_问题摘要.md（由 sanitizeReportFilename 生成）。
//
// 无任何历史数据时返回空字符串。
func loadLastSessionRecall(rootDir, question string) string {
	// 主路径：向量检索。
	// 超时 3s：本调用在 sysPrompt 组装关键路径上同步执行，embedding 服务正常 <1s；
	// 10s 的旧超时会在向量服务异常时拖慢首字响应，超时自动降级到文件名扫描 fallback。
	if strings.TrimSpace(question) != "" {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if recalls := SearchRelevant(ctx, question, recallMaxQuestions, CurrentUserKey("")); len(recalls) > 0 {
			return FormatMemoryRecall(recalls, recallMaxQuestions)
		}
	}

	// Fallback：文件名扫描
	return loadLastSessionRecallFromFile(rootDir)
}

// loadLastSessionRecallFromFile 扫描 memory/ 目录下最近的（早于今天的）日期目录，
// 提取该目录下所有分析报告的"问题摘要"作为上次对话回顾。
//
// 文件名格式：HHMMSS_问题摘要.md（由 sanitizeReportFilename 生成）。
// 返回拼接后的字符串，包含日期、问题数量、问题列表。
// 无历史目录返回空字符串。
func loadLastSessionRecallFromFile(rootDir string) string {
	if rootDir == "" {
		return ""
	}
	memoryDir := filepath.Join(rootDir, memoryDirName)
	entries, err := os.ReadDir(memoryDir)
	if err != nil {
		// 目录不存在是正常情况（首次使用），静默跳过；其他错误记录日志便于排查。
		if !os.IsNotExist(err) {
			logger.SugaredLogger.Warnf("读取 memory 目录失败: %v (path=%s)", err, memoryDir)
		}
		return ""
	}

	today := time.Now().Format("2006-01-02")
	// 从后往前找最近的、早于今天的日期目录
	var lastDate string
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if !isDateDir(name) || name >= today {
			continue
		}
		lastDate = name
		break
	}
	if lastDate == "" {
		return ""
	}

	datePath := filepath.Join(memoryDir, lastDate)
	files, err := os.ReadDir(datePath)
	if err != nil {
		// 日期目录读取失败：NotExist 理论上不会发生（已确认存在），其他错误记录日志。
		if !os.IsNotExist(err) {
			logger.SugaredLogger.Warnf("读取上次对话日期目录失败: %v (path=%s)", err, datePath)
		}
		return ""
	}

	var questions []string
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		summary := extractQuestionSummary(name)
		if summary != "" {
			questions = append(questions, summary)
		}
	}

	if len(questions) == 0 {
		return ""
	}
	if len(questions) > recallMaxQuestions {
		questions = questions[:recallMaxQuestions]
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("上次对话日期: %s\n", lastDate))
	sb.WriteString(fmt.Sprintf("上次问了 %d 个问题（按时间顺序）:\n", len(questions)))
	for i, q := range questions {
		sb.WriteString(fmt.Sprintf("%d. %s\n", i+1, q))
	}
	sb.WriteString("\n请在回答时参考上次对话的上下文，若用户问题与上次相关可承接；若上次有未完成事项应主动追问。\n")
	return sb.String()
}

// isDateDir 校验目录名是否符合 YYYY-MM-DD 格式。
func isDateDir(name string) bool {
	if len(name) != 10 || name[4] != '-' || name[7] != '-' {
		return false
	}
	for i := 0; i < 10; i++ {
		if i == 4 || i == 7 {
			continue
		}
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	return true
}

// extractQuestionSummary 从分析报告文件名提取问题摘要。
// 文件名格式：HHMMSS_问题摘要.md
func extractQuestionSummary(fileName string) string {
	name := strings.TrimSuffix(fileName, ".md")
	idx := strings.Index(name, "_")
	if idx < 0 || idx+1 >= len(name) {
		return name
	}
	return name[idx+1:]
}

// truncateLines 将字符串截断到 maxLines 行，超出部分用 "... (已截断)" 标记。
func truncateLines(s string, maxLines int) string {
	if s == "" {
		return s
	}
	lines := strings.Split(s, "\n")
	if len(lines) <= maxLines {
		return s
	}
	return strings.Join(lines[:maxLines], "\n") + "\n... (已截断)\n"
}

// triggerPostTaskReflection 任务完成后基于规则检测触发反思。
//
// 信号检测（源自 SOUL.md P3 自动记忆信号 + 反编造原则）：
//  1. uncertainty_overuse: 回复中"可能/大概/应该/不确定/猜测"出现 ≥ 2 次
//  2. error_recovery: 回复中包含"抱歉/修正/重新分析/纠正/刚才说错"
//  3. user_emotion: 用户问题中包含"算了/没事/好的/不用了/凑合"等情绪词
//  4. long_response_no_tool: 长回复（>2000 字）但未提及工具/查询
//
// 命中任一信号即追加到 .learnings/LEARNINGS.md（LRN 模板）。
// 命中严重信号（uncertainty_overuse / long_response_no_tool）追加到 MEMORY.md 关键经验段。
// successfulToolCalls：本轮实际成功执行的工具调用次数（AgentTurnTrace.SuccessfulToolCallCount）。
// 长回复编造风险信号（long_response_no_tool）只在"确实一次工具都没调用"时才成立；
// 只要工具真实跑过，回复措辞里有没有"工具/查询/调用"字样都算已查证，
// 否则深度分析回复几乎必然误报，垃圾经验会刷爆 LEARNINGS.md / MEMORY.md。
func triggerPostTaskReflection(question, response string, mode Mode, rootDir string, successfulToolCalls int) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic in triggerPostTaskReflection: %v", r)
		}
	}()

	if strings.TrimSpace(response) == "" {
		return
	}

	if rootDir == "" {
		rootDir = deepAgentRootDir()
	}
	if rootDir == "" || rootDir == "." {
		return
	}

	signals := detectReflectionSignals(question, response, successfulToolCalls)
	if len(signals) == 0 {
		return
	}

	logger.SugaredLogger.Infof("触发任务后反思: mode=%s signals=%v question=%q",
		mode, signals, truncate(question, 60))

	// 追加或去重合并经验：同一问题（WHERE+WHY+归一化问题相同）反复触发时
	// 累计 Recurrence-Count 而非新增重复记录。merged=true 表示命中已有记录。
	merged, err := appendOrMergeLearning(rootDir, question, response, mode, signals)
	if err != nil {
		logger.SugaredLogger.Errorf("追加/合并经验到 LEARNINGS.md 失败: %v", err)
		return
	}
	if merged {
		logger.SugaredLogger.Infof("命中已有经验，Recurrence-Count 累计 (mode=%s signals=%v)", mode, signals)
	} else {
		logger.SugaredLogger.Infof("已沉淀新经验到 LEARNINGS.md (signals=%v)", signals)
	}

	// 严重信号（疑似编造数据 / 不确定表述过多）→ 同步到 MEMORY.md 关键经验段。
	// 仅同步新经验（未命中去重），避免同一教训反复命中关键信号导致 MEMORY.md 重复膨胀。
	if !merged && containsCriticalSignal(signals) {
		if err := appendMemoryIfCritical(rootDir, mode, signals, question); err != nil {
			logger.SugaredLogger.Errorf("追加 MEMORY.md 关键经验失败: %v", err)
		} else {
			logger.SugaredLogger.Infof("已同步严重教训到 MEMORY.md (signals=%v)", signals)
		}
	}
}

// positiveWords 正向反馈/满意度信号词（去噪：仅匹配明确表达满意/认可的词）。
var positiveWords = []string{
	"太有用了", "很有用", "很有帮助", "非常有帮助", "靠谱", "明白了", "清楚了",
	"正合我意", "正是我要", "非常好", "非常满意", "很满意", "谢谢", "感谢", "不错",
}

// detectPositiveSignals 检测用户正向反馈信号，命中任一满意词即视为满意。
func detectPositiveSignals(question string) []string {
	if strings.TrimSpace(question) == "" {
		return nil
	}
	for _, w := range positiveWords {
		if strings.Contains(question, w) {
			return []string{"positive_satisfaction"}
		}
	}
	return nil
}

// triggerPositiveReflection 任务完成后检测用户正向反馈并沉淀正向经验。
//
// 与 triggerPostTaskReflection 互补：负向信号学"错在哪"，正向信号学"什么对用户有用"。
// 命中满意信号时：
//   - 追加/合并到 LEARNINGS.md（signal=positive_satisfaction，Dedup-Key 含 positive）
//   - 记录一条隐式正向反馈（Rating=1）到 agent_feedback，供 P1 画像聚合器使用
//
// 仅在"新经验"（未命中去重）时记录隐式反馈，避免重复满意度反复入库膨胀。
func triggerPositiveReflection(question, response string, mode Mode, rootDir string) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic in triggerPositiveReflection: %v", r)
		}
	}()

	if strings.TrimSpace(question) == "" {
		return
	}
	if rootDir == "" {
		rootDir = deepAgentRootDir()
	}
	if rootDir == "" || rootDir == "." {
		return
	}

	signals := detectPositiveSignals(question)
	if len(signals) == 0 {
		return
	}

	logger.SugaredLogger.Infof("触发正向反思: mode=%s signals=%v question=%q",
		mode, signals, truncate(question, 60))

	merged, err := appendOrMergeLearning(rootDir, question, response, mode, signals)
	if err != nil {
		logger.SugaredLogger.Errorf("追加正向经验到 LEARNINGS.md 失败: %v", err)
		return
	}
	if merged {
		logger.SugaredLogger.Infof("命中已有正向经验，Recurrence-Count 累计 (mode=%s)", mode)
		return
	}
	logger.SugaredLogger.Infof("已沉淀新正向经验到 LEARNINGS.md (signals=%v)", signals)

	// 新经验时才记录隐式正向反馈，供画像学习使用（失败仅记日志，不阻断）
	if err := recordImplicitFeedback(question, response, mode, true); err != nil {
		logger.SugaredLogger.Warnf("记录隐式正向反馈失败（不影响主流程）: %v", err)
	}
}

// recordImplicitFeedback 将对话中的隐式信号记录为 agent_feedback。
// positive=true → Rating=1；否则 Rating=-1。question/response 截断存储控制体积。
func recordImplicitFeedback(question, response string, mode Mode, positive bool) error {
	rating := -1
	if positive {
		rating = 1
	}
	fb := &models.AgentFeedback{
		UserKey:    CurrentUserKey(""),
		Question:   truncate(question, 500),
		Response:   truncate(response, 2000),
		Rating:     rating,
		Mode:       string(mode),
		FeedbackAt: time.Now(),
	}
	return NewAgentFeedbackApi().SubmitFeedback(fb)
}

// detectReflectionSignals 检测反思信号，返回触发的信号列表。
// 输入：用户问题 + AI 回复 + 本轮成功工具调用数。检测基于关键词与长度规则，不调 LLM。
func detectReflectionSignals(question, response string, successfulToolCalls int) []string {
	var signals []string

	// 信号1: 不确定表述过多（去噪版）
	// 仅当回复中出现 ≥2 种【不同】的不确定性词才触发，而非按总出现次数计数。
	// 原实现按次数统计，"可能/应该"这类正常分析用语反复出现即误报；
	// 改为区分词种类后，需多种不同的不确定性词并存才判定为真实知识缺口。
	if countDistinctUncertaintyWords(response) >= 2 {
		signals = append(signals, "uncertainty_overuse")
	}

	// 信号2: 错误恢复痕迹（保持精确匹配）
	recoveryWords := []string{"抱歉", "修正", "重新分析", "纠正", "刚才说错", "之前说错", "更正", "说错了"}
	for _, w := range recoveryWords {
		if strings.Contains(response, w) {
			signals = append(signals, "error_recovery")
			break
		}
	}

	// 信号3: 用户情绪信号（去噪版）
	// 仅匹配明确的负面/不满表达，剔除"好的/没事/凑合"等中性常用词（误报率高）。
	emotionWords := []string{"算了", "不用了", "敷衍", "垃圾", "无语", "不满意", "太差了", "没用", "搞什么", "太烂了"}
	for _, w := range emotionWords {
		if strings.Contains(question, w) {
			signals = append(signals, "user_emotion")
			break
		}
	}

	// 信号4: 长回复但确实未查证（编造数据风险）
	// 用工具调用事实判定，而非回复措辞：只要本轮成功调用了任何工具，长回复即视为已查证。
	// 旧实现按回复中是否出现"工具/查询/调用"字样判断，深度分析回复几乎不含这些字样，
	// 导致该信号在每次长分析上误报，垃圾经验刷爆 LEARNINGS.md 与 MEMORY.md。
	if successfulToolCalls <= 0 &&
		len([]rune(response)) > 2000 &&
		!strings.Contains(response, "工具") &&
		!strings.Contains(response, "查询") &&
		!strings.Contains(response, "调用") {
		signals = append(signals, "long_response_no_tool")
	}

	return signals
}

// countDistinctUncertaintyWords 统计回复中出现的不确定性词【种类】数。
// 同一词重复出现（如"可能"多次）不代表真正的知识缺口；需多种不同的
// 不确定性词并存才更可信地反映"不确定表述过多"，从而显著降低误报。
func countDistinctUncertaintyWords(response string) int {
	uncertaintyWords := []string{"可能", "大概", "应该", "不确定", "猜测", "也许", "或许", "不一定", "难以判断", "有待观察"}
	seen := make(map[string]bool)
	for _, w := range uncertaintyWords {
		if strings.Contains(response, w) {
			seen[w] = true
		}
	}
	return len(seen)
}

// containsCriticalSignal 判断信号集是否包含严重信号。
// 严重信号：uncertainty_overuse（知识缺口）、long_response_no_tool（编造风险）。
func containsCriticalSignal(signals []string) bool {
	for _, s := range signals {
		if s == "long_response_no_tool" || s == "uncertainty_overuse" {
			return true
		}
	}
	return false
}

// formatLearning 按 LRN 模板格式化一条经验记录。
// recurrence 为出现次数（新记录为 1，去重合并时由调用方累计）；去重键 Dedup-Key
// 为模式级 WHERE+WHY，供 appendOrMergeLearning 匹配已有记录。
// 问题摘要压成单行并截断：问题可能携带整段 K 线模板，多行原样写入会把记录撑到数 KB。
func formatLearning(question, response string, mode Mode, signals []string, recurrence int, now time.Time) string {
	id := fmt.Sprintf("LRN-%s-%s", now.Format("20060102"), now.Format("150405"))
	runeLen := len([]rune(response))
	questionOneLine := strings.Join(strings.Fields(question), " ")

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("\n## [%s] reflection\n\n", id))
	sb.WriteString(fmt.Sprintf("**记录时间**: %s\n", now.Format(time.RFC3339)))
	sb.WriteString("**优先级**: medium\n")
	sb.WriteString("**状态**: candidate\n")
	sb.WriteString("**领域**: 通用\n\n")
	sb.WriteString("### 摘要\n")
	sb.WriteString(fmt.Sprintf("任务后反思自动触发，命中信号: %s。问题: %s；回复长度: %d 字符。\n",
		strings.Join(signals, ", "), truncate(questionOneLine, 100), runeLen))
	sb.WriteString("\n### 详情\n")
	sb.WriteString(fmt.Sprintf("- 模式: %s\n", mode))
	sb.WriteString(fmt.Sprintf("- 触发信号: %s\n", strings.Join(signals, ", ")))
	sb.WriteString("- 信号说明:\n")
	for _, s := range signals {
		sb.WriteString(fmt.Sprintf("  - %s: %s\n", s, signalDescription(s)))
	}
	sb.WriteString(fmt.Sprintf("- 问题摘要: %s\n", truncate(questionOneLine, 120)))
	sb.WriteString("\n### 建议行动\n")
	sb.WriteString("- 后续同类问题注意规避上述信号\n")
	sb.WriteString("- 如涉及数据准确性，下次务必先调用工具查询，不得凭记忆编造\n")
	sb.WriteString("- 若用户表达不满情绪，主动追问而非敷衍\n")
	sb.WriteString("\n### 病理键（v3.0必填）\n")
	sb.WriteString(fmt.Sprintf("- WHERE: %s\n", whereFromMode(mode)))
	sb.WriteString(fmt.Sprintf("- WHY: %s\n", whyFromSignals(signals)))
	sb.WriteString("\n### 元信息\n")
	sb.WriteString("- 来源: auto-reflection\n")
	sb.WriteString("- 相关文件: 无\n")
	sb.WriteString(fmt.Sprintf("- 标签: auto, %s\n", strings.Join(signals, ",")))
	sb.WriteString("- 参见: 无\n")
	sb.WriteString(fmt.Sprintf("- Pattern-Key: %s\n", id))
	sb.WriteString(fmt.Sprintf("- Recurrence-Count: %d\n", recurrence))
	sb.WriteString(fmt.Sprintf("- Dedup-Key: %s\n", computeDedupKey(mode, signals)))
	sb.WriteString(fmt.Sprintf("- First-Seen: %s\n", now.Format("2006-01-02")))
	sb.WriteString(fmt.Sprintf("- Last-Seen: %s\n", now.Format("2006-01-02")))
	sb.WriteString("- VFM: 50\n")
	sb.WriteString("\n---\n")
	return sb.String()
}

// signalDescription 返回信号的人类可读说明。
func signalDescription(s string) string {
	switch s {
	case "uncertainty_overuse":
		return "回复中出现 ≥ 2 种不确定性表述（可能/大概/应该等），存在知识缺口"
	case "error_recovery":
		return "回复中包含错误恢复痕迹（抱歉/修正/重新分析等），存在纠错信号"
	case "user_emotion":
		return "用户问题中包含负面情绪词（算了/不用了/不满意等），可能存在不满"
	case "long_response_no_tool":
		return "长回复（>2000字）但未提及工具调用，存在编造数据风险"
	case "positive_satisfaction":
		return "用户对回复表达满意（太有用了/靠谱/谢谢等），说明此类输出风格值得保留"
	}
	return s
}

// whereFromMode 将 Agent 模式映射到病理键 WHERE。
func whereFromMode(mode Mode) string {
	switch mode {
	case React:
		return "react_agent"
	case PlanExecute:
		return "plan_execute"
	case DeepAgents:
		return "deep_agents"
	}
	return "unknown"
}

// whyFromSignals 将信号集映射到病理键 WHY（取第一个匹配）。
func whyFromSignals(signals []string) string {
	for _, s := range signals {
		switch s {
		case "uncertainty_overuse":
			return "knowledge_gap"
		case "error_recovery":
			return "correction"
		case "user_emotion":
			return "emotion_misread"
		case "long_response_no_tool":
			return "data_fabrication_risk"
		case "positive_satisfaction":
			return "positive"
		}
	}
	return "auto"
}

// appendOrMergeLearning 追加或去重合并一条经验到 .learnings/LEARNINGS.md。
//
// 去重逻辑：按 Dedup-Key（模式级 WHERE + WHY）查找已有记录，
//   - 命中：累计该记录的 Recurrence-Count 并更新 Last-Seen，返回 merged=true
//   - 未命中：按 appendLearning 逻辑追加新记录（Recurrence-Count=1），返回 merged=false
//
// 调用方无需持锁；本函数内对 LEARNINGS.md 的 read→modify→write 全程持锁保证并发安全。
func appendOrMergeLearning(rootDir, question, response string, mode Mode, signals []string) (merged bool, err error) {
	selfEvolutionMu.Lock()
	defer selfEvolutionMu.Unlock()

	now := time.Now()
	dedupKey := computeDedupKey(mode, signals)

	path := filepath.Join(rootDir, learningsDirName, learningsFileName)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return false, fmt.Errorf("创建 .learnings 目录失败: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return false, fmt.Errorf("读取 LEARNINGS.md 失败: %w", err)
	}
	content := string(data)

	head, records := splitLearningsHead(content)
	for _, rec := range records {
		if extractDedupKey(rec) == dedupKey {
			updated := incrementRecurrence(rec, now)
			for i, r := range records {
				if r == rec {
					records[i] = updated
					break
				}
			}
			if err := os.WriteFile(path, []byte(rebuildLearnings(head, records)), 0o644); err != nil {
				return false, fmt.Errorf("更新 LEARNINGS.md 失败: %w", err)
			}
			return true, nil
		}
	}

	// 未命中：追加新记录
	learning := formatLearning(question, response, mode, signals, 1, now)
	if err := appendLearning(path, learning); err != nil {
		return false, err
	}
	pruneLearningsIfNeeded(path)
	return false, nil
}

// pruneLearningsIfNeeded 当 LEARNINGS.md 记录数超过 maxLearningsRecords 时，
// 把最旧记录归档到 .learnings/archive/LEARNINGS-pruned-YYYYMMDD.md（追加写），
// 文件只保留最近 maxLearningsRecords 条。归档失败时不改动原文件（宁大勿丢）。
// 调用方必须已持有 selfEvolutionMu。记录在文件内按时间先后排列（新记录插在尾部标记前），
// records[:cut] 即最旧记录。
func pruneLearningsIfNeeded(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	head, records := splitLearningsHead(string(data))
	if len(records) <= maxLearningsRecords {
		return
	}
	cut := len(records) - maxLearningsRecords
	pruned := records[:cut]
	kept := records[cut:]

	archDir := filepath.Join(filepath.Dir(path), "archive")
	if err := os.MkdirAll(archDir, 0o755); err != nil {
		logger.SugaredLogger.Warnf("创建经验归档目录失败，跳过修剪: %v", err)
		return
	}
	archPath := filepath.Join(archDir, fmt.Sprintf("LEARNINGS-pruned-%s.md", time.Now().Format("20060102")))
	f, err := os.OpenFile(archPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		logger.SugaredLogger.Warnf("打开经验归档文件失败，跳过修剪: %v", err)
		return
	}
	if _, err := f.WriteString(strings.Join(pruned, "")); err != nil {
		f.Close()
		logger.SugaredLogger.Warnf("写入经验归档失败，跳过修剪: %v", err)
		return
	}
	f.Close()
	if err := os.WriteFile(path, []byte(rebuildLearnings(head, kept)), 0o644); err != nil {
		logger.SugaredLogger.Warnf("修剪后回写 LEARNINGS.md 失败: %v", err)
		return
	}
	logger.SugaredLogger.Infof("LEARNINGS.md 超 %d 条，已归档最旧 %d 条到 %s", maxLearningsRecords, cut, archPath)
}

// computeDedupKey 生成经验去重键：WHERE + WHY（模式级）。
// 同一模式（agent 类型 + 失败根因）反复触发同一失败信号时合并为一条经验，
// Recurrence-Count 累计。不把问题文本编入键值：旧实现按"归一化问题"去重，
// 而用户问题几乎各不相同，去重形同虚设，LEARNINGS.md 被同模式记录刷到 MB 级；
// 且旧键把完整问题（含 K 线数据等数千字符模板）写进 Dedup-Key，单条记录即膨胀数 KB。
func computeDedupKey(mode Mode, signals []string) string {
	return whereFromMode(mode) + "|" + whyFromSignals(signals)
}

// extractDedupKey 从已有经验记录中读取 Dedup-Key（formatLearning 写入的元信息）。
// 旧记录（无该字段）返回空字符串，不会与新记录匹配，保证向后兼容。
func extractDedupKey(rec string) string {
	re := regexp.MustCompile(`(?m)^- Dedup-Key: (.+)$`)
	if m := re.FindStringSubmatch(rec); len(m) == 2 {
		return strings.TrimSpace(m[1])
	}
	return ""
}

// incrementRecurrence 将已有经验记录的 Recurrence-Count 加 1，并更新 Last-Seen 日期。
func incrementRecurrence(rec string, now time.Time) string {
	re := regexp.MustCompile(`(?m)^- Recurrence-Count: (\d+)$`)
	if m := re.FindStringSubmatch(rec); len(m) == 2 {
		if n, err := strconv.Atoi(m[1]); err == nil {
			rec = re.ReplaceAllString(rec, fmt.Sprintf("- Recurrence-Count: %d", n+1))
		}
	}
	reLS := regexp.MustCompile(`(?m)^- Last-Seen: .*$`)
	if reLS.MatchString(rec) {
		rec = reLS.ReplaceAllString(rec, fmt.Sprintf("- Last-Seen: %s", now.Format("2006-01-02")))
	}
	return rec
}

// appendLearning 追加一条经验到 LEARNINGS.md（追加新记录，不做去重）。
//
// 写入策略：读取全量 → 在 "<!-- 新记录追加在此处上方 -->" 标记前插入新记录 → 全量覆盖。
// 符合 mu-self-evolve 铁律：文件修改走 read → write 全量覆盖。
// 文件不存在时创建初始头部并追加记录。
func appendLearning(path string, learning string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("创建 .learnings 目录失败: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("读取 LEARNINGS.md 失败: %w", err)
	}

	content := string(data)
	var newContent string
	if strings.Contains(content, learningsMarker) {
		// 在标记前插入（保持标记位置）
		newContent = strings.Replace(content, learningsMarker, learning+"\n"+learningsMarker, 1)
	} else if content == "" {
		// 文件不存在或为空，初始化头部
		newContent = "# LEARNINGS.md — 经验沉淀库\n\n" +
			"> 本文件记录可复用的经验教训。\n\n" +
			learning + "\n" + learningsMarker + "\n"
	} else {
		// 无标记，直接追加到末尾
		newContent = content + "\n" + learning + "\n"
	}

	return os.WriteFile(path, []byte(newContent), 0o644)
}

// whyLessons 失败根因（WHY）→ 对策短语。
// LEARNINGS 注入行与 MEMORY.md 关键经验共用，保证注入的每条经验都带
// "下次怎么做"的行动指导，而非只报一个信号名（只有信号没有对策的经验不值得注入）。
var whyLessons = map[string]string{
	"knowledge_gap":         "先查证补缺，不凭记忆作答",
	"data_fabrication_risk": "先取数后落笔，关键数字标注来源与时间",
	"correction":            "纠错后复核根因，避免同类重演",
	"emotion_misread":       "先确认用户真实意图与情绪再输出",
	"positive":              "保留该输出风格",
}

// appendMemoryIfCritical 将严重教训以单行对策条目追加到 MEMORY.md 的"关键经验"段。
//
// 条目格式：- [模式] 信号标签 → 对策；示例: 问题摘要 (auto MM-DD)
// 只写模式级教训与问题示例，不写"回复长度"等簿记信息；同一模式+信号已存在条目时跳过
//（模式级去重已保证低频，此处兜底防止历史遗留重复行继续膨胀）。
// 严格遵守 MEMORY.md ≤ 80 行铁律：若已达上限，不追加并记录警告日志。
// 写入策略：读取全量 → 在 "## 关键经验" 标记后插入摘要 → 全量覆盖。
func appendMemoryIfCritical(rootDir string, mode Mode, signals []string, question string) error {
	path := filepath.Join(rootDir, memoryFileName)

	// 取第一个严重信号生成条目（一个模式一行，不逐信号展开）
	signal := ""
	for _, s := range signals {
		if s == "uncertainty_overuse" || s == "long_response_no_tool" {
			signal = s
			break
		}
	}
	lesson := whyLessons[whyFromSignals([]string{signal})]
	if lesson == "" {
		return nil
	}
	label := signal
	if l := learningSignalLabels[signal]; l != "" {
		label = l
	}
	linePrefix := fmt.Sprintf("- [%s] %s", whereFromMode(mode), label)

	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			return fmt.Errorf("读取 MEMORY.md 失败: %w", err)
		}
		// 文件不存在，创建初始结构
		data = []byte("# MEMORY.md — 长期记忆（≤80 行）\n\n## 工作区\n\n## 进化系统\n\n## 关键经验\n")
	}

	content := string(data)

	// 同模式+信号条目已存在 → 跳过（MEMORY.md 关键经验一段一个模式一条）
	if strings.Contains(content, linePrefix) {
		return nil
	}

	lines := strings.Split(content, "\n")
	if len(lines) >= memoryHardLimit {
		logger.SugaredLogger.Warnf("MEMORY.md 已达 %d 行，跳过追加（铁律 ≤80 行）", len(lines))
		return nil
	}

	memoryEntry := fmt.Sprintf("%s → %s；示例: %s (auto %s)",
		linePrefix, lesson, truncate(strings.Join(strings.Fields(question), " "), 60), time.Now().Format("01-02"))

	var newContent string
	if strings.Contains(content, memoryCriticalHead) {
		// 在 "## 关键经验" 后的下一行插入
		idx := strings.Index(content, memoryCriticalHead)
		endOfLine := strings.Index(content[idx:], "\n")
		if endOfLine < 0 {
			newContent = content + "\n" + memoryEntry + "\n"
		} else {
			insertPos := idx + endOfLine + 1
			newContent = content[:insertPos] + memoryEntry + "\n" + content[insertPos:]
		}
	} else {
		newContent = content + "\n" + memoryCriticalHead + "\n" + memoryEntry + "\n"
	}

	return os.WriteFile(path, []byte(newContent), 0o644)
}
