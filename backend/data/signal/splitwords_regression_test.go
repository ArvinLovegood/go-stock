package signal

import "testing"

// 回归：发布版在词典异步初始化完成前发起情感分析，gse 空词典 Cut panic。
// splitWords 必须自带按需兜底加载，不得 panic。
func TestSplitWordsWithoutPriorInit(t *testing.T) {
	words := splitWords("A股三大指数集体上涨，逾4000只个股飘红，半导体板块大幅拉升")
	if len(words) == 0 {
		t.Fatal("splitWords returned empty result")
	}
	t.Logf("words=%v", words)
}
