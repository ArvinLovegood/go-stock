package compact

import "strings"

// ToolMetadataPrefix 标记工具输出的元数据信封首行（[as_of=...] [source=...] [tool=...]）。
// 压缩与截断时必须整段保留，否则模型会丢掉数据时效与来源。
const ToolMetadataPrefix = "[as_of="

func isToolMetadataLine(line string) bool {
	t := strings.TrimSpace(line)
	if strings.HasPrefix(t, ToolMetadataPrefix) {
		return true
	}
	if strings.HasPrefix(t, "**更新时间**") {
		return true
	}
	return false
}

// SplitMetadataPrefix 分离工具输出开头的元数据行，供压缩/截断时强制保留。
func SplitMetadataPrefix(content string) (meta []string, body string) {
	if content == "" {
		return nil, content
	}
	lines := strings.Split(content, "\n")
	i := 0
	for i < len(lines) {
		if strings.TrimSpace(lines[i]) == "" {
			i++
			continue
		}
		if isToolMetadataLine(lines[i]) {
			meta = append(meta, lines[i])
			i++
			continue
		}
		break
	}
	if i >= len(lines) {
		return meta, ""
	}
	return meta, strings.Join(lines[i:], "\n")
}

// JoinMetadataAndBody 将元数据前缀重新拼接到压缩后的正文前。
func JoinMetadataAndBody(meta []string, body string) string {
	if len(meta) == 0 {
		return body
	}
	prefix := strings.Join(meta, "\n")
	if strings.TrimSpace(body) == "" {
		return prefix
	}
	return prefix + "\n" + body
}
