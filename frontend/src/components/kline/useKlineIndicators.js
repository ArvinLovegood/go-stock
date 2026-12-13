import {
  HistogramSeries,
  LineSeries,
  LineStyle,
  createSeriesMarkers,
} from 'lightweight-charts'
import {
  smaValues, emaFinite, emaLeadingNull, weightedMaValues, bollingerBands, obvValues,
  macdBundle, kdjBundle, rsiBundle, atrValues, vwapValues, mfiValues, kamaValues,
  keltnerChannelValues, supertrendValues, ichimokuValues, cciValues, ttmSqueezeValues,
  sarValues, donchianChannelValues, adxValues, williamsRValues, stochRsiValues,
  cmfValues, aroonValues, cmoValues, forceIndexValues, pivotPointsValues, demaValues,
  zigzagValues, satsValues, alligatorValues, aoValues, hullMaValues, adValues,
  trixValues, rocValues, fractalValues, chopValues, elderRayValues, chaikinOscValues,
  vwapBandsValues, massIndexValues, ulcerIndexValues, coppockValues, temaValues, smiValues, smcValues,
  trixSlopeValues, temaSlopeValues, temaSlopeBundle,
  weisWaveValues, biasValues, candlePatternsValues, rsValues,
} from './calc'
import { reversalSignals } from './reversal'
import { extractOHLCV } from './bars'
import { profitRatioSeries } from './chip'
import { mtfScoreBundle } from './multiTimeframe'
import { massAdaptiveThresholds } from './massZonePrimitive'
import { extractYmdDatePart } from './time'
import { CLR_RISE, CLR_FALL, DAILY_LIKE_KLT } from './constants'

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

  function syncSubPaneIndicators(times, closes, highs, lows, vols, days) {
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
    if (subs.length === 0) return

    getChart().panes()[0]?.setStretchFactor(3)

    let paneIdx = 1
    for (const key of subs) {
      if (key === 'obv') {
        const obv = obvValues(closes, vols)
        ind.obv = getChart().addSeries(
          LineSeries,
          {
            color: '#22c55e',
            lineWidth: 1,
            title: 'OBV',
            lastValueVisible: true,
            priceLineVisible: false,
            priceFormat: { type: 'price', precision: 0, minMove: 1 },
          },
          paneIdx,
        )
        ind.obv.setData(toLineData(times, obv))
      } else if (key === 'macd') {
        const { dif, dea, hist } = macdBundle(closes)
        ind.macdHist = getChart().addSeries(
          HistogramSeries,
          {
            priceFormat: { type: 'price', precision: 4, minMove: 0.0001 },
            priceScaleId: 'macd',
          },
          paneIdx,
        )
        ind.macdDif = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f59e0b',
            title: 'DIF',
            priceScaleId: 'macd',
          },
          paneIdx,
        )
        ind.macdDea = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#6366f1',
            title: 'DEA',
            priceScaleId: 'macd',
          },
          paneIdx,
        )
        const histData = []
        for (let i = 0; i < times.length; i++) {
          const hv = hist[i]
          if (hv == null || !Number.isFinite(hv)) continue
          histData.push({
            time: times[i],
            value: hv,
            color:
              hv >= 0
                ? 'rgba(239, 83, 80, 0.55)'
                : 'rgba(38, 166, 154, 0.55)',
          })
        }
        ind.macdHist.setData(histData)
        ind.macdDif.setData(toLineData(times, dif))
        ind.macdDea.setData(toLineData(times, dea))
      } else if (key === 'kdj') {
        const { K, D, J } = kdjBundle(highs, lows, closes, 9)
        ind.kdjK = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#f59e0b', title: 'K' },
          paneIdx,
        )
        ind.kdjD = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#3b82f6', title: 'D' },
          paneIdx,
        )
        ind.kdjJ = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#a855f7', title: 'J' },
          paneIdx,
        )
        ind.kdjK.setData(toLineData(times, K))
        ind.kdjD.setData(toLineData(times, D))
        ind.kdjJ.setData(toLineData(times, J))
      } else if (key === 'rsi') {
        const rsi = rsiBundle(closes, 14)
        ind.rsi = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#d946ef',
            title: 'RSI14',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.rsi.setData(toLineData(times, rsi))
      } else if (key === 'atr') {
        const atr = atrValues(highs, lows, closes, 14)
        ind.atr = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#06b6d4',
            title: 'ATR14',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.atr.setData(toLineData(times, atr))
      } else if (key === 'mfi') {
        const mfi = mfiValues(highs, lows, closes, vols, 14)
        ind.mfi = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f97316',
            title: 'MFI14',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.mfi.setData(toLineData(times, mfi))
      } else if (key === 'cci') {
        const cci = cciValues(highs, lows, closes, 20)
        ind.cci = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#eab308',
            title: 'CCI20',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.cci.setData(toLineData(times, cci))
      } else if (key === 'ttmSqueeze') {
        const { squeeze, momentum } = ttmSqueezeValues(highs, lows, closes)
        ind.ttmHist = getChart().addSeries(
          HistogramSeries,
          {
            priceLineVisible: false,
            lastValueVisible: false,
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.ttmDots = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#6366f1',
            lineWidth: 0,
            pointMarkersVisible: true,
            pointMarkersRadius: 2,
            title: 'SQZ',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        const histData = []
        const dotData = []
        for (let i = 0; i < times.length; i++) {
          const mv = momentum[i]
          if (mv != null && Number.isFinite(mv)) {
            histData.push({
              time: times[i],
              value: mv,
              color: mv >= 0
                ? (squeeze[i] ? 'rgba(239, 83, 80, 0.7)' : 'rgba(239, 83, 80, 0.4)')
                : (squeeze[i] ? 'rgba(38, 166, 154, 0.7)' : 'rgba(38, 166, 154, 0.4)'),
            })
            dotData.push({
              time: times[i],
              value: 0,
              color: squeeze[i] ? '#eab308' : '#22c55e',
            })
          }
        }
        ind.ttmHist.setData(histData)
        ind.ttmDots.setData(dotData)
      } else if (key === 'adx') {
        const { adx, diP, diM } = adxValues(highs, lows, closes, 14)
        ind.adxDiP = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#22c55e',
            lineWidth: 1,
            title: '+DI',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.adxDiM = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#ef4444',
            lineWidth: 1,
            title: '-DI',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.adx = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#d946ef',
            lineWidth: 2,
            title: 'ADX',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.adxDiP.setData(toLineData(times, diP))
        ind.adxDiM.setData(toLineData(times, diM))
        ind.adx.setData(toLineData(times, adx))
      } else if (key === 'williamsR') {
        const wr = williamsRValues(highs, lows, closes, 14)
        ind.williamsR = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#8b5cf6',
            title: 'W%R14',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.williamsR.setData(toLineData(times, wr))
      } else if (key === 'stochRsi') {
        const { k, d } = stochRsiValues(closes, 14, 14, 3, 3)
        ind.stochRsi = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#06b6d4',
            title: 'StochRSI K',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.stochRsiD = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f59e0b',
            title: 'StochRSI D',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.stochRsi.setData(toLineData(times, k))
        ind.stochRsiD.setData(toLineData(times, d))
      } else if (key === 'cmf') {
        const cmf = cmfValues(highs, lows, closes, vols, 20)
        ind.cmf = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#14b8a6',
            title: 'CMF20',
            priceFormat: { type: 'price', precision: 3, minMove: 0.001 },
          },
          paneIdx,
        )
        ind.cmf.setData(toLineData(times, cmf))
      } else if (key === 'aroon') {
        const { up, down } = aroonValues(highs, lows, 25)
        ind.aroonUp = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#22c55e',
            title: 'Aroon Up',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.aroonDown = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#ef4444',
            title: 'Aroon Down',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.aroonUp.setData(toLineData(times, up))
        ind.aroonDown.setData(toLineData(times, down))
      } else if (key === 'cmo') {
        const cmo = cmoValues(closes, 14)
        ind.cmo = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#8b5cf6',
            title: 'CMO14',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.cmo.setData(toLineData(times, cmo))
      } else if (key === 'forceIndex') {
        const fi = forceIndexValues(closes, vols, 13)
        ind.forceIndex = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f97316',
            title: 'FI13',
            priceFormat: { type: 'price', precision: 0, minMove: 1 },
          },
          paneIdx,
        )
        ind.forceIndex.setData(toLineData(times, fi))
      } else if (key === 'avgAmp') {
        const { amplitudes } = extractOHLCV(getMergedRawRows())
        const aa5 = smaValues(amplitudes, 5)
        const aa10 = smaValues(amplitudes, 10)
        const aa20 = smaValues(amplitudes, 20)
        ind.avgAmp5 = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f59e0b',
            title: '均幅5',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.avgAmp10 = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#3b82f6',
            title: '均幅10',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.avgAmp20 = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#a855f7',
            title: '均幅20',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.avgAmp5.setData(toLineData(times, aa5))
        ind.avgAmp10.setData(toLineData(times, aa10))
        ind.avgAmp20.setData(toLineData(times, aa20))
      } else if (key === 'ao') {
        const ao = aoValues(highs, lows)
        ind.aoHist = getChart().addSeries(
          HistogramSeries,
          {
            priceLineVisible: false,
            lastValueVisible: false,
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.aoLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#3b82f6',
            title: 'AO',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        const aoHistData = []
        for (let i = 0; i < times.length; i++) {
          const v = ao[i]
          if (v != null && Number.isFinite(v)) {
            aoHistData.push({
              time: times[i],
              value: v,
              color: v >= 0
                ? (i > 0 && ao[i - 1] != null && v > ao[i - 1] ? 'rgba(239, 83, 80, 0.7)' : 'rgba(239, 83, 80, 0.35)')
                : (i > 0 && ao[i - 1] != null && v < ao[i - 1] ? 'rgba(38, 166, 154, 0.7)' : 'rgba(38, 166, 154, 0.35)'),
            })
          }
        }
        ind.aoHist.setData(aoHistData)
        ind.aoLine.setData(toLineData(times, ao))
      } else if (key === 'ad') {
        const ad = adValues(highs, lows, closes, vols)
        ind.adLine = getChart().addSeries(
          LineSeries,
          {
            color: '#22c55e',
            lineWidth: 1,
            title: 'A/D',
            lastValueVisible: true,
            priceLineVisible: false,
            priceFormat: { type: 'price', precision: 0, minMove: 1 },
          },
          paneIdx,
        )
        ind.adLine.setData(toLineData(times, ad))
      } else if (key === 'trix') {
        const trix = trixValues(closes, 15)
        const signal = emaLeadingNull(trix, 9)
        ind.trixLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#3b82f6',
            lineWidth: 2,
            title: 'TRIX',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.trixSignal = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#ef4444',
            title: 'Signal',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.trixLine.setData(toLineData(times, trix))
        ind.trixSignal.setData(toLineData(times, signal))
      } else if (key === 'trixSlope') {
        const slope = trixSlopeValues(closes, 15)
        ind.trixSlopeHist = getChart().addSeries(
          HistogramSeries,
          {
            priceLineVisible: false,
            lastValueVisible: false,
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        const slopeData = []
        for (let i = 0; i < times.length; i++) {
          const sv = slope[i]
          if (sv != null && Number.isFinite(sv)) {
            slopeData.push({
              time: times[i],
              value: sv,
              color: sv >= 0
                ? (i > 0 && slope[i - 1] != null && sv > slope[i - 1] ? 'rgba(239, 83, 80, 0.7)' : 'rgba(239, 83, 80, 0.35)')
                : (i > 0 && slope[i - 1] != null && sv < slope[i - 1] ? 'rgba(38, 166, 154, 0.7)' : 'rgba(38, 166, 154, 0.35)'),
            })
          }
        }
        ind.trixSlopeHist.setData(slopeData)
      } else if (key === 'temaSlope') {
        // TEMA 斜率：柱状图=原始斜率(红正绿负)，曲线=EMA(5)平滑斜率(紫色)，共用价格刻度
        const { raw, smoothed } = temaSlopeBundle(closes, 21, 5)
        ind.temaSlopeHist = getChart().addSeries(
          HistogramSeries,
          {
            priceFormat: { type: 'price', precision: 3, minMove: 0.001 },
            priceScaleId: 'temaSlope',
          },
          paneIdx,
        )
        ind.temaSlopeLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#a855f7',
            lineWidth: 2,
            title: 'TEMA斜率',
            priceFormat: { type: 'price', precision: 3, minMove: 0.001 },
            priceScaleId: 'temaSlope',
            lastValueVisible: true,
          },
          paneIdx,
        )
        const histData = []
        for (let i = 0; i < times.length; i++) {
          const sv = raw[i]
          if (sv != null && Number.isFinite(sv)) {
            histData.push({
              time: times[i],
              value: sv,
              color: sv >= 0
                ? (i > 0 && raw[i - 1] != null && sv > raw[i - 1] ? 'rgba(239, 83, 80, 0.7)' : 'rgba(239, 83, 80, 0.35)')
                : (i > 0 && raw[i - 1] != null && sv < raw[i - 1] ? 'rgba(38, 166, 154, 0.7)' : 'rgba(38, 166, 154, 0.35)'),
            })
          }
        }
        ind.temaSlopeHist.setData(histData)
        ind.temaSlopeLine.setData(toLineData(times, smoothed))
      } else if (key === 'roc') {
        const roc = rocValues(closes, 12)
        ind.rocLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#d946ef',
            title: 'ROC12',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.rocLine.setData(toLineData(times, roc))
      } else if (key === 'chop') {
        const chop = chopValues(highs, lows, closes, 14)
        ind.chopLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f97316',
            title: 'CHOP',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.chopLine.setData(toLineData(times, chop))
      } else if (key === 'elderRay') {
        const { bullPower, bearPower } = elderRayValues(highs, lows, closes, 13)
        ind.elderBull = getChart().addSeries(
          HistogramSeries,
          {
            priceLineVisible: false,
            lastValueVisible: false,
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.elderBear = getChart().addSeries(
          HistogramSeries,
          {
            priceLineVisible: false,
            lastValueVisible: false,
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        const bullData = []
        const bearData = []
        for (let i = 0; i < times.length; i++) {
          const bv = bullPower[i]
          const brv = bearPower[i]
          if (bv != null && Number.isFinite(bv)) {
            bullData.push({
              time: times[i],
              value: bv,
              color: bv >= 0 ? 'rgba(239, 68, 68, 0.7)' : 'rgba(239, 68, 68, 0.35)',
            })
          }
          if (brv != null && Number.isFinite(brv)) {
            bearData.push({
              time: times[i],
              value: brv,
              color: brv >= 0 ? 'rgba(34, 197, 94, 0.7)' : 'rgba(34, 197, 94, 0.35)',
            })
          }
        }
        ind.elderBull.setData(bullData)
        ind.elderBear.setData(bearData)
      } else if (key === 'chaikinOsc') {
        const co = chaikinOscValues(highs, lows, closes, vols, 3, 10)
        ind.chaikinOscLine = getChart().addSeries(
          HistogramSeries,
          {
            priceLineVisible: false,
            lastValueVisible: false,
            priceFormat: { type: 'price', precision: 0, minMove: 1 },
          },
          paneIdx,
        )
        const coData = []
        for (let i = 0; i < times.length; i++) {
          const v = co[i]
          if (v != null && Number.isFinite(v)) {
            coData.push({
              time: times[i],
              value: v,
              color: v >= 0 ? 'rgba(239, 68, 68, 0.7)' : 'rgba(34, 197, 94, 0.7)',
            })
          }
        }
        ind.chaikinOscLine.setData(coData)
      } else if (key === 'massIndex') {
        const mi = massIndexValues(highs, lows)
        ind.massIndexLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f59e0b',
            title: 'Mass',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.massIndexLine.setData(toLineData(times, mi))
      } else if (key === 'ulcerIndex') {
        const ui = ulcerIndexValues(closes)
        ind.ulcerLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#ef4444',
            title: 'Ulcer',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.ulcerLine.setData(toLineData(times, ui))
      } else if (key === 'coppock') {
        const cp = coppockValues(closes)
        ind.coppockLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#8b5cf6',
            title: 'Coppock',
            priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
          },
          paneIdx,
        )
        ind.coppockLine.setData(toLineData(times, cp))
      } else if (key === 'smi') {
        const { smi: smiData, signal: smiSig } = smiValues(highs, lows, closes)
        ind.smiLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#3b82f6',
            lineWidth: 2,
            title: 'SMI',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.smiSignal = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#ef4444',
            title: 'Signal',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.smiLine.setData(toLineData(times, smiData))
        ind.smiSignal.setData(toLineData(times, smiSig))
      } else if (key === 'signalRatio') {
        // 逐根 K 线评估所有指标信号，计算看多/看空/中性/震荡比例
        const bullishArr = new Array(times.length).fill(null)
        const bearishArr = new Array(times.length).fill(null)
        const netArr = new Array(times.length).fill(null)
        // 预计算所有指标数组（只算一次）
        const ma5 = smaValues(closes, 5)
        const ma10 = smaValues(closes, 10)
        const ma20 = smaValues(closes, 20)
        const ma60 = smaValues(closes, 60)
        const ema12 = emaFinite(closes, 12)
        const ema21 = emaFinite(closes, 21)
        const { upper: bollU, mid: bollM, lower: bollL } = bollingerBands(closes, 20, 2)
        const vw = vwapValues(highs, lows, closes, vols, 20)
        const dema21 = demaValues(closes, 21)
        const tema21 = temaValues(closes, 21)
        const kama10 = kamaValues(closes, 10, 2, 30)
        const hull9 = hullMaValues(closes, 9)
        const { upper: kU, mid: kM, lower: kL } = keltnerChannelValues(highs, lows, closes, 20, 10, 1.5)
        const { supertrend: stVal, direction: stDir } = supertrendValues(highs, lows, closes, 10, 3)
        const { tenkan: ichTen, kijun: ichKij, spanA: ichSA, senkouB: ichSB } = ichimokuValues(highs, lows, closes)
        const { sar: sarVal, direction: sarDir } = sarValues(highs, lows, closes, 0.02, 0.2)
        const { upper: dcU, mid: dcM, lower: dcL } = donchianChannelValues(highs, lows, 20)
        const { jaw: agJ, teeth: agT, lips: agL } = alligatorValues(highs, lows, closes)
        const { directions: zzDir } = zigzagValues(highs, lows, closes, 5)
        const { direction: satsDir } = satsValues(highs, lows, closes, vols)
        const { pp: pivPP, s1: pivS1, r1: pivR1 } = pivotPointsValues(highs, lows, closes)
        const { vwap: vbM, upper: vbU, lower: vbL } = vwapBandsValues(highs, lows, closes, vols)
        const { dif: macdDif, dea: macdDea, hist: macdHist } = macdBundle(closes)
        const rsi14 = rsiBundle(closes, 14)
        const { K: kdjK, D: kdjD, J: kdjJ } = kdjBundle(highs, lows, closes, 9)
        const cci20 = cciValues(highs, lows, closes, 20)
        const wr14 = williamsRValues(highs, lows, closes, 14)
        const { k: stochK, d: stochD } = stochRsiValues(closes, 14, 14, 3, 3)
        const { adx: adxVal, diP: adxP, diM: adxM } = adxValues(highs, lows, closes, 14)
        const { up: arUp, down: arDown } = aroonValues(highs, lows, 25)
        const cmo14 = cmoValues(closes, 14)
        const trix15 = trixValues(closes, 15)
        const trixSig = emaLeadingNull(trix15, 9)
        const roc12 = rocValues(closes, 12)
        const coppock = coppockValues(closes)
        const { smi: smiD, signal: smiS } = smiValues(highs, lows, closes)
        const ao534 = aoValues(highs, lows)
        const obv = obvValues(closes, vols)
        const mfi14 = mfiValues(highs, lows, closes, vols, 14)
        const cmf20 = cmfValues(highs, lows, closes, vols, 20)
        const adLine = adValues(highs, lows, closes, vols)
        const fi13 = forceIndexValues(closes, vols, 13)
        const co310 = chaikinOscValues(highs, lows, closes, vols, 3, 10)
        const atr14 = atrValues(highs, lows, closes, 14)
        const chop14 = chopValues(highs, lows, closes, 14)
        const miVal = massIndexValues(highs, lows)
        // Mass 反转阈值按本标的 MI 自身分布自适应，与主图竖带、后端 OKX 闸门同口径
        const miTh = massAdaptiveThresholds(miVal)
        const uiVal = ulcerIndexValues(closes)
        const { squeeze: ttmSq, momentum: ttmMo } = ttmSqueezeValues(highs, lows, closes)
        const { bullPower: erBull, bearPower: erBear } = elderRayValues(highs, lows, closes, 13)
        // 辅助：读取数组在 i 位置的值
        const v = (arr, i) => (i >= 0 && i < arr.length && arr[i] != null && Number.isFinite(arr[i])) ? arr[i] : null
        const vPrev = (arr, i) => v(arr, i - 1)
        // 构建ZigZag方向缓存（找最近非零方向）
        const zzLastDir = new Array(times.length).fill(0)
        let lastNonZero = 0
        for (let i = 0; i < zzDir.length; i++) {
          if (zzDir[i] === 1 || zzDir[i] === -1) lastNonZero = zzDir[i]
          zzLastDir[i] = lastNonZero
        }
        // 逐根K线评估
        for (let i = 0; i < times.length; i++) {
          const c = closes[i]
          if (c == null || !Number.isFinite(c)) continue
          let bull = 0, bear = 0, neut = 0, osci = 0, cnt = 0
          // MA
          { const a5=v(ma5,i),a10=v(ma10,i),a20=v(ma20,i),a60=v(ma60,i)
            if(a5!=null&&a10!=null&&a20!=null&&a60!=null){cnt++;if(a5>a10&&a10>a20&&a20>a60)bull++;else if(a5<a10&&a10<a20&&a20<a60)bear++;else if((a5>a20&&a10<a60)||(a5<a20&&a10>a60))osci++;else neut++;} }
          // EMA
          { const e12=v(ema12,i),e21=v(ema21,i)
            if(e12!=null&&e21!=null){cnt++;if(e12>e21)bull++;else if(e12<e21)bear++;else neut++;} }
          // BOLL
          { const bu=v(bollU,i),bm=v(bollM,i),bl=v(bollL,i)
            if(bu!=null&&bm!=null&&bl!=null){cnt++;if(c>bu)bull++;else if(c<bl)bear++;else if(c>bm)osci++;else neut++;} }
          // VWAP
          { const vwv=v(vw,i);if(vwv!=null){cnt++;if(c>vwv)bull++;else if(c<vwv)bear++;else neut++;} }
          // DEMA
          { const dv=v(dema21,i);if(dv!=null){cnt++;if(c>dv)bull++;else if(c<dv)bear++;else neut++;} }
          // TEMA
          { const tv=v(tema21,i);if(tv!=null){cnt++;if(c>tv)bull++;else if(c<tv)bear++;else neut++;} }
          // KAMA
          { const kv=v(kama10,i),kp=vPrev(kama10,i)
            if(kv!=null&&kp!=null){cnt++;if(c>kv&&kv>kp)bull++;else if(c<kv&&kv<kp)bear++;else neut++;} }
          // HullMA
          { const hv=v(hull9,i),hp=vPrev(hull9,i)
            if(hv!=null&&hp!=null){cnt++;if(hv>hp)bull++;else if(hv<hp)bear++;else neut++;} }
          // Keltner
          { const ku=v(kU,i),kl=v(kL,i)
            if(ku!=null&&kl!=null){cnt++;if(c>ku)bull++;else if(c<kl)bear++;else osci++;} }
          // SuperTrend
          { const sd=v(stDir,i);if(sd!=null){cnt++;if(sd===1)bull++;else if(sd===-1)bear++;else neut++;} }
          // Ichimoku
          { const it=v(ichTen,i),ik=v(ichKij,i),isa=v(ichSA,i),isb=v(ichSB,i)
            if(it!=null&&ik!=null&&isa!=null&&isb!=null){const ct=Math.max(isa,isb),cb=Math.min(isa,isb);cnt++;if(c>ct&&it>ik)bull++;else if(c<cb&&it<ik)bear++;else if(c>=cb&&c<=ct)osci++;else neut++;} }
          // SAR
          { const sd=v(sarDir,i);if(sd!=null){cnt++;if(sd===1)bull++;else if(sd===-1)bear++;else neut++;} }
          // Donchian
          { const du=v(dcU,i),dl=v(dcL,i)
            if(du!=null&&dl!=null){cnt++;if(c>=du)bull++;else if(c<=dl)bear++;else osci++;} }
          // Alligator
          { const aj=v(agJ,i),at=v(agT,i),al=v(agL,i)
            if(aj!=null&&at!=null&&al!=null){cnt++;if(al>at&&at>aj)bull++;else if(al<at&&at<aj)bear++;else osci++;} }
          // ZigZag
          { const zd=zzLastDir[i];if(zd!==0){cnt++;if(zd===-1)bull++;else if(zd===1)bear++;else neut++;} }
          // SATS
          { const sd=v(satsDir,i);if(sd!=null){cnt++;if(sd===1)bull++;else if(sd===-1)bear++;else neut++;} }
          // Pivot
          { const pp=v(pivPP,i),s1=v(pivS1,i),r1=v(pivR1,i)
            if(pp!=null&&r1!=null&&s1!=null){cnt++;if(c>r1)bull++;else if(c<s1)bear++;else if(c>pp)osci++;else neut++;} }
          // VWAPBands
          { const vu=v(vbU,i),vl=v(vbL,i)
            if(vu!=null&&vl!=null){cnt++;if(c>vu)bull++;else if(c<vl)bear++;else osci++;} }
          // MACD
          { const md=v(macdDif,i),me=v(macdDea,i),mh=v(macdHist,i)
            if(md!=null&&me!=null&&mh!=null){cnt++;if(md>me&&mh>0)bull++;else if(md<me&&mh<0)bear++;else if((md>0&&mh<0)||(md<0&&mh>0))osci++;else neut++;} }
          // RSI
          { const rv=v(rsi14,i);if(rv!=null){cnt++;if(rv>70)osci++;else if(rv<30)osci++;else if(rv>50)bull++;else bear++;} }
          // KDJ
          { const kk=v(kdjK,i),kd=v(kdjD,i),kj=v(kdjJ,i)
            if(kk!=null&&kd!=null&&kj!=null){cnt++;if(kj>kk&&kk>kd&&kk<80)bull++;else if(kj<kk&&kk<kd&&kk>20)bear++;else if(kk>80)bear++;else if(kk<20)bull++;else osci++;} }
          // CCI
          { const cv=v(cci20,i);if(cv!=null){cnt++;if(cv>100)bull++;else if(cv<-100)bear++;else osci++;} }
          // W%R
          { const wv=v(wr14,i);if(wv!=null){cnt++;if(wv<-80)bull++;else if(wv>-20)bear++;else osci++;} }
          // StochRSI
          { const sk=v(stochK,i),sd2=v(stochD,i)
            if(sk!=null&&sd2!=null){cnt++;if(sk<20&&sd2<20&&sk>sd2)bull++;else if(sk>80&&sd2>80&&sk<sd2)bear++;else osci++;} }
          // ADX
          { const av=v(adxVal,i),ap=v(adxP,i),am=v(adxM,i)
            if(av!=null&&ap!=null&&am!=null){cnt++;if(av>25&&ap>am)bull++;else if(av>25&&ap<am)bear++;else osci++;} }
          // Aroon
          { const au=v(arUp,i),ad2=v(arDown,i)
            if(au!=null&&ad2!=null){cnt++;if(au>70&&ad2<30)bull++;else if(ad2>70&&au<30)bear++;else osci++;} }
          // CMO
          { const cv=cmo14[i];if(cv!=null&&Number.isFinite(cv)){cnt++;if(cv>50)bull++;else if(cv<-50)bear++;else osci++;} }
          // TRIX
          { const tv=v(trix15,i),ts=v(trixSig,i)
            if(tv!=null&&ts!=null){cnt++;if(tv>ts)bull++;else if(tv<ts)bear++;else neut++;} }
          // ROC
          { const rv=v(roc12,i);if(rv!=null){cnt++;if(rv>0)bull++;else if(rv<0)bear++;else neut++;} }
          // Coppock
          { const cv=v(coppock,i),cp=vPrev(coppock,i)
            if(cv!=null&&cp!=null){cnt++;if(cv>0&&cp<=0)bull++;else if(cv<0)bear++;else neut++;} }
          // SMI
          { const sv=v(smiD,i),ss=v(smiS,i)
            if(sv!=null&&ss!=null){cnt++;if(sv>ss&&sv>0)bull++;else if(sv<ss&&sv<0)bear++;else osci++;} }
          // AO
          { const av2=v(ao534,i),ap2=vPrev(ao534,i)
            if(av2!=null&&ap2!=null){cnt++;if(av2>0&&av2>ap2)bull++;else if(av2<0&&av2<ap2)bear++;else if(av2>0&&av2<ap2)osci++;else neut++;} }
          // OBV
          { const ov=v(obv,i),op=vPrev(obv,i)
            if(ov!=null&&op!=null){cnt++;if(ov>op)bull++;else if(ov<op)bear++;else neut++;} }
          // MFI
          { const mv=v(mfi14,i);if(mv!=null){cnt++;if(mv>80)osci++;else if(mv<20)osci++;else if(mv>50)bull++;else bear++;} }
          // CMF
          { const cv=v(cmf20,i);if(cv!=null){cnt++;if(cv>0.05)bull++;else if(cv<-0.05)bear++;else osci++;} }
          // A/D
          { const av3=v(adLine,i),ap3=vPrev(adLine,i)
            if(av3!=null&&ap3!=null){cnt++;if(av3>ap3)bull++;else if(av3<ap3)bear++;else neut++;} }
          // FI
          { const fv=v(fi13,i);if(fv!=null){cnt++;if(fv>0)bull++;else if(fv<0)bear++;else neut++;} }
          // ChaikinOsc
          { const cv=v(co310,i),cp=vPrev(co310,i)
            if(cv!=null&&cp!=null){cnt++;if(cv>0&&cv>cp)bull++;else if(cv<0&&cv<cp)bear++;else osci++;} }
          // ATR
          { const av4=v(atr14,i),ap4=vPrev(atr14,i)
            if(av4!=null&&ap4!=null){cnt++;if(av4>ap4)osci++;else neut++;} }
          // CHOP
          { const cv2=v(chop14,i);if(cv2!=null){cnt++;if(cv2>61.8)osci++;else neut++;} }
          // MassIndex
          { const mv2=v(miVal,i),mp=vPrev(miVal,i)
            if(mv2!=null&&mp!=null){cnt++;if(mp>=miTh.enter&&mv2<miTh.exit)bull++;else neut++;} }
          // UlcerIndex
          { const uv=v(uiVal,i);if(uv!=null){cnt++;if(uv<5)bull++;else if(uv>15)bear++;else neut++;} }
          // TTM
          { const sq=v(ttmSq,i),mo=v(ttmMo,i)
            if(sq!=null&&mo!=null){cnt++;if(!sq&&mo>0)bull++;else if(!sq&&mo<0)bear++;else if(sq)osci++;else neut++;} }
          // ElderRay
          { const bp=v(erBull,i),brp=v(erBear,i)
            if(bp!=null&&brp!=null){cnt++;if(bp>0&&bp>brp)bull++;else if(brp<0&&brp<bp)bear++;else osci++;} }
          // 汇总
          if (cnt > 0) {
            bullishArr[i] = (bull / cnt) * 100
            bearishArr[i] = (bear / cnt) * 100
            netArr[i] = ((bull - bear) / cnt) * 100
          }
        }
        ind.signalRatioBullish = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: 'rgba(239, 68, 68, 0.7)',
            lineWidth: 1,
            title: '看多%',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.signalRatioBearish = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: 'rgba(34, 197, 94, 0.7)',
            lineWidth: 1,
            title: '看空%',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.signalRatioNet = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#f59e0b',
            lineWidth: 2,
            title: '净信号',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        ind.signalRatioBullish.setData(toLineData(times, bullishArr))
        ind.signalRatioBearish.setData(toLineData(times, bearishArr))
        ind.signalRatioNet.setData(toLineData(times, netArr))
      } else if (key === 'weisWave') {
        // Weis Wave：ZigZag 波段量能累积（红=上涨波段推力，绿=下跌波段推力）
        const zz = zigzagValues(highs, lows, closes, 5)
        const { wave, colors } = weisWaveValues(vols, zz)
        ind.weisWave = getChart().addSeries(
          HistogramSeries,
          {
            title: 'WeisWave',
            priceLineVisible: false,
            lastValueVisible: false,
            priceFormat: { type: 'volume' },
          },
          paneIdx,
        )
        const wwData = []
        for (let i = 0; i < times.length; i++) {
          if (wave[i] == null) continue
          wwData.push({
            time: times[i],
            value: wave[i],
            color: colors[i] === 1 ? 'rgba(239,68,68,0.75)' : 'rgba(34,197,94,0.75)',
          })
        }
        ind.weisWave.setData(wwData)
      } else if (key === 'bias') {
        // BIAS 乖离率（6/12/24 三线）：衡量价格偏离均线程度，A股本土经典
        const b6 = biasValues(closes, 6)
        const b12 = biasValues(closes, 12)
        const b24 = biasValues(closes, 24)
        ind.bias6Line = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#ef4444', title: 'BIAS6', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
          paneIdx,
        )
        ind.bias12Line = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#3b82f6', title: 'BIAS12', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
          paneIdx,
        )
        ind.bias24Line = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#f59e0b', title: 'BIAS24', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
          paneIdx,
        )
        ind.bias6Line.setData(toLineData(times, b6))
        ind.bias12Line.setData(toLineData(times, b12))
        ind.bias24Line.setData(toLineData(times, b24))
      } else if (key === 'rs') {
        // RS 相对强度：个股/基准指数×100，基准按板块自动匹配（沪→上证、深→深成、创业→创业指、科创→科创50、北交→北证50）
        const benchMap = rsBenchCloseMap()
        const benchCloses = days.map((d) => benchMap.get(d) ?? null)
        const rs = rsValues(closes, benchCloses)
        const rsEma = emaFinite(rs, 12)
        ind.rsLine = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#ef4444', lineWidth: 2, title: 'RS', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
          paneIdx,
        )
        ind.rsEmaLine = getChart().addSeries(
          LineSeries,
          { ...subLineOpts, color: '#f59e0b', title: 'RS·EMA12', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
          paneIdx,
        )
        ind.rsLine.setData(toLineData(times, rs))
        ind.rsEmaLine.setData(toLineData(times, rsEma))
      } else if (key === 'chipProfit') {
        // 获利盘比例：沿 K 线逐根推进筹码分布（换手衰减模型），当前价下方筹码占比 0~100%
        const pr = profitRatioSeries(getMergedRawRows(), 50)
        // profitRatioSeries 内部按 day 升序返回，建立 day→ratio 映射避免行序差异错位
        const sortedRows = getMergedRawRows()
          .map((r) => extractYmdDatePart(String(r.day || '').replace(/\//g, '-')))
          .filter((d) => d)
          .sort()
        const ratioByDay = new Map()
        for (let i = 0; i < sortedRows.length && i < pr.ratios.length; i++) {
          ratioByDay.set(sortedRows[i], pr.ratios[i])
        }
        ind.chipProfitLine = getChart().addSeries(
          LineSeries,
          {
            ...subLineOpts,
            color: '#ef4444',
            lineWidth: 2,
            title: '获利盘',
            priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
          },
          paneIdx,
        )
        const prData = []
        for (let i = 0; i < times.length; i++) {
          const v = ratioByDay.get(days[i])
          if (v == null || !Number.isFinite(v)) continue
          prData.push({ time: times[i], value: v * 100 })
        }
        ind.chipProfitLine.setData(prData)
      } else if (key === 'mtfScore') {
        // 多周期共振评分：当前周期 50% + 上一级周期 50%（日K→周线 / 周K→月线），防未来数据
        const mtf = mtfScoreBundle(getMergedRawRows(), activeKlt.value === '101' ? 'weekly' : 'monthly')
        // mtfScoreBundle 内部按 day 升序返回，建立 day→score 映射避免行序差异错位
        const sortedRows = getMergedRawRows()
          .map((r) => extractYmdDatePart(String(r.day || '').replace(/\//g, '-')))
          .filter((d) => d)
          .sort()
        const scoreByDay = new Map()
        for (let i = 0; i < sortedRows.length && i < mtf.scores.length; i++) {
          scoreByDay.set(sortedRows[i], mtf.scores[i])
        }
        ind.mtfHist = getChart().addSeries(
          HistogramSeries,
          {
            title: '共振',
            priceLineVisible: false,
            lastValueVisible: true,
            priceFormat: { type: 'price', precision: 0, minMove: 1 },
          },
          paneIdx,
        )
        const mtfData = []
        for (let i = 0; i < times.length; i++) {
          const sv = scoreByDay.get(days[i])
          if (sv == null || !Number.isFinite(sv)) continue
          mtfData.push({
            time: times[i],
            value: sv,
            color: sv >= 60 ? 'rgba(239,68,68,0.8)' : sv <= 40 ? 'rgba(34,197,94,0.8)' : 'rgba(148,163,184,0.6)',
          })
        }
        ind.mtfHist.setData(mtfData)
      }
      paneIdx++
    }

    for (let i = 1; i < getChart().panes().length; i++) {
      getChart().panes()[i].setStretchFactor(1)
    }
  }

  function syncIndicators() {
    if (!getChart() || !getCandleSeries()) return

    // 成交量分布为 primitive（非 series），不参与下方 series 重建，单独同步挂载状态
    syncAllPrimitives?.()
    // BBI 主图叠加线、涨跌停价位线
    syncBBISeries()
    syncLimitPriceLines()

    const { times, opens, closes, highs, lows, vols, days } = extractOHLCV(getMergedRawRows())
    syncReversalMarkers({ times, opens, closes, highs, lows, vols })
    if (!times.length) {
      ind.ma5 = removeSeriesSafe(ind.ma5)
      ind.ma10 = removeSeriesSafe(ind.ma10)
      ind.ma20 = removeSeriesSafe(ind.ma20)
      ind.ma60 = removeSeriesSafe(ind.ma60)
      ind.ma250 = removeSeriesSafe(ind.ma250)
      ind.bollU = removeSeriesSafe(ind.bollU)
      ind.bollM = removeSeriesSafe(ind.bollM)
      ind.bollL = removeSeriesSafe(ind.bollL)
      ind.vwap = removeSeriesSafe(ind.vwap)
      ind.kama = removeSeriesSafe(ind.kama)
      ind.keltnerU = removeSeriesSafe(ind.keltnerU)
      ind.keltnerM = removeSeriesSafe(ind.keltnerM)
      ind.keltnerL = removeSeriesSafe(ind.keltnerL)
      ind.supertrend = removeSeriesSafe(ind.supertrend)
      ind.ema12 = removeSeriesSafe(ind.ema12)
      ind.ema21 = removeSeriesSafe(ind.ema21)
      ind.ichTenkan = removeSeriesSafe(ind.ichTenkan)
      ind.ichKijun = removeSeriesSafe(ind.ichKijun)
      ind.ichSpanA = removeSeriesSafe(ind.ichSpanA)
      ind.ichSpanB = removeSeriesSafe(ind.ichSpanB)
      ind.ichChikou = removeSeriesSafe(ind.ichChikou)
      ind.supertrend = removeSeriesSafe(ind.supertrend)
      ind.ema12 = removeSeriesSafe(ind.ema12)
      ind.ema21 = removeSeriesSafe(ind.ema21)
      ind.sar = removeSeriesSafe(ind.sar)
      ind.donchianU = removeSeriesSafe(ind.donchianU)
      ind.donchianM = removeSeriesSafe(ind.donchianM)
      ind.donchianL = removeSeriesSafe(ind.donchianL)
      ind.pivotPP = removeSeriesSafe(ind.pivotPP)
      ind.pivotS1 = removeSeriesSafe(ind.pivotS1)
      ind.pivotS2 = removeSeriesSafe(ind.pivotS2)
      ind.pivotR1 = removeSeriesSafe(ind.pivotR1)
      ind.pivotR2 = removeSeriesSafe(ind.pivotR2)
      ind.dema = removeSeriesSafe(ind.dema)
      ind.zigzag = removeSeriesSafe(ind.zigzag)
      ind.satsLine = removeSeriesSafe(ind.satsLine)
      ind.satsUpper = removeSeriesSafe(ind.satsUpper)
      ind.satsLower = removeSeriesSafe(ind.satsLower)
      ind.alligatorJaw = removeSeriesSafe(ind.alligatorJaw)
      ind.alligatorTeeth = removeSeriesSafe(ind.alligatorTeeth)
      ind.alligatorLips = removeSeriesSafe(ind.alligatorLips)
      ind.hullMA = removeSeriesSafe(ind.hullMA)
      ind.fractalHigh = removeSeriesSafe(ind.fractalHigh)
      ind.fractalLow = removeSeriesSafe(ind.fractalLow)
      ind.vwapBandsU = removeSeriesSafe(ind.vwapBandsU)
      ind.vwapBandsM = removeSeriesSafe(ind.vwapBandsM)
      ind.vwapBandsL = removeSeriesSafe(ind.vwapBandsL)
      ind.temaLine = removeSeriesSafe(ind.temaLine)
      ind.smcSwingHigh = removeSeriesSafe(ind.smcSwingHigh)
      ind.smcSwingLow = removeSeriesSafe(ind.smcSwingLow)
      ind.smcIntHigh = removeSeriesSafe(ind.smcIntHigh)
      ind.smcIntLow = removeSeriesSafe(ind.smcIntLow)
      ind.smcBos = removeSeriesSafe(ind.smcBos)
      ind.smcChoch = removeSeriesSafe(ind.smcChoch)
      ind.smcSwBos = removeSeriesSafe(ind.smcSwBos)
      ind.smcSwChoch = removeSeriesSafe(ind.smcSwChoch)
      ind.smcFvgTop = removeSeriesSafe(ind.smcFvgTop)
      ind.smcFvgBot = removeSeriesSafe(ind.smcFvgBot)
      ind.smcObTop = removeSeriesSafe(ind.smcObTop)
      ind.smcObBot = removeSeriesSafe(ind.smcObBot)
      tearDownAllSubPanes()
      return
    }

    const lineCommon = {
      lineWidth: 1,
      lastValueVisible: false,
      priceLineVisible: false,
    }

    if (showMA.value) {
      const m5 = smaValues(closes, 5)
      const m10 = smaValues(closes, 10)
      const m20 = smaValues(closes, 20)
      const m60 = smaValues(closes, 60)
      const m250 = smaValues(closes, 250)
      if (!ind.ma5) {
        ind.ma5 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#f59e0b', title: 'MA5' },
          0,
        )
      }
      if (!ind.ma10) {
        ind.ma10 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#3b82f6', title: 'MA10' },
          0,
        )
      }
      if (!ind.ma20) {
        ind.ma20 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#a855f7', title: 'MA20' },
          0,
        )
      }
      if (!ind.ma60) {
        ind.ma60 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#64748b', title: 'MA60' },
          0,
        )
      }
      if (!ind.ma250) {
        ind.ma250 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#db2777', title: 'MA250' },
          0,
        )
      }
      ind.ma5.setData(toLineData(times, m5))
      ind.ma10.setData(toLineData(times, m10))
      ind.ma20.setData(toLineData(times, m20))
      ind.ma60.setData(toLineData(times, m60))
      ind.ma250.setData(toLineData(times, m250))
    } else {
      ind.ma5 = removeSeriesSafe(ind.ma5)
      ind.ma10 = removeSeriesSafe(ind.ma10)
      ind.ma20 = removeSeriesSafe(ind.ma20)
      ind.ma60 = removeSeriesSafe(ind.ma60)
      ind.ma250 = removeSeriesSafe(ind.ma250)
    }

    if (showBOLL.value) {
      const { upper, mid, lower } = bollingerBands(closes, 20, 2)
      if (!ind.bollU) {
        ind.bollU = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            color: '#94a3b8',
            lineStyle: LineStyle.Dashed,
            title: 'BOLL上',
          },
          0,
        )
      }
      if (!ind.bollM) {
        ind.bollM = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#0ea5e9', title: 'BOLL中' },
          0,
        )
      }
      if (!ind.bollL) {
        ind.bollL = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            color: '#94a3b8',
            lineStyle: LineStyle.Dashed,
            title: 'BOLL下',
          },
          0,
        )
      }
      ind.bollU.setData(toLineData(times, upper))
      ind.bollM.setData(toLineData(times, mid))
      ind.bollL.setData(toLineData(times, lower))
    } else {
      ind.bollU = removeSeriesSafe(ind.bollU)
      ind.bollM = removeSeriesSafe(ind.bollM)
      ind.bollL = removeSeriesSafe(ind.bollL)
    }

    if (showVWAP.value) {
      const vwap = vwapValues(highs, lows, closes, vols, 20)
      if (!ind.vwap) {
        ind.vwap = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#ec4899', title: 'VWAP20' },
          0,
        )
      }
      ind.vwap.setData(toLineData(times, vwap))
    } else {
      ind.vwap = removeSeriesSafe(ind.vwap)
    }

    if (showKAMA.value) {
      const kama = kamaValues(closes, 10, 2, 30)
      if (!ind.kama) {
        ind.kama = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#14b8a6', title: 'KAMA10' },
          0,
        )
      }
      ind.kama.setData(toLineData(times, kama))
    } else {
      ind.kama = removeSeriesSafe(ind.kama)
    }

    if (showKeltner.value) {
      const { upper: kU, mid: kM, lower: kL } = keltnerChannelValues(highs, lows, closes, 20, 10, 1.5)
      if (!ind.keltnerU) {
        ind.keltnerU = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            color: '#a78bfa',
            lineStyle: LineStyle.Dashed,
            title: 'Kelt上',
          },
          0,
        )
      }
      if (!ind.keltnerM) {
        ind.keltnerM = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#8b5cf6', title: 'Kelt中' },
          0,
        )
      }
      if (!ind.keltnerL) {
        ind.keltnerL = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            color: '#a78bfa',
            lineStyle: LineStyle.Dashed,
            title: 'Kelt下',
          },
          0,
        )
      }
      ind.keltnerU.setData(toLineData(times, kU))
      ind.keltnerM.setData(toLineData(times, kM))
      ind.keltnerL.setData(toLineData(times, kL))
    } else {
      ind.keltnerU = removeSeriesSafe(ind.keltnerU)
      ind.keltnerM = removeSeriesSafe(ind.keltnerM)
      ind.keltnerL = removeSeriesSafe(ind.keltnerL)
    }

    if (showSupertrend.value) {
      const { supertrend: stVal, direction } = supertrendValues(highs, lows, closes, 10, 3)
      if (!ind.supertrend) {
        ind.supertrend = getChart().addSeries(
          LineSeries,
          { ...lineCommon, lineWidth: 2, title: 'ST(10,3)' },
          0,
        )
      }
      const stData = []
      for (let i = 0; i < times.length; i++) {
        if (stVal[i] != null) {
          stData.push({
            time: times[i],
            value: stVal[i],
            color: direction[i] === 1 ? '#ef4444' : '#22c55e',
          })
        }
      }
      ind.supertrend.setData(stData)
    } else {
      ind.supertrend = removeSeriesSafe(ind.supertrend)
    }

    if (showEMA.value) {
      const e12 = emaFinite(closes, 12)
      const e21 = emaFinite(closes, 21)
      if (!ind.ema12) {
        ind.ema12 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#f59e0b', title: 'EMA12' },
          0,
        )
      }
      if (!ind.ema21) {
        ind.ema21 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#3b82f6', title: 'EMA21' },
          0,
        )
      }
      ind.ema12.setData(toLineData(times, e12))
      ind.ema21.setData(toLineData(times, e21))
    } else {
      ind.ema12 = removeSeriesSafe(ind.ema12)
      ind.ema21 = removeSeriesSafe(ind.ema21)
    }

    if (showIchimoku.value) {
      const { tenkan, kijun, spanA, senkouB, chikou } = ichimokuValues(highs, lows, closes)
      if (!ind.ichTenkan) {
        ind.ichTenkan = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#ef4444', title: '转换' },
          0,
        )
      }
      if (!ind.ichKijun) {
        ind.ichKijun = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#3b82f6', title: '基准' },
          0,
        )
      }
      if (!ind.ichSpanA) {
        ind.ichSpanA = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#22c55e', lineStyle: LineStyle.Dashed, title: '先行A' },
          0,
        )
      }
      if (!ind.ichSpanB) {
        ind.ichSpanB = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#ef4444', lineStyle: LineStyle.Dashed, title: '先行B' },
          0,
        )
      }
      if (!ind.ichChikou) {
        ind.ichChikou = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#a855f7', lineWidth: 1, lineStyle: LineStyle.Dotted, title: '迟行' },
          0,
        )
      }
      ind.ichTenkan.setData(toLineData(times, tenkan))
      ind.ichKijun.setData(toLineData(times, kijun))
      ind.ichSpanA.setData(toLineData(times, spanA))
      ind.ichSpanB.setData(toLineData(times, senkouB))
      ind.ichChikou.setData(toLineData(times, chikou))
    } else {
      ind.ichTenkan = removeSeriesSafe(ind.ichTenkan)
      ind.ichKijun = removeSeriesSafe(ind.ichKijun)
      ind.ichSpanA = removeSeriesSafe(ind.ichSpanA)
      ind.ichSpanB = removeSeriesSafe(ind.ichSpanB)
      ind.ichChikou = removeSeriesSafe(ind.ichChikou)
    }

    if (showSAR.value) {
      const { sar, direction } = sarValues(highs, lows, closes, 0.02, 0.2)
      if (!ind.sar) {
        ind.sar = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            lineWidth: 0,
            pointMarkersVisible: true,
            pointMarkersRadius: 3,
            title: 'SAR',
          },
          0,
        )
      }
      const sarData = []
      for (let i = 0; i < times.length; i++) {
        if (sar[i] != null) {
          sarData.push({
            time: times[i],
            value: sar[i],
            color: direction[i] === 1 ? '#ef4444' : '#22c55e',
          })
        }
      }
      ind.sar.setData(sarData)
    } else {
      ind.sar = removeSeriesSafe(ind.sar)
    }

    if (showDonchian.value) {
      const { upper, mid, lower } = donchianChannelValues(highs, lows, 20)
      if (!ind.donchianU) {
        ind.donchianU = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#f97316', lineStyle: LineStyle.Dashed, title: 'DC上' },
          0,
        )
      }
      if (!ind.donchianM) {
        ind.donchianM = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#fb923c', lineStyle: LineStyle.Dotted, title: 'DC中' },
          0,
        )
      }
      if (!ind.donchianL) {
        ind.donchianL = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#f97316', lineStyle: LineStyle.Dashed, title: 'DC下' },
          0,
        )
      }
      ind.donchianU.setData(toLineData(times, upper))
      ind.donchianM.setData(toLineData(times, mid))
      ind.donchianL.setData(toLineData(times, lower))
    } else {
      ind.donchianU = removeSeriesSafe(ind.donchianU)
      ind.donchianM = removeSeriesSafe(ind.donchianM)
      ind.donchianL = removeSeriesSafe(ind.donchianL)
    }

    if (showPivot.value) {
      const { pp, s1, s2, r1, r2 } = pivotPointsValues(highs, lows, closes)
      if (!ind.pivotPP) {
        ind.pivotPP = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#a3a3a3', lineStyle: LineStyle.Dotted, title: 'PP' },
          0,
        )
      }
      if (!ind.pivotS1) {
        ind.pivotS1 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#22c55e', lineStyle: LineStyle.Dashed, title: 'S1' },
          0,
        )
      }
      if (!ind.pivotS2) {
        ind.pivotS2 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#16a34a', lineStyle: LineStyle.Dashed, title: 'S2' },
          0,
        )
      }
      if (!ind.pivotR1) {
        ind.pivotR1 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#ef4444', lineStyle: LineStyle.Dashed, title: 'R1' },
          0,
        )
      }
      if (!ind.pivotR2) {
        ind.pivotR2 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#dc2626', lineStyle: LineStyle.Dashed, title: 'R2' },
          0,
        )
      }
      ind.pivotPP.setData(toLineData(times, pp))
      ind.pivotS1.setData(toLineData(times, s1))
      ind.pivotS2.setData(toLineData(times, s2))
      ind.pivotR1.setData(toLineData(times, r1))
      ind.pivotR2.setData(toLineData(times, r2))
    } else {
      ind.pivotPP = removeSeriesSafe(ind.pivotPP)
      ind.pivotS1 = removeSeriesSafe(ind.pivotS1)
      ind.pivotS2 = removeSeriesSafe(ind.pivotS2)
      ind.pivotR1 = removeSeriesSafe(ind.pivotR1)
      ind.pivotR2 = removeSeriesSafe(ind.pivotR2)
    }

    if (showDEMA.value) {
      const d = demaValues(closes, 21)
      if (!ind.dema) {
        ind.dema = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#ec4899', title: 'DEMA21' },
          0,
        )
      }
      ind.dema.setData(toLineData(times, d))
    } else {
      ind.dema = removeSeriesSafe(ind.dema)
    }

    if (showZigZag.value) {
      const { zigzag, directions } = zigzagValues(highs, lows, closes, 5)
      if (!ind.zigzag) {
        ind.zigzag = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            lineWidth: 2,
            lineStyle: LineStyle.Dashed,
            color: '#f59e0b',
            pointMarkersVisible: true,
            pointMarkersRadius: 4,
            title: 'ZigZag',
          },
          0,
        )
      }
      const zzData = []
      for (let i = 0; i < times.length; i++) {
        if (zigzag[i] != null) {
          zzData.push({
            time: times[i],
            value: zigzag[i],
            color: directions[i] === 1 ? '#ef4444' : '#22c55e',
          })
        }
      }
      ind.zigzag.setData(zzData)
    } else {
      ind.zigzag = removeSeriesSafe(ind.zigzag)
    }

    if (showSATS.value) {
      const { stLine, upper, lower, direction, tqi } = satsValues(highs, lows, closes, vols)
      if (!ind.satsLine) {
        ind.satsLine = getChart().addSeries(
          LineSeries,
          { ...lineCommon, lineWidth: 2, title: 'SATS' },
          0,
        )
      }
      const satsData = []
      for (let i = 0; i < times.length; i++) {
        if (stLine[i] != null) {
          satsData.push({
            time: times[i],
            value: stLine[i],
            color: direction[i] === 1 ? '#ef4444' : '#22c55e',
          })
        }
      }
      ind.satsLine.setData(satsData)
      if (!ind.satsUpper) {
        ind.satsUpper = getChart().addSeries(
          LineSeries,
          { ...lineCommon, lineWidth: 1, lineStyle: LineStyle.Dashed, color: 'rgba(148,163,184,0.35)', title: 'SATS上' },
          0,
        )
      }
      if (!ind.satsLower) {
        ind.satsLower = getChart().addSeries(
          LineSeries,
          { ...lineCommon, lineWidth: 1, lineStyle: LineStyle.Dashed, color: 'rgba(148,163,184,0.35)', title: 'SATS下' },
          0,
        )
      }
      ind.satsUpper.setData(toLineData(times, upper))
      ind.satsLower.setData(toLineData(times, lower))
    } else {
      ind.satsLine = removeSeriesSafe(ind.satsLine)
      ind.satsUpper = removeSeriesSafe(ind.satsUpper)
      ind.satsLower = removeSeriesSafe(ind.satsLower)
    }

    if (showAlligator.value) {
      const { jaw, teeth, lips } = alligatorValues(highs, lows, closes)
      if (!ind.alligatorJaw) {
        ind.alligatorJaw = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#22c55e', lineWidth: 1, lineStyle: LineStyle.Dashed, title: '颚(13)' },
          0,
        )
      }
      if (!ind.alligatorTeeth) {
        ind.alligatorTeeth = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#ef4444', lineWidth: 1, lineStyle: LineStyle.Dashed, title: '齿(8)' },
          0,
        )
      }
      if (!ind.alligatorLips) {
        ind.alligatorLips = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#3b82f6', lineWidth: 1, title: '唇(5)' },
          0,
        )
      }
      ind.alligatorJaw.setData(toLineData(times, jaw))
      ind.alligatorTeeth.setData(toLineData(times, teeth))
      ind.alligatorLips.setData(toLineData(times, lips))
    } else {
      ind.alligatorJaw = removeSeriesSafe(ind.alligatorJaw)
      ind.alligatorTeeth = removeSeriesSafe(ind.alligatorTeeth)
      ind.alligatorLips = removeSeriesSafe(ind.alligatorLips)
    }

    if (showHullMA.value) {
      const hull = hullMaValues(closes, 9)
      if (!ind.hullMA) {
        ind.hullMA = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#f59e0b', lineWidth: 2, title: 'Hull(9)' },
          0,
        )
      }
      ind.hullMA.setData(toLineData(times, hull))
    } else {
      ind.hullMA = removeSeriesSafe(ind.hullMA)
    }

    if (showFractal.value) {
      const { fractalHigh, fractalLow } = fractalValues(highs, lows)
      if (!ind.fractalHigh) {
        ind.fractalHigh = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            lineWidth: 0,
            pointMarkersVisible: true,
            pointMarkersRadius: 5,
            title: '▲Fractal',
            color: '#ef4444',
          },
          0,
        )
      }
      if (!ind.fractalLow) {
        ind.fractalLow = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            lineWidth: 0,
            pointMarkersVisible: true,
            pointMarkersRadius: 5,
            title: '▼Fractal',
            color: '#22c55e',
          },
          0,
        )
      }
      ind.fractalHigh.setData(toLineData(times, fractalHigh))
      ind.fractalLow.setData(toLineData(times, fractalLow))
    } else {
      ind.fractalHigh = removeSeriesSafe(ind.fractalHigh)
      ind.fractalLow = removeSeriesSafe(ind.fractalLow)
    }

    if (showVWAPBands.value) {
      const { vwap: vbM, upper: vbU, lower: vbL } = vwapBandsValues(highs, lows, closes, vols)
      if (!ind.vwapBandsU) {
        ind.vwapBandsU = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            color: '#a78bfa',
            lineStyle: LineStyle.Dashed,
            title: 'VB上',
          },
          0,
        )
      }
      if (!ind.vwapBandsM) {
        ind.vwapBandsM = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#8b5cf6', title: 'VWAP' },
          0,
        )
      }
      if (!ind.vwapBandsL) {
        ind.vwapBandsL = getChart().addSeries(
          LineSeries,
          {
            ...lineCommon,
            color: '#a78bfa',
            lineStyle: LineStyle.Dashed,
            title: 'VB下',
          },
          0,
        )
      }
      ind.vwapBandsU.setData(toLineData(times, vbU))
      ind.vwapBandsM.setData(toLineData(times, vbM))
      ind.vwapBandsL.setData(toLineData(times, vbL))
    } else {
      ind.vwapBandsU = removeSeriesSafe(ind.vwapBandsU)
      ind.vwapBandsM = removeSeriesSafe(ind.vwapBandsM)
      ind.vwapBandsL = removeSeriesSafe(ind.vwapBandsL)
    }

    if (showTEMA.value) {
      const tema = temaValues(closes, 21)
      if (!ind.temaLine) {
        ind.temaLine = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#06b6d4', lineWidth: 2, title: 'TEMA(21)' },
          0,
        )
      }
      ind.temaLine.setData(toLineData(times, tema))
    } else {
      ind.temaLine = removeSeriesSafe(ind.temaLine)
    }

    if (showSMC.value) {
      const smc = smcValues(highs, lows, closes, opens)
      if (!ind.smcSwingHigh) {
        ind.smcSwingHigh = getChart().addSeries(LineSeries, { ...lineCommon, color: '#ef4444', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 6, title: 'SwH', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcSwingLow = getChart().addSeries(LineSeries, { ...lineCommon, color: '#22c55e', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 6, title: 'SwL', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcIntHigh = getChart().addSeries(LineSeries, { ...lineCommon, color: '#f87171', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'iH', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcIntLow = getChart().addSeries(LineSeries, { ...lineCommon, color: '#4ade80', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'iL', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcBos = getChart().addSeries(LineSeries, { ...lineCommon, color: '#3b82f6', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 4, title: 'BOS', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcChoch = getChart().addSeries(LineSeries, { ...lineCommon, color: '#f59e0b', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 4, title: 'CHoCH', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcSwBos = getChart().addSeries(LineSeries, { ...lineCommon, color: '#6366f1', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 5, title: 'SwBOS', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcSwChoch = getChart().addSeries(LineSeries, { ...lineCommon, color: '#eab308', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 5, title: 'SwCHoCH', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcFvgTop = getChart().addSeries(LineSeries, { ...lineCommon, color: '#ef4444', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 2, title: 'FVG↑', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcFvgBot = getChart().addSeries(LineSeries, { ...lineCommon, color: '#22c55e', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 2, title: 'FVG↓', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcObTop = getChart().addSeries(LineSeries, { ...lineCommon, color: '#ef4444', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'OB↑', lastValueVisible: false, priceLineVisible: false }, 0)
        ind.smcObBot = getChart().addSeries(LineSeries, { ...lineCommon, color: '#22c55e', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'OB↓', lastValueVisible: false, priceLineVisible: false }, 0)
      }
      ind.smcSwingHigh.setData(smc.swingHighPoints.map(p => ({ time: times[p.idx], value: p.price })).sort((a, b) => a.time - b.time))
      ind.smcSwingLow.setData(smc.swingLowPoints.map(p => ({ time: times[p.idx], value: p.price })).sort((a, b) => a.time - b.time))
      ind.smcIntHigh.setData(smc.intHighPoints.map(p => ({ time: times[p.idx], value: p.price })).sort((a, b) => a.time - b.time))
      ind.smcIntLow.setData(smc.intLowPoints.map(p => ({ time: times[p.idx], value: p.price })).sort((a, b) => a.time - b.time))
      ind.smcBos.setData(smc.bosLines.map(b => ({ time: times[b.toIdx], value: b.toPrice })).sort((a, b) => a.time - b.time))
      ind.smcChoch.setData(smc.chochLines.map(b => ({ time: times[b.toIdx], value: b.toPrice })).sort((a, b) => a.time - b.time))
      ind.smcSwBos.setData(smc.swingBosLines.map(b => ({ time: times[b.toIdx], value: b.toPrice })).sort((a, b) => a.time - b.time))
      ind.smcSwChoch.setData(smc.swingChochLines.map(b => ({ time: times[b.toIdx], value: b.toPrice })).sort((a, b) => a.time - b.time))
      const fvgTopData = smc.fvgZones.filter(z => !z.mitigated).map(z => ({ time: times[z.startIdx], value: z.top })).sort((a, b) => a.time - b.time)
      const fvgBotData = smc.fvgZones.filter(z => !z.mitigated).map(z => ({ time: times[z.startIdx], value: z.bot })).sort((a, b) => a.time - b.time)
      ind.smcFvgTop.setData(fvgTopData)
      ind.smcFvgBot.setData(fvgBotData)
      const obTopData = smc.orderBlocks.filter(o => !o.mitigated).map(o => ({ time: times[o.idx], value: o.top })).sort((a, b) => a.time - b.time)
      const obBotData = smc.orderBlocks.filter(o => !o.mitigated).map(o => ({ time: times[o.idx], value: o.bot })).sort((a, b) => a.time - b.time)
      ind.smcObTop.setData(obTopData)
      ind.smcObBot.setData(obBotData)
    } else {
      ind.smcSwingHigh = removeSeriesSafe(ind.smcSwingHigh)
      ind.smcSwingLow = removeSeriesSafe(ind.smcSwingLow)
      ind.smcIntHigh = removeSeriesSafe(ind.smcIntHigh)
      ind.smcIntLow = removeSeriesSafe(ind.smcIntLow)
      ind.smcBos = removeSeriesSafe(ind.smcBos)
      ind.smcChoch = removeSeriesSafe(ind.smcChoch)
      ind.smcSwBos = removeSeriesSafe(ind.smcSwBos)
      ind.smcSwChoch = removeSeriesSafe(ind.smcSwChoch)
      ind.smcFvgTop = removeSeriesSafe(ind.smcFvgTop)
      ind.smcFvgBot = removeSeriesSafe(ind.smcFvgBot)
      ind.smcObTop = removeSeriesSafe(ind.smcObTop)
      ind.smcObBot = removeSeriesSafe(ind.smcObBot)
    }

    // K线形态识别：主图打点（红点=看涨形态@最低价下方语义即标在低点，绿点=看跌形态标在高点）
    if (showCandlePatterns.value) {
      const pats = candlePatternsValues(opens, highs, lows, closes)
      if (!ind.patBullLine) {
        ind.patBullLine = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: CLR_RISE, lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 5, title: '形↑', lastValueVisible: false, priceLineVisible: false },
          0,
        )
        ind.patBearLine = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: CLR_FALL, lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 5, title: '形↓', lastValueVisible: false, priceLineVisible: false },
          0,
        )
      }
      ind.patBullLine.setData(pats.bullish.map((p) => ({ time: times[p.idx], value: lows[p.idx] })).sort((a, b) => a.time - b.time))
      ind.patBearLine.setData(pats.bearish.map((p) => ({ time: times[p.idx], value: highs[p.idx] })).sort((a, b) => a.time - b.time))
    } else {
      ind.patBullLine = removeSeriesSafe(ind.patBullLine)
      ind.patBearLine = removeSeriesSafe(ind.patBearLine)
    }

    syncSubPaneIndicators(times, closes, highs, lows, vols, days)
  }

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

  return {
    ind,
    tearDownAllSubPanes,
    syncSubPaneIndicators,
    syncIndicators,
    syncReversalMarkers,
    resetAllIndicatorSeries,
  }
}