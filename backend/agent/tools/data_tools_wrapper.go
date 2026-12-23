package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
	"github.com/duke-git/lancet/v2/convertor"
	"github.com/tidwall/gjson"
	toolsapi "go-stock/backend/data/tools"
	"go-stock/backend/logger"
	"go-stock/backend/models"
)

// MaybeVectorizeStockBasicInfoFn 由 agent 包注入，用于在调用 GetStockOrgBasicInfo 工具后
// 自动将基础资料向量化到"A股基础数据"知识库。为 nil 时跳过（避免 tools→agent 循环依赖）。
// 保留以兼容旧调用方；新调用方应使用 MaybeVectorizeStockDataFn。
var MaybeVectorizeStockBasicInfoFn func(stockCode, content string)

// MaybeVectorizeStockDataFn 由 agent 包注入，用于将多种"不经常变化"的 F10 数据
// （公司基础资料、季度财务、机构预测明细/汇总、户均持股趋势等）自动向量化到"A股基础数据"
// 知识库。所有数据类型共用同一 KB，通过 sourceKey 前缀区分类型并按 sourceKey 去重。
//   - sourceKey: 全局唯一的去重标记，建议格式 "<typePrefix>:<normalizedStockCode>"
//   - content: 文档内容（Markdown）
//   - dataType: 数据类型描述，写入 metadata 的 type 字段
//
// 为 nil 时跳过（避免 tools→agent 循环依赖）。
var MaybeVectorizeStockDataFn func(sourceKey, content, dataType string)

// normalizeStockCodeForVector 归一化股票代码（去除 .SH/.SZ/.BJ 后缀与 sh/sz/bj 前缀，转大写）。
// 逻辑与 agent.normalizeStockCodeForKB 保持一致；因 tools 包不能 import agent，故在此重复实现。
func normalizeStockCodeForVector(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return ""
	}
	upper := strings.ToUpper(code)
	for _, suffix := range []string{".SH", ".SZ", ".BJ"} {
		upper = strings.TrimSuffix(upper, suffix)
	}
	for _, prefix := range []string{"SH", "SZ", "BJ"} {
		upper = strings.TrimPrefix(upper, prefix)
	}
	return upper
}

// AgentMeta 封装一次 Agent 会话的元信息，用于在工具调用时注入实际使用的模型名与提示词。
// 通过 context.WithValue 传递，由 agent 层在 ChatWithContext 中注入，工具 InvokableRun 中提取。
type AgentMeta struct {
	ModelName    string
	ConfigName   string // 用户自定义 AI 配置名（如"四维共振策略"），与真实模型名分开统计
	SystemPrompt string
	UserPrompt   string
	SysPromptId  int // 系统提示词模板 ID（0=内置默认提示词），供推荐记录快照回测分组
	// UserPromptId 用户提示词模板 ID（0=自定义提问），按提问内容与用户模板前缀匹配推断
	UserPromptId int
	// SysPromptVersion 系统提示词模板版本号（0=内置/无模板）
	SysPromptVersion int
	// SysPromptHash 策略提示词（模板内容/override/默认人格）的稳定哈希，供提示词维度归因
	SysPromptHash string
	SkillId       string // 用户显式选择的技能目录名（逗号分隔；空=未使用技能），供推荐记录快照按技能回测分组
	// IsPromptBacktest：显式标记本次调用为提示词回测场景（由 ChatRequest 透传），
	// 替代按标记字符串启发式识别，消除提问文本伪造面。
	IsPromptBacktest bool
}

type agentMetaCtxKey struct{}

// WithAgentMeta 将 AgentMeta 注入 context，返回新的 context。
func WithAgentMeta(ctx context.Context, meta AgentMeta) context.Context {
	return context.WithValue(ctx, agentMetaCtxKey{}, meta)
}

// AgentMetaFromCtx 从 context 提取 AgentMeta，第二个返回值表示是否存在。
func AgentMetaFromCtx(ctx context.Context) (AgentMeta, bool) {
	meta, ok := ctx.Value(agentMetaCtxKey{}).(AgentMeta)
	return meta, ok
}

// recommendSavedFlag 本轮是否已通过推荐工具保存过推荐记录。
// context.WithValue 存指针使其可变：工具 InvokableRun 置位，agent 收尾处读取。
type recommendSavedFlag struct {
	v atomic.Bool
}

type recommendSavedCtxKey struct{}

// WithRecommendSavedTracker 注入本轮推荐保存跟踪器（每轮 ChatWithContext 调用一次）。
func WithRecommendSavedTracker(ctx context.Context) context.Context {
	return context.WithValue(ctx, recommendSavedCtxKey{}, &recommendSavedFlag{})
}

// MarkRecommendSaved 标记本轮已通过推荐工具保存推荐记录；未注入跟踪器时为空操作。
func MarkRecommendSaved(ctx context.Context) {
	if f, ok := ctx.Value(recommendSavedCtxKey{}).(*recommendSavedFlag); ok {
		f.v.Store(true)
	}
}

// RecommendSavedThisTurn 本轮是否已通过推荐工具保存过推荐记录。
func RecommendSavedThisTurn(ctx context.Context) bool {
	f, ok := ctx.Value(recommendSavedCtxKey{}).(*recommendSavedFlag)
	return ok && f.v.Load()
}

type DataToolWrapper struct {
	name        string
	description string
	params      map[string]*schema.ParameterInfo
	handler     func(args string) (string, error)

	// ToolInfo 构建一次后复用：ParamsOneOf 由固定 params 派生，内容不变；
	// 每个问题 FilterToolsByGroups/estimateToolsTokens/eino 组链都会调 Info，
	// 缓存后避免重复构建 schema。ToolInfo 在上游（eino）按只读使用。
	infoOnce   sync.Once
	cachedInfo *schema.ToolInfo
}

func NewDataToolWrapper(name, description string, params map[string]*schema.ParameterInfo, handler func(args string) (string, error)) *DataToolWrapper {
	return &DataToolWrapper{
		name:        name,
		description: description,
		params:      params,
		handler:     handler,
	}
}

func (t *DataToolWrapper) Info(ctx context.Context) (*schema.ToolInfo, error) {
	// 保持工具描述与参数描述完整原样返回，不做精简裁剪（保留原始语义供模型选择工具）。
	t.infoOnce.Do(func() {
		t.cachedInfo = &schema.ToolInfo{
			Name:        t.name,
			Desc:        t.description,
			ParamsOneOf: schema.NewParamsOneOfByParams(t.params),
		}
	})
	return t.cachedInfo, nil
}

func (t *DataToolWrapper) InvokableRun(ctx context.Context, argumentsInJSON string, opts ...tool.Option) (string, error) {
	logger.SugaredLogger.Infof("Tool %s called with args: %s", t.name, argumentsInJSON)
	if t.name == "GetWorldBankIndicator" || t.name == "GetTreasuryExchangeRates" {
		if meta, ok := AgentMetaFromCtx(ctx); ok && meta.IsPromptBacktest {
			return "", fmt.Errorf("%s 不支持历史时点查询，不能用于提示词回测", t.name)
		}
	}
	if t.name == "SearchYahooStockNews" || t.name == "GetBloombergMarketNews" {
		if meta, ok := AgentMetaFromCtx(ctx); ok && meta.IsPromptBacktest {
			return "", fmt.Errorf("%s 不支持历史时点查询，不能用于提示词回测", t.name)
		}
	}
	// 对股票推荐工具，用实际模型名覆盖并注入系统/用户提示词
	if t.name == "CreateAiRecommendStocks" || t.name == "BatchCreateAiRecommendStocks" {
		// 标记本轮已通过工具保存推荐记录：收尾的回复自动保存据此跳过，避免重复入库
		MarkRecommendSaved(ctx)
		if meta, ok := AgentMetaFromCtx(ctx); ok {
			if injected := injectRecommendMeta(t.name, argumentsInJSON, meta); injected != "" {
				argumentsInJSON = injected
			}
		}
	}
	// 缓存命中检查（写操作/未配置 TTL 的工具跳过）
	if cached, ok := getCachedToolResult(t.name, argumentsInJSON); ok {
		logger.SugaredLogger.Infof("Tool %s cache hit, args=%s", t.name, argumentsInJSON)
		return cached, nil
	}
	result, err := t.handler(argumentsInJSON)
	if err == nil {
		setCachedToolResult(t.name, argumentsInJSON, result)
	}
	return result, err
}

// injectRecommendMeta 将实际模型名与系统/用户提示词注入到推荐工具的 args JSON 中，返回新的 JSON 字符串。
// 单条工具（CreateAiRecommendStocks）：args 为单个 AiRecommendStocks 对象。
// 批量工具（BatchCreateAiRecommendStocks）：args 为 {"stocks": [...]} 结构。
// 反序列化失败时返回空字符串，调用方会保留原始 args。
func injectRecommendMeta(toolName, argsJSON string, meta AgentMeta) string {
	apply := func(rec *models.AiRecommendStocks) {
		rec.ModelName = meta.ModelName
		rec.ConfigName = meta.ConfigName
		rec.SystemPrompt = models.TruncatePromptSnapshot(meta.SystemPrompt)
		rec.UserPrompt = models.TruncatePromptSnapshot(meta.UserPrompt)
		rec.SysPromptId = meta.SysPromptId
		rec.UserPromptId = meta.UserPromptId
		rec.PromptHash = meta.SysPromptHash
		rec.SysPromptVersion = meta.SysPromptVersion
		rec.SkillId = meta.SkillId
	}

	if toolName == "BatchCreateAiRecommendStocks" {
		stocks := gjson.Get(argsJSON, "stocks").String()
		var recommends []*models.AiRecommendStocks
		if err := json.Unmarshal([]byte(stocks), &recommends); err != nil {
			logger.SugaredLogger.Errorf("injectRecommendMeta unmarshal stocks failed: %s", err.Error())
			return ""
		}
		for _, r := range recommends {
			if r != nil {
				apply(r)
			}
		}
		bytes, err := json.Marshal(recommends)
		if err != nil {
			logger.SugaredLogger.Errorf("injectRecommendMeta marshal stocks failed: %s", err.Error())
			return ""
		}
		return `{"stocks":` + string(bytes) + `}`
	}

	// 默认按单条处理
	var recommend models.AiRecommendStocks
	if err := json.Unmarshal([]byte(argsJSON), &recommend); err != nil {
		logger.SugaredLogger.Errorf("injectRecommendMeta unmarshal failed: %s", err.Error())
		return ""
	}
	apply(&recommend)
	bytes, err := json.Marshal(recommend)
	if err != nil {
		logger.SugaredLogger.Errorf("injectRecommendMeta marshal failed: %s", err.Error())
		return ""
	}
	return string(bytes)
}

func thsResultToMarkdown(res map[string]any, title string) string {
	if convertor.ToString(res["code"]) != "100" {
		return "无符合条件的数据"
	}

	resData, ok := res["data"].(map[string]any)
	if !ok {
		return "无符合条件的数据"
	}
	result, ok := resData["result"].(map[string]any)
	if !ok {
		return "无符合条件的数据"
	}

	dataList, ok := result["dataList"].([]any)
	if !ok {
		return "无符合条件的数据"
	}
	columns, ok := result["columns"].([]any)
	if !ok {
		return "无符合条件的数据"
	}

	headers := map[string]string{}
	for _, v := range columns {
		d := v.(map[string]any)
		colTitle := convertor.ToString(d["title"])
		if dm := convertor.ToString(d["dateMsg"]); dm != "" {
			colTitle += "[" + dm + "]"
		}
		if u := convertor.ToString(d["unit"]); u != "" {
			colTitle += "(" + u + ")"
		}
		headers[d["key"].(string)] = colTitle
	}

	table := &[]map[string]any{}
	for _, v := range dataList {
		d := v.(map[string]any)
		row := map[string]any{}
		for key, colTitle := range headers {
			row[colTitle] = convertor.ToString(d[key])
		}
		*table = append(*table, row)
	}

	jsonData, _ := json.Marshal(*table)
	markdownTable, _ := JSONToMarkdownTable(jsonData)
	return "\r\n### " + title + "：\r\n" + markdownTable + "\r\n"
}

func GetAllDataTools() []tool.BaseTool {
	var tools []tool.BaseTool

	tools = append(tools, getPublicMacroTools()...)
	tools = append(tools, getYahooFinanceTools()...)
	tools = append(tools, getBloombergNewsTools()...)

	// 币润（bi.run）快讯：免密钥公开资讯接口，标准版与定制版均可用（资讯类，不属于合约交易功能）
	tools = append(tools, GetBiRunTools()...)

	// 定制版本（-tags custom）不包含 OKX/合约相关功能：跳过币安/Bitget 合约与 OKX 交易工具注册
	if !CustomBuild {
		// 币安 USDT-M 永续合约（加密资产）：与 OpenAI 直连同名工具复用 data 层纯函数
		tools = append(tools, GetBinanceFuturesTools()...)

		// Bitget 美股永续合约（RWA）：与 OpenAI 直连同名工具复用 data 层 Markdown 函数
		tools = append(tools, GetBitgetFuturesTools()...)

		// OKX（欧易）交易：账户/持仓/订单 + 下单/撤单，需在设置页配置凭证
		tools = append(tools, GetOKXTools()...)

		// 币安（Binance USDT-M 合约）交易：账户/持仓/订单 + 下单/撤单，需在设置页配置凭证
		tools = append(tools, GetBinanceTools()...)
	}

	// 各注入组的工具定义按业务域分别放在 data_tools_*.go 中；
	// 调用顺序沿用拆分前各组的首次出现顺序，尽量保持工具注册顺序稳定。
	tools = append(tools, getScreeningTools()...)
	tools = append(tools, getNewsResearchTools()...)
	tools = append(tools, getMoneyFlowTools()...)
	tools = append(tools, getStockAnalysisTools()...)
	tools = append(tools, getMarketTools()...)
	tools = append(tools, getBaseTools()...)
	tools = append(tools, getAIAnalysisTools()...)
	tools = append(tools, getOperationsTools()...)
	tools = append(tools, getF10Tools()...)

	// MarkdownToImage - 将 markdown 渲染为 PNG 图片并保存到本地（提取自飞书机器人图片回复链路）
	tools = append(tools, newMarkdownToImageTool())

	// QueryTdxUnusualEvents - 通达信主力异动事件多维度查询（本地落库数据，含北交所）
	tools = append(tools, newTdxUnusualQueryTool())

	// 通达信异动统计分析工具集：市场脉搏/活跃股排行/今日首次异动/类型领先股/个股异动画像
	tools = append(tools,
		newTdxUnusualMarketPulseTool(),
		newTdxUnusualHotStocksTool(),
		newTdxUnusualNewActiveTool(),
		newTdxUnusualTypeLeadersTool(),
		newTdxUnusualStockProfileTool(),
	)

	// 根据 API Key 配置过滤工具，未配置对应 Key 的工具不注册
	filtered := make([]tool.BaseTool, 0, len(tools))
	for _, t := range tools {
		if wrapper, ok := t.(*DataToolWrapper); ok {
			if !toolsapi.IsToolKeyConfigured(wrapper.name) {
				continue
			}
		}
		filtered = append(filtered, t)
	}
	return filtered
}
