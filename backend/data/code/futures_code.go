package code

import "strings"

// 加密合约合成代码（ok:/bn:/bt: 前缀体系）的公共解析。
// OKX/币安/Bitget 三个合约域共用同一代码前缀语义：信号统计（signal_record_api.go）
// 与 futures 包的自动交易分派都以此判定「加密标的」。

// ParseFuturesCodeInput 判断代码是否为加密合约合成代码，并剥出合约输入部分。
// 如 "ok:btc-usdt-swap" → ("btc-usdt-swap", true)；非合约代码返回 ("", false)。
func ParseFuturesCodeInput(code string) (string, bool) {
	c := strings.TrimSpace(code)
	lower := strings.ToLower(c)
	for _, p := range []string{"ok:", "bn:", "bt:"} {
		if strings.HasPrefix(lower, p) {
			return strings.TrimSpace(c[len(p):]), true
		}
	}
	return "", false
}
