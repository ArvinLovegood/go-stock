package agent

import (
	"context"
	"go-stock/backend/data"
	"go-stock/backend/db"
	"go-stock/backend/logger"
	"os"
	"strings"
	"testing"

	"github.com/cloudwego/eino/adk"
	"github.com/cloudwego/eino/schema"
	"github.com/duke-git/lancet/v2/fileutil"
)

func TestGetStockAiAgent(t *testing.T) {
	if os.Getenv("GO_STOCK_RUN_LIVE_AGENT_TESTS") != "1" {
		t.Skip("live Agent test disabled; set GO_STOCK_RUN_LIVE_AGENT_TESTS=1 to enable")
	}
	ctx := context.Background()
	db.Init("../../data/stock.db")
	config := data.GetSettingConfig()
	agentInstance, err := GetStockAiAgent(&ctx, *config.AiConfigs[0], "分析当前市场情绪和热点", "", "")
	if err != nil {
		t.Fatalf("GetStockAiAgent failed: %v", err)
	}
	if agentInstance == nil {
		t.Fatal("agent instance is nil")
	}

	t.Logf("Agent mode: %s", agentInstance.Mode)

	switch agentInstance.Mode {
	case PlanExecute:
		runner := adk.NewRunner(ctx, adk.RunnerConfig{
			Agent: agentInstance.AdkAgent,
		})
		messages := []*schema.Message{
			{Role: schema.System, Content: config.Settings.Prompt + ""},
			{Role: schema.User, Content: "结合以上提供的宏观经济数据/市场指数行情/国内外市场资讯/电报/会议/事件/投资者关注的问题，\n结合宏观经济，事件驱动，政策支持，投资者关注的问题，分析当前市场情绪和热点 找出有潜力/优质的板块/行业/概念/标的/主题，\n多因子深度分析计算上涨或下跌的逻辑和概率，\n最后按风险和投资周期给出具体推荐标的操作建议"},
		}
		iter := runner.Run(ctx, messages)
		md := strings.Builder{}
		for {
			event, ok := iter.Next()
			if !ok {
				break
			}
			if event == nil || event.Err != nil {
				continue
			}
			if event.Output != nil && event.Output.MessageOutput != nil {
				mv := event.Output.MessageOutput
				if mv.Message != nil {
					if mv.Message.ReasoningContent != "" {
						md.WriteString(mv.Message.ReasoningContent)
					}
					if mv.Message.Content != "" {
						md.WriteString(mv.Message.Content)
					}
				}
			}
		}
		logger.SugaredLogger.Info(md.String())

	default:
		md := strings.Builder{}
		ch := NewStockAiAgentApi().Chat("分析一下立讯精密", 2, nil)
		for message := range ch {
			logger.SugaredLogger.Infof("res:%s", message.String())
			md.WriteString(message.String())
		}
		logger.SugaredLogger.Info(md.String())
	}
}

func TestClassifyComplexity(t *testing.T) {
	tests := []struct {
		question string
		expected Mode
	}{
		{"今天茅台股价多少", React},
		{"查询一下平安银行的代码", React},
		{"全面分析贵州茅台的投资价值", PlanExecute},
		{"综合分析当前市场热点和投资机会", PlanExecute},
		{"帮我查一下今天大盘行情", React},
		{"深度分析新能源汽车产业链投资机会，包括上游锂矿、中游电池、下游整车的竞争格局和投资建议", PlanExecute},
		// DeepAgents 自动升级：显式深度研究/多步/报告产出信号
		{"深度研究宁德时代、比亚迪和阳光电源的竞争格局，并写一份对比研究报告", DeepAgents},
		{"分步执行：先筛选低估值蓝筹，再分析主力资金流向，最后生成投资报告", DeepAgents},
		// DeepAgents 自动升级：综合报告类 + 超长（>120 字）且无多主体词
		{"请全面分析贵州茅台的投资价值，从公司基本面、财务状况、估值水平、行业竞争格局、产品提价能力、渠道变革、管理层战略、品牌护城河、潜在风险等角度展开详细分析，再结合当前市场环境与流动性状况给出明确的操作建议、目标价区间和仓位管理参考，并说明主要假设的局限性。", DeepAgents},
		// DeepAgents 自动升级：综合报告类 + 多主体交叉
		{"全面对比宁德时代和比亚迪这两家公司的投资价值，分别从财务、估值、行业地位多维度展开详细分析并给出操作建议", DeepAgents},
	}

	for _, tt := range tests {
		result := classifyComplexity(tt.question)
		if result != tt.expected {
			t.Errorf("question=%q expected=%s got=%s", tt.question, tt.expected, result)
		}
	}
}

func TestAgent(t *testing.T) {
	if os.Getenv("GO_STOCK_RUN_LIVE_AGENT_TESTS") != "1" {
		t.Skip("live Agent test disabled; set GO_STOCK_RUN_LIVE_AGENT_TESTS=1 to enable")
	}
	db.Init("../../data/stock.db")

	md := strings.Builder{}
	ch := NewStockAiAgentApi().Chat("分析一下立讯精密", 2, nil)
	for message := range ch {
		logger.SugaredLogger.Infof("res:%s", message.String())
		md.WriteString(message.String())
	}
	logger.SugaredLogger.Info(md.String())
	fileutil.WriteStringToFile("../../data/result.md", md.String(), false)
}
