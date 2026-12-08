// Package compact 收拢「工具输出正文的压缩与预算内适配」这一层纯算法：
//
//   - 无损压缩：Markdown 表 / 同构 JSON 对象数组 → CSV（表头只写一次），其余 → 紧凑 JSON；
//   - 有损适配：超预算时对时间序列按周（分时按日）聚合、较新部分逐条保留，再超限则等距抽样；
//   - 文本压缩：按标题 / 摘要 / 数据 / 其它分类，在字节预算内优先保留结论与最新数据；
//   - 分级压缩：PlanExecute 中较早步骤更强压缩（StepResult）。
//
// 本包只依赖标准库：不 import agent、也不 import data/toolkit。
// 需要把本包接到 toolkit.CompactToolContent 之类的外部钩子上，由 agent 包做桥接，
// 避免算法层反过来依赖数据层。

package compact

import (
	"strings"
)

// Result 无损压缩工具输出。
// 多行同构数据无论原来是 Markdown 表还是 JSON 对象数组，都收成 CSV（表头只写一次）。
// 单条或嵌套对象保持紧凑 JSON。不丢行。元数据前缀原样保留。
func Result(content string) string {
	meta, body := SplitMetadataPrefix(content)
	compacted := Body(body)
	if compacted == body {
		return content
	}
	return JoinMetadataAndBody(meta, compacted)
}

// Body 压缩工具正文。已经是紧凑 CSV / 普通文本时原样返回。
func Body(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if strings.TrimSpace(body) == "" {
		return body
	}
	if compacted, ok := compactJSONText(body); ok {
		return compacted
	}
	return compactMarkdownTables(body)
}

// FitBody 在字节预算内尽量保留整段序列，而不是砍掉中间行。
// 先无损压缩；仍超限且能识别为时间序列时，较旧部分按周（分时按日）聚合、较新部分逐条保留；
// 再超限则等距抽样并保留首尾。没有可压缩表格时原样返回，交给调用方做文本压缩。
func FitBody(body string, maxBytes int) string {
	body = Body(body)
	if maxBytes <= 0 || len(body) <= maxBytes {
		return body
	}
	lines := strings.Split(body, "\n")
	for guard := 0; guard < 6; guard++ {
		total := len(strings.Join(lines, "\n"))
		if total <= maxBytes {
			return strings.Join(lines, "\n")
		}
		blocks := findCSVBlocks(lines)
		if len(blocks) == 0 {
			return strings.Join(lines, "\n")
		}
		bi := largestCSVBlock(lines, blocks)
		b := blocks[bi]
		start := b.start
		if start > 0 && isSeriesNote(lines[start-1]) {
			start--
		}
		overflow := total - maxBytes
		target := b.byteLen(lines) - overflow - 4
		if target < 64 {
			target = 64
		}
		replacement := shrinkCSVBlock(lines[b.start:b.end], target)
		if replacement == strings.Join(lines[start:b.end], "\n") {
			return strings.Join(lines, "\n")
		}
		replLines := strings.Split(replacement, "\n")
		next := make([]string, 0, len(lines)-(b.end-start)+len(replLines))
		next = append(next, lines[:start]...)
		next = append(next, replLines...)
		next = append(next, lines[b.end:]...)
		lines = next
	}
	return strings.Join(lines, "\n")
}
