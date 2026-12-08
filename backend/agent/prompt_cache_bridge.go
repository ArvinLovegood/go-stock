package agent

import "go-stock/backend/data/assistant"

// 提示词模板缓存桥接。
//
// agent 侧对模板内容做了 5 分钟 TTL 缓存（sysprompt_cache.go），而模板可能被
// 三处改动：桌面端编辑、本地 REST API、MCP 客户端。若不失效缓存，用户改完模板后
// AI 会继续用旧提示词，且现象很难归因（“明明改了却没生效”）。
//
// assistant 包不反向依赖 agent，因此用钩子的方式在这里注册失效逻辑。
func init() {
	assistant.OnPromptTemplateChanged = InvalidatePromptTemplateCache
}
