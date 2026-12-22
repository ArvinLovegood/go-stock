package compact

import (
	"fmt"
	"strings"
	"unicode"
)

func compactMarkdownTables(body string) string {
	lines := strings.Split(body, "\n")
	var b strings.Builder
	b.Grow(len(body))
	inFence := false
	for i := 0; i < len(lines); {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			inFence = !inFence
			writeCompactLine(&b, line)
			i++
			continue
		}
		if inFence || !isMarkdownTableRow(trim) {
			writeCompactLine(&b, strings.TrimRightFunc(line, unicode.IsSpace))
			i++
			continue
		}
		j := i
		for j < len(lines) && isMarkdownTableRow(strings.TrimSpace(lines[j])) {
			j++
		}
		rows := make([][]string, 0, j-i)
		for _, raw := range lines[i:j] {
			cells, ok := parseMarkdownRow(raw)
			if !ok || isMarkdownSeparator(cells) {
				continue
			}
			rows = append(rows, cells)
		}
		rows = dropEmptyColumns(rows)
		if len(rows) == 0 {
			i = j
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		for r, cells := range rows {
			if r > 0 {
				b.WriteByte('\n')
			}
			for c, cell := range cells {
				if c > 0 {
					b.WriteByte(',')
				}
				b.WriteString(csvCell(cell))
			}
		}
		i = j
	}
	return strings.TrimRight(b.String(), "\n")
}

func writeCompactLine(b *strings.Builder, line string) {
	if b.Len() > 0 {
		b.WriteByte('\n')
	}
	b.WriteString(line)
}

func parseMarkdownRow(line string) ([]string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "|") || strings.Count(t, "|") < 2 {
		return nil, false
	}
	// 只按未转义的 | 切分：单元格内的 \| 是字面竖线（生成端
	// formatIwencaiCell 正是这样转义的），误切会多出一列、后续列全错位。
	// \\ 保留原样且其后的 | 仍是分隔符，与 Markdown 渲染一致。
	var parts []string
	var cur strings.Builder
	endedWithDelimiter := false
	for i := 0; i < len(t); i++ {
		endedWithDelimiter = false
		switch {
		case t[i] == '\\' && i+1 < len(t) && t[i+1] == '|':
			cur.WriteByte('|')
			i++
		case t[i] == '\\' && i+1 < len(t) && t[i+1] == '\\':
			cur.WriteString(`\\`)
			i++
		case t[i] == '|':
			parts = append(parts, cur.String())
			cur.Reset()
			endedWithDelimiter = i == len(t)-1
		default:
			cur.WriteByte(t[i])
		}
	}
	parts = append(parts, cur.String())
	parts = parts[1:] // 行首 | 之前是空段
	if endedWithDelimiter && len(parts) > 0 {
		parts = parts[:len(parts)-1] // 行尾 | 之后是空段
	}
	cells := make([]string, len(parts))
	for i, p := range parts {
		cells[i] = tidyNumberCell(strings.TrimSpace(p))
	}
	return cells, true
}

func isMarkdownSeparator(cells []string) bool {
	if len(cells) == 0 {
		return false
	}
	sawDash := false
	for _, c := range cells {
		if c == "" {
			continue
		}
		for _, r := range c {
			if r != '-' && r != ':' {
				return false
			}
			if r == '-' {
				sawDash = true
			}
		}
	}
	return sawDash
}

func dropEmptyColumns(rows [][]string) [][]string {
	if len(rows) < 2 {
		return rows
	}
	width := 0
	for _, r := range rows {
		if len(r) > width {
			width = len(r)
		}
	}
	drop := make([]bool, width)
	for c := 0; c < width; c++ {
		empty := true
		for r := 1; r < len(rows); r++ {
			if c >= len(rows[r]) {
				continue
			}
			v := rows[r][c]
			if v != "" && v != "<nil>" && v != "null" && v != "NULL" {
				empty = false
				break
			}
		}
		drop[c] = empty
	}
	anyDrop := false
	for _, d := range drop {
		if d {
			anyDrop = true
			break
		}
	}
	if !anyDrop {
		return rows
	}
	out := make([][]string, len(rows))
	for i, r := range rows {
		kept := make([]string, 0, len(r))
		for c := 0; c < len(r); c++ {
			if c < width && drop[c] {
				continue
			}
			kept = append(kept, r[c])
		}
		out[i] = kept
	}
	return out
}

// isMarkdownTableRow 判断是否为 Markdown 管道表格行（表头或数据行）。
func isMarkdownTableRow(s string) bool {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, "|") {
		return false
	}
	return strings.Count(t, "|") >= 2
}

// collapseLongMarkdownTableRuns 将超长连续表格行折叠为「前若干行 + 占位 + 后若干行」，显著省 tokens。
func collapseLongMarkdownTableRuns(lines []string) []string {
	if len(lines) == 0 {
		return lines
	}
	const head, tail = 5, 5
	const minRun = 16
	res := make([]string, 0, len(lines))
	i := 0
	for i < len(lines) {
		if !isMarkdownTableRow(lines[i]) {
			res = append(res, lines[i])
			i++
			continue
		}
		start := i
		for i < len(lines) && isMarkdownTableRow(lines[i]) {
			i++
		}
		run := lines[start:i]
		if len(run) < minRun || len(run) <= head+tail {
			res = append(res, run...)
			continue
		}
		omit := len(run) - head - tail
		res = append(res, run[:head]...)
		res = append(res, fmt.Sprintf("…（省略 %d 行 markdown 表格）…", omit))
		res = append(res, run[len(run)-tail:]...)
	}
	return res
}
