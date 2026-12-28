// SMC 结构：摆动确认、收盘突破 BOS/CHoCH、订单块（质量评分/回测/失效/Breaker）、
// 等高/等低流动性（扫荡与回收）、溢价折价区间，并输出统一的结构事件供信号引擎使用
import { atrValues } from './core'

function isPivotHigh(highs, idx, len) {
  if (idx < len || idx + len >= highs.length) return false
  for (let j = 1; j <= len; j++) {
    if (highs[idx] <= highs[idx - j] || highs[idx] <= highs[idx + j]) return false
  }
  return true
}

function isPivotLow(lows, idx, len) {
  if (idx < len || idx + len >= lows.length) return false
  for (let j = 1; j <= len; j++) {
    if (lows[idx] >= lows[idx - j] || lows[idx] >= lows[idx + j]) return false
  }
  return true
}

/** 某根 K 线相对前 window 根均量的量比（无成交量数据返回 0） */
function volumeRatioAt(volumes, idx, window = 20) {
  if (!volumes || !volumes.length) return 0
  const start = Math.max(0, idx - window)
  let sum = 0
  let cnt = 0
  for (let k = start; k < idx; k++) {
    const v = volumes[k]
    if (v > 0) {
      sum += v
      cnt++
    }
  }
  if (!cnt) return 0
  const cur = volumes[idx]
  if (!(cur > 0)) return 0
  return cur / (sum / cnt)
}

function findOrderBlock(opens, highs, lows, closes, fromIdx, toIdx, bull) {
  const start = Math.max(0, fromIdx)
  const end = Math.min(closes.length - 1, toIdx)
  if (end <= start) return null
  for (let k = end - 1; k >= start; k--) {
    const bearish = closes[k] < opens[k]
    const bullish = closes[k] > opens[k]
    if (bull ? bearish : bullish) {
      return { idx: k, top: highs[k], bot: lows[k], bull }
    }
  }
  let best = start
  for (let k = start; k < end; k++) {
    if (bull ? lows[k] < lows[best] : highs[k] > highs[best]) best = k
  }
  return { idx: best, top: highs[best], bot: lows[best], bull }
}

/**
 * 订单块失效判定与回测统计：
 * - byClose=true（默认）：收盘跌破/升破远端才失效（影线刺入不算破，更符合 SMC 口径）
 * - 记录首次回测（firstTouchIdx）与回测次数（retests，每次重新进入区域计一次）
 */
function markMitigation(blocks, highs, lows, closes, byClose = true) {
  for (const ob of blocks) {
    const from = (ob.breakIdx ?? ob.idx) + 1
    ob.retests = 0
    ob.firstTouchIdx = null
    for (let k = from; k < highs.length; k++) {
      const overlap = highs[k] >= ob.bot && lows[k] <= ob.top
      if (overlap) {
        if (ob.firstTouchIdx == null) ob.firstTouchIdx = k
        const prevOverlap = k > from && highs[k - 1] >= ob.bot && lows[k - 1] <= ob.top
        if (!prevOverlap && !ob.mitigated) ob.retests++
      }
      const violated = byClose
        ? (ob.bull ? closes[k] < ob.bot : closes[k] > ob.top)
        : (ob.bull ? lows[k] <= ob.bot : highs[k] >= ob.top)
      if (violated) {
        ob.mitigated = true
        ob.mitigatedIdx = k
        break
      }
    }
  }
}

function collectFvg(highs, lows) {
  const fvgZones = []
  const len = highs.length
  for (let i = 2; i < len; i++) {
    const bullFvgTop = lows[i]
    const bullFvgBot = highs[i - 2]
    if (bullFvgTop > bullFvgBot) {
      fvgZones.push({ startIdx: i - 2, endIdx: i, top: bullFvgTop, bot: bullFvgBot, bull: true, mitigated: false, mitigatedIdx: null })
    }
    const bearFvgBot = highs[i]
    const bearFvgTop = lows[i - 2]
    if (bearFvgBot < bearFvgTop) {
      fvgZones.push({ startIdx: i - 2, endIdx: i, top: bearFvgTop, bot: bearFvgBot, bull: false, mitigated: false, mitigatedIdx: null })
    }
  }
  for (const fz of fvgZones) {
    for (let k = fz.endIdx + 1; k < len; k++) {
      if (fz.bull && lows[k] <= fz.bot) {
        fz.mitigated = true
        fz.mitigatedIdx = k
        break
      }
      if (!fz.bull && highs[k] >= fz.top) {
        fz.mitigated = true
        fz.mitigatedIdx = k
        break
      }
    }
  }
  return fvgZones
}

function equalTolerance(atrArr, price, idx, atrMult = 0.15) {
  const atr = atrArr[idx]
  const mult = Number.isFinite(atrMult) && atrMult > 0 ? atrMult : 0.15
  if (atr != null && atr > 0) return atr * mult
  return Math.max(Math.abs(price) * 0.0015, Number.EPSILON)
}

function collectEquals(pivots, atrArr, highs, lows, closes, bull, atrMult = 0.15) {
  const equals = []
  for (let i = 1; i < pivots.length; i++) {
    const a = pivots[i - 1]
    const b = pivots[i]
    const tol = equalTolerance(atrArr, b.price, b.idx, atrMult)
    if (Math.abs(a.price - b.price) > tol) continue
    const price = bull ? Math.min(a.price, b.price) : Math.max(a.price, b.price)
    const item = {
      fromIdx: a.idx,
      toIdx: b.idx,
      price,
      bull,
      swept: false,
      sweepIdx: null,
      reclaimed: false,
      reclaimIdx: null,
    }
    for (let k = b.idx + 1; k < highs.length; k++) {
      if (bull ? lows[k] < price : highs[k] > price) {
        item.swept = true
        item.sweepIdx = k
        break
      }
    }
    if (item.swept) {
      // 扫荡后 3 根内收盘回到区间内 → 流动性回收（Sweep & Reclaim）
      const end = Math.min(closes.length - 1, item.sweepIdx + 3)
      for (let k = item.sweepIdx; k <= end; k++) {
        if (bull ? closes[k] > price : closes[k] < price) {
          item.reclaimed = true
          item.reclaimIdx = k
          break
        }
      }
    }
    equals.push(item)
  }
  return equals
}

function runStructure(highs, lows, closes, opens, len, scope, opts = {}) {
  const { volumes = null, obMitigateByClose = true } = opts
  const n = closes.length
  const highSeries = new Array(n).fill(null)
  const lowSeries = new Array(n).fill(null)
  const highPoints = []
  const lowPoints = []
  const bosLines = []
  const chochLines = []
  const orderBlocks = []
  let lastHigh = null
  let lastLow = null
  let prevHighPrice = null
  let prevLowPrice = null
  let trend = 0

  const pushBreak = (bar, pivot, bull) => {
    const choch = bull ? trend === -1 : trend === 1
    const line = {
      time: bar,
      fromIdx: pivot.idx,
      fromPrice: pivot.price,
      toIdx: bar,
      toPrice: pivot.price,
      type: choch ? 'choch' : 'bos',
      bull,
      scope,
    }
    if (choch) chochLines.push(line)
    else bosLines.push(line)
    const obFrom = bull ? (lastLow?.idx ?? pivot.idx) : (lastHigh?.idx ?? pivot.idx)
    const ob = findOrderBlock(opens, highs, lows, closes, obFrom, bar, bull)
    if (ob) {
      orderBlocks.push({
        ...ob,
        breakIdx: bar,
        scope,
        mitigated: false,
        mitigatedIdx: null,
        retests: 0,
        firstTouchIdx: null,
        volRatio: volumeRatioAt(volumes, ob.idx),
        fvgOverlap: false,
        quality: 50,
      })
    }
    trend = bull ? 1 : -1
    pivot.broken = true
  }

  for (let i = 0; i < n; i++) {
    const pivotIdx = i - len
    if (pivotIdx >= len) {
      if (isPivotHigh(highs, pivotIdx, len)) {
        highSeries[pivotIdx] = highs[pivotIdx]
        const label = prevHighPrice == null ? 'H' : (highs[pivotIdx] > prevHighPrice ? 'HH' : 'LH')
        highPoints.push({ idx: pivotIdx, price: highs[pivotIdx], label, confirmIdx: i })
        prevHighPrice = highs[pivotIdx]
        lastHigh = { idx: pivotIdx, price: highs[pivotIdx], broken: false }
      }
      if (isPivotLow(lows, pivotIdx, len)) {
        lowSeries[pivotIdx] = lows[pivotIdx]
        const label = prevLowPrice == null ? 'L' : (lows[pivotIdx] > prevLowPrice ? 'HL' : 'LL')
        lowPoints.push({ idx: pivotIdx, price: lows[pivotIdx], label, confirmIdx: i })
        prevLowPrice = lows[pivotIdx]
        lastLow = { idx: pivotIdx, price: lows[pivotIdx], broken: false }
      }
    }
    if (lastHigh && !lastHigh.broken && closes[i] > lastHigh.price) pushBreak(i, lastHigh, true)
    if (lastLow && !lastLow.broken && closes[i] < lastLow.price) pushBreak(i, lastLow, false)
  }

  markMitigation(orderBlocks, highs, lows, closes, obMitigateByClose)
  return {
    highSeries,
    lowSeries,
    highPoints,
    lowPoints,
    bosLines,
    chochLines,
    orderBlocks,
    trend,
    lastHigh,
    lastLow,
  }
}

/**
 * SMC：内部结构默认 5 期，摆动结构默认 50 期（可通过参数调整）。
 * 摆动点在右侧 len 根确认后才生效；BOS/CHoCH 以收盘价突破最近未破结构位为准。
 * opts：
 *  - volumes：成交量序列（用于 OB 量比与质量评分）
 *  - eqAtrMult：等高/等低流动性容差（ATR 倍数，默认 0.15）
 *  - obMitigateByClose：OB 失效是否以收盘跌破/升破远端为准（默认 true）
 */
export function smcValues(highs, lows, closes, opens, internalLen = 5, swingLen = 50, opts = {}) {
  const len = closes.length
  const empty = {
    swingHighs: new Array(len).fill(null),
    swingLows: new Array(len).fill(null),
    intHighs: new Array(len).fill(null),
    intLows: new Array(len).fill(null),
    bosLines: [],
    chochLines: [],
    swingBosLines: [],
    swingChochLines: [],
    fvgZones: [],
    orderBlocks: [],
    swingHighPoints: [],
    swingLowPoints: [],
    intHighPoints: [],
    intLowPoints: [],
    equalHighs: [],
    equalLows: [],
    dealingRange: null,
    internalTrend: 0,
    swingTrend: 0,
    events: [],
    breakers: [],
  }
  if (!len) return empty

  const { volumes = null, eqAtrMult = 0.15, obMitigateByClose = true } = opts || {}
  const internal = runStructure(highs, lows, closes, opens, Math.max(1, internalLen), 'internal', { volumes, obMitigateByClose })
  const swing = runStructure(highs, lows, closes, opens, Math.max(1, swingLen), 'swing', { volumes, obMitigateByClose })
  const atrArr = atrValues(highs, lows, closes, 14)
  const equalHighs = collectEquals(swing.highPoints, atrArr, highs, lows, closes, false, eqAtrMult)
  const equalLows = collectEquals(swing.lowPoints, atrArr, highs, lows, closes, true, eqAtrMult)
  const fvgZones = collectFvg(highs, lows)

  // 订单块质量评分：结构级别 + 放量 + 与同向 FVG 重叠 + 已回测确认，被击穿/多次回测降权
  const orderBlocks = [...swing.orderBlocks, ...internal.orderBlocks].map((ob) => {
    const overlapFvg = fvgZones.some((fz) =>
      fz.bull === ob.bull
      && Math.min(fz.top, ob.top) > Math.max(fz.bot, ob.bot)
      && fz.startIdx <= (ob.breakIdx ?? ob.idx) + 2
      && fz.endIdx >= ob.idx - 3)
    let quality = 45
    if (ob.scope === 'swing') quality += 12
    if (ob.volRatio >= 1.5) quality += 15
    else if (ob.volRatio >= 1.1) quality += 8
    if (overlapFvg) quality += 12
    if (ob.firstTouchIdx != null) quality += 4
    if (ob.retests >= 3) quality -= 6
    if (ob.mitigated) quality -= 20
    ob.fvgOverlap = overlapFvg
    ob.quality = Math.max(0, Math.min(100, Math.round(quality)))
    return ob
  })

  // Breaker Block：被收盘击穿后的订单块，角色反转（看涨 OB 失守 → 看跌 Breaker）
  const breakers = orderBlocks
    .filter((ob) => ob.mitigated && ob.mitigatedIdx != null)
    .map((ob) => ({
      idx: ob.idx,
      breakIdx: ob.breakIdx,
      mitigatedIdx: ob.mitigatedIdx,
      top: ob.top,
      bot: ob.bot,
      bull: !ob.bull,
      origBull: ob.bull,
      scope: ob.scope,
      quality: ob.quality,
    }))

  let dealingRange = null
  if (swing.lastHigh && swing.lastLow) {
    const high = swing.lastHigh.price
    const low = swing.lastLow.price
    dealingRange = {
      high,
      low,
      eq: (high + low) / 2,
      startIdx: Math.min(swing.lastHigh.idx, swing.lastLow.idx),
      highIdx: swing.lastHigh.idx,
      lowIdx: swing.lastLow.idx,
    }
  }

  // 统一结构事件：BOS/CHoCH、扫流动性回收、OB 首次回测（供信号引擎与预警使用）
  const events = []
  for (const s of [...internal.bosLines, ...internal.chochLines, ...swing.bosLines, ...swing.chochLines]) {
    events.push({ idx: s.toIdx, type: s.type, bull: s.bull, price: s.fromPrice, scope: s.scope })
  }
  for (const eq of [...equalHighs, ...equalLows]) {
    if (eq.reclaimed && eq.reclaimIdx != null) {
      events.push({ idx: eq.reclaimIdx, type: 'sweep_reclaim', bull: eq.bull, price: eq.price, kind: eq.bull ? 'EQL' : 'EQH' })
    }
  }
  for (const ob of orderBlocks) {
    if (ob.firstTouchIdx != null && (ob.mitigatedIdx == null || ob.firstTouchIdx <= ob.mitigatedIdx)) {
      events.push({
        idx: ob.firstTouchIdx,
        type: 'ob_retest',
        bull: ob.bull,
        price: ob.bull ? ob.top : ob.bot,
        scope: ob.scope,
        quality: ob.quality,
      })
    }
  }
  events.sort((a, b) => a.idx - b.idx)

  return {
    swingHighs: swing.highSeries,
    swingLows: swing.lowSeries,
    intHighs: internal.highSeries,
    intLows: internal.lowSeries,
    bosLines: internal.bosLines,
    chochLines: internal.chochLines,
    swingBosLines: swing.bosLines,
    swingChochLines: swing.chochLines,
    fvgZones,
    orderBlocks,
    swingHighPoints: swing.highPoints,
    swingLowPoints: swing.lowPoints,
    intHighPoints: internal.highPoints,
    intLowPoints: internal.lowPoints,
    equalHighs,
    equalLows,
    dealingRange,
    internalTrend: internal.trend,
    swingTrend: swing.trend,
    events,
    breakers,
  }
}
