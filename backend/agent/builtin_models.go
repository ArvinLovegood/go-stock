package agent

import (
	"sort"
	"strings"
)

// 本文件提供模型上下文窗口与输出上限的内置参考表。
//
// 历史问题：原 getBuiltinModelMaxTokens（app.go）将「上下文窗口」与「输出上限」
// 混在同一张表里——部分模型的值是上下文窗口（如 deepseek-chat: 65536），部分是
// 输出上限（如 gpt-4o: 16384、claude-3-5-sonnet: 8192），导致该值被同时用于
// max_tokens API 参数和摘要阈值计算时产生冲突。
//
// 现拆分为两张独立表：GetBuiltinModelContextWindow 返回模型总上下文容量，
// GetBuiltinModelMaxOutput 返回模型单次生成的输出上限。两者均供 FetchAiModelInfo
// （app.go）和运行时 resolveContextWindow/resolveOutputMaxTokens 使用。
//
// 数据更新至 2026-12，覆盖 DeepSeek V4/V4.1、GLM-5.3/5.4、GPT-5/5.6/6/6.1/6.2、
// Claude 5/5.5、Gemini 2.5/3/3.1/3.5-3.8/4（Argon/Carbon/Hydrogen/Neon）/Omni、
// Qwen3.8、Kimi K3/K3.1、MiniMax M3/M3.1/M4、
// 豆包 Seed 2.0/Evolving、腾讯混元 Hy4、讯飞星火 X2.6 等主流模型。
//
// 数值口径统一采用十进制（宁小勿大）：
//
// 厂商宣传的「XK / XM」上下文或输出，统一按十进制换算（1K=1000、1M=1000000），
// 而非 1024 进制（1K=1024、1M=1048576）。原因：输出上限会直接作为 max_tokens 传给
// API，若填 1024 进制值（如 128K 填 131072）而厂商实际上限是十进制（128000），
// 会触发 400 InvalidParameter（智谱 GLM-5.2 已踩此坑）。统一用十进制可保证「即使
// 值偏小也不会超限报错」——上下文窗口偏小只会让摘要阈值略低、更早触发摘要（安全方向）；
// 输出上限偏小只会略微限制单次输出长度（可忽略）。

// builtinContextWindow 精确匹配的模型上下文窗口（输入+输出总容量）。
var builtinContextWindow = map[string]int{
	// ---- DeepSeek V4（2026-08 正式版，1M 上下文）----
	"deepseek-v4-flash": 1000000, // V4 Flash：1M 上下文
	"deepseek-v4-pro":   1000000, // V4 Pro：1M 上下文
	// deepseek-chat / deepseek-reasoner 旧别名现已指向 V4-Flash（非思考/思考模式）
	"deepseek-chat":     1000000,
	"deepseek-reasoner": 1000000,
	// ---- DeepSeek V4.1 Flash（2026-09 新架构系列，1M 上下文 / 384K 输出）----
	"deepseek-v4.1-flash": 1000000, // V4.1 Flash：原生多模态新架构最小尺寸模型
	"deepseek-flash":      1000000, // 官方新别名 → DeepSeek-V4.1-Flash
	// DeepSeek V3（自部署兜底）
	"deepseek-v3":    64000,
	"deepseek-r1":    64000,
	"deepseek-coder": 16000,

	// ---- GPT-5 系列（2025-2026）----
	"gpt-5":      400000, // GPT-5：400K 上下文
	"gpt-5-mini": 400000,
	"gpt-5-nano": 400000,
	"gpt-5-pro":  400000,
	"gpt-5.1":    400000,
	"gpt-5.2":    400000,
	"gpt-5.3":    400000,
	"gpt-5.4":    400000,
	"gpt-5.5":    400000,
	"gpt-5.6":    1050000, // GPT-5.6（Sol/Terra/Luna）：1.05M 上下文

	// ---- GPT-6 系列（2026-09，1.05M 上下文 / 128K 输出）----
	"gpt-6-astra": 1050000, // GPT-6 Astra：最强前沿推理模型（2026-09-03）
	"gpt-6-luna":  1050000, // GPT-6 Luna（2026-09-22）
	"gpt-6-sol":   1050000, // GPT-6 Sol：企业级推理模型（2026-09-22）
	"gpt-6.1-sol": 1050000, // GPT-6.1 Sol：高效前沿推理模型（2026-09-29）
	// ---- GPT-6.2 系列（2026-11-17 发布，Astra 前沿推理 / Sol 高性价比，均 1.05M 上下文）----
	"gpt-6.2-astra": 1050000,
	"gpt-6.2-sol":   1050000,

	// ---- GPT-4 系列（保留）----
	"gpt-4o":              128000,
	"gpt-4o-mini":         128000,
	"gpt-4o-2024-05-13":   128000,
	"gpt-4-turbo":         128000,
	"gpt-4-turbo-preview": 128000,
	"gpt-4":               8000,
	"gpt-4-32k":           32000,
	"gpt-3.5-turbo":       16000,
	"gpt-3.5-turbo-16k":   16000,
	"gpt-4.1":             1000000,
	"gpt-4.1-mini":        1000000,
	"gpt-4.1-nano":        1000000,

	// ---- OpenAI o 系列 ----
	"o1":         200000,
	"o1-mini":    128000,
	"o1-preview": 128000,
	"o3":         200000,
	"o3-mini":    200000,
	"o3-pro":     200000,
	"o4-mini":    200000,

	// ---- Claude 5 系列（2026，1M 上下文）----
	"claude-opus-5":     1000000,
	"claude-sonnet-5":   1000000,
	"claude-sonnet-5-5": 1000000, // Sonnet 5.5（2026-09，128K 输出）
	"claude-haiku-5-5":  1000000, // Haiku 5.5：高吞吐低延迟（2026-10-07，128K 输出）
	"claude-fable-5":    1000000,

	// ---- Claude 4/3 系列（保留）----
	"claude-3-5-sonnet": 200000,
	"claude-3-5-haiku":  200000,
	"claude-3-opus":     200000,
	"claude-3-sonnet":   200000,
	"claude-3-haiku":    200000,

	// ---- GLM-5 系列（2026，GLM-5.2/5.3 支持 1M 上下文）----
	// GLM-5.4（2026-11-23）：Loop Transformer 新架构旗舰，1M 上下文，128K 输出，原生多模态（视觉）
	"glm-5.4":        1000000,
	"glm-5.3":        1000000, // GLM-5.3：1M 上下文，128K 输出，始终思考（2026-08-14）
	"glm-5.3-flash":  1000000, // GLM-5.3-Flash：原生多模态（2026-08-26）
	"glm-5.3-flashx": 1000000, // GLM-5.3-FlashX：200 tokens/s 高速版
	"glm-5.2":        1000000, // GLM-5.2：1M 上下文，128K 输出
	"glm-5.1":        200000,  // GLM-5.1：200K 上下文
	"glm-5":          200000,
	"glm-5-turbo":    200000, // GLM-5-Turbo：200K 上下文，128K 输出
	"glm-5-flash":    128000,

	// ---- GLM-4 系列（保留）----
	"glm-4":          128000,
	"glm-4-plus":     128000,
	"glm-4-air":      128000,
	"glm-4-flash":    128000,
	"glm-4-long":     1000000,
	"glm-4.7":        200000, // GLM-4.7：200K 上下文，128K 输出
	"glm-4.7-flash":  200000, // 免费文本模型
	"glm-4.7-flashx": 200000, // 轻量高速版
	"chatglm-turbo":  8000,

	// ---- Gemini 系列（2025-2026）----
	// 参数来源：Gemini API GET /v1beta/models 实测（2026-12-06），按十进制记 1M=1000000。
	// 1M 上下文：2.5 Pro/Flash、3 Flash/3.1 Pro/3.1 Flash-Lite、3.5/3.6/3.7/3.8 Flash、
	// 4 全系（Argon/Carbon/Hydrogen/Neon）与 latest 别名。
	"gemini-flash-latest":                1000000,
	"gemini-flash-lite-latest":           1000000,
	"gemini-pro-latest":                  1000000,
	"gemini-2.5-pro":                     1000000, // API 实测 1M，旧宣传口径 2M 已过时
	"gemini-2.5-flash":                   1000000,
	"gemini-2.5-flash-lite":              1000000,
	"gemini-3-flash-preview":             1000000,
	"gemini-3.1-pro-preview":             1000000,
	"gemini-3.1-pro-preview-customtools": 1000000,
	"gemini-3.1-flash-lite-preview":      1000000,
	"gemini-3.1-flash-lite":              1000000,
	"gemini-3.5-flash":                   1000000,
	"gemini-3.5-flash-lite":              1000000,
	"gemini-3.6-flash":                   1000000,
	"gemini-3.7-flash":                   1000000,
	"gemini-3.8-flash":                   1000000,
	"gemini-4-argon":                     1000000,
	"gemini-4-carbon":                    1000000,
	"gemini-4-hydrogen":                  1000000,
	"gemini-4-neon":                      1000000,
	// 131072 上下文：图像 / Omni / 机器人 / Computer-Use 系列。
	"gemini-3-pro-image":                      131072,
	"gemini-3-pro-image-preview":              131072,
	"gemini-omni-flash-preview":               131072,
	"gemini-omni-1.1-flash":                   131072,
	"gemini-omni-1.2-flash":                   131072,
	"gemini-robotics-er-2-preview":            131072,
	"gemini-2.5-computer-use-preview-10-2025": 131072,
	// 65536 上下文：3.1 Flash Image 系列与 Nano Banana。
	"gemini-3.1-flash-image":         65536,
	"gemini-3.1-flash-image-preview": 65536,
	"gemini-3.1-flash-lite-image":    65536,
	"gemini-nano-banana-2.1":         65536,
	// 32K / 98K / 8K：旧图像模型、转录与 TTS 系列。
	"gemini-2.5-flash-image":       32000,
	"gemini-3.5-transcribe":        98000,
	"gemini-2.5-flash-preview-tts": 8000,
	"gemini-2.5-pro-preview-tts":   8000,
	"gemini-3.1-flash-tts-preview": 8000,
	"gemini-3.8-flash-tts":         8000,
	"gemini-3.8-flash-lite-tts":    8000,

	// ---- 豆包（火山方舟 doubao 系列）----
	// Doubao-Seed-Evolving：Seed 最新 Coding & Agent 模型，1M 上下文，最大输出 256K
	"doubao-seed-evolving":        1000000,
	"doubao-seed-evolving-latest": 1000000, // 持续升级别名
	// doubao-seed-2.0 系列（Agent Plan 套餐内）：256K 上下文
	"doubao-seed-2.0-mini": 256000,

	// ---- Moonshot ----
	// Kimi K3.1 Pro（2026-10-23）：Kimi 迄今最强旗舰，3T 参数，1M 上下文，原生视觉理解
	"kimi-k3.1-pro": 1000000,
	// Kimi K3：官方宣传 1M 上下文，按本文件约定记十进制；多模态，reasoning low/high/max
	"kimi-k3": 1000000,
	// Kimi K2.6 / K2.7 系列：官方 256K 上下文，记十进制；K2 系列 2026-12-31 起退役（新用户 2026-10-31 起停售）
	"kimi-k2.7-code":           256000,
	"kimi-k2.7-code-highspeed": 256000,
	"kimi-k2.6":                256000,
	// moonshot-v1 系列 2026-08-31 退役（调用返回 404），仅为兼容历史配置保留
	"moonshot-v1-8k":   8000,   // deprecated 2026-08-31
	"moonshot-v1-32k":  32000,  // deprecated 2026-08-31
	"moonshot-v1-128k": 128000, // deprecated 2026-08-31

	// ---- Qwen 系列 ----
	"qwen-turbo":           1000000,
	"qwen-plus":            128000,
	"qwen-max":             32000,
	"qwen-long":            1000000,
	"qwen2.5-72b-instruct": 128000,
	"qwen3-max":            128000,
	"qwen3-coder":          1000000, // Qwen3-Coder-480B：1M 上下文
	// ---- Qwen3.8 系列（2026-09，2.4T MoE 旗舰）----
	"qwen3.8-max":      1000000, // Qwen3.8-Max：1M 上下文，128K 输出（2026-11-20 更新，原生视觉理解）
	"qwen3.8-max-0902": 1000000, // qwen3.8-max 的 0902 快照
	"qwen3.8-flash":    1000000, // Qwen3.8-Flash：高速多模态，1M 上下文（最大输入 991808），131072 输出

	// ---- 腾讯混元 ----
	// Hy4 / Hy4-Flash（TokenHub）：混元新一代旗舰（770B 总参/49B 激活），1M 上下文（最大输入 960K），64K 输出
	"hy4":              1000000,
	"hy4-flash":        1000000,
	"hunyuan-lite":     4000,
	"hunyuan-standard": 32000,
	"hunyuan-pro":      32000,
	"hunyuan-turbo":    32000,

	// ---- 讯飞星火 ----
	// Spark X2.6（2026-10-22 发布，293B-A30B MoE）：深度推理旗舰，上下文拓展至 1M，输出 128K
	"spark-x2.6": 1000000,
	"spark-x":    1000000, // 星火深度推理 X 系列（OpenAI 兼容 model=spark-x）
	// Spark-X2-Flash：星火 30B 高性价比 Agent 模型，256K 上下文（输入最大 192K）
	"spark-x2-flash":  256000,
	"spark-lite":      4000,
	"spark-pro":       8000,
	"spark-max":       8000,
	"spark-4.0-ultra": 8000,

	// ---- 零一万物 ----
	"yi-light":  16000,
	"yi-large":  32000,
	"yi-medium": 16000,
	"yi-spark":  16000,
	"yi-vision": 16000,

	// ---- MiniMax ----
	"minimax-m4": 1000000,
	// MiniMax M3 系列：1M 上下文（保障至少 512K 可用），原生多模态
	"minimax-m3":                 1000000, // MiniMax M3（2026-06）
	"minimax-m3.1-flash":         1000000, // M3.1-Flash 正式版（2026-10-19，多模态 + 深度思考，需 M Plan 订阅 Key）
	"minimax-m3.1-flash-preview": 1000000, // M3.1-Flash 预览版（2026-09-27）
	"abab6.5-chat":               8000,
	"abab6.5s-chat":              24000,
	"abab5.5-chat":               8000,

	// ---- 百川 ----
	"baichuan2-turbo": 32000,
	"baichuan2-53b":   32000,

	// ---- 文心一言 ----
	"ernie-4.0":   8000,
	"ernie-3.5":   8000,
	"ernie-speed": 4000,
	"ernie-lite":  4000,
}

// builtinContextWindowPrefix 前缀匹配的上下文窗口，用于精确匹配未命中时兜底。
// 查找时按前缀长度降序排列，确保更具体的前缀优先匹配（如 "deepseek-v4-" 优先于 "deepseek"）。
var builtinContextWindowPrefix = map[string]int{
	"deepseek-v4":          1000000, // DeepSeek V4 系列
	"deepseek":             64000,   // DeepSeek V3 及更早（自部署兜底）
	"gpt-5.6":              1050000, // GPT-5.6：1.05M
	"gpt-6.2":              1050000, // GPT-6.2 系列（astra/sol，2026-11-17）
	"gpt-6.1":              1050000, // GPT-6.1 系列
	"gpt-6":                1050000, // GPT-6 系列（astra/luna/sol）
	"gpt-5":                400000,  // GPT-5 系列（5/5.1-5.5）
	"gpt-4o":               128000,
	"gpt-4-turbo":          128000,
	"gpt-4.1":              1000000,
	"gpt-4-":               8000,
	"gpt-3.5":              16000,
	"o3-":                  200000,
	"o4-":                  200000,
	"o1-":                  128000,
	"claude-opus-5":        1000000,
	"claude-sonnet":        1000000, // 覆盖 sonnet-5/5-5 和 sonnet-4.x
	"claude-haiku-5":       1000000, // Haiku 5.5（claude-3-haiku 走 claude-3 前缀）
	"claude-fable":         1000000,
	"claude-3":             200000,
	"glm-5.4":              1000000, // GLM-5.4（2026-11-23，Loop Transformer 旗舰）
	"glm-5.3":              1000000, // GLM-5.3 系列（含 Flash/FlashX）
	"glm-5":                200000,  // GLM-5/5.1/5-Turbo（5.2/5.3 由更长前缀/精确匹配命中）
	"kimi-k3":              1000000, // Kimi K3：1M 上下文（记十进制）
	"kimi-k2":              256000,  // Kimi K2 系列兜底（仅限 K2 系列）
	"glm-4.7":              200000,  // GLM-4.7 系列
	"glm-4":                128000,
	"chatglm":              8000,
	"gemini-2.5-pro":       1000000, // API 实测 1M（原 2M 为过时宣传口径）
	"gemini-2.5":           1000000, // Gemini 2.5 Flash 等
	"gemini-4":             1000000, // Gemini 4 Argon/Carbon/Hydrogen/Neon：统一 1M 窗口
	"gemini-3":             1000000, // Gemini 3 系列（含 3.1/3.5-3.8 Flash）
	"gemini-omni":          131072,  // Omni 系列（1.1/1.2 Flash）
	"gemini-1.5":           1000000,
	"gemini-2":             1000000,
	"moonshot-v1":          8000,
	"qwen3.8":              1000000, // Qwen3.8 系列（含 0902 快照 / Flash）
	"qwen3":                128000,  // Qwen3 系列
	"qwen-":                8000,
	"qwen2":                128000,
	"hy4":                  1000000, // 腾讯混元 Hy4 / Hy4-Flash（1M 上下文，最大输入 960K）
	"hunyuan-":             32000,
	"spark-x":              1000000, // 星火 X2.6 / X 系列（spark-x2-flash 由精确匹配覆盖 256K）
	"spark-":               8000,
	"doubao-seed-evolving": 1000000, // 豆包 Seed Evolving（1M 上下文）
	"doubao-seed":          256000,  // 豆包 Seed 2.0 系列（256K 上下文）
	"yi-":                  16000,
	"minimax-m3":           1000000, // MiniMax M3 系列（M3.1-Flash 预览版同参数）
	"abab":                 8000,
	"baichuan":             32000,
	"ernie-":               8000,
	"llama-3":              8000,
	"llama3":               8000,
	"mistral-":             32000,
	"mixtral-":             32000,
	"codestral-":           32000,
	"command-r":            128000,
	"Qwen/Qwen":            128000,
	"deepseek-ai/":         64000,
	"meta-llama/":          8000,
	"mistralai/":           32000,
	"Pro/deepseek-":        1000000, // 硅基流动等代理的 DeepSeek V4
	"Pro/qwen-":            128000,
}

// builtinMaxOutput 精确匹配的模型输出上限（单次生成的最大 token 数）。
var builtinMaxOutput = map[string]int{
	// ---- DeepSeek V4（384K 输出）----
	"deepseek-v4-flash": 384000, // V4 Flash：384K 输出
	"deepseek-v4-pro":   384000, // V4 Pro：384K 输出
	"deepseek-chat":     384000, // 旧别名→V4 Flash 非思考
	"deepseek-reasoner": 384000, // 旧别名→V4 Flash 思考
	// ---- DeepSeek V4.1 Flash（2026-09，384K 输出；百炼口径最大 393216，按十进制记 384000）----
	"deepseek-v4.1-flash": 384000,
	"deepseek-flash":      384000, // 官方新别名 → V4.1 Flash
	// DeepSeek V3（自部署兜底）
	"deepseek-v3":    8000,
	"deepseek-r1":    32000,
	"deepseek-coder": 4000,

	// ---- GPT-5 系列 ----
	"gpt-5":      32000,
	"gpt-5-mini": 32000,
	"gpt-5-nano": 32000,
	"gpt-5-pro":  32000,
	"gpt-5.1":    32000,
	"gpt-5.2":    32000,
	"gpt-5.3":    32000,
	"gpt-5.4":    32000,
	"gpt-5.5":    32000,
	"gpt-5.6":    128000, // Azure 官方最大输出 128K（Sol/Terra/Luna）

	// ---- GPT-6 系列（2026-09，128K 输出）----
	"gpt-6-astra": 128000,
	"gpt-6-luna":  128000,
	"gpt-6-sol":   128000,
	"gpt-6.1-sol": 128000,
	// ---- GPT-6.2 系列（2026-11-17）----
	"gpt-6.2-astra": 128000,
	"gpt-6.2-sol":   128000,

	// ---- GPT-4 系列（保留）----
	"gpt-4o":              16000,
	"gpt-4o-mini":         16000,
	"gpt-4o-2024-05-13":   4000,
	"gpt-4-turbo":         4000,
	"gpt-4-turbo-preview": 4000,
	"gpt-4":               4000,
	"gpt-4-32k":           4000,
	"gpt-3.5-turbo":       4000,
	"gpt-3.5-turbo-16k":   4000,
	"gpt-4.1":             32000,
	"gpt-4.1-mini":        32000,
	"gpt-4.1-nano":        32000,

	// ---- OpenAI o 系列 ----
	"o1":         100000,
	"o1-mini":    64000,
	"o1-preview": 32000,
	"o3":         100000,
	"o3-mini":    100000,
	"o3-pro":     100000,
	"o4-mini":    100000,

	// ---- Claude 5 系列 ----
	"claude-opus-5":     128000, // 128K 输出
	"claude-sonnet-5":   128000, // Sonnet 5 输出已提升至 128K
	"claude-sonnet-5-5": 128000, // Sonnet 5.5（2026-09）
	"claude-haiku-5-5":  128000, // Haiku 5.5（2026-10-07）
	"claude-fable-5":    128000,

	// ---- Claude 4/3 系列（保留）----
	"claude-3-5-sonnet": 8000,
	"claude-3-5-haiku":  8000,
	"claude-3-opus":     4000,
	"claude-3-sonnet":   4000,
	"claude-3-haiku":    4000,

	// ---- GLM-5 系列 ----
	"glm-5.4":        128000, // GLM-5.4：128K 输出（2026-11-23）
	"glm-5.3":        128000, // GLM-5.3：128K 输出（官方模型概览，max_tokens 上限为 128000 非 131072）
	"glm-5.3-flash":  128000,
	"glm-5.3-flashx": 128000,
	"glm-5.2":        128000, // GLM-5.2：128K 输出
	"glm-5.1":        128000, // 官方模型概览：GLM-5.1 输出已提升至 128K
	"glm-5":          128000, // 官方模型概览：GLM-5 输出 128K
	"glm-5-turbo":    128000, // 官方模型概览：GLM-5-Turbo 200K 上下文 / 128K 输出
	"glm-5-flash":    4000,

	// ---- GLM-4 系列（保留）----
	"glm-4":          4000,
	"glm-4-plus":     4000,
	"glm-4-air":      4000,
	"glm-4-flash":    4000,
	"glm-4-long":     4000,
	"glm-4.7":        128000, // GLM-4.7：128K 输出（官方模型概览）
	"glm-4.7-flash":  128000,
	"glm-4.7-flashx": 128000,
	"chatglm-turbo":  4000,

	// ---- Gemini 系列（2026-12-06 API /v1beta/models 实测输出上限）----
	// 64K 输出：主流 Flash/Pro/Omni 及 Gemini 4 Hydrogen/Neon。
	"gemini-flash-latest":                     65536,
	"gemini-flash-lite-latest":                65536,
	"gemini-pro-latest":                       65536,
	"gemini-2.5-pro":                          65536,
	"gemini-2.5-flash":                        65536,
	"gemini-2.5-flash-lite":                   65536,
	"gemini-3-flash-preview":                  65536,
	"gemini-3.1-pro-preview":                  65536,
	"gemini-3.1-pro-preview-customtools":      65536,
	"gemini-3.1-flash-lite-preview":           65536,
	"gemini-3.1-flash-lite":                   65536,
	"gemini-3.5-flash":                        65536,
	"gemini-3.5-flash-lite":                   65536,
	"gemini-3.6-flash":                        65536,
	"gemini-3.7-flash":                        65536,
	"gemini-3.8-flash":                        65536,
	"gemini-4-hydrogen":                       65536,
	"gemini-4-neon":                           65536,
	"gemini-3.1-flash-image":                  65536,
	"gemini-3.1-flash-image-preview":          65536,
	"gemini-3.1-flash-lite-image":             65536,
	"gemini-nano-banana-2.1":                  65536,
	"gemini-omni-flash-preview":               65536,
	"gemini-omni-1.1-flash":                   65536,
	"gemini-omni-1.2-flash":                   65536,
	"gemini-robotics-er-2-preview":            65536,
	"gemini-2.5-computer-use-preview-10-2025": 65536,
	// 32K 输出：Gemini 4 Argon/Carbon 实测仅 32768（此前误填 128000 会导致 400），
	// 图像与转录模型同为 32K。
	"gemini-4-argon":             32768,
	"gemini-4-carbon":            32768,
	"gemini-3-pro-image":         32768,
	"gemini-3-pro-image-preview": 32768,
	"gemini-2.5-flash-image":     32768,
	"gemini-3.5-transcribe":      32768,
	// 16K 输出：TTS 模型。
	"gemini-2.5-flash-preview-tts": 16384,
	"gemini-2.5-pro-preview-tts":   16384,
	"gemini-3.1-flash-tts-preview": 16384,
	"gemini-3.8-flash-tts":         16384,
	"gemini-3.8-flash-lite-tts":    16384,

	// ---- Moonshot ----
	"kimi-k3.1-pro": 131072, // 与 K3 同口径：官方默认 max_completion_tokens（默认值，非绝对上限）
	"kimi-k3":       131072, // 官方默认 max_completion_tokens（默认值，非绝对上限；官方允许最高 1048576）
	// K2.6 / K2.7 系列：官方默认 max_tokens = 32768
	"kimi-k2.7-code":           32768,
	"kimi-k2.7-code-highspeed": 32768,
	"kimi-k2.6":                32768,
	// moonshot-v1 系列 2026-08-31 退役，仅为兼容历史配置保留
	"moonshot-v1-8k":   8000, // deprecated 2026-08-31
	"moonshot-v1-32k":  8000, // deprecated 2026-08-31
	"moonshot-v1-128k": 8000, // deprecated 2026-08-31

	// ---- Qwen 系列 ----
	"qwen-turbo":           8000,
	"qwen-plus":            8000,
	"qwen-max":             8000,
	"qwen-long":            8000,
	"qwen2.5-72b-instruct": 8000,
	"qwen3-max":            8000,
	"qwen3-coder":          64000, // Qwen3-Coder：64K 输出
	// ---- Qwen3.8 系列（官方最大输出 131072，按十进制记 128000）----
	"qwen3.8-max":      128000,
	"qwen3.8-max-0902": 128000,
	"qwen3.8-flash":    128000, // 官方最大输出 131072，按十进制记 128000

	// ---- 豆包（火山方舟 doubao 系列）----
	"doubao-seed-evolving":        256000, // 最大输出 256K
	"doubao-seed-evolving-latest": 256000,
	"doubao-seed-2.0-mini":        128000, // Agent Plan：256K 上下文 / 128K 最大输出

	// ---- 腾讯混元 ----
	// Hy4 / Hy4-Flash：1M 上下文（最大输入 960K），64K 输出
	"hy4":              64000,
	"hy4-flash":        64000,
	"hunyuan-lite":     4000,
	"hunyuan-standard": 4000,
	"hunyuan-pro":      4000,
	"hunyuan-turbo":    4000,

	// ---- 讯飞星火 ----
	// Spark X2.6 / X 系列：输出 128K（X2 文档口径）
	"spark-x2.6": 128000,
	"spark-x":    128000,
	// Spark-X2-Flash：输出上限未公开，按宁小勿大记 32K
	"spark-x2-flash":  32000,
	"spark-lite":      4000,
	"spark-pro":       4000,
	"spark-max":       4000,
	"spark-4.0-ultra": 4000,

	// ---- 零一万物 ----
	"yi-light":  4000,
	"yi-large":  4000,
	"yi-medium": 4000,
	"yi-spark":  4000,
	"yi-vision": 4000,

	// ---- MiniMax ----
	"minimax-m4": 262144, // API 明确给出的单次输出上限
	// MiniMax M3 系列：官方推荐 max_completion_tokens = 131072（上限 512K）
	"minimax-m3":                 131072,
	"minimax-m3.1-flash":         131072, // M3.1-Flash 正式版（与 M3 同口径）
	"minimax-m3.1-flash-preview": 131072,
	"abab6.5-chat":               8000,
	"abab6.5s-chat":              8000,
	"abab5.5-chat":               4000,

	// ---- 百川 ----
	"baichuan2-turbo": 4000,
	"baichuan2-53b":   4000,

	// ---- 文心一言 ----
	"ernie-4.0":   4000,
	"ernie-3.5":   4000,
	"ernie-speed": 4000,
	"ernie-lite":  4000,
}

// builtinMaxOutputPrefix 前缀匹配的输出上限。
var builtinMaxOutputPrefix = map[string]int{
	"kimi-k3":              131072, // Kimi K3：官方默认 max_completion_tokens
	"kimi-k2":              32768,  // Kimi K2 系列兜底（仅限 K2 系列；官方默认 max_tokens）
	"deepseek-v4":          384000, // DeepSeek V4：384K 输出
	"deepseek":             8000,   // DeepSeek V3 及更早
	"gpt-5.6":              128000, // Azure 官方 128K 输出
	"gpt-6.2":              128000, // GPT-6.2 系列（astra/sol）
	"gpt-6.1":              128000,
	"gpt-6":                128000, // GPT-6 系列
	"gpt-5":                32000,
	"gpt-4o":               16000,
	"gpt-4-turbo":          4000,
	"gpt-4.1":              32000,
	"gpt-4-":               4000,
	"gpt-3.5":              4000,
	"o3-":                  100000,
	"o4-":                  100000,
	"o1-":                  64000,
	"claude-opus-5":        128000,
	"claude-sonnet":        128000, // Sonnet 5 输出 128K
	"claude-haiku-5":       128000, // Haiku 5.5（claude-3-haiku 走 claude-3 前缀）
	"claude-fable":         128000,
	"claude-3":             8000,
	"glm-5.4":              128000, // GLM-5.4 系列：128K 输出
	"glm-5.3":              128000, // GLM-5.3 系列：128K 输出
	"glm-5.2":              128000,
	"glm-5":                128000, // 官方模型概览：GLM-5/5.1/5-Turbo 输出均为 128K
	"glm-4.7":              128000, // GLM-4.7 系列：128K 输出
	"glm-4":                4000,
	"chatglm":              4000,
	"gemini-2.5-pro":       65536, // Gemini 2.5 Pro：API 实测 64K 输出
	"gemini-2.5":           65536,
	"gemini-4":             32768, // Gemini 4 Argon/Carbon 实测 32K；Hydrogen/Neon 由精确表覆盖 64K
	"gemini-3":             65536, // Gemini 3/3.1/3.5-3.8 Flash 实测 64K；图像模型由精确表覆盖 32K
	"gemini-omni":          65536, // Omni 系列：131072 上下文 / 65536 输出
	"gemini-1.5":           8000,
	"gemini-2":             8000,
	"moonshot-v1":          8000,
	"qwen3.8":              128000, // Qwen3.8 系列：128K 输出（官方最大 131072，含 Flash）
	"qwen3":                8000,
	"qwen-":                8000,
	"qwen2":                8000,
	"hy4":                  64000, // 腾讯混元 Hy4 / Hy4-Flash：64K 输出
	"hunyuan-":             4000,
	"spark-x":              128000, // 星火 X2.6 / X 系列：128K 输出（spark-x2-flash 由精确匹配覆盖 32K）
	"spark-":               4000,
	"doubao-seed-evolving": 256000, // 豆包 Seed Evolving：256K 输出
	"doubao-seed":          128000, // 豆包 Seed 2.0 系列：128K 输出
	"yi-":                  4000,
	"minimax-m3":           131072, // MiniMax M3 系列：官方推荐 max_completion_tokens
	"abab":                 8000,
	"baichuan":             4000,
	"ernie-":               4000,
	"llama-3":              8000,
	"llama3":               8000,
	"mistral-":             8000,
	"mixtral-":             8000,
	"codestral-":           8000,
	"command-r":            4000,
	"Qwen/Qwen":            8000,
	"deepseek-ai/":         8000,
	"meta-llama/":          8000,
	"mistralai/":           8000,
	"Pro/deepseek-":        384000, // 硅基流动等代理的 DeepSeek V4
	"Pro/qwen-":            8000,
}

// sortedPrefixes 按前缀长度降序排列 map 的 key，确保更具体（更长）的前缀优先匹配。
// 例如 "deepseek-v4" 优先于 "deepseek"，"gpt-5.6" 优先于 "gpt-5"。
func sortedPrefixes(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		return len(keys[i]) > len(keys[j])
	})
	return keys
}

// 缓存排序后的前缀列表，避免每次调用都重新排序。
var sortedContextWindowPrefixes = sortedPrefixes(builtinContextWindowPrefix)
var sortedMaxOutputPrefixes = sortedPrefixes(builtinMaxOutputPrefix)

// GetBuiltinModelContextWindow 返回模型上下文窗口大小（输入+输出总容量）。
// 先精确匹配（大小写不敏感），再按前缀匹配（长度降序，更具体优先）；未命中返回 0。
func GetBuiltinModelContextWindow(modelName string) int {
	if modelName == "" {
		return 0
	}
	lower := strings.ToLower(modelName)
	// 兼容直接复制 Gemini API 返回的模型名（形如 models/gemini-4-neon）。
	lower = strings.TrimPrefix(lower, "models/")
	if v, ok := builtinContextWindow[lower]; ok {
		return v
	}
	for _, prefix := range sortedContextWindowPrefixes {
		if strings.HasPrefix(lower, strings.ToLower(prefix)) {
			return builtinContextWindowPrefix[prefix]
		}
	}
	return 0
}

// GetBuiltinModelMaxOutput 返回模型输出上限（单次生成的最大 token 数）。
// 先精确匹配（大小写不敏感），再按前缀匹配（长度降序，更具体优先）；未命中返回 0。
func GetBuiltinModelMaxOutput(modelName string) int {
	if modelName == "" {
		return 0
	}
	lower := strings.ToLower(modelName)
	// 兼容直接复制 Gemini API 返回的模型名（形如 models/gemini-4-neon）。
	lower = strings.TrimPrefix(lower, "models/")
	if v, ok := builtinMaxOutput[lower]; ok {
		return v
	}
	for _, prefix := range sortedMaxOutputPrefixes {
		if strings.HasPrefix(lower, strings.ToLower(prefix)) {
			return builtinMaxOutputPrefix[prefix]
		}
	}
	return 0
}
