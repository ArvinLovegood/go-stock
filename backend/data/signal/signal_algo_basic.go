package signal

import (
	"math"
	"sort"

	toolkit "go-stock/backend/data/toolkit"

	talib "ta-lib.github.io/go"
)

// 基础指标（与 calc.ts 同名函数同口径，两侧都由 TA-Lib 计算）（从 signal_algo.go 拆分，同包）

// ---- 基础指标（与 calc.ts 同名函数同口径） ----

func isNaN(v float64) bool { return math.IsNaN(v) }

func nanSlice(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

// noFlat 窗口内没有任何变动（最高等于最低）的根置为 NaN：TA-Lib 在这里给固定值，会被误判为穿越阈值
func noFlat(out, highs, lows []float64, period int) []float64 {
	upper, lower := donchianChannel(highs, lows, period)
	for i := range out {
		if toolkit.SamePrice(lower[i], upper[i]) {
			out[i] = math.NaN()
		}
	}
	return out
}

// typPrice 典型价 (高+低+收)/3
func typPrice(highs, lows, closes []float64) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.TYPPRICE(0, len(closes)-1, highs, lows, closes, out)
	return toolkit.AlignTA(r, out)
}

// smaValues 简单均线（前 period-1 根为 NaN）
func smaValues(values []float64, period int) []float64 {
	return toolkit.SMA(values, period)
}

// macdBundle MACD(12,26,9)：返回 dif/dea
func macdBundle(closes []float64) (dif, dea []float64) {
	n := len(closes)
	dif, dea = make([]float64, n), make([]float64, n)
	r, _ := toolkit.TA.MACD(0, n-1, closes, 12, 26, 9, dif, dea, make([]float64, n))
	return toolkit.AlignTA(r, dif), toolkit.AlignTA(r, dea)
}

// kdjBundle KDJ(n,3,3)：窗口不足的根为 NaN。
// 窗口内价格没动的根不参与平滑、沿用前值，否则封板或停牌后 K、D 从 0 起步，误报低位金叉
func kdjBundle(highs, lows, closes []float64, n int) (kk, dd []float64) {
	upper, lower := donchianChannel(highs, lows, n)
	var moved []int
	var h, l, c []float64
	for i := range closes {
		if !toolkit.SamePrice(lower[i], upper[i]) {
			moved = append(moved, i)
			h, l, c = append(h, highs[i]), append(l, lows[i]), append(c, closes[i])
		}
	}
	m := len(moved)
	k, d := make([]float64, m), make([]float64, m)
	r, _ := toolkit.TA.KDJ(0, m-1, h, l, c, n, 3, talib.MATypeRMA, 3, talib.MATypeRMA, k, d, make([]float64, m))
	toolkit.AlignTA(r, k)
	toolkit.AlignTA(r, d)
	kk, dd = nanSlice(len(closes)), nanSlice(len(closes))
	for j, i := range moved {
		kk[i], dd[i] = k[j], d[j]
	}
	for i := 1; i < len(kk); i++ {
		if isNaN(kk[i]) {
			kk[i], dd[i] = kk[i-1], dd[i-1]
		}
	}
	return kk, dd
}

// rsiValues RSI(14)（Wilder 平滑）
func rsiValues(closes []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.RSI(0, len(closes)-1, closes, period, out)
	return toolkit.AlignTA(r, out)
}

// atrValues ATR(14)（Wilder 平滑）
func atrValues(highs, lows, closes []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.ATR(0, len(closes)-1, highs, lows, closes, period, out)
	return toolkit.AlignTA(r, out)
}

// vwapValues 滚动 20 根 VWAP（日K类周期用）；窗口内没有成交时为 NaN
func vwapValues(highs, lows, closes, vols []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.VWMA(0, len(closes)-1, typPrice(highs, lows, closes), vols, period, out)
	toolkit.AlignTA(r, out)
	for i, c := range closes {
		out[i] = toolkit.OnPrice(out[i], c)
	}
	return out
}

// cumulativeVwapByDay 当日累计均价线（分时本义），前 warmup 根不输出（对应 calc.ts cumulativeVwapByDay）
func cumulativeVwapByDay(highs, lows, closes, vols []float64, dayKeys []string, warmup int) []float64 {
	out := make([]float64, len(closes))
	for start, end := 0, 0; start < len(closes); start = end {
		for end < len(closes) && dayKeys[end] == dayKeys[start] {
			end++
		}
		day := out[start:end]
		_, _ = toolkit.TA.VWAP(0, len(day)-1, highs[start:end], lows[start:end], closes[start:end], vols[start:end], day)
		for i, v := range day {
			// 当日尚无成交时 TA-Lib 给 0
			if i < warmup-1 || v == 0 {
				day[i] = math.NaN()
			} else {
				day[i] = toolkit.OnPrice(v, closes[start+i])
			}
		}
	}
	return out
}

// mfiValues MFI(14)（量加权 RSI）；窗口内没有资金流（典型价没动或没有成交）时为 NaN
func mfiValues(highs, lows, closes, vols []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.MFI(0, len(closes)-1, highs, lows, closes, vols, period, out)
	tp := typPrice(highs, lows, closes)
	flow := make([]float64, len(closes))
	for i := 1; i < len(closes); i++ {
		if !toolkit.SamePrice(tp[i-1], tp[i]) {
			flow[i] = vols[i]
		}
	}
	return noFlat(toolkit.AlignTA(r, out), flow, make([]float64, len(closes)), period)
}

// cmfValues CMF(20)（CLV 资金流向）；窗口内没有资金流（一字板或没有成交）时为 NaN，否则滑动求和的残差会反复穿越 0 轴
func cmfValues(highs, lows, closes, vols []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.CMF(0, len(closes)-1, highs, lows, closes, vols, period, out)
	flow := make([]float64, len(closes))
	for i := range flow {
		if highs[i] > lows[i] {
			flow[i] = vols[i]
		}
	}
	return noFlat(toolkit.AlignTA(r, out), flow, make([]float64, len(closes)), period)
}

// cciValues CCI(20)；窗口内典型价没动时为 NaN
func cciValues(highs, lows, closes []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.CCI(0, len(closes)-1, highs, lows, closes, period, out)
	tp := typPrice(highs, lows, closes)
	return noFlat(toolkit.AlignTA(r, out), tp, tp, period)
}

// donchianChannel 唐奇安通道（返回 upper/lower）
func donchianChannel(highs, lows []float64, period int) (upper, lower []float64) {
	n := len(highs)
	upper, lower = make([]float64, n), make([]float64, n)
	r, _ := toolkit.TA.DONCHIAN(0, n-1, highs, lows, period, upper, make([]float64, n), lower)
	return toolkit.AlignTA(r, upper), toolkit.AlignTA(r, lower)
}

// adxBundle ADX(14) + DI（Wilder 平滑）
func adxBundle(highs, lows, closes []float64, period int) (adx, diP, diM []float64) {
	n := len(closes)
	adx, diP, diM = make([]float64, n), make([]float64, n), make([]float64, n)
	r, _ := toolkit.TA.ADX(0, n-1, highs, lows, closes, period, adx)
	rp, _ := toolkit.TA.PLUS_DI(0, n-1, highs, lows, closes, period, diP)
	rm, _ := toolkit.TA.MINUS_DI(0, n-1, highs, lows, closes, period, diM)
	return toolkit.AlignTA(r, adx), toolkit.AlignTA(rp, diP), toolkit.AlignTA(rm, diM)
}

// supertrendDirection Supertrend(10,3) 方向序列（0=ATR 未就绪）
func supertrendDirection(highs, lows, closes []float64, atrPeriod int, multiplier float64) []int {
	n := len(closes)
	direction, trend := make([]int, n), make([]int32, n)
	r, _ := toolkit.TA.SUPERTREND(0, n-1, highs, lows, closes, atrPeriod, multiplier, make([]float64, n), trend)
	for k, dir := range trend[:r.NBElement] {
		direction[r.BegIdx+k] = int(dir)
	}
	return direction
}

// bbiValues BBI(3,6,12,24)
func bbiValues(closes []float64) []float64 {
	m1 := smaValues(closes, 3)
	m2 := smaValues(closes, 6)
	m3 := smaValues(closes, 12)
	m4 := smaValues(closes, 24)
	out := nanSlice(len(closes))
	for i := range closes {
		if !isNaN(m1[i]) && !isNaN(m2[i]) && !isNaN(m3[i]) && !isNaN(m4[i]) {
			out[i] = toolkit.OnPrice((m1[i]+m2[i]+m3[i]+m4[i])/4, closes[i])
		}
	}
	return out
}

// smiValues SMI(kPeriod=14, dPeriod=3, emaPeriod=3)：随机动量指标 + Signal 线（对应 calc.ts smiValues）
// smi 对分子、分母各做两次 EMA(emaPeriod) 再相除，signal = EMA(dPeriod)(smi)；窗口内价格没动的根为 NaN
func smiValues(highs, lows, closes []float64, kPeriod, dPeriod, emaPeriod int) (smi, signal []float64) {
	n := len(closes)
	smi, signal = make([]float64, n), make([]float64, n)
	r, _ := toolkit.TA.SMI(0, n-1, highs, lows, closes, kPeriod, emaPeriod, emaPeriod, dPeriod, smi, signal)
	return noFlat(toolkit.AlignTA(r, smi), highs, lows, kPeriod), noFlat(toolkit.AlignTA(r, signal), highs, lows, kPeriod)
}

const (
	// 经典阈值回退值：仅冷启动（滚动窗口有效样本不足）时使用
	smiFallbackBottom = -40.0
	smiFallbackTop    = 40.0
	// 自适应参数：滚动窗口 + P20/P80 分位作为底部/顶部阈值，纯历史数据驱动，无固定钳制
	smiZoneWindow   = 300
	smiZoneQuantile = 0.2
	smiMinSamples   = 120
)

// smiZoneThresholds 按历史数据滚动预测底部/顶部区域阈值（对应 smiZonePrimitive.js smiZoneThresholds）：
// 对每根 i 取窗口 [i-W+1, i] 内有效 SMI 排序，P20 = bottoms[i]，P80 = tops[i]；
// 有效样本 < 120 时保持 ±40 回退值。纯因果，无未来函数。
func smiZoneThresholds(smi []float64) (bottoms, tops []float64) {
	n := len(smi)
	bottoms = make([]float64, n)
	tops = make([]float64, n)
	for i := 0; i < n; i++ {
		bottoms[i] = smiFallbackBottom
		tops[i] = smiFallbackTop
		start := i - smiZoneWindow + 1
		if start < 0 {
			start = 0
		}
		vals := make([]float64, 0, i-start+1)
		for j := start; j <= i; j++ {
			if !isNaN(smi[j]) {
				vals = append(vals, smi[j])
			}
		}
		if len(vals) >= smiMinSamples {
			sort.Float64s(vals)
			k := int(math.Round(smiZoneQuantile * float64(len(vals))))
			if k < 1 {
				k = 1
			}
			bottoms[i] = vals[k-1]
			tops[i] = vals[len(vals)-k]
		}
	}
	return
}

// computeSmiSignals SMI 区域买卖点：区域武装 + 双确认（对应 smiZonePrimitive.js computeSmiSignals）。
// 买点：SMI 曾进入底部区域（超卖武装），confirmBars 根内第一根「脱离底部阈值 且 SMI > Signal」；
// 卖点对称。触发后需重新进入区域才会再次武装。
func computeSmiSignals(smi, signal, bottoms, tops []float64, confirmBars int) (buys, sells []int) {
	buys, sells = []int{}, []int{}
	type armedSig struct {
		buy bool
		idx int
	}
	var armed *armedSig
	for i := 0; i < len(smi); i++ {
		v := smi[i]
		if isNaN(v) {
			continue
		}
		b, t := bottoms[i], tops[i]
		// 进入区域 → 武装对应方向（互斥：后进入的覆盖先前的）
		if v <= b {
			if armed == nil || !armed.buy {
				armed = &armedSig{buy: true, idx: i}
			}
		} else if v >= t {
			if armed == nil || armed.buy {
				armed = &armedSig{buy: false, idx: i}
			}
			continue
		}
		if armed == nil {
			continue
		}
		// 超时作废
		if i-armed.idx > confirmBars {
			armed = nil
			continue
		}
		// 双确认触发（脱离区域 + 穿越 Signal）
		sig := signal[i]
		if isNaN(sig) {
			continue
		}
		if armed.buy {
			if v > b && v > sig {
				buys = append(buys, i)
				armed = nil
			}
		} else if v < t && v < sig {
			sells = append(sells, i)
			armed = nil
		}
	}
	return
}

// trixSlopeValues TRIX(15) 一阶差分（TA-Lib 的 TRIX 为百分比，×100 得万分比）
func trixSlopeValues(closes []float64, period int) []float64 {
	trix := make([]float64, len(closes))
	r, _ := toolkit.TA.TRIX(0, len(closes)-1, closes, period, trix)
	toolkit.AlignTA(r, trix)
	slope := nanSlice(len(closes))
	for i := 1; i < len(closes); i++ {
		slope[i] = (trix[i] - trix[i-1]) * 100
	}
	return slope
}

// chopValues CHOP(14) 状态指标；窗口内价格没动时为 NaN
func chopValues(highs, lows, closes []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.CHOP(0, len(closes)-1, highs, lows, closes, period, out)
	return noFlat(toolkit.AlignTA(r, out), highs, lows, period)
}

// temaValues TEMA(21)
func temaValues(closes []float64, period int) []float64 {
	out := make([]float64, len(closes))
	r, _ := toolkit.TA.TEMA(0, len(closes)-1, closes, period, out)
	return toolkit.AlignTA(r, out)
}

// linregSlope 最小二乘回归斜率（窗口 period 根），从 values 的首个有效值起算
func linregSlope(values []float64, period int) []float64 {
	first := 0
	for first < len(values) && isNaN(values[first]) {
		first++
	}
	out := make([]float64, len(values))
	r, _ := toolkit.TA.LINEARREG_SLOPE(first+period-1, len(values)-1, values, period, out)
	return toolkit.AlignTA(r, out)
}

// temaVelocity TEMA 速度（回归斜率 / ATR 标准化）
func temaVelocity(highs, lows, closes []float64, period, slopePeriod int) []float64 {
	tema := temaValues(closes, period)
	atr := atrValues(highs, lows, closes, 14)
	rawVel := linregSlope(tema, slopePeriod)
	vel := nanSlice(len(closes))
	for i := range closes {
		if !isNaN(rawVel[i]) && !isNaN(atr[i]) && atr[i] > 0 {
			vel[i] = rawVel[i] / atr[i]
		}
	}
	return vel
}
