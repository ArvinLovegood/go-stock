// Package localapi 提供 go-stock 的本地只读能力接口。
//
// 同一份工具注册表同时以两种方式暴露：
//   - REST: GET/POST /api/v1/...  （脚本、其他进程直接调用）
//   - MCP:  POST /mcp             （WorkBuddy 等 MCP 客户端作为连接器接入）
//
// 服务只监听回环地址，除 /health 外均要求 Bearer token；注册表里不存在任何写操作，
// HTTP 层还会拒绝 PUT/PATCH/DELETE，保证“只读”是可验证的硬约束而非口头约定。
package localapi

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

// ErrBadRequest 标记调用方参数错误，REST 层据此返回 400。
var ErrBadRequest = errors.New("bad request")

// ErrNotFound 标记工具或资源不存在，REST 层据此返回 404。
var ErrNotFound = errors.New("not found")

func badRequestf(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBadRequest, fmt.Sprintf(format, args...))
}

// Tool 是一个本地能力单元，REST 与 MCP 共用同一份定义与处理器。
type Tool struct {
	Name        string
	Title       string
	Description string
	// Schema 是顶层 JSON Schema，形如 {"type":"object","properties":{...},"required":[...]}。
	Schema map[string]any
	// Mutating 标记该工具会修改本地数据（提示词模板、技能配置等）。
	// 写工具默认不启用，必须由 GO_STOCK_LOCAL_API_WRITE=1 显式开启，
	// 避免"连上就能改 AI 行为"这种默认敞开的隐式授权。
	Mutating bool
	// Tier 是权限分级：read（默认可用）/ write（跟随写开关）/ danger（需单独显式开启）。
	// 留空等价于 read，兼容本包早期手写的工具定义。
	Tier string
	// RiskNote 说明高危工具的后果，用于设置页与 /api/v1/meta 提示。
	RiskNote string
	// Timeout 覆盖单次调用的默认上限；0 表示沿用 queryTimeout。
	Timeout time.Duration
	// Handler 执行操作。返回的 any 会被序列化为 JSON。
	Handler func(ctx context.Context, args map[string]any) (any, error)
}

// Registry 保存全部只读工具。构建完成后不再修改，可并发读取。
type Registry struct {
	order []string
	tools map[string]*Tool
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{tools: make(map[string]*Tool)}
}

// Add 注册工具；同名工具会被后者覆盖，并保持首次出现的顺序。
func (r *Registry) Add(t *Tool) {
	if r == nil || t == nil || t.Name == "" {
		return
	}
	if _, exists := r.tools[t.Name]; !exists {
		r.order = append(r.order, t.Name)
	}
	r.tools[t.Name] = t
}

// Get 按名称取工具。
func (r *Registry) Get(name string) (*Tool, bool) {
	if r == nil {
		return nil, false
	}
	t, ok := r.tools[name]
	return t, ok
}

// List 返回按名称排序的工具列表，保证不同进程/不同传输顺序一致。
func (r *Registry) List() []*Tool {
	if r == nil {
		return nil
	}
	names := append([]string(nil), r.order...)
	sort.Strings(names)
	out := make([]*Tool, 0, len(names))
	for _, name := range names {
		if t, ok := r.tools[name]; ok {
			out = append(out, t)
		}
	}
	return out
}

// Len 返回工具数量。
func (r *Registry) Len() int {
	if r == nil {
		return 0
	}
	return len(r.tools)
}

// Call 调用工具，并把 panic 收敛为错误，避免单个异常查询拖垮整个本地服务。
func (r *Registry) Call(ctx context.Context, name string, args map[string]any) (result any, err error) {
	if r == nil {
		return nil, fmt.Errorf("%w: unknown tool %q", ErrNotFound, name)
	}
	t, ok := r.Get(name)
	if !ok {
		return nil, fmt.Errorf("%w: unknown tool %q", ErrNotFound, name)
	}
	if args == nil {
		args = map[string]any{}
	}
	defer func() {
		if rec := recover(); rec != nil {
			result = nil
			err = fmt.Errorf("tool %s panicked: %v", name, rec)
		}
	}()
	return t.Handler(ctx, args)
}

// objectSchema 构造顶层 object schema。
func objectSchema(props map[string]any, required ...string) map[string]any {
	schema := map[string]any{
		"type":                 "object",
		"properties":           props,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func propString(desc string) map[string]any {
	return map[string]any{"type": "string", "description": desc}
}

func propStringDefault(desc, def string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "default": def}
}

func propStringEnum(desc, def string, values ...string) map[string]any {
	p := map[string]any{"type": "string", "description": desc, "enum": values}
	if def != "" {
		p["default"] = def
	}
	return p
}

func propInt(desc string, def, min, max int) map[string]any {
	p := map[string]any{"type": "integer", "description": desc}
	if def != 0 {
		p["default"] = def
	}
	// 只有正数才有意义：propInt(desc, 0, 1, 0) 是「ID 类参数」的常见写法，
	// 若照写 maximum=0 会得到 minimum=1 且 maximum=0 的自相矛盾 schema，
	// 让 MCP 客户端拒绝任何合法 ID。0 在这里表示"该方向不设边界"。
	if min > 0 {
		p["minimum"] = min
	}
	if max > 0 {
		p["maximum"] = max
	}
	return p
}

func propBool(desc string, def bool) map[string]any {
	return map[string]any{"type": "boolean", "description": desc, "default": def}
}

func propStringArray(desc string, minItems, maxItems int) map[string]any {
	p := map[string]any{
		"type":        "array",
		"description": desc,
		"items":       map[string]any{"type": "string"},
	}
	if minItems > 0 {
		p["minItems"] = minItems
	}
	if maxItems > 0 {
		p["maxItems"] = maxItems
	}
	return p
}

// argString 读取字符串参数，自动 trim。
func argString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	switch s := v.(type) {
	case string:
		return strings.TrimSpace(s)
	case fmt.Stringer:
		return strings.TrimSpace(s.String())
	default:
		return strings.TrimSpace(fmt.Sprint(s))
	}
}

// argStringDefault 读取字符串参数，缺省时返回 def。
func argStringDefault(args map[string]any, key, def string) string {
	if s := argString(args, key); s != "" {
		return s
	}
	return def
}

// argRawString 读取字符串参数但保留原始空白，用于提示词正文这类内容型字段。
// argString 会 TrimSpace，用作正文会吃掉结尾换行，长期累积会让模板 diff 变脏。
func argRawString(args map[string]any, key string) string {
	v, ok := args[key]
	if !ok || v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	return fmt.Sprint(v)
}

// argInt 读取整数参数并夹到 [min,max]；非法值回退到 def。
func argInt(args map[string]any, key string, def, min, max int) int {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	var n int
	switch t := v.(type) {
	case float64:
		n = int(t)
	case float32:
		n = int(t)
	case int:
		n = t
	case int64:
		n = int(t)
	case string:
		if _, err := fmt.Sscanf(strings.TrimSpace(t), "%d", &n); err != nil {
			return def
		}
	default:
		return def
	}
	if n < min {
		return min
	}
	if max > 0 && n > max {
		return max
	}
	return n
}

// argID 读取资源 ID。
//
// 与 argInt 的区别是**不做区间夹取**：id=-5 或 id="abc" 返回 0，由调用方报错。
// 若沿用 argInt(..., min=1)，非法值会被静默夹到 1，等于把一次错误调用变成
// “操作 1 号记录”，对删除类工具是不可接受的副作用。
func argID(args map[string]any, key string) int {
	v, ok := args[key]
	if !ok || v == nil {
		return 0
	}
	var n int
	switch t := v.(type) {
	case float64:
		n = int(t)
	case float32:
		n = int(t)
	case int:
		n = t
	case int64:
		n = int(t)
	case string:
		if _, err := fmt.Sscanf(strings.TrimSpace(t), "%d", &n); err != nil {
			return 0
		}
	default:
		return 0
	}
	if n < 0 {
		return 0
	}
	return n
}

// argBool 读取布尔参数；缺省或无法解析时返回 def。
func argBool(args map[string]any, key string, def bool) bool {
	v, ok := args[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case bool:
		return t
	case string:
		switch strings.ToLower(strings.TrimSpace(t)) {
		case "1", "true", "yes", "on":
			return true
		case "0", "false", "no", "off":
			return false
		default:
			return def
		}
	case float64:
		return t != 0
	case int:
		return t != 0
	default:
		return def
	}
}

// hasArg 判断调用方是否显式提供了某个参数（用于区分“不修改”和“改成空值”）。
func hasArg(args map[string]any, key string) bool {
	v, ok := args[key]
	return ok && v != nil
}

// argStringSlice 读取字符串数组；也接受逗号分隔的单个字符串。
func argStringSlice(args map[string]any, key string) []string {
	v, ok := args[key]
	if !ok || v == nil {
		if s := argString(args, key); s != "" {
			return splitCSV(s)
		}
		return nil
	}
	switch t := v.(type) {
	case []string:
		return cleanStrings(t)
	case []any:
		out := make([]string, 0, len(t))
		for _, item := range t {
			out = append(out, cleanStrings([]string{fmt.Sprint(item)})...)
		}
		return out
	case string:
		return splitCSV(t)
	default:
		return cleanStrings([]string{fmt.Sprint(t)})
	}
}

func splitCSV(s string) []string {
	return cleanStrings(strings.Split(s, ","))
}

func cleanStrings(in []string) []string {
	out := make([]string, 0, len(in))
	seen := make(map[string]struct{}, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, dup := seen[s]; dup {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
