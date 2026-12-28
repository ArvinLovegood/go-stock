package toolkit

import "testing"

func TestVixFixPanicOnSharpDrop(t *testing.T) {
	n := 80
	lows := make([]float64, n)
	closes := make([]float64, n)
	for i := 0; i < n; i++ {
		closes[i] = 20 + float64(i)*0.05
		lows[i] = closes[i] - 0.2
	}
	closes[n-1] = 16
	lows[n-1] = 15.2
	if !vixFixPanic(lows, closes, 3) {
		t.Fatal("急跌后应出现恐慌底")
	}
}

func TestLiquiditySweepReclaim(t *testing.T) {
	n := 30
	opens := make([]float64, n)
	highs := make([]float64, n)
	lows := make([]float64, n)
	closes := make([]float64, n)
	for i := 0; i < n; i++ {
		opens[i], closes[i] = 10, 10.1
		highs[i], lows[i] = 10.3, 9.8
	}
	lows[10] = 9.2
	closes[10] = 9.4
	opens[10] = 9.6
	lows[n-2] = 9.0
	closes[n-2] = 9.3
	closes[n-1] = 9.5
	lows[n-1] = 9.3
	if !liquiditySweepReclaim(opens, highs, lows, closes, 5, 5) {
		t.Fatal("扫掉摆动低点后收回应记为扫低收回")
	}
}

func TestApplyReboundConfirmScore(t *testing.T) {
	if ApplyReboundConfirmScore(0, ReboundConfirm{Tags: []string{"恐慌底"}, Count: 1}) != 0 {
		t.Fatal("基础分为 0 时不应叠加共振")
	}
	got := ApplyReboundConfirmScore(20, ReboundConfirm{Tags: []string{"恐慌底", "扫低收回"}, Count: 2})
	if got != 20+7+8+6 {
		t.Fatalf("两项共振应加分, got %d", got)
	}
}

func TestClassifyReboundConfirmsNeedsBars(t *testing.T) {
	got := ClassifyReboundConfirms([]float64{1}, []float64{1}, []float64{1}, []float64{1})
	if got.Count != 0 {
		t.Fatalf("样本不足时不应给出共振, got %+v", got)
	}
}
