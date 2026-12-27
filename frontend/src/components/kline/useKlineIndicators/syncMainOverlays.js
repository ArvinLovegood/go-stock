// 主图叠加指标（MA/EMA/BOLL/VWAP/KAMA/肯特纳/超级趋势/一目均衡/SAR/唐奇安/枢轴/DEMA/ZIGZAG/SATS/鳄鱼线/HULL/分形/VWAP带/TEMA/SMC）与副图总装（从 useKlineIndicators.js 拆分，通过 ctx 注入共享状态；公共 API 由上层统一导出）
import { LineSeries, LineStyle } from 'lightweight-charts'
import { smaValues, emaFinite, bollingerBands, vwapValues, kamaValues, keltnerChannelValues, supertrendValues, ichimokuValues, sarValues, donchianChannelValues, pivotPointsValues, demaValues, zigzagValues, satsValues, alligatorValues, hullMaValues, fractalValues, vwapBandsValues, temaValues, smcValues, candlePatternsValues, sessionVwapValues, anchoredVwapValues, openingRangeValues, gapEvents, autoFibLevels } from '../calc'
import { extractOHLCV } from '../bars'
import { futureChartTimes } from '../time'
import { CLR_RISE, CLR_FALL } from '../constants'

export function createMainSync(ctx) {
  const { ind, removeSeriesSafe, toLineData, tearDownAllSubPanes, syncReversalMarkers, getChart, getCandleSeries, getMergedRawRows, syncAllPrimitives, syncBBISeries, syncLimitPriceLines, showMA, showEMA, showBOLL, showVWAP, showKAMA, showKeltner, showSupertrend, showIchimoku, showSAR, showDonchian, showPivot, showDEMA, showZigZag, showSATS, showAlligator, showHullMA, showFractal, showVWAPBands, showTEMA, showSMC, showCandlePatterns, showSessionVwap, showAnchoredVwap, showVolMa, showOpenRange, showAutoFib, showGaps, activeKlt, syncSubPaneIndicators } = ctx

  function clearAutoFibLines() {
    const series = getCandleSeries()
    for (const handle of ind.autoFibLines || []) {
      try { series?.removePriceLine(handle) } catch { /* ignore */ }
    }
    ind.autoFibLines = []
  }

  function syncIndicators() {
    if (!getChart() || !getCandleSeries()) return

    // 成交量分布为 primitive（非 series），不参与下方 series 重建，单独同步挂载状态
    syncAllPrimitives?.()
    // BBI 主图叠加线、涨跌停价位线
    syncBBISeries()
    syncLimitPriceLines()

    const { times, opens, closes, highs, lows, vols, days, rows } = extractOHLCV(getMergedRawRows())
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
      ind.patBullLine = removeSeriesSafe(ind.patBullLine)
      ind.patBearLine = removeSeriesSafe(ind.patBearLine)
      ind.sessionVwap = removeSeriesSafe(ind.sessionVwap)
      ind.anchoredVwap = removeSeriesSafe(ind.anchoredVwap)
      ind.volMa5 = removeSeriesSafe(ind.volMa5)
      ind.volMa10 = removeSeriesSafe(ind.volMa10)
      ind.openRangeHigh = removeSeriesSafe(ind.openRangeHigh)
      ind.openRangeLow = removeSeriesSafe(ind.openRangeLow)
      ind.gapUp = removeSeriesSafe(ind.gapUp)
      ind.gapDown = removeSeriesSafe(ind.gapDown)
      clearAutoFibLines()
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
      const { tenkan, kijun, spanA, senkouB, chikou, spanALead, senkouBLead } = ichimokuValues(highs, lows, closes)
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
      const leadTimes = futureChartTimes(times, spanALead?.length || 0)
      const spanAData = toLineData(times, spanA)
      const spanBData = toLineData(times, senkouB)
      for (let i = 0; i < leadTimes.length; i++) {
        if (spanALead[i] != null && Number.isFinite(spanALead[i])) spanAData.push({ time: leadTimes[i], value: spanALead[i] })
        if (senkouBLead[i] != null && Number.isFinite(senkouBLead[i])) spanBData.push({ time: leadTimes[i], value: senkouBLead[i] })
      }
      ind.ichTenkan.setData(toLineData(times, tenkan))
      ind.ichKijun.setData(toLineData(times, kijun))
      ind.ichSpanA.setData(spanAData)
      ind.ichSpanB.setData(spanBData)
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
      const { pp, s1, s2, r1, r2 } = pivotPointsValues(highs, lows, closes, days)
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

    if (showSessionVwap?.value) {
      const sv = sessionVwapValues(highs, lows, closes, vols, days, rows)
      if (!ind.sessionVwap) {
        ind.sessionVwap = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#db2777', lineWidth: 2, title: '分时VWAP' },
          0,
        )
      }
      ind.sessionVwap.setData(toLineData(times, sv))
    } else {
      ind.sessionVwap = removeSeriesSafe(ind.sessionVwap)
    }

    if (showAnchoredVwap?.value) {
      const av = anchoredVwapValues(highs, lows, closes, vols, rows)
      if (!ind.anchoredVwap) {
        ind.anchoredVwap = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#7c3aed', lineWidth: 2, title: '锚定VWAP' },
          0,
        )
      }
      ind.anchoredVwap.setData(toLineData(times, av))
    } else {
      ind.anchoredVwap = removeSeriesSafe(ind.anchoredVwap)
    }

    if (showVolMa?.value) {
      const ma5 = smaValues(vols, 5)
      const ma10 = smaValues(vols, 10)
      if (!ind.volMa5) {
        ind.volMa5 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#f59e0b', title: 'VOL5', priceScaleId: 'vol', priceFormat: { type: 'volume' } },
          0,
        )
      }
      if (!ind.volMa10) {
        ind.volMa10 = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#38bdf8', title: 'VOL10', priceScaleId: 'vol', priceFormat: { type: 'volume' } },
          0,
        )
      }
      ind.volMa5.setData(toLineData(times, ma5))
      ind.volMa10.setData(toLineData(times, ma10))
    } else {
      ind.volMa5 = removeSeriesSafe(ind.volMa5)
      ind.volMa10 = removeSeriesSafe(ind.volMa10)
    }

    if (showOpenRange?.value) {
      const { high: orH, low: orL } = openingRangeValues(highs, lows, days, activeKlt?.value)
      if (!ind.openRangeHigh) {
        ind.openRangeHigh = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#ef4444', lineStyle: LineStyle.Dashed, title: '开盘高' },
          0,
        )
      }
      if (!ind.openRangeLow) {
        ind.openRangeLow = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: '#22c55e', lineStyle: LineStyle.Dashed, title: '开盘低' },
          0,
        )
      }
      ind.openRangeHigh.setData(toLineData(times, orH))
      ind.openRangeLow.setData(toLineData(times, orL))
    } else {
      ind.openRangeHigh = removeSeriesSafe(ind.openRangeHigh)
      ind.openRangeLow = removeSeriesSafe(ind.openRangeLow)
    }

    if (showGaps?.value) {
      const gaps = gapEvents(highs, lows)
      if (!ind.gapUp) {
        ind.gapUp = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: CLR_RISE, lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 4, title: '上缺口', lastValueVisible: false },
          0,
        )
      }
      if (!ind.gapDown) {
        ind.gapDown = getChart().addSeries(
          LineSeries,
          { ...lineCommon, color: CLR_FALL, lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 4, title: '下缺口', lastValueVisible: false },
          0,
        )
      }
      const up = []
      const down = []
      for (const g of gaps) {
        const point = { time: times[g.index], value: g.dir === 1 ? lows[g.index] : highs[g.index], color: g.filled ? '#9ca3af' : (g.dir === 1 ? CLR_RISE : CLR_FALL) }
        if (g.dir === 1) up.push(point)
        else down.push(point)
      }
      ind.gapUp.setData(up)
      ind.gapDown.setData(down)
    } else {
      ind.gapUp = removeSeriesSafe(ind.gapUp)
      ind.gapDown = removeSeriesSafe(ind.gapDown)
    }

    clearAutoFibLines()
    if (showAutoFib?.value) {
      const levels = autoFibLevels(highs, lows, closes)
      const series = getCandleSeries()
      ind.autoFibLines = levels.map((lv) => series.createPriceLine({
        price: lv.price,
        color: lv.ratio === 0.5 ? '#f59e0b' : '#94a3b8',
        lineWidth: 1,
        lineStyle: LineStyle.Dashed,
        axisLabelVisible: true,
        title: `Fib ${(lv.ratio * 100).toFixed(1)}`,
      }))
    }

    syncSubPaneIndicators(times, closes, highs, lows, vols, days, rows)
  }
  return syncIndicators
}
