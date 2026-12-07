package agent

import (
	"context"
	"strings"

	"go-stock/backend/logger"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

// geminiSystemMessageNormalizer 包装 Gemini ChatModel，在每次 Generate/Stream 前
// 规整输入消息，规避 eino-ext/components/model/gemini 对 system 消息的处理缺陷。
//
// 背景：原生 Gemini generateContent API 的 contents 只接受 user/model 两种 role，
// system 提示必须走 GenerateContentConfig.SystemInstruction。eino 的 Gemini 组件
// 仅在 len(input)>1 且 input[0].Role==System 时把「首条」转成 SystemInstruction，
// 其余 system 消息会经 toGeminiRole(System) 变成字面量 "system" 随 contents 发出，
// 触发 400："Role 'system' is not supported. Please use a valid role: MODEL, USER."。
//
// DeepAgents 必然踩坑：eino ADK 的 typedGenModelInput 会把内置 Instruction 作为
// 第一条 system 消息、业务系统提示紧随其后，因此至少有两条 system 消息。
//
// 规整策略：合并全部 system 消息（含散落在中间的）为一条并置于首位，让 eino 组件
// 命中它的转换分支；其余消息保持原顺序。仅当合并后消息里只剩 system（无 user/tool）
// 时降级为 user 消息——这种输入本不该出现，但避免把 role=system 发给 API。
type geminiSystemMessageNormalizer struct {
	model.ToolCallingChatModel
}

// normalizeGeminiMessages 返回规整后的消息切片；不修改入参。
func normalizeGeminiMessages(input []*schema.Message) []*schema.Message {
	systemCount := 0
	var systemTexts []string
	rest := make([]*schema.Message, 0, len(input))

	for _, m := range input {
		if m == nil {
			continue
		}
		if m.Role == schema.System {
			systemCount++
			if text := geminiSystemText(m); text != "" {
				systemTexts = append(systemTexts, text)
			}
			continue
		}
		rest = append(rest, m)
	}

	// 无 system 消息：原样返回（保持 nil 语义，避免无谓拷贝）。
	if systemCount == 0 {
		return input
	}

	// 仅有一条 system 且已在首位、其后还有消息：eino 组件能正确转换，无需改动。
	if systemCount == 1 && len(input) > 1 && input[0] != nil && input[0].Role == schema.System {
		return input
	}

	merged := &schema.Message{
		Role:    schema.System,
		Content: strings.Join(systemTexts, "\n\n"),
	}

	// 极端边界：全部消息都是 system（没有 user/tool 承载）时，eino 的
	// len(input)>1 条件不成立，system 会原样发出。降级为 user 避免 400。
	if len(rest) == 0 {
		return []*schema.Message{{Role: schema.User, Content: merged.Content}}
	}

	out := make([]*schema.Message, 0, len(rest)+1)
	out = append(out, merged)
	out = append(out, rest...)
	return out
}

// geminiSystemText 提取 system 消息的文本（Content 或多模态 Text 部分）。
func geminiSystemText(m *schema.Message) string {
	if m.Content != "" {
		return m.Content
	}
	var parts []string
	for _, p := range m.MultiContent {
		if p.Type == schema.ChatMessagePartTypeText && p.Text != "" {
			parts = append(parts, p.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func (w *geminiSystemMessageNormalizer) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return w.ToolCallingChatModel.Generate(ctx, normalizeGeminiMessages(input), opts...)
}

func (w *geminiSystemMessageNormalizer) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return w.ToolCallingChatModel.Stream(ctx, normalizeGeminiMessages(input), opts...)
}

// dedupGeminiTools 按工具名去重，保留首次出现的工具。
//
// 原生 Gemini API 要求同一请求里 FunctionDeclaration 名字唯一，重复会报
// "Duplicate function declaration found: <name>"（400 INVALID_ARGUMENT）。
// DeepAgents 以 alwaysIncludeMCP=true 恒加载全部 MCP 工具，多台 MCP server 可能
// 暴露同名工具（如 search 同时来自 BiRun 与 websearch-mcp），拍平后即重复。
// eino 的 Gemini 组件原样透传 tools、不做去重，故在此层处理。
func dedupGeminiTools(tools []*schema.ToolInfo) []*schema.ToolInfo {
	if len(tools) <= 1 {
		return tools
	}
	seen := make(map[string]struct{}, len(tools))
	out := make([]*schema.ToolInfo, 0, len(tools))
	for _, t := range tools {
		if t == nil {
			continue
		}
		if _, dup := seen[t.Name]; dup {
			logger.SugaredLogger.Warnf("Gemini 工具去重: 丢弃重名工具 %q（保留首次出现的同名工具）", t.Name)
			continue
		}
		seen[t.Name] = struct{}{}
		out = append(out, t)
	}
	return out
}

// WithTools 返回的新实例必须保留包装，否则 DeepAgents 绑定工具后会绕过规整与去重。
func (w *geminiSystemMessageNormalizer) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	m, err := w.ToolCallingChatModel.WithTools(dedupGeminiTools(tools))
	if err != nil {
		return nil, err
	}
	return &geminiSystemMessageNormalizer{ToolCallingChatModel: m}, nil
}
