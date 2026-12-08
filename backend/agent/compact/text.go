package compact

import (
	"strings"
	"unicode/utf8"
)

// CompressText 按字节预算压缩文本：优先保留标题与摘要，其次数据与其它；
// 摘要/数据/其它在截断时优先保留尾部（工具输出常见「结论在后」）。
// 参数 maxBytes 为 UTF-8 字节上限（调用方如 StepResult 按字节给预算）。
func CompressText(content string, maxBytes int) string {
	if maxBytes <= 0 {
		return content
	}

	metaLines, body := SplitMetadataPrefix(content)
	metaBytes := 0
	if len(metaLines) > 0 {
		metaBytes = len(JoinMetadataAndBody(metaLines, ""))
		if metaBytes >= maxBytes {
			return safeTruncateString(JoinMetadataAndBody(metaLines, ""), maxBytes)
		}
	}
	bodyBudget := maxBytes - metaBytes
	if bodyBudget < 1 {
		bodyBudget = 1
	}

	// 先把 Markdown 表压成 CSV，再去掉空行/装饰行。表格行是否抽样由 FitBody
	// 按预算决定，避免没超预算就把中间行丢掉。
	body = Body(body)
	lines := normalizeCompressLines(body)
	if len(lines) == 0 {
		return JoinMetadataAndBody(metaLines, "")
	}

	var normJoined strings.Builder
	for i, ln := range lines {
		if i > 0 {
			normJoined.WriteByte('\n')
		}
		normJoined.WriteString(ln)
	}
	nj := normJoined.String()
	if len(nj) <= bodyBudget {
		return JoinMetadataAndBody(metaLines, nj)
	}
	if fitted := FitBody(nj, bodyBudget); len(fitted) < len(nj) {
		if len(fitted) <= bodyBudget {
			return JoinMetadataAndBody(metaLines, fitted)
		}
		// 聚合/抽样后仍超预算时，后续按行取舍基于更短的正文，避免退回未压缩的大表。
		lines = normalizeCompressLines(fitted)
	}

	var headers, dataLines, summaryLines, otherLines []string
	for _, line := range lines {
		switch {
		case isHeaderLine(line):
			headers = append(headers, line)
		case isDataLine(line) || isSupplementaryFactLine(line):
			dataLines = append(dataLines, line)
		case isSummaryLine(line):
			summaryLines = append(summaryLines, line)
		default:
			otherLines = append(otherLines, line)
		}
	}

	result := make([]string, 0, len(lines))
	used := 0
	tryAdd := func(parts []string) bool {
		for _, p := range parts {
			need := len(p)
			if used > 0 {
				need++
			}
			if used+need > bodyBudget {
				return false
			}
			result = append(result, p)
			used += need
		}
		return true
	}

	// 1) 标题：保留前缀，且单独设上限，避免大量「#」标题占满预算
	headerCap := bodyBudget / 5
	if headerCap > 1000 {
		headerCap = 1000
	}
	if headerCap < 120 && len(headers) > 0 {
		headerCap = min(bodyBudget/3, 400)
	}
	tryAdd(smartTruncateLines(headers, headerCap))

	remaining := bodyBudget - used
	if remaining < 1 {
		return JoinMetadataAndBody(metaLines, strings.Join(result, "\n"))
	}

	// 2) 摘要：约 35% 剩余预算，从尾部取（「综上所述」等常出现在末尾）
	summaryBudget := max(1, remaining*35/100)
	if len(summaryLines) > 0 && summaryBudget < 80 {
		summaryBudget = min(remaining, 240)
	}
	tryAdd(smartTruncateLinesFromEnd(summaryLines, summaryBudget))

	remaining = bodyBudget - used
	if remaining < 1 {
		out := strings.Join(result, "\n")
		if len(out) > bodyBudget {
			out = safeTruncateString(out, bodyBudget)
		}
		return JoinMetadataAndBody(metaLines, out)
	}

	// 3) 数据行：约 55% 剩余预算，从尾部取（最新行情/指标常靠后）
	dataBudget := max(1, remaining*55/100)
	if len(dataLines) > 0 && dataBudget < 80 {
		dataBudget = min(remaining, 320)
	}
	tryAdd(smartTruncateLinesFromEnd(dataLines, dataBudget))

	remaining = bodyBudget - used
	if remaining > 48 {
		tryAdd(smartTruncateLinesFromEnd(otherLines, remaining))
	}

	finalContent := strings.Join(result, "\n")
	if len(finalContent) > bodyBudget {
		finalContent = safeTruncateString(finalContent, bodyBudget)
	}
	return JoinMetadataAndBody(metaLines, finalContent)
}

// safeTruncateString 安全地截断字符串，确保不会破坏UTF-8编码的中文字符
func safeTruncateString(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}

	// 找到最接近maxBytes的UTF-8字符边界
	for i := maxBytes; i > maxBytes-4 && i >= 0; i-- {
		if utf8.ValidString(s[:i]) {
			if i < len(s) {
				return s[:i] + "...(已截断)"
			}
			return s[:i]
		}
	}

	// 如果找不到合适的边界，返回安全的前缀
	return s[:maxBytes-10] + "...(已截断)"
}

// normalizeCompressLines 按行切分、去掉空行与装饰行，并对「自由文本」连续重复行去重。
//
// 表格 / CSV 数据行不去重：每行是一个时间点或一条记录，两行完全一样（停牌、一字板、
// 无成交时段）本身就是信息；静默删掉会让模型以为那段时间只有一个数据点。
// 数据行的体积由 FitBody 的聚合 / 抽样处理，那里才有明确的标注。
func normalizeCompressLines(content string) []string {
	raw := strings.Split(content, "\n")
	out := make([]string, 0, len(raw))
	var last string
	for _, line := range raw {
		t := strings.TrimSpace(line)
		if t == "" || isSkippableNoiseLine(t) {
			continue
		}
		if t == last && !looksLikeCSVLine(t) {
			continue
		}
		last = t
		out = append(out, t)
	}
	return out
}

// isSupplementaryFactLine 将未命中 isDataLine 但含日期/证券代码/金额 等事实的行并入数据类，便于尾部保留策略覆盖。
func isSupplementaryFactLine(s string) bool {
	if len(s) > 260 {
		return false
	}
	if containsApproxISODate(s) {
		return true
	}
	if maxConsecutiveDigitRun(s) >= 6 {
		return true
	}
	if strings.Contains(s, "元") && containsNumbers(s) {
		return true
	}
	return false
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

// containsApproxISODate 检测 YYYY-MM-DD 形式日期子串。
func containsApproxISODate(s string) bool {
	for i := 0; i+10 <= len(s); i++ {
		if !isASCIIDigit(s[i]) {
			continue
		}
		if isASCIIDigit(s[i+1]) && isASCIIDigit(s[i+2]) && isASCIIDigit(s[i+3]) &&
			s[i+4] == '-' &&
			isASCIIDigit(s[i+5]) && isASCIIDigit(s[i+6]) &&
			s[i+7] == '-' &&
			isASCIIDigit(s[i+8]) && isASCIIDigit(s[i+9]) {
			return true
		}
	}
	return false
}

func maxConsecutiveDigitRun(s string) int {
	best, cur := 0, 0
	for _, r := range s {
		if r >= '0' && r <= '9' {
			cur++
			if cur > best {
				best = cur
			}
		} else {
			cur = 0
		}
	}
	return best
}

// isSkippableNoiseLine 过滤对语义贡献极小的行（Markdown 装饰、分隔线等）。
func isSkippableNoiseLine(s string) bool {
	if len(s) > 120 {
		return false
	}
	switch {
	case strings.HasPrefix(s, "```"):
		return true
	case strings.HasPrefix(s, "---") && strings.Trim(s, "-") == "":
		return true
	case strings.HasPrefix(s, "***") && strings.Trim(s, "*") == "":
		return true
	case strings.HasPrefix(s, "___") && strings.Trim(s, "_") == "":
		return true
	}
	// 仅由 | - : 空格构成的 Markdown 表格分隔行
	allSep := true
	for _, r := range s {
		switch r {
		case '|', '-', ':', ' ', '\t':
		default:
			allSep = false
			break
		}
	}
	// 至少 8 字符，避免把 Markdown 列表项「- x」或短横线误判为表格分隔行
	return allSep && strings.Contains(s, "-") && len(s) >= 8
}

// isHeaderLine 判断是否为标题行
func isHeaderLine(line string) bool {
	// 包含常见标题关键词
	headerKeywords := []string{
		"分析", "结论", "建议", "总结", "评估", "预测", "风险", "机会",
		"价格", "涨跌", "涨幅", "成交量", "市值", "市盈率", "市净率",
		"营收", "利润", "增长率", "ROE", "ROA", "毛利率", "净利率",
	}

	for _, keyword := range headerKeywords {
		if strings.Contains(line, keyword) && len(line) < 100 {
			return true
		}
	}

	// 包含数字+单位的行（通常是关键指标）
	if containsKeyMetrics(line) {
		return true
	}

	return false
}

// isDataLine 判断是否为数据行
func isDataLine(line string) bool {
	// Markdown 表格行（以 | 开头，工具返回的常见格式）
	trimmed := strings.TrimSpace(line)
	if strings.HasPrefix(trimmed, "|") && strings.Contains(trimmed, "|") {
		return true
	}
	// 包含数字和百分比的行
	return strings.Contains(line, "%") ||
		strings.Contains(line, "亿元") ||
		strings.Contains(line, "万元") ||
		(strings.Count(line, " ") > 2 && containsNumbers(line))
}

// isSummaryLine 判断是否为摘要行
func isSummaryLine(line string) bool {
	summaryKeywords := []string{
		"总体", "整体", "综合", "综上所述", "总体来看", "整体而言",
		"建议", "推荐", "关注", "警惕", "规避",
	}

	for _, keyword := range summaryKeywords {
		if strings.Contains(line, keyword) {
			return true
		}
	}
	return false
}

// containsKeyMetrics 检查是否包含关键指标
func containsKeyMetrics(line string) bool {
	metrics := []string{
		"市盈率", "市净率", "ROE", "ROA", "毛利率", "净利率",
		"营收", "利润", "增长率", "股价", "市值", "成交量",
	}

	for _, metric := range metrics {
		if strings.Contains(line, metric) {
			return true
		}
	}
	return false
}

// containsNumbers 检查是否包含数字
func containsNumbers(line string) bool {
	for _, r := range line {
		if r >= '0' && r <= '9' {
			return true
		}
	}
	return false
}

// smartTruncateLines 智能截断行列表
func smartTruncateLines(lines []string, maxBytes int) []string {
	var result []string
	var currentSize int

	for _, line := range lines {
		if currentSize+len(line) > maxBytes {
			break
		}
		result = append(result, line)
		currentSize += len(line) + 1 // +1 for newline
	}

	return result
}

// smartTruncateLinesFromEnd 从列表尾部向前累加行，直到达到 maxBytes（含行间换行），
// 适合保留工具输出末尾的结论与最新数据。
func smartTruncateLinesFromEnd(lines []string, maxBytes int) []string {
	if maxBytes <= 0 || len(lines) == 0 {
		return nil
	}
	var result []string
	currentSize := 0
	for i := len(lines) - 1; i >= 0; i-- {
		line := lines[i]
		lineLen := len(line)
		if len(result) > 0 {
			lineLen++ // newline before existing block
		}
		if currentSize+lineLen > maxBytes {
			break
		}
		result = append([]string{line}, result...)
		currentSize += lineLen
	}
	return result
}
