// SMC 信号引擎：以结构事件（CHoCH/BOS/OB 回测/扫流动性回收）为骨架，
// 叠加趋势（EMA/Supertrend）、动量（RSI/MACD）、量能、ADX 震荡过滤与高周期共振打分，
// 输出主图 B/S 买卖点及建议入场/止损/止盈。纯因果：第 i 根只用 [0, i] 数据。
import { atrValues, emaFinite, macdBundle, rsiBundle } from './core'
import { supertrendValues, adxValues } from './indicators'
import { smcValues } from './smc'

/** 由突破事件回放出的逐根结构方向序列（+1 多 / -1 空 / 0 未定） */
function trendSeriesFromBreaks(n, breaks) {
  const arr = new Array(n).fill(0)
  const sorted = [...breaks].sort((a, b) => a.toIdx - b.toIdx)
  let t = 0
  let bi = 0
  for (let i = 0; i < n; i++) {
    while (bi < sorted.length && sorted[bi].toIdx <= i) {
      t = sorted[bi].bull ? 1 : -1
      bi++
    }
    arr[i] = t
  }
  return arr
}

/** 逐根量比（相对前 20 根均量） */
function volumeRatioSeries(vols) {
  const out = new Array(vols.length).fill(0)
  let sum = 0
  for (let i = 0; i < vols.length; i++) {
    if (i >= 20) out[i] = sum > 0 ? (vols[i] || 0) / (sum / 20) : 0
    sum += vols[i] || 0
    if (i >= 20) sum -= vols[i - 20] || 0
  }
  return out
}

/** 在按 idx 升序的摆动点数组中找 <= idx 的最后一个 */
function nearestBefore(points, idx) {
  if (!points || !points.length) return null
  let lo = 0
  let hi = points.length - 1
  let res = null
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (points[mid].idx <= idx) {
      res = points[mid]
      lo = mid + 1
    } else {
      hi = mid - 1
    }
  }
  return res
}

/**
 * @param {number[]} highs
 * @param {number[]} lows
 * @param {number[]} closes
 * @param {number[]} opens
 * @param {number[]|null} volumes
 * @param {object} opts { internalLen, swingLen, eqAtrMult, obMitigateByClose, htfTrend, minScore, lookback, closedIdx }
 */
export function smcSignalValues(highs, lows, closes, opens, volumes = null, opts = {}) {
  const {
    internalLen = 5,
    swingLen = 50,
    eqAtrMult = 0.15,
    obMitigateByClose = true,
    htfTrend = 0,
    minScore = 60,
    lookback = 5,
    closedIdx = null,
  } = opts || {}
  const n = closes.length
  const smc = smcValues(highs, lows, closes, opens, internalLen, swingLen, { volumes, eqAtrMult, obMitigateByClose })
  const emptyLatest = {
    index: n > 0 ? n - 1 : -1,
    side: null,
    bias: 'neutral',
    bullScore: 0,
    bearScore: 0,
    reasons: [],
    entry: null,
    stop: null,
    tp1: null,
    tp2: null,
  }
  if (!n) return { smc, buys: [], sells: [], latest: emptyLatest }

  const atr = atrValues(highs, lows, closes, 14)
  const ema20 = emaFinite(closes, 20)
  const ema60 = emaFinite(closes, 60)
  const { direction: stDir } = supertrendValues(highs, lows, closes, 10, 3)
  const { adx } = adxValues(highs, lows, closes, 14)
  const rsi = rsiBundle(closes)
  const macd = macdBundle(closes)
  const volRatio = volumes && volumes.length ? volumeRatioSeries(volumes) : new Array(n).fill(0)
  const swingTrendSeries = trendSeriesFromBreaks(n, [...smc.swingBosLines, ...smc.swingChochLines])
  const intTrendSeries = trendSeriesFromBreaks(n, [...smc.bosLines, ...smc.chochLines])
  const obs = smc.orderBlocks || []
  const fvgs = smc.fvgZones || []
  const swingLows = smc.swingLowPoints || []
  const swingHighs = smc.swingHighPoints || []

  const eventsByBar = new Map()
  for (const ev of smc.events || []) {
    if (!eventsByBar.has(ev.idx)) eventsByBar.set(ev.idx, [])
    eventsByBar.get(ev.idx).push(ev)
  }

  const activeObAt = (i, dir) => {
    for (let j = obs.length - 1; j >= 0; j--) {
      const ob = obs[j]
      if (ob.bull !== (dir === 1)) continue
      if ((ob.breakIdx ?? ob.idx) > i) continue
      if (ob.mitigated && (ob.mitigatedIdx ?? Infinity) <= i) continue
      return ob
    }
    return null
  }

  const scoreAt = (i, dir) => {
    let score = 0
    const reasons = []
    const isBull = dir === 1
    // 1) 结构方向
    const sw = swingTrendSeries[i]
    const it = intTrendSeries[i]
    if (sw === dir) {
      score += 18
      reasons.push(isBull ? '摆动多头结构' : '摆动空头结构')
    } else if (it === dir) {
      score += 10
      reasons.push(isBull ? '内部多头结构' : '内部空头结构')
    }
    // 2) 最近结构事件（回看 lookback 根）
    let freshChoch = false
    let freshBos = false
    let freshSweep = false
    let freshObRetest = null
    for (let k = i; k >= Math.max(0, i - lookback); k--) {
      for (const ev of eventsByBar.get(k) || []) {
        if (ev.bull !== isBull) continue
        if (ev.type === 'choch' && !freshChoch) {
          freshChoch = true
          score += 14
          reasons.push(`${ev.scope === 'swing' ? '摆动' : '内部'}CHoCH转${isBull ? '多' : '空'}`)
        } else if (ev.type === 'bos' && !freshBos) {
          freshBos = true
          score += 7
          reasons.push(`${ev.scope === 'swing' ? '摆动' : '内部'}BOS延续`)
        } else if (ev.type === 'sweep_reclaim' && !freshSweep) {
          freshSweep = true
          score += 10
          reasons.push(ev.kind === 'EQL' ? '扫EQL回流' : '扫EQH回流')
        } else if (ev.type === 'ob_retest' && !freshObRetest) {
          freshObRetest = ev
          score += Math.round(8 + (ev.quality || 50) / 20)
          reasons.push(`回测${isBull ? '看涨' : '看跌'}OB·${ev.quality ?? '--'}`)
        }
      }
    }
    // 3) 当前价位于同向活跃 OB 内
    const activeOb = activeObAt(i, dir)
    if (activeOb) {
      const inZone = closes[i] >= activeOb.bot && closes[i] <= activeOb.top
      if (inZone && !freshObRetest) {
        score += Math.round(10 + (activeOb.quality || 50) / 10)
        reasons.push(`位于${isBull ? '看涨' : '看跌'}OB·${activeOb.quality ?? '--'}`)
      } else if (inZone) {
        score += 4
      }
    }
    // 4) 回踩同向未回补 FVG
    let nearFvg = false
    for (const fz of fvgs) {
      if (fz.bull !== isBull) continue
      if (fz.endIdx > i) continue
      if (fz.mitigated && (fz.mitigatedIdx ?? Infinity) <= i) continue
      if (closes[i] >= fz.bot && closes[i] <= fz.top) {
        nearFvg = true
        break
      }
    }
    if (nearFvg) {
      score += 6
      reasons.push('回踩FVG')
    }
    // 5) 趋势过滤 EMA / Supertrend
    const e20 = ema20[i]
    const e60 = ema60[i]
    if (e20 != null && e60 != null) {
      if ((isBull && e20 > e60 && closes[i] > e20) || (!isBull && e20 < e60 && closes[i] < e20)) {
        score += 10
        reasons.push(isBull ? 'EMA多头排列' : 'EMA空头排列')
      }
    }
    if (stDir[i] === dir) {
      score += 8
      reasons.push(isBull ? 'Supertrend多' : 'Supertrend空')
    }
    // 6) 动量 RSI / MACD
    const rv = rsi[i]
    if (rv != null) {
      if (isBull && rv < 35) {
        score += 5
        reasons.push('RSI超卖')
      } else if (isBull && rv > 50) {
        score += 3
      } else if (!isBull && rv > 65) {
        score += 5
        reasons.push('RSI超买')
      } else if (!isBull && rv < 50) {
        score += 3
      }
    }
    const h = macd.hist?.[i]
    const hp = macd.hist?.[i - 1]
    if (h != null && hp != null) {
      if ((isBull && h > hp) || (!isBull && h < hp)) {
        score += 5
        reasons.push(isBull ? 'MACD动量转强' : 'MACD动量转弱')
      }
    }
    // 7) 量能确认
    const vr = volRatio[i]
    if (vr >= 1.5) {
      score += 8
      reasons.push(`放量${vr.toFixed(1)}x`)
    } else if (vr >= 1.1) {
      score += 4
    }
    // 8) ADX 震荡过滤
    const av = adx[i]
    if (av != null) {
      if (av >= 20) {
        score += 6
        reasons.push(`ADX${Math.round(av)}`)
      } else if (av < 15 && !freshChoch) {
        score -= 10
        reasons.push('震荡降权')
      }
    }
    // 9) 高周期共振
    if (htfTrend && htfTrend === dir) {
      score += 8
      reasons.push('高周期共振')
    }
    return { score: Math.max(0, Math.min(100, Math.round(score))), reasons: reasons.slice(0, 8) }
  }

  const levelsAt = (i, dir, activeOb) => {
    const c = closes[i]
    const a = atr[i] != null && atr[i] > 0 ? atr[i] : c * 0.01
    let stop = null
    if (activeOb) stop = dir === 1 ? activeOb.bot : activeOb.top
    if (stop == null) {
      const pv = nearestBefore(dir === 1 ? swingLows : swingHighs, i)
      if (pv) stop = pv.price
    }
    if (stop == null) stop = dir === 1 ? c - 1.5 * a : c + 1.5 * a
    const buf = a * 0.25
    stop = dir === 1 ? stop - buf : stop + buf
    if (dir === 1 ? stop >= c : stop <= c) stop = dir === 1 ? c - 1.2 * a : c + 1.2 * a
    const risk = Math.abs(c - stop)
    let tp1 = dir === 1 ? c + risk * 2 : c - risk * 2
    let tp2 = dir === 1 ? c + risk * 3 : c - risk * 3
    const opp = nearestBefore(dir === 1 ? swingHighs : swingLows, i)
    if (opp && (dir === 1 ? opp.price > c + risk * 0.6 : opp.price < c - risk * 0.6)) {
      tp1 = opp.price
      tp2 = dir === 1 ? Math.max(tp1 + risk, c + risk * 3) : Math.min(tp1 - risk, c - risk * 3)
    }
    return { entry: c, stop, tp1, tp2 }
  }

  const buys = []
  const sells = []
  let lastSide = 0
  let lastIdx = -100
  for (let i = 1; i < n; i++) {
    const bull = scoreAt(i, 1)
    const bear = scoreAt(i, -1)
    let side = 0
    if (bull.score >= minScore && bull.score >= bear.score + 10) side = 1
    else if (bear.score >= minScore && bear.score >= bull.score + 10) side = -1
    if (!side) continue
    const cur = side === 1 ? bull : bear
    if (side === lastSide && i - lastIdx < 3) {
      // 同一波信号去重：保留分数更高的位置
      const list = side === 1 ? buys : sells
      const prev = list[list.length - 1]
      if (prev && cur.score > prev.score) {
        const lv = levelsAt(i, side, activeObAt(i, side))
        Object.assign(prev, { i, score: cur.score, price: closes[i], reasons: cur.reasons, ...lv })
      }
      continue
    }
    const lv = levelsAt(i, side, activeObAt(i, side))
    const item = { i, score: cur.score, price: closes[i], side: side === 1 ? 'buy' : 'sell', reasons: cur.reasons, ...lv }
    if (side === 1) buys.push(item)
    else sells.push(item)
    lastSide = side
    lastIdx = i
  }

  // 指定 K 线位置的评分与建议（因果口径：只用该根及之前的数据），供卡片默认/鼠标悬停实时计算
  const makeLatest = (idx) => {
    const i = Math.max(0, Math.min(n - 1, idx))
    const bull = scoreAt(i, 1)
    const bear = scoreAt(i, -1)
    let bias = 'neutral'
    let side = 0
    if (bull.score >= bear.score + 10) {
      bias = 'bull'
      side = 1
    } else if (bear.score >= bull.score + 10) {
      bias = 'bear'
      side = -1
    }
    return {
      index: i,
      side: side === 1 ? 'buy' : side === -1 ? 'sell' : null,
      bias,
      bullScore: bull.score,
      bearScore: bear.score,
      reasons: side === 1 ? bull.reasons : side === -1 ? bear.reasons : [],
      ...(side ? levelsAt(i, side, activeObAt(i, side)) : { entry: null, stop: null, tp1: null, tp2: null }),
    }
  }
  const cIdx = closedIdx != null && closedIdx >= 0 && closedIdx < n ? closedIdx : n - 1
  const latest = makeLatest(cIdx)

  return {
    smc,
    buys: buys.length > 80 ? buys.slice(-80) : buys,
    sells: sells.length > 80 ? sells.slice(-80) : sells,
    latest,
    evaluateAt: (idx) => makeLatest(idx),
  }
}
