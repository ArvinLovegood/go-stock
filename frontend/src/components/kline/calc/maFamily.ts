// 均线族衍生指标（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { ad, adosc, alligator, ao, chop, coppock, eri, hma, massi, mom, roc, smi, tema, trix, ulcer } from 'ta-lib/js'
import { dropFlat, onPrice, taOutputs, taValid, taValues } from './talib'
import { smaValues, emaFinite, vwapValues, atrValues, linregSlope } from './core'

// 一阶差分
const diffValues = series => taValid(mom, series, { timePeriod: 1 })

export function alligatorValues(highs, lows, closes, jawLen = 13, teethLen = 8, lipsLen = 5, jawOffset = 8, teethOffset = 5, lipsOffset = 3) {
  const [jaw, teeth, lips] = taOutputs(['outJaw', 'outTeeth', 'outLips'], alligator, { high: highs, low: lows },
    { jawPeriod: jawLen, teethPeriod: teethLen, lipsPeriod: lipsLen })
  // TA-Lib 的输出未平移，画图时各自右移
  const shift = (line, n) => line.map((_, i) => line[i - n] ?? null)
  return { jaw: shift(jaw, jawOffset), teeth: shift(teeth, teethOffset), lips: shift(lips, lipsOffset) }
}


export function aoValues(highs, lows, fastLen = 5, slowLen = 34) {
  return taValues(ao, { high: highs, low: lows }, { fastPeriod: fastLen, slowPeriod: slowLen })
}


export function hullMaValues(closes, period = 9) {
  return onPrice(taValues(hma, closes, { timePeriod: period }), closes)
}


export function adValues(highs, lows, closes, vols) {
  return taValues(ad, { high: highs, low: lows, close: closes, volume: vols })
}


export function trixValues(closes, period = 15) {
  // TA-Lib 的 TRIX 为百分比，这里沿用万分比
  return taValues(trix, closes, { timePeriod: period }).map(v => (v == null ? null : v * 100))
}

// TRIX 斜率：TRIX 的一阶差分，衡量三重平滑动量的加速度
export function trixSlopeValues(closes, period = 15) {
  return diffValues(trixValues(closes, period))
}


export function rocValues(closes, period = 12) {
  return taValues(roc, closes, { timePeriod: period })
}


export function fractalValues(highs, lows, period = 2) {
  const len = highs.length
  const fractalHigh = new Array(len).fill(null)
  const fractalLow = new Array(len).fill(null)
  for (let i = period; i < len - period; i++) {
    let isHigh = true
    let isLow = true
    for (let j = 1; j <= period; j++) {
      if (highs[i] <= highs[i - j] || highs[i] <= highs[i + j]) isHigh = false
      if (lows[i] >= lows[i - j] || lows[i] >= lows[i + j]) isLow = false
    }
    if (isHigh) fractalHigh[i] = highs[i]
    if (isLow) fractalLow[i] = lows[i]
  }
  return { fractalHigh, fractalLow }
}


export function chopValues(highs, lows, closes, period = 14) {
  return dropFlat(taValues(chop, { high: highs, low: lows, close: closes }, { timePeriod: period }), highs, lows, period)
}


export function elderRayValues(highs, lows, closes, emaPeriod = 13) {
  const [bullPower, bearPower] = taOutputs(['outBullPower', 'outBearPower'], eri, { high: highs, low: lows, close: closes }, { timePeriod: emaPeriod })
  return { bullPower, bearPower }
}


export function chaikinOscValues(highs, lows, closes, vols, fastPeriod = 3, slowPeriod = 10) {
  return taValues(adosc, { high: highs, low: lows, close: closes, volume: vols }, { fastPeriod, slowPeriod })
}


export function vwapBandsValues(highs, lows, closes, vols, period = 20, mult = 2) {
  const len = closes.length
  const vwap = vwapValues(highs, lows, closes, vols, period)
  const upper = new Array(len).fill(null)
  const lower = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    if (vwap[i] == null) continue
    let sumSq = 0
    let cnt = 0
    const start = Math.max(0, i - period + 1)
    for (let j = start; j <= i; j++) {
      const tp = (highs[j] + lows[j] + closes[j]) / 3
      const diff = tp - vwap[i]
      // 与 vwap 同口径：无成交的 K 线权重为 0，不能补权重 1
      const w = Number.isFinite(vols[j]) && vols[j] > 0 ? vols[j] : 0
      sumSq += diff * diff * w
      cnt += w
    }
    if (cnt > 0) {
      const std = Math.sqrt(sumSq / cnt)
      upper[i] = vwap[i] + mult * std
      lower[i] = vwap[i] - mult * std
    }
  }
  return { vwap, upper, lower }
}


// 经典定义 SUM(EMA9 / EMA9(EMA9), 25)；求和窗口内没有振幅时无读数
export function massIndexValues(highs, lows, emaPeriod = 9, sumPeriod = 25) {
  const out = taValues(massi, { high: highs, low: lows }, { fastPeriod: emaPeriod, slowPeriod: sumPeriod })
  return dropFlat(out, highs.map((h, i) => h - lows[i]), highs.map(() => 0), sumPeriod)
}


export function ulcerIndexValues(closes, period = 14) {
  return taValues(ulcer, closes, { timePeriod: period })
}


export function coppockValues(closes, wmaLen = 10, roc1 = 14, roc2 = 11) {
  // 横盘时滑动求和留下的末位误差归零，否则会在 0 轴两侧来回
  return taValues(coppock, closes, { wmaPeriod: wmaLen, roc1Period: roc1, roc2Period: roc2 })
    .map(v => (v != null && Math.abs(v) < 1e-9 ? 0 : v))
}


export function temaValues(closes, period = 21) {
  return taValues(tema, closes, { timePeriod: period })
}

// TEMA 斜率组合：返回原始斜率(raw)与 EMA 平滑斜率(smoothed)
// smoothPeriod: 平滑周期，>1 时对原始斜率做 EMA 平滑，<=1 时 smoothed===raw
export function temaSlopeBundle(closes, period = 21, smoothPeriod = 5) {
  const raw = diffValues(temaValues(closes, period))
  const smoothed = smoothPeriod > 1 ? emaFinite(raw, smoothPeriod) : raw
  return { raw, smoothed }
}

// TEMA 斜率（平滑后）：供信号评估等只需要单条曲线的场景使用
export function temaSlopeValues(closes, period = 21, smoothPeriod = 5) {
  return temaSlopeBundle(closes, period, smoothPeriod).smoothed
}

// TEMA 趋势动量（速度 + 加速度，ATR 标准化）：
// 以 TEMA(period) 为基准序列，用回归斜率估计其一阶速度 vel（再除以 ATR(14)，单位：ATR/根，无量纲），
// 再用速度差分得到二阶加速度 acc（单位：ATR/根²）。
// ATR 标准化让「过零轴」「加速度爆发」等阈值跨价格/周期尺度一致，
// 取代原「一阶差分 + EMA 平滑 + 固定百分比变化率」的尺度敏感方案。
export function temaVelocityBundle(highs, lows, closes, { period = 21, slopePeriod = 3 } = {}) {
  const tema = temaValues(closes, period)
  const atr = atrValues(highs, lows, closes, 14)
  const rawVel = linregSlope(tema, slopePeriod)
  const vel = new Array(closes.length).fill(null)
  for (let i = 0; i < closes.length; i++) {
    if (rawVel[i] != null && atr[i] != null && atr[i] > 0) vel[i] = rawVel[i] / atr[i]
  }
  return { vel, acc: diffValues(vel) }
}


export function smiValues(highs, lows, closes, kPeriod = 14, dPeriod = 3, emaPeriod = 3) {
  const [line, signal] = taOutputs(['outSmi', 'outSmiSignal'], smi, { high: highs, low: lows, close: closes },
    { timePeriod: kPeriod, fastPeriod: emaPeriod, slowPeriod: emaPeriod, signalPeriod: dPeriod })
    .map(a => dropFlat(a, highs, lows, kPeriod))
  return { smi: line, signal }
}


/**
 * 当日累计均价线（分时 VWAP）：按交易日分组，日内累计 典型价×量 / 累计量
 * 开盘前 warmup 根不输出（此时均价≈现价，穿越无意义）
 */
/**
 * BIAS 乖离率：(收盘价 - N日均线) / N日均线 × 100。
 * 衡量价格偏离均线的程度：正值=价格在均线上方（超买倾向），负值=下方（超卖倾向）。
 * A股本土经典用法：BIAS6 > +8 短线过热警惕回调，< -8 超跌关注反弹；
 * BIAS24 判断中期多空位置（>0 多头市场，<0 空头市场）。
 * @param {number[]} closes 收盘价序列
 * @param {number} period 均线周期
 * @returns {(number|null)[]} 前 period-1 根及均线无效时为 null
 */
export function biasValues(closes, period) {
  const ma = smaValues(closes, period)
  return closes.map((c, i) => {
    const m = ma[i]
    if (m == null || !Number.isFinite(m) || m === 0) return null
    return ((c - m) / m) * 100
  })
}
