package agent

import (
	"context"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"go-stock/backend/logger"
)

// deepAgentBuiltinToolNames 是 DeepAgents 一定会再注册的工具名。
//
// eino deep.New 在用户工具之外追加：write_todos、task、文件系统
// （ls/read_file/write_file/edit_file/glob/grep）和 StreamingShell 的 execute。
// skill 中间件启用时再追加 skill；有 MCP 动态工具时 ToolSearch 再追加 tool_search。
// 这些名字若与用户工具或 MCP 工具重复，OpenAI 兼容接口会直接 400：
// "Tool names must be unique."
func deepAgentBuiltinToolNames(withSkill, withToolSearch bool) map[string]struct{} {
	names := map[string]struct{}{
		"write_todos": {},
		"task":        {},
		"ls":          {},
		"read_file":   {},
		"write_file":  {},
		"edit_file":   {},
		"glob":        {},
		"grep":        {},
		"execute":     {},
	}
	if withSkill {
		names["skill"] = struct{}{}
	}
	if withToolSearch {
		names["tool_search"] = struct{}{}
	}
	return names
}

// dedupeToolsByName 按工具名去重，保留先出现的工具。
// 静态工具在 MCP 工具之前注册，因此同名时内置工具胜出。
func dedupeToolsByName(tools []tool.BaseTool, reason string) []tool.BaseTool {
	if len(tools) <= 1 {
		return tools
	}
	seen := make(map[string]struct{}, len(tools))
	out := make([]tool.BaseTool, 0, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		info, err := t.Info(context.Background())
		if err != nil || info == nil || info.Name == "" {
			out = append(out, t)
			continue
		}
		if _, dup := seen[info.Name]; dup {
			logger.SugaredLogger.Warnf("丢弃重名工具 %q（%s，保留先注册的同名工具）", info.Name, reason)
			continue
		}
		seen[info.Name] = struct{}{}
		out = append(out, t)
	}
	return out
}

// omitToolsNamed 丢掉名字落在 deny 里的工具。deny 为空时原样返回。
func omitToolsNamed(tools []tool.BaseTool, deny map[string]struct{}, reason string) []tool.BaseTool {
	if len(tools) == 0 || len(deny) == 0 {
		return tools
	}
	out := make([]tool.BaseTool, 0, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		info, err := t.Info(context.Background())
		if err != nil || info == nil || info.Name == "" {
			out = append(out, t)
			continue
		}
		if _, hit := deny[info.Name]; hit {
			logger.SugaredLogger.Warnf("丢弃工具 %q（%s）", info.Name, reason)
			continue
		}
		out = append(out, t)
	}
	return out
}

// toolNamesOf 收集工具名。Info 失败或空名的工具不计入。
func toolNamesOf(tools []tool.BaseTool) map[string]struct{} {
	names := make(map[string]struct{}, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		info, err := t.Info(context.Background())
		if err != nil || info == nil || info.Name == "" {
			continue
		}
		names[info.Name] = struct{}{}
	}
	return names
}

// dedupeToolInfosKeepLast 按工具名去重，保留后出现的定义。
//
// ToolsNode 用 map 登记工具，同名时后注册的实现会覆盖先注册的。
// 下发给模型的 schema 必须与这个覆盖方向一致，否则模型按先出现的参数调用、
// 执行却走进后一个实现。OpenAI 兼容接口不允许同名工具同时出现。
func dedupeToolInfosKeepLast(tools []*schema.ToolInfo) []*schema.ToolInfo {
	if len(tools) <= 1 {
		return tools
	}
	last := make(map[string]int, len(tools))
	for i, t := range tools {
		if t == nil || t.Name == "" {
			continue
		}
		if prev, ok := last[t.Name]; ok {
			logger.SugaredLogger.Warnf("OpenAI 工具去重: 工具 %q 重复，保留后出现的定义（先前下标 %d）", t.Name, prev)
		}
		last[t.Name] = i
	}
	if len(last) == len(tools) {
		return tools
	}
	out := make([]*schema.ToolInfo, 0, len(tools))
	for i, t := range tools {
		if t == nil {
			continue
		}
		if t.Name != "" && last[t.Name] != i {
			continue
		}
		out = append(out, t)
	}
	return out
}
