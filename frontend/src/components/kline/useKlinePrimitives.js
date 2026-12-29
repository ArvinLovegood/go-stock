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
import { createFvgZonePrimitive, computeFVGZones } from './fvgZonePrimitive'
import { createZoneBandPrimitive } from './zoneBandPrimitive'
import { createSmcPrimitive } from './smcPrimitive'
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
  isWaveTrendOnlyReasons,
  temaTurnPointsValues,
  hullTurnPointsValues,
  smaValues,
  srChannelValues,
  liquiditySwingValues,
  smcValues,
  smcSignalValues,
  BUY_SELL_MAX_SCORE,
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
    showSrChannel,
    showLiquidity,
    showSMC,
    smcParams,
    smcAlertSound,
    getHtfSmc,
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
  let srChannelPrimitive = null
  const srChannelCache = { version: -1, data: null }
  let liquidityPrimitive = null
  const liquidityCache = { version: -1, data: null }
  let smcPrimitive = null
  let smcSignalPrimitive = null
  const smcCache = { key: '', data: null, result: null }
  const smcAlertState = { ready: false, ctx: '', buy: null, sell: null }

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
      if (isWaveTrendOnlyReasons(item.reasons)) return true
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

  // ===== FVG 失衡缺口区域（与交易面板同口径：画出全部历史缺口，已回补的淡化截止到回补 K 线） =====
  function getFvgData() {
    if (fvgCache.version !== mergedRawRowsVersion.value) {
      const { times, highs, lows } = getBuySellBars()
      const bars = []
      for (let i = 0; i < times.length && i < highs.length && i < lows.length; i++) {
        bars.push({ time: times[i], high: highs[i], low: lows[i] })
      }
      const zones = computeFVGZones(bars).map((z) => ({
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

  function getSrChannelData() {
    if (srChannelCache.version !== mergedRawRowsVersion.value) {
      const { times, highs, lows } = getBuySellBars()
      const { channels } = srChannelValues(highs, lows)
      srChannelCache.data = {
        lastTime: times.length ? times[times.length - 1] : 0,
        zones: channels.map((ch, i) => ({
          startTime: times[ch.startIdx] ?? times[0],
          top: ch.top,
          bot: ch.bot,
          color: '#38bdf8',
          mitigated: false,
          label: `SR${i + 1}·${ch.strength}`,
          labelRight: true,
        })),
      }
      srChannelCache.version = mergedRawRowsVersion.value
    }
    return srChannelCache.data
  }

  function syncSrChannelPrimitive() {
    const series = getCandleSeries()
    if (showSrChannel?.value) {
      if (!srChannelPrimitive && series) {
        srChannelPrimitive = createZoneBandPrimitive(series, getSrChannelData)
      }
      srChannelPrimitive?.requestRedraw()
    } else {
      srChannelPrimitive = detachSafely(srChannelPrimitive)
    }
  }

  function getLiquidityData() {
    if (liquidityCache.version !== mergedRawRowsVersion.value) {
      const { times, opens, highs, lows, closes } = extractOHLCV(getMergedRawRows())
      const { zones } = liquiditySwingValues(opens, highs, lows, closes, 5)
      liquidityCache.data = {
        lastTime: times.length ? times[times.length - 1] : 0,
        zones: zones.map((z) => ({
          startTime: times[z.idx],
          endTime: z.sweepIdx != null ? times[z.sweepIdx] : null,
          top: z.top,
          bot: z.bot,
          bull: z.bull,
          mitigated: z.swept,
          color: z.bull ? CLR_RISE : CLR_FALL,
          label: z.swept ? '' : (z.bull ? `SSL·${z.touches}` : `BSL·${z.touches}`),
          labelRight: true,
        })),
      }
      liquidityCache.version = mergedRawRowsVersion.value
    }
    return liquidityCache.data
  }

  function syncLiquidityPrimitive() {
    const series = getCandleSeries()
    if (showLiquidity?.value) {
      if (!liquidityPrimitive && series) {
        liquidityPrimitive = createZoneBandPrimitive(series, getLiquidityData)
      }
      liquidityPrimitive?.requestRedraw()
    } else {
      liquidityPrimitive = detachSafely(liquidityPrimitive)
    }
  }

  function pickRecent(list, n) {
    return list.length > n ? list.slice(-n) : list
  }

  function smcParamsValue() {
    return smcParams?.value || smcParams || {}
  }

  function smcParamsKey() {
    const p = smcParamsValue()
    return `${p.internalLen || 5}|${p.swingLen || 50}|${p.eqAtrMult ?? 0.15}|${p.minScore || 60}|${p.showInternal !== false ? 1 : 0}|${p.showSignals !== false ? 1 : 0}`
  }

  function smcClosedIndex(bars) {
    const n = bars.times.length
    if (!n) return -1
    try {
      return isSignalBarClosed(bars.times, n - 1, bars.rows, activeKlt.value, effectiveCode()) ? n - 1 : n - 2
    } catch {
      return n - 1
    }
  }

  /** SMC 信号引擎结果（结构 + 共振评分 + B/S + 建议价位），按数据/参数/高周期缓存 */
  function ensureSmcResult() {
    const bars = getBuySellBars()
    const htf = getHtfSmc ? getHtfSmc() : null
    const p = smcParamsValue()
    const htfKey = htf ? `${htf.label}|${htf.trend}|${htf.high}|${htf.low}|${htf.eq}` : ''
    const key = `${mergedRawRowsVersion.value}|${smcParamsKey()}|${htfKey}`
    if (smcCache.key === key && smcCache.result) return smcCache.result
    const result = smcSignalValues(bars.highs, bars.lows, bars.closes, bars.opens, bars.vols, {
      internalLen: Number(p.internalLen) || 5,
      swingLen: Number(p.swingLen) || 50,
      eqAtrMult: Number.isFinite(Number(p.eqAtrMult)) ? Number(p.eqAtrMult) : 0.15,
      minScore: Number(p.minScore) || 60,
      htfTrend: htf?.trend || 0,
      closedIdx: smcClosedIndex(bars),
    })
    result.htf = htf || null
    smcCache.key = key
    smcCache.result = result
    smcCache.data = null
    return result
  }

  function getSmcLatestSignal(index) {
    try {
      const result = ensureSmcResult()
      if (index != null && typeof result.evaluateAt === 'function') {
        return result.evaluateAt(index) || result.latest || null
      }
      return result.latest || null
    } catch {
      return null
    }
  }

  function getSmcData() {
    const bars = getBuySellBars()
    const result = ensureSmcResult()
    if (smcCache.data) return smcCache.data
    const { times } = bars
    const n = times.length
    const smc = result.smc
    const p = smcParamsValue()
    const structures = [
      ...(p.showInternal !== false
        ? pickRecent([...smc.bosLines, ...smc.chochLines].sort((a, b) => a.toIdx - b.toIdx), 12).map((s) => ({
          startTime: times[s.fromIdx],
          endTime: times[s.toIdx],
          price: s.fromPrice,
          bull: s.bull,
          swing: false,
          choch: s.type === 'choch',
          label: s.type === 'choch' ? 'iCHoCH' : 'iBOS',
        }))
        : []),
      ...[...smc.swingBosLines, ...smc.swingChochLines].map((s) => ({
        startTime: times[s.fromIdx],
        endTime: times[s.toIdx],
        price: s.fromPrice,
        bull: s.bull,
        swing: true,
        choch: s.type === 'choch',
        label: s.type === 'choch' ? 'CHoCH' : 'BOS',
      })),
    ]
    const qOf = (o) => o.quality || 50
    const swingObs = smc.orderBlocks.filter((o) => o.scope === 'swing')
    const internalObs = smc.orderBlocks.filter((o) => o.scope === 'internal')
    // 订单块按质量筛选：摆动活跃 OB 取质量最高 8 个 + 最近失效 4 个 + 内部活跃 OB 质量最高 4 个
    const activeSwing = swingObs.filter((o) => !o.mitigated).sort((a, b) => qOf(b) - qOf(a)).slice(0, 8)
    const recentMitigated = pickRecent(swingObs.filter((o) => o.mitigated), 4)
    const activeInternal = internalObs.filter((o) => !o.mitigated).sort((a, b) => qOf(b) - qOf(a)).slice(0, 4)
    const orderBlocks = [...recentMitigated, ...activeInternal, ...activeSwing]
      .sort((a, b) => qOf(a) - qOf(b))
      .map((o) => ({
        startTime: times[o.idx],
        endTime: o.mitigatedIdx != null ? times[o.mitigatedIdx] : null,
        top: o.top,
        bot: o.bot,
        bull: o.bull,
        scope: o.scope,
        mitigated: o.mitigated,
        quality: o.quality,
        fvgOverlap: !!o.fvgOverlap,
        retests: o.retests || 0,
      }))
    const breakers = pickRecent(smc.breakers || [], 6).map((b) => ({
      startTime: times[b.breakIdx],
      endTime: b.mitigatedIdx != null ? times[b.mitigatedIdx] : null,
      top: b.top,
      bot: b.bot,
      bull: b.bull,
      scope: b.scope,
      quality: b.quality,
    }))
    const equals = [...smc.equalHighs, ...smc.equalLows]
      .filter((e) => !e.swept || e.reclaimed || e.sweepIdx >= n - 40)
      .map((e) => ({
        startTime: times[e.fromIdx],
        endTime: e.sweepIdx != null ? times[e.sweepIdx] : times[n - 1],
        price: e.price,
        bull: e.bull,
        swept: e.swept,
        reclaimed: !!e.reclaimed,
      }))
    const pivots = [
      ...smc.swingHighPoints.map((pt) => ({ time: times[pt.idx], price: pt.price, label: pt.label, high: true })),
      ...smc.swingLowPoints.map((pt) => ({ time: times[pt.idx], price: pt.price, label: pt.label, high: false })),
    ]
    // 扫流动性并回收的标记（最近 20 个）
    const sweepPivots = []
    for (const eq of [...smc.equalHighs, ...smc.equalLows]) {
      if (!eq.swept || !eq.reclaimed || eq.sweepIdx == null) continue
      const t = times[eq.sweepIdx]
      if (t == null) continue
      sweepPivots.push({ time: t, price: eq.price, label: eq.bull ? '扫EQL' : '扫EQH', high: !eq.bull, color: '#fb923c' })
    }
    // 高周期 SMC 关键位水平线
    const htf = result.htf
    const htfLines = []
    if (htf && htf.trend != null && [htf.high, htf.low, htf.eq].every((v) => Number.isFinite(v) && v > 0)) {
      const trendText = htf.trend > 0 ? '偏多' : htf.trend < 0 ? '偏空' : '中性'
      const color = htf.trend > 0 ? '#ef5350' : htf.trend < 0 ? '#26a69a' : '#94a3b8'
      htfLines.push({ price: htf.high, label: `HTF·${htf.label}高` })
      htfLines.push({ price: htf.low, label: `HTF·${htf.label}低` })
      htfLines.push({ price: htf.eq, label: `HTF·${htf.label} ${trendText}`, color })
    }
    smcCache.data = {
      lastTime: n ? times[n - 1] : 0,
      structures,
      orderBlocks,
      breakers,
      equals,
      pivots: [...pivots, ...sweepPivots.slice(-20)],
      htfLines,
      range: smc.dealingRange
        ? {
            startTime: times[smc.dealingRange.startIdx],
            high: smc.dealingRange.high,
            low: smc.dealingRange.low,
            eq: smc.dealingRange.eq,
          }
        : null,
    }
    return smcCache.data
  }

  function getSmcBars() {
    return getBuySellBars()
  }

  /** 主图 B/S 标记数据：复用买卖点箭头 Primitive（分数换算到其 15 分制） */
  function getSmcSignalMarks() {
    const result = ensureSmcResult()
    const maxScore = BUY_SELL_MAX_SCORE || 15
    const conv = (list) => (list || []).map((pt) => ({
      i: pt.i,
      price: pt.price,
      score: Math.max(1, Math.round((pt.score / 100) * maxScore)),
    }))
    return { buys: conv(result.buys), sells: conv(result.sells) }
  }

  /** SMC 信号提示音：新出现的已收盘 B/S 信号响铃（与买卖点/监控同一音频通道） */
  function checkSmcAlert(result) {
    if (!result) return
    const bars = getBuySellBars()
    const { times } = bars
    const closedIdx = smcClosedIndex(bars)
    const latestClosedTime = (list) => {
      for (let k = (list || []).length - 1; k >= 0; k--) {
        const pt = list[k]
        if (pt.i > closedIdx) continue
        const t = times[pt.i]
        if (typeof t === 'number') return t
      }
      return null
    }
    const buyTime = latestClosedTime(result.buys)
    const sellTime = latestClosedTime(result.sells)
    const ctx = `${effectiveCode()}|${activeKlt.value}|${smcParamsKey()}`
    if (!smcAlertState.ready || smcAlertState.ctx !== ctx) {
      smcAlertState.ready = true
      smcAlertState.ctx = ctx
      smcAlertState.buy = buyTime
      smcAlertState.sell = sellTime
      return
    }
    const newerThan = (t, base) => t != null && (base == null || t > base)
    const hasNewBuy = newerThan(buyTime, smcAlertState.buy)
    const hasNewSell = newerThan(sellTime, smcAlertState.sell)
    if (hasNewBuy) smcAlertState.buy = buyTime
    if (hasNewSell) smcAlertState.sell = sellTime
    if (!hasNewBuy && !hasNewSell) return
    if (!smcAlertSound?.value) return
    const toneCtx = `${effectiveCode()}|${activeKlt.value}`
    const claimedBuy = hasNewBuy && claimAlertToneOnce(`${toneCtx}|smc|buy|${buyTime}`)
    const claimedSell = hasNewSell && claimAlertToneOnce(`${toneCtx}|smc|sell|${sellTime}`)
    if (!claimedBuy && !claimedSell) return
    playBuySellAlertTone(claimedBuy && claimedSell ? 'both' : claimedBuy ? 'buy' : 'sell')
  }

  function syncSmcPrimitive() {
    const series = getCandleSeries()
    if (showSMC?.value) {
      if (!smcPrimitive && series) {
        smcPrimitive = createSmcPrimitive(series, getSmcData)
      }
      const p = smcParamsValue()
      if (p.showSignals !== false && series) {
        if (!smcSignalPrimitive) {
          smcSignalPrimitive = createBuySellPrimitive(series, getSmcBars, getSmcSignalMarks)
        }
      } else {
        smcSignalPrimitive = detachSafely(smcSignalPrimitive)
      }
      smcPrimitive?.requestRedraw()
      smcSignalPrimitive?.requestRedraw()
      checkSmcAlert(ensureSmcResult())
      return
    }
    smcPrimitive = detachSafely(smcPrimitive)
    smcSignalPrimitive = detachSafely(smcSignalPrimitive)
    smcAlertState.ready = false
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
    syncSrChannelPrimitive()
    syncLiquidityPrimitive()
    syncSmcPrimitive()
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
    srChannelPrimitive = detachSafely(srChannelPrimitive)
    liquidityPrimitive = detachSafely(liquidityPrimitive)
    smcPrimitive = detachSafely(smcPrimitive)
    smcSignalPrimitive = detachSafely(smcSignalPrimitive)
    smcAlertState.ready = false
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
    syncSrChannelPrimitive,
    syncLiquidityPrimitive,
    syncSmcPrimitive,
    syncAllPrimitives,
    detachAllPrimitives,
    clearPocPriceLine,
    getVolumeProfileBars,
    getBuySellData,
    getTemaTurnData,
    getHullTurnData,
    getSmcData,
    getSmcLatestSignal,
  }
}
