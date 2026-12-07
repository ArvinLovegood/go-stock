package toolkit

// AI 工具调用协议（OpenAI function calling 格式）的纯数据类型与消息拼接函数。
// 本包不依赖 data 包，供工具提供方（data 内各域、futures 等子包）复用。

type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type FunctionParameters struct {
	Type                 string         `json:"type"`
	Properties           map[string]any `json:"properties"`
	Required             []string       `json:"required,omitempty"`
	AdditionalProperties bool           `json:"additionalProperties"`
}

type ToolFunction struct {
	Name        string              `json:"name"`
	Strict      bool                `json:"strict,omitempty"`
	Description string              `json:"description"`
	Parameters  *FunctionParameters `json:"parameters,omitempty"`
}

// CompactToolContent 为工具结果做无损压缩（表格/对象数组收成 CSV，其余收成紧凑 JSON）。
// 由 agent 在启动时注入。未注入时工具结果原样写入。
var CompactToolContent func(string) string

// AppendToolMessages 统一向 messages 追加一次工具调用的 assistant/tool 两条消息
func AppendToolMessages(
	messages *[]map[string]any,
	currentAIContent, reasoningContent, callID, funcName, funcArgs, toolContent string,
) {
	if CompactToolContent != nil && toolContent != "" {
		toolContent = CompactToolContent(toolContent)
	}
	assistantMsg := map[string]any{
		"role":    "assistant",
		"content": currentAIContent,
		"tool_calls": []map[string]any{
			{
				"id": callID,
				//"tool_call_id": callID,
				"type": "function",
				"function": map[string]string{
					"name":      funcName,
					"arguments": funcArgs,
					//"parameters": funcArgs,
				},
			},
		},
	}
	if reasoningContent != "" {
		assistantMsg["reasoning_content"] = reasoningContent
	}
	*messages = append(*messages, assistantMsg)

	*messages = append(*messages, map[string]any{
		"role":         "tool",
		"content":      toolContent,
		"tool_call_id": callID,
	})
}
