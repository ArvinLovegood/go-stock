// 经典技术指标（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { adx, aroon, cci, cmf, cmou, dema, donchian, efi, kama, kc, kdj, mfi, midprice, minusDi, plusDi, sarext, stochrsi, supertrend, willr } from 'ta-lib/js'
import { dropFlat, onPrice, samePrice, taOutputs, taValues } from './talib'
import { emaFinite, rsiBundle, smaValues, bollingerBands, typicalPrice } from './core'

export function kdjBundle(highs, lows, closes, n = 9) {
  // K、D 默认即 3 日 RMA，等于通达信的 SMA(X,3,1)。窗口内价格没动的根不参与平滑、沿用前值，否则封板或停牌后 K、D 从 0 起步，误报低位金叉
  const moved = dropFlat(closes.map((_, i) => i), highs, lows, n).filter(i => i != null)
  const pick = a => moved.map(i => a[i])
  const [K, D, J] = taOutputs(['outK', 'outD', 'outJ'], kdj, { high: pick(highs), low: pick(lows), close: pick(closes) }, { fastKPeriod: n })
    .map(line => {
      const out = new Array(closes.length).fill(null)
      line.forEach((v, k) => { out[moved[k]] = v })
      for (let i = 1; i < out.length; i++) out[i] ??= out[i - 1]
      return out
    })
  return { K, D, J }
}


export function mfiValues(highs, lows, closes, vols, period = 14) {
  const out = taValues(mfi, { high: highs, low: lows, close: closes, volume: vols }, { timePeriod: period })
  // 典型价不动或无成交的 K 线没有资金流；整个窗口都没有时无读数
  const tp = typicalPrice(highs, lows, closes)
  const flow = tp.map((t, i) => (samePrice(t, tp[i - 1]) ? 0 : vols[i]))
  return dropFlat(out, flow, flow.map(() => 0), period)
}


// TA-Lib 的 KAMA 固定使用快线 2、慢线 30
export function kamaValues(closes, period = 10, fastPeriod = 2, slowPeriod = 30) {
  return taValues(kama, closes, { timePeriod: period })
}


export function keltnerChannelValues(highs, lows, closes, emaPeriod = 20, atrPeriod = 10, mult = 1.5) {
  const [upper, mid, lower] = taOutputs(['outUpperBand', 'outMiddleBand', 'outLowerBand'], kc, { high: highs, low: lows, close: closes },
    { timePeriod: emaPeriod, atrPeriod, nbDev: mult })
  return { upper, mid, lower }
}


export function supertrendValues(highs, lows, closes, atrPeriod = 10, multiplier = 3) {
  const [line, trend] = taOutputs(['outSupertrend', 'outTrend'], supertrend, { high: highs, low: lows, close: closes }, { timePeriod: atrPeriod, multiplier })
  return { supertrend: line, direction: trend.map(v => v ?? 0) }
}


export function ichimokuValues(highs, lows, closes, tenkanP = 9, kijunP = 26, senkouBP = 52) {
  const mid = p => taValues(midprice, { high: highs, low: lows }, { timePeriod: p })
  const tenkan = mid(tenkanP)
  const kijun = mid(kijunP)
  const senkouB = mid(senkouBP)
  const spanA = tenkan.map((v, i) => (v != null && kijun[i] != null ? (v + kijun[i]) / 2 : null))
  const chikou = closes.map((_, i) => closes[i + kijunP] ?? null)
  return { tenkan, kijun, spanA, senkouB, chikou }
}


export function cciValues(highs, lows, closes, period = 20) {
  const tp = typicalPrice(highs, lows, closes)
  return dropFlat(taValues(cci, { high: highs, low: lows, close: closes }, { timePeriod: period }), tp, tp, period)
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
  // SAREXT 与 SAR 数值相同，空头时输出负值，由此得到方向；前复权的早期价格可能为负，先整体平移到正数
  const lowest = lows.reduce((m, v) => (v < m ? v : m), Infinity)
  const shift = lowest > 0 ? 0 : 1 - lowest
  const up = a => (shift ? a.map(v => v + shift) : a)
  const out = taValues(sarext, { high: up(highs), low: up(lows) }, {
    accelerationInitLong: step, accelerationLong: step, accelerationMaxLong: maxStep,
    accelerationInitShort: step, accelerationShort: step, accelerationMaxShort: maxStep,
  })
  return {
    sar: out.map(v => (v == null ? null : Math.abs(v) - shift)),
    direction: out.map(v => (v == null ? 0 : v > 0 ? 1 : -1)),
  }
}


export function donchianChannelValues(highs, lows, period = 20) {
  const [upper, mid, lower] = taOutputs(['outUpperBand', 'outMiddleBand', 'outLowerBand'], donchian, { high: highs, low: lows }, { timePeriod: period })
  return { upper, mid, lower }
}


export function adxValues(highs, lows, closes, period = 14) {
  const line = fn => taValues(fn, { high: highs, low: lows, close: closes }, { timePeriod: period })
  return { adx: line(adx), diP: line(plusDi), diM: line(minusDi) }
}


export function williamsRValues(highs, lows, closes, period = 14) {
  return dropFlat(taValues(willr, { high: highs, low: lows, close: closes }, { timePeriod: period }), highs, lows, period)
}


export function stochRsiValues(closes, rsiPeriod = 14, stochPeriod = 14, kSmooth = 3, dSmooth = 3) {
  const [raw] = taOutputs(['outFastK'], stochrsi, closes, { timePeriod: rsiPeriod, fastKPeriod: stochPeriod, fastDPeriod: 1 })
  const rsi = rsiBundle(closes, rsiPeriod)
  const k = smaValues(dropFlat(raw, rsi, rsi, stochPeriod), kSmooth)
  return { k, d: smaValues(k, dSmooth) }
}


export function cmfValues(highs, lows, closes, vols, period = 20) {
  const out = taValues(cmf, { high: highs, low: lows, close: closes, volume: vols }, { timePeriod: period })
  // 一字板或无成交的 K 线没有资金流；整个窗口都没有时无读数（滑动求和的残差会反复穿越 0 轴）
  const flow = vols.map((v, i) => (highs[i] > lows[i] ? v : 0))
  return dropFlat(out, flow, flow.map(() => 0), period)
}


export function aroonValues(highs, lows, period = 25) {
  const [down, up] = taOutputs(['outAroonDown', 'outAroonUp'], aroon, { high: highs, low: lows }, { timePeriod: period })
  return { up, down }
}


export function cmoValues(closes, period = 14) {
  return taValues(cmou, closes, { timePeriod: period })
}


export function forceIndexValues(closes, vols, period = 13) {
  return taValues(efi, { close: closes, volume: vols }, { timePeriod: period })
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
  return taValues(dema, closes, { timePeriod: period })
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
  return onPrice(out, closes)
}
