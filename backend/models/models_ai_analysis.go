package models

import (
	"encoding/json"
	"time"

	"gorm.io/gorm"
	"gorm.io/plugin/soft_delete"
)

// AI 与策略：AI 分析记录、推荐股、助手会话、提示词模板、回测、用户反馈。
//
// 拆分自 models.go：声明逐字保留，仅按业务切片归位。同包拆文件、不改包路径，
// 因此 87 个 import 方与 Wails 绑定里的类型全名都不受影响。

type AIResponseResult struct {
	gorm.Model
	ChatId    string                `json:"chatId"`
	ModelName string                `json:"modelName"`
	StockCode string                `json:"stockCode"`
	StockName string                `json:"stockName"`
	Question  string                `json:"question"`
	Content   string                `json:"content"`
	IsDel     soft_delete.DeletedAt `gorm:"softDelete:flag"`
}

func (receiver AIResponseResult) TableName() string {
	return "ai_response_result"
}

// AIResponseResultQuery 分页查询参数
type AIResponseResultQuery struct {
	Page      int    `form:"page" json:"page"`           // 页码
	PageSize  int    `form:"pageSize" json:"pageSize"`   // 每页大小
	ChatId    string `form:"chatId" json:"chatId"`       // 聊天ID筛选
	ModelName string `form:"modelName" json:"modelName"` // 模型名称筛选
	StockCode string `form:"stockCode" json:"stockCode"` // 股票代码筛选
	StockName string `form:"stockName" json:"stockName"` // 股票名称筛选
	Question  string `form:"question" json:"question"`   // 问题内容模糊搜索
	StartDate string `form:"startDate" json:"startDate"` // 开始日期
	EndDate   string `form:"endDate" json:"endDate"`     // 结束日期
}

// AIResponseResultPageResp 分页查询响应
type AIResponseResultPageResp struct {
	Code    int                      `json:"code"`
	Message string                   `json:"message"`
	Data    AIResponseResultPageData `json:"data"`
}

type AIResponseResultPageData struct {
	List       []AIResponseResult `json:"list"`
	Total      int64              `json:"total"`
	Page       int                `json:"page"`
	PageSize   int                `json:"pageSize"`
	TotalPages int                `json:"totalPages"`
}

type PromptTemplate struct {
	ID        int `gorm:"primarykey"`
	CreatedAt time.Time
	UpdatedAt time.Time
	Name      string `json:"name"`
	Content   string `json:"content"`
	Type      string `json:"type"`
	// Version 模板版本号：创建时为 1，内容每次变更自增，用于推荐/回测按提示词版本归因。
	Version int `json:"version" gorm:"default:1"`
}

func (p PromptTemplate) TableName() string {
	return "prompt_templates"
}

// PromptTemplateQuery 分页查询参数
type PromptTemplateQuery struct {
	Page     int    `form:"page" json:"page"`         // 页码
	PageSize int    `form:"pageSize" json:"pageSize"` // 每页大小
	Name     string `form:"name" json:"name"`         // 模板名称筛选
	Type     string `form:"type" json:"type"`         // 模板类型筛选
	Content  string `form:"content" json:"content"`   // 内容模糊搜索
}

// PromptTemplatePageResp 分页查询响应
type PromptTemplatePageResp struct {
	Code    int                    `json:"code"`
	Message string                 `json:"message"`
	Data    PromptTemplatePageData `json:"data"`
}

type PromptTemplatePageData struct {
	List       []PromptTemplate `json:"list"`
	Total      int64            `json:"total"`
	Page       int              `json:"page"`
	PageSize   int              `json:"pageSize"`
	TotalPages int              `json:"totalPages"`
}

type Prompt struct {
	ID      int    `json:"ID"`
	Name    string `json:"name"`
	Content string `json:"content"`
	Type    string `json:"type"`
}

// PromptSnapshotMaxLen 推荐记录提示词快照的最大保留字符数（按 rune）。
// 实测 system_prompt 约 11.4k 字符、user_prompt 约 8.1k 字符，全量快照是
// ai_recommend_stocks / ai_recommend_backtest 两表膨胀的主因（合计约 1.9GB）。
// 快照仅用于归因展示（前 30 字符标签）与模板反查兜底，完整正文可由
// sys_prompt_id / user_prompt_id 引用模板表追溯，故落库时截断瘦身。
const PromptSnapshotMaxLen = 64

// TruncatePromptSnapshot 截断提示词快照到 PromptSnapshotMaxLen（rune 安全）。
func TruncatePromptSnapshot(s string) string {
	r := []rune(s)
	if len(r) <= PromptSnapshotMaxLen {
		return s
	}
	return string(r[:PromptSnapshotMaxLen])
}

type AiRecommendStocks struct {
	gorm.Model `md:"-"`
	DataTime   *time.Time `json:"dataTime" gorm:"index;autoCreateTime" md:"推荐时间"`
	ModelName  string     `json:"modelName" md:"模型名称"`
	// 注意：SQLite 下 string 字段不要加 gorm size 标签。modernc 驱动对存量 text 列报告的
	// length 是 int64 最大值，与 size 冲突会让 GORM 每次启动反复重建整表（大表会卡数十秒）。
	ConfigName                  string  `json:"configName" gorm:"index;default:''" md:"AI配置名称(用户自定义)"`
	Rating                      string  `json:"rating" md:"评级"`
	StockCode                   string  `json:"stockCode" md:"股票代码"`
	StockName                   string  `json:"stockName" md:"股票名称"`
	BkCode                      string  `json:"bkCode" md:"行业/板块代码"`
	BkName                      string  `json:"bkName" md:"行业/板块名称"`
	StockPrice                  string  `json:"stockPrice" md:"推荐时股票价格"`
	StockCurrentPrice           string  `json:"stockCurrentPrice" md:"当前价格"`
	StockCurrentPriceTime       string  `json:"stockCurrentPriceTime" md:"当前价格时间"`
	StockClosePrice             string  `json:"stockClosePrice" md:"推荐时股票收盘价格"`
	StockPrePrice               string  `json:"stockPrePrice" md:"前一交易日股票价格"`
	RecommendReason             string  `json:"recommendReason" md:"推荐理由/驱动因素/逻辑"`
	RecommendBuyPrice           string  `json:"recommendBuyPrice" md:"ai建议买入价范围"`
	RecommendBuyPriceMin        float64 `json:"recommendBuyPriceMin" md:"ai建议最低买入价"`
	RecommendBuyPriceMax        float64 `json:"recommendBuyPriceMax" md:"ai建议最高买入价"`
	RecommendStopProfitPrice    string  `json:"recommendStopProfitPrice" md:"ai建议止盈价范围"`
	RecommendStopProfitPriceMin float64 `json:"recommendStopProfitPriceMin" md:"ai建议最低止盈价"`
	RecommendStopProfitPriceMax float64 `json:"recommendStopProfitPriceMax" md:"ai建议最高止盈价"`
	RecommendStopLossPrice      string  `json:"recommendStopLossPrice" md:"ai建议止损价"`
	RiskRemarks                 string  `json:"riskRemarks" md:"风险提示"`
	Remarks                     string  `json:"remarks" md:"备注"`
	SystemPrompt                string  `json:"systemPrompt" gorm:"type:text" md:"系统提示词"`
	UserPrompt                  string  `json:"userPrompt" gorm:"type:text" md:"用户提示词"`
	SysPromptId                 int     `json:"sysPromptId" gorm:"index;default:0" md:"系统提示词模板ID"`
	UserPromptId                int     `json:"userPromptId" gorm:"index;default:0" md:"用户提示词模板ID"`
	PromptHash                  string  `json:"promptHash" gorm:"index;default:''" md:"策略提示词哈希"`
	SysPromptVersion            int     `json:"sysPromptVersion" gorm:"default:0" md:"系统提示词模板版本号(0=内置/无模板)"`
	SkillId                     string  `json:"skillId" gorm:"index;default:''" md:"技能ID(目录名,逗号分隔)"`
	EnableAlert                 bool    `json:"enableAlert" gorm:"default:false" md:"开启预警"`
}

type AiRecommendStocksMdExport struct {
	DataTime                    string  `json:"dataTime"  md:"推荐时间"`
	ModelName                   string  `json:"modelName" md:"模型名称"`
	Rating                      string  `json:"rating" md:"评级"`
	StockCode                   string  `json:"stockCode" md:"股票代码"`
	StockName                   string  `json:"stockName" md:"股票名称"`
	BkCode                      string  `json:"bkCode" md:"行业/板块代码"`
	BkName                      string  `json:"bkName" md:"行业/板块名称"`
	StockPrice                  string  `json:"stockPrice" md:"推荐时股票价格"`
	StockCurrentPrice           string  `json:"stockCurrentPrice" md:"当前价格"`
	StockCurrentPriceTime       string  `json:"stockCurrentPriceTime" md:"当前价格时间"`
	StockClosePrice             string  `json:"stockClosePrice" md:"推荐时股票收盘价格"`
	StockPrePrice               string  `json:"stockPrePrice" md:"前一交易日股票价格"`
	RecommendReason             string  `json:"recommendReason" md:"推荐理由/驱动因素/逻辑"`
	RecommendBuyPrice           string  `json:"recommendBuyPrice" md:"ai建议买入价范围"`
	RecommendBuyPriceMin        float64 `json:"recommendBuyPriceMin" md:"ai建议最低买入价"`
	RecommendBuyPriceMax        float64 `json:"recommendBuyPriceMax" md:"ai建议最高买入价"`
	RecommendStopProfitPrice    string  `json:"recommendStopProfitPrice" md:"ai建议止盈价范围"`
	RecommendStopProfitPriceMin float64 `json:"recommendStopProfitPriceMin" md:"ai建议最低止盈价"`
	RecommendStopProfitPriceMax float64 `json:"recommendStopProfitPriceMax" md:"ai建议最高止盈价"`
	RecommendStopLossPrice      string  `json:"recommendStopLossPrice" md:"ai建议止损价"`
	RiskRemarks                 string  `json:"riskRemarks" md:"风险提示"`
	Remarks                     string  `json:"remarks" md:"备注"`
}

func (receiver AiRecommendStocks) TableName() string { return "ai_recommend_stocks" }

func (receiver AiRecommendStocks) ToMdExportStruct() AiRecommendStocksMdExport {
	return AiRecommendStocksMdExport{
		DataTime:                    receiver.DataTime.Format("2006-01-02 15:04:05"),
		ModelName:                   receiver.ModelName,
		Rating:                      receiver.Rating,
		StockCode:                   receiver.StockCode,
		StockName:                   receiver.StockName,
		BkCode:                      receiver.BkCode,
		BkName:                      receiver.BkName,
		StockPrice:                  receiver.StockPrice,
		StockCurrentPrice:           receiver.StockCurrentPrice,
		StockCurrentPriceTime:       receiver.StockCurrentPriceTime,
		StockClosePrice:             receiver.StockClosePrice,
		StockPrePrice:               receiver.StockPrePrice,
		RecommendReason:             receiver.RecommendReason,
		RecommendBuyPrice:           receiver.RecommendBuyPrice,
		RecommendBuyPriceMin:        receiver.RecommendBuyPriceMin,
		RecommendBuyPriceMax:        receiver.RecommendBuyPriceMax,
		RecommendStopProfitPrice:    receiver.RecommendStopProfitPrice,
		RecommendStopProfitPriceMin: receiver.RecommendStopProfitPriceMin,
		RecommendStopProfitPriceMax: receiver.RecommendStopProfitPriceMax,
		RecommendStopLossPrice:      receiver.RecommendStopLossPrice,
		RiskRemarks:                 receiver.RiskRemarks,
		Remarks:                     receiver.Remarks,
	}

}

type AiRecommendStocksQuery struct {
	Page        int    `form:"page" json:"page"`               // 页码
	PageSize    int    `form:"pageSize" json:"pageSize"`       // 每页大小
	ModelName   string `form:"modelName" json:"modelName"`     // 模型名称筛选
	StockCode   string `form:"stockCode" json:"stockCode"`     // 股票代码筛选
	StockName   string `form:"stockName" json:"stockName"`     // 股票名称筛选
	BkCode      string `form:"bkCode" json:"bkCode"`           // 板块代码筛选
	BkName      string `form:"bkName" json:"bkName"`           // 板块名称筛选
	StartDate   string `form:"startDate" json:"startDate"`     // 开始日期
	EndDate     string `form:"endDate" json:"endDate"`         // 结束日期
	EnableAlert *bool  `form:"enableAlert" json:"enableAlert"` // 预警状态筛选
}

type AiRecommendStocksPageResp struct {
	Code    int                       `json:"code"`
	Message string                    `json:"message"`
	Data    AiRecommendStocksPageData `json:"data"`
}

type AiRecommendStocksPageData struct {
	List       []AiRecommendStocks `json:"list"`
	Total      int64               `json:"total"`
	Page       int                 `json:"page"`
	PageSize   int                 `json:"pageSize"`
	TotalPages int                 `json:"totalPages"`
}

// AiRecommendStocksTodayStat 单只股票的当日推荐汇总（同一天多次推荐只保留最新一次的评级与价位）
type AiRecommendStocksTodayStat struct {
	StockCode                   string   `json:"stockCode" md:"股票代码"`
	StockName                   string   `json:"stockName" md:"股票名称"`
	BkName                      string   `json:"bkName" md:"行业/板块名称"`
	Count                       int      `json:"count" md:"当日推荐次数"`
	Rating                      string   `json:"rating" md:"最近一次评级"`
	RecommendBuyPrice           string   `json:"recommendBuyPrice" md:"ai建议买入价范围"`
	RecommendBuyPriceMin        float64  `json:"recommendBuyPriceMin" md:"ai建议最低买入价"`
	RecommendBuyPriceMax        float64  `json:"recommendBuyPriceMax" md:"ai建议最高买入价"`
	RecommendStopProfitPrice    string   `json:"recommendStopProfitPrice" md:"ai建议止盈价/目标价范围"`
	RecommendStopProfitPriceMin float64  `json:"recommendStopProfitPriceMin" md:"ai建议最低止盈价"`
	RecommendStopProfitPriceMax float64  `json:"recommendStopProfitPriceMax" md:"ai建议最高止盈价"`
	RecommendStopLossPrice      string   `json:"recommendStopLossPrice" md:"ai建议止损价"`
	StockPrice                  string   `json:"stockPrice" md:"最近一次推荐时价格"`
	StockCurrentPrice           string   `json:"stockCurrentPrice" md:"当前价格"`
	StockPrePrice               string   `json:"stockPrePrice" md:"前一交易日价格"`
	StockCurrentPriceTime       string   `json:"stockCurrentPriceTime" md:"当前价格时间"`
	FirstTime                   string   `json:"firstTime" md:"当日首次推荐时间"`
	LastTime                    string   `json:"lastTime" md:"当日最近推荐时间"`
	ModelNames                  []string `json:"modelNames" md:"推荐过的模型"`
}

// AiRecommendStocksTodayStatsData 当日推荐统计汇总
type AiRecommendStocksTodayStatsData struct {
	Date       string                       `json:"date" md:"统计日期"`
	StockCount int                          `json:"stockCount" md:"推荐股票数"`
	TotalCount int                          `json:"totalCount" md:"推荐总次数"`
	ModelCount int                          `json:"modelCount" md:"推荐模型数"`
	Items      []AiRecommendStocksTodayStat `json:"items" md:"个股推荐统计"`
}

// AiAssistantSession 悬浮 AI 助手会话表，保存最近一次对话
type AiAssistantSession struct {
	ID        uint      `json:"id" gorm:"primarykey"`
	SessionId string    `json:"sessionId" gorm:"index;size:64"` // 会话ID，时间戳格式
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
	Title     string    `json:"title" gorm:"size:128"`     // 用户自定义标题；为空时前端/列表接口回退为正文派生标题
	Pinned    bool      `json:"pinned"`                    // 置顶标记：置顶会话在列表中排在最前
	Messages  string    `json:"messages" gorm:"type:text"` // JSON 数组，每项 { role, content, reasoning, time, modelName }
}

func (AiAssistantSession) TableName() string {
	return "ai_assistant_sessions"
}

// AiAssistantMessage 单条消息，供前后端 JSON 序列化
type AiAssistantMessage struct {
	Role         string          `json:"role"`
	Content      string          `json:"content"`
	Reasoning    string          `json:"reasoning"`
	Images       []string        `json:"images,omitempty"`    // 用户消息携带的图片（base64 data URL 或 http(s) 图片链接），仅视觉模型使用
	Time         string          `json:"time"`                // 消息时间，格式如 "2006-01-02 15:04:05"
	ModelName    string          `json:"modelName,omitempty"` // 助手回复所用模型展示名（如配置名称 + 模型名）
	ToolCalls    json.RawMessage `json:"toolCalls,omitempty"`
	ToolResults  json.RawMessage `json:"toolResults,omitempty"`
	Timeline     json.RawMessage `json:"timeline,omitempty"`     // 前端按时间序存储的正文/工具块
	Steps        []string        `json:"steps,omitempty"`        // 执行步骤（Agent 模式下逐步生成的步骤文本）
	JsonMarkdown string          `json:"jsonMarkdown,omitempty"` // 从 AI 输出中提取的 JSON 分析报告 Markdown
}

// AiAssistantSessionResp 会话查询响应
type AiAssistantSessionResp struct {
	Messages  []AiAssistantMessage `json:"messages"`
	SessionId string               `json:"sessionId"`
}

// AiAssistantSessionMeta 会话元信息（不含完整消息），供前端会话列表展示。
type AiAssistantSessionMeta struct {
	SessionId string `json:"sessionId"`
	Title     string `json:"title"`
	UpdatedAt string `json:"updatedAt"`
	Pinned    bool   `json:"pinned"`
}

type CustomStrategy struct {
	ID          uint      `json:"id" gorm:"primarykey"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
	Name        string    `json:"name" gorm:"size:255;not null"`
	Query       string    `json:"query" gorm:"type:text;not null"`
	Description string    `json:"description" gorm:"size:500"`
	SortOrder   int       `json:"sortOrder" gorm:"default:0"`
}

func (CustomStrategy) TableName() string {
	return "custom_strategies"
}

type CustomStrategyQuery struct {
	Page     int    `json:"page"`
	PageSize int    `json:"pageSize"`
	Name     string `json:"name"`
}

type CustomStrategyPageData struct {
	List       []CustomStrategy `json:"list"`
	Total      int64            `json:"total"`
	Page       int              `json:"page"`
	PageSize   int              `json:"pageSize"`
	TotalPages int              `json:"totalPages"`
}

// PromptBacktestTask 提示词模板主动回测任务（阶段二：批量重放历史交易日对比模板）
type PromptBacktestTask struct {
	ID               uint      `json:"id" gorm:"primarykey;autoIncrement"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt"`
	Name             string    `json:"name" gorm:"size:200"`                        // 任务名
	TemplateIds      string    `json:"templateIds" gorm:"size:500"`                 // 参与对比的模板 ID，逗号分隔
	AiConfigId       int       `json:"aiConfigId"`                                  // 0=第一个 AI 配置
	StartDate        string    `json:"startDate" gorm:"size:10"`                    // yyyy-MM-dd
	EndDate          string    `json:"endDate" gorm:"size:10"`                      // yyyy-MM-dd
	PeriodDays       int       `json:"periodDays"`                                  // 持有周期（交易日）
	TopN             int       `json:"topN"`                                        // 每日选股数上限
	RepeatRuns       int       `json:"repeatRuns"`                                  // 每模板每日重复调用次数（≥2 用于稳定性 Jaccard）
	SampleEveryNDays int       `json:"sampleEveryNDays"`                            // 采样密度：每隔 N 个交易日取 1 天（1=每天）
	Status           string    `json:"status" gorm:"size:20;index;default:pending"` // pending/running/done/failed
	Progress         int       `json:"progress"`                                    // 0-100
	ProgressMsg      string    `json:"progressMsg" gorm:"size:500"`
	ErrorMessage     string    `json:"errorMessage" gorm:"size:1000"`
	TotalCalls       int       `json:"totalCalls"` // 计划 AI 调用次数（模板数×采样日数×重复次数）
	DoneCalls        int       `json:"doneCalls"`  // 已完成 AI 调用次数
	DurationMs       int64     `json:"durationMs"`
}

func (PromptBacktestTask) TableName() string {
	return "prompt_backtest_tasks"
}

// PromptBacktestPick 提示词模板回测选股记录（AI 每次调用解析出的选股 + 后 N 日实际收益）
type PromptBacktestPick struct {
	ID             uint      `json:"id" gorm:"primarykey;autoIncrement"`
	CreatedAt      time.Time `json:"createdAt"`
	TaskId         uint      `json:"taskId" gorm:"index"`
	TemplateId     int       `json:"templateId" gorm:"index"`
	RunIndex       int       `json:"runIndex"`                       // 第几次重复调用（1 起，同日多跑对比 Jaccard 稳定性）
	TradeDate      string    `json:"tradeDate" gorm:"size:10;index"` // 选股依据的交易日
	StockCode      string    `json:"stockCode" gorm:"size:20"`
	StockName      string    `json:"stockName" gorm:"size:50"`
	Rating         string    `json:"rating" gorm:"size:50"`
	Reason         string    `json:"reason" gorm:"type:text"`
	RawOutput      string    `json:"rawOutput" gorm:"type:text"` // 该次调用原始输出（排障用，取首 2000 字符）
	RecommendPrice float64   `json:"recommendPrice"`             // T+1 开盘买入价
	EndPrice       float64   `json:"endPrice"`                   // 卖出日收盘价（选股日后第 N 个交易日收盘）
	ReturnPct      float64   `json:"returnPct"`                  // 区间收益率（%）
	BenchmarkPct   float64   `json:"benchmarkPct"`               // 沪深300 同期收益率（%）
	ExcessPct      float64   `json:"excessPct"`                  // 超额收益（%）
}

func (PromptBacktestPick) TableName() string {
	return "prompt_backtest_picks"
}

// AgentFeedback 用户对 Agent 单次回答的显式反馈（👍/👎）。
// 用于驱动"懂用户"的双向学习：正向反馈沉淀用户认可的分析风格，负向反馈用于纠偏。
// UserKey 为用户标识（当前无账号体系，用 machineID+sessionID 组合），见方案文档 6.1。
type AgentFeedback struct {
	gorm.Model
	UserKey    string    `json:"userKey" gorm:"index;size:64"`   // 用户标识
	SessionID  string    `json:"sessionId" gorm:"index;size:64"` // 会话标识
	Question   string    `json:"question" gorm:"type:text"`      // 触发反馈的问题
	Response   string    `json:"response" gorm:"type:text"`      // 被评价的回复
	Rating     int       `json:"rating"`                         // 1=有用/up，-1=没用/down
	Reason     string    `json:"reason" gorm:"type:text"`        // 可选：为什么
	Mode       string    `json:"mode"`                           // react/plan_execute/deepagents
	FeedbackAt time.Time `json:"feedbackAt"`                     // 反馈时间
	Processed  bool      `json:"processed" gorm:"default:false"` // 是否已并入画像
}

func (AgentFeedback) TableName() string { return "agent_feedback" }

// AiRecommendBacktest AI 推荐效果回测结果（P3）。
// 记录某条 AI 推荐在推荐后 N 日的实际表现，与基准对比，用于评估"判断质量"。
// AiRecommendBacktest 的 string 字段一律不写 gorm:"size:N"：
// SQLite 的 text 列本身不限长度，modernc 驱动对存量表报告 length=int64max，
// 与 size:N 不符会让 GORM 每次启动都判定"需改列"→ 反复 DROP/CREATE 整表并重建索引。
// 该表含完整 prompt 快照、体积达 1.3G/9 万行，实测会把 db.Init 从毫秒级拖到约 2 分钟。
type AiRecommendBacktest struct {
	gorm.Model
	RecommendID      uint      `json:"recommendId" gorm:"index"` // 关联 ai_recommend_stocks.id
	StockCode        string    `json:"stockCode" gorm:"index"`
	StockName        string    `json:"stockName"`
	Rating           string    `json:"rating"`                              // 推荐时的评级（买入/增持/...）
	PeriodDays       int       `json:"periodDays"`                          // 回测周期（天）
	RecommendTime    time.Time `json:"recommendTime"`                       // 推荐时间
	RecommendPrice   float64   `json:"recommendPrice"`                      // 推荐时价格
	EndPrice         float64   `json:"endPrice"`                            // 周期末价格
	ReturnPct        float64   `json:"returnPct"`                           // 个股收益率（%）
	BenchmarkPct     float64   `json:"benchmarkPct"`                        // 基准收益率（%）
	ExcessPct        float64   `json:"excessPct"`                           // 超额收益（%）
	Outcome          string    `json:"outcome"`                             // win/lose/flat（相对基准）
	ModelName        string    `json:"modelName" gorm:"index"`              // 生成推荐的模型名称（快照，真实模型名）
	ConfigName       string    `json:"configName" gorm:"index;default:''"`  // AI 配置名称快照（用户自定义，如"四维共振策略"）
	SystemPrompt     string    `json:"systemPrompt" gorm:"type:text"`       // 系统提示词快照
	UserPrompt       string    `json:"userPrompt" gorm:"type:text"`         // 用户提示词快照
	SysPromptId      int       `json:"sysPromptId" gorm:"index;default:0"`  // 系统提示词模板 ID（0=非模板/内置提示词）
	UserPromptId     int       `json:"userPromptId" gorm:"index;default:0"` // 用户提示词模板 ID（0=非模板/自定义提问）
	PromptHash       string    `json:"promptHash" gorm:"index;default:''"`  // 策略提示词哈希快照（用于提示词维度归因）
	SysPromptVersion int       `json:"sysPromptVersion" gorm:"default:0"`   // 系统提示词模板版本号快照（0=内置/无模板）
	SkillId          string    `json:"skillId" gorm:"index;default:''"`     // 技能 ID 快照（目录名，逗号分隔；空=未使用技能）
	// BuyPremiumPct 建议买入价中值相对推荐日收盘的折溢价（%）：负=折价（低于现价），正=溢价（追高）。
	BuyPremiumPct float64 `json:"buyPremiumPct"`
	// AdjReturnPct 同日横截面调整后收益（%）：个股收益 − 同一(推荐日,持有期)推荐集合的平均收益，
	// 用于剔除当日普涨/普跌等环境因素，避免把环境变化误读为提示词效果。
	AdjReturnPct float64 `json:"adjReturnPct" gorm:"column:adj_return_pct"`
}

func (AiRecommendBacktest) TableName() string { return "ai_recommend_backtest" }
