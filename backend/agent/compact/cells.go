package compact

import (
	"math"
	"strconv"
	"strings"
	"time"
)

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

// roundTo 按指定位数四舍五入，用于重算派生列时对齐源数据精度（涨跌幅通常是 2 位小数）。
func roundTo(f float64, digits int) float64 {
	p := math.Pow(10, float64(digits))
	return math.Round(f*p) / p
}

// format2 固定保留两位小数：重算出的涨跌幅 / 振幅与源表同样是两位小数，
// 统一位数既便于按列对齐，也不会把 0.50 写成 0.5 让人误以为是别的精度。
func format2(f float64) string {
	return strconv.FormatFloat(roundTo(f, 2), 'f', 2, 64)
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
