package localapi

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// stateFile 是落在数据目录里的连接信息，供用户和 MCP 客户端读取 token 与端口。
// 权限 0600：同一台机器上的其他用户不应该拿到它。
type stateFile struct {
	App       string    `json:"app"`
	Addr      string    `json:"addr"`
	BaseURL   string    `json:"baseUrl"`
	MCPURL    string    `json:"mcpUrl"`
	Token     string    `json:"token"`
	Version   string    `json:"version"`
	PID       int       `json:"pid"`
	StartedAt time.Time `json:"startedAt"`
	// ReadOnly 为 true 表示只有查询能力；WriteEnabled 为 true 表示管理类写工具已开启。
	ReadOnly     bool `json:"readOnly"`
	WriteEnabled bool `json:"writeEnabled"`
}

func loadOrCreateToken(path string) (string, string, error) {
	// 返回 token 与已有 addr（用于端口复用提示）。
	raw, err := os.ReadFile(path)
	if err == nil {
		var st stateFile
		if json.Unmarshal(raw, &st) == nil && strings.TrimSpace(st.Token) != "" {
			return st.Token, st.Addr, nil
		}
	}
	token, err := generateToken()
	if err != nil {
		return "", "", err
	}
	return token, "", nil
}

func generateToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(buf), nil
}

func writeStateFile(path string, st stateFile) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	// Windows 上 os.Rename 覆盖已存在文件是允许的；失败则退化为直接写。
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return os.WriteFile(path, raw, 0o600)
	}
	return nil
}

// requireAuth 是只读接口的统一入口校验：
//  1. 只接受回环来源（即使误配了 0.0.0.0 也不会把数据暴露到局域网）；
//  2. 只接受回环 Host（防 DNS rebinding）；
//  3. 校验 Bearer token 或 X-API-Key，常量时间比较。
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLoopbackAddr(r.RemoteAddr) {
			writeError(w, http.StatusForbidden, "forbidden", "只允许本机回环地址访问")
			return
		}
		if !isLoopbackHost(r.Host) {
			writeError(w, http.StatusForbidden, "forbidden", "Host 不是回环地址，已拒绝（防 DNS rebinding）")
			return
		}
		if !s.tokenMatches(requestToken(r)) {
			w.Header().Set("WWW-Authenticate", `Bearer realm="go-stock-local-api"`)
			writeError(w, http.StatusUnauthorized, "unauthorized", "缺少或错误的 token，请读取 data/local-api.json 中的 token")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) tokenMatches(got string) bool {
	if got == "" {
		return false
	}
	s.tokenMu.RLock()
	want := s.token
	s.tokenMu.RUnlock()
	if want == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(want)) == 1
}

func requestToken(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("Authorization")); h != "" {
		if len(h) > 7 && strings.EqualFold(h[:7], "bearer ") {
			return strings.TrimSpace(h[7:])
		}
	}
	if v := strings.TrimSpace(r.Header.Get("X-API-Key")); v != "" {
		return v
	}
	// 不支持 ?token=：query 容易进入访问日志与浏览器历史，只接受请求头。
	return ""
}

func isLoopbackAddr(remoteAddr string) bool {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHost(hostport string) bool {
	if hostport == "" {
		return false
	}
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.Trim(strings.ToLower(host), "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
