/**
 * 监控可选提醒族：不并入 15 路买卖点共振，避免改历史信号口径。
 * 在已收盘序列上检查最新一根和前一根，扫描晚一根时仍能补报。
 */
import {
  fisherValues,
  gapEvents,
  openingRangeValues,
  sessionVwapValues,
} from './calc'
import { DAILY_LIKE_KLT } from './constants'

const LOOKBACK = 1

function lastCross(prevClose, close, prevLevel, level) {
  if (![prevClose, close, prevLevel, level].every(Number.isFinite)) return null
  if (prevClose <= prevLevel && close > level) return 'buy'
  if (prevClose >= prevLevel && close < level) return 'sell'
  return null
}

function scanRecent(length, check) {
  const last = length - 1
  const from = Math.max(1, last - LOOKBACK)
  for (let i = last; i >= from; i--) {
    const hit = check(i)
    if (hit) return hit
  }
  return null
}

/** 分钟线：收盘价突破当日开盘区间 */
export function detectOpenRangeBreak(highs, lows, closes, days, klt) {
  if (DAILY_LIKE_KLT.has(String(klt)) || closes.length < 3) return null
  const { high, low } = openingRangeValues(highs, lows, days, klt)
  return scanRecent(closes.length, (i) => {
    if (high[i] == null || low[i] == null || high[i - 1] == null) return null
    // 区间尚未走完时高低点仍在扩展，不报突破
    if (high[i] !== high[i - 1] || low[i] !== low[i - 1]) return null
    let kind = null
    if (closes[i - 1] <= high[i] && closes[i] > high[i]) kind = 'buy'
    else if (closes[i - 1] >= low[i] && closes[i] < low[i]) kind = 'sell'
    if (!kind) return null
    return { kind, i, detail: kind === 'buy' ? '收盘突破开盘区间上沿' : '收盘跌破开盘区间下沿' }
  })
}

/** 分钟线：收盘价穿越当日累计 VWAP */
export function detectSessionVwapCross(highs, lows, closes, vols, days, rows, klt) {
  if (DAILY_LIKE_KLT.has(String(klt)) || closes.length < 3) return null
  const vwap = sessionVwapValues(highs, lows, closes, vols, days, rows)
  return scanRecent(closes.length, (i) => {
    const kind = lastCross(closes[i - 1], closes[i], vwap[i - 1], vwap[i])
    if (!kind) return null
    return { kind, i, detail: kind === 'buy' ? '收盘上穿分时 VWAP' : '收盘下穿分时 VWAP' }
  })
}

function gapFilledBy(event, highs, lows, upto) {
  for (let k = event.index; k <= upto; k++) {
    if (event.dir === 1 && lows[k] <= event.edge) return true
    if (event.dir === -1 && highs[k] >= event.edge) return true
  }
  return false
}

/** 日线：指定一根出现缺口，或回补了此前仍未补上的缺口 */
export function detectGapSignal(highs, lows, klt) {
  if (String(klt) !== '101' || highs.length < 3) return null
  const events = gapEvents(highs, lows)
  if (!events.length) return null
  return scanRecent(highs.length, (i) => {
    const fresh = events.find((e) => e.index === i)
    if (fresh) {
      return {
        kind: fresh.dir === 1 ? 'buy' : 'sell',
        i,
        detail: fresh.dir === 1 ? '日线向上缺口' : '日线向下缺口',
      }
    }
    for (let n = events.length - 1; n >= 0; n--) {
      const event = events[n]
      if (event.index >= i) continue
      if (gapFilledBy(event, highs, lows, i - 1)) continue
      if (!gapFilledBy(event, highs, lows, i)) continue
      return {
        kind: event.dir === 1 ? 'sell' : 'buy',
        i,
        detail: event.dir === 1 ? '向上缺口回补' : '向下缺口回补',
      }
    }
    return null
  })
}

/** Fisher 线上穿/下穿信号线 */
export function detectFisherCross(highs, lows) {
  if (highs.length < 15) return null
  const { fisher, trigger } = fisherValues(highs, lows, 10)
  return scanRecent(highs.length, (i) => {
    const kind = lastCross(fisher[i - 1], fisher[i], trigger[i - 1], trigger[i])
    if (!kind) return null
    return { kind, i, detail: kind === 'buy' ? 'Fisher 上穿信号线' : 'Fisher 下穿信号线' }
  })
}

/**
 * 资金费率极值：绝对值达到 0.05% 视为拥挤。
 * 只在进入极值或方向翻转时提醒，极值持续期间不按每根 K 线重复报。
 * 正费率偏空（多头拥挤），负费率偏多。
 * points 的 value 已是百分数。
 */
export function detectFundingExtreme(points) {
  if (!Array.isArray(points) || !points.length) return null
  const last = points[points.length - 1]
  const v = Number(last?.value)
  if (!Number.isFinite(v) || Math.abs(v) < 0.05) return null
  const prev = points.length > 1 ? Number(points[points.length - 2]?.value) : NaN
  const prevSameSide = Number.isFinite(prev) && Math.abs(prev) >= 0.05 && Math.sign(prev) === Math.sign(v)
  if (prevSameSide) return null
  return {
    kind: v > 0 ? 'sell' : 'buy',
    detail: `资金费率 ${v.toFixed(4)}%`,
    timeSec: last.timeSec,
  }
}

/**
 * 价格与持仓量背离：价格上涨而持仓下降视为虚涨；价格下跌而持仓下降视为空头回补。
 */
export function detectOiDivergence(closes, oiSeries) {
  if (!closes || closes.length < 3 || !oiSeries || oiSeries.length < 3) return null
  return scanRecent(closes.length, (i) => {
    const px0 = closes[i - 1]
    const px1 = closes[i]
    const oi0 = oiSeries[i - 1]
    const oi1 = oiSeries[i]
    if (![px0, px1, oi0, oi1].every(Number.isFinite) || oi0 === 0) return null
    // 持仓量没有变化时，不能当成背离
    if (oi1 === oi0) return null
    const pxUp = px1 > px0
    const pxDn = px1 < px0
    const oiDn = oi1 < oi0
    if (pxUp && oiDn) return { kind: 'sell', i, detail: '价格上涨但持仓量下降' }
    if (pxDn && oiDn) return { kind: 'buy', i, detail: '价格下跌且持仓量下降' }
    return null
  })
}
