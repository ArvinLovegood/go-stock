package toolkit

import (
	"math"
	"sort"
)

// MASS 指标纯计算，仅依赖 TA-Lib；signal 与 futures 子包共用，故置于不依赖项目内其他包的 toolkit。
//
// Mass Index(9,9,25) 指标算法（纯计算，无行情/网络依赖）。
// 原位于 okx_mass_gate.go；因 A 股爆量回测（mass_backtest.go）与爆量区扫描
//（mass_zone_scanner.go）复用同一算法，故抽包导出。
// OKX 信号自动交易的闸门状态机（行情拉取+缓存+状态判定）在 backend/data/futures
// 包的 mass_gate.go 中，二者口径一致。
//
// 算法：range=high-low → EMA(9) → 再 EMA(9) → 两者比值 → 25 期滚动求和。
// 经典用法：MI 抬升到 27 以上（区间扩张后的「凸起」）再回落到 26.5 以下，视为趋势反转临近；
// 前端 K 线在主图上用琥珀色竖带标出该窗口（见 frontend/src/components/kline/massZonePrimitive.js）。
//
// 阈值自适应：MI 是「单 EMA / 二次 EMA」的比值求和，本身无量纲——绝对波动率（价格高低、振幅宽窄）
// 不再影响它的数值，所以 27/26.5 对绝大多数品种直接可用。不同品种真正的差异在 MI 的分布：
// 区间扩张更持续、跳空更频繁的品种（大量山寨币）MI 长期偏高，固定 27 会被频繁触发而几乎持续拦截；
// 低波动品种/短周期（如 1 分钟线的横盘合约）MI 长期低于 27，固定 27 则一个窗口都抓不到。
// 因此进入线取「该品种自身 MI 历史的 90% 分位」，离开线固定低 0.5（保留迟滞防止窗口抖动），
// 并把进入线钳制在 [24, 31]：上限防极端品种把线抬到永不触发，下限 24 防止过度灵敏把噪声当信号；
// 样本不足时回退 27/26.5。

const (
	// MassEnter / MassExit 经典阈值，同时作为样本不足时的回退值（带 0.5 迟滞）。
	MassEnter = 27.0
	MassExit  = 26.5
	// MassCoolBars 反转确认（MI 回落到离开线以下）之后仍拦截的根数：
	// 给转折留出确认时间，避免在回落的同一根上按旧趋势开仓。
	MassCoolBars = 2
	// MassEmaPeriod / MassSumPeriod 与前端 massIndexValues(highs, lows) 的默认参数一致。
	MassEmaPeriod = 9
	MassSumPeriod = 25

	// MassQuantile 进入线取自身 MI 历史的分位点。
	MassQuantile = 0.90
	// MassHysteresis 离开线 = 进入线 − 该值（与经典 27/26.5 的 0.5 间隔一致）。
	MassHysteresis = 0.5
	// MassMinEnter / MassMaxEnter 进入线钳制区间：上限防止极端品种把线抬到
	// 永不触发的失效高度；下限 24 保证低波动品种也能出信号，又不至于把常态 MI
	// （25 附近）整段都判成窗口。
	MassMinEnter = 24.0
	MassMaxEnter = 31.0
	// MassMinSamples 有效 MI 样本数低于该值时回退固定阈值（分位数在小样本上不可靠）。
	MassMinSamples = 120
)

// MassIndex 与前端 massIndexValues 同口径，由 TA-Lib 的 MASSI(9,25) 计算。
// 返回值与输入等长，用 0 表示「该根无效」（预热不足，或求和窗口内没有振幅）——正常 MI 为正数，不会混淆。
func MassIndex(highs, lows []float64) []float64 {
	n := len(highs)
	mass, out := make([]float64, n), make([]float64, n)
	r, _ := TA.MASSI(0, n-1, highs, lows, MassEmaPeriod, MassSumPeriod, out)
	copy(mass[r.BegIdx:], out[:r.NBElement])
	for i, still := 0, 0; i < n; i++ {
		still++
		if highs[i] > lows[i] {
			still = 0
		}
		if still >= MassSumPeriod {
			mass[i] = 0
		}
	}
	return mass
}

// MassAdaptiveThresholds 按 MI 历史分布给出该品种的进入/离开阈值：
// 进入线 = MI 的 90% 分位（钳制在 [24, 31]），离开线 = 进入线 − 0.5；
// 有效样本不足（MassMinSamples）时回退经典 27/26.5。
func MassAdaptiveThresholds(mass []float64) (enter, exit float64) {
	vals := make([]float64, 0, len(mass))
	for _, v := range mass {
		if v > 0 {
			vals = append(vals, v)
		}
	}
	if len(vals) < MassMinSamples {
		return MassEnter, MassExit
	}
	sort.Float64s(vals)
	enter = MassQuantileValue(vals, MassQuantile)
	if enter < MassMinEnter {
		enter = MassMinEnter
	}
	if enter > MassMaxEnter {
		enter = MassMaxEnter
	}
	exit = enter - MassHysteresis
	return enter, exit
}

// MassQuantileValue 最近秩法分位数（p ∈ (0,1]），sorted 必须已升序。
func MassQuantileValue(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	idx := int(math.Ceil(p*float64(len(sorted)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(sorted) {
		idx = len(sorted) - 1
	}
	return sorted[idx]
}

// MassTailState 从 MI 序列尾部判定闸门状态：
//   - 末尾仍处于凸起（进入过 ≥ enter 且尚未 < exit）→ 1（窗口进行中）；
//   - 末尾刚跌破 exit，且距确认根不足 coolBars 根 → 2（冷却期）；
//   - 其余（从未凸起 / 已冷却结束）→ 0（正常放行）。
func MassTailState(mass []float64, enter, exit float64, coolBars int) int {
	inWindow := false
	lastExit := -1
	lastValid := -1
	for i, v := range mass {
		if v <= 0 {
			continue
		}
		lastValid = i
		if !inWindow {
			if v >= enter {
				inWindow = true
			}
			continue
		}
		if v < exit {
			inWindow = false
			lastExit = i
		}
	}
	switch {
	case lastValid < 0:
		return 0
	case inWindow:
		return 1
	case lastExit >= 0 && lastValid-lastExit < coolBars:
		return 2
	default:
		return 0
	}
}
