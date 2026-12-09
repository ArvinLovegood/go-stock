package agent

import (
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

func TestDedupeToolsByNameKeepsFirst(t *testing.T) {
	tools := []tool.BaseTool{
		fakeMCPTool{name: "GetStockKLine", desc: "内置"},
		fakeMCPTool{name: "search", desc: "BiRun"},
		fakeMCPTool{name: "search", desc: "websearch-mcp"},
		fakeMCPTool{name: "execute", desc: "mcp shell"},
	}
	got := dedupeToolsByName(tools, "测试")
	names := mcpTestToolNames(got)
	if len(names) != 3 || names[0] != "GetStockKLine" || names[1] != "search" || names[2] != "execute" {
		t.Fatalf("去重应保留先出现的工具，实际 %v", names)
	}
}

func TestOmitDeepAgentBuiltinNames(t *testing.T) {
	tools := []tool.BaseTool{
		fakeMCPTool{name: "GetStockKLine", desc: "行情"},
		fakeMCPTool{name: "execute", desc: "会和 StreamingShell 冲突"},
		fakeMCPTool{name: "read_file", desc: "会和文件系统工具冲突"},
		fakeMCPTool{name: "skill", desc: "会和 skill 中间件冲突"},
		fakeMCPTool{name: "search", desc: "MCP 搜索"},
	}
	deny := deepAgentBuiltinToolNames(true, true)
	got := omitToolsNamed(tools, deny, "测试")
	names := mcpTestToolNames(got)
	if len(names) != 2 || names[0] != "GetStockKLine" || names[1] != "search" {
		t.Fatalf("应只丢掉 DeepAgents 内置名，实际 %v", names)
	}
}

func TestDedupeToolInfosKeepLast(t *testing.T) {
	tools := []*schema.ToolInfo{
		{Name: "execute", Desc: "用户工具"},
		{Name: "GetStockKLine", Desc: "行情"},
		{Name: "execute", Desc: "DeepAgents StreamingShell"},
		nil,
	}
	got := dedupeToolInfosKeepLast(tools)
	if len(got) != 2 {
		t.Fatalf("期望 2 个工具，实际 %d", len(got))
	}
	if got[0].Name != "GetStockKLine" || got[1].Name != "execute" || got[1].Desc != "DeepAgents StreamingShell" {
		t.Fatalf("应保留后出现的 execute，实际 %#v %#v", got[0], got[1])
	}

	same := dedupeToolInfosKeepLast([]*schema.ToolInfo{{Name: "a"}, {Name: "b"}})
	if len(same) != 2 || same[0].Name != "a" {
		t.Fatalf("无重名时应原样返回")
	}
}
