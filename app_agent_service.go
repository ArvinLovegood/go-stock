package main

// AgentService 智能体域：AI 对话与模型配置、知识库/长期记忆/用户画像、技能与 MCP、助手会话与提示词模板。
//
// 拆分自 app.go：方法体逐字保留，仅把接收者 a 换成 s、把 s.app.X 换成 s.app.X，
// 通过 App 嵌入对外暴露同一套方法名，Wails 绑定与前端调用路径不变。
// 各域方法实现按文件拆分：chat（对话/新闻解读）、ai_config（模型配置/提示词/会话）、
// knowledge（知识库/长期记忆）、user（用户画像/反馈）、mcp（MCP 管理）、skill（技能管理）。

type AgentService struct {
	app *App
}
