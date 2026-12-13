// 副图指标分派组 A（OBV/MACD/KDJ/RSI/ATR/MFI/CCI/TTM/ADX/WilliamsR/StochRSI/CMF）（从 useKlineIndicators.js 拆分，通过 ctx 注入共享状态；公共 API 由上层统一导出）
import { HistogramSeries, LineSeries } from 'lightweight-charts'
import { obvValues, macdBundle, kdjBundle, rsiBundle, atrValues, mfiValues, cciValues, ttmSqueezeValues, adxValues, williamsRValues, stochRsiValues, cmfValues } from '../calc'

export function createSubPaneDispatchA(ctx) {
  const { ind, toLineData, subLineOpts, getChart } = ctx

  function dispatchSubPaneA(key, paneIdx, times, closes, highs, lows, vols, days) {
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
  }
  }
  return dispatchSubPaneA
}
