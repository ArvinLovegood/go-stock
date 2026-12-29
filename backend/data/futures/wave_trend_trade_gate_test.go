package futures

import "testing"

func TestIsWaveTrendOnlyDetail(t *testing.T) {
	if !isWaveTrendOnlyDetail("WT超卖金叉") || !isWaveTrendOnlyDetail("WT超买死叉") {
		t.Fatal("纯 WaveTrend 说明应识别")
	}
	if isWaveTrendOnlyDetail("WT超卖金叉,RSI上穿30") || isWaveTrendOnlyDetail("") || isWaveTrendOnlyDetail("RSI上穿30") {
		t.Fatal("混合或其他说明不应识别为纯 WaveTrend")
	}
}

func TestWaveTrendMA144SideBlock(t *testing.T) {
	closes := make([]float64, 144)
	for i := range closes {
		closes[i] = 100
	}
	if got := waveTrendMA144SideBlock("buy", 99, closes); got == "" {
		t.Fatal("收盘低于 MA144 时不应开多")
	}
	if got := waveTrendMA144SideBlock("buy", 101, closes); got != "" {
		t.Fatalf("收盘高于 MA144 时应允许开多, got %s", got)
	}
	if got := waveTrendMA144SideBlock("sell", 101, closes); got == "" {
		t.Fatal("收盘高于 MA144 时不应开空")
	}
	if got := waveTrendMA144SideBlock("sell", 99, closes); got != "" {
		t.Fatalf("收盘低于 MA144 时应允许开空, got %s", got)
	}
	if got := waveTrendMA144SideBlock("buy", 101, closes[:100]); got == "" {
		t.Fatal("MA144 数据不足时应拒绝开仓")
	}
}

func TestClosesThroughBar(t *testing.T) {
	rows := make([]waveTrendCandle, 0, 146)
	for i := 0; i < 145; i++ {
		rows = append(rows, waveTrendCandle{tsSec: int64(i + 1), close: 100 + float64(i), confirm: true})
	}
	rows = append(rows, waveTrendCandle{tsSec: 146, close: 999, confirm: false})

	closes, px, ok := closesThroughBar(rows, 145)
	if !ok || len(closes) != 145 || px != 244 {
		t.Fatalf("应截到信号 K 线, ok=%v len=%d px=%v", ok, len(closes), px)
	}
	if _, _, ok := closesThroughBar(rows, 200); ok {
		t.Fatal("信号 K 线缺失时不应改用其他收盘价")
	}
	if _, _, ok := closesThroughBar(rows[:100], 100); ok {
		t.Fatal("不足 144 根时不应通过")
	}
}

func TestWaveTrendMA144OpenBlockIgnoresOtherSignals(t *testing.T) {
	if got := waveTrendMA144OpenBlock("RSI上穿30", "buy", nil, 1); got != "" {
		t.Fatalf("非 WaveTrend 信号不应走这条过滤, got %s", got)
	}
}
