package compact

import (
	"encoding/json"
	"sort"
	"strings"
)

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
		// 空单元格会被读成「空字符串」，这里显式写出缺失值，和「字段不存在」区分开。
		return "<nil>"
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

// pruneJSON 去掉纯空容器（空字符串、空对象、空数组），但保留 null。
// null 是有含义的：A 股里 pe=null 通常表示亏损（PE 不适用），news=[] 之外的空值
// 若整段消失，模型就无法区分「该指标不适用」和「该接口不提供此字段」。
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
