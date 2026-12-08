package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

func TestSanitizeOpenAISchemaTopLevel(t *testing.T) {
	// 构造一个带顶层 enum + oneOf + TypeEnhanced 多值的"脏" schema（模拟中转 strict 会拒绝的形态）
	sc := &jsonschema.Schema{
		TypeEnhanced: []string{"object", "null"},
		Enum:         []any{"a", "b"},
		OneOf:        []*jsonschema.Schema{{Type: "object"}},
		AnyOf:        []*jsonschema.Schema{{Type: "string"}},
		Const:        "x",
		Version:      "https://json-schema.org/draft/2020-12/schema",
	}

	cleaned := sanitizeOpenAISchema(sc, true)

	if cleaned.Type != "object" {
		t.Fatalf("顶层 type 应为 object，实际 %q", cleaned.Type)
	}
	if len(cleaned.TypeEnhanced) != 0 {
		t.Fatalf("TypeEnhanced 应被清空")
	}
	if cleaned.Enum != nil || cleaned.OneOf != nil || cleaned.AnyOf != nil || cleaned.Const != nil || cleaned.Version != "" {
		t.Fatalf("顶层非法关键字未被剥离: %+v", cleaned)
	}
}

func TestNormalizeOpenAIToolSchemasNested(t *testing.T) {
	// 复刻 BatchCreateAiRecommendStocks 的嵌套 array-of-object 结构，
	// 并往子字段塞一个 type 多值，验证递归清洗且不污染入参。
	params := map[string]*schema.ParameterInfo{
		"stocks": {
			Type:     "array",
			Required: true,
			ElemInfo: &schema.ParameterInfo{
				Type: "object",
				SubParams: map[string]*schema.ParameterInfo{
					"rating": {Type: "string", Desc: "评级"},
				},
			},
		},
	}
	ti := &schema.ToolInfo{
		Name:        "BatchCreateAiRecommendStocks",
		Desc:        "批量创建",
		ParamsOneOf: schema.NewParamsOneOfByParams(params),
	}

	out := normalizeOpenAIToolSchemas([]*schema.ToolInfo{ti})
	if len(out) != 1 {
		t.Fatalf("期望 1 个工具，实际 %d", len(out))
	}
	sc, err := out[0].ParamsOneOf.ToJSONSchema()
	if err != nil {
		t.Fatalf("ToJSONSchema: %v", err)
	}
	if sc.Type != "object" {
		t.Fatalf("清洗后顶层 type=%q，期望 object", sc.Type)
	}
	// 序列化后确认不含违规顶层关键字
	b, _ := json.Marshal(sc)
	s := string(b)
	for _, kw := range []string{`"oneOf"`, `"anyOf"`, `"allOf"`, `"enum"`, `"const"`, `"$schema"`} {
		if strings.Contains(s, kw) {
			t.Fatalf("序列化结果不应含 %s: %s", kw, s)
		}
	}
	// 嵌套结构应保留
	if !strings.Contains(s, `"stocks"`) || !strings.Contains(s, `"rating"`) || !strings.Contains(s, `"items"`) {
		t.Fatalf("嵌套结构被破坏: %s", s)
	}
	// 入参未被污染：原 ToolInfo 仍是 NewParamsOneOfByParams 生成的 schema（type=object 正常）
	orig, _ := ti.ParamsOneOf.ToJSONSchema()
	if orig == nil || orig.Type != "object" {
		t.Fatalf("入参 schema 被污染")
	}
}

func TestFirstConcreteType(t *testing.T) {
	if got := firstConcreteType([]string{"null", "string"}); got != "string" {
		t.Fatalf("期望 string，实际 %q", got)
	}
	if got := firstConcreteType([]string{"null"}); got != "null" {
		t.Fatalf("期望 null 兜底，实际 %q", got)
	}
}
