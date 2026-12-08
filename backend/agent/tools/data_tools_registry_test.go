package tools

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/cloudwego/eino/components/tool"
	"go-stock/backend/db"
)

// expectedGroupCounts 记录每个注入组的工具数量。
//
// GetAllDataTools 按 tool_groups.go 的注入分组拆分到 data_tools_*.go 后，工具总数与
// 各组分布就是这次拆分的契约：任何一组多一个少一个，都说明搬运过程中出了问题
// （或有人新增工具忘了归位）。有意增删工具时请同步更新这里的数字。
var expectedGroupCounts = map[string]int{
	"base":           13,
	"stock_analysis": 31,
	"market":         26,
	"screening":      16, // 含 5 个常驻白名单入口工具（FilterStocks 等）
	"money_flow":     9,
	"news_research":  30,
	"ai_analysis":    5,
	"operations":     30,
	"f10":            12,
}

// TestDataToolRegistryIntact 守护 GetAllDataTools 的工具注册表：
// 总数、分组分布、名称唯一性。不需要外部 Key，因此能在 CI 的 -short 下运行。
func TestDataToolRegistryIntact(t *testing.T) {
	// getF10Tools 在构造期就会读设置（data.GetSettingConfig），因此需要可用的 db.Dao。
	// 指向临时库，绝不触碰用户真实 stock.db。
	// 不用 t.TempDir()：它会在收尾时强删库文件，而 SQLite 连接仍持有句柄导致清理失败。
	tmpDir, err := os.MkdirTemp("", "go-stock-tools-test-")
	if err != nil {
		t.Fatalf("create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()
	db.Init(filepath.Join(tmpDir, "test.db"))

	byGroup := map[string][]tool.BaseTool{
		"base":           getBaseTools(),
		"stock_analysis": getStockAnalysisTools(),
		"market":         getMarketTools(),
		"screening":      getScreeningTools(),
		"money_flow":     getMoneyFlowTools(),
		"news_research":  getNewsResearchTools(),
		"ai_analysis":    getAIAnalysisTools(),
		"operations":     getOperationsTools(),
		"f10":            getF10Tools(),
	}

	seen := map[string]string{}
	total := 0
	for group, tools := range byGroup {
		if want, ok := expectedGroupCounts[group]; ok && len(tools) != want {
			t.Errorf("分组 %s 工具数 = %d，期望 %d（增删工具请同步更新 expectedGroupCounts）",
				group, len(tools), want)
		}
		for _, tl := range tools {
			info, err := tl.Info(nil)
			if err != nil {
				t.Errorf("分组 %s: 取工具信息失败: %v", group, err)
				continue
			}
			if prev, dup := seen[info.Name]; dup {
				t.Errorf("工具 %q 重复注册：分组 %s 与 %s", info.Name, prev, group)
			}
			seen[info.Name] = group
		}
		total += len(tools)
	}

	wantTotal := 0
	for _, n := range expectedGroupCounts {
		wantTotal += n
	}
	if total != wantTotal {
		t.Errorf("data_tools_*.go 工具总数 = %d，期望 %d", total, wantTotal)
	}
	t.Logf("data_tools_*.go 共 %d 个工具，分布在 %d 个注入组", total, len(byGroup))
}
