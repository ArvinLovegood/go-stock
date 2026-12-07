package agent

import (
	"context"
	"errors"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func msg(role schema.RoleType, content string) *schema.Message {
	return &schema.Message{Role: role, Content: content}
}

func TestNormalizeGeminiMessages(t *testing.T) {
	cases := []struct {
		name      string
		input     []*schema.Message
		wantRoles []schema.RoleType
		wantTexts []string // 仅校验 system 合并后的文本
	}{
		{
			name:      "nil input",
			input:     nil,
			wantRoles: nil,
		},
		{
			name:      "no system unchanged",
			input:     []*schema.Message{msg(schema.User, "hi"), msg(schema.Assistant, "hello")},
			wantRoles: []schema.RoleType{schema.User, schema.Assistant},
		},
		{
			name:      "single system at head stays as-is",
			input:     []*schema.Message{msg(schema.System, "sys"), msg(schema.User, "hi")},
			wantRoles: []schema.RoleType{schema.System, schema.User},
			wantTexts: []string{"sys"},
		},
		{
			name: "deepagents multiple system messages merged to head",
			input: []*schema.Message{
				msg(schema.System, "builtin instruction"),
				msg(schema.System, "stock expert prompt"),
				msg(schema.User, "analyze 600519"),
				msg(schema.Assistant, "ok"),
			},
			wantRoles: []schema.RoleType{schema.System, schema.User, schema.Assistant},
			wantTexts: []string{"builtin instruction\n\nstock expert prompt"},
		},
		{
			name: "system scattered in middle moved to head",
			input: []*schema.Message{
				msg(schema.User, "first"),
				msg(schema.System, "late instruction"),
				msg(schema.User, "second"),
			},
			wantRoles: []schema.RoleType{schema.System, schema.User, schema.User},
			wantTexts: []string{"late instruction"},
		},
		{
			name: "nil messages dropped",
			input: []*schema.Message{
				nil,
				msg(schema.System, "sys"),
				nil,
				msg(schema.User, "hi"),
			},
			wantRoles: []schema.RoleType{schema.System, schema.User},
			wantTexts: []string{"sys"},
		},
		{
			name: "only system degrades to user",
			input: []*schema.Message{
				msg(schema.System, "sys only"),
			},
			wantRoles: []schema.RoleType{schema.User},
		},
		{
			name: "multimodal system text extracted and merged",
			input: []*schema.Message{
				{
					Role: schema.System,
					MultiContent: []schema.ChatMessagePart{
						{Type: schema.ChatMessagePartTypeText, Text: "multi sys"},
					},
				},
				msg(schema.System, "second sys"),
				msg(schema.User, "hi"),
			},
			wantRoles: []schema.RoleType{schema.System, schema.User},
			wantTexts: []string{"multi sys\n\nsecond sys"},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := normalizeGeminiMessages(c.input)
			if len(got) != len(c.wantRoles) {
				t.Fatalf("roles len=%d want %d: %+v", len(got), len(c.wantRoles), got)
			}
			for i, m := range got {
				if m.Role != c.wantRoles[i] {
					t.Errorf("msg[%d].Role=%q want %q", i, m.Role, c.wantRoles[i])
				}
			}
			for _, want := range c.wantTexts {
				if got[0].Content != want {
					t.Errorf("system content=%q want %q", got[0].Content, want)
				}
			}
		})
	}
}

// recordingModel 记录 Generate/Stream 实际收到的消息，验证包装器确实做了规整。
type recordingModel struct {
	gotMessages []*schema.Message
}

func (r *recordingModel) Generate(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.Message, error) {
	r.gotMessages = input
	return msg(schema.Assistant, "ok"), nil
}

func (r *recordingModel) Stream(_ context.Context, input []*schema.Message, _ ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	r.gotMessages = input
	return schema.StreamReaderFromArray([]*schema.Message{msg(schema.Assistant, "ok")}), nil
}

func (r *recordingModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return r, nil
}

func TestGeminiNormalizerWrapsGenerateAndStream(t *testing.T) {
	rec := &recordingModel{}
	w := &geminiSystemMessageNormalizer{ToolCallingChatModel: rec}
	input := []*schema.Message{
		msg(schema.System, "instruction 1"),
		msg(schema.System, "instruction 2"),
		msg(schema.User, "question"),
	}

	if _, err := w.Generate(context.Background(), input); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(rec.gotMessages) != 2 || rec.gotMessages[0].Role != schema.System ||
		rec.gotMessages[0].Content != "instruction 1\n\ninstruction 2" {
		t.Fatalf("Generate got unexpected messages: %+v", rec.gotMessages)
	}

	rec.gotMessages = nil
	sr, err := w.Stream(context.Background(), input)
	if err != nil {
		t.Fatalf("Stream: %v", err)
	}
	defer sr.Close()
	if len(rec.gotMessages) != 2 || rec.gotMessages[0].Content != "instruction 1\n\ninstruction 2" {
		t.Fatalf("Stream got unexpected messages: %+v", rec.gotMessages)
	}

	// 原输入切片未被修改
	if len(input) != 3 || input[0].Content != "instruction 1" {
		t.Fatalf("input mutated: %+v", input)
	}
}

func TestDedupGeminiTools(t *testing.T) {
	tool := func(name string) *schema.ToolInfo { return &schema.ToolInfo{Name: name} }

	cases := []struct {
		name  string
		input []*schema.ToolInfo
		want  []string
	}{
		{"nil", nil, nil},
		{"single", []*schema.ToolInfo{tool("search")}, []string{"search"}},
		{
			"duplicate names keep first",
			[]*schema.ToolInfo{tool("search"), tool("search"), tool("get_time")},
			[]string{"search", "get_time"},
		},
		{
			"nil entries dropped",
			[]*schema.ToolInfo{nil, tool("a"), nil, tool("a"), tool("b")},
			[]string{"a", "b"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := dedupGeminiTools(c.input)
			if len(got) != len(c.want) {
				t.Fatalf("len=%d want %d: %+v", len(got), len(c.want), got)
			}
			for i, w := range c.want {
				if got[i].Name != w {
					t.Errorf("[%d]=%s want %s", i, got[i].Name, w)
				}
			}
		})
	}
}

// toolsRecordingModel 记录 WithTools 实际收到的工具列表。
type toolsRecordingModel struct {
	recordingModel
	gotToolNames []string
}

func (r *toolsRecordingModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Name)
	}
	r.gotToolNames = names
	return r, nil
}

// errWithToolsModel 验证 WithTools 失败时错误透传。
type errWithToolsModel struct{ recordingModel }

func (e *errWithToolsModel) WithTools(_ []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	return nil, errors.New("with tools failed")
}

func TestGeminiNormalizerWithToolsKeepsWrapperAndPropagatesError(t *testing.T) {
	good := &geminiSystemMessageNormalizer{ToolCallingChatModel: &recordingModel{}}
	got, err := good.WithTools(nil)
	if err != nil {
		t.Fatalf("WithTools: %v", err)
	}
	if _, ok := got.(*geminiSystemMessageNormalizer); !ok {
		t.Fatalf("WithTools lost wrapper, got %T", got)
	}

	bad := &geminiSystemMessageNormalizer{ToolCallingChatModel: &errWithToolsModel{}}
	if _, err := bad.WithTools(nil); err == nil {
		t.Fatal("WithTools should propagate underlying error")
	}
}

func TestGeminiNormalizerWithToolsDedups(t *testing.T) {
	rec := &toolsRecordingModel{}
	w := &geminiSystemMessageNormalizer{ToolCallingChatModel: rec}
	_, err := w.WithTools([]*schema.ToolInfo{
		{Name: "search"}, {Name: "search"}, {Name: "get_time"}, {Name: "get_time"},
	})
	if err != nil {
		t.Fatalf("WithTools: %v", err)
	}
	if len(rec.gotToolNames) != 2 || rec.gotToolNames[0] != "search" || rec.gotToolNames[1] != "get_time" {
		t.Fatalf("WithTools should pass deduped tools, got %v", rec.gotToolNames)
	}
}
