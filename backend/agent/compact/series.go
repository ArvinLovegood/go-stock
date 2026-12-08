package compact

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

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

// LooksLikeTable 判断正文里是否含可识别的表格/数值序列块（≥4 行、列数一致的多行 CSV）。
// 上层据此决定是否值得走 LLM 摘要：数值序列宁可聚合/抽样，也不该被摘要抹平。
func LooksLikeTable(body string) bool {
	return len(findCSVBlocks(strings.Split(body, "\n"))) > 0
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
	for keep > 2 && len(encodeCSVBlock(header, pickEven(header, rows, keep), sampleNote(len(rows), keep, note))) > targetBytes {
		keep = keep * 3 / 4
		if keep < 2 {
			keep = 2
		}
	}
	picked := pickEven(header, rows, keep)
	return encodeCSVBlock(header, picked, sampleNote(len(rows), len(picked), note))
}

func sampleNote(total, shown int, prev string) string {
	if shown >= total && prev != "" {
		return prev
	}
	note := "# n=" + strconv.Itoa(total) + " shown=" + strconv.Itoa(shown) + " sample=even 等距抽样，保留首尾与最高/最低所在行"
	if prev != "" {
		return prev + "; " + note
	}
	return note
}

// pickEven 等距抽样，但强制并入最高价最高、最低价最低所在的行。
// 纯等距抽样可能整段跳过极值所在的那一周（或那一天），于是「过去一年最高价」
// 会给出偏低的数字，除非极值恰好落在首尾。
func pickEven(header string, rows []string, keep int) []string {
	n := len(rows)
	if keep >= n {
		return rows
	}
	if keep < 2 {
		keep = 2
	}
	idx := make([]int, 0, keep+2)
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
	idx = append(idx, extremeRowIndices(header, rows)...)
	sort.Ints(idx)
	uniq := dedupeInts(idx)
	out := make([]string, 0, len(uniq))
	for _, p := range uniq {
		out = append(out, rows[p])
	}
	return out
}

// extremeRowIndices 返回最高价最大、最低价最小的行下标，供抽样强制保留。
// 识别不出 high/low 列（非行情序列）时返回空，抽样行为不变。
func extremeRowIndices(header string, rows []string) []int {
	idx, ok := detectColumns(header)
	if !ok || (idx.high < 0 && idx.low < 0) {
		return nil
	}
	hiAt, loAt := -1, -1
	var hiVal, loVal float64
	for i, line := range rows {
		cells := splitCSV(line)
		if idx.high >= 0 {
			if v, ok := parseNum(cellAt(cells, idx.high)); ok && (hiAt < 0 || v > hiVal) {
				hiAt, hiVal = i, v
			}
		}
		if idx.low >= 0 {
			if v, ok := parseNum(cellAt(cells, idx.low)); ok && (loAt < 0 || v < loVal) {
				loAt, loVal = i, v
			}
		}
	}
	var out []int
	if hiAt >= 0 {
		out = append(out, hiAt)
	}
	if loAt >= 0 {
		out = append(out, loAt)
	}
	return out
}

func dedupeInts(sorted []int) []int {
	out := sorted[:0]
	for i, v := range sorted {
		if i > 0 && v == sorted[i-1] {
			continue
		}
		out = append(out, v)
	}
	return out
}

type colIndex struct {
	date      int
	open      int
	high      int
	low       int
	close     int
	volume    int
	amount    int
	symbol    int
	pct       int // 涨跌幅：相对前收的日线派生值，合并后必须重算
	change    int // 涨跌额：同上
	amplitude int // 振幅：相对前收，合并后必须重算
	turnover  int // 换手率：比率，合并后取和
}

func detectColumns(header string) (colIndex, bool) {
	cells := splitCSV(header)
	idx := colIndex{date: -1, open: -1, high: -1, low: -1, close: -1, volume: -1, amount: -1, symbol: -1,
		pct: -1, change: -1, amplitude: -1, turnover: -1}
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
		case idx.pct < 0 && (lower == "pct" || lower == "pctchg" || lower == "pct_chg" || lower == "changerate" || strings.Contains(name, "涨跌幅")):
			idx.pct = i
		case idx.change < 0 && (lower == "chg" || lower == "change" || strings.Contains(name, "涨跌额")):
			idx.change = i
		case idx.amplitude < 0 && (lower == "amplitude" || strings.Contains(name, "振幅")):
			idx.amplitude = i
		case idx.turnover < 0 && (lower == "turnover" || strings.Contains(name, "换手率")):
			idx.turnover = i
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
		" agg=" + mode + " keep_recent=" + strconv.Itoa(keepRecent) + " " + aggHint(mode, hasDerivedColumns(idx))
	return out, note, true
}

// hasDerivedColumns 判断表头里是否含需要特殊处理的日线派生列。
func hasDerivedColumns(idx colIndex) bool {
	return idx.pct >= 0 || idx.change >= 0 || idx.amplitude >= 0 || idx.turnover >= 0
}

func aggHint(mode string, derived bool) string {
	var hint string
	if mode == "day" {
		hint = "较早分时按日合并(开=首 高=最大 低=最小 收=末 量=和)"
	} else {
		hint = "较早K线按周合并(开=首 高=最大 低=最小 收=末 量=和)"
	}
	if derived {
		hint += ";涨跌幅/涨跌额/振幅按前收重算 换手率=和"
	}
	return hint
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
	// 换手率是比率，周/日线取各日之和（分母同为流通股本，量纲一致）。
	setSum(idx.turnover)
	// 涨跌幅 / 涨跌额 / 振幅都是「相对前收」的日线派生值。直接取末行等于把某个交易日的
	// 日涨幅当成周涨幅写进同一行（OHLC 明明涨 2.5%，涨跌幅列却说 0.5%），
	// 模型若按该列读会把整周涨幅低估好几倍。
	// 先一律置空，能反推出前收再按 OHLC 重算：宁可缺，不可错（也不能留首行的日值）。
	for _, col := range []int{idx.pct, idx.change, idx.amplitude} {
		if col >= 0 && col < len(base) {
			base[col] = ""
		}
	}
	if prevClose, ok := prevCloseBefore(bucket[0], idx); ok {
		lastClose, hasLast := parseNum(cellAt(bucket[len(bucket)-1].cells, idx.close))
		if hasLast && prevClose != 0 {
			if idx.pct >= 0 {
				base[idx.pct] = format2((lastClose/prevClose - 1) * 100)
			}
			if idx.change >= 0 {
				base[idx.change] = format2(lastClose - prevClose)
			}
			if idx.amplitude >= 0 {
				hi, hiOK := parseNum(cellAt(base, idx.high))
				lo, loOK := parseNum(cellAt(base, idx.low))
				if hiOK && loOK {
					base[idx.amplitude] = format2((hi - lo) / prevClose * 100)
				}
			}
		}
	}
	for c := 0; c < len(base); c++ {
		if c == idx.date || c == idx.open || c == idx.high || c == idx.low || c == idx.close ||
			c == idx.volume || c == idx.amount || c == idx.symbol ||
			c == idx.pct || c == idx.change || c == idx.amplitude || c == idx.turnover {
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

// prevCloseBefore 反推该行之前一个交易日的收盘价：涨跌额更精确（无百分比舍入），优先于涨跌幅。
// 涨跌幅 = (收/前收-1)*100，涨跌额 = 收-前收，两者都能还原前收。
func prevCloseBefore(r seriesRow, idx colIndex) (float64, bool) {
	close, ok := parseNum(cellAt(r.cells, idx.close))
	if !ok {
		return 0, false
	}
	if idx.change >= 0 {
		if chg, ok := parseNum(cellAt(r.cells, idx.change)); ok {
			return close - chg, true
		}
	}
	if idx.pct >= 0 {
		if pct, ok := parseNum(cellAt(r.cells, idx.pct)); ok && pct > -100 {
			return close / (1 + pct/100), true
		}
	}
	return 0, false
}
