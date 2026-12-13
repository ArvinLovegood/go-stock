// 均线族衍生指标（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { smaValues, emaFinite, weightedMaValues, vwapValues, atrValues, linregSlope } from './core'

export function alligatorValues(highs, lows, closes, jawLen = 13, teethLen = 8, lipsLen = 5, jawOffset = 8, teethOffset = 5, lipsOffset = 3) {
  const len = closes.length
  const jawRaw = smaValues((highs.map((h, i) => (h + lows[i]) / 2)), jawLen)
  const teethRaw = smaValues((highs.map((h, i) => (h + lows[i]) / 2)), teethLen)
  const lipsRaw = smaValues((highs.map((h, i) => (h + lows[i]) / 2)), lipsLen)
  const jaw = new Array(len).fill(null)
  const teeth = new Array(len).fill(null)
  const lips = new Array(len).fill(null)
  for (let i = jawOffset; i < len; i++) {
    if (jawRaw[i - jawOffset] != null) jaw[i] = jawRaw[i - jawOffset]
  }
  for (let i = teethOffset; i < len; i++) {
    if (teethRaw[i - teethOffset] != null) teeth[i] = teethRaw[i - teethOffset]
  }
  for (let i = lipsOffset; i < len; i++) {
    if (lipsRaw[i - lipsOffset] != null) lips[i] = lipsRaw[i - lipsOffset]
  }
  return { jaw, teeth, lips }
}


export function aoValues(highs, lows, fastLen = 5, slowLen = 34) {
  const len = highs.length
  const midprice = highs.map((h, i) => (h + lows[i]) / 2)
  const fastSma = smaValues(midprice, fastLen)
  const slowSma = smaValues(midprice, slowLen)
  const ao = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    if (fastSma[i] != null && slowSma[i] != null) {
      ao[i] = fastSma[i] - slowSma[i]
    }
  }
  return ao
}


export function hullMaValues(closes, period = 9) {
  const halfLen = Math.floor(period / 2)
  const sqrtLen = Math.floor(Math.sqrt(period))
  const wmaHalf = weightedMaValues(closes, halfLen)
  const wmaFull = weightedMaValues(closes, period)
  const diff = closes.map((_, i) => {
    if (wmaHalf[i] != null && wmaFull[i] != null) return 2 * wmaHalf[i] - wmaFull[i]
    return null
  })
  const wma = weightedMaValues(diff, sqrtLen)
  return wma
}


export function adValues(highs, lows, closes, vols) {
  const len = closes.length
  if (len === 0) return []
  const ad = new Array(len).fill(0)
  for (let i = 0; i < len; i++) {
    const range = highs[i] - lows[i]
    let mfm = 0
    if (range > 0) {
      mfm = ((closes[i] - lows[i]) - (highs[i] - closes[i])) / range
    }
    const mfv = mfm * (vols[i] || 0)
    ad[i] = (i > 0 ? ad[i - 1] : 0) + mfv
  }
  return ad
}


export function trixValues(closes, period = 15) {
  const ema1 = emaFinite(closes, period)
  const ema2 = emaFinite(
    ema1.map(v => v == null ? NaN : v),
    period,
  )
  const ema3 = emaFinite(
    ema2.map(v => v == null ? NaN : v),
    period,
  )
  const trix = new Array(closes.length).fill(null)
  for (let i = 1; i < closes.length; i++) {
    if (ema3[i] != null && ema3[i - 1] != null && ema3[i - 1] !== 0) {
      trix[i] = ((ema3[i] - ema3[i - 1]) / ema3[i - 1]) * 10000
    }
  }
  return trix
}

// TRIX 斜率：TRIX 的一阶差分，衡量三重平滑动量的加速度
export function trixSlopeValues(closes, period = 15) {
  const trix = trixValues(closes, period)
  const slope = new Array(closes.length).fill(null)
  for (let i = 1; i < closes.length; i++) {
    if (trix[i] != null && trix[i - 1] != null) {
      slope[i] = trix[i] - trix[i - 1]
    }
  }
  return slope
}


export function rocValues(closes, period = 12) {
  const len = closes.length
  const roc = new Array(len).fill(null)
  for (let i = period; i < len; i++) {
    if (closes[i - period] !== 0) {
      roc[i] = ((closes[i] - closes[i - period]) / closes[i - period]) * 100
    }
  }
  return roc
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
  const len = closes.length
  const chop = new Array(len).fill(null)
  for (let i = period - 1; i < len; i++) {
    let atrSum = 0
    let ok = true
    for (let j = 0; j < period; j++) {
      const idx = i - j
      let tr
      if (idx - 1 >= 0) {
        tr = Math.max(
          highs[idx] - lows[idx],
          Math.abs(highs[idx] - closes[idx - 1]),
          Math.abs(lows[idx] - closes[idx - 1]),
        )
      } else {
        tr = highs[idx] - lows[idx]
      }
      if (!Number.isFinite(tr)) { ok = false; break }
      atrSum += tr
    }
    if (!ok) continue
    const range = highs[i] - lows[i - period + 1]
    if (range <= 0) continue
    const lowIdx = i - period + 1
    let hi = -Infinity
    let lo = Infinity
    for (let j = lowIdx; j <= i; j++) {
      if (highs[j] > hi) hi = highs[j]
      if (lows[j] < lo) lo = lows[j]
    }
    const trueRange = hi - lo
    if (trueRange <= 0) continue
    chop[i] = 100 * Math.log(atrSum / trueRange) / Math.log(period)
  }
  return chop
}


export function elderRayValues(highs, lows, closes, emaPeriod = 13) {
  const ema = emaFinite(closes, emaPeriod)
  const bullPower = new Array(closes.length).fill(null)
  const bearPower = new Array(closes.length).fill(null)
  for (let i = 0; i < closes.length; i++) {
    if (ema[i] != null) {
      bullPower[i] = highs[i] - ema[i]
      bearPower[i] = lows[i] - ema[i]
    }
  }
  return { bullPower, bearPower }
}


export function chaikinOscValues(highs, lows, closes, vols, fastPeriod = 3, slowPeriod = 10) {
  const ad = adValues(highs, lows, closes, vols)
  const fastEma = emaFinite(ad.map(v => Number.isFinite(v) ? v : NaN), fastPeriod)
  const slowEma = emaFinite(ad.map(v => Number.isFinite(v) ? v : NaN), slowPeriod)
  const co = new Array(closes.length).fill(null)
  for (let i = 0; i < closes.length; i++) {
    if (fastEma[i] != null && slowEma[i] != null) {
      co[i] = fastEma[i] - slowEma[i]
    }
  }
  return co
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
      sumSq += diff * diff * (vols[j] || 1)
      cnt += (vols[j] || 1)
    }
    if (cnt > 0) {
      const std = Math.sqrt(sumSq / cnt)
      upper[i] = vwap[i] + mult * std
      lower[i] = vwap[i] - mult * std
    }
  }
  return { vwap, upper, lower }
}


export function massIndexValues(highs, lows, emaPeriod = 9, emaPeriod2 = 9, sumPeriod = 25) {
  const len = highs.length
  const range = new Array(len)
  for (let i = 0; i < len; i++) {
    range[i] = highs[i] - lows[i]
  }
  const singleEma = emaFinite(range, emaPeriod)
  const doubleEma = emaFinite(singleEma.map(v => v == null ? NaN : v), emaPeriod)
  const emaRatio = singleEma.map((v, i) => {
    if (v != null && doubleEma[i] != null && doubleEma[i] !== 0) return v / doubleEma[i]
    return null
  })
  const ratioEma = emaFinite(emaRatio.map(v => v == null ? NaN : v), emaPeriod2)
  const mass = new Array(len).fill(null)
  for (let i = sumPeriod - 1; i < len; i++) {
    let sum = 0
    let ok = true
    for (let j = 0; j < sumPeriod; j++) {
      if (ratioEma[i - j] == null) { ok = false; break }
      sum += ratioEma[i - j]
    }
    if (ok) mass[i] = sum
  }
  return mass
}


export function ulcerIndexValues(closes, period = 14) {
  const len = closes.length
  const ui = new Array(len).fill(null)
  for (let i = period - 1; i < len; i++) {
    let maxClose = -Infinity
    for (let j = 0; j < period; j++) {
      if (closes[i - j] > maxClose) maxClose = closes[i - j]
    }
    let sumSq = 0
    for (let j = 0; j < period; j++) {
      const pctDrawdown = ((closes[i - j] - maxClose) / maxClose) * 100
      sumSq += pctDrawdown * pctDrawdown
    }
    ui[i] = Math.sqrt(sumSq / period)
  }
  return ui
}


export function coppockValues(closes, wmaLen = 10, roc1 = 14, roc2 = 11) {
  const len = closes.length
  const rocA = new Array(len).fill(null)
  const rocB = new Array(len).fill(null)
  for (let i = roc1; i < len; i++) {
    if (closes[i - roc1] !== 0) rocA[i] = ((closes[i] - closes[i - roc1]) / closes[i - roc1]) * 100
  }
  for (let i = roc2; i < len; i++) {
    if (closes[i - roc2] !== 0) rocB[i] = ((closes[i] - closes[i - roc2]) / closes[i - roc2]) * 100
  }
  const sum = closes.map((_, i) => {
    if (rocA[i] != null && rocB[i] != null) return rocA[i] + rocB[i]
    return null
  })
  const coppock = weightedMaValues(sum, wmaLen)
  return coppock
}


export function temaValues(closes, period = 21) {
  const ema1 = emaFinite(closes, period)
  const ema2 = emaFinite(ema1.map(v => v == null ? NaN : v), period)
  const ema3 = emaFinite(ema2.map(v => v == null ? NaN : v), period)
  const tema = new Array(closes.length).fill(null)
  for (let i = 0; i < closes.length; i++) {
    if (ema1[i] != null && ema2[i] != null && ema3[i] != null) {
      tema[i] = ema1[i] + (ema1[i] - ema2[i]) + ((ema1[i] - ema2[i]) - (ema2[i] - ema3[i]))
    }
  }
  return tema
}

// TEMA 斜率组合：返回原始斜率(raw)与 EMA 平滑斜率(smoothed)
// smoothPeriod: 平滑周期，>1 时对原始斜率做 EMA 平滑，<=1 时 smoothed===raw
export function temaSlopeBundle(closes, period = 21, smoothPeriod = 5) {
  const tema = temaValues(closes, period)
  const raw = new Array(closes.length).fill(null)
  for (let i = 1; i < closes.length; i++) {
    if (tema[i] != null && tema[i - 1] != null) {
      raw[i] = tema[i] - tema[i - 1]
    }
  }
  let smoothed = raw
  if (smoothPeriod > 1) {
    smoothed = emaFinite(raw.map(v => v == null ? NaN : v), smoothPeriod)
  }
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
  const acc = new Array(closes.length).fill(null)
  for (let i = 1; i < closes.length; i++) {
    if (vel[i] != null && vel[i - 1] != null) acc[i] = vel[i] - vel[i - 1]
  }
  return { vel, acc }
}


export function smiValues(highs, lows, closes, kPeriod = 14, dPeriod = 3, emaPeriod = 3) {
  const len = closes.length
  const highest = new Array(len).fill(null)
  const lowest = new Array(len).fill(null)
  for (let i = kPeriod - 1; i < len; i++) {
    let hi = -Infinity
    let lo = Infinity
    for (let j = 0; j < kPeriod; j++) {
      if (highs[i - j] > hi) hi = highs[i - j]
      if (lows[i - j] < lo) lo = lows[i - j]
    }
    highest[i] = hi
    lowest[i] = lo
  }
  const rawSMI = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    const range = highest[i] != null && lowest[i] != null ? highest[i] - lowest[i] : null
    if (range != null && range !== 0) {
      rawSMI[i] = 200 * ((closes[i] - (highest[i] + lowest[i]) / 2) / range)
    }
  }
  const smiLine = emaFinite(rawSMI.map(v => v == null ? NaN : v), emaPeriod)
  const signalLine = emaFinite(smiLine.map(v => v == null ? NaN : v), dPeriod)
  return { smi: smiLine, signal: signalLine }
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
