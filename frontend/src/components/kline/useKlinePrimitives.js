import { LineStyle } from 'lightweight-charts'
import { createVolumeProfilePrimitive, POC_COLOR } from './volumeProfilePrimitive'
import { createChipDistPrimitive } from './chipDistPrimitive'
import { createTDSequentialPrimitive } from './tdSequentialPrimitive'
import { createMassZonePrimitive } from './massZonePrimitive'
import { createSmiZonePrimitive } from './smiZonePrimitive'
import { createDivergencePrimitive } from './divergencePrimitive'
import { createBuySellPrimitive } from './buySellPrimitive'
import { createTemaTurnPrimitive } from './temaTurnPrimitive'
import { createHullTurnPrimitive } from './hullTurnPrimitive'
import { createFvgZonePrimitive, computeLatestFVGZones } from './fvgZonePrimitive'
import { extractOHLCV } from './bars'
import {
  tdSequentialValues,
  massIndexValues,
  smiValues,
  macdBundle,
  kdjBundle,
  rsiBundle,
  divergenceValues,
  buySellPointsValues,
  temaTurnPointsValues,
  hullTurnPointsValues,
  smaValues,
} from './calc'
import { DAILY_LIKE_KLT, BUY_SELL_SCORE_OPTIONS, CLR_RISE, CLR_FALL } from './constants'
import {
  playBuySellAlertTone,
  playTemaConfirmAlertTone,
  claimAlertToneOnce,
} from './alertSound'
import { isSignalBarClosed } from './closedBars'
import { pooledBuySellCriteria } from './monitorCriteria'

/**
 * 统一管理 Lightweight Charts 主图叠加 Primitive（VPVR / 神奇九转 / Mass / SMI / 背离 / 买卖点 / TEMA转折）
 * 及其版本缓存与提示音去重状态，从 StockLightweightKlineChart.vue 中剥离以降低主组件复杂度。
 */
export function useKlinePrimitives(deps) {
  const {
    getCandleSeries,
    getMergedRawRows,
    mergedRawRowsVersion,
    effectiveCode,
    activeKlt,
    showVolumeProfile,
    showChipDist,
    getChipData,
    getVpvrHoverIndex,
    showTDSequential,
    showMassIndex,
    showSMI,
    showDivergence,
    divergenceSource,
    showBuySell,
    buySellMinScore,
    buySellAlertSound,
    showTemaTurn,
    temaTurnAlertSound,
    showHullTurn,
    hullTurnAlertSound,
    showFVG,
  } = deps

  let volumeProfilePrimitive = null
  const volumeProfileBarsCache = { version: -1, data: null }
  let pocPriceLineHandle = null
  let pocTagRaf = 0

  // ===== 筹码分布（分笔口径，价位档数据由 Vue 侧聚合注入） =====
  let chipDistPrimitive = null

  let tdSequentialPrimitive = null
  const tdSequentialCache = { version: -1, counts: null }
  const tdSequentialBarsCache = { version: -1, data: null }

  let massZonePrimitive = null
  const massZoneCache = { version: -1, data: null }

  let smiZonePrimitive = null
  const smiZoneCache = { version: -1, data: null }

  let divergencePrimitive = null
  const divergenceCache = { version: -1, source: '', data: null }
  const divergenceBarsCache = { version: -1, data: null }

  let buySellPrimitive = null
  const buySellCache = { version: -1, score: -1, klt: '', key: '', data: null }
  const buySellBarsCache = { version: -1, data: null }
  const buySellAlertState = { ready: false, ctx: '', buy: null, sell: null }

  let temaTurnPrimitive = null
  const temaTurnCache = { version: -1, klt: '', data: null }
  const temaTurnAlertState = { ready: false, ctx: '', buy: null, sell: null }

  let hullTurnPrimitive = null
  const hullTurnCache = { version: -1, klt: '', data: null }
  const hullTurnAlertState = { ready: false, ctx: '', buy: null, sell: null }

  let fvgPrimitive = null
  const fvgCache = { version: -1, data: null }

  function chartBuySellSpec() {
    const pooled = pooledBuySellCriteria(effectiveCode())
    // 灵敏度始终用图表自己的档位，监控池的灵敏、标准、严格各自独立保存
    const opt = BUY_SELL_SCORE_OPTIONS.find(o => o.value === buySellMinScore.value) || BUY_SELL_SCORE_OPTIONS[1]
    if (pooled) {
      return {
        minScore: opt.minScore,
        minGroups: opt.minGroups,
        routes: pooled.routes,
        mode: pooled.mode,
        trendFilter: pooled.trendFilter,
        key: `${opt.minScore}|${pooled.mode}|${(pooled.routes || []).join(',')}|${pooled.trendFilter ? 1 : 0}`,
      }
    }
    return {
      minScore: opt.minScore,
      minGroups: opt.minGroups,
      routes: null,
      mode: 'score',
      trendFilter: false,
      key: `${opt.minScore}|score||0`,
    }
  }

  function applyTrendFilter(data, closes) {
    const keep = (item, buy) => {
      if (item.i == null || item.i + 1 < 144) return true
      const ma144 = smaValues(closes.slice(item.i - 143, item.i + 1), 144)[143]
      if (!(ma144 > 0)) return true
      const px = closes[item.i]
      return buy ? px >= ma144 : px <= ma144
    }
    return {
      buys: (data.buys || []).filter((it) => keep(it, true)),
      sells: (data.sells || []).filter((it) => keep(it, false)),
    }
  }

  function closedLatestTime(times, rows, arr, pick = null) {
    if (!Array.isArray(arr) || !arr.length) return null
    for (let k = arr.length - 1; k >= 0; k--) {
      const item = arr[k]
      if (pick && !pick(item)) continue
      if (!isSignalBarClosed(times, item.i, rows, activeKlt.value, effectiveCode())) continue
      const t = times[item.i]
      if (typeof t === 'number') return t
    }
    return null
  }

  function detachSafely(primitive) {
    const series = getCandleSeries()
    if (primitive && series) {
      try {
        series.detachPrimitive(primitive)
      } catch {
        /* ignore */
      }
    }
    return null
  }

  // ===== VPVR 成交量分布 =====
  function getVolumeProfileBars() {
    if (volumeProfileBarsCache.version !== mergedRawRowsVersion.value) {
      volumeProfileBarsCache.data = extractOHLCV(getMergedRawRows())
      volumeProfileBarsCache.version = mergedRawRowsVersion.value
    }
    return volumeProfileBarsCache.data
  }

  function clearPocPriceLine() {
    if (pocTagRaf) {
      cancelAnimationFrame(pocTagRaf)
      pocTagRaf = 0
    }
    const series = getCandleSeries()
    if (pocPriceLineHandle && series) {
      try {
        series.removePriceLine(pocPriceLineHandle)
      } catch {
        /* ignore */
      }
    }
    pocPriceLineHandle = null
  }

  function applyPocPriceLine(price) {
    const series = getCandleSeries()
    if (!series) return
    if (price == null) {
      clearPocPriceLine()
      return
    }
    if (pocPriceLineHandle) {
      pocPriceLineHandle.applyOptions({ price })
      return
    }
    pocPriceLineHandle = series.createPriceLine({
      price,
      color: POC_COLOR,
      lineWidth: 1,
      lineStyle: LineStyle.Dashed,
      lineVisible: false,
      axisLabelVisible: true,
      title: 'POC',
    })
  }

  function onPocPriceChange(price) {
    if (pocTagRaf) cancelAnimationFrame(pocTagRaf)
    pocTagRaf = requestAnimationFrame(() => {
      pocTagRaf = 0
      applyPocPriceLine(price)
    })
  }

  function syncVolumeProfilePrimitive() {
    const series = getCandleSeries()
    if (showVolumeProfile.value) {
      if (!volumeProfilePrimitive && series) {
        volumeProfilePrimitive = createVolumeProfilePrimitive(series, getVolumeProfileBars, onPocPriceChange, getVpvrHoverIndex)
      }
      volumeProfilePrimitive?.requestRedraw()
    } else {
      volumeProfilePrimitive = detachSafely(volumeProfilePrimitive)
      clearPocPriceLine()
    }
  }

  /** 鼠标悬停K柱变化后请求 VPVR 重绘（悬停时统计截止到该柱） */
  function requestVolumeProfileRedraw() {
    volumeProfilePrimitive?.requestRedraw()
  }

  // ===== 筹码分布（分笔口径） =====
  function syncChipDistPrimitive() {
    const series = getCandleSeries()
    if (showChipDist.value) {
      if (!chipDistPrimitive && series && getChipData) {
        chipDistPrimitive = createChipDistPrimitive(series, getVolumeProfileBars, getChipData, onPocPriceChange)
      }
      chipDistPrimitive?.requestRedraw()
    } else {
      chipDistPrimitive = detachSafely(chipDistPrimitive)
    }
  }

  /** 鼠标悬停K柱变化后请求筹码重绘（筹码统计到悬停柱为止） */
  function requestChipDistRedraw() {
    chipDistPrimitive?.requestRedraw()
  }

  // ===== 神奇九转 TD Sequential =====
  function getTDSequentialBars() {
    if (tdSequentialBarsCache.version !== mergedRawRowsVersion.value) {
      tdSequentialBarsCache.data = extractOHLCV(getMergedRawRows())
      tdSequentialBarsCache.version = mergedRawRowsVersion.value
    }
    return tdSequentialBarsCache.data
  }

  function getTDSequentialCounts() {
    if (tdSequentialCache.version !== mergedRawRowsVersion.value) {
      const { closes } = extractOHLCV(getMergedRawRows())
      tdSequentialCache.counts = tdSequentialValues(closes)
      tdSequentialCache.version = mergedRawRowsVersion.value
    }
    return tdSequentialCache.counts
  }

  function syncTDSequentialPrimitive() {
    const series = getCandleSeries()
    if (showTDSequential.value) {
      if (!tdSequentialPrimitive && series) {
        tdSequentialPrimitive = createTDSequentialPrimitive(series, getTDSequentialBars, getTDSequentialCounts)
      }
      tdSequentialPrimitive?.requestRedraw()
    } else {
      tdSequentialPrimitive = detachSafely(tdSequentialPrimitive)
    }
  }

  // ===== Mass Index 反转窗口 =====
  function getMassZoneData() {
    if (massZoneCache.version !== mergedRawRowsVersion.value) {
      const { times, highs, lows } = extractOHLCV(getMergedRawRows())
      massZoneCache.data = { times, mass: massIndexValues(highs, lows) }
      massZoneCache.version = mergedRawRowsVersion.value
    }
    return massZoneCache.data
  }

  function syncMassZonePrimitive() {
    const series = getCandleSeries()
    if (showMassIndex.value) {
      if (!massZonePrimitive && series) {
        massZonePrimitive = createMassZonePrimitive(series, getMassZoneData)
      }
      massZonePrimitive?.requestRedraw()
    } else {
      massZonePrimitive = detachSafely(massZonePrimitive)
    }
  }

  // ===== SMI 底部/顶部区域 =====
  function getSMIZoneData() {
    if (smiZoneCache.version !== mergedRawRowsVersion.value) {
      const { times, highs, lows, closes } = extractOHLCV(getMergedRawRows())
      const { smi, signal } = smiValues(highs, lows, closes)
      smiZoneCache.data = { times, smi, signal, highs, lows }
      smiZoneCache.version = mergedRawRowsVersion.value
    }
    return smiZoneCache.data
  }

  function syncSMIZonePrimitive() {
    const series = getCandleSeries()
    if (showSMI.value) {
      if (!smiZonePrimitive && series) {
        smiZonePrimitive = createSmiZonePrimitive(series, getSMIZoneData)
      }
      smiZonePrimitive?.requestRedraw()
    } else {
      smiZonePrimitive = detachSafely(smiZonePrimitive)
    }
  }

  // ===== 自动背离 Divergence =====
  function getDivergenceBars() {
    if (divergenceBarsCache.version !== mergedRawRowsVersion.value) {
      divergenceBarsCache.data = extractOHLCV(getMergedRawRows())
      divergenceBarsCache.version = mergedRawRowsVersion.value
    }
    return divergenceBarsCache.data
  }

  function getDivergenceData() {
    const src = divergenceSource.value
    if (divergenceCache.version === mergedRawRowsVersion.value && divergenceCache.source === src) {
      return divergenceCache.data
    }
    const { closes, highs, lows } = extractOHLCV(getMergedRawRows())
    let indicator = null
    if (src === 'macd') {
      indicator = macdBundle(closes).dif
    } else if (src === 'kdj') {
      indicator = kdjBundle(highs, lows, closes).K
    } else {
      indicator = rsiBundle(closes)
    }
    if (!indicator) return null
    divergenceCache.data = divergenceValues(closes, indicator)
    divergenceCache.version = mergedRawRowsVersion.value
    divergenceCache.source = src
    return divergenceCache.data
  }

  function syncDivergencePrimitive() {
    const series = getCandleSeries()
    if (showDivergence.value) {
      if (!divergencePrimitive && series) {
        divergencePrimitive = createDivergencePrimitive(series, getDivergenceBars, getDivergenceData)
      }
      divergencePrimitive?.requestRedraw()
    } else {
      divergencePrimitive = detachSafely(divergencePrimitive)
    }
  }

  // ===== 买卖点预测 =====
  function getBuySellBars() {
    if (buySellBarsCache.version !== mergedRawRowsVersion.value) {
      buySellBarsCache.data = extractOHLCV(getMergedRawRows())
      buySellBarsCache.version = mergedRawRowsVersion.value
    }
    return buySellBarsCache.data
  }

  function getBuySellData() {
    const spec = chartBuySellSpec()
    const klt = activeKlt.value
    if (
      buySellCache.version === mergedRawRowsVersion.value
      && buySellCache.key === spec.key
      && buySellCache.klt === klt
    ) {
      return buySellCache.data
    }
    const { highs, lows, closes, vols, days } = getBuySellBars()
    let data = buySellPointsValues(highs, lows, closes, vols, {
      minScore: spec.minScore,
      minGroups: spec.minGroups,
      routes: spec.routes,
      mode: spec.mode,
      dayKeys: days,
      intraday: !DAILY_LIKE_KLT.has(klt),
    })
    if (spec.trendFilter) data = applyTrendFilter(data, closes)
    buySellCache.data = data
    buySellCache.version = mergedRawRowsVersion.value
    buySellCache.score = spec.minScore
    buySellCache.key = spec.key
    buySellCache.klt = klt
    return buySellCache.data
  }

  function checkBuySellAlert(data) {
    if (!data || typeof data !== 'object') return
    const { times, rows } = getBuySellBars()
    const buyTime = closedLatestTime(times, rows, data.buys)
    const sellTime = closedLatestTime(times, rows, data.sells)
    const spec = chartBuySellSpec()
    const ctx = `${effectiveCode()}|${activeKlt.value}|${spec.key}`
    if (!buySellAlertState.ready || buySellAlertState.ctx !== ctx) {
      buySellAlertState.ready = true
      buySellAlertState.ctx = ctx
      buySellAlertState.buy = buyTime
      buySellAlertState.sell = sellTime
      return
    }
    const newerThan = (t, base) => t != null && (base == null || t > base)
    const hasNewBuy = newerThan(buyTime, buySellAlertState.buy)
    const hasNewSell = newerThan(sellTime, buySellAlertState.sell)
    if (hasNewBuy) buySellAlertState.buy = buyTime
    if (hasNewSell) buySellAlertState.sell = sellTime
    if (!hasNewBuy && !hasNewSell) return
    if (!buySellAlertSound.value) return
    // 与监控引擎同一提示音键，同一根已收盘 K 线只响一次
    const toneCtx = `${effectiveCode()}|${activeKlt.value}`
    const claimedBuy = hasNewBuy && claimAlertToneOnce(`${toneCtx}|bs|buy|${buyTime}`)
    const claimedSell = hasNewSell && claimAlertToneOnce(`${toneCtx}|bs|sell|${sellTime}`)
    if (!claimedBuy && !claimedSell) return
    playBuySellAlertTone(claimedBuy && claimedSell ? 'both' : claimedBuy ? 'buy' : 'sell')
  }

  function syncBuySellPrimitive() {
    const series = getCandleSeries()
    if (showBuySell.value) {
      if (!buySellPrimitive && series) {
        buySellPrimitive = createBuySellPrimitive(series, getBuySellBars, getBuySellData)
      }
      buySellPrimitive?.requestRedraw()
      checkBuySellAlert(getBuySellData())
      return
    }
    buySellPrimitive = detachSafely(buySellPrimitive)
    buySellAlertState.ready = false
  }

  // ===== TEMA 斜率转折 =====
  function getTemaTurnData() {
    const klt = activeKlt.value
    if (temaTurnCache.version === mergedRawRowsVersion.value && temaTurnCache.klt === klt) {
      return temaTurnCache.data
    }
    const { highs, lows, closes } = getBuySellBars()
    temaTurnCache.data = temaTurnPointsValues(highs, lows, closes, {
      intraday: !DAILY_LIKE_KLT.has(klt),
    })
    temaTurnCache.version = mergedRawRowsVersion.value
    temaTurnCache.klt = klt
    return temaTurnCache.data
  }

  function checkTemaTurnAlert(data) {
    if (!data || typeof data !== 'object') return
    const { times, rows } = getBuySellBars()
    const buyTime = closedLatestTime(times, rows, data.buys, (it) => it.kind === 'conf')
    const sellTime = closedLatestTime(times, rows, data.sells, (it) => it.kind === 'conf')
    const ctx = `${effectiveCode()}|${activeKlt.value}`
    if (!temaTurnAlertState.ready || temaTurnAlertState.ctx !== ctx) {
      temaTurnAlertState.ready = true
      temaTurnAlertState.ctx = ctx
      temaTurnAlertState.buy = buyTime
      temaTurnAlertState.sell = sellTime
      return
    }
    const newerThan = (t, base) => t != null && (base == null || t > base)
    const hasNewBuy = newerThan(buyTime, temaTurnAlertState.buy)
    const hasNewSell = newerThan(sellTime, temaTurnAlertState.sell)
    if (hasNewBuy) temaTurnAlertState.buy = buyTime
    if (hasNewSell) temaTurnAlertState.sell = sellTime
    if (!hasNewBuy && !hasNewSell) return
    if (!temaTurnAlertSound.value) return
    const claimedBuy = hasNewBuy && claimAlertToneOnce(`${ctx}|tema|buy|${buyTime}`)
    const claimedSell = hasNewSell && claimAlertToneOnce(`${ctx}|tema|sell|${sellTime}`)
    if (!claimedBuy && !claimedSell) return
    playTemaConfirmAlertTone(claimedBuy ? 'buy' : 'sell')
  }

  function syncTemaTurnPrimitive() {
    const series = getCandleSeries()
    if (showTemaTurn.value) {
      if (!temaTurnPrimitive && series) {
        temaTurnPrimitive = createTemaTurnPrimitive(series, getBuySellBars, getTemaTurnData)
      }
      temaTurnPrimitive?.requestRedraw()
      checkTemaTurnAlert(getTemaTurnData())
      return
    }
    temaTurnPrimitive = detachSafely(temaTurnPrimitive)
    temaTurnAlertState.ready = false
  }

  function getHullTurnData() {
    const klt = activeKlt.value
    if (hullTurnCache.version === mergedRawRowsVersion.value && hullTurnCache.klt === klt) {
      return hullTurnCache.data
    }
    const { highs, lows, closes } = getBuySellBars()
    hullTurnCache.data = hullTurnPointsValues(highs, lows, closes, {
      intraday: !DAILY_LIKE_KLT.has(klt),
    })
    hullTurnCache.version = mergedRawRowsVersion.value
    hullTurnCache.klt = klt
    return hullTurnCache.data
  }

  function checkHullTurnAlert(data) {
    if (!data || typeof data !== 'object') return
    const { times, rows } = getBuySellBars()
    const buyTime = closedLatestTime(times, rows, data.buys)
    const sellTime = closedLatestTime(times, rows, data.sells)
    const ctx = `${effectiveCode()}|${activeKlt.value}`
    if (!hullTurnAlertState.ready || hullTurnAlertState.ctx !== ctx) {
      hullTurnAlertState.ready = true
      hullTurnAlertState.ctx = ctx
      hullTurnAlertState.buy = buyTime
      hullTurnAlertState.sell = sellTime
      return
    }
    const newerThan = (t, base) => t != null && (base == null || t > base)
    const hasNewBuy = newerThan(buyTime, hullTurnAlertState.buy)
    const hasNewSell = newerThan(sellTime, hullTurnAlertState.sell)
    if (hasNewBuy) hullTurnAlertState.buy = buyTime
    if (hasNewSell) hullTurnAlertState.sell = sellTime
    if (!hasNewBuy && !hasNewSell) return
    if (!hullTurnAlertSound?.value) return
    const claimedBuy = hasNewBuy && claimAlertToneOnce(`${ctx}|hull|buy|${buyTime}`)
    const claimedSell = hasNewSell && claimAlertToneOnce(`${ctx}|hull|sell|${sellTime}`)
    if (!claimedBuy && !claimedSell) return
    playTemaConfirmAlertTone(claimedBuy ? 'buy' : 'sell')
  }

  function syncHullTurnPrimitive() {
    const series = getCandleSeries()
    if (showHullTurn?.value) {
      if (!hullTurnPrimitive && series) {
        hullTurnPrimitive = createHullTurnPrimitive(series, getBuySellBars, getHullTurnData)
      }
      hullTurnPrimitive?.requestRedraw()
      checkHullTurnAlert(getHullTurnData())
      return
    }
    hullTurnPrimitive = detachSafely(hullTurnPrimitive)
    hullTurnAlertState.ready = false
  }

  // ===== FVG 失衡缺口区域（与交易面板同口径：只画尚未回补的最新看涨/看跌缺口） =====
  function getFvgData() {
    if (fvgCache.version !== mergedRawRowsVersion.value) {
      const { times, highs, lows } = getBuySellBars()
      const bars = []
      for (let i = 0; i < times.length && i < highs.length && i < lows.length; i++) {
        bars.push({ time: times[i], high: highs[i], low: lows[i] })
      }
      const zones = computeLatestFVGZones(bars, 1).map((z) => ({
        ...z,
        color: z.bull ? CLR_RISE : CLR_FALL,
      }))
      fvgCache.data = {
        zones,
        lastTime: times.length ? times[times.length - 1] : 0,
      }
      fvgCache.version = mergedRawRowsVersion.value
    }
    return fvgCache.data
  }

  function syncFvgPrimitive() {
    const series = getCandleSeries()
    if (showFVG?.value) {
      if (!fvgPrimitive && series) {
        fvgPrimitive = createFvgZonePrimitive(series, getFvgData)
      }
      fvgPrimitive?.requestRedraw()
    } else {
      fvgPrimitive = detachSafely(fvgPrimitive)
    }
  }

  function syncAllPrimitives() {
    syncVolumeProfilePrimitive()
    syncChipDistPrimitive()
    syncTDSequentialPrimitive()
    syncMassZonePrimitive()
    syncSMIZonePrimitive()
    syncDivergencePrimitive()
    syncBuySellPrimitive()
    syncTemaTurnPrimitive()
    syncHullTurnPrimitive()
    syncFvgPrimitive()
  }

  function detachAllPrimitives() {
    volumeProfilePrimitive = detachSafely(volumeProfilePrimitive)
    clearPocPriceLine()
    chipDistPrimitive = detachSafely(chipDistPrimitive)
    tdSequentialPrimitive = detachSafely(tdSequentialPrimitive)
    massZonePrimitive = detachSafely(massZonePrimitive)
    smiZonePrimitive = detachSafely(smiZonePrimitive)
    divergencePrimitive = detachSafely(divergencePrimitive)
    buySellPrimitive = detachSafely(buySellPrimitive)
    temaTurnPrimitive = detachSafely(temaTurnPrimitive)
    hullTurnPrimitive = detachSafely(hullTurnPrimitive)
    fvgPrimitive = detachSafely(fvgPrimitive)
  }

  return {
    syncVolumeProfilePrimitive,
    requestVolumeProfileRedraw,
    syncChipDistPrimitive,
    requestChipDistRedraw,
    syncTDSequentialPrimitive,
    syncMassZonePrimitive,
    syncSMIZonePrimitive,
    syncDivergencePrimitive,
    syncBuySellPrimitive,
    syncTemaTurnPrimitive,
    syncHullTurnPrimitive,
    syncFvgPrimitive,
    syncAllPrimitives,
    detachAllPrimitives,
    clearPocPriceLine,
    getVolumeProfileBars,
    getBuySellData,
    getTemaTurnData,
    getHullTurnData,
  }
}
