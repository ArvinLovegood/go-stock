package localapi

// 本文件是「agent 工具 → 第三方接口」的桥接层。
//
// 背景：agent 内部已经有 200+ 个可用工具（行情/K线/资金流/龙虎榜/选股/研报/
// 公告/宏观经济/AI 深度分析……），逐个在 localapi 里重写一遍既不可能也不必要。
// 这里反过来做：把 agent 的工具快照当作唯一事实来源，把 eino 的 ToolInfo
// 直接翻译成 JSON Schema，把 InvokableRun 直接当作处理器，于是「agent 能调用的
// 能力」与「第三方能调用的能力」天然一致，以后 agent 加工具，本地接口自动跟上。
//
// 安全分层（默认最小暴露面）：
//   - read：只读查询 + AI 分析生成，默认可用；
//   - write：修改本地数据（分组、概念、提示词、技能、自选、计划、推送等），
//     跟随「允许写入」开关；
//   - danger：涉及真实资金下单、写入本地文件、增删改 MCP 服务（等价于任意命令执行），
//     必须额外用环境变量 GO_STOCK_LOCAL_API_DANGEROUS=1 显式开启，设置页只展示不可开。
//
// 工具源用注入的方式接进来（SetToolSource），而不是本包直接 import agent：
// 这样单元测试不需要拉起 agent 的整条装配链（依赖数据库设置），
// 生产环境由 main.go 注入 agent.BuiltinToolsForBridge。

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"

	"go-stock/backend/logger"
)

// 工具分级。空字符串等价于 read，兼容本包早期手写的工具定义。
const (
	TierRead   = "read"
	TierWrite  = "write"
	TierDanger = "danger"
)

const (
	// bridgeTimeout 是桥接工具的默认单次上限。这些工具走的是上游数据源，
	// 比本地库查询慢得多（部分要串多个接口），25s 的默认值明显不够。
	bridgeTimeout = 90 * time.Second
	// bridgeAITimeout 给「会调用大模型生成内容」的工具：一次深度分析可能跑几分钟。
	bridgeAITimeout = 240 * time.Second
	// bridgeDangerTimeout 高危工具（下单/写文件）不等待过久，失败重试比长时间挂起安全。
	bridgeDangerTimeout = 60 * time.Second
)

// dangerToolReasons 是必须显式开启才能暴露的工具，以及开启前应知道的后果。
// 只按名字前缀分不出「下单」和「查询持仓」，所以这里逐个列出。
var dangerToolReasons = map[string]string{
	"PlaceBinanceOrder":  "币安合约下单（真实资金）",
	"CancelBinanceOrder": "撤销币安合约订单（真实资金）",
	"PlaceOKXOrder":      "OKX 下单（真实资金）",
	"CancelOKXOrder":     "撤销 OKX 订单（真实资金）",
	"CreateMCPServer":    "新增 MCP 服务配置（可能引入任意命令执行）",
	"UpdateMCPServer":    "修改 MCP 服务配置（可能引入任意命令执行）",
	"DeleteMCPServer":    "删除 MCP 服务配置",
	"EnableMCPServer":    "启停 MCP 服务",
	"TestMCPServer":      "连接测试 MCP 服务（会向目标地址发起请求）",
	"MarkdownToImage":    "把 Markdown 渲染成 PNG 并写入本地磁盘",
}

// writeToolPrefixes 是「会修改本地状态」的工具名前缀。
// agent 的工具命名是动词开头的驼峰，前缀判定比逐个枚举稳，
// 新增同类工具时不需要回来改这张表。
var writeToolPrefixes = []string{
	"Create", "Update", "Delete", "Save", "Add", "Set", "Remove",
	"Merge", "Reorganize", "Enable", "Disable", "Follow", "Cleanup",
	"Send", "Batch", "Replace", "Insert", "Reset", "Import", "Upsert",
	"Toggle",
}

// aiToolNames 是会调用大模型生成内容的工具，单独给更长的超时。
var aiToolNames = map[string]bool{
	"AiRecommendStocks":         true,
	"GetAIAnalysisContent":      true,
	"FinancialQA":               true,
	"IndustryResearch":          true,
	"ComparableCompanyAnalysis": true,
	"StockEarningsReview":       true,
	"TrackingReport":            true,
	"FinanceSearch":             true,
	"FinanceDataQuery":          true,
	"QueryInsResearch":          true,
	"SelectAStock":              true,
	"HotspotDiscovery":          true,
}

var (
	bridgeSrcMu sync.RWMutex
	bridgeSrc   func() []tool.BaseTool
)

// SetToolSource 注入 agent 工具源。传 nil 表示不桥接（测试与精简构建的默认形态）。
// 必须在 localapi.Start 之前调用；工具构造会读取数据库设置，因此要放在 db.Init 之后。
func SetToolSource(fn func() []tool.BaseTool) {
	bridgeSrcMu.Lock()
	bridgeSrc = fn
	bridgeSrcMu.Unlock()
}

func getToolSource() func() []tool.BaseTool {
	bridgeSrcMu.RLock()
	defer bridgeSrcMu.RUnlock()
	return bridgeSrc
}

// bridgeTools 把 agent 工具快照按权限分成三组，供三张注册表分别持有。
func bridgeTools() (read, write, danger []*Tool) {
	src := getToolSource()
	if src == nil {
		return nil, nil, nil
	}
	raw := safeToolSnapshot(src)
	if len(raw) == 0 {
		return nil, nil, nil
	}

	seen := make(map[string]struct{}, len(raw))
	for _, bt := range raw {
		t := bridgeTool(bt)
		if t == nil {
			continue
		}
		if _, dup := seen[t.Name]; dup {
			continue
		}
		seen[t.Name] = struct{}{}
		switch t.Tier {
		case TierDanger:
			danger = append(danger, t)
		case TierWrite:
			write = append(write, t)
		default:
			read = append(read, t)
		}
	}
	logger.SugaredLogger.Infof("本地接口已桥接 agent 工具：只读 %d 个、写入 %d 个、高危 %d 个",
		len(read), len(write), len(danger))
	return read, write, danger
}

// safeToolSnapshot 调用工具源并吞掉 panic。
// 工具装配会读设置表，数据库未就绪（例如单元测试、极端早期启动）时宁可少一组工具，
// 也不能让本地接口整体起不来。
func safeToolSnapshot(src func() []tool.BaseTool) (out []tool.BaseTool) {
	defer func() {
		if rec := recover(); rec != nil {
			logger.SugaredLogger.Errorf("构建 agent 工具快照失败，本次跳过工具桥接: %v", rec)
			out = nil
		}
	}()
	return src()
}

// bridgeTool 把单个 eino 工具翻译成本包的 Tool。
func bridgeTool(bt tool.BaseTool) *Tool {
	if bt == nil {
		return nil
	}
	inv, ok := bt.(tool.InvokableTool)
	if !ok {
		// 流式工具没有一次性返回结果的能力，不适合作为请求-响应式接口暴露。
		return nil
	}
	info, err := safeToolInfo(bt)
	if err != nil || info == nil {
		logger.SugaredLogger.Debugf("跳过无法读取 schema 的 agent 工具: %v", err)
		return nil
	}
	name := strings.TrimSpace(info.Name)
	if name == "" {
		return nil
	}

	tier := classifyBridgeTool(name)
	return &Tool{
		Name:  name,
		Title: name,
		// 描述原样保留：这段文本决定第三方模型会不会选这个工具，改写只会丢语义。
		Description: strings.TrimSpace(info.Desc),
		Schema:      paramsSchema(info.ParamsOneOf),
		Mutating:    tier != TierRead,
		Tier:        tier,
		RiskNote:    dangerToolReasons[name],
		Timeout:     bridgeTimeoutFor(name, tier),
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			return runBridgeTool(ctx, name, inv, args)
		},
	}
}

// safeToolInfo 读取工具 schema，并吞掉单个工具实现里的 panic。
// 一个工具写坏了不应该让「整套工具都不可用」，最多是它自己不出现在列表里。
func safeToolInfo(bt tool.BaseTool) (info *schema.ToolInfo, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			info, err = nil, fmt.Errorf("工具 Info 崩溃: %v", rec)
		}
	}()
	return bt.Info(context.Background())
}

// classifyBridgeTool 判定工具分级。高危名单优先于前缀规则（下单项同样以动词开头）。
func classifyBridgeTool(name string) string {
	if _, ok := dangerToolReasons[name]; ok {
		return TierDanger
	}
	for _, prefix := range writeToolPrefixes {
		if strings.HasPrefix(name, prefix) {
			return TierWrite
		}
	}
	return TierRead
}

func bridgeTimeoutFor(name, tier string) time.Duration {
	if tier == TierDanger {
		return bridgeDangerTimeout
	}
	if aiToolNames[name] {
		return bridgeAITimeout
	}
	return bridgeTimeout
}

// paramsSchema 把 eino 的参数描述翻译成对外下发的 JSON Schema。
//
// ToJSONSchema 同时覆盖两种定义方式（ParameterInfo map 与原生 JSON Schema），
// 所以不需要在本包里重复实现参数建模。
func paramsSchema(p *schema.ParamsOneOf) map[string]any {
	empty := objectSchema(map[string]any{})
	if p == nil {
		return empty
	}
	js, err := p.ToJSONSchema()
	if err != nil || js == nil {
		return empty
	}
	raw, err := json.Marshal(js)
	if err != nil {
		return empty
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil || out == nil {
		return empty
	}
	// MCP 的 InputSchema 与 REST 调用方都按「顶层对象」传参，非 object 的 schema 没有意义。
	if typ, _ := out["type"].(string); typ != "object" {
		return empty
	}
	// $schema/$id 会让部分客户端去解析外部文档，这里只保留结构与约束。
	delete(out, "$schema")
	delete(out, "$id")
	if _, ok := out["properties"]; !ok {
		out["properties"] = map[string]any{}
	}
	return out
}

// runBridgeTool 执行 agent 工具，并把结果收敛成可直接序列化的形状。
//
// 用独立 goroutine 执行是为了控住超时：agent 里不少工具直接打 HTTP、不读 ctx，
// 就地调用会把并发槽位长期占住；这里靠 select 保证请求到点即返回。
func runBridgeTool(ctx context.Context, name string, inv tool.InvokableTool, args map[string]any) (any, error) {
	if args == nil {
		args = map[string]any{}
	}
	payload, err := json.Marshal(args)
	if err != nil {
		return nil, badRequestf("参数无法序列化为 JSON: %v", err)
	}

	type outcome struct {
		value any
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				done <- outcome{err: fmt.Errorf("工具 %s 执行崩溃: %v", name, rec)}
			}
		}()
		raw, err := inv.InvokableRun(ctx, string(payload))
		if err != nil {
			done <- outcome{err: err}
			return
		}
		done <- outcome{value: normalizeBridgeResult(raw)}
	}()

	select {
	case out := <-done:
		return out.value, out.err
	case <-ctx.Done():
		return nil, fmt.Errorf("工具 %s 未在时限内返回: %w", name, ctx.Err())
	}
}

// normalizeBridgeResult 把 agent 工具的字符串结果转成结构化数据。
//
// agent 工具的返回约定不统一：有的返回 JSON 字符串，有的返回 Markdown 文本。
// 能解析成 JSON 就原样透出（调用方拿到的就是对象/数组），否则包一层 text，
// 保证 REST 与 MCP 的 data 字段始终是合法 JSON，而不是一段被转义的字符串。
func normalizeBridgeResult(raw string) any {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return map[string]any{"text": ""}
	}
	if c := trimmed[0]; c == '{' || c == '[' {
		if json.Valid([]byte(trimmed)) {
			var v any
			if err := json.Unmarshal([]byte(trimmed), &v); err == nil {
				return v
			}
		}
	}
	return map[string]any{"text": raw}
}
