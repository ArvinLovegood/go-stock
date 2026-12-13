package agent

import (
	"encoding/json"
	"fmt"
	"go-stock/backend/logger"
	"regexp"
	"strings"

	"github.com/cloudwego/eino/schema"
)

func extractSkillNameFromArgs(args string) string {
	if args == "" {
		return ""
	}
	var parsed struct {
		Skill string `json:"skill"`
	}
	if err := json.Unmarshal([]byte(args), &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Skill)
}

// formatWriteTodosArgs 将 write_todos 工具调用的 arguments JSON 格式化为易读的多行任务清单。
// arguments 格式示例：{"todos":[{"activeForm":"...","content":"...","status":"completed"},...]}
// status 取值：completed / in_progress / pending
// 解析失败时返回空字符串（调用方应跳过发送）。
func formatWriteTodosArgs(args string) string {
	if args == "" {
		return ""
	}
	var parsed struct {
		Todos []struct {
			ActiveForm string `json:"activeForm"`
			Content    string `json:"content"`
			Status     string `json:"status"`
		} `json:"todos"`
	}
	if err := json.Unmarshal([]byte(args), &parsed); err != nil {
		return ""
	}
	if len(parsed.Todos) == 0 {
		return ""
	}

	completed, inProgress, pending := 0, 0, 0
	for _, t := range parsed.Todos {
		switch t.Status {
		case "completed":
			completed++
		case "in_progress":
			inProgress++
		default:
			pending++
		}
	}

	var b strings.Builder
	b.WriteString(fmt.Sprintf("任务清单更新（%d项：%d完成/%d进行中/%d待执行）\n",
		len(parsed.Todos), completed, inProgress, pending))
	for _, t := range parsed.Todos {
		desc := t.ActiveForm
		if desc == "" {
			desc = t.Content
		}
		switch t.Status {
		case "completed":
			b.WriteString(fmt.Sprintf("  ✅ %s\n", desc))
		case "in_progress":
			b.WriteString(fmt.Sprintf("  🔄 %s（进行中）\n", desc))
		default:
			b.WriteString(fmt.Sprintf("  ⏳ %s\n", desc))
		}
	}
	return b.String()
}

func stripPlanJSON(content string) string {
	if !strings.Contains(content, `"steps"`) {
		return content
	}
	var b strings.Builder
	b.Grow(len(content))
	inCodeBlock := false
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
		}
		if inCodeBlock && strings.Contains(trimmed, `"steps"`) && strings.Contains(trimmed, "[") {
			continue
		}
		if !inCodeBlock && (strings.HasPrefix(trimmed, `{"steps":`) || strings.HasPrefix(trimmed, `{"steps" :`)) {
			continue
		}
		if b.Len() > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(line)
	}
	result := strings.TrimRight(b.String(), "\n ")
	if result == "" {
		return ""
	}
	lines := strings.Split(result, "\n")
	cleaned := make([]string, 0, len(lines))
	skipEmpty := true
	for _, l := range lines {
		if strings.TrimSpace(l) == "" {
			if !skipEmpty {
				cleaned = append(cleaned, l)
			}
			skipEmpty = true
			continue
		}
		skipEmpty = false
		cleaned = append(cleaned, l)
	}
	return strings.Join(cleaned, "\n")
}

func formatMarkdown(content string) string {
	if content == "" {
		return content
	}

	inCodeBlock := false
	lines := strings.Split(content, "\n")
	var result []string

	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")

		if strings.HasPrefix(trimmed, "```") {
			inCodeBlock = !inCodeBlock
			if !inCodeBlock {
				result = append(result, trimmed)
				continue
			}
		}

		if inCodeBlock {
			result = append(result, line)
			continue
		}

		if trimmed != line && trimmed != "" {
			line = trimmed
		}

		if i > 0 && isBlockElement(trimmed) {
			prev := ""
			if len(result) > 0 {
				prev = result[len(result)-1]
			}
			if prev != "" && !isBlockElement(strings.TrimLeft(prev, " \t")) {
				result = append(result, "")
			}
		}

		line = splitInlineHeading(line)

		result = append(result, line)
	}

	return strings.Join(result, "\n")
}

var headingRe = regexp.MustCompile(`(#{1,6}\s+\S)`)

func splitInlineHeading(line string) string {
	idx := headingRe.FindStringIndex(line)
	if idx == nil {
		return line
	}
	if idx[0] == 0 {
		return line
	}
	prefix := line[:idx[0]]
	if strings.TrimSpace(prefix) == "" {
		return line
	}
	return prefix + "\n\n" + line[idx[0]:]
}

func isBlockElement(line string) bool {
	if len(line) == 0 {
		return false
	}
	if line[0] == '#' {
		return true
	}
	if strings.HasPrefix(line, "- ") || strings.HasPrefix(line, "* ") || strings.HasPrefix(line, "+ ") {
		return true
	}
	if strings.HasPrefix(line, "```") {
		return true
	}
	if strings.HasPrefix(line, "> ") {
		return true
	}
	if len(line) >= 2 && (line[0] >= '1' && line[0] <= '9') && line[1] == '.' {
		return true
	}
	if strings.HasPrefix(line, "---") || strings.HasPrefix(line, "***") || strings.HasPrefix(line, "___") {
		return true
	}
	if strings.HasPrefix(line, "|") {
		return true
	}
	return false
}

func safeSend(ch chan *schema.Message, msg *schema.Message) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic when sending to channel: %v", r)
		}
	}()
	select {
	case ch <- msg:
	default:
		logger.SugaredLogger.Warnf("channel full, message dropped")
	}
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen] + "..."
}
