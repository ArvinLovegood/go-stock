package agent

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"

	"go-stock/backend/data"
	httpclient "go-stock/backend/data/httpclient"
	"go-stock/backend/logger"

	larkim "github.com/larksuite/oapi-sdk-go/v3/service/im/v1"
)

// 飞书机器人图片/语音消息处理。
//
// 飞书事件只给出资源 key（image_key / file_key），需要通过「获取消息中的资源文件」
// 接口下载二进制：
//   - 图片：转成 base64 data URL，交给现有 Agent/Direct 的多模态链路（需 AI 配置开启 SupportVision）
//   - 语音：转写为文字后作为用户问题。飞书自带 ASR（speech_to_text）仅支持 PCM 且免费版不可用，
//     而飞书语音消息是 OGG/Opus，因此走 OpenAI 兼容的 /v1/audio/transcriptions 接口；
//     可单独在设置页选择 ASR 模型配置，未选择时复用机器人聊天 AI 配置。
//
// 权限要求：应用需开通「获取消息中的资源文件」权限（im:resource / im:message:readonly），
// 否则下载资源会返回 99991672 等错误。

const (
	maxFeishuImageBytes = 10 << 20 // 飞书图片消息上限 10MB
	maxFeishuAudioBytes = 25 << 20 // 常见转录服务（Whisper 等）单文件上限 25MB
	feishuASRTimeout    = 2 * time.Minute
)

// errUnsupportedFeishuMessage 表示消息类型不属于文本/图片/语音，调用方应静默跳过
var errUnsupportedFeishuMessage = errors.New("unsupported feishu message type")

// feishuUserInput 把飞书不同类型的消息统一转换为 AI 输入。
type feishuUserInput struct {
	question  string   // 用户问题（语音已转写为文字；图片无文字时用默认问题）
	images    []string // base64 data URL 图片列表，供多模态模型使用
	mediaType string   // text / image / audio，仅用于日志
}

// feishuMessageResource 飞书消息 content 中各类资源的 key（两个字段互斥）。
type feishuMessageResource struct {
	ImageKey string `json:"image_key"`
	FileKey  string `json:"file_key"`
	Text     string `json:"text"`
}

// parseFeishuMessageResource 解析消息 content JSON，提取 image_key/file_key/text。
func parseFeishuMessageResource(content string) (feishuMessageResource, error) {
	var res feishuMessageResource
	if err := json.Unmarshal([]byte(content), &res); err != nil {
		return res, fmt.Errorf("解析飞书消息内容失败: %w", err)
	}
	return res, nil
}

// buildUserInput 按消息类型构建统一的 AI 输入。
// 不支持的类型返回 errUnsupportedFeishuMessage，调用方跳过；支持的类型失败时返回可展示给用户的错误。
func (b *FeishuBot) buildUserInput(ctx context.Context, message *larkim.EventMessage, ai feishuBotAIConfig) (feishuUserInput, error) {
	if message == nil {
		return feishuUserInput{}, errUnsupportedFeishuMessage
	}
	msgType := ""
	if message.MessageType != nil {
		msgType = *message.MessageType
	}
	content := ""
	if message.Content != nil {
		content = *message.Content
	}
	messageID := ""
	if message.MessageId != nil {
		messageID = *message.MessageId
	}

	switch msgType {
	case "text":
		return feishuUserInput{question: extractMessageText(message), mediaType: "text"}, nil

	case "image":
		res, err := parseFeishuMessageResource(content)
		if err != nil || strings.TrimSpace(res.ImageKey) == "" {
			return feishuUserInput{}, fmt.Errorf("图片消息缺少 image_key")
		}
		imageBytes, fileName, err := b.downloadMessageResource(ctx, messageID, res.ImageKey, "image", maxFeishuImageBytes)
		if err != nil {
			return feishuUserInput{}, err
		}
		dataURL, err := imageBytesToDataURL(imageBytes)
		if err != nil {
			return feishuUserInput{}, err
		}
		question := stripAtMentionPlaceholders(strings.TrimSpace(res.Text))
		if question == "" {
			question = "请分析这张图片，描述其中的内容并回答相关问题。"
		}
		logger.SugaredLogger.Infof("feishu bot downloaded image: message=%s key=%s name=%s size=%d",
			messageID, res.ImageKey, fileName, len(imageBytes))
		return feishuUserInput{question: question, images: []string{dataURL}, mediaType: "image"}, nil

	case "audio":
		res, err := parseFeishuMessageResource(content)
		if err != nil || strings.TrimSpace(res.FileKey) == "" {
			return feishuUserInput{}, fmt.Errorf("语音消息缺少 file_key")
		}
		audioBytes, fileName, err := b.downloadMessageResource(ctx, messageID, res.FileKey, "file", maxFeishuAudioBytes)
		if err != nil {
			return feishuUserInput{}, err
		}
		transcript, err := transcribeFeishuAudio(ctx, audioBytes, fileName, ai)
		if err != nil {
			return feishuUserInput{}, err
		}
		logger.SugaredLogger.Infof("feishu bot transcribed audio: message=%s key=%s name=%s duration_ms=%d size=%d text_len=%d",
			messageID, res.FileKey, fileName, audioDurationMS(content), len(audioBytes), len(transcript))
		return feishuUserInput{question: transcript, mediaType: "audio"}, nil

	default:
		return feishuUserInput{}, errUnsupportedFeishuMessage
	}
}

// audioDurationMS 从语音消息 content 中提取时长（毫秒），仅用于日志。
func audioDurationMS(content string) int64 {
	var obj struct {
		Duration int64 `json:"duration"`
	}
	_ = json.Unmarshal([]byte(content), &obj)
	return obj.Duration
}

// downloadMessageResource 通过「获取消息中的资源文件」接口下载图片/语音二进制。
// resourceType: "image"（图片）或 "file"（语音/文件）。
func (b *FeishuBot) downloadMessageResource(ctx context.Context, messageID, fileKey, resourceType string, maxBytes int64) ([]byte, string, error) {
	if b.apiClient == nil {
		return nil, "", fmt.Errorf("飞书 API 客户端未初始化")
	}
	if messageID == "" || fileKey == "" {
		return nil, "", fmt.Errorf("消息 ID 或资源 key 为空")
	}
	timeoutCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	resp, err := b.apiClient.Im.MessageResource.Get(timeoutCtx,
		larkim.NewGetMessageResourceReqBuilder().
			MessageId(messageID).
			FileKey(fileKey).
			Type(resourceType).
			Build())
	if err != nil {
		return nil, "", fmt.Errorf("下载飞书资源失败: %w", err)
	}
	if resp == nil || resp.Code != 0 {
		code, msg := -1, "unknown"
		if resp != nil {
			code, msg = resp.Code, resp.Msg
		}
		return nil, "", fmt.Errorf("下载飞书资源失败: code=%d msg=%s（请确认应用已开通「获取消息中的资源文件」权限）", code, msg)
	}
	if resp.File == nil {
		return nil, "", fmt.Errorf("下载飞书资源失败: 响应中无文件内容")
	}
	body, err := io.ReadAll(io.LimitReader(resp.File, maxBytes+1))
	if err != nil {
		return nil, "", fmt.Errorf("读取飞书资源失败: %w", err)
	}
	if int64(len(body)) > maxBytes {
		return nil, "", fmt.Errorf("飞书资源超过 %d MB 限制", maxBytes/(1024*1024))
	}
	return body, resp.FileName, nil
}

// imageBytesToDataURL 把图片二进制转成 OpenAI 兼容的 base64 data URL。
// 自动识别 MIME（PNG/JPEG/GIF/WebP 等），非图片格式直接报错。
func imageBytesToDataURL(imageBytes []byte) (string, error) {
	if len(imageBytes) == 0 {
		return "", fmt.Errorf("图片内容为空")
	}
	mime := http.DetectContentType(imageBytes)
	if i := strings.IndexByte(mime, ';'); i >= 0 {
		mime = mime[:i]
	}
	if !strings.HasPrefix(mime, "image/") {
		return "", fmt.Errorf("不支持的图片格式: %s", mime)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(imageBytes), nil
}

// resolveFeishuASRConfig 选择语音识别配置：
// 优先使用设置页单独指定的 ASR 模型配置，未指定时复用机器人的聊天 AI 配置。
func resolveFeishuASRConfig(ai feishuBotAIConfig) (*data.AIConfig, error) {
	cfg := data.GetSettingConfig()
	if cfg == nil || len(cfg.AiConfigs) == 0 {
		return nil, fmt.Errorf("未配置 AI 模型服务，无法识别语音消息")
	}
	configID := ai.aiConfigId
	if cfg.FeishuBotAsrConfigId > 0 {
		configID = cfg.FeishuBotAsrConfigId
	}
	for _, item := range cfg.AiConfigs {
		if item != nil && int(item.ID) == configID {
			return item, nil
		}
	}
	return nil, fmt.Errorf("未找到语音识别模型配置（ID=%d），请在飞书机器人设置中选择 ASR 模型配置", configID)
}

// transcribeFeishuAudio 调用 OpenAI 兼容的音频转录接口，把语音转为文字。
// 请求：POST {baseUrl}/audio/transcriptions，multipart/form-data，字段 model + file。
func transcribeFeishuAudio(ctx context.Context, audioBytes []byte, fileName string, ai feishuBotAIConfig) (string, error) {
	if len(audioBytes) == 0 {
		return "", fmt.Errorf("语音内容为空")
	}
	asrConfig, err := resolveFeishuASRConfig(ai)
	if err != nil {
		return "", err
	}
	baseURL := strings.TrimSpace(asrConfig.BaseUrl)
	apiKey := strings.TrimSpace(asrConfig.ApiKey)
	model := strings.TrimSpace(asrConfig.ModelName)
	if baseURL == "" || apiKey == "" {
		return "", fmt.Errorf("语音识别模型配置缺少服务地址或 API Key")
	}
	if model == "" {
		model = "whisper-1"
	}
	return transcribeAudioWithConfig(ctx, audioBytes, fileName, baseURL, apiKey, model,
		asrConfig.HttpProxyEnabled, asrConfig.HttpProxy)
}

// transcribeAudioWithConfig 使用给定的服务地址/密钥/模型调用转录接口（从 transcribeFeishuAudio 拆出，便于单测）。
func transcribeAudioWithConfig(ctx context.Context, audioBytes []byte, fileName, baseURL, apiKey, model string, proxyEnabled bool, proxyURL string) (string, error) {
	if len(audioBytes) == 0 {
		return "", fmt.Errorf("语音内容为空")
	}
	if strings.TrimSpace(fileName) == "" {
		fileName = "voice.ogg"
	}
	endpoint := strings.TrimRight(baseURL, "/") + "/audio/transcriptions"
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("model", model)
	// 显式指定 Content-Type，避免部分服务商按默认 application/octet-stream 拒绝 Ogg/Opus
	h := make(textproto.MIMEHeader)
	h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="file"; filename=%q`, fileName))
	h.Set("Content-Type", audioMIME(fileName, audioBytes))
	part, err := writer.CreatePart(h)
	if err != nil {
		return "", fmt.Errorf("构建语音识别请求失败: %w", err)
	}
	if _, err = part.Write(audioBytes); err != nil {
		return "", fmt.Errorf("写入语音识别请求失败: %w", err)
	}
	if err = writer.Close(); err != nil {
		return "", fmt.Errorf("关闭语音识别请求失败: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, &body)
	if err != nil {
		return "", fmt.Errorf("创建语音识别请求失败: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: feishuASRTimeout}
	if proxyEnabled && strings.TrimSpace(proxyURL) != "" {
		client.Transport = &http.Transport{
			Proxy: http.ProxyURL(httpclient.ParseProxyURL(proxyURL)),
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("语音识别请求失败: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return "", fmt.Errorf("读取语音识别响应失败: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("语音识别失败: HTTP %d %s", resp.StatusCode, truncate(string(respBody), 300))
	}
	var result struct {
		Text string `json:"text"`
	}
	if err = json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("解析语音识别响应失败: %w", err)
	}
	text := strings.TrimSpace(result.Text)
	if text == "" {
		return "", fmt.Errorf("语音识别结果为空")
	}
	return text, nil
}

// audioMIME 根据文件扩展名或文件头推断语音 MIME 类型。
func audioMIME(fileName string, audioBytes []byte) string {
	lower := strings.ToLower(fileName)
	switch {
	case strings.HasSuffix(lower, ".mp3"):
		return "audio/mpeg"
	case strings.HasSuffix(lower, ".wav"):
		return "audio/wav"
	case strings.HasSuffix(lower, ".m4a"), strings.HasSuffix(lower, ".mp4"):
		return "audio/mp4"
	case strings.HasSuffix(lower, ".webm"):
		return "audio/webm"
	case strings.HasSuffix(lower, ".ogg"), strings.HasSuffix(lower, ".opus"):
		return "audio/ogg"
	}
	if len(audioBytes) >= 12 && string(audioBytes[4:8]) == "ftyp" {
		return "audio/mp4"
	}
	return "application/octet-stream"
}
