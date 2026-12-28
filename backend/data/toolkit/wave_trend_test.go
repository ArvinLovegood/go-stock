package toolkit

import (
	"math"
	"testing"
)

func TestWaveTrendWarmupAndFinite(t *testing.T) {
	n := 80
	highs := make([]float64, n)
	lows := make([]float64, n)
	closes := make([]float64, n)
	for i := 0; i < n; i++ {
		closes[i] = 10 + float64(i)*0.12
		highs[i] = closes[i] + 0.2
		lows[i] = closes[i] - 0.2
	}
	wt1, wt2 := WaveTrend(highs, lows, closes, 10, 21, 4)
	if len(wt1) != n || len(wt2) != n {
		t.Fatalf("长度应为 %d", n)
	}
	if !math.IsNaN(wt1[0]) || !math.IsNaN(wt2[0]) {
		t.Fatal("预热期应为 NaN")
	}
	if math.IsNaN(wt1[n-1]) || math.IsNaN(wt2[n-1]) {
		t.Fatalf("末端应有读数, wt1=%v wt2=%v", wt1[n-1], wt2[n-1])
	}
	var sum float64
	for i := n - 4; i < n; i++ {
		sum += wt1[i]
	}
	if math.Abs(wt2[n-1]-sum/4) > 1e-6 {
		t.Fatalf("WT2 应为 WT1 近 4 期均值, got %v want %v", wt2[n-1], sum/4)
	}
}

func TestClassifyWaveTrendExtreme(t *testing.T) {
	wt1 := []float64{-40, -48, -60, -56}
	wt2 := []float64{-42, -50, -58, -57}
	hit, ok := ClassifyWaveTrendExtreme(wt1, wt2, 53, "both", false)
	if !ok || hit.Zone != "oversold" || hit.ZoneBars != 2 {
		t.Fatalf("超卖区应命中, ok=%v hit=%+v", ok, hit)
	}
	if hit.Cross != "golden" {
		t.Fatalf("超卖区上穿应为金叉, got %s", hit.Cross)
	}

	if _, ok := ClassifyWaveTrendExtreme(wt1, wt2, 53, "overbought", false); ok {
		t.Fatal("只看超买时不应命中超卖")
	}
	if _, ok := ClassifyWaveTrendExtreme(wt1, wt2, 60, "both", false); ok {
		t.Fatal("WT1=-56 未到 -60，极端区不应命中")
	}

	flat1 := []float64{50, 54, 56}
	flat2 := []float64{49, 53, 55}
	if _, ok := ClassifyWaveTrendExtreme(flat1, flat2, 53, "both", true); ok {
		t.Fatal("仅交叉模式下，未死叉的超买不应命中")
	}
	dead1 := []float64{54, 58, 56}
	dead2 := []float64{52, 55, 57}
	hit, ok = ClassifyWaveTrendExtreme(dead1, dead2, 53, "overbought", true)
	if !ok || hit.Cross != "death" || hit.Zone != "overbought" {
		t.Fatalf("超买区死叉应命中, ok=%v hit=%+v", ok, hit)
	}
}

func TestClassifyWaveTrendTurn(t *testing.T) {
	flat := []float64{-40, -46, -52, -56, -56.4}
	got := ClassifyWaveTrendTurn(flat, "oversold")
	if got.Kind != "flat" {
		t.Fatalf("下跌减速且斜率靠近 0 应判走平, got %+v", got)
	}

	turn := []float64{-48, -54, -58, -57.2}
	got = ClassifyWaveTrendTurn(turn, "oversold")
	if got.Kind != "turnUp" {
		t.Fatalf("最新一根由跌转涨应判向上拐头, got %+v", got)
	}

	second := []float64{-50, -56, -54, -57, -55.5}
	got = ClassifyWaveTrendTurn(second, "oversold")
	if got.Kind != "secondTurnUp" {
		t.Fatalf("回落后再次向上拐头应判二次向上拐头, got %+v", got)
	}

	falling := []float64{-40, -44, -49, -55, -61}
	got = ClassifyWaveTrendTurn(falling, "oversold")
	if got.Kind != "none" {
		t.Fatalf("仍在加速下跌不应命中形态, got %+v", got)
	}

	obFlat := []float64{40, 46, 52, 56, 56.3}
	got = ClassifyWaveTrendTurn(obFlat, "overbought")
	if got.Kind != "flat" {
		t.Fatalf("上涨减速且斜率靠近 0 应判走平, got %+v", got)
	}
}

func TestScoreWaveTrendRebound(t *testing.T) {
	highs := []float64{12, 11.5, 11, 10.6, 10.2, 10, 9.8, 9.6, 9.5, 9.4, 9.6}
	closes := []float64{11.8, 11.2, 10.7, 10.3, 10, 9.7, 9.5, 9.3, 9.2, 9.1, 9.4}
	pos := MeasureWaveTrendRebound(highs, closes)
	if pos.NewLow {
		t.Fatal("最新收盘已离开近端低点，不应判创新低")
	}
	if pos.Drawdown < 15 || pos.Drawdown > 35 {
		t.Fatalf("回撤应落在 15%% 到 35%%, got %.2f", pos.Drawdown)
	}
	good := ScoreWaveTrendRebound("oversold", "turnUp", "golden", "华兰生物", -63, 9.4, 1.2, pos.Drawdown, 1.5, 9.5, pos.NewLow)
	weak := ScoreWaveTrendRebound("oversold", "turnUp", "none", "ST示例", -62, 1.2, -4.9, 55, 0.4, 4.8, true)
	if good <= weak {
		t.Fatalf("正常超卖拐头应高于 ST 低价跌停, good=%d weak=%d", good, weak)
	}
	if ScoreWaveTrendRebound("overbought", "flat", "none", "示例", 60, 10, 1, 5, 1, 9.5, false) != 0 {
		t.Fatal("超买不应计入反弹分")
	}
	if ScoreWaveTrendRebound("oversold", "none", "none", "示例", -60, 10, -1, 20, 1, 9.5, true) != 0 {
		t.Fatal("没有走平或拐头时反弹分应为 0")
	}
	mainLimit := WaveTrendLimitPct("示例股份", "SZ", "000001")
	gemLimit := WaveTrendLimitPct("示例股份", "SZ", "300001")
	if mainLimit != 9.5 || gemLimit != 19.5 {
		t.Fatalf("涨跌停幅度应按板块区分, main=%v gem=%v", mainLimit, gemLimit)
	}
	vols := []float64{100, 100, 100, 100, 100, 100, 180}
	if ratio := MeasureWaveTrendVolRatio(vols); ratio < 1.7 || ratio > 1.9 {
		t.Fatalf("量比应按前序均量计算, got %v", ratio)
	}
}
