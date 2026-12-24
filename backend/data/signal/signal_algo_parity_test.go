package signal

import (
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"

	toolkit "go-stock/backend/data/toolkit"
)

// TestIndicatorParity 与前端 calc.test.mjs 共用一份样本：两侧的买卖点与指标末值必须一致（期望值的更新方法见该文件）。
func TestIndicatorParity(t *testing.T) {
	raw, err := os.ReadFile("testdata/indicator_parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name                      string
		Options                   BuySellPointsOptions
		Highs, Lows, Closes, Vols []float64
		Buys, Sells               []BuySellPoint
		Last                      map[string]*float64
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("样本为空")
	}
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			h, l, cl, v := c.Highs, c.Lows, c.Closes, c.Vols
			buys, sells := BuySellPointsValues(h, l, cl, v, &c.Options)
			if !reflect.DeepEqual(buys, c.Buys) {
				t.Errorf("买点 = %+v\n期望 %+v", buys, c.Buys)
			}
			if !reflect.DeepEqual(sells, c.Sells) {
				t.Errorf("卖点 = %+v\n期望 %+v", sells, c.Sells)
			}

			dif, dea := macdBundle(cl)
			k, d := kdjBundle(h, l, cl, 9)
			adx, diP, diM := adxBundle(h, l, cl, 14)
			donUpper, donLower := donchianChannel(h, l, 20)
			smi, smiSignal := smiValues(h, l, cl, 14, 3, 3)
			trendSum := 0 // 方向只有 ±1，取全程之和才能看出翻转早晚
			for _, dir := range supertrendDirection(h, l, cl, 10, 3) {
				trendSum += dir
			}
			got := map[string][]float64{
				"sma": smaValues(cl, 20), "dif": dif, "dea": dea, "k": k, "d": d, "rsi": rsiValues(cl, 14),
				"atr": atrValues(h, l, cl, 14), "vwap": vwapValues(h, l, cl, v, 20), "mfi": mfiValues(h, l, cl, v, 14),
				"cmf": cmfValues(h, l, cl, v, 20), "cci": cciValues(h, l, cl, 20), "donUpper": donUpper, "donLower": donLower,
				"adx": adx, "diP": diP, "diM": diM, "supertrend": {float64(trendSum)},
				"bbi": bbiValues(cl), "smi": smi, "smiSignal": smiSignal, "trixSlope": trixSlopeValues(cl, 15),
				"chop": chopValues(h, l, cl, 14), "tema": temaValues(cl, 21), "temaVel": temaVelocity(h, l, cl, 21, 3),
				"bias": biasValues(cl, 6), "roc": rocValues(cl, 10), "mass": toolkit.MassIndex(h, l),
			}
			if len(got) != len(c.Last) {
				t.Errorf("指标 %d 个，样本 %d 个", len(got), len(c.Last))
			}
			for name, want := range c.Last {
				a := got[name]
				if len(a) == 0 {
					t.Errorf("缺少指标 %s", name)
					continue
				}
				last := a[len(a)-1]
				missing := isNaN(last) || name == "mass" && last == 0 // MassIndex 用 0 表示无效
				if want == nil && !missing || want != nil && !(math.Abs(last-*want) <= 1e-9*math.Max(1, math.Abs(*want))) {
					t.Errorf("%s = %v，与样本不符", name, last)
				}
			}
		})
	}
}
