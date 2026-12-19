import { LineStyle } from 'lightweight-charts'
import { createVolumeProfilePrimitive, POC_COLOR } from './volumeProfilePrimitive'
import { createChipDistPrimitive } from './chipDistPrimitive'
import { createTDSequentialPrimitive } from './tdSequentialPrimitive'
import { createMassZonePrimitive } from './massZonePrimitive'
import { createSmiZonePrimitive } from './smiZonePrimitive'
import { createDivergencePrimitive } from './divergencePrimitive'
import { createBuySellPrimitive } from './buySellPrimitive'
import { createTemaTurnPrimitive } from './temaTurnPrimitive'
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
} from './calc'
import { DAILY_LIKE_KLT, BUY_SELL_SCORE_OPTIONS } from './constants'
import {
  playBuySellAlertTone,
  playTemaConfirmAlertTone,
  claimAlertToneOnce,
} from './alertSound'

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
  const buySellCache = { version: -1, score: -1, klt: '', data: null }
  const buySellBarsCache = { version: -1, data: null }
  const buySellAlertState = { ready: false, ctx: '', buy: null, sell: null }

  let temaTurnPrimitive = null
  const temaTurnCache = { version: -1, klt: '', data: null }
  const temaTurnAlertState = { ready: false, ctx: '', buy: null, sell: null }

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
    const opt = BUY_SELL_SCORE_OPTIONS.find(o => o.value === buySellMinScore.value) || BUY_SELL_SCORE_OPTIONS[1]
    const klt = activeKlt.value
    if (
      buySellCache.version === mergedRawRowsVersion.value
      && buySellCache.score === opt.minScore
      && buySellCache.klt === klt
    ) {
      return buySellCache.data
    }
    const { highs, lows, closes, vols, days } = getBuySellBars()
    buySellCache.data = buySellPointsValues(highs, lows, closes, vols, {
      minScore: opt.minScore,
      minGroups: opt.minGroups,
      dayKeys: days,
      intraday: !DAILY_LIKE_KLT.has(klt),
    })
    buySellCache.version = mergedRawRowsVersion.value
    buySellCache.score = opt.minScore
    buySellCache.klt = klt
    return buySellCache.data
  }

  function checkBuySellAlert(data) {
    if (!data || typeof data !== 'object') return
    const { times } = getBuySellBars()
    const latestTime = (arr) => {
      for (let k = arr.length - 1; k >= 0; k--) {
        const t = times[arr[k].i]
        if (typeof t === 'number') return t
      }
      return null
    }
    const buyTime = latestTime(data.buys)
    const sellTime = latestTime(data.sells)
    const ctx = `${effectiveCode()}|${activeKlt.value}|${buySellMinScore.value}`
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
    const claimedBuy = hasNewBuy && claimAlertToneOnce(`${ctx}|bs|buy|${buyTime}`)
    const claimedSell = hasNewSell && claimAlertToneOnce(`${ctx}|bs|sell|${sellTime}`)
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
    const { times } = getBuySellBars()
    const latestConfTime = (arr) => {
      for (let k = arr.length - 1; k >= 0; k--) {
        if (arr[k].kind !== 'conf') continue
        const t = times[arr[k].i]
        if (typeof t === 'number') return t
      }
      return null
    }
    const buyTime = latestConfTime(data.buys)
    const sellTime = latestConfTime(data.sells)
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

  function syncAllPrimitives() {
    syncVolumeProfilePrimitive()
    syncChipDistPrimitive()
    syncTDSequentialPrimitive()
    syncMassZonePrimitive()
    syncSMIZonePrimitive()
    syncDivergencePrimitive()
    syncBuySellPrimitive()
    syncTemaTurnPrimitive()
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
    syncAllPrimitives,
    detachAllPrimitives,
    clearPocPriceLine,
    getVolumeProfileBars,
    getBuySellData,
    getTemaTurnData,
  }
}
