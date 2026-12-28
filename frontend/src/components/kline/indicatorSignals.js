import {
  smaValues, emaFinite, emaLeadingNull, bollingerBands, obvValues,
  macdBundle, kdjBundle, rsiBundle, atrValues, vwapValues, mfiValues, kamaValues,
  keltnerChannelValues, supertrendValues, ichimokuValues, cciValues, ttmSqueezeValues,
  sarValues, donchianChannelValues, adxValues, williamsRValues, stochRsiValues,
  cmfValues, aroonValues, cmoValues, forceIndexValues, pivotPointsValues, demaValues,
  zigzagValues, satsValues, alligatorValues, aoValues, hullMaValues, adValues,
  trixValues, rocValues, chopValues, elderRayValues, chaikinOscValues,
  vwapBandsValues, massIndexValues, ulcerIndexValues, coppockValues, temaValues, smiValues,
  temaSlopeValues, biasValues, candlePatternsValues, rsValues,
  sessionVwapValues, openingRangeValues, gapEvents, bollingerStatsValues, natrValues, fisherValues,
  waveTrendValues, chandelierExitValues, sslChannelValues, williamsVixFixValues, qqeValues,
  smcValues,
} from './calc'
import { DAILY_LIKE_KLT } from './constants'
import { extractOHLCV } from './bars'
import { profitRatioSeries } from './chip'
import { mtfScoreBundle } from './multiTimeframe'
import { massAdaptiveThresholds } from './massZonePrimitive'

export function evaluateIndicatorSignals(rows, endIdx, opts = {}) {
  const activeKlt = opts.activeKlt || ''
  if (!rows || rows.length < 2) return []

  // 截取到 endIdx（含），使指标计算基于该 K 线位置的数据
  const sliced = endIdx != null && endIdx >= 0 && endIdx < rows.length - 1
    ? rows.slice(0, endIdx + 1)
    : rows
  const { times, opens, closes, highs, lows, vols, days, rows: acceptedRows } = extractOHLCV(sliced)
  const n = times.length
  if (n < 2) return []

  const last = (arr) => {
    for (let i = arr.length - 1; i >= 0; i--) {
      if (arr[i] != null && Number.isFinite(arr[i])) return arr[i]
    }
    return null
  }
  const prev = (arr) => {
    let cnt = 0
    for (let i = arr.length - 1; i >= 0; i--) {
      if (arr[i] != null && Number.isFinite(arr[i])) {
        cnt++
        if (cnt === 2) return arr[i]
      }
    }
    return null
  }
  const signals = []

  // ── Trend indicators ──

  // MA
  {
    const m5 = smaValues(closes, 5)
    const m10 = smaValues(closes, 10)
    const m20 = smaValues(closes, 20)
    const m60 = smaValues(closes, 60)
    const v5 = last(m5), v10 = last(m10), v20 = last(m20), v60 = last(m60)
    if (v5 != null && v10 != null && v20 != null && v60 != null) {
      if (v5 > v10 && v10 > v20 && v20 > v60) signals.push({ name: 'MA', signal: 'bullish' })
      else if (v5 < v10 && v10 < v20 && v20 < v60) signals.push({ name: 'MA', signal: 'bearish' })
      else if ((v5 > v20 && v10 < v60) || (v5 < v20 && v10 > v60)) signals.push({ name: 'MA', signal: 'oscillating' })
      else signals.push({ name: 'MA', signal: 'neutral' })
    }
  }

  // EMA
  {
    const e12 = emaFinite(closes, 12)
    const e21 = emaFinite(closes, 21)
    const v12 = last(e12), v21 = last(e21)
    if (v12 != null && v21 != null) {
      if (v12 > v21) signals.push({ name: 'EMA', signal: 'bullish' })
      else if (v12 < v21) signals.push({ name: 'EMA', signal: 'bearish' })
      else signals.push({ name: 'EMA', signal: 'neutral' })
    }
  }

  // BOLL
  {
    const { upper, mid, lower } = bollingerBands(closes, 20, 2)
    const vU = last(upper), vM = last(mid), vL = last(lower), c = closes[n - 1]
    if (vU != null && vM != null && vL != null) {
      if (c > vU) signals.push({ name: 'BOLL', signal: 'bullish' })
      else if (c < vL) signals.push({ name: 'BOLL', signal: 'bearish' })
      else if (c > vM) signals.push({ name: 'BOLL', signal: 'oscillating' })
      else signals.push({ name: 'BOLL', signal: 'neutral' })
    }
  }

  // VWAP：分钟线用当日累计分时 VWAP，日线及以上仍用 20 根滚动 VWAP
  {
    const vw = DAILY_LIKE_KLT.has(String(activeKlt))
      ? vwapValues(highs, lows, closes, vols, 20)
      : sessionVwapValues(highs, lows, closes, vols, days, acceptedRows)
    const v = last(vw), c = closes[n - 1]
    if (v != null) {
      if (c > v) signals.push({ name: 'VWAP', signal: 'bullish' })
      else if (c < v) signals.push({ name: 'VWAP', signal: 'bearish' })
      else signals.push({ name: 'VWAP', signal: 'neutral' })
    }
  }

  // DEMA
  {
    const d = demaValues(closes, 21)
    const v = last(d), c = closes[n - 1]
    if (v != null) {
      if (c > v) signals.push({ name: 'DEMA', signal: 'bullish' })
      else if (c < v) signals.push({ name: 'DEMA', signal: 'bearish' })
      else signals.push({ name: 'DEMA', signal: 'neutral' })
    }
  }

  // TEMA
  {
    const t = temaValues(closes, 21)
    const v = last(t), c = closes[n - 1]
    if (v != null) {
      if (c > v) signals.push({ name: 'TEMA', signal: 'bullish' })
      else if (c < v) signals.push({ name: 'TEMA', signal: 'bearish' })
      else signals.push({ name: 'TEMA', signal: 'neutral' })
    }
  }

  // TEMA 斜率（趋势反转点）
  {
    const slope = temaSlopeValues(closes, 21)
    const v = last(slope)
    if (v != null) {
      if (v > 0) signals.push({ name: 'TEMA斜率', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'TEMA斜率', signal: 'bearish' })
      else signals.push({ name: 'TEMA斜率', signal: 'neutral' })
    }
  }

  // KAMA
  {
    const k = kamaValues(closes, 10, 2, 30)
    const v = last(k), c = closes[n - 1], pv = prev(k)
    if (v != null && pv != null) {
      if (c > v && v > pv) signals.push({ name: 'KAMA', signal: 'bullish' })
      else if (c < v && v < pv) signals.push({ name: 'KAMA', signal: 'bearish' })
      else signals.push({ name: 'KAMA', signal: 'neutral' })
    }
  }

  // HullMA
  {
    const h = hullMaValues(closes, 9)
    const v = last(h), pv = prev(h)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'HullMA', signal: 'bullish' })
      else if (v < pv) signals.push({ name: 'HullMA', signal: 'bearish' })
      else signals.push({ name: 'HullMA', signal: 'neutral' })
    }
  }

  // Keltner
  {
    const { upper: kU, mid: kM, lower: kL } = keltnerChannelValues(highs, lows, closes, 20, 10, 1.5)
    const vU = last(kU), vM = last(kM), vL = last(kL), c = closes[n - 1]
    if (vU != null && vL != null) {
      if (c > vU) signals.push({ name: 'Keltner', signal: 'bullish' })
      else if (c < vL) signals.push({ name: 'Keltner', signal: 'bearish' })
      else signals.push({ name: 'Keltner', signal: 'oscillating' })
    }
  }

  // SuperTrend
  {
    const { supertrend: stVal, direction } = supertrendValues(highs, lows, closes, 10, 3)
    const d = last(direction)
    // direction=0 表示 ATR 预热不足、方向尚未形成，不能当成中性信号
    if (d === 1) signals.push({ name: 'SuperTrend', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SuperTrend', signal: 'bearish' })
  }

  // Chandelier Exit
  {
    const { direction } = chandelierExitValues(highs, lows, closes, 22, 3)
    const d = last(direction)
    if (d === 1) signals.push({ name: 'Chandelier', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'Chandelier', signal: 'bearish' })
  }

  // SSL Channel
  {
    const { hlv } = sslChannelValues(highs, lows, closes, 10)
    const d = last(hlv)
    if (d === 1) signals.push({ name: 'SSL', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SSL', signal: 'bearish' })
  }

  // Ichimoku
  {
    const { tenkan, kijun, spanA, senkouB } = ichimokuValues(highs, lows, closes)
    const vT = last(tenkan), vK = last(kijun), vSA = last(spanA), vSB = last(senkouB), c = closes[n - 1]
    if (vT != null && vK != null && vSA != null && vSB != null) {
      const cloudTop = Math.max(vSA, vSB)
      const cloudBot = Math.min(vSA, vSB)
      if (c > cloudTop && vT > vK) signals.push({ name: 'Ichimoku', signal: 'bullish' })
      else if (c < cloudBot && vT < vK) signals.push({ name: 'Ichimoku', signal: 'bearish' })
      else if (c >= cloudBot && c <= cloudTop) signals.push({ name: 'Ichimoku', signal: 'oscillating' })
      else signals.push({ name: 'Ichimoku', signal: 'neutral' })
    }
  }

  // SAR
  {
    const { sar, direction } = sarValues(highs, lows, closes, 0.02, 0.2)
    const d = last(direction)
    if (d === 1) signals.push({ name: 'SAR', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SAR', signal: 'bearish' })
  }

  // Donchian
  {
    const { upper, lower } = donchianChannelValues(highs, lows, 20)
    // 通道含当根，收盘不可能越过当根上轨；突破看上一根的 20 期高低
    const vU = n >= 2 ? upper[n - 2] : null
    const vL = n >= 2 ? lower[n - 2] : null
    const c = closes[n - 1]
    if (vU != null && vL != null && Number.isFinite(vU) && Number.isFinite(vL)) {
      if (c > vU) signals.push({ name: 'Donchian', signal: 'bullish' })
      else if (c < vL) signals.push({ name: 'Donchian', signal: 'bearish' })
      else signals.push({ name: 'Donchian', signal: 'oscillating' })
    }
  }

  // Alligator
  {
    const { jaw, teeth, lips } = alligatorValues(highs, lows, closes)
    const vJ = last(jaw), vT = last(teeth), vL = last(lips)
    if (vJ != null && vT != null && vL != null) {
      if (vL > vT && vT > vJ) signals.push({ name: 'Alligator', signal: 'bullish' })
      else if (vL < vT && vT < vJ) signals.push({ name: 'Alligator', signal: 'bearish' })
      else signals.push({ name: 'Alligator', signal: 'oscillating' })
    }
  }

  // ZigZag
  {
    const { directions } = zigzagValues(highs, lows, closes, 5)
    let zzDir = 0
    for (let i = directions.length - 1; i >= 0; i--) {
      if (directions[i] === 1 || directions[i] === -1) { zzDir = directions[i]; break }
    }
    if (zzDir === -1) signals.push({ name: 'ZigZag', signal: 'bullish' })
    else if (zzDir === 1) signals.push({ name: 'ZigZag', signal: 'bearish' })
    else signals.push({ name: 'ZigZag', signal: 'neutral' })
  }

  // SATS
  {
    const { direction } = satsValues(highs, lows, closes, vols)
    const d = last(direction)
    if (d === 1) signals.push({ name: 'SATS', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SATS', signal: 'bearish' })
  }

  // Pivot
  {
    const { pp, s1, r1 } = pivotPointsValues(highs, lows, closes, days)
    const vPP = last(pp), vS1 = last(s1), vR1 = last(r1), c = closes[n - 1]
    if (vPP != null && vR1 != null && vS1 != null) {
      if (c > vR1) signals.push({ name: 'Pivot', signal: 'bullish' })
      else if (c < vS1) signals.push({ name: 'Pivot', signal: 'bearish' })
      else if (c > vPP) signals.push({ name: 'Pivot', signal: 'oscillating' })
      else signals.push({ name: 'Pivot', signal: 'neutral' })
    }
  }

  // VWAPBands
  {
    const { vwap: vbM, upper: vbU, lower: vbL } = vwapBandsValues(highs, lows, closes, vols)
    const vU = last(vbU), vL = last(vbL), c = closes[n - 1]
    if (vU != null && vL != null) {
      if (c > vU) signals.push({ name: 'VWAPBands', signal: 'bullish' })
      else if (c < vL) signals.push({ name: 'VWAPBands', signal: 'bearish' })
      else signals.push({ name: 'VWAPBands', signal: 'oscillating' })
    }
  }

  // ── Momentum / oscillator indicators ──

  // MACD
  {
    const { dif, dea, hist } = macdBundle(closes)
    const vDif = last(dif), vDea = last(dea), vHist = last(hist), pHist = prev(hist)
    if (vDif != null && vDea != null && vHist != null) {
      // 柱 = 2×(DIF−DEA)，若先判 DIF 与 DEA 大小则后面两类永远不可达；先判零轴上下与柱体反向（零轴上死叉/零轴下金叉）
      if ((vDif > 0 && vHist < 0) || (vDif < 0 && vHist > 0)) signals.push({ name: 'MACD', signal: 'oscillating' })
      else if (vDif > vDea) signals.push({ name: 'MACD', signal: 'bullish' })
      else if (vDif < vDea) signals.push({ name: 'MACD', signal: 'bearish' })
      else signals.push({ name: 'MACD', signal: 'neutral' })
    }
  }

  // RSI
  {
    const rsi = rsiBundle(closes, 14)
    const v = last(rsi)
    if (v != null) {
      if (v > 70) signals.push({ name: 'RSI', signal: 'oscillating' })
      else if (v < 30) signals.push({ name: 'RSI', signal: 'oscillating' })
      else if (v > 50) signals.push({ name: 'RSI', signal: 'bullish' })
      else signals.push({ name: 'RSI', signal: 'bearish' })
    }
  }

  // KDJ
  {
    const { K, D, J } = kdjBundle(highs, lows, closes, 9)
    const vK = last(K), vD = last(D), vJ = last(J)
    if (vK != null && vD != null && vJ != null) {
      if (vJ > vK && vK > vD && vK < 80) signals.push({ name: 'KDJ', signal: 'bullish' })
      else if (vJ < vK && vK < vD && vK > 20) signals.push({ name: 'KDJ', signal: 'bearish' })
      else if (vK > 80) signals.push({ name: 'KDJ', signal: 'bearish' })
      else if (vK < 20) signals.push({ name: 'KDJ', signal: 'bullish' })
      else signals.push({ name: 'KDJ', signal: 'oscillating' })
    }
  }

  // CCI
  {
    const cci = cciValues(highs, lows, closes, 20)
    const v = last(cci)
    if (v != null) {
      if (v > 100) signals.push({ name: 'CCI', signal: 'bullish' })
      else if (v < -100) signals.push({ name: 'CCI', signal: 'bearish' })
      else signals.push({ name: 'CCI', signal: 'oscillating' })
    }
  }

  // Williams %R
  {
    const wr = williamsRValues(highs, lows, closes, 14)
    const v = last(wr)
    if (v != null) {
      if (v < -80) signals.push({ name: 'W%R', signal: 'bullish' })
      else if (v > -20) signals.push({ name: 'W%R', signal: 'bearish' })
      else signals.push({ name: 'W%R', signal: 'oscillating' })
    }
  }

  // StochRSI
  {
    const { k, d } = stochRsiValues(closes, 14, 14, 3, 3)
    const vK = last(k), vD = last(d)
    if (vK != null && vD != null) {
      if (vK < 20 && vD < 20 && vK > vD) signals.push({ name: 'StochRSI', signal: 'bullish' })
      else if (vK > 80 && vD > 80 && vK < vD) signals.push({ name: 'StochRSI', signal: 'bearish' })
      else signals.push({ name: 'StochRSI', signal: 'oscillating' })
    }
  }

  // ADX
  {
    const { adx, diP, diM } = adxValues(highs, lows, closes, 14)
    const vAdx = last(adx), vP = last(diP), vM = last(diM)
    if (vAdx != null && vP != null && vM != null) {
      if (vAdx > 25 && vP > vM) signals.push({ name: 'ADX', signal: 'bullish' })
      else if (vAdx > 25 && vP < vM) signals.push({ name: 'ADX', signal: 'bearish' })
      else signals.push({ name: 'ADX', signal: 'oscillating' })
    }
  }

  // Aroon
  {
    const { up, down } = aroonValues(highs, lows, 25)
    const vU = last(up), vD = last(down)
    if (vU != null && vD != null) {
      if (vU > 70 && vD < 30) signals.push({ name: 'Aroon', signal: 'bullish' })
      else if (vD > 70 && vU < 30) signals.push({ name: 'Aroon', signal: 'bearish' })
      else signals.push({ name: 'Aroon', signal: 'oscillating' })
    }
  }

  // CMO
  {
    const cmo = cmoValues(closes, 14)
    const v = last(cmo)
    if (v != null) {
      if (v > 50) signals.push({ name: 'CMO', signal: 'bullish' })
      else if (v < -50) signals.push({ name: 'CMO', signal: 'bearish' })
      else signals.push({ name: 'CMO', signal: 'oscillating' })
    }
  }

  // TRIX
  {
    const trix = trixValues(closes, 15)
    const signal = emaLeadingNull(trix, 9)
    const vT = last(trix), vS = last(signal)
    if (vT != null && vS != null) {
      if (vT > vS) signals.push({ name: 'TRIX', signal: 'bullish' })
      else if (vT < vS) signals.push({ name: 'TRIX', signal: 'bearish' })
      else signals.push({ name: 'TRIX', signal: 'neutral' })
    }
  }

  // ROC
  {
    const roc = rocValues(closes, 12)
    const v = last(roc)
    if (v != null) {
      if (v > 0) signals.push({ name: 'ROC', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'ROC', signal: 'bearish' })
      else signals.push({ name: 'ROC', signal: 'neutral' })
    }
  }

  // Coppock
  {
    const cp = coppockValues(closes)
    const v = last(cp), pv = prev(cp)
    if (v != null && pv != null) {
      if (v > 0 && pv <= 0) signals.push({ name: 'Coppock', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'Coppock', signal: 'bearish' })
      else signals.push({ name: 'Coppock', signal: 'neutral' })
    }
  }

  // SMI
  {
    const { smi: smiData, signal: smiSig } = smiValues(highs, lows, closes)
    const vSmi = last(smiData), vSig = last(smiSig)
    if (vSmi != null && vSig != null) {
      if (vSmi > vSig && vSmi > 0) signals.push({ name: 'SMI', signal: 'bullish' })
      else if (vSmi < vSig && vSmi < 0) signals.push({ name: 'SMI', signal: 'bearish' })
      else signals.push({ name: 'SMI', signal: 'oscillating' })
    }
  }

  // AO
  {
    const ao = aoValues(highs, lows)
    const v = last(ao), pv = prev(ao)
    if (v != null && pv != null) {
      if (v > 0 && v > pv) signals.push({ name: 'AO', signal: 'bullish' })
      else if (v < 0 && v < pv) signals.push({ name: 'AO', signal: 'bearish' })
      else if (v > 0 && v < pv) signals.push({ name: 'AO', signal: 'oscillating' })
      else signals.push({ name: 'AO', signal: 'neutral' })
    }
  }

  // ── Volume indicators ──

  // OBV
  {
    const obv = obvValues(closes, vols)
    const v = last(obv), pv = prev(obv)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'OBV', signal: 'bullish' })
      else if (v < pv) signals.push({ name: 'OBV', signal: 'bearish' })
      else signals.push({ name: 'OBV', signal: 'neutral' })
    }
  }

  // MFI
  {
    const mfi = mfiValues(highs, lows, closes, vols, 14)
    const v = last(mfi)
    if (v != null) {
      if (v > 80) signals.push({ name: 'MFI', signal: 'oscillating' })
      else if (v < 20) signals.push({ name: 'MFI', signal: 'oscillating' })
      else if (v > 50) signals.push({ name: 'MFI', signal: 'bullish' })
      else signals.push({ name: 'MFI', signal: 'bearish' })
    }
  }

  // CMF
  {
    const cmf = cmfValues(highs, lows, closes, vols, 20)
    const v = last(cmf)
    if (v != null) {
      if (v > 0.05) signals.push({ name: 'CMF', signal: 'bullish' })
      else if (v < -0.05) signals.push({ name: 'CMF', signal: 'bearish' })
      else signals.push({ name: 'CMF', signal: 'oscillating' })
    }
  }

  // A/D
  {
    const ad = adValues(highs, lows, closes, vols)
    const v = last(ad), pv = prev(ad)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'A/D', signal: 'bullish' })
      else if (v < pv) signals.push({ name: 'A/D', signal: 'bearish' })
      else signals.push({ name: 'A/D', signal: 'neutral' })
    }
  }

  // ForceIndex
  {
    const fi = forceIndexValues(closes, vols, 13)
    const v = last(fi)
    if (v != null) {
      if (v > 0) signals.push({ name: 'FI', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'FI', signal: 'bearish' })
      else signals.push({ name: 'FI', signal: 'neutral' })
    }
  }

  // ChaikinOsc
  {
    const co = chaikinOscValues(highs, lows, closes, vols, 3, 10)
    const v = last(co), pv = prev(co)
    if (v != null && pv != null) {
      if (v > 0 && v > pv) signals.push({ name: 'ChaikinOsc', signal: 'bullish' })
      else if (v < 0 && v < pv) signals.push({ name: 'ChaikinOsc', signal: 'bearish' })
      else signals.push({ name: 'ChaikinOsc', signal: 'oscillating' })
    }
  }

  // ── Volatility indicators ──

  // ATR
  {
    const atr = atrValues(highs, lows, closes, 14)
    const v = last(atr), pv = prev(atr)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'ATR', signal: 'oscillating' })
      else signals.push({ name: 'ATR', signal: 'neutral' })
    }
  }

  // CHOP
  {
    const chop = chopValues(highs, lows, closes, 14)
    const v = last(chop)
    if (v != null) {
      if (v > 61.8) signals.push({ name: 'CHOP', signal: 'oscillating' })
      else signals.push({ name: 'CHOP', signal: 'neutral' })
    }
  }

  // MassIndex
  {
    const mi = massIndexValues(highs, lows)
    const th = massAdaptiveThresholds(mi)
    const v = last(mi), pv = prev(mi)
    if (v != null && pv != null) {
      // 自适应阈值：越过进入线后跌破离开线才算反转确认（与主图竖带同口径）
      if (pv >= th.enter && v < th.exit) signals.push({ name: 'MassIndex', signal: 'bullish' })
      else signals.push({ name: 'MassIndex', signal: 'neutral' })
    }
  }

  // UlcerIndex
  {
    const ui = ulcerIndexValues(closes)
    const v = last(ui)
    if (v != null) {
      if (v < 5) signals.push({ name: 'UlcerIndex', signal: 'bullish' })
      else if (v > 15) signals.push({ name: 'UlcerIndex', signal: 'bearish' })
      else signals.push({ name: 'UlcerIndex', signal: 'neutral' })
    }
  }

  // TTMSqueeze
  {
    const { squeeze, momentum } = ttmSqueezeValues(highs, lows, closes)
    // squeeze 是布尔序列（last 只认有限数值，会把 false/true 全部过滤成 null），直接取末根
    const sq = squeeze.length ? squeeze[squeeze.length - 1] : null
    const mo = last(momentum)
    if (sq != null && mo != null) {
      if (!sq && mo > 0) signals.push({ name: 'TTM', signal: 'bullish' })
      else if (!sq && mo < 0) signals.push({ name: 'TTM', signal: 'bearish' })
      else if (sq) signals.push({ name: 'TTM', signal: 'oscillating' })
      else signals.push({ name: 'TTM', signal: 'neutral' })
    }
  }

  // ElderRay
  {
    const { bullPower, bearPower } = elderRayValues(highs, lows, closes, 13)
    const bP = last(bullPower), brP = last(bearPower)
    if (bP != null && brP != null) {
      if (bP > 0 && bP > brP) signals.push({ name: 'ElderRay', signal: 'bullish' })
      else if (brP < 0 && brP < bP) signals.push({ name: 'ElderRay', signal: 'bearish' })
      else signals.push({ name: 'ElderRay', signal: 'oscillating' })
    }
  }

  // ── BIAS 乖离率：BIAS6 极端值判超买超卖，BIAS24 判中期多空 ──
  {
    const b6 = biasValues(closes, 6)
    const b24 = biasValues(closes, 24)
    const v6 = last(b6), v24 = last(b24)
    if (v6 != null && v24 != null) {
      if (v6 > 8) signals.push({ name: 'BIAS', signal: 'bearish' })
      else if (v6 < -8) signals.push({ name: 'BIAS', signal: 'bullish' })
      else if (v24 > 0) signals.push({ name: 'BIAS', signal: 'bullish' })
      else if (v24 < 0) signals.push({ name: 'BIAS', signal: 'bearish' })
      else signals.push({ name: 'BIAS', signal: 'neutral' })
    }
  }

  // ── K线形态：最后一根 K 线命中形态才输出 ──
  {
    const pats = candlePatternsValues(opens, highs, lows, closes)
    const lastIdx = n - 1
    const bullHit = pats.bullish.find((p) => p.idx === lastIdx)
    const bearHit = pats.bearish.find((p) => p.idx === lastIdx)
    if (bullHit) signals.push({ name: bullHit.name, signal: 'bullish' })
    else if (bearHit) signals.push({ name: bearHit.name, signal: 'bearish' })
    else signals.push({ name: 'K线形态', signal: 'neutral' })
  }

  // ── 获利盘比例：筹码换手衰减模型，<10% 超跌 / >90% 抛压 ──
  {
    const pr = profitRatioSeries(acceptedRows, 50)
    const v = pr.ratios.length ? pr.ratios[n - 1] : null
    if (v != null && Number.isFinite(v)) {
      if (v <= 0.1) signals.push({ name: '获利盘', signal: 'bullish' })
      else if (v >= 0.9) signals.push({ name: '获利盘', signal: 'bearish' })
      else signals.push({ name: '获利盘', signal: 'neutral' })
    }
  }

  // ── RS 相对强度：个股/基准指数，RS 上行=跑赢基准 ──
  {
    const benchMap = opts.benchCloseMap instanceof Map ? opts.benchCloseMap : new Map()
    const benchCloses = days.map((d) => benchMap.get(d) ?? null)
    if (benchCloses.some((b) => b != null)) {
      const rs = rsValues(closes, benchCloses)
      const v = last(rs), pv = prev(rs)
      if (v != null && pv != null) {
        if (v > pv) signals.push({ name: 'RS', signal: 'bullish' })
        else if (v < pv) signals.push({ name: 'RS', signal: 'bearish' })
        else signals.push({ name: 'RS', signal: 'neutral' })
      }
    }
  }

  // ── 多周期共振评分：>=60 共振偏多，<=40 共振偏空（仅日K/周K） ──
  {
    if (activeKlt === '101' || activeKlt === '102') {
      const mtf = mtfScoreBundle(acceptedRows, activeKlt === '101' ? 'weekly' : 'monthly')
      const v = last(mtf.scores)
      if (v != null) {
        if (v >= 60) signals.push({ name: '多周期共振', signal: 'bullish' })
        else if (v <= 40) signals.push({ name: '多周期共振', signal: 'bearish' })
        else signals.push({ name: '多周期共振', signal: 'neutral' })
      }
    }
  }

  // ── 开盘区间：分钟线收盘相对当日开盘区间 ──
  {
    if (!DAILY_LIKE_KLT.has(String(activeKlt))) {
      const { high, low } = openingRangeValues(highs, lows, days, activeKlt)
      const hi = last(high), lo = last(low), c = closes[n - 1]
      if (hi != null && lo != null) {
        if (c > hi) signals.push({ name: '开盘区间', signal: 'bullish' })
        else if (c < lo) signals.push({ name: '开盘区间', signal: 'bearish' })
        else signals.push({ name: '开盘区间', signal: 'neutral' })
      }
    }
  }

  // ── 日线缺口：最新一根出现未回补缺口 ──
  {
    if (String(activeKlt) === '101') {
      const gaps = gapEvents(highs, lows).filter((e) => !e.filled)
      const latest = gaps.length ? gaps[gaps.length - 1] : null
      if (latest && latest.index === n - 1) {
        signals.push({ name: '缺口', signal: latest.dir === 1 ? 'bullish' : 'bearish' })
      } else if (latest) {
        signals.push({ name: '缺口', signal: 'oscillating' })
      }
    }
  }

  // ── 布林 %B ──
  {
    const { pctB } = bollingerStatsValues(closes, 20, 2)
    const v = last(pctB)
    if (v != null) {
      if (v > 1) signals.push({ name: '布林%B', signal: 'bearish' })
      else if (v < 0) signals.push({ name: '布林%B', signal: 'bullish' })
      else if (v > 0.8) signals.push({ name: '布林%B', signal: 'oscillating' })
      else if (v < 0.2) signals.push({ name: '布林%B', signal: 'oscillating' })
      else signals.push({ name: '布林%B', signal: 'neutral' })
    }
  }

  // ── NATR：相对自身近端高低 ──
  {
    const nv = natrValues(highs, lows, closes, 14)
    const v = last(nv)
    if (v != null) {
      const window = nv.filter((x) => x != null).slice(-50)
      const hi = Math.max(...window)
      const lo = Math.min(...window)
      if (hi > lo && v >= hi - (hi - lo) * 0.15) signals.push({ name: 'NATR', signal: 'oscillating' })
      else signals.push({ name: 'NATR', signal: 'neutral' })
    }
  }

  // ── Fisher ──
  {
    const { fisher, trigger } = fisherValues(highs, lows, 10)
    const v = last(fisher), t = last(trigger)
    if (v != null && t != null) {
      if (v > t) signals.push({ name: 'Fisher', signal: 'bullish' })
      else if (v < t) signals.push({ name: 'Fisher', signal: 'bearish' })
      else signals.push({ name: 'Fisher', signal: 'neutral' })
    }
  }

  // ── WaveTrend：优先看 ±53 极值区交叉，否则按 WT1/WT2 相对位置 ──
  {
    const { wt1, wt2 } = waveTrendValues(highs, lows, closes, 10, 21, 4)
    const v = last(wt1), s = last(wt2)
    if (v != null && s != null) {
      if (v < -53 && v > s) signals.push({ name: 'WaveTrend', signal: 'bullish' })
      else if (v > 53 && v < s) signals.push({ name: 'WaveTrend', signal: 'bearish' })
      else if (v > s) signals.push({ name: 'WaveTrend', signal: 'bullish' })
      else if (v < s) signals.push({ name: 'WaveTrend', signal: 'bearish' })
      else signals.push({ name: 'WaveTrend', signal: 'neutral' })
    }
  }

  // ── QQE ──
  {
    const { qqe, trail, direction } = qqeValues(closes, 14, 5, 4.236)
    const v = last(qqe), t = last(trail), d = last(direction)
    if (v != null && t != null) {
      if (d === 1 && v >= 50) signals.push({ name: 'QQE', signal: 'bullish' })
      else if (d === -1 && v <= 50) signals.push({ name: 'QQE', signal: 'bearish' })
      else signals.push({ name: 'QQE', signal: 'oscillating' })
    }
  }

  // ── Williams Vix Fix：只在恐慌柱出现时给看多观察 ──
  {
    const { alert } = williamsVixFixValues(lows, closes)
    if (alert[alert.length - 1]) signals.push({ name: 'VixFix', signal: 'bullish' })
    else signals.push({ name: 'VixFix', signal: 'neutral' })
  }

  // ── SMC：优先摆动结构方向，尚未形成时退回内部结构（与主图 SMC 参数保持一致） ──
  {
    const sp = opts.smcParams || {}
    const { swingTrend, internalTrend } = smcValues(
      highs,
      lows,
      closes,
      opens,
      Number(sp.internalLen) || 5,
      Number(sp.swingLen) || 50,
      { eqAtrMult: Number.isFinite(Number(sp.eqAtrMult)) ? Number(sp.eqAtrMult) : 0.15 },
    )
    const d = swingTrend || internalTrend
    if (d === 1) signals.push({ name: 'SMC', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SMC', signal: 'bearish' })
    else signals.push({ name: 'SMC', signal: 'neutral' })
  }

  return signals
}
