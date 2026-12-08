package localapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// 管理器是包级单例，测试之间必须复位，否则会带着上个用例的服务与配置。
func useTempPaths(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	oldState, oldConfig := statePathFn, configPathFn
	statePathFn = func() string { return filepath.Join(dir, "local-api.json") }
	configPathFn = func() string { return filepath.Join(dir, "local-api-config.json") }
	t.Cleanup(func() {
		shutdownForTest()
		statePathFn = oldState
		configPathFn = oldConfig
	})
	resetManager(t)
	// 避免开发机上的环境变量影响断言；需要测环境变量的用例自己再 Setenv。
	t.Setenv(envEnabled, "")
	t.Setenv(envWrite, "")
	t.Setenv(envAddr, "127.0.0.1:0")
}

func resetManager(t *testing.T) {
	t.Helper()
	shutdownForTest()
	mgrMu.Lock()
	mgrServer = nil
	mgrVersion = ""
	mgrLastErr = ""
	mgrMu.Unlock()
}

func shutdownForTest() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_ = Shutdown(ctx)
}

func readConfigFile(t *testing.T) Config {
	t.Helper()
	raw, err := os.ReadFile(configPath())
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse config: %v", err)
	}
	return cfg
}

func authedGet(t *testing.T, url, token string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}
	defer resp.Body.Close()
	return resp.StatusCode
}

func TestManagerEnableDisablePersists(t *testing.T) {
	useTempPaths(t)

	if err := SetEnabled(false); err != nil {
		t.Fatalf("disable: %v", err)
	}
	if cfg := readConfigFile(t); cfg.Enabled {
		t.Fatalf("config should persist enabled=false: %#v", cfg)
	}
	st := CurrentStatus()
	if st.Running || st.Enabled {
		t.Fatalf("status after disable: %#v", st)
	}
	// 关闭状态下也要能列出能力清单，方便用户先看再决定。
	if len(st.Tools) == 0 {
		t.Fatal("tools should still be listed when stopped")
	}

	if err := SetEnabled(true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	st = CurrentStatus()
	if !st.Running || !st.Enabled {
		t.Fatalf("status after enable: %#v", st)
	}
	if st.Addr == "" || st.Token == "" || st.MCPURL == "" {
		t.Fatalf("status missing connection info: %#v", st)
	}
	if cfg := readConfigFile(t); !cfg.Enabled {
		t.Fatalf("config should persist enabled=true: %#v", cfg)
	}

	// token 与历史状态文件一致：重启不等于换 token。
	if got := authedGet(t, st.BaseURL+"/api/v1/tools", st.Token); got != http.StatusOK {
		t.Fatalf("tools status = %d", got)
	}
}

func TestManagerWriteSwitchAppliesImmediately(t *testing.T) {
	useTempPaths(t)
	if err := SetEnabled(true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	st := CurrentStatus()

	off := authedGet(t, st.BaseURL+"/api/v1/tools", st.Token)
	if off != http.StatusOK {
		t.Fatalf("tools status = %d", off)
	}
	if st.WriteEnabled {
		t.Fatalf("write should be off by default: %#v", st)
	}

	if err := SetWriteEnabled(true); err != nil {
		t.Fatalf("enable write: %v", err)
	}
	st = CurrentStatus()
	if !st.WriteEnabled {
		t.Fatalf("status write = false after enable")
	}
	if cfg := readConfigFile(t); !cfg.WriteEnabled {
		t.Fatalf("config should persist writeEnabled=true: %#v", cfg)
	}
	// 端口不变，但写工具应立即可调用（不需要重启应用）。
	st2 := CurrentStatus()
	if st2.Addr != st.Addr {
		t.Fatalf("address changed unexpectedly: %s -> %s", st.Addr, st2.Addr)
	}

	// 写工具出现后，状态文件的 readOnly 也应同步更新
	raw, err := os.ReadFile(statePath())
	if err != nil {
		t.Fatalf("read state: %v", err)
	}
	var sf stateFile
	if err := json.Unmarshal(raw, &sf); err != nil {
		t.Fatalf("parse state: %v", err)
	}
	if sf.ReadOnly || !sf.WriteEnabled {
		t.Fatalf("state file not updated after write switch: %#v", sf)
	}

	if err := SetWriteEnabled(false); err != nil {
		t.Fatalf("disable write: %v", err)
	}
	if CurrentStatus().WriteEnabled {
		t.Fatal("write should be off after disable")
	}
}

func TestManagerRegenerateTokenInvalidatesOld(t *testing.T) {
	useTempPaths(t)
	if err := SetEnabled(true); err != nil {
		t.Fatalf("enable: %v", err)
	}
	st := CurrentStatus()
	oldToken := st.Token

	newToken, err := RegenerateToken()
	if err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	if newToken == "" || newToken == oldToken {
		t.Fatalf("token not changed: old=%q new=%q", oldToken, newToken)
	}
	if got := authedGet(t, st.BaseURL+"/api/v1/tools", oldToken); got != http.StatusUnauthorized {
		t.Fatalf("old token status = %d, want 401", got)
	}
	if got := authedGet(t, st.BaseURL+"/api/v1/tools", newToken); got != http.StatusOK {
		t.Fatalf("new token status = %d, want 200", got)
	}

	// 状态文件里的 token 必须同步，否则重启后连接器会拿到过期 token。
	raw, _ := os.ReadFile(statePath())
	var sf stateFile
	if err := json.Unmarshal(raw, &sf); err != nil {
		t.Fatalf("parse state: %v", err)
	}
	if sf.Token != newToken {
		t.Fatalf("state token = %q, want %q", sf.Token, newToken)
	}
}

func TestManagerEnvOverrideBlocksUIActions(t *testing.T) {
	useTempPaths(t)
	t.Setenv(envEnabled, "off")

	if err := SetEnabled(true); err == nil {
		t.Fatal("expected error when env forces disable")
	}
	st := CurrentStatus()
	if st.Enabled || !st.EnvLocked || st.EnvLockedReason == "" {
		t.Fatalf("status should report env lock: %#v", st)
	}
}

func TestSetWriteEnabledRejectedWhenEnvForcesOn(t *testing.T) {
	useTempPaths(t)
	t.Setenv(envWrite, "1")

	if err := SetWriteEnabled(false); err == nil {
		t.Fatal("expected error when env forces write on")
	}
	st := CurrentStatus()
	if !st.WriteEnabled || !st.EnvLocked {
		t.Fatalf("status should report forced write: %#v", st)
	}
}
