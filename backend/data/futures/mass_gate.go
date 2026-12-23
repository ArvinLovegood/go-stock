package futures

import (
	"sync"
	"time"

	toolkit "go-stock/backend/data/toolkit"
)

// 信号自动交易的 Mass Index 反转闸门（状态机 + 行情拉取 + 缓存）。
// 纯算法（MI 计算/自适应阈值/尾部状态判定）在仅依赖 TA-Lib 的 toolkit 包 mass_index.go，
// A 股爆量回测与爆量区扫描直接复用；本文件只负责 OKX 行情接入。
//
// 该指标只描述「区间扩张是否已衰竭」，本身不指明方向，因此不适合当作方向过滤，
// 而是作为「开仓闸门」：凸起期间与回落确认后的少量根内不开新仓；平仓永远放行，
// 避免只做多/只做空模式下持仓被门控锁死。
//
// 取不到行情（新上市合约预热不足、接口异常）时返回「正常」按不拦截处理，
// 与 okxTrendRegime 的处理一致：行情异常不应把全部信号静默吃掉。

const (
	// okxMassGateTTL 判定结果缓存时长：1H 指标不需要秒级刷新，5 分钟足够。
	okxMassGateTTL = 5 * time.Minute
)

// Mass Index 闸门状态。
const (
	okxMassNormal   = 0 // 正常，放行
	okxMassBulge    = 1 // 反转窗口进行中（MI 已越过进入线，尚未跌破离开线）
	okxMassCooldown = 2 // 反转刚确认（MI 已跌破离开线），仍处冷却期
)

type okxMassGateEntry struct {
	state  int
	enter  float64
	exit   float64
	expiry time.Time
}

var (
	okxMassGateMu    sync.Mutex
	okxMassGateCache = map[string]okxMassGateEntry{}
)

// okxMassGateState 返回该合约自身 1H 的 Mass Index 闸门状态与该合约自适应阈值，结果按合约缓存 5 分钟。
func okxMassGateState(instId string) (state int, enter, exit float64) {
	if instId == "" {
		return okxMassNormal, toolkit.MassEnter, toolkit.MassExit
	}
	okxMassGateMu.Lock()
	if e, ok := okxMassGateCache[instId]; ok && time.Now().Before(e.expiry) {
		okxMassGateMu.Unlock()
		return e.state, e.enter, e.exit
	}
	okxMassGateMu.Unlock()

	state = okxMassNormal
	enter, exit = toolkit.MassEnter, toolkit.MassExit
	highs := make([]float64, 0, 600)
	lows := make([]float64, 0, 600)
	for _, c := range okxMassCandles(instId) {
		// 未收盘的那根不参与计算，否则同分钟反复扫描会出现状态抖动
		if !c.Confirm || c.High <= 0 || c.Low <= 0 {
			continue
		}
		highs = append(highs, c.High)
		lows = append(lows, c.Low)
	}
	if len(highs) > 0 {
		mass := toolkit.MassIndex(highs, lows)
		// 阈值只取决于分布、与当前是否在窗口内无关，故先算阈值再判状态
		enter, exit = toolkit.MassAdaptiveThresholds(mass)
		state = toolkit.MassTailState(mass, enter, exit, toolkit.MassCoolBars)
	}

	okxMassGateMu.Lock()
	okxMassGateCache[instId] = okxMassGateEntry{state: state, enter: enter, exit: exit, expiry: time.Now().Add(okxMassGateTTL)}
	okxMassGateMu.Unlock()
	return state, enter, exit
}

// okxMassCandles 拉取用于 MI 判定的 1H K 线：先取最近 300 根（OKX 上限），
// 已饱和时再按 after 游标往前翻一页，让分位数估计有更多样本；未饱和说明已到上市起点，直接用。
func okxMassCandles(instId string) []OKXCandle {
	recent := GetOKXCandles(instId, "1H", 300, 0)
	if len(recent) == 0 {
		return nil
	}
	if len(recent) < 300 {
		return recent
	}
	older := GetOKXCandles(instId, "1H", 300, recent[0].Ts)
	if len(older) == 0 {
		return recent
	}
	out := make([]OKXCandle, 0, len(older)+len(recent))
	out = append(out, older...)
	out = append(out, recent...)
	return out
}
