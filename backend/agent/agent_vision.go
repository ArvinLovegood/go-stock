package agent

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"
	"go-stock/backend/logger"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
)

// parseImagesJSON 解析前端传入的图片列表 JSON（元素为 http(s) 外链或 base64 data URL），
// 解析失败或无有效项时返回 nil。
func parseImagesJSON(imagesJSON string) []string {
	imagesJSON = strings.TrimSpace(imagesJSON)
	if imagesJSON == "" {
		return nil
	}
	var images []string
	if err := json.Unmarshal([]byte(imagesJSON), &images); err != nil {
		logger.SugaredLogger.Warnf("parseImagesJSON failed: %v", err)
		return nil
	}
	valid := make([]string, 0, len(images))
	for _, img := range images {
		if img = strings.TrimSpace(img); img != "" {
			valid = append(valid, img)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	return valid
}

// maxVisionImageDownloadSize 后端代下图片（Gemini/Ollama 不支持 http URL）的单图上限 10MB。
const maxVisionImageDownloadSize = 10 * 1024 * 1024

// buildVisionImageParts 按模型提供商把图片列表（http(s) 外链或 base64 data URL）转换为
// eino 多模态内容块，抹平各组件对 image_url 的差异：
//   - OpenAI 系（默认兼容/DeepSeek/Qwen/Ark/OpenRouter）：URL 字段直传（http 外链与 data URL 均原生支持）；
//   - Claude：http URL 走 URL 字段；data URL 拆解为 raw base64 + MIMEType 走 Base64Data
//     （Anthropic 组件禁止 Base64Data 带 data: 前缀，URL 字段也不接受 data URL）；
//   - Gemini / Ollama：不支持 http URL（Gemini 将 URL 视作 File URI、Ollama 直接报错），
//     http 外链由后端下载转 raw base64，data URL 拆解，统一走 Base64Data 字段。
func buildVisionImageParts(images []string, aiConfig *data.AIConfig) ([]schema.MessageInputPart, error) {
	if aiConfig == nil {
		aiConfig = &data.AIConfig{}
	}
	provider := detectChatModelProvider(
		strings.ToLower(normalizeChatModelBaseURL(aiConfig.BaseUrl)), aiConfig.ModelName)

	parts := make([]schema.MessageInputPart, 0, len(images))
	for _, img := range images {
		img = strings.TrimSpace(img)
		if img == "" {
			continue
		}
		isDataURL := strings.HasPrefix(img, "data:")
		switch provider {
		case providerAnthropic:
			if isDataURL {
				mimeType, raw, err := splitDataURL(img)
				if err != nil {
					return nil, fmt.Errorf("解析 base64 图片失败: %w", err)
				}
				p := raw
				parts = append(parts, schema.MessageInputPart{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageInputImage{
						MessagePartCommon: schema.MessagePartCommon{
							Base64Data: &p,
							MIMEType:   mimeType,
						},
					},
				})
			} else {
				u := img
				parts = append(parts, schema.MessageInputPart{
					Type: schema.ChatMessagePartTypeImageURL,
					Image: &schema.MessageInputImage{
						MessagePartCommon: schema.MessagePartCommon{URL: &u},
					},
				})
			}
		case providerGemini, providerOllama:
			// Gemini genai.NewPartFromBytes 与 Ollama 组件均要求 MIMEType
			mimeType, raw, err := imageDataToBase64(img, true)
			if err != nil {
				return nil, err
			}
			p := raw
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{
						Base64Data: &p,
						MIMEType:   mimeType,
					},
				},
			})
		default:
			// OpenAI 兼容系：URL 字段直传（http 外链 / data URL 均可）
			u := img
			parts = append(parts, schema.MessageInputPart{
				Type: schema.ChatMessagePartTypeImageURL,
				Image: &schema.MessageInputImage{
					MessagePartCommon: schema.MessagePartCommon{URL: &u},
				},
			})
		}
	}
	return parts, nil
}

// splitDataURL 拆解 data URL（data:image/png;base64,xxxx）为 MIMEType 与 raw base64。
func splitDataURL(dataURL string) (mimeType, raw string, err error) {
	// data:<mime>[;base64],<data>
	if !strings.HasPrefix(dataURL, "data:") {
		return "", "", fmt.Errorf("不是有效的 data URL")
	}
	rest := dataURL[len("data:"):]
	commaIdx := strings.Index(rest, ",")
	if commaIdx < 0 {
		return "", "", fmt.Errorf("data URL 缺少数据段")
	}
	header := rest[:commaIdx]
	mimeType = strings.TrimSuffix(header, ";base64")
	if mimeType == "" || !strings.Contains(mimeType, "/") {
		return "", "", fmt.Errorf("data URL 缺少 MIME 类型")
	}
	return mimeType, rest[commaIdx+1:], nil
}

// imageDataToBase64 把 data URL 拆解或 http 外链下载为 raw base64 + MIMEType，
// 供 Gemini / Ollama（仅接受 Base64Data）使用。ollama 需要 MIMEType，gemini 的
// decodeBase64Data 对 MIMEType 容错（空值时按 data URL 前缀解析）。
func imageDataToBase64(img string, needMime bool) (mimeType, raw string, err error) {
	if strings.HasPrefix(img, "data:") {
		return splitDataURL(img)
	}
	if !strings.HasPrefix(img, "http://") && !strings.HasPrefix(img, "https://") {
		return "", "", fmt.Errorf("不支持的图片格式（仅 http(s) 外链或 data URL）")
	}
	// 下载外链图片转 base64（属抓取网页数据，走全局爬虫代理；国内图床直连避免被代理断连）
	resp, err := httpclient.CreateProxiedHTTPClient(60*time.Second, data.ResolveProxyURLForEndpoint(img)).R().Get(img)
	if err != nil {
		return "", "", fmt.Errorf("下载图片失败: %w", err)
	}
	if resp.IsError() {
		return "", "", fmt.Errorf("下载图片失败: HTTP %d", resp.StatusCode())
	}
	body := resp.Body()
	if len(body) == 0 {
		return "", "", fmt.Errorf("下载图片为空")
	}
	if len(body) > maxVisionImageDownloadSize {
		return "", "", fmt.Errorf("图片超过 10MB 限制")
	}
	m := resp.Header().Get("Content-Type")
	if needMime {
		if idx := strings.Index(m, ";"); idx > 0 {
			m = m[:idx]
		}
		if !strings.Contains(m, "/") {
			// 常见兜底：图床外链 Content-Type 缺失时按扩展名推断
			m = mimeTypeFromImageURL(img)
		}
		if m == "" {
			return "", "", fmt.Errorf("无法识别图片 MIME 类型")
		}
	} else {
		m = ""
	}
	return m, base64.StdEncoding.EncodeToString(body), nil
}

// mimeTypeFromImageURL 按图片 URL 扩展名推断 MIME 类型。
func mimeTypeFromImageURL(u string) string {
	lower := strings.ToLower(u)
	switch {
	case strings.Contains(lower, ".png"):
		return "image/png"
	case strings.Contains(lower, ".gif"):
		return "image/gif"
	case strings.Contains(lower, ".webp"):
		return "image/webp"
	case strings.Contains(lower, ".bmp"):
		return "image/bmp"
	case strings.Contains(lower, ".avif"):
		return "image/avif"
	default:
		return "image/jpeg"
	}
}

// validateAndFixMessages 验证并修复消息序列，确保兼容各类模型API的消息格式要求。
// 处理：1)移除空消息 2)去除连续重复User消息 3)修复孤立的Tool消息 4)确保消息序列合法
func validateAndFixMessages(messages []*schema.Message) []*schema.Message {
	if len(messages) <= 1 {
		return messages
	}

	// 1. 移除空消息（含 UserInputMultiContent 的多模态消息不算空）
	var cleaned []*schema.Message
	for _, msg := range messages {
		if msg == nil {
			continue
		}
		if msg.Content == "" && len(msg.ToolCalls) == 0 && msg.ToolCallID == "" && msg.ReasoningContent == "" && len(msg.UserInputMultiContent) == 0 {
			continue
		}
		cleaned = append(cleaned, msg)
	}
	if len(cleaned) <= 1 {
		return cleaned
	}

	// 2. 合并连续User消息（保留最后一条），兼容要求严格 user/assistant 交替的模型
	var deduped []*schema.Message
	for _, msg := range cleaned {
		if msg.Role == schema.User && len(deduped) > 0 && deduped[len(deduped)-1].Role == schema.User {
			deduped[len(deduped)-1] = msg
			continue
		}
		deduped = append(deduped, msg)
	}

	// 3. 移除开头孤立的Tool消息（没有对应Assistant ToolCall）
	var result []*schema.Message
	hasAssistantWithTools := false
	for _, msg := range deduped {
		if msg.Role == schema.Tool && !hasAssistantWithTools {
			logger.SugaredLogger.Warnf("validateAndFixMessages: 跳过开头孤立的Tool消息 (toolCallID=%s)", msg.ToolCallID)
			continue
		}
		if msg.Role == schema.Assistant && len(msg.ToolCalls) > 0 {
			hasAssistantWithTools = true
		}
		result = append(result, msg)
	}

	if len(result) == 0 {
		return messages
	}
	return result
}

func fallbackWithOpenAI(ctx context.Context, ch chan *schema.Message, messages []*schema.Message, aiConfigId int, fullResponse *strings.Builder) {
	// 已废弃：无工具兜底会导致编造数据。保留函数签名避免外部引用编译失败，内部转日志。
	logger.SugaredLogger.Warnf("fallbackWithOpenAI is deprecated and should not be called (aiConfigId=%d)", aiConfigId)
	safeSend(ch, &schema.Message{
		Role:    schema.Assistant,
		Content: "❌ 分析引擎异常，请重试。系统已禁用无工具兜底以避免返回未验证数据。",
	})
	_ = messages
	_ = fullResponse
}
