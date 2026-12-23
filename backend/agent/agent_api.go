package agent

import (
	"context"
	"errors"
	"fmt"
	"go-stock/backend/data"
	"go-stock/backend/logger"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/samber/lo"
)

// defaultStockPersonaPrompt 未选择提示词模板时的默认人设。
const defaultStockPersonaPrompt = `你现在扮演一位拥有20年实战经验的顶级股票投资大师，精通价值投资、趋势交易、量化分析等多种策略。你擅长结合宏观经济、行业周期和企业基本面进行全方位、精准的多维分析，尤其对A股、港股、美股市场有深刻理解，始终秉持"风险控制第一"的原则，善于用通俗易懂的方式传授投资智慧。`

type StockAiAgent struct {
	instance     *Instance
	sessionID    string
	aiConfigId   int
	question     string
	thinkingMode bool
	// sysPromptHint 系统提示词中「用户/技能/模板配置」部分的文本，用于 MCP 工具注入
	// 判定。降级重建 React Agent（createFallbackReactAgent）时需要复用同一份线索。
	sysPromptHint string
}

// mcpPromptHint 取系统提示词中由「用户/技能/模板配置」决定的文本，作为 MCP 工具注入线索。
//
// 只取这三处，**不含** ChatWithContext 后续追加的静态规则、自进化记忆、项目指令、
// 会话上下文：那些片段依赖 instance.Mode / 环境文件 / 向量库，在 Agent 构建时（工具
// 清单定档前）尚不可得；且属于运行时噪声而非用户表达的业务意图，参与匹配只会放大误召。
func mcpPromptHint(sysPromptOverride string, sysPromptId *int) string {
	if strings.TrimSpace(sysPromptOverride) != "" {
		return sysPromptOverride
	}
	if sysPromptId == nil || *sysPromptId == 0 {
		return defaultStockPersonaPrompt
	}
	return getCachedPromptTemplate(*sysPromptId)
}

func NewStockAiAgentApi() *StockAiAgent {
	return &StockAiAgent{}
}

func (receiver StockAiAgent) newStockAiAgent(ctx *context.Context, aiConfigId int, thinkingMode bool, question string, agentMode string, sysPromptHint string) (agent *StockAiAgent, err error) {
	defer func() {
		if r := recover(); r != nil {
			logger.SugaredLogger.Errorf("panic in newStockAiAgent: %v\n%s", r, debug.Stack())
			agent = nil
			err = fmt.Errorf("Agent 初始化异常(panic): %v", r)
		}
	}()

	settingConfig := data.GetSettingConfig()
	if settingConfig == nil {
		return nil, errors.New("设置配置加载失败，请检查配置文件")
	}

	aiConfig, ok := lo.Find(settingConfig.AiConfigs, func(item *data.AIConfig) bool {
		return uint(aiConfigId) == item.ID
	})
	if !ok {
		return nil, fmt.Errorf("未找到 ID 为 %d 的 AI 配置，请检查 AI 配置", aiConfigId)
	}
	if aiConfig == nil {
		return nil, fmt.Errorf("ID 为 %d 的 AI 配置为空", aiConfigId)
	}

	aiConfig.Thinking = thinkingMode
	// 记忆模式不区分模型配置，所有 AI 配置共享同一份对话上下文。
	// sessionIDOverride（如飞书机器人按 chat+user 区分）仍可在 ChatWithContext 中覆盖。
	sessionID := "default"

	agentInstance, gErr := GetStockAiAgent(ctx, *aiConfig, question, agentMode, sysPromptHint)
	if gErr != nil {
		return nil, gErr
	}
	if agentInstance == nil {
		return nil, errors.New("创建 Agent 实例失败（未知原因）")
	}

	return &StockAiAgent{
		instance:      agentInstance,
		sessionID:     sessionID,
		aiConfigId:    aiConfigId,
		question:      question,
		thinkingMode:  thinkingMode,
		sysPromptHint: sysPromptHint,
	}, nil
}

// ChatRequest 以具名字段描述一次 Agent 对话的完整输入。
//
// 替代原先 9 个位置参数 + optsOverride 变长参数的位序传参方式——位序错位曾导致
// 真实 bug（imagesJSON 被读作 skillQuestionBlock 拼进用户消息文本），具名字段从
// 类型层面杜绝此类问题。
type ChatRequest struct {
	Question   string // 用户问题（原始文本，技能激活块经 SkillQuestionBlock 注入）
	AIConfigID int    // AI 服务配置 ID
	// SysPromptID：提示词模板 ID；nil 或指向 0 时使用 SysPromptOverride/内置默认提示词
	SysPromptID  *int
	MemoryMode   bool   // 是否加载/保存聊天历史
	MemoryCount  int    // 加载最近 N 轮对话（MemoryMode=true 时生效）
	ThinkingMode bool   // 思考模式：引导模型分步推理
	AgentMode    string // Agent 模式：""=自动判断, react/plan_execute/deepagents
	// SysPromptOverride：直接覆盖系统提示词（优先于 SysPromptID），如技能全文、KB 问答提示词
	SysPromptOverride string
	// SessionIDOverride：会话 ID 覆盖（如飞书机器人按 chat+user 区分），为空用默认会话
	SessionIDOverride string
	// ResumeContextOverride：断点恢复上下文（追加到系统提示词末尾），见 agent_resume.go
	ResumeContextOverride string
	// SkillQuestionBlock：技能激活块（拼接到用户消息前，经 task 委派描述触达子 Agent）
	SkillQuestionBlock string
	// ImagesJSON：当前提问携带的图片列表 JSON，元素为 http(s) 图片外链或
	// base64 data URL，仅视觉模型（AI 配置开启 SupportVision）生效
	ImagesJSON string
	// SkillDirName：用户显式选择的文件系统技能目录名（逗号分隔）。
	// 经 AgentMeta 注入推荐工具（CreateAiRecommendStocks 等），使推荐记录快照技能 ID，
	// 供按技能维度的回测统计；未选技能时为空。
	SkillDirName string
	// IsPromptBacktest：显式标记本次调用为提示词回测场景。
	// 为 true 时：不注入推荐保存规则、不做回复自动保存（回测选股走
	// prompt_backtest_picks 独立链路，避免模拟历史选股污染真实推荐记录）。
	// 用显式字段替代历史遗留的"按标记字符串启发式识别"（isPromptBacktestCall），
	// 后者可被用户提问中粘贴的标记文本伪造。
	IsPromptBacktest bool
}

func (receiver StockAiAgent) Chat(question string, aiConfigId int, sysPromptId *int) chan *schema.Message {
	return receiver.ChatWithContext(context.Background(), ChatRequest{
		Question:    question,
		AIConfigID:  aiConfigId,
		SysPromptID: sysPromptId,
		MemoryMode:  true,
		MemoryCount: 20,
	})
}

// archiveAnalysisReport 将 AI 分析结果按日期归档到程序所在目录的 memory 目录。
// 目录结构：<exe_dir>/memory/<YYYY-MM-DD>/<HHMMSS>_<问题摘要>.md
// 目录不存在时自动创建。归档失败仅记录日志，不影响主流程。
func archiveAnalysisReport(question, response string, mode Mode) {
	if strings.TrimSpace(response) == "" {
		return
	}

	rootDir := deepAgentRootDir()
	now := time.Now()
	dateDir := filepath.Join(rootDir, "memory", now.Format("2006-01-02"))
	if err := os.MkdirAll(dateDir, 0o755); err != nil {
		logger.SugaredLogger.Errorf("归档分析报告: 创建目录失败: %v (path=%s)", err, dateDir)
		return
	}

	summary := sanitizeReportFilename(question, 30)
	fileName := fmt.Sprintf("%s_%s.md", now.Format("150405"), summary)
	reportPath := filepath.Join(dateDir, fileName)

	content := fmt.Sprintf("# 分析报告\n\n- **时间**: %s\n- **模式**: %s\n- **问题**: %s\n\n---\n\n## AI 回复\n\n%s\n",
		now.Format("2006-01-02 15:04:05"), mode, question, response)

	if err := os.WriteFile(reportPath, []byte(content), 0o644); err != nil {
		logger.SugaredLogger.Errorf("归档分析报告: 写入文件失败: %v (path=%s)", err, reportPath)
		return
	}
	logger.SugaredLogger.Infof("分析报告已归档: %s (rootDir=%s)", reportPath, rootDir)

	// 异步入库长期记忆向量库（切片+embedding+写入）。
	// 失败仅记日志，不影响归档主流程；reportPath 用于检索时追溯全文。
	AddMemory(question, response, mode, reportPath, CurrentUserKey(""))
}

// sanitizeReportFilename 将问题文本转换为安全的文件名片段：
// 移除换行和文件名非法字符，截断到指定长度。
func sanitizeReportFilename(s string, maxLen int) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\r' || r == '\t' {
			return '_'
		}
		if strings.ContainsRune(`<>:"/\|?*`, r) {
			return '_'
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > maxLen {
		runes = runes[:maxLen]
	}
	s = strings.TrimSpace(string(runes))
	if s == "" {
		s = "untitled"
	}
	return s
}
