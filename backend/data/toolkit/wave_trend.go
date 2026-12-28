package toolkit

import (
	"math"
	"strings"
)

// WaveTrend 与前端 waveTrendValues(10,21,4) 同口径：
// WT1 为典型价通道偏离的双重 EMA，WT2 为 WT1 的 SMA 信号线。
func WaveTrend(highs, lows, closes []float64, channelLen, avgLen, signalLen int) (wt1, wt2 []float64) {
	n := len(closes)
	wt1 = nanSeries(n)
	wt2 = nanSeries(n)
	if n == 0 || len(highs) != n || len(lows) != n {
		return wt1, wt2
	}
	if channelLen < 1 {
		channelLen = 10
	}
	if avgLen < 1 {
		avgLen = 21
	}
	if signalLen < 1 {
		signalLen = 4
	}

	ap := make([]float64, n)
	for i := 0; i < n; i++ {
		ap[i] = (highs[i] + lows[i] + closes[i]) / 3
	}
	esa := emaFinite(ap, channelLen)
	absDev := nanSeries(n)
	for i := 0; i < n; i++ {
		if math.IsNaN(esa[i]) || math.IsNaN(ap[i]) {
			continue
		}
		absDev[i] = math.Abs(ap[i] - esa[i])
	}
	d := emaFinite(absDev, channelLen)
	ci := nanSeries(n)
	for i := 0; i < n; i++ {
		if math.IsNaN(esa[i]) || math.IsNaN(d[i]) || math.IsNaN(ap[i]) {
			continue
		}
		if d[i] == 0 {
			ci[i] = 0
			continue
		}
		ci[i] = (ap[i] - esa[i]) / (0.015 * d[i])
	}
	wt1 = emaFinite(ci, avgLen)
	wt2 = smaFinite(wt1, signalLen)
	return wt1, wt2
}

func nanSeries(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = math.NaN()
	}
	return out
}

func firstFinite(values []float64) int {
	for i, v := range values {
		if !math.IsNaN(v) && !math.IsInf(v, 0) {
			return i
		}
	}
	return -1
}

// emaFinite 从首个有效值起算 EMA，之前保持 NaN。中间若再出现无效值则停止。
func emaFinite(values []float64, period int) []float64 {
	out := nanSeries(len(values))
	start := firstFinite(values)
	if start < 0 || len(values)-start < period {
		return out
	}
	sub := values[start:]
	for _, v := range sub {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return out
		}
	}
	ema := EMA(sub, period)
	copy(out[start:], ema)
	return out
}

// WaveTrendExtreme 最新一根 WaveTrend 的极值判定结果。
type WaveTrendExtreme struct {
	WT1      float64
	WT2      float64
	Zone     string
	Cross    string
	ZoneBars int
}

// ClassifyWaveTrendExtreme 判断最新 WT1 是否落在 ±level 极值区。
// side 为 oversold / overbought / both；crossOnly 时只保留极值区内刚发生的金叉或死叉。
func ClassifyWaveTrendExtreme(wt1, wt2 []float64, level float64, side string, crossOnly bool) (WaveTrendExtreme, bool) {
	n := len(wt1)
	if n < 2 || len(wt2) != n {
		return WaveTrendExtreme{}, false
	}
	last := n - 1
	v, s := wt1[last], wt2[last]
	if math.IsNaN(v) || math.IsNaN(s) {
		return WaveTrendExtreme{}, false
	}
	zone := ""
	if v <= -level {
		zone = "oversold"
	} else if v >= level {
		zone = "overbought"
	} else {
		return WaveTrendExtreme{}, false
	}
	if side == "oversold" && zone != "oversold" {
		return WaveTrendExtreme{}, false
	}
	if side == "overbought" && zone != "overbought" {
		return WaveTrendExtreme{}, false
	}

	cross := "none"
	prev1, prev2 := wt1[last-1], wt2[last-1]
	if !math.IsNaN(prev1) && !math.IsNaN(prev2) {
		if zone == "oversold" && prev1 <= prev2 && v > s {
			cross = "golden"
		}
		if zone == "overbought" && prev1 >= prev2 && v < s {
			cross = "death"
		}
	}
	if crossOnly && cross == "none" {
		return WaveTrendExtreme{}, false
	}

	bars := 0
	for i := last; i >= 0; i-- {
		if math.IsNaN(wt1[i]) {
			break
		}
		inZone := (zone == "oversold" && wt1[i] <= -level) || (zone == "overbought" && wt1[i] >= level)
		if !inZone {
			break
		}
		bars++
	}
	return WaveTrendExtreme{WT1: v, WT2: s, Zone: zone, Cross: cross, ZoneBars: bars}, true
}

const (
	waveTrendFlatSlope    = 1.6
	waveTrendTurnLookback = 20
)

// WaveTrendTurn 最新一根 WT1 的斜率形态。
// flat：此前明显单边，最新斜率已靠近 0；turnUp：最新一根由跌转涨；
// secondTurnUp：回看窗口内第二次向上拐头，且两次之间出现过回落。
type WaveTrendTurn struct {
	Kind  string
	Slope float64
}

// ClassifyWaveTrendTurn 判断最新 WT1 是否走平、向上拐头或二次向上拐头。
// zone 为 oversold 时，走平指下跌减速；overbought 时，走平指上涨减速。
func ClassifyWaveTrendTurn(wt1 []float64, zone string) WaveTrendTurn {
	n := len(wt1)
	if n < 4 {
		return WaveTrendTurn{Kind: "none"}
	}
	last := n - 1
	slope, ok := waveTrendSlope(wt1, last)
	if !ok {
		return WaveTrendTurn{Kind: "none"}
	}
	out := WaveTrendTurn{Kind: "none", Slope: slope}
	if waveTrendSecondTurnUp(wt1, last) {
		out.Kind = "secondTurnUp"
		return out
	}
	if waveTrendTurnUpAt(wt1, last) {
		out.Kind = "turnUp"
		return out
	}
	if waveTrendFlat(wt1, last, zone) {
		out.Kind = "flat"
	}
	return out
}

func waveTrendSlope(wt1 []float64, i int) (float64, bool) {
	if i < 1 || i >= len(wt1) {
		return 0, false
	}
	if math.IsNaN(wt1[i]) || math.IsNaN(wt1[i-1]) || math.IsInf(wt1[i], 0) || math.IsInf(wt1[i-1], 0) {
		return 0, false
	}
	return wt1[i] - wt1[i-1], true
}

func waveTrendTurnUpAt(wt1 []float64, i int) bool {
	prev, okPrev := waveTrendSlope(wt1, i-1)
	cur, okCur := waveTrendSlope(wt1, i)
	return okPrev && okCur && prev <= 0 && cur > 0
}

func waveTrendSecondTurnUp(wt1 []float64, last int) bool {
	if !waveTrendTurnUpAt(wt1, last) {
		return false
	}
	start := last - waveTrendTurnLookback
	if start < 2 {
		start = 2
	}
	prevTurn := -1
	for i := start; i < last; i++ {
		if waveTrendTurnUpAt(wt1, i) {
			prevTurn = i
		}
	}
	if prevTurn < 0 {
		return false
	}
	for i := prevTurn + 1; i < last; i++ {
		slope, ok := waveTrendSlope(wt1, i)
		if ok && slope < 0 {
			return true
		}
	}
	return false
}

func waveTrendFlat(wt1 []float64, last int, zone string) bool {
	cur, okCur := waveTrendSlope(wt1, last)
	prev, okPrev := waveTrendSlope(wt1, last-1)
	if !okCur || !okPrev || math.Abs(cur) > waveTrendFlatSlope {
		return false
	}
	rising := zone == "overbought" || (zone == "" && wt1[last] > 0)
	from := last - 4
	if from < 1 {
		from = 1
	}
	if rising {
		if !(prev > 0 && cur < prev) {
			return false
		}
		peak := prev
		for i := from; i < last; i++ {
			slope, ok := waveTrendSlope(wt1, i)
			if ok && slope > peak {
				peak = slope
			}
		}
		return peak >= waveTrendFlatSlope
	}
	if !(prev < 0 && cur > prev) {
		return false
	}
	trough := prev
	for i := from; i < last; i++ {
		slope, ok := waveTrendSlope(wt1, i)
		if ok && slope < trough {
			trough = slope
		}
	}
	return trough <= -waveTrendFlatSlope
}

const waveTrendReboundLookback = 20

// WaveTrendRebound 超卖反弹观察用的价格位置。
// Drawdown 是近 lookback 根最高价到最新收盘的回撤百分比；NewLow 表示最新收盘仍是近 10 根最低收盘。
type WaveTrendRebound struct {
	Drawdown float64
	NewLow   bool
	Score    int
}

// MeasureWaveTrendRebound 计算回撤和是否仍在创新低。
func MeasureWaveTrendRebound(highs, closes []float64) WaveTrendRebound {
	out := WaveTrendRebound{}
	n := len(closes)
	if n == 0 || len(highs) != n {
		return out
	}
	last := n - 1
	start := last - waveTrendReboundLookback + 1
	if start < 0 {
		start = 0
	}
	hi := highs[start]
	for i := start; i <= last; i++ {
		if highs[i] > hi {
			hi = highs[i]
		}
	}
	if hi > 0 {
		out.Drawdown = (hi - closes[last]) / hi * 100
	}
	lowStart := last - 9
	if lowStart < 0 {
		lowStart = 0
	}
	out.NewLow = true
	for i := lowStart; i < last; i++ {
		if closes[i] < closes[last] {
			out.NewLow = false
			break
		}
	}
	return out
}

// WaveTrendLimitPct 按名称、市场和代码给出涨跌停幅度，供反弹过滤和打分共用。
func WaveTrendLimitPct(name, market, code string) float64 {
	if waveTrendRiskName(name) {
		return 4.8
	}
	code = strings.TrimSpace(code)
	market = strings.ToUpper(strings.TrimSpace(market))
	if market == "BJ" || strings.HasPrefix(code, "8") || strings.HasPrefix(code, "4") || strings.HasPrefix(code, "92") {
		return 29.5
	}
	if strings.HasPrefix(code, "300") || strings.HasPrefix(code, "301") || strings.HasPrefix(code, "688") {
		return 19.5
	}
	return 9.5
}

// MeasureWaveTrendVolRatio 最新成交量相对前 20 根均量的倍数。均量不足时返回 0。
func MeasureWaveTrendVolRatio(vols []float64) float64 {
	n := len(vols)
	if n < 6 {
		return 0
	}
	last := n - 1
	start := last - 20
	if start < 0 {
		start = 0
	}
	sum := 0.0
	count := 0
	for i := start; i < last; i++ {
		if vols[i] > 0 {
			sum += vols[i]
			count++
		}
	}
	if count == 0 || vols[last] <= 0 {
		return 0
	}
	return vols[last] / (sum / float64(count))
}

// ScoreWaveTrendRebound 给超卖反弹候选打分。超买、仍在下跌、ST 和低价股得分更低。
func ScoreWaveTrendRebound(zone, turn, cross, name string, wt1, close, pct, drawdown, volRatio, limitPct float64, newLow bool) int {
	if zone != "oversold" {
		return 0
	}
	score := 0
	switch turn {
	case "secondTurnUp":
		score += 30
	case "turnUp":
		score += 22
	case "flat":
		score += 14
	default:
		return 0
	}
	if cross == "golden" {
		score += 8
	}
	if wt1 <= -60 {
		score += 6
	}
	if wt1 < -85 {
		score -= 8
	}
	switch {
	case drawdown >= 15 && drawdown <= 35:
		score += 10
	case drawdown >= 8 && drawdown < 15:
		score += 4
	case drawdown > 35 && drawdown <= 50:
		score += 4
	case drawdown > 50:
		score -= 6
	}
	if close > 0 && close < 3 {
		score -= 20
	} else if close >= 5 {
		score += 4
	}
	if waveTrendRiskName(name) {
		score -= 30
	}
	if limitPct <= 0 {
		limitPct = 9.5
	}
	if pct <= -limitPct {
		score -= 15
	}
	if pct >= limitPct*0.7 {
		score -= 6
	}
	if newLow {
		score -= 10
	} else if pct > 0 {
		score += 4
	}
	if volRatio >= 1.3 && pct > 0 {
		score += 6
	} else if volRatio > 0 && volRatio < 0.6 && pct < 0 {
		score -= 4
	}
	if score < 0 {
		return 0
	}
	return score
}

func waveTrendRiskName(name string) bool {
	upper := strings.ToUpper(strings.ReplaceAll(name, " ", ""))
	return strings.Contains(upper, "ST")
}

func smaFinite(values []float64, period int) []float64 {
	out := nanSeries(len(values))
	start := firstFinite(values)
	if start < 0 || len(values)-start < period {
		return out
	}
	sub := values[start:]
	for _, v := range sub {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return out
		}
	}
	sma := SMA(sub, period)
	copy(out[start:], sma)
	return out
}
