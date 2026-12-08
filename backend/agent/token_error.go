package agent

import (
	"strings"
)

// isTokenLimitError 判断错误是否为「上下文长度超限」类错误，用于触发裁剪历史重试。
//
// 必须精确匹配上下文超限特征，避免把以下错误误判为上下文超限（否则会触发无意义的
// 裁剪历史重试，并用误导性文案掩盖真实原因）：
//   - max_tokens 参数值过大（400 InvalidParameter，含 "max_tokens"/"token"/"400"，
//     如智谱 GLM: "expected a value <= 128000, but got 131072"）
//   - 限流 / 配额超限（rate limit exceeded / quota exceeded）
//   - 超时（deadline exceeded）
func isTokenLimitError(err error) bool {
	if err == nil {
		return false
	}
	lower := strings.ToLower(err.Error())
	// 1. 明确的上下文长度超限特征
	if strings.Contains(lower, "context_length_exceeded") ||
		strings.Contains(lower, "context length") ||
		strings.Contains(lower, "maximum context") ||
		strings.Contains(lower, "max_prompt_tokens") ||
		strings.Contains(lower, "too many tokens") ||
		strings.Contains(lower, "context window") ||
		strings.Contains(lower, "token limit") ||
		strings.Contains(lower, "reduce the length of the messages") ||
		strings.Contains(lower, "maximum number of tokens") {
		return true
	}
	// 2. "exceeded" 必须同时伴随 context/length/token 语义，
	//    排除 rate limit / quota / deadline exceeded 等非上下文超限错误。
	if strings.Contains(lower, "exceeded") &&
		(strings.Contains(lower, "context") || strings.Contains(lower, "length") || strings.Contains(lower, "token")) {
		// 但排除 max_tokens 参数值过大错误（如 "max_tokens ... above maximum value"），
		// 这类错误虽然含 token/exceeded 语义，但根因是参数值超出 API 限制而非对话过长。
		if strings.Contains(lower, "max_tokens") &&
			(strings.Contains(lower, "maximum value") || strings.Contains(lower, "above maximum")) {
			return false
		}
		return true
	}
	return false
}
