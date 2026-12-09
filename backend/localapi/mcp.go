package localapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	mcpserver "github.com/mark3labs/mcp-go/server"

	"go-stock/backend/logger"
)

const (
	// mcpSessionIdleTTL 是没有任何请求之后还会保留会话的时间。
	// 配合事件存储，短暂断线可以接着同一个会话恢复，而不是立刻拆掉。
	mcpSessionIdleTTL = 6 * time.Hour
)

// mcpHeartbeatInterval 是 SSE 监听流的心跳间隔。
// 不发数据时，第三方客户端会把连接当成断开（常见空闲阈值 30～60 秒）然后整段重连。
var mcpHeartbeatInterval = 15 * time.Second

// mcpServer 是 mcp-go 服务端的类型别名。
// 用别名而不是在 api.go 里直接引用第三方包，是为了让 Server 结构体的依赖更轻。
type mcpServer = mcpserver.MCPServer

// mcpHandler 把同一份工具注册表暴露为 MCP Streamable HTTP 端点。
//
// 这样 WorkBuddy 之类的 MCP 客户端只需配置一个 URL + Authorization header，
// 就能把 go-stock 当成连接器使用，而不需要为每个客户端单独写适配层。
func (s *Server) mcpHandler() http.Handler {
	// instructions 只在 initialize 时下发一次，不能写成“当前是只读/可写”这种会过期的判断，
	// 否则用户运行期打开写权限后，客户端看到的仍是旧文案。
	instructions := "go-stock 本地数据接口：与桌面端 AI 完全相同的一套工具——A股/港股/美股行情、K线、分时、" +
		"资金流、龙虎榜、板块与题材、涨停梯队、选股器、研报公告、宏观经济，以及 AI 深度分析与历史分析报告。" +
		"工具按业务域分组（行情、市场全景、选股、个股研究、资讯、基金与其它品种、AI 分析、知识与记忆、配置、推送、数字货币、系统）；" +
		"桌面端「设置 → 本地接口 → 业务域订阅」可以只保留需要的域，被关掉的域不会出现在 tools/list 中。" +
		"写工具（自选分组、概念、提示词模板、技能、交易计划、消息推送）由桌面端「设置 → 本地接口 → 允许写入」控制，" +
		"未开启时不会出现在列表中；高危工具（真实资金下单、本地文件写入、MCP 服务配置变更）默认不暴露，" +
		"需要以环境变量 " + envDanger + "=1 重启 go-stock。"
	srv := mcpserver.NewMCPServer(
		"go-stock",
		s.version,
		// listChanged=true：工具表变化时向已连接的客户端推送 notifications/tools/list_changed，
		// 客户端据此重新拉取 tools/list，运行期切换写权限才能被感知。
		mcpserver.WithToolCapabilities(true),
		mcpserver.WithRecovery(),
		mcpserver.WithInstructions(instructions),
	)

	for _, entry := range s.buildMCPTools(s.enabledTools()) {
		srv.AddTool(entry.Tool, entry.Handler)
	}
	s.mcpSrv = srv

	// 心跳保住监听流；事件存储让断线后的 GET 能按 Last-Event-ID 续上，
	// 而不是把会话立刻注销，逼客户端重新 initialize。
	stream := mcpserver.NewStreamableHTTPServer(srv,
		mcpserver.WithHeartbeatInterval(mcpHeartbeatInterval),
		mcpserver.WithEventStore(mcpserver.NewInMemoryEventStore()),
		mcpserver.WithSessionIdleTTL(mcpSessionIdleTTL),
	)
	s.mcpShutdown = stream.Shutdown
	return stream
}

// buildMCPTools 把注册表里的工具转成 mcp-go 的 ServerTool。
func (s *Server) buildMCPTools(tools []*Tool) []mcpserver.ServerTool {
	out := make([]mcpserver.ServerTool, 0, len(tools))
	for _, t := range tools {
		reg, _, ok := s.findTool(t.Name)
		if !ok {
			continue
		}
		mcpTool := mcp.NewTool(t.Name, mcp.WithDescription(toolDescription(t)))
		mcpTool.InputSchema = mcp.ToolInputSchema{
			Type:       "object",
			Properties: schemaProperties(t.Schema),
			Required:   schemaRequired(t.Schema),
		}
		out = append(out, mcpserver.ServerTool{Tool: mcpTool, Handler: s.mcpToolHandler(reg, t)})
	}
	return out
}

// syncMCPTools 把 MCP 的工具表整体重建为「当前真正可调用」的那一份。
//
// MCP 客户端的 tools/list 读的是注册快照，不会按请求回查注册表，
// 所以写开关或业务域订阅一变，就必须整体替换并推送 list_changed，
// 否则会出现「REST 已经看不到这个工具，MCP 客户端却还在列表里」的不一致。
func (s *Server) syncMCPTools() {
	srv := s.mcpSrv
	if srv == nil {
		// 还没构建 HTTP 处理器时不用同步：构建时会按当时状态注册。
		return
	}
	srv.SetTools(s.buildMCPTools(s.enabledTools())...)
}

func (s *Server) mcpToolHandler(reg *Registry, t *Tool) mcpserver.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		cctx, cancel := context.WithTimeout(ctx, timeoutOf(t))
		defer cancel()

		if _, msg, denied := s.denialReason(t); denied {
			return mcp.NewToolResultError(msg), nil
		}
		if s.sem != nil {
			select {
			case s.sem <- struct{}{}:
				defer func() { <-s.sem }()
			default:
				logger.SugaredLogger.Warnf("MCP 工具 %s 因并发上限被拒绝", t.Name)
				return mcp.NewToolResultError("并发查询过多，请稍后重试"), nil
			}
		}
		if t.Mutating {
			if raw, err := json.Marshal(auditArgs(req.GetArguments())); err == nil {
				logger.SugaredLogger.Infof("[audit] MCP 调用 tool=%s tier=%s args=%s", t.Name, tierOf(t), string(raw))
			}
		}

		data, err := reg.Call(cctx, t.Name, req.GetArguments())
		if err != nil {
			// 业务错误通过 isError 结果返回，让模型能看到原因并自行调整参数；
			// 协议级错误才用 error 返回值。
			return mcp.NewToolResultError(err.Error()), nil
		}
		raw, err := json.Marshal(data)
		if err != nil {
			return mcp.NewToolResultError(fmt.Sprintf("结果序列化失败: %v", err)), nil
		}
		res := mcp.NewToolResultText(string(raw))
		// StructuredContent 必须是对象：桥接工具可能返回数组或纯文本包裹，
		// 塞进去会让部分客户端校验失败，因此只对对象形态附带。
		if obj, ok := data.(map[string]any); ok {
			res.StructuredContent = obj
		}
		return res, nil
	}
}

func toolDescription(t *Tool) string {
	if t.Title == "" {
		return t.Description
	}
	return t.Title + "：" + t.Description
}

func schemaProperties(schema map[string]any) map[string]any {
	if v, ok := schema["properties"].(map[string]any); ok {
		return v
	}
	return map[string]any{}
}

func schemaRequired(schema map[string]any) []string {
	switch v := schema["required"].(type) {
	case []string:
		return v
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}
