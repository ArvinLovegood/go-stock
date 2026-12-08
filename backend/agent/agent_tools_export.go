package agent

import "github.com/cloudwego/eino/components/tool"

// BuiltinToolsForBridge 返回 agent 当前可调用的内置工具快照（不含外部 MCP 工具）。
//
// 用途：本地接口（backend/localapi）把它桥接成 REST / MCP 工具，让第三方程序
// 复用与桌面端 AI 完全相同的一套工具，而不是逐个手写对外的接口层。
//
// 返回的是副本，调用方可以自由 append / 排序，不会污染 buildStaticTools 的单例切片。
// 工具构造依赖数据库中的设置（API Key 过滤），因此必须在 db.Init 之后调用。
func BuiltinToolsForBridge() []tool.BaseTool {
	return append([]tool.BaseTool(nil), buildStaticTools()...)
}
