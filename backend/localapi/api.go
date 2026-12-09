package localapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-stock/backend/logger"
)

const (
	// DefaultAddr 是默认监听地址。端口选一个不常见的值，降低与其他本地服务冲突的概率。
	DefaultAddr = "127.0.0.1:32168"
	// envAddr 覆盖监听地址；host 不是回环地址时会被强制改回 127.0.0.1。
	envAddr = "GO_STOCK_LOCAL_API_ADDR"
	// envEnabled 设为 off/0/false/disabled 可整体关闭本地接口。
	envEnabled = "GO_STOCK_LOCAL_API"
	// envWrite 设为 1/on/true 才启用管理类写工具（提示词模板、技能 CRUD）。
	// 默认关闭：连接器首先是数据出口，改行为必须由使用者显式决定。
	envWrite = "GO_STOCK_LOCAL_API_WRITE"
	// envDanger 设为 1/on/true 才暴露高危工具（真实资金下单、写本地文件、增删改 MCP 服务）。
	// 默认关闭，且不提供设置页开关：这类能力只能靠显式配置环境变量打开，
	// 避免一次误点把"账户能下单"或"能执行任意命令"开放给任何持有 token 的本地程序。
	envDanger = "GO_STOCK_LOCAL_API_DANGEROUS"

	maxBodyBytes   = 1 << 20 // 1 MiB
	maxConcurrent  = 16
	listenAttempts = 10

	// 只限制请求头，挡住慢速头攻击。不能再设 ReadTimeout：
	// 它是整段请求的读截止时间，会套在已经建立的 MCP 长连接上。
	localAPIReadHeaderTimeout = 10 * time.Second
	// 两次请求之间的保活。短于一次分析里的停顿时，客户端复用旧连接会撞上
	// 已被关掉的连接，表现就是「连接器掉线，正在重连」。
	localAPIIdleTimeout = 10 * time.Minute
)

// Server 是本地接口的生命周期载体。
type Server struct {
	// registry 是始终可用的只读工具集合（行情、板块、新闻、模板与技能的查询、
	// agent 桥接来的只读与 AI 分析工具）。
	registry *Registry
	// writeRegistry 是修改本地状态的工具集合，仅在写开关为 true 时可调用。
	writeRegistry *Registry
	// dangerRegistry 是高危工具集合（下单、写文件、MCP 服务管理），
	// 仅在进程级开关 dangerEnabled 为 true 时才注册与可见。
	// 它不做运行期切换：这类能力的授权应当是一次明确的进程启动决策。
	dangerRegistry *Registry
	dangerEnabled  bool
	// allowWrite 运行期可变：设置页切换后立即生效，无需重启应用。
	allowWrite atomic.Bool
	// domainsOff 存被关闭的业务域（map[string]bool 的不可变快照），
	// 同样支持运行期切换。用 atomic.Value 而不是加锁读，是为了让每次工具列表
	// 与每次工具调用都不必抢锁。
	domainsOff atomic.Value
	// mcpSrv 是 MCP 服务实例。MCP 的工具表在启动时一次性注册，
	// 因此切换写权限时必须同步增删写工具，否则 MCP 侧永远是启动时的快照。
	mcpSrv *mcpServer
	// mcpShutdown 关掉传输层的会话与心跳清扫。本地接口反复启停时要调用，
	// 否则 SSE 监听协程和会话清扫会留在进程里。
	mcpShutdown func(context.Context) error
	// tokenMu 保护 token，支持运行期重置。
	tokenMu    sync.RWMutex
	token      string
	version    string
	statePath  string
	configPath string
	httpSrv    *http.Server
	addr       string
	startedAt  time.Time
	sem        chan struct{}
}

// WriteEnabled 返回写开关当前值。
func (s *Server) WriteEnabled() bool {
	return s != nil && s.allowWrite.Load()
}

// DangerEnabled 返回高危工具是否已显式开启（仅由环境变量决定）。
func (s *Server) DangerEnabled() bool {
	return s != nil && s.dangerEnabled
}

// SetWriteEnabled 运行期切换写能力；只影响当前进程，持久化由 Manager 负责。
//
// MCP 的工具表不是按请求查注册表，而是一份已注册的快照，所以这里必须同步
// 增删写工具：否则设置页开了写权限，REST 能看到写工具，MCP 客户端却永远看不到。
func (s *Server) SetWriteEnabled(enable bool) {
	if s == nil {
		return
	}
	if prev := s.allowWrite.Swap(enable); prev == enable {
		return
	}
	s.syncMCPTools()
}

// SetDisabledDomains 运行期切换业务域订阅；只影响当前进程，持久化由 Manager 负责。
//
// 与写开关同理，必须重建 MCP 工具表：域是"哪些工具存在"的问题，
// 而客户端的 tools/list 来自注册快照，不跟着改就会一直在列表里看到已关掉的域。
func (s *Server) SetDisabledDomains(keys []string) {
	if s == nil {
		return
	}
	clean := normalizeDomains(keys)
	next := make(map[string]bool, len(clean))
	for _, k := range clean {
		next[k] = true
	}
	prev, _ := s.domainsOff.Load().(map[string]bool)
	if sameDomainSet(prev, next) {
		return
	}
	s.domainsOff.Store(next)
	s.syncMCPTools()
}

// DomainEnabled 返回某业务域当前是否启用。
func (s *Server) DomainEnabled(key string) bool {
	if s == nil {
		return true
	}
	off, _ := s.domainsOff.Load().(map[string]bool)
	return !off[key]
}

// DisabledDomains 返回当前关闭的域（稳定顺序），供状态与日志使用。
func (s *Server) DisabledDomains() []string {
	if s == nil {
		return nil
	}
	off, _ := s.domainsOff.Load().(map[string]bool)
	out := make([]string, 0, len(off))
	for k, v := range off {
		if v {
			out = append(out, k)
		}
	}
	return normalizeDomains(out)
}

func sameDomainSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// storeDisabledDomains 把域列表写成不可变快照（启动路径用，不做 MCP 同步）。
func (s *Server) storeDisabledDomains(keys []string) {
	clean := normalizeDomains(keys)
	off := make(map[string]bool, len(clean))
	for _, k := range clean {
		off[k] = true
	}
	s.domainsOff.Store(off)
}

// Start 启动本地接口并登记到包级管理器，供设置页运行期启停。
// 被配置或环境变量关闭时返回 (nil, nil)。
func Start(version string) (*Server, error) {
	return managerStart(version)
}

// start 是不经过管理器的启动入口，供测试直接构造服务。
func start(version, statePath string) (*Server, error) {
	return startWithConfig(version, statePath, filepath.Join(filepath.Dir(statePath), "local-api-config.json"))
}

func startWithConfig(version, statePath, configPath string) (*Server, error) {
	cfg := loadConfig(configPath)
	cfgEnabled, cfgWrite := resolvedSwitches(cfg)
	if !cfgEnabled {
		logger.SugaredLogger.Infof("本地接口已在设置中关闭（%s）", configPath)
		return nil, nil
	}

	addr := resolveListenAddr()
	ln, actualAddr, err := listenWithFallback(addr, listenAttempts)
	if err != nil {
		return nil, fmt.Errorf("监听 %s 失败: %w", addr, err)
	}

	token, prevAddr, err := loadOrCreateToken(statePath)
	if err != nil {
		_ = ln.Close()
		return nil, err
	}

	s := &Server{
		registry:       NewDefaultRegistry(),
		writeRegistry:  NewRegistry(),
		dangerRegistry: NewRegistry(),
		version:        version,
		token:          token,
		statePath:      statePath,
		configPath:     configPath,
		addr:           actualAddr,
		startedAt:      time.Now(),
		sem:            make(chan struct{}, maxConcurrent),
		dangerEnabled:  envDangerEnabled(),
	}
	s.allowWrite.Store(cfgWrite)
	// 域订阅在启动时定基线；之后由设置页运行期切换。
	// 先 Store 再挂工具，enabledTools 才能按配置过滤首次注册的 MCP 工具表。
	s.storeDisabledDomains(cfg.DisabledDomains)
	// 先挂 agent 桥接工具，再挂本包精写的工具：同名时后者覆盖，
	// 保证 stock_quote 这类做过字段清洗的接口不会被桥接版本悄悄替换掉。
	bridgeRead, bridgeWrite, bridgeDanger := bridgeTools()
	for _, t := range bridgeRead {
		s.registry.Add(t)
	}
	for _, t := range bridgeWrite {
		s.writeRegistry.Add(t)
	}
	for _, t := range bridgeDanger {
		s.dangerRegistry.Add(t)
	}
	for _, t := range managementReadTools() {
		s.registry.Add(t)
	}
	for _, t := range reportReadTools() {
		s.registry.Add(t)
	}
	// 推荐记录已拆成 4 个工具（列表/详情/提示词/统计），
	// 这里显式再挂一次，同名覆盖 NewDefaultRegistry 里的版本，保证两套入口一致。
	for _, t := range recommendationReadTools() {
		s.registry.Add(t)
	}
	for _, t := range managementWriteTools() {
		s.writeRegistry.Add(t)
	}
	s.httpSrv = &http.Server{
		Handler:           s.middleware(s.routes()),
		ReadHeaderTimeout: localAPIReadHeaderTimeout,
		// 不设 ReadTimeout / WriteTimeout：二者都会按固定时长切断 MCP 的 SSE 长连接。
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  localAPIIdleTimeout,
	}

	go func() {
		if err := s.httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.SugaredLogger.Errorf("本地只读接口服务退出: %v", err)
		}
	}()

	baseURL := "http://" + actualAddr
	writeEnabled := s.WriteEnabled()
	if err := s.persistState(); err != nil {
		logger.SugaredLogger.Warnf("写入连接信息失败（不影响服务运行）: %v", err)
	}
	if prevAddr != "" && prevAddr != actualAddr {
		logger.SugaredLogger.Warnf("本地接口端口发生变化：上次 %s，本次 %s（token 不变）", prevAddr, actualAddr)
	}
	logger.SugaredLogger.Infof("本地接口已启动: %s（MCP: %s/mcp，token 文件: %s，可用工具 %d 个：只读 %d / 写 %d，写入开关: %v）",
		baseURL, baseURL, statePath, len(s.enabledTools()), s.registry.Len(), s.writeRegistry.Len(), writeEnabled)
	if off := s.DisabledDomains(); len(off) > 0 {
		logger.SugaredLogger.Infof("业务域订阅：已关闭 %d 个（%s），其余 %d 个启用",
			len(off), strings.Join(off, ","), len(allDomains)-len(off))
	}
	if s.DangerEnabled() {
		logger.SugaredLogger.Warnf("本地接口已暴露高危工具 %d 个（%s=1）：包含真实资金下单、写本地文件与 MCP 服务管理",
			s.dangerRegistry.Len(), envDanger)
	} else if s.dangerRegistry.Len() > 0 {
		logger.SugaredLogger.Infof("高危工具 %d 个默认不暴露；如需开启请设置 %s=1 后重启",
			s.dangerRegistry.Len(), envDanger)
	}
	if writeEnabled {
		logger.SugaredLogger.Warnf("本地接口已开启写能力：提示词模板与技能可被持有 token 的本地程序修改")
	}
	return s, nil
}

// persistState 把当前端口、token 与写开关写回状态文件（0600）。
func (s *Server) persistState() error {
	if s == nil || s.statePath == "" {
		return nil
	}
	baseURL := "http://" + s.addr
	writeEnabled := s.WriteEnabled()
	return writeStateFile(s.statePath, stateFile{
		App:          "go-stock",
		Addr:         s.addr,
		BaseURL:      baseURL,
		MCPURL:       baseURL + "/mcp",
		Token:        s.Token(),
		Version:      s.version,
		PID:          os.Getpid(),
		StartedAt:    s.startedAt,
		ReadOnly:     !writeEnabled,
		WriteEnabled: writeEnabled,
	})
}

// Stop 优雅关闭服务；token 文件保留，重启后连接器无需重新配置。
func (s *Server) Stop(ctx context.Context) error {
	if s == nil || s.httpSrv == nil {
		return nil
	}
	// 先结束 MCP 会话，监听中的 GET 才会返回，否则 Shutdown 会一直等到连接自己断开。
	if s.mcpShutdown != nil {
		if err := s.mcpShutdown(ctx); err != nil {
			logger.SugaredLogger.Warnf("关闭 MCP 会话失败: %v", err)
		}
	}
	err := s.httpSrv.Shutdown(ctx)
	logger.SugaredLogger.Infof("本地接口已停止: %s", s.addr)
	return err
}

// Addr 返回实际监听地址（端口回退后可能与配置不同）。
func (s *Server) Addr() string {
	if s == nil {
		return ""
	}
	return s.addr
}

// Token 返回当前 token，供设置页展示与测试使用。
func (s *Server) Token() string {
	if s == nil {
		return ""
	}
	s.tokenMu.RLock()
	defer s.tokenMu.RUnlock()
	return s.token
}

// StatePath 返回连接信息文件路径。
func (s *Server) StatePath() string {
	if s == nil {
		return ""
	}
	return s.statePath
}

func (s *Server) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")

		// 方法约束：写操作一律走 POST /api/v1/tools/{name}，
		// 只放行 MCP 会话管理所需的 DELETE /mcp。
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodPost:
		case http.MethodOptions:
			w.Header().Set("Allow", "GET, HEAD, POST, OPTIONS")
			w.WriteHeader(http.StatusNoContent)
			return
		case http.MethodDelete:
			if r.URL.Path != "/mcp" {
				writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "写操作请用 POST /api/v1/tools/{name}")
				return
			}
		default:
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", "写操作请用 POST /api/v1/tools/{name}")
			return
		}

		defer func() {
			if rec := recover(); rec != nil {
				logger.SugaredLogger.Errorf("本地接口 panic: %v (%s %s)", rec, r.Method, r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal_error", "服务内部错误")
			}
		}()

		// /mcp 不走这道闸门。GET 是挂起的 SSE，占着名额直到客户端断开；
		// 断线又往往没有写操作，服务端发现不了，名额会一直漏。
		// 漏满之后新的 initialize / tools/call 会被打成普通 429，
		// 而不是 JSON-RPC 错误，客户端就当成传输层断开并整段重连。
		// 重查询的并发限制在 MCP 工具执行处单独做。
		if r.URL.Path != "/health" && r.URL.Path != "/mcp" {
			select {
			case s.sem <- struct{}{}:
				defer func() { <-s.sem }()
			default:
				writeError(w, http.StatusTooManyRequests, "busy", "并发查询过多，请稍后重试")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	// /health 不校验 token，但仍限制回环来源，便于客户端探测服务是否就绪。
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackAddr(r.RemoteAddr) {
			writeError(w, http.StatusForbidden, "forbidden", "只允许本机回环地址访问")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":       "ok",
			"app":          "go-stock",
			"version":      s.version,
			"pid":          os.Getpid(),
			"uptime":       time.Since(s.startedAt).Round(time.Second).String(),
			"readOnly":     !s.WriteEnabled(),
			"writeEnabled": s.WriteEnabled(),
		})
	})

	authed := func(h http.HandlerFunc) http.Handler { return s.requireAuth(h) }

	mux.Handle("GET /api/v1/meta", authed(s.handleMeta))
	mux.Handle("GET /api/v1/tools", authed(s.handleTools))
	mux.Handle("GET /api/v1/domains", authed(s.handleDomains))
	mux.Handle("POST /api/v1/tools/{name}", authed(s.handleToolCall))

	// 便捷 GET：给脚本用，避免每次都拼 JSON body。
	mux.Handle("GET /api/v1/quote", authed(s.convenience("stock_quote", func(r *http.Request) map[string]any {
		return map[string]any{"codes": r.URL.Query().Get("codes")}
	})))
	mux.Handle("GET /api/v1/kline", authed(s.convenience("stock_kline", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"code": q.Get("code"), "period": q.Get("period"), "limit": q.Get("limit")}
	})))
	mux.Handle("GET /api/v1/minute", authed(s.convenience("stock_minute", func(r *http.Request) map[string]any {
		return map[string]any{"code": r.URL.Query().Get("code")}
	})))
	mux.Handle("GET /api/v1/search", authed(s.convenience("stock_search", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"keyword": q.Get("q"), "limit": q.Get("limit")}
	})))
	mux.Handle("GET /api/v1/followed", authed(s.convenience("followed_stocks", func(r *http.Request) map[string]any {
		return map[string]any{"group_id": r.URL.Query().Get("group_id")}
	})))
	mux.Handle("GET /api/v1/market/overview", authed(s.convenience("market_overview", func(r *http.Request) map[string]any {
		return map[string]any{"days": r.URL.Query().Get("days")}
	})))
	mux.Handle("GET /api/v1/sector/flow", authed(s.convenience("sector_fund_flow", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"top": q.Get("top"), "direction": q.Get("direction")}
	})))
	mux.Handle("GET /api/v1/news", authed(s.convenience("market_news", func(r *http.Request) map[string]any {
		return map[string]any{"limit": r.URL.Query().Get("limit")}
	})))
	mux.Handle("GET /api/v1/iwencai", authed(s.convenience("iwencai_query", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"query": q.Get("q"), "limit": q.Get("limit")}
	})))
	mux.Handle("GET /api/v1/ai/recommendations", authed(s.convenience("ai_recommendations", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		args := map[string]any{
			"keyword":    q.Get("keyword"),
			"stock_code": q.Get("stock_code"),
			"stock_name": q.Get("stock_name"),
			"bk_name":    q.Get("bk_name"),
			"model_name": q.Get("model_name"),
			"start_date": q.Get("start_date"),
			"end_date":   q.Get("end_date"),
			"page":       q.Get("page"),
			"page_size":  q.Get("page_size"),
		}
		// 兼容旧参数 limit：等价于 page_size，方便已有脚本不改就能跑。
		if q.Get("limit") != "" && q.Get("page_size") == "" {
			args["page_size"] = q.Get("limit")
		}
		if v := q.Get("enable_alert"); v != "" {
			// 便捷 GET 不走 JSON Schema 校验，这里直接转成布尔，
			// 与 MCP 侧 enable_alert 的类型保持一致。
			args["enable_alert"] = strings.EqualFold(v, "true") || v == "1" || strings.EqualFold(v, "yes")
		}
		return args
	})))
	mux.Handle("GET /api/v1/ai/recommendations/stats", authed(s.convenience("ai_recommendation_stats", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"date": q.Get("date"), "days": q.Get("days")}
	})))
	mux.Handle("GET /api/v1/ai/recommendations/{id}", authed(s.convenience("ai_recommendation_get", func(r *http.Request) map[string]any {
		return map[string]any{"id": r.PathValue("id"), "with_prompts": r.URL.Query().Get("with_prompts")}
	})))
	mux.Handle("GET /api/v1/ai/recommendations/{id}/prompts", authed(s.convenience("ai_recommendation_prompts", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"id": r.PathValue("id"), "part": q.Get("part"), "max_length": q.Get("max_length")}
	})))

	// 提示词模板与技能的只读便捷入口；写操作统一走 POST /api/v1/tools/{name}，
	// 强制带 JSON body，避免用 GET 触发状态变更。
	mux.Handle("GET /api/v1/prompts", authed(s.convenience("prompt_templates_list", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"name": q.Get("name"), "type": q.Get("type"), "content": q.Get("content"), "page": q.Get("page"), "page_size": q.Get("page_size")}
	})))
	mux.Handle("GET /api/v1/prompts/{id}", authed(s.convenience("prompt_template_get", func(r *http.Request) map[string]any {
		return map[string]any{"id": r.PathValue("id")}
	})))
	mux.Handle("GET /api/v1/skills", authed(s.convenience("skills_list", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{"name": q.Get("name"), "category": q.Get("category"), "enable": q.Get("enable"), "page": q.Get("page"), "page_size": q.Get("page_size")}
	})))
	mux.Handle("GET /api/v1/skills/{id}", authed(s.convenience("skill_get", func(r *http.Request) map[string]any {
		return map[string]any{"id": r.PathValue("id")}
	})))

	// 历史 AI 分析报告：列表 / 按股票取最新 / 按 ID 取全文。
	// 注意 latest 必须能排在 {id} 之前被匹配：Go 1.22 的 ServeMux 里字面量路径
	// 比通配路径更具体，会自动优先，与注册顺序无关。
	mux.Handle("GET /api/v1/reports", authed(s.convenience("ai_reports_list", func(r *http.Request) map[string]any {
		q := r.URL.Query()
		return map[string]any{
			"stock_code":   q.Get("stock_code"),
			"stock_name":   q.Get("stock_name"),
			"question":     q.Get("question"),
			"model_name":   q.Get("model_name"),
			"chat_id":      q.Get("chat_id"),
			"start_date":   q.Get("start_date"),
			"end_date":     q.Get("end_date"),
			"page":         q.Get("page"),
			"page_size":    q.Get("page_size"),
			"with_content": q.Get("with_content"),
		}
	})))
	mux.Handle("GET /api/v1/reports/latest", authed(s.convenience("ai_report_latest", func(r *http.Request) map[string]any {
		return map[string]any{"stock_code": r.URL.Query().Get("stock_code")}
	})))
	mux.Handle("GET /api/v1/reports/{id}", authed(s.convenience("ai_report_get", func(r *http.Request) map[string]any {
		return map[string]any{"id": r.PathValue("id")}
	})))

	mux.Handle("/mcp", s.requireAuth(s.mcpHandler()))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "未知路径，可用端点见 GET /api/v1/meta")
	})
	return mux
}

// enabledTools 返回当前可调用的工具：只读工具始终可用，写工具需显式开启，
// 高危工具需进程级开关（环境变量）开启，且三者都受业务域订阅约束。
func (s *Server) enabledTools() []*Tool {
	out := make([]*Tool, 0, s.registry.Len())
	for _, t := range s.registry.List() {
		if s.domainAllowed(t) {
			out = append(out, t)
		}
	}
	if s.WriteEnabled() && s.writeRegistry != nil {
		for _, t := range s.writeRegistry.List() {
			if s.domainAllowed(t) {
				out = append(out, t)
			}
		}
	}
	if s.DangerEnabled() && s.dangerRegistry != nil {
		for _, t := range s.dangerRegistry.List() {
			if s.domainAllowed(t) {
				out = append(out, t)
			}
		}
	}
	return out
}

// domainAllowed 判断工具所属业务域是否启用。
// 域只看"要不要这项能力"，不改变权限分级：关域只是让工具从列表消失、直接调用被拒。
func (s *Server) domainAllowed(t *Tool) bool {
	if t == nil {
		return false
	}
	return s.DomainEnabled(domainOfTool(t.Name, tierOf(t)))
}

// findTool 在整个服务范围内定位工具，并返回它所属的注册表。
func (s *Server) findTool(name string) (*Registry, *Tool, bool) {
	if t, ok := s.registry.Get(name); ok {
		return s.registry, t, true
	}
	if s.writeRegistry != nil {
		if t, ok := s.writeRegistry.Get(name); ok {
			return s.writeRegistry, t, true
		}
	}
	if s.dangerRegistry != nil {
		if t, ok := s.dangerRegistry.Get(name); ok {
			return s.dangerRegistry, t, true
		}
	}
	return nil, nil, false
}

// tierOf 返回工具的分级；手写工具没填 Tier 时按 Mutating 推断。
func tierOf(t *Tool) string {
	if t.Tier != "" {
		return t.Tier
	}
	if t.Mutating {
		return TierWrite
	}
	return TierRead
}

// denialReason 判断工具当前是否被开关挡住，返回拒绝码与给调用方的说明。
// 域订阅优先判定：用户刚关掉某个域时，提示"该域已关闭"比提示"写工具默认关闭"更贴近意图。
// 高危其次：即使域与写权限都开着，下单类工具也不应该被顺手放出来。
func (s *Server) denialReason(t *Tool) (code, message string, denied bool) {
	domain := domainOfTool(t.Name, tierOf(t))
	if !s.DomainEnabled(domain) {
		return "domain_disabled",
			"工具 " + t.Name + " 属于已关闭的业务域「" + DomainName(domain) + "」；" +
				"如需使用，请到桌面端「设置 → 本地接口 → 业务域订阅」重新勾选", true
	}
	switch tierOf(t) {
	case TierDanger:
		if !s.DangerEnabled() {
			return "danger_disabled",
				"高危工具默认关闭（可能涉及真实资金下单、本地文件写入或 MCP 服务配置变更）；" +
					"如确需开放，请设置环境变量 " + envDanger + "=1 后重启 go-stock", true
		}
	case TierWrite:
		if !s.WriteEnabled() {
			return "write_disabled",
				"写工具默认关闭；如需通过本地接口修改数据，请开启桌面端「设置 → 本地接口 → 允许写入」" +
					"或设置环境变量 " + envWrite + "=1 后重启 go-stock", true
		}
	}
	return "", "", false
}

// timeoutOf 返回该工具的调用上限。
func timeoutOf(t *Tool) time.Duration {
	if t != nil && t.Timeout > 0 {
		return t.Timeout
	}
	return queryTimeout
}

func (s *Server) handleMeta(w http.ResponseWriter, r *http.Request) {
	tools := s.enabledTools()
	list := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		list = append(list, map[string]any{
			"name":        t.Name,
			"title":       t.Title,
			"description": t.Description,
			"mutating":    t.Mutating,
			"tier":        tierOf(t),
			"domain":      domainOfTool(t.Name, tierOf(t)),
			"riskNote":    t.RiskNote,
		})
	}
	disabled := make([]string, 0)
	if !s.WriteEnabled() && s.writeRegistry != nil {
		for _, t := range s.writeRegistry.List() {
			disabled = append(disabled, t.Name)
		}
	}
	disabledDanger := make([]string, 0)
	if !s.DangerEnabled() && s.dangerRegistry != nil {
		for _, t := range s.dangerRegistry.List() {
			disabledDanger = append(disabledDanger, t.Name)
		}
	}
	writeOn, dangerOn := s.WriteEnabled(), s.DangerEnabled()
	// counts 只统计「当前真正可调用」的数量，与 tools 列表长度保持一致；
	// 域订阅同样参与过滤，否则关掉一个域后总数对不上。
	readCount, writeCount, dangerCount := countByTier(tools)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok": true,
		"data": map[string]any{
			"app":                 "go-stock",
			"version":             s.version,
			"readOnly":            !writeOn && !dangerOn,
			"writeEnabled":        writeOn,
			"writeToggle":         envWrite + "=1",
			"dangerEnabled":       dangerOn,
			"dangerToggle":        envDanger + "=1",
			"disabledWriteTools":  disabled,
			"disabledDangerTools": disabledDanger,
			"disabledDomains":     s.DisabledDomains(),
			"domains":             s.domainStatuses(),
			"counts": map[string]any{
				"read":   readCount,
				"write":  writeCount,
				"danger": dangerCount,
				"total":  len(tools),
			},
			"addr":      s.addr,
			"mcpUrl":    "http://" + s.addr + "/mcp",
			"tokenFile": s.statePath,
			"auth":      "Authorization: Bearer <token> 或 X-API-Key: <token>",
			"tools":     list,
		},
	})
}

// countByTier 按分级统计工具数量（输入已按域与权限过滤）。
func countByTier(tools []*Tool) (read, write, danger int) {
	for _, t := range tools {
		switch tierOf(t) {
		case TierDanger:
			danger++
		case TierWrite:
			write++
		default:
			read++
		}
	}
	return read, write, danger
}

// domainStatuses 汇总每个业务域的工具数与订阅状态。
func (s *Server) domainStatuses() []DomainStatus {
	total := make(map[string]int, len(allDomains))
	enabled := make(map[string]int, len(allDomains))
	for _, reg := range []*Registry{s.registry, s.writeRegistry, s.dangerRegistry} {
		if reg == nil {
			continue
		}
		for _, t := range reg.List() {
			d := domainOfTool(t.Name, tierOf(t))
			total[d]++
			if s.domainAllowed(t) && toolTierAllowed(t, s.WriteEnabled(), s.DangerEnabled()) {
				enabled[d]++
			}
		}
	}
	out := make([]DomainStatus, 0, len(allDomains))
	for _, d := range allDomains {
		out = append(out, DomainStatus{
			Domain:           d,
			ToolCount:        total[d.Key],
			EnabledToolCount: enabled[d.Key],
			Enabled:          s.DomainEnabled(d.Key),
		})
	}
	return out
}

// toolTierAllowed 判断轻量开关层面工具是否放行（不看域）。
func toolTierAllowed(t *Tool, write, danger bool) bool {
	switch tierOf(t) {
	case TierDanger:
		return danger
	case TierWrite:
		return write
	default:
		return true
	}
}

func (s *Server) handleTools(w http.ResponseWriter, r *http.Request) {
	tools := s.enabledTools()
	list := make([]map[string]any, 0, len(tools))
	for _, t := range tools {
		list = append(list, map[string]any{
			"name":        t.Name,
			"title":       t.Title,
			"description": t.Description,
			"mutating":    t.Mutating,
			"tier":        tierOf(t),
			"domain":      domainOfTool(t.Name, tierOf(t)),
			"riskNote":    t.RiskNote,
			"timeoutMs":   timeoutOf(t).Milliseconds(),
			"inputSchema": t.Schema,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"count":           len(list),
		"writeEnabled":    s.WriteEnabled(),
		"dangerEnabled":   s.DangerEnabled(),
		"disabledDomains": s.DisabledDomains(),
		"domains":         s.domainStatuses(),
		"data":            list,
	})
}

// handleDomains 只读：返回业务域清单与每个域的启用状态、工具数。
//
// 刻意不提供写端点：域订阅直接影响"外部程序能看到哪些能力"，
// 只允许在桌面端设置页修改，避免任何持有 token 的程序自我扩权。
func (s *Server) handleDomains(w http.ResponseWriter, r *http.Request) {
	statuses := s.domainStatuses()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"count":           len(statuses),
		"disabledDomains": s.DisabledDomains(),
		"data":            statuses,
	})
}

func (s *Server) handleToolCall(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	defer body.Close()

	raw, err := io.ReadAll(body)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, "body_too_large", "请求体过大（上限 1MiB）")
		return
	}
	args := map[string]any{}
	if len(strings.TrimSpace(string(raw))) > 0 {
		var payload map[string]any
		if err := json.Unmarshal(raw, &payload); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_json", "请求体不是合法 JSON 对象")
			return
		}
		// 兼容 {"arguments": {...}} 包裹形式；没有包裹时整个对象就是参数。
		if inner, ok := payload["arguments"].(map[string]any); ok && len(payload) == 1 {
			args = inner
		} else {
			args = payload
		}
	}
	s.callTool(w, r, name, args)
}

func (s *Server) convenience(toolName string, build func(*http.Request) map[string]any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		args := build(r)
		cleaned := make(map[string]any, len(args))
		for k, v := range args {
			if sv, ok := v.(string); ok {
				sv = strings.TrimSpace(sv)
				if sv == "" {
					continue
				}
				cleaned[k] = sv
				continue
			}
			cleaned[k] = v
		}
		s.callTool(w, r, toolName, cleaned)
	}
}

func (s *Server) callTool(w http.ResponseWriter, r *http.Request, name string, args map[string]any) {
	reg, tool, ok := s.findTool(name)
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", fmt.Sprintf("未知工具 %q，可用工具见 GET /api/v1/tools", name))
		return
	}
	if code, msg, denied := s.denialReason(tool); denied {
		writeError(w, http.StatusForbidden, code, msg)
		return
	}
	if tool.Mutating {
		// 写操作留审计轨迹（正文类参数只记长度，避免把策略内容写进日志）。
		if raw, err := json.Marshal(auditArgs(args)); err == nil {
			logger.SugaredLogger.Infof("[audit] 本地管理调用 tool=%s tier=%s args=%s", name, tierOf(tool), string(raw))
		}
	}

	ctx, cancel := context.WithTimeout(r.Context(), timeoutOf(tool))
	defer cancel()

	data, err := reg.Call(ctx, name, args)
	if err != nil {
		writeToolError(w, name, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":   true,
		"tool": name,
		"data": data,
	})
}

// auditArgs 复制一份参数用于审计日志，正文类字段只保留长度。
func auditArgs(args map[string]any) map[string]any {
	out := make(map[string]any, len(args))
	for k, v := range args {
		switch k {
		case "content", "system_prompt", "examples":
			if sv, ok := v.(string); ok {
				out[k] = fmt.Sprintf("<%d chars>", len([]rune(sv)))
				continue
			}
		}
		out[k] = v
	}
	return out
}

func writeToolError(w http.ResponseWriter, tool string, err error) {
	status := http.StatusBadGateway
	code := "upstream_error"
	switch {
	case errors.Is(err, ErrBadRequest):
		status, code = http.StatusBadRequest, "bad_request"
	case errors.Is(err, ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, context.DeadlineExceeded):
		status, code = http.StatusGatewayTimeout, "timeout"
	case errors.Is(err, context.Canceled):
		status, code = 499, "canceled"
	}
	logger.SugaredLogger.Debugf("本地工具调用失败 tool=%s code=%s err=%v", tool, code, err)
	writeError(w, status, code, err.Error())
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"ok": false,
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func resolveListenAddr() string {
	raw := strings.TrimSpace(os.Getenv(envAddr))
	if raw == "" {
		return DefaultAddr
	}
	host, port, err := net.SplitHostPort(raw)
	if err != nil || port == "" {
		logger.SugaredLogger.Warnf("%s=%q 不是合法的 host:port，回退到 %s", envAddr, raw, DefaultAddr)
		return DefaultAddr
	}
	if !isLoopbackHost(host) {
		logger.SugaredLogger.Warnf("%s=%q 不是回环地址，出于安全考虑强制绑定 127.0.0.1", envAddr, raw)
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

func listenWithFallback(addr string, attempts int) (net.Listener, string, error) {
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, "", err
	}
	port, err := strconv.Atoi(portStr)
	if err != nil {
		return nil, "", fmt.Errorf("端口 %q 不是数字: %w", portStr, err)
	}
	// 端口 0 交给系统分配，不做顺延。
	if port == 0 {
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			return nil, "", err
		}
		return ln, ln.Addr().String(), nil
	}
	var lastErr error
	for i := 0; i < attempts; i++ {
		candidate := net.JoinHostPort(host, strconv.Itoa(port+i))
		ln, err := net.Listen("tcp", candidate)
		if err == nil {
			if i > 0 {
				logger.SugaredLogger.Warnf("端口 %d 被占用，本地接口改用 %d", port, port+i)
			}
			return ln, ln.Addr().String(), nil
		}
		lastErr = err
	}
	return nil, "", fmt.Errorf("连续 %d 个端口均不可用: %w", attempts, lastErr)
}
