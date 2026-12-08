package agent

import (
	"go-stock/backend/agent/compact"
	"go-stock/backend/data/toolkit"
)

func init() {
	// 旧的 OpenAI 工具循环不经过 Agent 中间件，在写入 tool 消息前做同一套无损压缩。
	// 钩子由本包挂载：compact 只依赖标准库，不反向依赖 data/toolkit。
	toolkit.CompactToolContent = compact.Body
}
