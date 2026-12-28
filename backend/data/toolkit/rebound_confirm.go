package toolkit

import (
	"math"
)

// ReboundConfirm 超卖反弹的多指标共振结果。标签与前端 TradingView 指标口径对齐。
type ReboundConfirm struct {
	Tags  []string
	Count int
}

// ClassifyReboundConfirms 在最新已收盘 K 线上检查反弹共振。
// 只使用已经确认的摆动和缺口，避免用到尚未走完的右侧确认。
func ClassifyReboundConfirms(opens, highs, lows, closes []float64) ReboundConfirm {
	out := ReboundConfirm{Tags: []string{}}
	n := len(closes)
	if n < 30 || len(opens) != n || len(highs) != n || len(lows) != n {
		return out
	}
	if vixFixPanic(lows, closes, 3) {
		out.Tags = append(out.Tags, "恐慌底")
	}
	if liquiditySweepReclaim(opens, highs, lows, closes, 5, 5) {
		out.Tags = append(out.Tags, "扫低收回")
	}
	if structureTurnUp(highs, lows, closes, 5) {
		out.Tags = append(out.Tags, "结构转多")
	}
	if nearSupportChannel(highs, lows, closes) {
		out.Tags = append(out.Tags, "支撑附近")
	}
	if bullishFVGSupport(highs, lows, closes, 30) {
		out.Tags = append(out.Tags, "看涨FVG")
	}
	if qqeTurnUp(closes, 3) {
		out.Tags = append(out.Tags, "QQE转强")
	}
	if sslReclaim(highs, lows, closes, 3) {
		out.Tags = append(out.Tags, "SSL收回")
	}
	if chandelierFlipLong(highs, lows, closes, 3) {
		out.Tags = append(out.Tags, "吊灯翻多")
	}
	out.Count = len(out.Tags)
	return out
}

// ApplyReboundConfirmScore 把共振项加进反弹分。基础分为 0 时不加，避免仍在下跌的票被抬上来。
func ApplyReboundConfirmScore(score int, confirm ReboundConfirm) int {
	if score <= 0 || confirm.Count == 0 {
		return score
	}
	weight := map[string]int{
		"恐慌底":   7,
		"扫低收回":  8,
		"结构转多":  6,
		"支撑附近":  5,
		"看涨FVG": 5,
		"QQE转强": 5,
		"SSL收回": 4,
		"吊灯翻多":  4,
	}
	for _, tag := range confirm.Tags {
		score += weight[tag]
	}
	if confirm.Count >= 2 {
		score += 6
	}
	if confirm.Count >= 4 {
		score += 4
	}
	return score
}

func rsiSeries(closes []float64, period int) []float64 {
	out := nanSeries(len(closes))
	if len(closes) == 0 {
		return out
	}
	r, _ := TA.RSI(0, len(closes)-1, closes, period, out)
	return AlignTA(r, out)
}

func atrSeries(highs, lows, closes []float64, period int) []float64 {
	out := nanSeries(len(closes))
	if len(closes) == 0 {
		return out
	}
	r, _ := TA.ATR(0, len(closes)-1, highs, lows, closes, period, out)
	return AlignTA(r, out)
}

func finite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func vixFixPanic(lows, closes []float64, recent int) bool {
	n := len(closes)
	const pd, bbl, lb = 22, 20, 50
	const mult, ph = 2.0, 0.85
	if n < pd+bbl {
		return false
	}
	wvf := nanSeries(n)
	for i := pd - 1; i < n; i++ {
		hh := closes[i]
		for j := i - pd + 1; j <= i; j++ {
			if closes[j] > hh {
				hh = closes[j]
			}
		}
		if hh > 0 {
			wvf[i] = (hh - lows[i]) / hh * 100
		}
	}
	mid := smaFinite(wvf, bbl)
	sd := rollingStdevFinite(wvf, bbl)
	from := n - recent
	if from < 0 {
		from = 0
	}
	for i := from; i < n; i++ {
		if !finite(wvf[i]) {
			continue
		}
		alert := false
		if finite(mid[i]) && finite(sd[i]) && wvf[i] >= mid[i]+mult*sd[i] {
			alert = true
		}
		if i >= lb-1 {
			mx := wvf[i]
			ok := true
			for j := i - lb + 1; j <= i; j++ {
				if !finite(wvf[j]) {
					ok = false
					break
				}
				if wvf[j] > mx {
					mx = wvf[j]
				}
			}
			if ok && wvf[i] >= mx*ph {
				alert = true
			}
		}
		if alert {
			return true
		}
	}
	return false
}

func rollingStdevFinite(values []float64, period int) []float64 {
	out := nanSeries(len(values))
	start := firstFinite(values)
	if start < 0 || len(values)-start < period {
		return out
	}
	for i := start + period - 1; i < len(values); i++ {
		sum := 0.0
		ok := true
		for j := i - period + 1; j <= i; j++ {
			if !finite(values[j]) {
				ok = false
				break
			}
			sum += values[j]
		}
		if !ok {
			continue
		}
		mean := sum / float64(period)
		varSum := 0.0
		for j := i - period + 1; j <= i; j++ {
			d := values[j] - mean
			varSum += d * d
		}
		out[i] = math.Sqrt(varSum / float64(period))
	}
	return out
}

type liqZone struct {
	idx, sweepIdx int
	top, bot      float64
	bull, swept   bool
}

func liquiditySweepReclaim(opens, highs, lows, closes []float64, swingLen, recent int) bool {
	n := len(closes)
	if n < swingLen*2+3 {
		return false
	}
	last := n - 1
	for i := swingLen; i < n-swingLen; i++ {
		isLow := true
		for j := 1; j <= swingLen; j++ {
			if lows[i] >= lows[i-j] || lows[i] >= lows[i+j] {
				isLow = false
				break
			}
		}
		if !isLow {
			continue
		}
		top := math.Min(opens[i], closes[i])
		if top < lows[i] {
			top = lows[i]
		}
		z := liqZone{idx: i, top: top, bot: lows[i], bull: true, sweepIdx: -1}
		for k := i + swingLen + 1; k < n; k++ {
			if lows[k] < z.bot {
				z.swept = true
				z.sweepIdx = k
				break
			}
		}
		if z.swept && z.sweepIdx >= last-recent+1 && closes[last] > z.bot {
			return true
		}
	}
	return false
}

func structureTurnUp(highs, lows, closes []float64, swingLen int) bool {
	n := len(closes)
	if n < swingLen*2+3 {
		return false
	}
	lastHigh, lastLow := -1, -1
	for i := swingLen; i < n-swingLen; i++ {
		isHigh, isLow := true, true
		for j := 1; j <= swingLen; j++ {
			if highs[i] <= highs[i-j] || highs[i] <= highs[i+j] {
				isHigh = false
			}
			if lows[i] >= lows[i-j] || lows[i] >= lows[i+j] {
				isLow = false
			}
		}
		if isHigh {
			lastHigh = i
		}
		if isLow {
			lastLow = i
		}
	}
	if lastHigh < 0 || lastLow < 0 || lastLow < lastHigh {
		return false
	}
	return closes[n-1] > highs[lastHigh]
}

func nearSupportChannel(highs, lows, closes []float64) bool {
	n := len(closes)
	if n < 25 {
		return false
	}
	channels := srChannels(highs, lows, 10, 10, 6, 290)
	if len(channels) == 0 {
		return false
	}
	close := closes[n-1]
	for _, ch := range channels {
		if close >= ch.bot*0.988 && close <= ch.top*1.012 && ch.bot <= close*1.01 {
			return true
		}
	}
	return false
}

type srChannel struct {
	top, bot float64
	strength int
}

func srChannels(highs, lows []float64, pivotLen int, channelPct float64, maxChannels, lookback int) []srChannel {
	n := len(highs)
	from := n - lookback
	if from < 0 {
		from = 0
	}
	type pivot struct {
		idx   int
		price float64
	}
	var pivots []pivot
	for i := pivotLen; i < n-pivotLen; i++ {
		isHigh, isLow := true, true
		for j := 1; j <= pivotLen; j++ {
			if highs[i] <= highs[i-j] || highs[i] < highs[i+j] {
				isHigh = false
			}
			if lows[i] >= lows[i-j] || lows[i] > lows[i+j] {
				isLow = false
			}
		}
		if i < from {
			continue
		}
		if isHigh {
			pivots = append(pivots, pivot{idx: i, price: highs[i]})
		}
		if isLow {
			pivots = append(pivots, pivot{idx: i, price: lows[i]})
		}
	}
	if len(pivots) == 0 {
		return nil
	}
	hh, ll := highs[0], lows[0]
	rangeFrom := n - 300
	if rangeFrom < 0 {
		rangeFrom = 0
	}
	for i := rangeFrom; i < n; i++ {
		if highs[i] > hh {
			hh = highs[i]
		}
		if lows[i] < ll {
			ll = lows[i]
		}
	}
	width := (hh - ll) * channelPct / 100
	if width <= 0 {
		width = 1e-9
	}
	var candidates []srChannel
	for i := range pivots {
		hi, lo := pivots[i].price, pivots[i].price
		strength := 0
		for j := range pivots {
			if math.Abs(pivots[j].price-pivots[i].price) <= width || (pivots[j].price <= hi && pivots[j].price >= lo) {
				nextHi := math.Max(hi, pivots[j].price)
				nextLo := math.Min(lo, pivots[j].price)
				if nextHi-nextLo <= width {
					hi, lo = nextHi, nextLo
					strength++
				}
			}
		}
		if strength >= 2 {
			candidates = append(candidates, srChannel{top: hi, bot: lo, strength: strength})
		}
	}
	for i := 0; i < len(candidates); i++ {
		for j := i + 1; j < len(candidates); j++ {
			if candidates[j].strength > candidates[i].strength || (candidates[j].strength == candidates[i].strength && candidates[j].top < candidates[i].top) {
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
		}
	}
	var channels []srChannel
	for _, c := range candidates {
		overlap := false
		for _, ch := range channels {
			if !(c.top < ch.bot || c.bot > ch.top) {
				overlap = true
				break
			}
		}
		if overlap {
			continue
		}
		channels = append(channels, c)
		if len(channels) >= maxChannels {
			break
		}
	}
	return channels
}

func bullishFVGSupport(highs, lows, closes []float64, lookback int) bool {
	n := len(closes)
	if n < 4 {
		return false
	}
	close := closes[n-1]
	start := n - lookback
	if start < 2 {
		start = 2
	}
	for i := start; i < n; i++ {
		top, bot := lows[i], highs[i-2]
		if top <= bot {
			continue
		}
		mitigated := false
		for k := i + 1; k < n; k++ {
			if lows[k] <= bot {
				mitigated = true
				break
			}
		}
		if mitigated {
			continue
		}
		if close >= bot*0.99 && close <= top*1.02 {
			return true
		}
	}
	return false
}

func qqeTurnUp(closes []float64, recent int) bool {
	n := len(closes)
	if n < 40 {
		return false
	}
	rsi := rsiSeries(closes, 14)
	rsiMa := emaFinite(rsi, 5)
	wilders := 14*2 - 1
	atrRsi := nanSeries(n)
	for i := 1; i < n; i++ {
		if finite(rsiMa[i]) && finite(rsiMa[i-1]) {
			atrRsi[i] = math.Abs(rsiMa[i] - rsiMa[i-1])
		}
	}
	maAtr := emaFinite(atrRsi, wilders)
	dar := emaFinite(maAtr, wilders)
	direction := make([]int, n)
	longband, shortband := 0.0, 0.0
	trend := 1
	started := false
	for i := 0; i < n; i++ {
		if !finite(rsiMa[i]) || !finite(dar[i]) {
			continue
		}
		band := dar[i] * 4.236
		newLong := rsiMa[i] - band
		newShort := rsiMa[i] + band
		if !started {
			longband, shortband = newLong, newShort
			started = true
		} else {
			prevRsi := rsiMa[i-1]
			prevLong, prevShort := longband, shortband
			if finite(prevRsi) && prevRsi > prevLong && rsiMa[i] > prevLong {
				longband = math.Max(prevLong, newLong)
			} else {
				longband = newLong
			}
			if finite(prevRsi) && prevRsi < prevShort && rsiMa[i] < prevShort {
				shortband = math.Min(prevShort, newShort)
			} else {
				shortband = newShort
			}
			if finite(prevRsi) && prevRsi <= prevShort && rsiMa[i] > prevShort {
				trend = 1
			} else if finite(prevRsi) && prevRsi >= prevLong && rsiMa[i] < prevLong {
				trend = -1
			}
		}
		direction[i] = trend
	}
	last := n - 1
	if direction[last] != 1 {
		return false
	}
	from := last - recent
	if from < 1 {
		from = 1
	}
	for i := from; i <= last; i++ {
		if direction[i] == 1 && direction[i-1] == -1 {
			return true
		}
	}
	return finite(rsiMa[last]) && finite(rsiMa[last-1]) && rsiMa[last] > rsiMa[last-1] && rsiMa[last] < 45
}

func sslReclaim(highs, lows, closes []float64, recent int) bool {
	n := len(closes)
	smaHigh := SMA(highs, 10)
	smaLow := SMA(lows, 10)
	state := 0
	hlv := make([]int, n)
	for i := 0; i < n; i++ {
		if !finite(smaHigh[i]) || !finite(smaLow[i]) {
			continue
		}
		if closes[i] > smaHigh[i] {
			state = 1
		} else if closes[i] < smaLow[i] {
			state = -1
		}
		hlv[i] = state
	}
	last := n - 1
	from := last - recent + 1
	if from < 1 {
		from = 1
	}
	for i := from; i <= last; i++ {
		if hlv[i] == 1 && hlv[i-1] == -1 {
			return true
		}
		if finite(smaLow[i]) && finite(smaLow[i-1]) && closes[i] > smaLow[i] && closes[i-1] <= smaLow[i-1] {
			return true
		}
	}
	return false
}

func chandelierFlipLong(highs, lows, closes []float64, recent int) bool {
	n := len(closes)
	const period = 22
	const multiplier = 3.0
	if n < period+2 {
		return false
	}
	atr := atrSeries(highs, lows, closes, period)
	longStop := nanSeries(n)
	shortStop := nanSeries(n)
	direction := make([]int, n)
	dir := 1
	for i := 0; i < n; i++ {
		if !finite(atr[i]) || i < period-1 {
			continue
		}
		hh, ll := closes[i], closes[i]
		for j := i - period + 1; j <= i; j++ {
			if closes[j] > hh {
				hh = closes[j]
			}
			if closes[j] < ll {
				ll = closes[j]
			}
		}
		ls := hh - multiplier*atr[i]
		ss := ll + multiplier*atr[i]
		if i > 0 && finite(longStop[i-1]) && closes[i-1] > longStop[i-1] {
			ls = math.Max(ls, longStop[i-1])
		}
		if i > 0 && finite(shortStop[i-1]) && closes[i-1] < shortStop[i-1] {
			ss = math.Min(ss, shortStop[i-1])
		}
		longStop[i], shortStop[i] = ls, ss
		longPrev, shortPrev := ls, ss
		if i > 0 && finite(longStop[i-1]) {
			longPrev = longStop[i-1]
		}
		if i > 0 && finite(shortStop[i-1]) {
			shortPrev = shortStop[i-1]
		}
		if closes[i] > shortPrev {
			dir = 1
		} else if closes[i] < longPrev {
			dir = -1
		}
		direction[i] = dir
	}
	last := n - 1
	from := last - recent + 1
	if from < 1 {
		from = 1
	}
	for i := from; i <= last; i++ {
		if direction[i] == 1 && direction[i-1] == -1 {
			return true
		}
	}
	return false
}
