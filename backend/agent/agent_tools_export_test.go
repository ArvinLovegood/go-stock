package agent

// agent_tools_export_test.go — 守护「工具快照对外导出」的两个约定：
// 返回副本（调用方可自由 append 而不污染单例），以及与静态工具清单同源。

import "testing"

func TestBuiltinToolsForBridgeReturnsCopy(t *testing.T) {
	initStaticToolsTestDB(t)

	src := buildStaticTools()
	got := BuiltinToolsForBridge()
	if len(got) != len(src) {
		t.Fatalf("导出数量与静态工具不一致: got=%d want=%d", len(got), len(src))
	}
	if len(got) == 0 {
		t.Fatal("导出列表不应为空")
	}
	for i := range got {
		if got[i] != src[i] {
			t.Fatalf("第 %d 个工具不是同一个实例（应复用无状态单例）", i)
		}
	}

	// 在导出切片上追加，不得改变单例长度
	got = append(got, nil)
	if after := len(buildStaticTools()); after != len(src) {
		t.Fatalf("单例切片被污染: before=%d after=%d", len(src), after)
	}
}
