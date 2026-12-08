package localapi

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Config 是本地接口的用户配置，落在数据目录的 local-api-config.json。
//
// 与 local-api.json（运行时状态：端口、pid、token）分开：状态文件每次启动重写，
// 配置文件只在设置页操作时更新，避免互相覆盖。
//
// 优先级：环境变量 > 配置文件 > 默认值。
// 环境变量作为运维手段保留最高优先级（例如用 GO_STOCK_LOCAL_API=off 强制关闭），
// 被环境变量接管时设置页的开关会被禁用并说明原因，避免“改了没生效”的困惑。
type Config struct {
	Enabled      bool `json:"enabled"`
	WriteEnabled bool `json:"writeEnabled"`
	// DisabledDomains 记录被关闭的业务域（opt-out）。
	// 空表示全部启用；用"记录关闭项"而不是"记录开启项"，是为了让新增域/新增工具
	// 对既有用户默认可见，不会被一份旧配置悄悄挡掉。
	DisabledDomains []string `json:"disabledDomains,omitempty"`
}

// DefaultConfig 与既有行为保持一致：服务默认开启、写权限默认关闭、所有业务域全开。
func DefaultConfig() Config {
	return Config{Enabled: true, WriteEnabled: false}
}

func loadConfig(path string) Config {
	cfg := DefaultConfig()
	raw, err := os.ReadFile(path)
	if err != nil {
		return cfg
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		// 文件损坏时退回默认值，不让配置问题阻断启动。
		return DefaultConfig()
	}
	return cfg
}

func saveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(path, raw, 0o600)
	}
	return nil
}
