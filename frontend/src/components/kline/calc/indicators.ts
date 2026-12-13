// 经典技术指标（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { emaFinite, atrValues, rsiBundle, smaValues, bollingerBands } from './core'

export function kdjBundle(highs, lows, closes, n = 9) {
  const len = closes.length
  const rsv = new Array(len).fill(null)
  for (let i = n - 1; i < len; i++) {
    let hn = -Infinity
    let ln = Infinity
    for (let j = 0; j < n; j++) {
      hn = Math.max(hn, highs[i - j])
      ln = Math.min(ln, lows[i - j])
    }
    const c = closes[i]
    rsv[i] = hn === ln ? 50 : ((c - ln) / (hn - ln)) * 100
  }
  const K = new Array(len).fill(null)
  const D = new Array(len).fill(null)
  const J = new Array(len).fill(null)
  let pk = 50
  let pd = 50
  for (let i = 0; i < len; i++) {
    const r = rsv[i]
    if (r == null) continue
    pk = (2 * pk + r) / 3
    pd = (2 * pd + pk) / 3
    K[i] = pk
    D[i] = pd
    J[i] = 3 * pk - 2 * pd
  }
  return { K, D, J }
}


export function mfiValues(highs, lows, closes, vols, period = 14) {
  const len = closes.length
  if (len < 2) return new Array(len).fill(null)
  const tp = closes.map((_, i) => (highs[i] + lows[i] + closes[i]) / 3)
  const mf = tp.map((t, i) => t * vols[i])
  const out = new Array(len).fill(null)
  for (let i = period; i < len; i++) {
    let posMF = 0
    let negMF = 0
    for (let j = 0; j < period; j++) {
      const idx = i - j
      if (tp[idx] > tp[idx - 1]) posMF += mf[idx]
      else if (tp[idx] < tp[idx - 1]) negMF += mf[idx]
    }
    out[i] = negMF === 0 ? 100 : 100 - 100 / (1 + posMF / negMF)
  }
  return out
}


export function kamaValues(closes, period = 10, fastPeriod = 2, slowPeriod = 30) {
  const len = closes.length
  const out = new Array(len).fill(null)
  if (len < period + 1) return out
  const fastSC = 2 / (fastPeriod + 1)
  const slowSC = 2 / (slowPeriod + 1)
  let kama = closes[period]
  out[period] = kama
  for (let i = period + 1; i < len; i++) {
    const direction = Math.abs(closes[i] - closes[i - period])
    let volatility = 0
    for (let j = 0; j < period; j++) {
      volatility += Math.abs(closes[i - j] - closes[i - j - 1])
    }
    const er = volatility > 0 ? direction / volatility : 0
    const sc = (er * (fastSC - slowSC) + slowSC) ** 2
    kama = kama + sc * (closes[i] - kama)
    out[i] = kama
  }
  return out
}


export function keltnerChannelValues(highs, lows, closes, emaPeriod = 20, atrPeriod = 10, mult = 1.5) {
  const mid = emaFinite(closes, emaPeriod)
  const atr = atrValues(highs, lows, closes, atrPeriod)
  const upper = []
  const lower = []
  for (let i = 0; i < closes.length; i++) {
    if (mid[i] != null && atr[i] != null) {
      upper.push(mid[i] + mult * atr[i])
      lower.push(mid[i] - mult * atr[i])
    } else {
      upper.push(null)
      lower.push(null)
    }
  }
  return { upper, mid, lower }
}


export function supertrendValues(highs, lows, closes, atrPeriod = 10, multiplier = 3) {
  const len = closes.length
  const atr = atrValues(highs, lows, closes, atrPeriod)
  const supertrend = new Array(len).fill(null)
  const direction = new Array(len).fill(0)
  let upperBand = null
  let lowerBand = null
  let prevUpper = null
  let prevLower = null
  let prevDir = 0
  for (let i = 0; i < len; i++) {
    if (atr[i] == null) continue
    const hl2 = (highs[i] + lows[i]) / 2
    let rawUpper = hl2 + multiplier * atr[i]
    let rawLower = hl2 - multiplier * atr[i]
    if (prevUpper != null && rawUpper >= prevUpper && closes[i - 1] <= prevUpper) {
      rawUpper = prevUpper
    }
    if (prevLower != null && rawLower <= prevLower && closes[i - 1] >= prevLower) {
      rawLower = prevLower
    }
    let dir
    if (prevDir === 0) {
      dir = 1
    } else if (prevDir === 1) {
      dir = closes[i] < rawLower ? -1 : 1
    } else {
      dir = closes[i] > rawUpper ? 1 : -1
    }
    upperBand = rawUpper
    lowerBand = rawLower
    supertrend[i] = dir === 1 ? lowerBand : upperBand
    direction[i] = dir
    prevUpper = upperBand
    prevLower = lowerBand
    prevDir = dir
  }
  return { supertrend, direction }
}


export function ichimokuValues(highs, lows, closes, tenkanP = 9, kijunP = 26, senkouBP = 52) {
  const len = closes.length
  function periodHL(h, l, p) {
    const out = new Array(len).fill(null)
    for (let i = p - 1; i < len; i++) {
      let hi = -Infinity
      let lo = Infinity
      for (let j = 0; j < p; j++) {
        hi = Math.max(hi, h[i - j])
        lo = Math.min(lo, l[i - j])
      }
      out[i] = (hi + lo) / 2
    }
    return out
  }
  const tenkan = periodHL(highs, lows, tenkanP)
  const kijun = periodHL(highs, lows, kijunP)
  const senkouB = periodHL(highs, lows, senkouBP)
  const spanA = new Array(len).fill(null)
  const chikou = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    if (tenkan[i] != null && kijun[i] != null) {
      spanA[i] = (tenkan[i] + kijun[i]) / 2
    }
    if (i + kijunP < len) {
      chikou[i] = closes[i + kijunP]
    }
  }
  return { tenkan, kijun, spanA, senkouB, chikou }
}


export function cciValues(highs, lows, closes, period = 20) {
  const len = closes.length
  const tp = closes.map((_, i) => (highs[i] + lows[i] + closes[i]) / 3)
  const out = new Array(len).fill(null)
  for (let i = period - 1; i < len; i++) {
    let sum = 0
    for (let j = 0; j < period; j++) sum += tp[i - j]
    const mean = sum / period
    let meanDev = 0
    for (let j = 0; j < period; j++) meanDev += Math.abs(tp[i - j] - mean)
    meanDev /= period
    out[i] = meanDev > 0 ? (tp[i] - mean) / (0.015 * meanDev) : null
  }
  return out
}


export function ttmSqueezeValues(highs, lows, closes, bollPeriod = 20, bollMult = 2, keltnerPeriod = 20, keltnerAtrPeriod = 10, keltnerMult = 1.5) {
  const boll = bollingerBands(closes, bollPeriod, bollMult)
  const keltner = keltnerChannelValues(highs, lows, closes, keltnerPeriod, keltnerAtrPeriod, keltnerMult)
  const len = closes.length
  const squeeze = new Array(len).fill(false)
  for (let i = 0; i < len; i++) {
    if (boll.lower[i] == null || keltner.lower[i] == null) continue
    squeeze[i] = boll.lower[i] >= keltner.lower[i] && boll.upper[i] <= keltner.upper[i]
  }
  const momentum = new Array(len).fill(null)
  const tp = closes.map((_, i) => (highs[i] + lows[i] + closes[i]) / 3)
  const emaTp = emaFinite(tp, bollPeriod)
  for (let i = 0; i < len; i++) {
    if (emaTp[i] != null) {
      momentum[i] = tp[i] - emaTp[i]
    }
  }
  return { squeeze, momentum }
}


export function sarValues(highs, lows, closes, step = 0.02, maxStep = 0.2) {
  const len = closes.length
  if (len < 2) return { sar: new Array(len).fill(null), direction: new Array(len).fill(0) }
  const sar = new Array(len).fill(null)
  const direction = new Array(len).fill(0)
  let isLong = closes[1] > closes[0]
  let af = step
  let ep = isLong ? highs[1] : lows[1]
  let prevSar = isLong ? lows[0] : highs[0]
  sar[0] = null
  sar[1] = prevSar
  direction[1] = isLong ? 1 : -1
  for (let i = 2; i < len; i++) {
    let curSar = prevSar + af * (ep - prevSar)
    if (isLong) {
      curSar = Math.min(curSar, lows[i - 1], lows[i - 2])
      if (lows[i] < curSar) {
        isLong = false
        curSar = ep
        ep = lows[i]
        af = step
      } else {
        if (highs[i] > ep) {
          ep = highs[i]
          af = Math.min(af + step, maxStep)
        }
      }
    } else {
      curSar = Math.max(curSar, highs[i - 1], highs[i - 2])
      if (highs[i] > curSar) {
        isLong = true
        curSar = ep
        ep = highs[i]
        af = step
      } else {
        if (lows[i] < ep) {
          ep = lows[i]
          af = Math.min(af + step, maxStep)
        }
      }
    }
    sar[i] = curSar
    direction[i] = isLong ? 1 : -1
    prevSar = curSar
  }
  return { sar, direction }
}


export function donchianChannelValues(highs, lows, period = 20) {
  const len = highs.length
  const upper = new Array(len).fill(null)
  const lower = new Array(len).fill(null)
  const mid = new Array(len).fill(null)
  for (let i = period - 1; i < len; i++) {
    let hi = -Infinity
    let lo = Infinity
    for (let j = 0; j < period; j++) {
      hi = Math.max(hi, highs[i - j])
      lo = Math.min(lo, lows[i - j])
    }
    upper[i] = hi
    lower[i] = lo
    mid[i] = (hi + lo) / 2
  }
  return { upper, mid, lower }
}


export function adxValues(highs, lows, closes, period = 14) {
  const len = closes.length
  if (len < 2) return { adx: new Array(len).fill(null), diP: new Array(len).fill(null), diM: new Array(len).fill(null) }
  const tr = new Array(len).fill(0)
  const plusDM = new Array(len).fill(0)
  const minusDM = new Array(len).fill(0)
  tr[0] = highs[0] - lows[0]
  for (let i = 1; i < len; i++) {
    tr[i] = Math.max(highs[i] - lows[i], Math.abs(highs[i] - closes[i - 1]), Math.abs(lows[i] - closes[i - 1]))
    const upMove = highs[i] - highs[i - 1]
    const downMove = lows[i - 1] - lows[i]
    plusDM[i] = upMove > downMove && upMove > 0 ? upMove : 0
    minusDM[i] = downMove > upMove && downMove > 0 ? downMove : 0
  }
  const smoothTR = new Array(len).fill(null)
  const smoothPDM = new Array(len).fill(null)
  const smoothMDM = new Array(len).fill(null)
  let sTR = 0, sPDM = 0, sMDM = 0
  for (let i = 0; i < period && i < len; i++) {
    sTR += tr[i]; sPDM += plusDM[i]; sMDM += minusDM[i]
  }
  if (len >= period) {
    smoothTR[period - 1] = sTR
    smoothPDM[period - 1] = sPDM
    smoothMDM[period - 1] = sMDM
    for (let i = period; i < len; i++) {
      smoothTR[i] = smoothTR[i - 1] - smoothTR[i - 1] / period + tr[i]
      smoothPDM[i] = smoothPDM[i - 1] - smoothPDM[i - 1] / period + plusDM[i]
      smoothMDM[i] = smoothMDM[i - 1] - smoothMDM[i - 1] / period + minusDM[i]
    }
  }
  const diP = new Array(len).fill(null)
  const diM = new Array(len).fill(null)
  const dx = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    if (smoothTR[i] != null && smoothTR[i] > 0) {
      diP[i] = 100 * smoothPDM[i] / smoothTR[i]
      diM[i] = 100 * smoothMDM[i] / smoothTR[i]
      const sum = diP[i] + diM[i]
      dx[i] = sum > 0 ? 100 * Math.abs(diP[i] - diM[i]) / sum : 0
    }
  }
  const adx = new Array(len).fill(null)
  if (len >= period * 2 - 1) {
    let sumDx = 0
    for (let i = period - 1; i < period * 2 - 1 && i < len; i++) {
      sumDx += dx[i] || 0
    }
    adx[period * 2 - 2] = sumDx / period
    for (let i = period * 2 - 1; i < len; i++) {
      adx[i] = (adx[i - 1] * (period - 1) + (dx[i] || 0)) / period
    }
  }
  return { adx, diP, diM }
}


export function williamsRValues(highs, lows, closes, period = 14) {
  const len = closes.length
  const out = new Array(len).fill(null)
  for (let i = period - 1; i < len; i++) {
    let hi = -Infinity
    let lo = Infinity
    for (let j = 0; j < period; j++) {
      hi = Math.max(hi, highs[i - j])
      lo = Math.min(lo, lows[i - j])
    }
    const range = hi - lo
    out[i] = range > 0 ? ((hi - closes[i]) / range) * -100 : null
  }
  return out
}


export function stochRsiValues(closes, rsiPeriod = 14, stochPeriod = 14, kSmooth = 3, dSmooth = 3) {
  const rsi = rsiBundle(closes, rsiPeriod)
  const len = closes.length
  const stochRsi = new Array(len).fill(null)
  for (let i = stochPeriod - 1; i < len; i++) {
    let minRsi = Infinity
    let maxRsi = -Infinity
    let valid = true
    for (let j = 0; j < stochPeriod; j++) {
      if (rsi[i - j] == null) { valid = false; break }
      minRsi = Math.min(minRsi, rsi[i - j])
      maxRsi = Math.max(maxRsi, rsi[i - j])
    }
    if (!valid) continue
    stochRsi[i] = maxRsi !== minRsi ? ((rsi[i] - minRsi) / (maxRsi - minRsi)) * 100 : 0
  }
  const k = new Array(len).fill(null)
  const d = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    if (stochRsi[i] == null) continue
    let kSum = 0
    let kCnt = 0
    for (let j = 0; j < kSmooth && i - j >= 0; j++) {
      if (stochRsi[i - j] != null) { kSum += stochRsi[i - j]; kCnt++ }
    }
    if (kCnt === kSmooth) k[i] = kSum / kCnt
  }
  for (let i = 0; i < len; i++) {
    if (k[i] == null) continue
    let dSum = 0
    let dCnt = 0
    for (let j = 0; j < dSmooth && i - j >= 0; j++) {
      if (k[i - j] != null) { dSum += k[i - j]; dCnt++ }
    }
    if (dCnt === dSmooth) d[i] = dSum / dCnt
  }
  return { k, d }
}


export function cmfValues(highs, lows, closes, vols, period = 20) {
  const len = closes.length
  const out = new Array(len).fill(null)
  for (let i = period - 1; i < len; i++) {
    let sumMFV = 0
    let sumVol = 0
    for (let j = 0; j < period; j++) {
      const idx = i - j
      const range = highs[idx] - lows[idx]
      const mfv = range > 0 ? ((closes[idx] - lows[idx]) - (highs[idx] - closes[idx])) / range * vols[idx] : 0
      sumMFV += mfv
      sumVol += vols[idx]
    }
    out[i] = sumVol > 0 ? sumMFV / sumVol : null
  }
  return out
}


export function aroonValues(highs, lows, period = 25) {
  const len = highs.length
  const up = new Array(len).fill(null)
  const down = new Array(len).fill(null)
  for (let i = period - 1; i < len; i++) {
    let highIdx = 0
    let lowIdx = 0
    for (let j = 1; j < period; j++) {
      if (highs[i - j] > highs[i - highIdx]) highIdx = j
      if (lows[i - j] < lows[i - lowIdx]) lowIdx = j
    }
    up[i] = ((period - 1 - highIdx) / (period - 1)) * 100
    down[i] = ((period - 1 - lowIdx) / (period - 1)) * 100
  }
  return { up, down }
}


export function cmoValues(closes, period = 14) {
  const len = closes.length
  const out = new Array(len).fill(null)
  for (let i = period; i < len; i++) {
    let sumUp = 0
    let sumDown = 0
    for (let j = 0; j < period; j++) {
      const diff = closes[i - j] - closes[i - j - 1]
      if (diff > 0) sumUp += diff
      else sumDown -= diff
    }
    out[i] = sumUp + sumDown > 0 ? ((sumUp - sumDown) / (sumUp + sumDown)) * 100 : 0
  }
  return out
}


export function forceIndexValues(closes, vols, period = 13) {
  const len = closes.length
  if (len < 2) return new Array(len).fill(null)
  const raw = new Array(len).fill(null)
  raw[0] = 0
  for (let i = 1; i < len; i++) {
    raw[i] = (closes[i] - closes[i - 1]) * vols[i]
  }
  const out = emaFinite(raw, period)
  return out
}


export function pivotPointsValues(highs, lows, closes) {
  const len = closes.length
  const pp = new Array(len).fill(null)
  const s1 = new Array(len).fill(null)
  const s2 = new Array(len).fill(null)
  const r1 = new Array(len).fill(null)
  const r2 = new Array(len).fill(null)
  for (let i = 1; i < len; i++) {
    const h = highs[i - 1]
    const l = lows[i - 1]
    const c = closes[i - 1]
    const p = (h + l + c) / 3
    pp[i] = p
    r1[i] = 2 * p - l
    s1[i] = 2 * p - h
    r2[i] = p + (h - l)
    s2[i] = p - (h - l)
  }
  return { pp, s1, s2, r1, r2 }
}


export function demaValues(closes, period = 21) {
  const len = closes.length
  const e1 = emaFinite(closes, period)
  const e1Arr = e1.map(v => v ?? 0)
  const e2 = emaFinite(e1Arr, period)
  const out = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    if (e1[i] != null && e2[i] != null) {
      out[i] = 2 * e1[i] - e2[i]
    }
  }
  return out
}


export function zigzagValues(highs, lows, closes, threshold = 5) {
  const len = closes.length
  if (len < 3) return { zigzag: new Array(len).fill(null), directions: new Array(len).fill(0) }
  const points = []
  points.push({ idx: 0, price: highs[0], isHigh: true })
  let lastHigh = { idx: 0, price: highs[0] }
  let lastLow = { idx: 0, price: lows[0] }
  let lookingFor = 'high'
  for (let i = 1; i < len; i++) {
    const chgPct = threshold
    if (lookingFor === 'high') {
      if (highs[i] >= lastHigh.price) {
        lastHigh = { idx: i, price: highs[i] }
        if (points.length > 0) points[points.length - 1] = { idx: i, price: highs[i], isHigh: true }
      } else if (lastHigh.price - lows[i] >= lastHigh.price * chgPct / 100) {
        points.push({ idx: lastHigh.idx, price: lastHigh.price, isHigh: true })
        lastLow = { idx: i, price: lows[i] }
        lookingFor = 'low'
      }
    } else {
      if (lows[i] <= lastLow.price) {
        lastLow = { idx: i, price: lows[i] }
        if (points.length > 0) points[points.length - 1] = { idx: i, price: lows[i], isHigh: false }
      } else if (highs[i] - lastLow.price >= lastLow.price * chgPct / 100) {
        points.push({ idx: lastLow.idx, price: lastLow.price, isHigh: false })
        lastHigh = { idx: i, price: highs[i] }
        lookingFor = 'high'
      }
    }
  }
  const zigzag = new Array(len).fill(null)
  const directions = new Array(len).fill(0)
  for (let p = 0; p < points.length; p++) {
    const pt = points[p]
    zigzag[pt.idx] = pt.price
    directions[pt.idx] = pt.isHigh ? 1 : -1
  }
  return { zigzag, directions }
}

/**
 * TD Sequential 神奇九转（DeMark 经典简化实现，A股反转计数）
 * Setup 阶段：连续 9 根，每根收盘 < 4 根前收盘（卖出计数，标记在 K 线上方，红色系）
 * 相反方向为买入计数（标记在 K 线下方，绿色系）。
 * 计数被「与 4 根前比较不成立」打断即清零重数；9 根完成输出完整标记（1-9 全标，9 高亮）。
 * @returns {{ sell: number[], buy: number[] }} 每根 K 的当前计数（0=无，1~9）
 */
export function tdSequentialValues(closes) {
  const len = closes.length
  const sell = new Array(len).fill(0)
  const buy = new Array(len).fill(0)
  if (len < 5) return { sell, buy }
  let sellCnt = 0
  let buyCnt = 0
  for (let i = 4; i < len; i++) {
    const c = closes[i]
    const c4 = closes[i - 4]
    if (c < c4) {
      sellCnt = Math.min(sellCnt + 1, 9)
      buyCnt = 0
    } else if (c > c4) {
      buyCnt = Math.min(buyCnt + 1, 9)
      sellCnt = 0
    } else {
      // 平盘：两计数都中断
      sellCnt = 0
      buyCnt = 0
    }
    sell[i] = sellCnt
    buy[i] = buyCnt
  }
  return { sell, buy }
}

/**
 * BBI 多空指标 = (MA3 + MA6 + MA12 + MA24) / 4（A股本土经典）
 * 收盘上穿 BBI 视为转多、下穿转空；与 BOLL/EMA 同渲染为主图叠加线。
 */
export function bbiValues(closes, p1 = 3, p2 = 6, p3 = 12, p4 = 24) {
  const len = closes.length
  const m1 = smaValues(closes, p1)
  const m2 = smaValues(closes, p2)
  const m3 = smaValues(closes, p3)
  const m4 = smaValues(closes, p4)
  const out = new Array(len).fill(null)
  for (let i = 0; i < len; i++) {
    if (m1[i] != null && m2[i] != null && m3[i] != null && m4[i] != null) {
      out[i] = (m1[i] + m2[i] + m3[i] + m4[i]) / 4
    }
  }
  return out
}
