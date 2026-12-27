// 经典技术指标（从 calc.ts 拆分，公共 API 由上层 calc.ts 统一 re-export）
import { adx, aroon, cci, cmf, cmou, dema, donchian, efi, kama, kc, kdj, mfi, midprice, minusDi, plusDi, sarext, stochrsi, supertrend, willr } from 'ta-lib/js'
import { dropFlat, onPrice, samePrice, taOutputs, taValues } from './talib'
import { emaFinite, rsiBundle, smaValues, bollingerBands, typicalPrice, linregValues } from './core'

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
  const rawSpanA = tenkan.map((v, i) => (v != null && kijun[i] != null ? (v + kijun[i]) / 2 : null))
  const rawSenkouB = mid(senkouBP)
  // 先行带 A/B 绘制在当前 K 线之后 kijunP 根（当前位置取 kijunP 根前的值）；迟行绘制在 kijunP 根之前（取 kijunP 根后的收盘）
  const spanA = rawSpanA.map((_, i) => (i >= kijunP ? rawSpanA[i - kijunP] : null))
  const senkouB = rawSenkouB.map((_, i) => (i >= kijunP ? rawSenkouB[i - kijunP] : null))
  const chikou = closes.map((_, i) => closes[i + kijunP] ?? null)
  // 未来 kijunP 根的先行带：第 k 根（k=0 为最后一根之后第 1 根）取 raw[n-kijunP+k]
  const n = closes.length
  const spanALead = new Array(kijunP).fill(null)
  const senkouBLead = new Array(kijunP).fill(null)
  for (let k = 0; k < kijunP; k++) {
    const src = n - kijunP + k
    if (src >= 0 && src < n) {
      spanALead[k] = rawSpanA[src]
      senkouBLead[k] = rawSenkouB[src]
    }
  }
  return { tenkan, kijun, spanA, senkouB, chikou, spanALead, senkouBLead }
}


export function cciValues(highs, lows, closes, period = 20) {
  const tp = typicalPrice(highs, lows, closes)
  return dropFlat(taValues(cci, { high: highs, low: lows, close: closes }, { timePeriod: period }), tp, tp, period)
}


/** 真实波幅：首根用最高-最低，其后取高低差与相对昨收跳空的最大值 */
function trueRangeValues(highs, lows, closes) {
  return highs.map((h, i) => {
    if (i === 0) return h - lows[i]
    return Math.max(h - lows[i], Math.abs(h - closes[i - 1]), Math.abs(lows[i] - closes[i - 1]))
  })
}

/**
 * TTM Squeeze（LazyBear 口径）
 * 挤压：布林带完全落入肯特纳内。肯特纳 = SMA(收盘) ± mult × SMA(真实波幅)。
 * 动量：收盘价减去「高低中点与收盘均线的均值」，再取线性回归在窗口末端的拟合值。
 */
export function ttmSqueezeValues(highs, lows, closes, bollPeriod = 20, bollMult = 2, keltnerPeriod = 20, keltnerMult = 1.5) {
  const boll = bollingerBands(closes, bollPeriod, bollMult)
  const kcMid = smaValues(closes, keltnerPeriod)
  const kcRange = smaValues(trueRangeValues(highs, lows, closes), keltnerPeriod)
  const len = closes.length
  const squeeze = new Array(len).fill(false)
  for (let i = 0; i < len; i++) {
    if (boll.lower[i] == null || kcMid[i] == null || kcRange[i] == null) continue
    const kcLower = kcMid[i] - keltnerMult * kcRange[i]
    const kcUpper = kcMid[i] + keltnerMult * kcRange[i]
    squeeze[i] = boll.lower[i] > kcLower && boll.upper[i] < kcUpper
  }
  const delta = new Array(len).fill(null)
  const closeMa = smaValues(closes, keltnerPeriod)
  for (let i = keltnerPeriod - 1; i < len; i++) {
    if (closeMa[i] == null) continue
    let hh = -Infinity
    let ll = Infinity
    for (let j = i - keltnerPeriod + 1; j <= i; j++) {
      if (highs[j] > hh) hh = highs[j]
      if (lows[j] < ll) ll = lows[j]
    }
    delta[i] = closes[i] - ((hh + ll) / 2 + closeMa[i]) / 2
  }
  return { squeeze, momentum: linregValues(delta, keltnerPeriod) }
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


export function pivotPointsValues(highs, lows, closes, days = null) {
  const len = closes.length
  const pp = new Array(len).fill(null)
  const s1 = new Array(len).fill(null)
  const s2 = new Array(len).fill(null)
  const r1 = new Array(len).fill(null)
  const r2 = new Array(len).fill(null)
  const setPivot = (i, h, l, c) => {
    const p = (h + l + c) / 3
    pp[i] = p
    r1[i] = 2 * p - l
    s1[i] = 2 * p - h
    r2[i] = p + (h - l)
    s2[i] = p - (h - l)
  }
  if (!days || days.length !== len) {
    for (let i = 1; i < len; i++) setPivot(i, highs[i - 1], lows[i - 1], closes[i - 1])
    return { pp, s1, s2, r1, r2 }
  }
  // 经典枢轴取「前一日」的高/低/收：日内周期按交易日聚合上一交易日的 H/L/C，日内每根 K 线沿用同一组枢轴；
  // 日线及以上每日仅一根，等价于取前一根（首日无昨收，不输出）
  let prevH = null
  let prevL = 0
  let prevC = 0
  let curDay = null
  let curH = -Infinity
  let curL = Infinity
  let curC = 0
  for (let i = 0; i < len; i++) {
    const d = days[i] || ''
    if (!d) {
      if (i >= 1) setPivot(i, highs[i - 1], lows[i - 1], closes[i - 1])
      continue
    }
    if (d !== curDay) {
      if (curDay != null) {
        prevH = curH
        prevL = curL
        prevC = curC
      }
      curDay = d
      curH = highs[i]
      curL = lows[i]
      curC = closes[i]
    } else {
      if (highs[i] > curH) curH = highs[i]
      if (lows[i] < curL) curL = lows[i]
      curC = closes[i]
    }
    if (prevH != null) setPivot(i, prevH, prevL, prevC)
  }
  return { pp, s1, s2, r1, r2 }
}


export function demaValues(closes, period = 21) {
  return taValues(dema, closes, { timePeriod: period })
}


export function zigzagValues(highs, lows, closes, threshold = 5) {
  const len = closes.length
  const zigzag = new Array(len).fill(null)
  const directions = new Array(len).fill(0)
  if (len < 3) return { zigzag, directions }
  // 前复权的早期价格可能 ≤ 0，百分比阈值会失效，先整体平移到正区间再计算，输出时再还原
  let lowest = Infinity
  for (let i = 0; i < len; i++) if (lows[i] < lowest) lowest = lows[i]
  const shift = lowest > 0 ? 0 : 1 - lowest
  const hs = shift ? highs.map(v => v + shift) : highs
  const ls = shift ? lows.map(v => v + shift) : lows
  // 已确认的转折点 + 末尾尚未确认的当前极值，保证高点/低点严格交替且不重复
  const points = []
  let lastHigh = { idx: 0, price: hs[0] }
  let lastLow = { idx: 0, price: ls[0] }
  let lookingFor = 'high'
  for (let i = 1; i < len; i++) {
    if (lookingFor === 'high') {
      if (hs[i] >= lastHigh.price) {
        lastHigh = { idx: i, price: hs[i] }
      } else if (lastHigh.price - ls[i] >= lastHigh.price * threshold / 100) {
        points.push({ idx: lastHigh.idx, price: lastHigh.price, isHigh: true })
        lastLow = { idx: i, price: ls[i] }
        lookingFor = 'low'
      }
    } else if (ls[i] <= lastLow.price) {
      lastLow = { idx: i, price: ls[i] }
    } else if (hs[i] - lastLow.price >= lastLow.price * threshold / 100) {
      points.push({ idx: lastLow.idx, price: lastLow.price, isHigh: false })
      lastHigh = { idx: i, price: hs[i] }
      lookingFor = 'high'
    }
  }
  const active = lookingFor === 'high'
    ? { idx: lastHigh.idx, price: lastHigh.price, isHigh: true }
    : { idx: lastLow.idx, price: lastLow.price, isHigh: false }
  if (points.length === 0 || points[points.length - 1].idx !== active.idx) points.push(active)
  for (const pt of points) {
    zigzag[pt.idx] = pt.price - shift
    directions[pt.idx] = pt.isHigh ? 1 : -1
  }
  return { zigzag, directions }
}

/**
 * TD Sequential 神奇九转（DeMark 经典简化实现，A股反转计数）
 * Setup 阶段：
 * - 卖出计数：连续 9 根，每根收盘 > 4 根前收盘（上涨动能衰竭，标记在 K 线上方，红色系，潜在顶部）
 * - 买入计数：连续 9 根，每根收盘 < 4 根前收盘（下跌动能衰竭，标记在 K 线下方，绿色系，潜在底部）
 * 计数被「与 4 根前比较不成立」打断即清零重数；一个序列只输出 1~9（9 高亮），之后的延续不再重复标 9。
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
    if (c > c4) {
      sellCnt++
      buyCnt = 0
      if (sellCnt <= 9) sell[i] = sellCnt
    } else if (c < c4) {
      buyCnt++
      sellCnt = 0
      if (buyCnt <= 9) buy[i] = buyCnt
    } else {
      // 平盘：两计数都中断
      sellCnt = 0
      buyCnt = 0
    }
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
