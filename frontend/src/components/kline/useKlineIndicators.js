import { createSeriesMarkers } from 'lightweight-charts'

import { rsiBundle } from './calc'

import { reversalSignals } from './reversal'

import { CLR_RISE, CLR_FALL } from './constants'

import { createSubPaneDispatchA } from './useKlineIndicators/subPaneGroupsA'
import { createSubPaneDispatchB } from './useKlineIndicators/subPaneGroupsB'
import { createMainSync } from './useKlineIndicators/syncMainOverlays'



/**
 * 管理主图叠加指标线与所有副图（Pane 1..N）的创建、数据同步与销毁。
 * 从 StockLightweightKlineChart.vue 抽离，主组件仅保留状态开关与生命周期编排。
 */

export function useKlineIndicators(deps) {
  const {
    getChart,
    getCandleSeries,
    getMergedRawRows,
    activeKlt,
    syncAllPrimitives,
    syncBBISeries,
    syncLimitPriceLines,
    rsBenchCloseMap,
    getOrderFlowResult,
    getOrderFlowDerived,
    flags,
  } = deps

  const {
    showMA, showEMA, showBOLL, showVWAP, showKAMA, showKeltner, showSupertrend,
    showIchimoku, showSAR, showDonchian, showPivot, showDEMA, showZigZag,
    showSATS, showAlligator, showHullMA, showFractal, showVWAPBands, showTEMA,
    showSMC, showCandlePatterns,
    showOBV, showMACD, showKDJ, showRSI, showATR, showMFI, showCCI, showTTMSqueeze,
    showADX, showWilliamsR, showStochRSI, showCMF, showAroon, showCMO, showForceIndex,
    showAvgAmp, showAO, showAD, showTRIX, showTRIXSlope, showROC, showCHOP,
    showElderRay, showChaikinOsc, showMassIndex, showUlcerIndex, showCoppock,
    showTEMASlope, showSMI, showSignalRatio, showWeisWave, showBias, showRS,
    showChipProfit, showMtfScore,
    showFalseBreak, showRsiSwing, showExhaustion, showDoubleReversal,
    showOrderFlow,
    showSessionVwap, showAnchoredVwap, showVolMa, showTurnover, showOpenRange, showAutoFib,
    showBollStats, showNatr, showGaps, showFisher, showWaveTrend, showChandelier,
    showSSL, showVixFix, showQQE, showFunding, showOpenInterest,
  } = flags

  const ind = {}
  let reversalMarkers = null

  function removeSeriesSafe(api) {
    const chart = getChart()
    if (!api || !chart) return null
    try {
      chart.removeSeries(api)
    } catch {
      /* ignore */
    }
    return null
  }

  function toLineData(times, values) {
    const arr = []
    for (let i = 0; i < times.length; i++) {
      const v = values[i]
      if (v != null && Number.isFinite(v)) arr.push({ time: times[i], value: v })
    }
    return arr
  }

  const SUB_PANE_SERIES_KEYS = [
    'obv', 'macdHist', 'macdDif', 'macdDea', 'kdjK', 'kdjD', 'kdjJ', 'rsi', 'atr', 'mfi',
    'cci', 'ttmHist', 'ttmDots', 'adx', 'adxDiP', 'adxDiM', 'williamsR', 'stochRsi', 'stochRsiD',
    'cmf', 'aroonUp', 'aroonDown', 'cmo', 'forceIndex', 'avgAmp5', 'avgAmp10', 'avgAmp20',
    'aoHist', 'aoLine', 'adLine', 'trixLine', 'trixSignal', 'trixSlopeHist', 'temaSlopeLine',
    'temaSlopeHist', 'rocLine', 'chopLine', 'elderBull', 'elderBear', 'chaikinOscLine',
    'massIndexLine', 'ulcerLine', 'coppockLine', 'smiLine', 'smiSignal',
    'signalRatioBullish', 'signalRatioBearish', 'signalRatioNet', 'weisWave',
    'bias6Line', 'bias12Line', 'bias24Line', 'rsLine', 'rsEmaLine', 'chipProfitLine', 'mtfHist',
    'orderFlowBuy', 'orderFlowSell', 'orderFlowCum', 'orderFlowBp',
    'turnoverLine', 'bollPctB', 'bollBandwidth', 'natrLine', 'fisherLine', 'fisherTrigger',
    'waveTrend1', 'waveTrend2',
    'vixFixHist', 'vixFixUpper', 'qqeLine', 'qqeTrail',
    'fundingLine', 'openInterestLine',
  ]

  function tearDownAllSubPanes() {
    const chart = getChart()
    if (!chart) return
    for (const k of SUB_PANE_SERIES_KEYS) {
      ind[k] = removeSeriesSafe(ind[k])
    }
    while (chart.panes().length > 1) {
      chart.removePane(chart.panes().length - 1)
    }
    chart.panes()[0]?.setStretchFactor(1)
  }

  function resetAllIndicatorSeries() {
    const candle = getCandleSeries()
    for (const handle of ind.autoFibLines || []) {
      try { candle?.removePriceLine(handle) } catch { /* ignore */ }
    }
    delete ind.autoFibLines
    for (const k of Object.keys(ind)) {
      ind[k] = removeSeriesSafe(ind[k])
    }
    if (reversalMarkers) {
      try { reversalMarkers.detach() } catch { /* ignore */ }
      reversalMarkers = null
    }
  }

  const subLineOpts = {
    lineWidth: 1,
    lastValueVisible: false,
    priceLineVisible: false,
  }

  // 副图指标分派组（按 key 分派各指标的 series 创建与数据写入）
  const dispatchSubPaneA = createSubPaneDispatchA({
    ind,
    toLineData,
    subLineOpts,
    getChart,
  })
  const dispatchSubPaneB = createSubPaneDispatchB({
    ind,
    toLineData,
    subLineOpts,
    getChart,
    getMergedRawRows,
    activeKlt,
    rsBenchCloseMap,
    getOrderFlowResult,
    getOrderFlowDerived,
    fundingPoints: deps.fundingPoints,
    oiPoints: deps.oiPoints,
  })

  function syncReversalMarkers(bars) {
    const enabled = {
      falseBreak: showFalseBreak.value,
      rsiSwing: showRsiSwing.value,
      exhaustion: showExhaustion.value,
      double: showDoubleReversal.value,
    }
    if (!Object.values(enabled).some(Boolean)) {
      if (reversalMarkers) reversalMarkers.detach()
      reversalMarkers = null
      return
    }
    const names = { falseBreak: '假破', rsiSwing: 'RSI摆', exhaustion: '衰竭', double: '双底顶' }
    const phases = { warning: '预', confirm: '确', invalid: '失' }
    const events = reversalSignals(bars, enabled.rsiSwing ? rsiBundle(bars.closes) : [], enabled)
    const markers = events.map(event => ({
      time: bars.times[event.index],
      position: event.direction === 'bull' ? 'belowBar' : 'aboveBar',
      color: event.phase === 'invalid' ? '#9ca3af' : event.direction === 'bull' ? CLR_RISE : CLR_FALL,
      shape: event.phase === 'confirm' ? (event.direction === 'bull' ? 'arrowUp' : 'arrowDown') : 'circle',
      text: `${names[event.type]}${phases[event.phase]}`,
    }))
    if (!reversalMarkers) reversalMarkers = createSeriesMarkers(getCandleSeries(), markers)
    else reversalMarkers.setMarkers(markers)
  }


  function syncSubPaneIndicators(times, closes, highs, lows, vols, days, rows) {
    if (!getChart()) return
    tearDownAllSubPanes()

    const subs = []
    if (showOBV.value) subs.push('obv')
    if (showMACD.value) subs.push('macd')
    if (showKDJ.value) subs.push('kdj')
    if (showRSI.value) subs.push('rsi')
    if (showATR.value) subs.push('atr')
    if (showMFI.value) subs.push('mfi')
    if (showCCI.value) subs.push('cci')
    if (showTTMSqueeze.value) subs.push('ttmSqueeze')
    if (showADX.value) subs.push('adx')
    if (showWilliamsR.value) subs.push('williamsR')
    if (showStochRSI.value) subs.push('stochRsi')
    if (showCMF.value) subs.push('cmf')
    if (showAroon.value) subs.push('aroon')
    if (showCMO.value) subs.push('cmo')
    if (showForceIndex.value) subs.push('forceIndex')
    if (showAvgAmp.value) subs.push('avgAmp')
    if (showAO.value) subs.push('ao')
    if (showAD.value) subs.push('ad')
    if (showTRIX.value) subs.push('trix')
    if (showTRIXSlope.value) subs.push('trixSlope')
    if (showTEMASlope.value) subs.push('temaSlope')
    if (showROC.value) subs.push('roc')
    if (showCHOP.value) subs.push('chop')
    if (showElderRay.value) subs.push('elderRay')
    if (showChaikinOsc.value) subs.push('chaikinOsc')
    if (showMassIndex.value) subs.push('massIndex')
    if (showUlcerIndex.value) subs.push('ulcerIndex')
    if (showCoppock.value) subs.push('coppock')
    if (showSMI.value) subs.push('smi')
    if (showSignalRatio.value) subs.push('signalRatio')
    if (showBias.value) subs.push('bias')
    if (showRS.value) subs.push('rs')
    if (showChipProfit.value) subs.push('chipProfit')
    // 多周期共振仅日K（→周线）/周K（→月线）可用
    if (showMtfScore.value && (activeKlt.value === '101' || activeKlt.value === '102')) subs.push('mtfScore')
    if (showWeisWave.value) subs.push('weisWave')
    if (showTurnover.value && !deps.isCryptoCode?.()) subs.push('turnover')
    if (showBollStats.value) subs.push('bollStats')
    if (showNatr.value) subs.push('natr')
    if (showFisher.value) subs.push('fisher')
    if (showWaveTrend.value) subs.push('waveTrend')
    if (showVixFix.value) subs.push('vixFix')
    if (showQQE.value) subs.push('qqe')
    if (showFunding.value && deps.isCryptoCode?.()) subs.push('funding')
    if (showOpenInterest.value && deps.isCryptoCode?.()) subs.push('openInterest')
    // 订单流窗格（已有聚合数据时）：排在所有副图指标最后
    if (showOrderFlow.value && (getOrderFlowResult()?.buckets || []).length) subs.push('orderFlow')
    if (subs.length === 0) return

    getChart().panes()[0]?.setStretchFactor(3)

    let paneIdx = 1
    for (const key of subs) {
      dispatchSubPaneA(key, paneIdx, times, closes, highs, lows, vols, days, rows)
      dispatchSubPaneB(key, paneIdx, times, closes, highs, lows, vols, days, rows)
      paneIdx++
    }

    for (let i = 1; i < getChart().panes().length; i++) {
      getChart().panes()[i].setStretchFactor(1)
    }
  }

  const syncIndicators = createMainSync({
    ind,
    removeSeriesSafe,
    toLineData,
    tearDownAllSubPanes,
    syncReversalMarkers,
    getChart,
    getCandleSeries,
    getMergedRawRows,
    syncAllPrimitives,
    syncBBISeries,
    syncLimitPriceLines,
    showMA,
    showEMA,
    showBOLL,
    showVWAP,
    showKAMA,
    showKeltner,
    showSupertrend,
    showChandelier,
    showSSL,
    showIchimoku,
    showSAR,
    showDonchian,
    showPivot,
    showDEMA,
    showZigZag,
    showSATS,
    showAlligator,
    showHullMA,
    showFractal,
    showVWAPBands,
    showTEMA,
    showSMC,
    showCandlePatterns,
    showSessionVwap, showAnchoredVwap, showVolMa, showOpenRange, showAutoFib, showGaps,
    activeKlt,
    syncSubPaneIndicators,
  })

  return {
    ind,
    tearDownAllSubPanes,
    syncSubPaneIndicators,
    syncIndicators,
    syncReversalMarkers,
    resetAllIndicatorSeries,
  }
}
