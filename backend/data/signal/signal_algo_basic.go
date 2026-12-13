package signal

import (
	"math"
	"sort"
)

// 基础指标（与 calc.ts 同名函数同口径）（从 signal_algo.go 拆分，同包，函数体逐字保留）

// ---- 基础指标（与 calc.ts 同名函数同口径） ----

func isNaN(v float64) bool { return math.IsNaN(v) }

func nanSlice(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

// smaValues 简单均线（前 period-1 根为 NaN）
func smaValues(values []float64, period int) []float64 {
	out := nanSlice(len(values))
	for i := period - 1; i < len(values); i++ {
		s := 0.0
		for j := 0; j < period; j++ {
			s += values[i-j]
		}
		out[i] = s / float64(period)
	}
	return out
}

// emaFinite EMA：输入为 NaN 的根输出 NaN；首个有效 EMA = 前 period 根的 SMA（对应 emaFinite）
func emaFinite(values []float64, period int) []float64 {
	out := nanSlice(len(values))
	k := 2.0 / float64(period+1)
	var ema float64 = math.NaN()
	for i, v := range values {
		if isNaN(v) {
			continue
		}
		if isNaN(ema) {
			if i < period-1 {
				continue
			}
			s := 0.0
			ok := true
			for j := i - period + 1; j <= i; j++ {
				if isNaN(values[j]) {
					ok = false
					break
				}
				s += values[j]
			}
			if !ok {
				continue
			}
			ema = s / float64(period)
			out[i] = ema
		} else {
			ema = v*k + ema*(1-k)
			out[i] = ema
		}
	}
	return out
}

// emaLeadingNull EMA：跳过 NaN 输入、累计满 period 个有效值才起步（对应 emaLeadingNull）
func emaLeadingNull(values []float64, period int) []float64 {
	out := nanSlice(len(values))
	k := 2.0 / float64(period+1)
	var ema float64 = math.NaN()
	sum, cnt := 0.0, 0
	for i, v := range values {
		if isNaN(v) {
			continue
		}
		if isNaN(ema) {
			sum += v
			cnt++
			if cnt < period {
				continue
			}
			if cnt == period {
				ema = sum / float64(period)
				out[i] = ema
			}
		} else {
			ema = v*k + ema*(1-k)
			out[i] = ema
		}
	}
	return out
}

// macdBundle MACD(12,26,9)：返回 dif/dea
func macdBundle(closes []float64) (dif, dea []float64) {
	ema12 := emaFinite(closes, 12)
	ema26 := emaFinite(closes, 26)
	dif = nanSlice(len(closes))
	for i := range closes {
		if !isNaN(ema12[i]) && !isNaN(ema26[i]) {
			dif[i] = ema12[i] - ema26[i]
		}
	}
	dea = emaLeadingNull(dif, 9)
	return
}

// kdjBundle KDJ(9)：RSV 平滑，窗口不足的根保持 NaN
func kdjBundle(highs, lows, closes []float64, n int) (kk, dd []float64) {
	length := len(closes)
	rsv := nanSlice(length)
	for i := n - 1; i < length; i++ {
		hn, ln := math.Inf(-1), math.Inf(1)
		for j := 0; j < n; j++ {
			hn = math.Max(hn, highs[i-j])
			ln = math.Min(ln, lows[i-j])
		}
		c := closes[i]
		if hn == ln {
			rsv[i] = 50
		} else {
			rsv[i] = (c - ln) / (hn - ln) * 100
		}
	}
	kk, dd = nanSlice(length), nanSlice(length)
	pk, pd := 50.0, 50.0
	for i := 0; i < length; i++ {
		r := rsv[i]
		if isNaN(r) {
			continue
		}
		pk = (2*pk + r) / 3
		pd = (2*pd + pk) / 3
		kk[i] = pk
		dd[i] = pd
	}
	return
}

// rsiValues RSI(14)（简单求和口径）
func rsiValues(closes []float64, period int) []float64 {
	out := nanSlice(len(closes))
	for i := period; i < len(closes); i++ {
		gain, loss := 0.0, 0.0
		for j := 0; j < period; j++ {
			ch := closes[i-j] - closes[i-j-1]
			if ch >= 0 {
				gain += ch
			} else {
				loss -= ch
			}
		}
		ag := gain / float64(period)
		al := loss / float64(period)
		if al == 0 {
			out[i] = 100
		} else {
			out[i] = 100 - 100/(1+ag/al)
		}
	}
	return out
}

// atrValues ATR(14)（Wilder 递推）
func atrValues(highs, lows, closes []float64, period int) []float64 {
	length := len(closes)
	out := nanSlice(length)
	if length < 2 {
		return out
	}
	tr := make([]float64, length)
	tr[0] = highs[0] - lows[0]
	for i := 1; i < length; i++ {
		tr[i] = math.Max(highs[i]-lows[i], math.Max(math.Abs(highs[i]-closes[i-1]), math.Abs(lows[i]-closes[i-1])))
	}
	if length < period {
		return out
	}
	sum := 0.0
	for i := 0; i < period; i++ {
		sum += tr[i]
	}
	out[period-1] = sum / float64(period)
	for i := period; i < length; i++ {
		out[i] = (out[i-1]*float64(period-1) + tr[i]) / float64(period)
	}
	return out
}

// vwapValues 滚动 20 根 VWAP（日K类周期用）
func vwapValues(highs, lows, closes, vols []float64, period int) []float64 {
	out := nanSlice(len(closes))
	for i := period - 1; i < len(closes); i++ {
		sumPV, sumV := 0.0, 0.0
		for j := 0; j < period; j++ {
			tp := (highs[i-j] + lows[i-j] + closes[i-j]) / 3
			sumPV += tp * vols[i-j]
			sumV += vols[i-j]
		}
		if sumV > 0 {
			out[i] = sumPV / sumV
		}
	}
	return out
}

// cumulativeVwapByDay 当日累计均价线（分时本义），前 warmup 根不输出（对应 calc.ts cumulativeVwapByDay）
func cumulativeVwapByDay(highs, lows, closes, vols []float64, dayKeys []string, warmup int) []float64 {
	out := nanSlice(len(closes))
	curDay := ""
	cumPV, cumV := 0.0, 0.0
	cnt := 0
	for i := 0; i < len(closes); i++ {
		if i >= len(dayKeys) || dayKeys[i] != curDay {
			curDay = dayKeys[i]
			cumPV, cumV, cnt = 0, 0, 0
		}
		tp := (highs[i] + lows[i] + closes[i]) / 3
		cumPV += tp * vols[i]
		cumV += vols[i]
		cnt++
		if cnt >= warmup && cumV > 0 {
			out[i] = cumPV / cumV
		}
	}
	return out
}

// mfiValues MFI(14)（量加权 RSI）
func mfiValues(highs, lows, closes, vols []float64, period int) []float64 {
	length := len(closes)
	out := nanSlice(length)
	if length < 2 {
		return out
	}
	tp := make([]float64, length)
	mf := make([]float64, length)
	for i := 0; i < length; i++ {
		tp[i] = (highs[i] + lows[i] + closes[i]) / 3
		mf[i] = tp[i] * vols[i]
	}
	for i := period; i < length; i++ {
		posMF, negMF := 0.0, 0.0
		for j := 0; j < period; j++ {
			idx := i - j
			if tp[idx] > tp[idx-1] {
				posMF += mf[idx]
			} else if tp[idx] < tp[idx-1] {
				negMF += mf[idx]
			}
		}
		if negMF == 0 {
			out[i] = 100
		} else {
			out[i] = 100 - 100/(1+posMF/negMF)
		}
	}
	return out
}

// cmfValues CMF(20)（CLV 资金流向）
func cmfValues(highs, lows, closes, vols []float64, period int) []float64 {
	out := nanSlice(len(closes))
	for i := period - 1; i < len(closes); i++ {
		sumMFV, sumVol := 0.0, 0.0
		for j := 0; j < period; j++ {
			idx := i - j
			rng := highs[idx] - lows[idx]
			mfv := 0.0
			if rng > 0 {
				mfv = ((closes[idx] - lows[idx]) - (highs[idx] - closes[idx])) / rng * vols[idx]
			}
			sumMFV += mfv
			sumVol += vols[idx]
		}
		if sumVol > 0 {
			out[i] = sumMFV / sumVol
		}
	}
	return out
}

// cciValues CCI(20)
func cciValues(highs, lows, closes []float64, period int) []float64 {
	length := len(closes)
	out := nanSlice(length)
	tp := make([]float64, length)
	for i := 0; i < length; i++ {
		tp[i] = (highs[i] + lows[i] + closes[i]) / 3
	}
	for i := period - 1; i < length; i++ {
		sum := 0.0
		for j := 0; j < period; j++ {
			sum += tp[i-j]
		}
		mean := sum / float64(period)
		meanDev := 0.0
		for j := 0; j < period; j++ {
			meanDev += math.Abs(tp[i-j] - mean)
		}
		meanDev /= float64(period)
		if meanDev > 0 {
			out[i] = (tp[i] - mean) / (0.015 * meanDev)
		}
	}
	return out
}

// donchianChannel 唐奇安通道（返回 upper/lower）
func donchianChannel(highs, lows []float64, period int) (upper, lower []float64) {
	length := len(highs)
	upper, lower = nanSlice(length), nanSlice(length)
	for i := period - 1; i < length; i++ {
		hi, lo := math.Inf(-1), math.Inf(1)
		for j := 0; j < period; j++ {
			hi = math.Max(hi, highs[i-j])
			lo = math.Min(lo, lows[i-j])
		}
		upper[i] = hi
		lower[i] = lo
	}
	return
}

// adxBundle ADX(14) + DI（Wilder 平滑）
func adxBundle(highs, lows, closes []float64, period int) (adx, diP, diM []float64) {
	length := len(closes)
	adx, diP, diM = nanSlice(length), nanSlice(length), nanSlice(length)
	if length < 2 {
		return
	}
	tr := make([]float64, length)
	plusDM := make([]float64, length)
	minusDM := make([]float64, length)
	tr[0] = highs[0] - lows[0]
	for i := 1; i < length; i++ {
		tr[i] = math.Max(highs[i]-lows[i], math.Max(math.Abs(highs[i]-closes[i-1]), math.Abs(lows[i]-closes[i-1])))
		upMove := highs[i] - highs[i-1]
		downMove := lows[i-1] - lows[i]
		if upMove > downMove && upMove > 0 {
			plusDM[i] = upMove
		}
		if downMove > upMove && downMove > 0 {
			minusDM[i] = downMove
		}
	}
	smoothTR, smoothPDM, smoothMDM := nanSlice(length), nanSlice(length), nanSlice(length)
	sTR, sPDM, sMDM := 0.0, 0.0, 0.0
	for i := 0; i < period && i < length; i++ {
		sTR += tr[i]
		sPDM += plusDM[i]
		sMDM += minusDM[i]
	}
	if length < period {
		return
	}
	smoothTR[period-1], smoothPDM[period-1], smoothMDM[period-1] = sTR, sPDM, sMDM
	for i := period; i < length; i++ {
		smoothTR[i] = smoothTR[i-1] - smoothTR[i-1]/float64(period) + tr[i]
		smoothPDM[i] = smoothPDM[i-1] - smoothPDM[i-1]/float64(period) + plusDM[i]
		smoothMDM[i] = smoothMDM[i-1] - smoothMDM[i-1]/float64(period) + minusDM[i]
	}
	dx := nanSlice(length)
	for i := 0; i < length; i++ {
		if !isNaN(smoothTR[i]) && smoothTR[i] > 0 {
			diP[i] = 100 * smoothPDM[i] / smoothTR[i]
			diM[i] = 100 * smoothMDM[i] / smoothTR[i]
			sum := diP[i] + diM[i]
			if sum > 0 {
				dx[i] = 100 * math.Abs(diP[i]-diM[i]) / sum
			} else {
				dx[i] = 0
			}
		}
	}
	if length >= period*2-1 {
		sumDx := 0.0
		for i := period - 1; i < period*2-1 && i < length; i++ {
			sumDx += dxOrZero(dx[i])
		}
		adx[period*2-2] = sumDx / float64(period)
		for i := period*2 - 1; i < length; i++ {
			adx[i] = (adx[i-1]*float64(period-1) + dxOrZero(dx[i])) / float64(period)
		}
	}
	return
}

func dxOrZero(v float64) float64 {
	if isNaN(v) {
		return 0
	}
	return v
}

// supertrendDirection Supertrend(10,3) 方向序列（0=ATR 未就绪）
func supertrendDirection(highs, lows, closes []float64, atrPeriod int, multiplier float64) []int {
	length := len(closes)
	direction := make([]int, length)
	atr := atrValues(highs, lows, closes, atrPeriod)
	var prevUpper, prevLower float64 = math.NaN(), math.NaN()
	prevDir := 0
	for i := 0; i < length; i++ {
		if isNaN(atr[i]) {
			continue
		}
		hl2 := (highs[i] + lows[i]) / 2
		rawUpper := hl2 + multiplier*atr[i]
		rawLower := hl2 - multiplier*atr[i]
		if !isNaN(prevUpper) && rawUpper >= prevUpper && closes[i-1] <= prevUpper {
			rawUpper = prevUpper
		}
		if !isNaN(prevLower) && rawLower <= prevLower && closes[i-1] >= prevLower {
			rawLower = prevLower
		}
		var dir int
		if prevDir == 0 {
			dir = 1
		} else if prevDir == 1 {
			dir = -1
			if closes[i] >= rawLower {
				dir = 1
			}
		} else {
			dir = -1
			if closes[i] > rawUpper {
				dir = 1
			}
		}
		direction[i] = dir
		prevUpper, prevLower, prevDir = rawUpper, rawLower, dir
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
			out[i] = (m1[i] + m2[i] + m3[i] + m4[i]) / 4
		}
	}
	return out
}

// smiValues SMI(kPeriod=14, dPeriod=3, emaPeriod=3)：随机动量指标 + Signal 线（对应 calc.ts smiValues）
// smi = EMA(3)(200 * (C - (H14+L14)/2) / (H14-L14))，signal = EMA(3)(smi)
func smiValues(highs, lows, closes []float64, kPeriod, dPeriod, emaPeriod int) (smi, signal []float64) {
	length := len(closes)
	raw := nanSlice(length)
	for i := kPeriod - 1; i < length; i++ {
		hi, lo := math.Inf(-1), math.Inf(1)
		for j := 0; j < kPeriod; j++ {
			hi = math.Max(hi, highs[i-j])
			lo = math.Min(lo, lows[i-j])
		}
		if hi != lo {
			raw[i] = 200 * ((closes[i] - (hi+lo)/2) / (hi - lo))
		}
	}
	smi = emaFinite(raw, emaPeriod)
	signal = emaFinite(smi, dPeriod)
	return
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

// trixSlopeValues TRIX(15) 一阶差分
func trixSlopeValues(closes []float64, period int) []float64 {
	ema1 := emaFinite(closes, period)
	ema2 := emaFinite(ema1, period)
	ema3 := emaFinite(ema2, period)
	trix := nanSlice(len(closes))
	for i := 1; i < len(closes); i++ {
		if !isNaN(ema3[i]) && !isNaN(ema3[i-1]) && ema3[i-1] != 0 {
			trix[i] = (ema3[i] - ema3[i-1]) / ema3[i-1] * 10000
		}
	}
	slope := nanSlice(len(closes))
	for i := 1; i < len(closes); i++ {
		if !isNaN(trix[i]) && !isNaN(trix[i-1]) {
			slope[i] = trix[i] - trix[i-1]
		}
	}
	return slope
}

// chopValues CHOP(14) 状态指标
func chopValues(highs, lows, closes []float64, period int) []float64 {
	length := len(closes)
	chop := nanSlice(length)
	for i := period - 1; i < length; i++ {
		atrSum := 0.0
		ok := true
		for j := 0; j < period; j++ {
			idx := i - j
			var tr float64
			if idx-1 >= 0 {
				tr = math.Max(highs[idx]-lows[idx], math.Max(math.Abs(highs[idx]-closes[idx-1]), math.Abs(lows[idx]-closes[idx-1])))
			} else {
				tr = highs[idx] - lows[idx]
			}
			if math.IsInf(tr, 0) || isNaN(tr) {
				ok = false
				break
			}
			atrSum += tr
		}
		if !ok {
			continue
		}
		loIdx := i - period + 1
		hi, lo := math.Inf(-1), math.Inf(1)
		for j := loIdx; j <= i; j++ {
			hi = math.Max(hi, highs[j])
			lo = math.Min(lo, lows[j])
		}
		trueRange := hi - lo
		if trueRange <= 0 {
			continue
		}
		chop[i] = 100 * math.Log(atrSum/trueRange) / math.Log(float64(period))
	}
	return chop
}

// temaValues TEMA(21)
func temaValues(closes []float64, period int) []float64 {
	ema1 := emaFinite(closes, period)
	ema2 := emaFinite(ema1, period)
	ema3 := emaFinite(ema2, period)
	out := nanSlice(len(closes))
	for i := range closes {
		if !isNaN(ema1[i]) && !isNaN(ema2[i]) && !isNaN(ema3[i]) {
			out[i] = ema1[i] + (ema1[i] - ema2[i]) + ((ema1[i] - ema2[i]) - (ema2[i] - ema3[i]))
		}
	}
	return out
}

// linregSlope 最小二乘回归斜率（窗口 period 根）
func linregSlope(values []float64, period int) []float64 {
	n := period
	if n < 2 {
		n = 2
	}
	out := nanSlice(len(values))
	if len(values) < n {
		return out
	}
	sumX := float64(n*(n-1)) / 2
	sumXX := float64(n*(n-1)*(2*n-1)) / 6
	denom := float64(n)*sumXX - sumX*sumX
	for i := n - 1; i < len(values); i++ {
		sy, sxy := 0.0, 0.0
		ok := true
		for j := 0; j < n; j++ {
			v := values[i-n+1+j]
			if isNaN(v) {
				ok = false
				break
			}
			sy += v
			sxy += v * float64(j)
		}
		if !ok {
			continue
		}
		out[i] = (float64(n)*sxy - sumX*sy) / denom
	}
	return out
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
