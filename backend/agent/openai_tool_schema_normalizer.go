package agent

import (
	"context"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
	orderedmap "github.com/wk8/go-ordered-map/v2"
)

// openAIToolSchemaNormalizer 包装 OpenAI 兼容 ChatModel，在绑定工具时清洗每个工具的
// 参数 JSON Schema，规避第三方中转/Cockpit Tools 对 strict function calling 的严格校验。
//
// 背景（GitHub issue #196）：
// 通过 OpenAI 兼容接口接入 GPT 并开启内置工具时，报错
//
//	Invalid schema for function 'BatchCreateAiRecommendStocks': schema must have
//	type 'object' and not have 'oneOf'/'anyOf'/'allOf'/'enum'/'const'/'not' at the top level.
//
// go-stock 自身的工具 schema 是干净的（顶层 type=object，无组合关键字），eino-ext openai
// 组件也不主动下发 strict。但部分 OpenAI 兼容中转会在服务端把请求转成 strict function
// calling，此时若 schema 顶层带 $schema/$defs 等 draft 关键字、或 type 被表达成多值数组、
// 或嵌套对象缺 type，就会触发该校验错误。
//
// 清洗策略（只收紧、不放松语义）：
//   - 顶层必须是单个 "object"，且剥离 oneOf/anyOf/allOf/not/const/enum/$schema/$id/$defs 等
//     顶层非法关键字（这些关键字在 go-stock 工具里本就不会用到）。
//   - 递归处理每个属性：type 多值只保留第一个非 null 值；对象节点补齐 type=object；
//     剥离 draft 元字段；保留 description/properties/items/required/enum(属性级合法)。
//   - 不改动工具名、描述与调用逻辑，只影响下发的参数 schema。
type openAIToolSchemaNormalizer struct {
	model.ToolCallingChatModel
}

func (w *openAIToolSchemaNormalizer) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
	return w.ToolCallingChatModel.Generate(ctx, input, opts...)
}

func (w *openAIToolSchemaNormalizer) Stream(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return w.ToolCallingChatModel.Stream(ctx, input, opts...)
}

// WithTools 在每次绑定工具时清洗 schema。返回的新实例必须保留包装，
// 否则 DeepAgents/eino Agent 绑定工具后会绕过清洗。
func (w *openAIToolSchemaNormalizer) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	// DeepAgents 会把内置工具追加到用户工具后面。同名时 ToolsNode 执行后注册的实现，
	// 这里同步保留后出现的 schema，并避免 OpenAI 400 "Tool names must be unique."。
	cleaned := normalizeOpenAIToolSchemas(dedupeToolInfosKeepLast(tools))
	m, err := w.ToolCallingChatModel.WithTools(cleaned)
	if err != nil {
		return nil, err
	}
	return &openAIToolSchemaNormalizer{ToolCallingChatModel: m}, nil
}

// normalizeOpenAIToolSchemas 返回清洗后的工具列表；不修改入参。
func normalizeOpenAIToolSchemas(tools []*schema.ToolInfo) []*schema.ToolInfo {
	if len(tools) == 0 {
		return tools
	}
	out := make([]*schema.ToolInfo, 0, len(tools))
	for _, ti := range tools {
		if ti == nil {
			continue
		}
		if ti.ParamsOneOf == nil {
			out = append(out, ti)
			continue
		}
		sc, err := ti.ParamsOneOf.ToJSONSchema()
		if err != nil || sc == nil {
			// 转换失败交由底层原样处理，不因为清洗引入新错误
			out = append(out, ti)
			continue
		}
		cleaned := sanitizeOpenAISchema(sc, true)
		if cleaned == nil {
			out = append(out, ti)
			continue
		}
		nt := *ti
		nt.ParamsOneOf = schema.NewParamsOneOfByJSONSchema(cleaned)
		// 用清洗后的完整 ToolInfo 重建，避免共享可变 schema 指针
		out = append(out, &nt)
	}
	return out
}

// sanitizeOpenAISchema 递归清洗单个 schema 节点。isTop 表示是否为参数根节点。
func sanitizeOpenAISchema(sc *jsonschema.Schema, isTop bool) *jsonschema.Schema {
	if sc == nil {
		return nil
	}

	out := *sc

	// 剥离 draft 元字段与组合/条件关键字：这些在 strict function calling 的参数 schema
	// 中不被接受，且 go-stock 的工具定义不会用到它们。
	out.Version = ""
	out.ID = jsonschema.ID("")
	out.Anchor = ""
	out.Ref = ""
	out.DynamicRef = ""
	out.Definitions = nil
	out.Comments = ""
	out.AllOf = nil
	out.AnyOf = nil
	out.OneOf = nil
	out.Not = nil
	out.If = nil
	out.Then = nil
	out.Else = nil
	out.DependentSchemas = nil
	out.PatternProperties = nil
	out.Const = nil
	out.DependentRequired = nil
	out.Extras = nil

	// type 收敛为单个值：OpenAI strict 不接受 type 数组。
	if len(out.TypeEnhanced) > 0 {
		out.Type = firstConcreteType(out.TypeEnhanced)
		out.TypeEnhanced = nil
	}
	if out.Type == "" {
		// 根节点必须有 type=object；非根节点若有 properties 也补齐 object，
		// 否则保持空（标量情况下由 description 描述即可，交给底层按原样处理）。
		if isTop || out.Properties != nil {
			out.Type = string(schema.Object)
		}
	}

	if isTop {
		// 根节点强制 object，并剥离顶层 enum（strict 明确禁止）。
		out.Type = string(schema.Object)
		out.Enum = nil
	}

	// 递归清洗 properties（新建有序映射，避免污染入参）。
	if sc.Properties != nil {
		cleanedProps := orderedmap.New[string, *jsonschema.Schema]()
		for pair := sc.Properties.Oldest(); pair != nil; pair = pair.Next() {
			child := sanitizeOpenAISchema(pair.Value, false)
			cleanedProps.Set(pair.Key, child)
		}
		out.Properties = cleanedProps
	}

	// 递归清洗 array items。
	if sc.Items != nil {
		out.Items = sanitizeOpenAISchema(sc.Items, false)
	}

	return &out
}

// firstConcreteType 从多值 type 列表里取第一个非 "null" 的类型。
func firstConcreteType(types []string) string {
	for _, t := range types {
		if t != "" && t != "null" {
			return t
		}
	}
	if len(types) > 0 {
		return types[0]
	}
	return ""
}
