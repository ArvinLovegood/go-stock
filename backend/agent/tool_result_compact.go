package agent

import (
	"encoding/json"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"go-stock/backend/data/toolkit"
)

func init() {
	// 旧的 OpenAI 工具循环不经过 Agent 中间件，在写入 tool 消息前做同一套无损压缩。
	toolkit.CompactToolContent = compactToolResultBody
}

// compactToolResult 无损压缩工具输出。
// 多行同构数据无论原来是 Markdown 表还是 JSON 对象数组，都收成 CSV（表头只写一次）。
// 单条或嵌套对象保持紧凑 JSON。不丢行。元数据前缀原样保留。
func compactToolResult(content string) string {
	meta, body := splitToolMetadataPrefix(content)
	compacted := compactToolResultBody(body)
	if compacted == body {
		return content
	}
	return joinToolMetadataAndBody(meta, compacted)
}

// compactToolResultBody 压缩工具正文。已经是紧凑 CSV / 普通文本时原样返回。
func compactToolResultBody(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	if strings.TrimSpace(body) == "" {
		return body
	}
	if compacted, ok := compactJSONText(body); ok {
		return compacted
	}
	return compactMarkdownTables(body)
}

// fitToolResultBody 在字节预算内尽量保留整段序列，而不是砍掉中间行。
// 先无损压缩；仍超限且能识别为时间序列时，较旧部分按周（分时按日）聚合、较新部分逐条保留；
// 再超限则等距抽样并保留首尾。没有可压缩表格时原样返回，交给调用方做文本压缩。
func fitToolResultBody(body string, maxBytes int) string {
	body = compactToolResultBody(body)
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

func compactJSONText(body string) (string, bool) {
	trimmed := strings.TrimSpace(body)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return "", false
	}
	dec := json.NewDecoder(strings.NewReader(trimmed))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return "", false
	}
	// 正文里 JSON 之后还有说明文字时不整段重写。
	var extra any
	if err := dec.Decode(&extra); err == nil {
		return "", false
	}
	pruned := pruneJSON(v)
	// 同构对象数组收成 CSV（字段名只写一次）。旁边的标量、嵌套对象原样保留。
	// 只有更短时才替换，数字只去掉末尾无意义的 0，不四舍五入。
	encoded := encodeJSONNode(pruned)
	if encoded != "" && len(encoded) < len(trimmed) {
		return encoded, true
	}
	return "", false
}

// encodeJSONNode 返回节点的最短无损文本：能缩短的表格用 CSV，否则用紧凑 JSON。
func encodeJSONNode(v any) string {
	if alt, ok := encodeJSONNodeShort(v); ok {
		return alt
	}
	b, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(b)
}

// encodeJSONNodeShort 在比紧凑 JSON 更短时返回 CSV / 分块文本。
func encodeJSONNodeShort(v any) (string, bool) {
	mini, err := json.Marshal(v)
	if err != nil {
		return "", false
	}
	alt, ok := encodeJSONAlt(v)
	if !ok || len(alt) >= len(mini) {
		return "", false
	}
	return alt, true
}

func encodeJSONAlt(v any) (string, bool) {
	switch t := v.(type) {
	case []any:
		return objectsToCSV(t)
	case map[string]any:
		return encodeObjectAlt(t)
	default:
		return "", false
	}
}

type jsonField struct {
	key   string
	body  string
	table bool
}

func encodeObjectAlt(m map[string]any) (string, bool) {
	if len(m) == 0 {
		return "", false
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	fields := make([]jsonField, 0, len(keys))
	shortened := false
	for _, k := range keys {
		if alt, ok := encodeJSONNodeShort(m[k]); ok {
			fields = append(fields, jsonField{key: k, body: alt, table: true})
			shortened = true
			continue
		}
		fields = append(fields, jsonField{key: k, body: formatScalarField(m[k])})
	}
	if !shortened {
		return "", false
	}
	tables := 0
	tableIdx := -1
	scalarsArePlain := true
	for i, f := range fields {
		if f.table {
			tables++
			tableIdx = i
			continue
		}
		if strings.ContainsAny(f.body, "\n{}[]") {
			scalarsArePlain = false
		}
	}
	// 同一层只有一张纯 CSV，其余是标量：表头前放一行标量，少一层括号。
	if tables == 1 && scalarsArePlain && isPureCSV(fields[tableIdx].body) {
		scalars := make([]string, 0, len(fields))
		if !isGenericListKey(fields[tableIdx].key) {
			scalars = append(scalars, "table="+fields[tableIdx].key)
		}
		for i, f := range fields {
			if i == tableIdx {
				continue
			}
			scalars = append(scalars, f.key+"="+f.body)
		}
		var b strings.Builder
		if len(scalars) > 0 {
			b.WriteString(strings.Join(scalars, " "))
			b.WriteByte('\n')
		}
		b.WriteString(fields[tableIdx].body)
		return b.String(), true
	}
	var b strings.Builder
	for i, f := range fields {
		if i > 0 {
			b.WriteByte('\n')
		}
		if f.table {
			if !isGenericListKey(f.key) || tables > 1 {
				b.WriteString(f.key)
				b.WriteByte('\n')
			}
			b.WriteString(f.body)
			continue
		}
		b.WriteString(f.key)
		b.WriteByte('=')
		b.WriteString(f.body)
	}
	return b.String(), true
}

func isPureCSV(s string) bool {
	line, _, _ := strings.Cut(s, "\n")
	return strings.Contains(line, ",") && !strings.Contains(line, "=")
}

func isGenericListKey(k string) bool {
	switch strings.ToLower(k) {
	case "data", "list", "rows", "items", "result", "records":
		return true
	default:
		return false
	}
}

func allJSONObjects(arr []any) bool {
	for _, item := range arr {
		if _, ok := item.(map[string]any); !ok {
			return false
		}
	}
	return true
}

func objectsToCSV(arr []any) (string, bool) {
	if len(arr) < 2 || !allJSONObjects(arr) {
		return "", false
	}
	keySet := make(map[string]struct{})
	var keys []string
	nested, filled := 0, 0
	rows := make([]map[string]any, len(arr))
	for i, item := range arr {
		m := item.(map[string]any)
		rows[i] = m
		for k, val := range m {
			filled++
			if _, ok := keySet[k]; !ok {
				keySet[k] = struct{}{}
				keys = append(keys, k)
			}
			if isNestedJSON(val) {
				nested++
			}
		}
	}
	if len(keys) == 0 {
		return "", false
	}
	if filled > 0 && nested*5 > filled {
		return "", false
	}
	// 各行键差太多时，CSV 的空列比「省略空键的 JSON」更长。
	avg := float64(filled) / float64(len(rows))
	if len(keys) >= 8 && avg < float64(len(keys))*0.5 {
		return "", false
	}
	sort.Strings(keys)
	var b strings.Builder
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(csvCell(k))
	}
	for _, row := range rows {
		b.WriteByte('\n')
		for i, k := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(csvCell(formatJSONCell(row[k])))
		}
	}
	return b.String(), true
}

func isNestedJSON(v any) bool {
	switch v.(type) {
	case map[string]any, []any:
		return true
	default:
		return false
	}
}

func formatScalarField(v any) string {
	s := formatJSONCell(v)
	if strings.ContainsAny(s, "\n\r{}[]") {
		b, err := json.Marshal(v)
		if err != nil {
			return s
		}
		return string(b)
	}
	return s
}

func formatJSONCell(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return tidyNumberCell(t)
	case bool:
		if t {
			return "true"
		}
		return "false"
	case json.Number:
		return tidyNumberCell(t.String())
	default:
		b, err := json.Marshal(t)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

func pruneJSON(v any) any {
	switch t := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(t))
		for k, val := range t {
			pv := pruneJSON(val)
			if isEmptyJSON(pv) {
				continue
			}
			m[k] = pv
		}
		return m
	case []any:
		arr := make([]any, 0, len(t))
		for _, val := range t {
			arr = append(arr, pruneJSON(val))
		}
		return arr
	default:
		return v
	}
}

func isEmptyJSON(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case string:
		return t == ""
	case map[string]any:
		return len(t) == 0
	case []any:
		return len(t) == 0
	default:
		return false
	}
}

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
	t = strings.Trim(t, "|")
	parts := strings.Split(t, "|")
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

// tidyNumberCell 只去掉小数末尾无意义的 0（12.3400 → 12.34）。
// 不按小数位四舍五入，避免价格、比率被改短后失真。日期、前导零代码原样保留。
func tidyNumberCell(s string) string {
	if s == "" || strings.ContainsAny(s, "/:eE ") {
		return s
	}
	rest := s
	neg := false
	if rest[0] == '-' {
		neg = true
		rest = rest[1:]
	}
	if rest == "" || strings.Contains(rest, "-") || strings.Count(rest, ".") > 1 {
		return s
	}
	if len(rest) > 1 && rest[0] == '0' && rest[1] != '.' {
		return s
	}
	if _, err := strconv.ParseFloat(s, 64); err != nil {
		return s
	}
	if !strings.Contains(rest, ".") {
		return s
	}
	rest = strings.TrimRight(rest, "0")
	rest = strings.TrimRight(rest, ".")
	if rest == "" || rest == "." {
		rest = "0"
	}
	if neg {
		if rest == "0" {
			return "0"
		}
		return "-" + rest
	}
	return rest
}

func csvCell(s string) string {
	if strings.ContainsAny(s, ",\"\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func formatNum(f float64) string {
	if math.Abs(f) < 1e15 && math.Abs(f-math.Round(f)) < 1e-6 {
		return strconv.FormatFloat(math.Round(f), 'f', 0, 64)
	}
	s := strconv.FormatFloat(f, 'f', 4, 64)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	return s
}

type csvBlock struct {
	start int
	end   int
}

func (b csvBlock) byteLen(lines []string) int {
	n := 0
	for i := b.start; i < b.end; i++ {
		n += len(lines[i])
		if i > b.start {
			n++
		}
	}
	return n
}

func findCSVBlocks(lines []string) []csvBlock {
	var blocks []csvBlock
	i := 0
	for i < len(lines) {
		if isSeriesNote(lines[i]) || !looksLikeCSVLine(lines[i]) {
			i++
			continue
		}
		width := len(splitCSV(lines[i]))
		if width < 2 {
			i++
			continue
		}
		j := i + 1
		for j < len(lines) && looksLikeCSVLine(lines[j]) && len(splitCSV(lines[j])) == width {
			j++
		}
		if j-i >= 4 {
			blocks = append(blocks, csvBlock{start: i, end: j})
		}
		i = j
	}
	return blocks
}

func looksLikeCSVLine(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "|") || strings.HasPrefix(t, "[") {
		return false
	}
	return strings.Contains(t, ",")
}

func largestCSVBlock(lines []string, blocks []csvBlock) int {
	best := 0
	bestLen := -1
	for i, b := range blocks {
		n := b.byteLen(lines)
		if n > bestLen {
			best = i
			bestLen = n
		}
	}
	return best
}

func isSeriesNote(line string) bool {
	return strings.HasPrefix(strings.TrimSpace(line), "# n=")
}

// shrinkCSVBlock 把一块 CSV（首行为表头）压进 targetBytes。
func shrinkCSVBlock(lines []string, targetBytes int) string {
	if len(lines) == 0 {
		return ""
	}
	header := lines[0]
	rows := append([]string(nil), lines[1:]...)
	note := ""
	if aggRows, aggNote, ok := aggregateSeries(header, rows); ok {
		rows = aggRows
		note = aggNote
		if len(encodeCSVBlock(header, rows, note)) <= targetBytes {
			return encodeCSVBlock(header, rows, note)
		}
	}
	return sampleCSVBlock(header, rows, targetBytes, note)
}

func encodeCSVBlock(header string, rows []string, note string) string {
	var b strings.Builder
	if note != "" {
		b.WriteString(note)
		b.WriteByte('\n')
	}
	b.WriteString(header)
	for _, r := range rows {
		b.WriteByte('\n')
		b.WriteString(r)
	}
	return b.String()
}

func sampleCSVBlock(header string, rows []string, targetBytes int, note string) string {
	if len(rows) == 0 {
		return encodeCSVBlock(header, rows, note)
	}
	keep := len(rows)
	for keep > 2 && len(encodeCSVBlock(header, pickEven(rows, keep), sampleNote(len(rows), keep, note))) > targetBytes {
		keep = keep * 3 / 4
		if keep < 2 {
			keep = 2
		}
	}
	picked := pickEven(rows, keep)
	return encodeCSVBlock(header, picked, sampleNote(len(rows), len(picked), note))
}

func sampleNote(total, shown int, prev string) string {
	if shown >= total && prev != "" {
		return prev
	}
	note := "# n=" + strconv.Itoa(total) + " shown=" + strconv.Itoa(shown) + " sample=even 等距抽样且保留首尾"
	if prev != "" {
		return prev + "; " + note
	}
	return note
}

func pickEven(rows []string, keep int) []string {
	n := len(rows)
	if keep >= n {
		return rows
	}
	if keep <= 1 {
		return []string{rows[n-1]}
	}
	idx := make([]int, 0, keep)
	for i := 0; i < keep; i++ {
		pos := i * (n - 1) / (keep - 1)
		if len(idx) > 0 && idx[len(idx)-1] == pos {
			continue
		}
		idx = append(idx, pos)
	}
	if idx[len(idx)-1] != n-1 {
		idx = append(idx, n-1)
	}
	out := make([]string, len(idx))
	for i, p := range idx {
		out[i] = rows[p]
	}
	return out
}

type colIndex struct {
	date   int
	open   int
	high   int
	low    int
	close  int
	volume int
	amount int
	symbol int
}

func detectColumns(header string) (colIndex, bool) {
	cells := splitCSV(header)
	idx := colIndex{date: -1, open: -1, high: -1, low: -1, close: -1, volume: -1, amount: -1, symbol: -1}
	for i, raw := range cells {
		name := strings.TrimSpace(raw)
		lower := strings.ToLower(name)
		switch {
		case idx.date < 0 && (lower == "date" || lower == "day" || lower == "time" || strings.Contains(name, "日期") || strings.Contains(name, "时间")):
			idx.date = i
		case idx.open < 0 && (lower == "open" || strings.Contains(name, "开盘")):
			idx.open = i
		case idx.high < 0 && (lower == "high" || strings.Contains(name, "最高")):
			idx.high = i
		case idx.low < 0 && (lower == "low" || strings.Contains(name, "最低")):
			idx.low = i
		case idx.close < 0 && (lower == "close" || strings.Contains(name, "收盘")):
			idx.close = i
		case idx.volume < 0 && (lower == "volume" || lower == "vol" || strings.Contains(name, "成交量")):
			idx.volume = i
		case idx.amount < 0 && (lower == "amount" || strings.Contains(name, "成交额")):
			idx.amount = i
		case idx.symbol < 0 && (lower == "stockcode" || lower == "code" || lower == "symbol" || strings.Contains(name, "代码")):
			idx.symbol = i
		}
	}
	if idx.date < 0 || (idx.open < 0 && idx.close < 0) {
		return idx, false
	}
	return idx, true
}

type seriesRow struct {
	line   string
	cells  []string
	date   time.Time
	symbol string
}

func aggregateSeries(header string, rows []string) ([]string, string, bool) {
	idx, ok := detectColumns(header)
	if !ok || len(rows) < 12 {
		return nil, "", false
	}
	parsed := make([]seriesRow, 0, len(rows))
	dated := 0
	for _, line := range rows {
		cells := splitCSV(line)
		sr := seriesRow{line: line, cells: cells, symbol: cellAt(cells, idx.symbol)}
		if t, ok := parseSeriesDate(cellAt(cells, idx.date)); ok {
			sr.date = t
			dated++
		}
		parsed = append(parsed, sr)
	}
	if dated*5 < len(rows)*3 { // 至少 60% 行能解析出日期
		return nil, "", false
	}

	order := make([]string, 0, 2)
	groups := map[string][]seriesRow{}
	for _, sr := range parsed {
		if _, ok := groups[sr.symbol]; !ok {
			order = append(order, sr.symbol)
		}
		groups[sr.symbol] = append(groups[sr.symbol], sr)
	}

	var out []string
	totalOld := 0
	totalShownOld := 0
	keepRecent := 0
	mode := ""
	for _, sym := range order {
		g := groups[sym]
		aggRows, oldN, shownOld, recent, unit := aggregateOneSeries(g, idx)
		out = append(out, aggRows...)
		totalOld += oldN
		totalShownOld += shownOld
		if recent > keepRecent {
			keepRecent = recent
		}
		mode = unit
	}
	if totalShownOld >= totalOld || mode == "" {
		return nil, "", false
	}
	note := "# n=" + strconv.Itoa(len(rows)) + " shown=" + strconv.Itoa(len(out)) +
		" agg=" + mode + " keep_recent=" + strconv.Itoa(keepRecent) + " " + aggHint(mode)
	return out, note, true
}

func aggHint(mode string) string {
	if mode == "day" {
		return "较早分时按日合并(开=首 高=最大 低=最小 收=末 量=和)"
	}
	return "较早K线按周合并(开=首 高=最大 低=最小 收=末 量=和)"
}

func aggregateOneSeries(rows []seriesRow, idx colIndex) (out []string, oldN, shownOld, keepRecent int, unit string) {
	sortable := make([]seriesRow, 0, len(rows))
	var undated []seriesRow
	for _, r := range rows {
		if r.date.IsZero() {
			undated = append(undated, r)
			continue
		}
		sortable = append(sortable, r)
	}
	if len(sortable) < 12 {
		lines := make([]string, len(rows))
		for i, r := range rows {
			lines[i] = r.line
		}
		return lines, 0, 0, len(rows), ""
	}
	newerAtEnd := !sortable[0].date.After(sortable[len(sortable)-1].date)
	if !newerAtEnd {
		for i, j := 0, len(sortable)-1; i < j; i, j = i+1, j-1 {
			sortable[i], sortable[j] = sortable[j], sortable[i]
		}
	}
	unit = "week"
	if intradaySeries(sortable) {
		unit = "day"
	}
	keepRecent = 48
	if unit == "day" {
		keepRecent = 80
	}
	if keepRecent > len(sortable)/2 {
		keepRecent = len(sortable) / 2
	}
	if keepRecent < 8 {
		keepRecent = 8
	}
	old := sortable[:len(sortable)-keepRecent]
	recent := sortable[len(sortable)-keepRecent:]
	folded := foldBars(old, idx, unit)
	out = make([]string, 0, len(folded)+len(recent)+len(undated))
	out = append(out, folded...)
	for _, r := range recent {
		out = append(out, r.line)
	}
	for _, r := range undated {
		out = append(out, r.line)
	}
	return out, len(old), len(folded), keepRecent, unit
}

func intradaySeries(rows []seriesRow) bool {
	if len(rows) < 16 {
		return false
	}
	days := map[string]int{}
	for _, r := range rows {
		days[r.date.Format("2006-01-02")]++
	}
	return len(rows) >= len(days)*4
}

func foldBars(rows []seriesRow, idx colIndex, unit string) []string {
	if len(rows) == 0 {
		return nil
	}
	var out []string
	var bucket []seriesRow
	var key string
	flush := func() {
		if len(bucket) == 0 {
			return
		}
		out = append(out, mergeBars(bucket, idx, unit))
		bucket = bucket[:0]
	}
	for _, r := range rows {
		k := bucketKey(r.date, unit)
		if key == "" {
			key = k
		}
		if k != key {
			flush()
			key = k
		}
		bucket = append(bucket, r)
	}
	flush()
	return out
}

func bucketKey(t time.Time, unit string) string {
	if unit == "day" {
		return t.Format("2006-01-02")
	}
	return weekStart(t).Format("2006-01-02")
}

func weekStart(t time.Time) time.Time {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.Local)
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	return t.AddDate(0, 0, -(wd - 1))
}

func mergeBars(bucket []seriesRow, idx colIndex, unit string) string {
	base := append([]string(nil), bucket[0].cells...)
	width := len(base)
	for _, r := range bucket {
		if len(r.cells) > width {
			width = len(r.cells)
		}
	}
	for len(base) < width {
		base = append(base, "")
	}
	start := bucket[0].date
	if unit == "week" {
		start = weekStart(start)
	} else {
		start = time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.Local)
	}
	if idx.date >= 0 && idx.date < len(base) {
		base[idx.date] = start.Format("2006-01-02")
	}
	setFirst := func(col int) {
		if col < 0 || col >= len(base) {
			return
		}
		for _, r := range bucket {
			v := cellAt(r.cells, col)
			if v != "" && v != "<nil>" {
				base[col] = v
				return
			}
		}
	}
	setLast := func(col int) {
		if col < 0 || col >= len(base) {
			return
		}
		for i := len(bucket) - 1; i >= 0; i-- {
			v := cellAt(bucket[i].cells, col)
			if v != "" && v != "<nil>" {
				base[col] = v
				return
			}
		}
	}
	setExtreme := func(col int, wantMax bool) {
		if col < 0 {
			return
		}
		var best float64
		found := false
		for _, r := range bucket {
			f, ok := parseNum(cellAt(r.cells, col))
			if !ok {
				continue
			}
			if !found || (wantMax && f > best) || (!wantMax && f < best) {
				best = f
				found = true
			}
		}
		if found && col < len(base) {
			base[col] = formatNum(best)
		}
	}
	setSum := func(col int) {
		if col < 0 {
			return
		}
		sum := 0.0
		found := false
		for _, r := range bucket {
			f, ok := parseNum(cellAt(r.cells, col))
			if !ok {
				continue
			}
			sum += f
			found = true
		}
		if found && col < len(base) {
			base[col] = formatNum(sum)
		}
	}
	setFirst(idx.open)
	setExtreme(idx.high, true)
	setExtreme(idx.low, false)
	setLast(idx.close)
	setSum(idx.volume)
	setSum(idx.amount)
	for c := 0; c < len(base); c++ {
		if c == idx.date || c == idx.open || c == idx.high || c == idx.low || c == idx.close || c == idx.volume || c == idx.amount || c == idx.symbol {
			continue
		}
		setLast(c)
	}
	var b strings.Builder
	for i, cell := range base {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(csvCell(cell))
	}
	return b.String()
}

func cellAt(cells []string, i int) string {
	if i < 0 || i >= len(cells) {
		return ""
	}
	return cells[i]
}

func parseSeriesDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, false
	}
	layouts := []string{
		"2006-01-02",
		"2006/01/02",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006/01/02 15:04:05",
		"20060102",
	}
	for _, layout := range layouts {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			return t, true
		}
	}
	if len(s) >= 10 {
		if t, err := time.ParseInLocation("2006-01-02", s[:10], time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func parseNum(s string) (float64, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "%")
	s = strings.ReplaceAll(s, ",", "")
	if s == "" || s == "<nil>" || strings.EqualFold(s, "null") {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	return f, true
}

func splitCSV(line string) []string {
	var cells []string
	var cur strings.Builder
	inQuote := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if inQuote {
			if ch == '"' {
				if i+1 < len(line) && line[i+1] == '"' {
					cur.WriteByte('"')
					i++
					continue
				}
				inQuote = false
				continue
			}
			cur.WriteByte(ch)
			continue
		}
		switch ch {
		case '"':
			inQuote = true
		case ',':
			cells = append(cells, cur.String())
			cur.Reset()
		default:
			cur.WriteByte(ch)
		}
	}
	cells = append(cells, cur.String())
	return cells
}
