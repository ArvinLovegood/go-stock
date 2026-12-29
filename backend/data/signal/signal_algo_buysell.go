package signal

import (
	"math"
	"strings"

	toolkit "go-stock/backend/data/toolkit"
)

// 主算法：14+4 路共振打分（基础路与 buySellPointsValues 同口径）（从 signal_algo.go 拆分，同包，函数体逐字保留）

// ---- 主算法：14+4 路共振打分（基础路与 buySellPointsValues 同口径，扩展路见文件头注释） ----

// BuySellPointsOptions 买卖点算法参数（默认值对应 TS 版）
type BuySellPointsOptions struct {
	MinScore   float64  // 命中最少信号路数（满分 15；启用扩展维度时按 19/15 等比放大）
	MinGroups  int      // 需覆盖的信号组数
	MinGap     int      // 同类聚类间距
	Window     int      // 买点共振累计窗口
	SellWindow int      // 卖点共振累计窗口
	DayKeys    []string // 交易日键（分钟周期传入以启用当日累计均价线；日K传入以启用多周期共振）
	Intraday   bool     // 是否分钟周期（分时不启用 MA20/CHOP/ATR 等门控，也不启用扩展维度）
	// ---- 扩展维度数据（仅日K类周期使用；缺失/等长不满足时对应维度静默跳过）----
	Opens         []float64 // 开盘价序列（K线形态/获利盘/多周期需要）
	Amounts       []float64 // 成交额序列（元，获利盘锚点需要）
	TurnoverRates []float64 // 换手率序列（小数 0~1，获利盘衰减需要；全 0 时该维度跳过）
	// Routes 参与共振的路由 id。空 = 全部 15 路加日K扩展维度，不含可选的 waveTrend。
	// Mode：score=分数门槛，any=任一路命中，all=所选路由在窗口内齐备。
	Routes []string
	Mode   string
}

// BuySellPoint 单个买卖点
type BuySellPoint struct {
	I       int      `json:"i"`       // 信号所在 K 线下标
	Price   float64  `json:"price"`   // 信号价（买=low / 卖=high）
	Score   float64  `json:"score"`   // 命中路数（0-15；启用扩展维度时 0-19）
	Reasons []string `json:"reasons"` // 命中信号名
}

// 信号命中：组别 + 名称 + 权重
type signalHit struct {
	group  int
	label  string
	weight float64
	route  string
}

type windowHits struct {
	score   float64
	groups  int
	reasons []string
	routes  map[string]bool
}

// collectWindowHits 累计窗口内的命中：按信号名去重，返回得分/组数/理由。
// active 非空时只统计这些路由；没有路由 id 的扩展维度在指定路由时不计入。
func collectWindowHits(hitsByBar [][]signalHit, i, w int, active map[string]bool) windowHits {
	labels := map[string]signalHit{}
	order := []string{}
	for k := i - w + 1; k <= i; k++ {
		if k < 0 {
			continue
		}
		for _, h := range hitsByBar[k] {
			if len(active) > 0 && (h.route == "" || !active[h.route]) {
				continue
			}
			if _, ok := labels[h.label]; !ok {
				labels[h.label] = h
				order = append(order, h.label)
			}
		}
	}
	groupSet := map[int]bool{}
	routes := map[string]bool{}
	score := 0.0
	for _, label := range order {
		h := labels[label]
		groupSet[h.group] = true
		score += h.weight
		if h.route != "" {
			routes[h.route] = true
		}
	}
	return windowHits{score: math.Round(score*100) / 100, groups: len(groupSet), reasons: order, routes: routes}
}

type signalCluster struct {
	buy     bool
	start   int
	end     int
	score   float64
	reasons []string
}

type candSignal struct {
	i      int
	score  float64
	groups int
	// windowHits 内嵌
	reasons []string
}

// buildClusters 时序聚类：minGap 根以内的同类候选归为一簇
func buildClusters(cands []candSignal, buy bool, minGap int, out *[]signalCluster) {
	var cur *signalCluster
	for _, c := range cands {
		if cur == nil || c.i-cur.end > minGap {
			if cur != nil {
				*out = append(*out, *cur)
			}
			cur = &signalCluster{buy: buy, start: c.i, end: c.i, score: c.score, reasons: c.reasons}
		} else {
			cur.end = c.i
		}
	}
	if cur != nil {
		*out = append(*out, *cur)
	}
}

// BuySellPointsValues 买卖点共振检测（纯因果，无未来函数）。
// 返回簇起点下标的买/卖信号列表，口径与前端 calc.ts buySellPointsValues 完全一致。
func BuySellPointsValues(highs, lows, closes, vols []float64, opts *BuySellPointsOptions) (buys, sells []BuySellPoint) {
	length := len(closes)
	buys, sells = []BuySellPoint{}, []BuySellPoint{}
	if length < 30 {
		return
	}
	o := BuySellPointsOptions{MinScore: 6, MinGroups: 2, MinGap: 5, Window: 4, SellWindow: 2}
	if opts != nil {
		if opts.MinScore > 0 {
			o.MinScore = opts.MinScore
		}
		if opts.MinGroups > 0 {
			o.MinGroups = opts.MinGroups
		}
		if opts.MinGap > 0 {
			o.MinGap = opts.MinGap
		}
		if opts.Window > 0 {
			o.Window = opts.Window
		}
		if opts.SellWindow > 0 {
			o.SellWindow = opts.SellWindow
		}
		o.DayKeys = opts.DayKeys
		o.Intraday = opts.Intraday
		o.Opens = opts.Opens
		o.Amounts = opts.Amounts
		o.TurnoverRates = opts.TurnoverRates
		o.Routes = opts.Routes
		o.Mode = opts.Mode
	}

	rsi := rsiValues(closes, 14)
	kk, dd := kdjBundle(highs, lows, closes, 9)
	dif, dea := macdBundle(closes)
	temaVel := temaVelocity(highs, lows, closes, 21, 3)
	trixSlope := trixSlopeValues(closes, 15)
	cci := cciValues(highs, lows, closes, 20)
	adx, diP, diM := adxBundle(highs, lows, closes, 14)
	var vwap []float64
	if o.Intraday && len(o.DayKeys) == length {
		vwap = cumulativeVwapByDay(highs, lows, closes, vols, o.DayKeys, 5)
	} else {
		vwap = vwapValues(highs, lows, closes, vols, 20)
	}
	volMa := smaValues(vols, 5)
	donUpper, donLower := donchianChannel(highs, lows, 20)
	mfi := mfiValues(highs, lows, closes, vols, 14)
	cmf := cmfValues(highs, lows, closes, vols, 20)
	stDir := supertrendDirection(highs, lows, closes, 10, 3)
	bbi := bbiValues(closes)

	// 第 15 路：SMI 区域买卖点（摆动区组，对应 calc.ts smiZone）——
	// 阈值逐根滚动窗口以 i 结尾、信号为顺序状态机，均纯因果，无未来函数
	smi, smiSignal := smiValues(highs, lows, closes, 14, 3, 3)
	smiBottoms, smiTops := smiZoneThresholds(smi)
	smiBuys, smiSells := computeSmiSignals(smi, smiSignal, smiBottoms, smiTops, 10)
	smiBuySet := make(map[int]bool, len(smiBuys))
	for _, i := range smiBuys {
		smiBuySet[i] = true
	}
	smiSellSet := make(map[int]bool, len(smiSells))
	for _, i := range smiSells {
		smiSellSet[i] = true
	}

	// WaveTrend(10,21,4) 极值交叉：只在路由显式包含 waveTrend 时计算，避免改默认 15 路口径。
	wantWave := false
	for _, id := range o.Routes {
		if strings.TrimSpace(id) == "waveTrend" {
			wantWave = true
			break
		}
	}
	var wt1, wt2 []float64
	if wantWave {
		wt1, wt2 = toolkit.WaveTrend(highs, lows, closes, 10, 21, 4)
	}

	// ---- 扩展评分维度（仅日K类周期；数据缺失的维度静默跳过，不阻塞其他维度） ----
	extOn := !o.Intraday && len(o.Opens) == length
	var bias6 []float64
	var bullPat, bearPat map[int]string
	var profitRatio []float64
	var mtfScores []float64
	if extOn {
		bias6 = biasValues(closes, 6)
		bullSlice, bearSlice := candlePatternsValues(o.Opens, highs, lows, closes)
		bullPat, bearPat = map[int]string{}, map[int]string{}
		for _, p := range bullSlice {
			bullPat[p.idx] = p.name
		}
		for _, p := range bearSlice {
			bearPat[p.idx] = p.name
		}
		if len(o.Amounts) == length && len(o.TurnoverRates) == length {
			hasTurn := false
			for _, t := range o.TurnoverRates {
				if t > 0 {
					hasTurn = true
					break
				}
			}
			if hasTurn {
				profitRatio = profitRatioSeries(o.Opens, highs, lows, closes, vols, o.Amounts, o.TurnoverRates, 50)
			}
		}
		if len(o.DayKeys) == length {
			mtfScores = mtfScoreSeries(o.Opens, highs, lows, closes, o.DayKeys)
		}
		// 19 路满分：命中门限按 19/15 等比放大，保持灵敏/标准/严格档位的原有筛选强度（4/6/7 → 5/8/9）
		if o.MinScore > 0 {
			o.MinScore = math.Round(o.MinScore * 19.0 / 15.0)
		}
	}

	crossUp := func(arr []float64, i int, lv float64) bool {
		return i > 0 && !isNaN(arr[i]) && !isNaN(arr[i-1]) && arr[i] > lv && arr[i-1] <= lv
	}
	crossDown := func(arr []float64, i int, lv float64) bool {
		return i > 0 && !isNaN(arr[i]) && !isNaN(arr[i-1]) && arr[i] < lv && arr[i-1] >= lv
	}
	slopeUp := func(i int) bool {
		return i > 0 && !isNaN(temaVel[i]) && !isNaN(temaVel[i-1]) && temaVel[i] > 0 && temaVel[i-1] <= 0
	}
	slopeDown := func(i int) bool {
		return i > 0 && !isNaN(temaVel[i]) && !isNaN(temaVel[i-1]) && temaVel[i] < 0 && temaVel[i-1] >= 0
	}
	trixUp := func(i int) bool {
		return i > 0 && !isNaN(trixSlope[i]) && !isNaN(trixSlope[i-1]) && trixSlope[i] > 0 && trixSlope[i-1] <= 0
	}
	trixDown := func(i int) bool {
		return i > 0 && !isNaN(trixSlope[i]) && !isNaN(trixSlope[i-1]) && trixSlope[i] < 0 && trixSlope[i-1] >= 0
	}
	adxUpBar := func(i int) bool {
		return i > 0 && !isNaN(adx[i]) && !isNaN(adx[i-1]) && adx[i] > adx[i-1]
	}
	adxDownBar := func(i int) bool {
		return i > 0 && !isNaN(adx[i]) && !isNaN(adx[i-1]) && adx[i] < adx[i-1]
	}
	// 通道含当根，与「上一根的通道值」比较（一次性事件后重新武装）
	donBreakUp := func(i int) bool {
		return i >= 2 && !isNaN(donUpper[i-1]) && !isNaN(donUpper[i-2]) && closes[i] > donUpper[i-1] && closes[i-1] <= donUpper[i-2]
	}
	donBreakDown := func(i int) bool {
		return i >= 2 && !isNaN(donLower[i-1]) && !isNaN(donLower[i-2]) && closes[i] < donLower[i-1] && closes[i-1] >= donLower[i-2]
	}
	stFlipUp := func(i int) bool {
		return i > 0 && stDir[i] == 1 && stDir[i-1] == -1
	}
	stFlipDown := func(i int) bool {
		return i > 0 && stDir[i] == -1 && stDir[i-1] == 1
	}
	bbiUp := func(i int) bool {
		return i > 0 && !isNaN(bbi[i]) && !isNaN(bbi[i-1]) && closes[i] > bbi[i] && closes[i-1] <= bbi[i-1]
	}
	bbiDown := func(i int) bool {
		return i > 0 && !isNaN(bbi[i]) && !isNaN(bbi[i-1]) && closes[i] < bbi[i] && closes[i-1] >= bbi[i-1]
	}

	// 逐根采集命中
	buyHits := make([][]signalHit, length)
	sellHits := make([][]signalHit, length)
	for i := 1; i < length; i++ {
		volOk := !isNaN(volMa[i]) && volMa[i] > 0 && vols[i] > volMa[i]*1.5

		b := []signalHit{}
		if crossUp(rsi, i, 30) {
			b = append(b, signalHit{0, "RSI上穿30", 1, "rsiCross"})
		}
		if !isNaN(kk[i]) && !isNaN(dd[i]) && !isNaN(kk[i-1]) && !isNaN(dd[i-1]) && kk[i] > dd[i] && kk[i-1] <= dd[i-1] && kk[i] < 35 {
			b = append(b, signalHit{0, "KDJ低位金叉", 1, "kdjCross"})
		}
		if crossUp(cci, i, -100) {
			b = append(b, signalHit{0, "CCI回穿-100", 1, "cciCross"})
		}
		if !isNaN(dif[i]) && !isNaN(dea[i]) && !isNaN(dif[i-1]) && !isNaN(dea[i-1]) && dif[i] > dea[i] && dif[i-1] <= dea[i-1] {
			label := "MACD金叉"
			if dif[i] < 0 {
				label = "MACD零轴下金叉"
			}
			b = append(b, signalHit{1, label, 1, "macdCross"})
		}
		if slopeUp(i) {
			b = append(b, signalHit{1, "TEMA斜率转正", 1, "temaSlope"})
		}
		if trixUp(i) {
			b = append(b, signalHit{1, "TRIX斜率转正", 1, "trixSlope"})
		}
		if adxUpBar(i) && diP[i] > diM[i] {
			b = append(b, signalHit{1, "ADX转强(DI+>DI-)", 1, "adxSlope"})
		}
		if i > 0 && !isNaN(vwap[i]) && !isNaN(vwap[i-1]) && closes[i] > vwap[i] && closes[i-1] <= vwap[i-1] {
			if o.Intraday {
				b = append(b, signalHit{2, "收复均价线", 1, "vwapCross"})
			} else {
				b = append(b, signalHit{2, "收复VWAP", 1, "vwapCross"})
			}
		}
		if volOk {
			b = append(b, signalHit{2, "放量", 1, "volSpike"})
		}
		if crossUp(mfi, i, 20) {
			b = append(b, signalHit{2, "MFI上穿20", 1, "mfiCross"})
		}
		if crossUp(cmf, i, 0) {
			b = append(b, signalHit{2, "CMF转正", 1, "cmfZero"})
		}
		if donBreakUp(i) {
			b = append(b, signalHit{3, "突破20期高", 1, "donBreak"})
		}
		if stFlipUp(i) {
			b = append(b, signalHit{3, "趋势翻多", 1, "stFlip"})
		}
		if bbiUp(i) {
			b = append(b, signalHit{3, "上穿BBI", 1, "bbiCross"})
		}
		if smiBuySet[i] {
			b = append(b, signalHit{4, "SMI底部区转强", 1, "smiZone"})
		}
		if waveTrendExtremeSide(wt1, wt2, i, 53) == "buy" {
			b = append(b, signalHit{4, "WT超卖金叉", 1, "waveTrend"})
		}
		if extOn {
			if crossUp(bias6, i, -8) {
				b = append(b, signalHit{0, "BIAS超卖回升", 1, ""})
			}
			if name, ok := bullPat[i]; ok {
				b = append(b, signalHit{0, name, 1, ""})
			}
			if profitRatio != nil && crossUp(profitRatio, i, 0.10) {
				b = append(b, signalHit{2, "获利盘回升(超跌)", 1, ""})
			}
			if mtfScores != nil && crossUp(mtfScores, i, 60) {
				b = append(b, signalHit{3, "多周期共振转多", 1, ""})
			}
		}
		buyHits[i] = b

		s := []signalHit{}
		if crossDown(rsi, i, 70) {
			s = append(s, signalHit{0, "RSI下穿70", 1, "rsiCross"})
		}
		if !isNaN(kk[i]) && !isNaN(dd[i]) && !isNaN(kk[i-1]) && !isNaN(dd[i-1]) && kk[i] < dd[i] && kk[i-1] >= dd[i-1] && kk[i] > 65 {
			s = append(s, signalHit{0, "KDJ高位死叉", 1, "kdjCross"})
		}
		if crossDown(cci, i, 100) {
			s = append(s, signalHit{0, "CCI回穿+100", 1, "cciCross"})
		}
		if !isNaN(dif[i]) && !isNaN(dea[i]) && !isNaN(dif[i-1]) && !isNaN(dea[i-1]) && dif[i] < dea[i] && dif[i-1] >= dea[i-1] {
			label := "MACD死叉"
			if dif[i] > 0 {
				label = "MACD零轴上死叉"
			}
			s = append(s, signalHit{1, label, 1, "macdCross"})
		}
		if slopeDown(i) {
			s = append(s, signalHit{1, "TEMA斜率转负", 1, "temaSlope"})
		}
		if trixDown(i) {
			s = append(s, signalHit{1, "TRIX斜率转负", 1, "trixSlope"})
		}
		if adxDownBar(i) && diP[i] < diM[i] {
			s = append(s, signalHit{1, "ADX转弱(DI+<DI-)", 1, "adxSlope"})
		}
		if !isNaN(vwap[i]) && !isNaN(vwap[i-1]) && closes[i] < vwap[i] && closes[i-1] >= vwap[i-1] {
			if o.Intraday {
				s = append(s, signalHit{2, "跌破均价线", 1, "vwapCross"})
			} else {
				s = append(s, signalHit{2, "跌破VWAP", 1, "vwapCross"})
			}
		}
		if volOk {
			s = append(s, signalHit{2, "放量", 1, "volSpike"})
		}
		if crossDown(mfi, i, 80) {
			s = append(s, signalHit{2, "MFI下穿80", 1, "mfiCross"})
		}
		if crossDown(cmf, i, 0) {
			s = append(s, signalHit{2, "CMF转负", 1, "cmfZero"})
		}
		if donBreakDown(i) {
			s = append(s, signalHit{3, "跌破20期低", 1, "donBreak"})
		}
		if stFlipDown(i) {
			s = append(s, signalHit{3, "趋势翻空", 1, "stFlip"})
		}
		if bbiDown(i) {
			s = append(s, signalHit{3, "下穿BBI", 1, "bbiCross"})
		}
		if smiSellSet[i] {
			s = append(s, signalHit{4, "SMI顶部区转弱", 1, "smiZone"})
		}
		if waveTrendExtremeSide(wt1, wt2, i, 53) == "sell" {
			s = append(s, signalHit{4, "WT超买死叉", 1, "waveTrend"})
		}
		if extOn {
			if crossDown(bias6, i, 8) {
				s = append(s, signalHit{0, "BIAS超买回落", 1, ""})
			}
			if name, ok := bearPat[i]; ok {
				s = append(s, signalHit{0, name, 1, ""})
			}
			if profitRatio != nil && crossDown(profitRatio, i, 0.90) {
				s = append(s, signalHit{2, "获利盘回落(抛压)", 1, ""})
			}
			if mtfScores != nil && crossDown(mtfScores, i, 40) {
				s = append(s, signalHit{3, "多周期共振转空", 1, ""})
			}
		}
		sellHits[i] = s
	}

	// 门控（仅日K类周期启用；分时全部放行）
	var ma20, atr14, chop14, ma250, atrRatio []float64
	if !o.Intraday {
		ma20 = smaValues(closes, 20)
		ma250 = smaValues(closes, 250)
		atr14 = atrValues(highs, lows, closes, 14)
		chop14 = chopValues(highs, lows, closes, 14)
		// 滚动 250 根 ATR 均值（不含当根）
		atrRatio = nanSlice(length)
		sum, cnt := 0.0, 0
		for i := 0; i < length; i++ {
			if i > 0 && !isNaN(atr14[i-1]) {
				sum += atr14[i-1]
				cnt++
			}
			drop := i - 1 - 250
			if drop >= 0 && !isNaN(atr14[drop]) {
				sum -= atr14[drop]
				cnt--
			}
			if cnt >= 250 && sum > 0 && !isNaN(atr14[i]) {
				atrRatio[i] = atr14[i] / (sum / float64(cnt))
			}
		}
	}
	trendOk := func(i int, buy bool) bool {
		if ma20 == nil || isNaN(ma20[i]) {
			return true
		}
		if buy {
			return closes[i] > ma20[i]
		}
		return closes[i] < ma20[i]
	}
	const atrVolRatio = 1.3
	calmOk := func(i int) bool {
		if atrRatio == nil || isNaN(atrRatio[i]) {
			return true
		}
		return atrRatio[i] < atrVolRatio
	}
	regimeBuyOk := func(i int) bool {
		if chop14 == nil || isNaN(chop14[i]) {
			return true
		}
		return chop14[i] < 45
	}
	regimeSellOk := func(i int) bool {
		if chop14 == nil || isNaN(chop14[i]) {
			return true
		}
		return chop14[i] < 38.2 || chop14[i] > 61.8
	}
	const (
		buyMomo60Max = 0.15
		buyRsiMin    = 50.0
		buyDma250Min = 0.0
		buyDma250Max = -0.05
		sellRsiMax   = 50.0
	)
	buyQualityOk := func(i int) bool {
		if o.Intraday {
			return true
		}
		var m60 float64 = math.NaN()
		if i >= 60 && closes[i-60] > 0 {
			m60 = closes[i]/closes[i-60] - 1
		}
		var d250 float64 = math.NaN()
		if ma250 != nil && !isNaN(ma250[i]) && ma250[i] > 0 {
			d250 = closes[i]/ma250[i] - 1
		}
		momentumOk := calmOk(i) &&
			(isNaN(m60) || m60 <= buyMomo60Max) &&
			(isNaN(rsi[i]) || rsi[i] >= buyRsiMin) &&
			(isNaN(d250) || d250 >= buyDma250Min)
		contrarianOk := !isNaN(d250) && d250 <= buyDma250Max
		return momentumOk || contrarianOk
	}
	sellConfirmOk := func(i int) bool {
		if o.Intraday {
			return true
		}
		return i > 0 && closes[i] < closes[i-1] && (isNaN(rsi[i]) || rsi[i] <= sellRsiMax)
	}

	// 滚动窗口累计命中 → 共振候选
	w := o.Window
	if w < 1 {
		w = 1
	}
	wSell := o.SellWindow
	if wSell < 1 {
		wSell = 1
	}
	active := map[string]bool{}
	for _, id := range o.Routes {
		if id = strings.TrimSpace(id); id != "" {
			active[id] = true
		}
	}
	needScore := o.MinScore
	needGroups := o.MinGroups
	if o.Mode == "any" {
		needScore = 1
		needGroups = 1
	}
	allRoutesOk := func(got map[string]bool) bool {
		if o.Mode != "all" || len(active) == 0 {
			return true
		}
		for id := range active {
			if !got[id] {
				return false
			}
		}
		return true
	}
	var candBuys, candSells []candSignal
	startIdx := w
	if wSell > startIdx {
		startIdx = wSell
	}
	waveOnly := func(got map[string]bool) bool {
		return len(got) == 1 && got["waveTrend"]
	}
	for i := startIdx; i < length; i++ {
		bh := collectWindowHits(buyHits, i, w, active)
		buyGate := waveOnly(bh.routes) || (trendOk(i, true) && regimeBuyOk(i) && buyQualityOk(i))
		if bh.score >= needScore && bh.groups >= needGroups && allRoutesOk(bh.routes) && buyGate {
			candBuys = append(candBuys, candSignal{i: i, score: bh.score, groups: bh.groups, reasons: bh.reasons})
		}
		sh := collectWindowHits(sellHits, i, wSell, active)
		sellGate := waveOnly(sh.routes) || (trendOk(i, false) && calmOk(i) && regimeSellOk(i) && sellConfirmOk(i))
		if sh.score >= needScore && sh.groups >= needGroups && allRoutesOk(sh.routes) && sellGate {
			candSells = append(candSells, candSignal{i: i, score: sh.score, groups: sh.groups, reasons: sh.reasons})
		}
	}

	// 聚类（同类 minGap 内合并；买卖各自独立，不设跨方向约束）
	clusters := []signalCluster{}
	buildClusters(candBuys, true, o.MinGap, &clusters)
	buildClusters(candSells, false, o.MinGap, &clusters)

	for _, cl := range clusters {
		p := BuySellPoint{I: cl.start, Score: cl.score, Reasons: cl.reasons}
		if cl.buy {
			p.Price = lows[cl.start]
			buys = append(buys, p)
		} else {
			p.Price = highs[cl.start]
			sells = append(sells, p)
		}
	}
	return
}

// waveTrendExtremeSide 与前端 waveTrendExtremeSide 同口径：超卖区金叉=buy，超买区死叉=sell。
func waveTrendExtremeSide(wt1, wt2 []float64, i int, level float64) string {
	if i < 1 || i >= len(wt1) || i >= len(wt2) {
		return ""
	}
	v, s, p1, p2 := wt1[i], wt2[i], wt1[i-1], wt2[i-1]
	if isNaN(v) || isNaN(s) || isNaN(p1) || isNaN(p2) {
		return ""
	}
	if v <= -level && p1 <= p2 && v > s {
		return "buy"
	}
	if v >= level && p1 >= p2 && v < s {
		return "sell"
	}
	return ""
}
