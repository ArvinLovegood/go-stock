package localapi

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"go-stock/backend/apppath"
	"go-stock/backend/logger"
)

// 本文件是设置页的后端：把「本地接口」当作一个可运行期管理的服务，
// 而不是启动时一次性决定、之后只能重启应用的东西。
//
// 职责划分：
//   - 配置文件 local-api-config.json 存用户选择（总开关、写权限）；
//   - 环境变量优先级最高，作为运维手段（强制关闭 / 强制开启）；
//   - 端口与 token 仍由状态文件 local-api.json 承载，token 可在运行期重置。

var (
	mgrMu      sync.Mutex
	mgrServer  *Server
	mgrVersion string
	mgrLastErr string
)

// 路径通过变量注入，测试可指向临时目录，避免碰用户真实数据目录。
var (
	statePathFn  = func() string { return apppath.File("local-api.json") }
	configPathFn = func() string { return apppath.File("local-api-config.json") }
)

func statePath() string  { return statePathFn() }
func configPath() string { return configPathFn() }

// envEnabledOverride 判断环境变量是否显式关闭了本地接口。
// 只有“关闭”才算接管；设成 on 等同于没设，避免与配置文件冲突时产生歧义。
func envEnabledOverride() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envEnabled))) {
	case "0", "off", "false", "disabled", "no":
		return true
	default:
		return false
	}
}

// envWriteOverride 判断环境变量是否显式开启了写能力。
func envWriteOverride() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envWrite))) {
	case "1", "on", "true", "yes", "enabled":
		return true
	default:
		return false
	}
}

// envDangerEnabled 判断高危工具是否被显式开启。
// 与写能力不同，它没有设置页开关：这类授权只接受进程级配置（环境变量），
// 避免在 UI 上一次误点就把下单/命令执行能力开放出去。
func envDangerEnabled() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(envDanger))) {
	case "1", "on", "true", "yes", "enabled":
		return true
	default:
		return false
	}
}

// resolvedSwitches 把配置与环境变量合成最终生效值。
func resolvedSwitches(cfg Config) (enabled, write bool) {
	enabled = cfg.Enabled
	if envEnabledOverride() {
		enabled = false
	}
	write = cfg.WriteEnabled
	if envWriteOverride() {
		write = true
	}
	return enabled, write
}

func managerStart(version string) (*Server, error) {
	mgrMu.Lock()
	defer mgrMu.Unlock()
	mgrVersion = version
	return managerStartLocked(version)
}

func managerStartLocked(version string) (*Server, error) {
	if mgrServer != nil {
		return mgrServer, nil
	}
	s, err := startWithConfig(version, statePath(), configPath())
	if err != nil {
		mgrLastErr = err.Error()
		return nil, err
	}
	mgrLastErr = ""
	mgrServer = s
	return s, nil
}

// Shutdown 关闭本地接口，应用退出时调用。
func Shutdown(ctx context.Context) error {
	mgrMu.Lock()
	defer mgrMu.Unlock()
	return shutdownLocked(ctx)
}

func shutdownLocked(ctx context.Context) error {
	if mgrServer == nil {
		return nil
	}
	err := mgrServer.Stop(ctx)
	mgrServer = nil
	return err
}

// SetEnabled 打开或关闭本地接口，并持久化到配置文件。
func SetEnabled(enable bool) error {
	if envEnabledOverride() && enable {
		return fmt.Errorf("本地接口当前由环境变量 %s 关闭，设置页无法开启；请移除该环境变量后重启应用", envEnabled)
	}

	mgrMu.Lock()
	defer mgrMu.Unlock()

	cfg := loadConfig(configPath())
	cfg.Enabled = enable
	if err := saveConfig(configPath(), cfg); err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}
	if !enable {
		return shutdownLocked(context.Background())
	}
	version := mgrVersion
	if version == "" {
		version = "unknown"
	}
	_, err := managerStartLocked(version)
	return err
}

// SetWriteEnabled 切换写能力，并持久化到配置文件。
// 服务运行中时立即生效，MCP 的 tools/list 与 REST 的工具列表随之变化。
func SetWriteEnabled(enable bool) error {
	if envWriteOverride() && !enable {
		return fmt.Errorf("写能力当前由环境变量 %s=1 强制开启，设置页无法关闭；请移除该环境变量后重启应用", envWrite)
	}

	mgrMu.Lock()
	defer mgrMu.Unlock()

	cfg := loadConfig(configPath())
	cfg.WriteEnabled = enable
	if err := saveConfig(configPath(), cfg); err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}
	if mgrServer != nil {
		mgrServer.SetWriteEnabled(enable)
		if err := mgrServer.persistState(); err != nil {
			logger.SugaredLogger.Warnf("更新连接信息失败: %v", err)
		}
		logger.SugaredLogger.Infof("本地接口写能力已%s（运行期生效）", onOff(enable))
	}
	return nil
}

// SetDisabledDomains 切换业务域订阅，并持久化到配置文件。
// 服务运行中时立即生效：REST 与 MCP 的工具表都会随之收缩或恢复。
func SetDisabledDomains(keys []string) error {
	mgrMu.Lock()
	defer mgrMu.Unlock()

	clean := normalizeDomains(keys)
	cfg := loadConfig(configPath())
	cfg.DisabledDomains = clean
	if err := saveConfig(configPath(), cfg); err != nil {
		return fmt.Errorf("保存配置失败: %w", err)
	}
	if mgrServer != nil {
		mgrServer.SetDisabledDomains(clean)
		if err := mgrServer.persistState(); err != nil {
			logger.SugaredLogger.Warnf("更新连接信息失败: %v", err)
		}
		logger.SugaredLogger.Infof("本地接口业务域已更新（关闭 %d 个：%s），运行期生效",
			len(clean), strings.Join(clean, ","))
	}
	return nil
}

// RegenerateToken 生成新 token 并写回状态文件。旧 token 立即失效。
func RegenerateToken() (string, error) {
	mgrMu.Lock()
	defer mgrMu.Unlock()

	if mgrServer == nil {
		return "", errors.New("本地接口未运行，请先开启服务")
	}
	token, err := generateToken()
	if err != nil {
		return "", err
	}
	mgrServer.tokenMu.Lock()
	mgrServer.token = token
	mgrServer.tokenMu.Unlock()

	if err := mgrServer.persistState(); err != nil {
		return token, fmt.Errorf("token 已更换但写入状态文件失败: %w", err)
	}
	logger.SugaredLogger.Warnf("本地接口 token 已重置，旧 token 立即失效")
	return token, nil
}

// ---------------------------------------------------------------------------
// 状态
// ---------------------------------------------------------------------------

// ToolInfo 是设置页展示的单个工具信息。
type ToolInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Mutating    bool   `json:"mutating"`
	// Tier 是权限分级：read / write / danger。
	Tier string `json:"tier"`
	// Domain 是所属业务域 key，前端按域分组展示。
	Domain string `json:"domain"`
	// RiskNote 说明高危工具的后果。
	RiskNote string `json:"riskNote,omitempty"`
	// Enabled 表示当前是否可调用：需同时满足业务域已订阅与分级放行。
	Enabled bool `json:"enabled"`
}

// Status 是「本地接口」设置区的完整状态。
type Status struct {
	Running bool `json:"running"`
	// Enabled/WriteEnabled 是最终生效值；ConfigEnabled/ConfigWriteEnabled 是配置文件里的值。
	// 两者不同说明被环境变量接管，前端应禁用对应开关并说明原因。
	Enabled            bool   `json:"enabled"`
	WriteEnabled       bool   `json:"writeEnabled"`
	ConfigEnabled      bool   `json:"configEnabled"`
	ConfigWriteEnabled bool   `json:"configWriteEnabled"`
	EnvLocked          bool   `json:"envLocked"`
	EnvLockedReason    string `json:"envLockedReason"`
	// DangerEnabled 由环境变量 GO_STOCK_LOCAL_API_DANGEROUS=1 决定，设置页只读展示。
	DangerEnabled bool   `json:"dangerEnabled"`
	DangerToggle  string `json:"dangerToggle"`

	Addr       string    `json:"addr"`
	BaseURL    string    `json:"baseUrl"`
	MCPURL     string    `json:"mcpUrl"`
	Token      string    `json:"token"`
	StatePath  string    `json:"statePath"`
	ConfigPath string    `json:"configPath"`
	Version    string    `json:"version"`
	StartedAt  time.Time `json:"startedAt"`
	Uptime     string    `json:"uptime"`

	ToolCount       int        `json:"toolCount"`
	WriteToolCount  int        `json:"writeToolCount"`
	DangerToolCount int        `json:"dangerToolCount"`
	Tools           []ToolInfo `json:"tools"`
	// Domains 是业务域订阅状态，DisabledDomains 是其中被关闭的 key。
	Domains         []DomainStatus `json:"domains"`
	DisabledDomains []string       `json:"disabledDomains"`
	LastError       string         `json:"lastError"`
}

// CurrentStatus 返回设置页需要的聚合状态。
func CurrentStatus() Status {
	mgrMu.Lock()
	defer mgrMu.Unlock()

	cfg := loadConfig(configPath())
	enabled, write := resolvedSwitches(cfg)

	st := Status{
		Enabled:            enabled,
		WriteEnabled:       write,
		ConfigEnabled:      cfg.Enabled,
		ConfigWriteEnabled: cfg.WriteEnabled,
		StatePath:          statePath(),
		ConfigPath:         configPath(),
		LastError:          mgrLastErr,
		DangerEnabled:      envDangerEnabled(),
		DangerToggle:       envDanger + "=1",
	}
	switch {
	case envEnabledOverride() && envWriteOverride():
		st.EnvLocked = true
		st.EnvLockedReason = envEnabled + " 已强制关闭服务，" + envWrite + "=1 已强制开启写能力"
	case envEnabledOverride():
		st.EnvLocked = true
		st.EnvLockedReason = envEnabled + " 已强制关闭服务"
	case envWriteOverride():
		st.EnvLocked = true
		st.EnvLockedReason = envWrite + "=1 已强制开启写能力"
	}

	if s := mgrServer; s != nil {
		st.Running = true
		st.Addr = s.addr
		st.BaseURL = "http://" + s.addr
		st.MCPURL = st.BaseURL + "/mcp"
		st.Token = s.Token()
		st.Version = s.version
		st.StartedAt = s.startedAt
		st.Uptime = time.Since(s.startedAt).Round(time.Second).String()
		st.WriteEnabled = s.WriteEnabled()

		for _, t := range s.allTools() {
			st.Tools = append(st.Tools, s.toolInfo(t))
		}
		st.Domains = s.domainStatuses()
		st.DisabledDomains = s.DisabledDomains()
	} else {
		// 未运行时也给出完整清单，方便先看能力再决定是否开启；
		// 域订阅按配置文件里的值推算，与实际启动后的结果一致。
		off := make(map[string]bool, len(cfg.DisabledDomains))
		for _, k := range normalizeDomains(cfg.DisabledDomains) {
			off[k] = true
		}
		for _, t := range staticTools() {
			enabled := toolEnabledStatically(t, write, st.DangerEnabled) &&
				!off[domainOfTool(t.Name, tierOf(t))]
			st.Tools = append(st.Tools, toToolInfo(t, enabled))
		}
		st.Domains = staticDomainStatuses(cfg.DisabledDomains, write, st.DangerEnabled)
		st.DisabledDomains = normalizeDomains(cfg.DisabledDomains)
	}

	for _, t := range st.Tools {
		if !t.Enabled {
			continue
		}
		switch t.Tier {
		case TierDanger:
			st.DangerToolCount++
		case TierWrite:
			st.WriteToolCount++
		default:
			st.ToolCount++
		}
	}
	return st
}

// toolEnabledStatically 在服务未运行时推断工具可用性（没有实例可查开关）。
func toolEnabledStatically(t *Tool, write, danger bool) bool {
	return toolTierAllowed(t, write, danger)
}

// allTools 返回三张注册表里的全部工具（读取用，去重）。
func (s *Server) allTools() []*Tool {
	if s == nil {
		return nil
	}
	seen := make(map[string]struct{})
	out := make([]*Tool, 0, s.registry.Len())
	for _, reg := range []*Registry{s.registry, s.writeRegistry, s.dangerRegistry} {
		if reg == nil {
			continue
		}
		for _, t := range reg.List() {
			if _, dup := seen[t.Name]; dup {
				continue
			}
			seen[t.Name] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

// toolInfo 汇总单个工具的展示信息；enabled 同时要求域已订阅与分级放行。
func (s *Server) toolInfo(t *Tool) ToolInfo {
	enabled := s.domainAllowed(t) && toolTierAllowed(t, s.WriteEnabled(), s.DangerEnabled())
	return toToolInfo(t, enabled)
}

// staticDomainStatuses 在服务未运行时按配置推算每个域的工具数与可用数。
func staticDomainStatuses(disabled []string, write, danger bool) []DomainStatus {
	off := make(map[string]bool, len(disabled))
	for _, k := range normalizeDomains(disabled) {
		off[k] = true
	}
	total := make(map[string]int, len(allDomains))
	enabled := make(map[string]int, len(allDomains))
	for _, t := range staticTools() {
		d := domainOfTool(t.Name, tierOf(t))
		total[d]++
		if !off[d] && toolTierAllowed(t, write, danger) {
			enabled[d]++
		}
	}
	out := make([]DomainStatus, 0, len(allDomains))
	for _, d := range allDomains {
		out = append(out, DomainStatus{
			Domain:           d,
			ToolCount:        total[d.Key],
			EnabledToolCount: enabled[d.Key],
			Enabled:          !off[d.Key],
		})
	}
	return out
}

// staticTools 构建一份不依赖运行实例的工具清单。
func staticTools() []*Tool {
	out := NewDefaultRegistry().List()
	read, write, danger := bridgeTools()
	out = append(out, read...)
	out = append(out, managementReadTools()...)
	out = append(out, reportReadTools()...)
	out = append(out, recommendationReadTools()...)
	out = append(out, write...)
	out = append(out, managementWriteTools()...)
	out = append(out, danger...)
	return out
}

func toToolInfo(t *Tool, enabled bool) ToolInfo {
	return ToolInfo{
		Name:        t.Name,
		Title:       t.Title,
		Description: t.Description,
		Mutating:    t.Mutating,
		Tier:        tierOf(t),
		Domain:      domainOfTool(t.Name, tierOf(t)),
		RiskNote:    t.RiskNote,
		Enabled:     enabled,
	}
}

func onOff(v bool) string {
	if v {
		return "开启"
	}
	return "关闭"
}
