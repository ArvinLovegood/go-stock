// 分时 VWAP、锚定 VWAP、开盘区间、缺口、自动斐波那契、布林 %B/带宽、NATR、Fisher、换手率、WaveTrend、Chandelier Exit、SSL、Vix Fix、QQE、支撑阻力通道、流动性摆动
import { fisher, natr, sma } from 'ta-lib/js'
import { parseNumStr } from '../format'
import { atrValues, bollingerBands, emaFinite, rsiBundle, smaValues, typicalPrice } from './core'
import { zigzagValues } from './indicators'
import { taOutputs, taValid, taValues } from './talib'

const OPEN_RANGE_BARS = { 1: 30, 5: 6, 15: 2, 30: 1, 60: 1 }

function barTradePrice(high, low, close, vol, amount) {
  if (amount > 0 && vol > 0) {
    let vwap = amount / vol
    // 部分源成交量按手返回，amount/volume 会放大约 100 倍；落回高低区间时按手折算
    if ((vwap > high || vwap < low) && vwap / 100 >= low && vwap / 100 <= high) vwap /= 100
    if (vwap >= low && vwap <= high) return vwap
  }
  return (high + low + close) / 3
}

function rowAmount(row) {
  const n = parseNumStr(row?.amount)
  return Number.isFinite(n) && n > 0 ? n : 0
}

/** 分时 VWAP：每个交易日从开盘重新累计；日线及以上退化为当根成交均价 */
export function sessionVwapValues(highs, lows, closes, vols, days, rows) {
  const out = new Array(closes.length).fill(null)
  let pv = 0
  let vv = 0
  let prevDay = null
  for (let i = 0; i < closes.length; i++) {
    const day = days?.[i] || ''
    if (day !== prevDay) {
      pv = 0
      vv = 0
      prevDay = day
    }
    const px = barTradePrice(highs[i], lows[i], closes[i], vols[i], rowAmount(rows?.[i]))
    const vol = vols[i] > 0 ? vols[i] : 0
    pv += px * vol
    vv += vol
    out[i] = vv > 0 ? pv / vv : px
  }
  return out
}

/** 锚定 VWAP：从最近一个 ZigZag 转折点累计到当前 */
export function anchoredVwapValues(highs, lows, closes, vols, rows) {
  const out = new Array(closes.length).fill(null)
  if (!closes.length) return out
  const { zigzag } = zigzagValues(highs, lows, closes, 5)
  let anchor = 0
  for (let i = 0; i < zigzag.length; i++) {
    if (zigzag[i] != null) anchor = i
  }
  let pv = 0
  let vv = 0
  for (let i = anchor; i < closes.length; i++) {
    const px = barTradePrice(highs[i], lows[i], closes[i], vols[i], rowAmount(rows?.[i]))
    const vol = vols[i] > 0 ? vols[i] : 0
    pv += px * vol
    vv += vol
    out[i] = vv > 0 ? pv / vv : px
  }
  return out
}

/**
 * 开盘区间：分钟线每个交易日开盘后约 30 分钟的高低点。
 * 区间形成过程中高低点随已走出的 K 线扩展，走完后保持到收盘。
 */
export function openingRangeValues(highs, lows, days, klt) {
  const n = highs.length
  const high = new Array(n).fill(null)
  const low = new Array(n).fill(null)
  const need = OPEN_RANGE_BARS[String(klt)] || 0
  if (!need) return { high, low }
  let i = 0
  while (i < n) {
    const day = days?.[i] || ''
    let j = i
    while (j < n && (days?.[j] || '') === day) j++
    let hh = -Infinity
    let ll = Infinity
    const end = Math.min(j, i + need)
    for (let k = i; k < j; k++) {
      if (k < end) {
        if (highs[k] > hh) hh = highs[k]
        if (lows[k] < ll) ll = lows[k]
      }
      if (Number.isFinite(hh) && Number.isFinite(ll)) {
        high[k] = hh
        low[k] = ll
      }
    }
    i = j
  }
  return { high, low }
}

/** 日线缺口：向上缺口 low > 前高，向下缺口 high < 前低；之后价格回到缺口内视为回补 */
export function gapEvents(highs, lows) {
  const events = []
  for (let i = 1; i < highs.length; i++) {
    let dir = 0
    let edge = null
    if (lows[i] > highs[i - 1]) {
      dir = 1
      edge = highs[i - 1]
    } else if (highs[i] < lows[i - 1]) {
      dir = -1
      edge = lows[i - 1]
    }
    if (!dir) continue
    let filled = false
    for (let k = i; k < highs.length; k++) {
      if (dir === 1 && lows[k] <= edge) { filled = true; break }
      if (dir === -1 && highs[k] >= edge) { filled = true; break }
    }
    events.push({ index: i, dir, edge, filled })
  }
  return events
}

/** 最近一段 ZigZag 的斐波那契回撤价位；上涨段从高点回撤，下跌段从低点反弹 */
export function autoFibLevels(highs, lows, closes) {
  const { zigzag } = zigzagValues(highs, lows, closes, 5)
  const pts = []
  for (let i = 0; i < zigzag.length; i++) {
    if (zigzag[i] != null) pts.push({ idx: i, price: zigzag[i] })
  }
  if (pts.length < 2) return []
  const a = pts[pts.length - 2]
  const b = pts[pts.length - 1]
  const hi = Math.max(a.price, b.price)
  const lo = Math.min(a.price, b.price)
  const span = hi - lo
  if (!(span > 0)) return []
  const up = b.price >= a.price
  const ratios = [0, 0.382, 0.5, 0.618, 1]
  return ratios.map((r) => ({
    ratio: r,
    price: up ? hi - span * r : lo + span * r,
  }))
}

export function bollingerStatsValues(closes, period = 20, mult = 2) {
  const { upper, mid, lower } = bollingerBands(closes, period, mult)
  const pctB = new Array(closes.length).fill(null)
  const bandwidth = new Array(closes.length).fill(null)
  for (let i = 0; i < closes.length; i++) {
    if (upper[i] == null || lower[i] == null || mid[i] == null) continue
    const width = upper[i] - lower[i]
    if (width > 0) pctB[i] = (closes[i] - lower[i]) / width
    if (mid[i] !== 0) bandwidth[i] = width / Math.abs(mid[i]) * 100
  }
  return { pctB, bandwidth }
}

export function natrValues(highs, lows, closes, period = 14) {
  return taValues(natr, { high: highs, low: lows, close: closes }, { timePeriod: period })
}

export function fisherValues(highs, lows, period = 10) {
  const [fisherLine, trigger] = taOutputs(['outFisher', 'outTrigger'], fisher, { high: highs, low: lows }, { timePeriod: period })
  return { fisher: fisherLine, trigger }
}

/**
 * WaveTrend（LazyBear）：WT1 为通道偏离的双重 EMA，WT2 为 WT1 的 SMA 信号线。
 * 默认 Channel=10、Average=21、Signal=4，与 TradingView 原版一致。
 */
export function waveTrendValues(highs, lows, closes, channelLen = 10, avgLen = 21, signalLen = 4) {
  const n = closes.length
  const wt1 = new Array(n).fill(null)
  const wt2 = new Array(n).fill(null)
  if (!n) return { wt1, wt2 }
  const ap = typicalPrice(highs, lows, closes)
  const esa = emaFinite(ap, channelLen)
  const absDev = ap.map((v, i) => (esa[i] == null || !Number.isFinite(v) ? null : Math.abs(v - esa[i])))
  const d = emaFinite(absDev, channelLen)
  const ci = new Array(n).fill(null)
  for (let i = 0; i < n; i++) {
    if (esa[i] == null || d[i] == null || !Number.isFinite(ap[i])) continue
    ci[i] = d[i] === 0 ? 0 : (ap[i] - esa[i]) / (0.015 * d[i])
  }
  const tci = emaFinite(ci, avgLen)
  for (let i = 0; i < n; i++) wt1[i] = tci[i]
  const signal = taValid(sma, wt1, { timePeriod: signalLen })
  for (let i = 0; i < n; i++) wt2[i] = signal[i]
  return { wt1, wt2 }
}

/**
 * Chandelier Exit（everget / LeBeau）：多用近 N 根最高收盘 − ATR×倍数，空用最低收盘 + ATR×倍数。
 * 止损只朝有利方向移动；收盘穿越前一根反向止损时翻转。默认 22、3。
 */
export function chandelierExitValues(highs, lows, closes, period = 22, multiplier = 3) {
  const n = closes.length
  const chandelier = new Array(n).fill(null)
  const direction = new Array(n).fill(0)
  const longStop = new Array(n).fill(null)
  const shortStop = new Array(n).fill(null)
  if (!n) return { chandelier, direction, longStop, shortStop }

  const atr = atrValues(highs, lows, closes, period)
  let dir = 1
  for (let i = 0; i < n; i++) {
    if (atr[i] == null || i < period - 1) continue
    let hh = -Infinity
    let ll = Infinity
    for (let j = i - period + 1; j <= i; j++) {
      if (closes[j] > hh) hh = closes[j]
      if (closes[j] < ll) ll = closes[j]
    }
    const atrBand = multiplier * atr[i]
    let ls = hh - atrBand
    let ss = ll + atrBand
    const prevLs = i > 0 ? longStop[i - 1] : null
    const prevSs = i > 0 ? shortStop[i - 1] : null
    if (prevLs != null && closes[i - 1] > prevLs) ls = Math.max(ls, prevLs)
    if (prevSs != null && closes[i - 1] < prevSs) ss = Math.min(ss, prevSs)
    longStop[i] = ls
    shortStop[i] = ss
    const longStopPrev = prevLs ?? ls
    const shortStopPrev = prevSs ?? ss
    if (closes[i] > shortStopPrev) dir = 1
    else if (closes[i] < longStopPrev) dir = -1
    direction[i] = dir
    chandelier[i] = dir === 1 ? ls : ss
  }
  return { chandelier, direction, longStop, shortStop }
}

function rollingSma(values, period) {
  const out = new Array(values.length).fill(null)
  for (let i = period - 1; i < values.length; i++) {
    let sum = 0
    let ok = true
    for (let j = i - period + 1; j <= i; j++) {
      if (values[j] == null || !Number.isFinite(values[j])) { ok = false; break }
      sum += values[j]
    }
    if (ok) out[i] = sum / period
  }
  return out
}

function rollingStdev(values, period) {
  const out = new Array(values.length).fill(null)
  for (let i = period - 1; i < values.length; i++) {
    let sum = 0
    let ok = true
    for (let j = i - period + 1; j <= i; j++) {
      if (values[j] == null || !Number.isFinite(values[j])) { ok = false; break }
      sum += values[j]
    }
    if (!ok) continue
    const mean = sum / period
    let varSum = 0
    for (let j = i - period + 1; j <= i; j++) varSum += (values[j] - mean) ** 2
    out[i] = Math.sqrt(varSum / period)
  }
  return out
}

/**
 * SSL Channel（ErwinBeckers）：SMA(high) 与 SMA(low) 组成通道。
 * 收盘上破均高翻多，下破均低翻空；通道上下沿随方向对调。默认 10。
 */
export function sslChannelValues(highs, lows, closes, period = 10) {
  const n = closes.length
  const sslUp = new Array(n).fill(null)
  const sslDown = new Array(n).fill(null)
  const hlv = new Array(n).fill(0)
  const smaHigh = smaValues(highs, period)
  const smaLow = smaValues(lows, period)
  let state = 0
  for (let i = 0; i < n; i++) {
    if (smaHigh[i] == null || smaLow[i] == null) continue
    if (closes[i] > smaHigh[i]) state = 1
    else if (closes[i] < smaLow[i]) state = -1
    hlv[i] = state
    if (state < 0) {
      sslDown[i] = smaHigh[i]
      sslUp[i] = smaLow[i]
    } else {
      sslDown[i] = smaLow[i]
      sslUp[i] = smaHigh[i]
    }
  }
  return { sslUp, sslDown, hlv }
}

/**
 * Williams Vix Fix（ChrisMoody）：用近端最高收盘与当根最低价衡量恐慌抛售。
 * 默认 pd=22、布林 20×2、回看 50、百分位 0.85。只提示底部，不提示顶部。
 */
export function williamsVixFixValues(lows, closes, pd = 22, bbl = 20, mult = 2, lb = 50, ph = 0.85) {
  const n = closes.length
  const wvf = new Array(n).fill(null)
  const upper = new Array(n).fill(null)
  const rangeHigh = new Array(n).fill(null)
  const alert = new Array(n).fill(false)
  for (let i = pd - 1; i < n; i++) {
    let hh = -Infinity
    for (let j = i - pd + 1; j <= i; j++) if (closes[j] > hh) hh = closes[j]
    if (hh > 0) wvf[i] = ((hh - lows[i]) / hh) * 100
  }
  const mid = rollingSma(wvf, bbl)
  const sd = rollingStdev(wvf, bbl)
  for (let i = 0; i < n; i++) {
    if (mid[i] != null && sd[i] != null) upper[i] = mid[i] + mult * sd[i]
    if (i >= lb - 1) {
      let mx = -Infinity
      let ok = true
      for (let j = i - lb + 1; j <= i; j++) {
        if (wvf[j] == null) { ok = false; break }
        if (wvf[j] > mx) mx = wvf[j]
      }
      if (ok) rangeHigh[i] = mx * ph
    }
    if (wvf[i] != null && ((upper[i] != null && wvf[i] >= upper[i]) || (rangeHigh[i] != null && wvf[i] >= rangeHigh[i]))) {
      alert[i] = true
    }
  }
  return { wvf, upper, rangeHigh, alert }
}

/**
 * QQE：RSI 的 EMA 平滑线 + ATR 风格跟踪线。默认 RSI 14、平滑 5、因子 4.236。
 * QQEF 上穿 QQES 转强，下穿转弱。
 */
export function qqeValues(closes, rsiPeriod = 14, sf = 5, qqeFactor = 4.236) {
  const n = closes.length
  const qqe = new Array(n).fill(null)
  const trail = new Array(n).fill(null)
  const direction = new Array(n).fill(0)
  if (!n) return { qqe, trail, direction }
  const rsi = rsiBundle(closes, rsiPeriod)
  const rsiMa = emaFinite(rsi, sf)
  const wilders = rsiPeriod * 2 - 1
  const atrRsi = new Array(n).fill(null)
  for (let i = 1; i < n; i++) {
    if (rsiMa[i] == null || rsiMa[i - 1] == null) continue
    atrRsi[i] = Math.abs(rsiMa[i] - rsiMa[i - 1])
  }
  const maAtr = emaFinite(atrRsi, wilders)
  const dar = emaFinite(maAtr, wilders).map(v => (v == null ? null : v * qqeFactor))
  let longband = 0
  let shortband = 0
  let trend = 1
  let started = false
  for (let i = 0; i < n; i++) {
    qqe[i] = rsiMa[i]
    if (rsiMa[i] == null || dar[i] == null) continue
    const newLong = rsiMa[i] - dar[i]
    const newShort = rsiMa[i] + dar[i]
    if (!started) {
      longband = newLong
      shortband = newShort
      started = true
    } else {
      const prevRsi = rsiMa[i - 1]
      const prevLong = longband
      const prevShort = shortband
      longband = prevRsi > prevLong && rsiMa[i] > prevLong ? Math.max(prevLong, newLong) : newLong
      shortband = prevRsi < prevShort && rsiMa[i] < prevShort ? Math.min(prevShort, newShort) : newShort
      if (prevRsi <= prevShort && rsiMa[i] > prevShort) trend = 1
      else if (prevRsi >= prevLong && rsiMa[i] < prevLong) trend = -1
    }
    direction[i] = trend
    trail[i] = trend === 1 ? longband : shortband
  }
  return { qqe, trail, direction }
}

function pivotPoints(highs, lows, left, right) {
  const highsOut = []
  const lowsOut = []
  for (let i = left; i < highs.length - right; i++) {
    let isHigh = true
    let isLow = true
    for (let j = 1; j <= left; j++) {
      if (highs[i] <= highs[i - j] || lows[i] >= lows[i - j]) {
        if (highs[i] <= highs[i - j]) isHigh = false
        if (lows[i] >= lows[i - j]) isLow = false
      }
    }
    for (let j = 1; j <= right; j++) {
      if (highs[i] < highs[i + j]) isHigh = false
      if (lows[i] > lows[i + j]) isLow = false
    }
    if (isHigh) highsOut.push({ idx: i, price: highs[i] })
    if (isLow) lowsOut.push({ idx: i, price: lows[i] })
  }
  return { pivotHighs: highsOut, pivotLows: lowsOut }
}

/**
 * 支撑阻力通道：把回看期内相近的摆动高低点收成通道，保留强度最高且互不重叠的若干条。
 * 默认 pivot=10、通道宽度=近 300 根振幅的 10%、最多 6 条。
 */
export function srChannelValues(highs, lows, {
  pivotLen = 10,
  channelPct = 10,
  maxChannels = 6,
  lookback = 290,
} = {}) {
  const n = highs.length
  if (n < pivotLen * 2 + 1) return { channels: [] }
  const from = Math.max(0, n - lookback)
  const { pivotHighs, pivotLows } = pivotPoints(highs, lows, pivotLen, pivotLen)
  const pivots = [...pivotHighs, ...pivotLows]
    .filter(p => p.idx >= from)
    .sort((a, b) => a.price - b.price)
  if (!pivots.length) return { channels: [] }

  let hh = -Infinity
  let ll = Infinity
  const rangeFrom = Math.max(0, n - 300)
  for (let i = rangeFrom; i < n; i++) {
    if (highs[i] > hh) hh = highs[i]
    if (lows[i] < ll) ll = lows[i]
  }
  const width = Math.max((hh - ll) * channelPct / 100, Number.EPSILON)
  const candidates = []
  for (let i = 0; i < pivots.length; i++) {
    let hi = pivots[i].price
    let lo = pivots[i].price
    let strength = 0
    let startIdx = pivots[i].idx
    for (let j = 0; j < pivots.length; j++) {
      if (Math.abs(pivots[j].price - pivots[i].price) <= width || (pivots[j].price <= hi && pivots[j].price >= lo)) {
        const nextHi = Math.max(hi, pivots[j].price)
        const nextLo = Math.min(lo, pivots[j].price)
        if (nextHi - nextLo <= width) {
          hi = nextHi
          lo = nextLo
          strength++
          if (pivots[j].idx < startIdx) startIdx = pivots[j].idx
        }
      }
    }
    if (strength >= 2) candidates.push({ top: hi, bot: lo, strength, startIdx })
  }
  candidates.sort((a, b) => b.strength - a.strength || a.top - b.top)
  const channels = []
  for (const c of candidates) {
    if (channels.some(ch => !(c.top < ch.bot || c.bot > ch.top))) continue
    channels.push(c)
    if (channels.length >= maxChannels) break
  }
  return { channels: channels.sort((a, b) => b.top - a.top) }
}

/**
 * 流动性摆动：摆动高点影线为买方流动性，摆动低点影线为卖方流动性。
 * 后续价格刺穿影线极值视为已被扫掉。默认左右各 5 根确认。
 */
export function liquiditySwingValues(opens, highs, lows, closes, swingLen = 5) {
  const n = highs.length
  const zones = []
  if (n < swingLen * 2 + 1) return { zones }
  for (let i = swingLen; i < n - swingLen; i++) {
    let isHigh = true
    let isLow = true
    for (let j = 1; j <= swingLen; j++) {
      if (highs[i] <= highs[i - j] || highs[i] <= highs[i + j]) isHigh = false
      if (lows[i] >= lows[i - j] || lows[i] >= lows[i + j]) isLow = false
    }
    if (isHigh) {
      const bot = Math.max(opens[i] ?? closes[i], closes[i])
      zones.push({ idx: i, top: highs[i], bot: Math.min(bot, highs[i]), bull: false, swept: false, sweepIdx: null, touches: 0 })
    }
    if (isLow) {
      const top = Math.min(opens[i] ?? closes[i], closes[i])
      zones.push({ idx: i, top: Math.max(top, lows[i]), bot: lows[i], bull: true, swept: false, sweepIdx: null, touches: 0 })
    }
  }
  for (const z of zones) {
    for (let k = z.idx + swingLen + 1; k < n; k++) {
      const touched = z.bull ? lows[k] <= z.top && highs[k] >= z.bot : highs[k] >= z.bot && lows[k] <= z.top
      if (touched) z.touches++
      if (z.bull ? lows[k] < z.bot : highs[k] > z.top) {
        z.swept = true
        z.sweepIdx = k
        break
      }
    }
  }
  return { zones }
}

/** 换手率序列，单位为百分数；缺失为 null */
export function turnoverValues(rows) {
  return (rows || []).map((r) => {
    const n = parseNumStr(r?.turnoverRate)
    return Number.isFinite(n) ? n : null
  })
}

/** 把按时间升序的点按“不超过该根 K 线时间的最近一点”对齐到 K 线 */
export function alignStepSeries(times, points) {
  const out = new Array(times.length).fill(null)
  if (!points?.length) return out
  let j = 0
  let last = null
  for (let i = 0; i < times.length; i++) {
    const t = Number(times[i])
    while (j < points.length && points[j].timeSec <= t) {
      last = points[j].value
      j++
    }
    out[i] = last
  }
  return out
}
