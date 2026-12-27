// 分时 VWAP、锚定 VWAP、开盘区间、缺口、自动斐波那契、布林 %B/带宽、NATR、Fisher、换手率
import { fisher, natr } from 'ta-lib/js'
import { parseNumStr } from '../format'
import { bollingerBands } from './core'
import { zigzagValues } from './indicators'
import { taOutputs, taValues } from './talib'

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
