// 副图指标分派组 B（Aroon/CMO/FI/振幅/AO/AD/TRIX/TEMA斜率/ROC/CHOP/ElderRay/Chaikin/质量指数/Ulcer/Coppock/SMI/信号比/BIAS/RS/筹码/MFT/WeisWave）（从 useKlineIndicators.js 拆分，通过 ctx 注入共享状态；公共 API 由上层统一导出）
import { HistogramSeries, LineSeries, LineStyle, createSeriesMarkers } from 'lightweight-charts'
import { smaValues, emaFinite, emaLeadingNull, bollingerBands, obvValues, macdBundle, kdjBundle, rsiBundle, atrValues, vwapValues, mfiValues, kamaValues, keltnerChannelValues, supertrendValues, ichimokuValues, cciValues, ttmSqueezeValues, sarValues, donchianChannelValues, adxValues, williamsRValues, stochRsiValues, cmfValues, aroonValues, cmoValues, forceIndexValues, pivotPointsValues, demaValues, zigzagValues, satsValues, alligatorValues, aoValues, hullMaValues, adValues, trixValues, rocValues, chopValues, elderRayValues, chaikinOscValues, vwapBandsValues, massIndexValues, ulcerIndexValues, coppockValues, temaValues, smiValues, trixSlopeValues, temaSlopeBundle, weisWaveValues, biasValues, rsValues, turnoverValues, bollingerStatsValues, natrValues, fisherValues, waveTrendValues, williamsVixFixValues, qqeValues, alignStepSeries } from '../calc'
import { extractOHLCV } from '../bars'
import { profitRatioSeries } from '../chip'
import { mtfScoreBundle } from '../multiTimeframe'
import { massAdaptiveThresholds } from '../massZonePrimitive'
import { CLR_RISE, CLR_FALL } from '../constants'

export function createSubPaneDispatchB(ctx) {
  const { ind, toLineData, subLineOpts, getChart, getMergedRawRows, activeKlt, rsBenchCloseMap, getOrderFlowResult, getOrderFlowDerived, fundingPoints, oiPoints } = ctx

  function dispatchSubPaneB(key, paneIdx, times, closes, highs, lows, vols, days, rows) {
  if (key === 'aroon') {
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
    const { pp: pivPP, s1: pivS1, r1: pivR1 } = pivotPointsValues(highs, lows, closes, days)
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
      { const sd=v(stDir,i);if(sd!=null&&sd!==0){cnt++;if(sd===1)bull++;else if(sd===-1)bear++;else neut++;} }
      // Ichimoku
      { const it=v(ichTen,i),ik=v(ichKij,i),isa=v(ichSA,i),isb=v(ichSB,i)
        if(it!=null&&ik!=null&&isa!=null&&isb!=null){const ct=Math.max(isa,isb),cb=Math.min(isa,isb);cnt++;if(c>ct&&it>ik)bull++;else if(c<cb&&it<ik)bear++;else if(c>=cb&&c<=ct)osci++;else neut++;} }
      // SAR
      { const sd=v(sarDir,i);if(sd!=null&&sd!==0){cnt++;if(sd===1)bull++;else if(sd===-1)bear++;else neut++;} }
      // Donchian
      { const du=v(dcU,i-1),dl=v(dcL,i-1)
        if(du!=null&&dl!=null){cnt++;if(c>du)bull++;else if(c<dl)bear++;else osci++;} }
      // Alligator
      { const aj=v(agJ,i),at=v(agT,i),al=v(agL,i)
        if(aj!=null&&at!=null&&al!=null){cnt++;if(al>at&&at>aj)bull++;else if(al<at&&at<aj)bear++;else osci++;} }
      // ZigZag
      { const zd=zzLastDir[i];if(zd!==0){cnt++;if(zd===-1)bull++;else if(zd===1)bear++;else neut++;} }
      // SATS
      { const sd=v(satsDir,i);if(sd!=null&&sd!==0){cnt++;if(sd===1)bull++;else if(sd===-1)bear++;else neut++;} }
      // Pivot
      { const pp=v(pivPP,i),s1=v(pivS1,i),r1=v(pivR1,i)
        if(pp!=null&&r1!=null&&s1!=null){cnt++;if(c>r1)bull++;else if(c<s1)bear++;else if(c>pp)osci++;else neut++;} }
      // VWAPBands
      { const vu=v(vbU,i),vl=v(vbL,i)
        if(vu!=null&&vl!=null){cnt++;if(c>vu)bull++;else if(c<vl)bear++;else osci++;} }
      // MACD（与信号汇总同序：先判零轴上下与柱体反向，避免震荡/中性分支不可达）
      { const md=v(macdDif,i),me=v(macdDea,i),mh=v(macdHist,i)
        if(md!=null&&me!=null&&mh!=null){cnt++;if((md>0&&mh<0)||(md<0&&mh>0))osci++;else if(md>me)bull++;else if(md<me)bear++;else neut++;} }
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
      // TTM（squeeze 是布尔序列，不能走只认有限数值的 v() 过滤）
      { const sq=i<ttmSq.length?ttmSq[i]:null,mo=v(ttmMo,i)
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
    // 直接用与当前 K 线逐一对应的 rows 按索引输出：按日期建 Map 会把同一交易日的多根分钟 K 压成同一个值（最新一根），
    // 分钟线上整日显示成同一水平线并泄漏当日未来值
    const pr = profitRatioSeries(rows || getMergedRawRows(), 50)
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
      const v = pr.ratios[i]
      if (v == null || !Number.isFinite(v)) continue
      prData.push({ time: times[i], value: v * 100 })
    }
    ind.chipProfitLine.setData(prData)
  } else if (key === 'mtfScore') {
    // 多周期共振评分：当前周期 50% + 上一级周期 50%（日K→周线 / 周K→月线），防未来数据
    // rows 与 times 同序，mtfScoreBundle 对有效行的排序结果与之逐一对应，按索引输出
    const mtf = mtfScoreBundle(rows || getMergedRawRows(), activeKlt.value === '101' ? 'weekly' : 'monthly')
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
      const sv = mtf.scores[i]
      if (sv == null || !Number.isFinite(sv)) continue
      mtfData.push({
        time: times[i],
        value: sv,
        color: sv >= 60 ? 'rgba(239,68,68,0.8)' : sv <= 40 ? 'rgba(34,197,94,0.8)' : 'rgba(148,163,184,0.6)',
      })
    }
    ind.mtfHist.setData(mtfData)
  } else if (key === 'orderFlow') {
    // 订单流（TradingView 式双向柱 + CumDelta 线 + 衍生指标）：与主图共用 X 轴的子窗格。
    // 上柱=主动买入量（红），下柱=主动卖出量（绿，取负值向下画围绕零轴），净 Delta 由两柱高度差自然呈现。
    // 窗格纵向分区：双向柱(5%~58%) / CumDelta(62%~72%) / 买压(74%~98%)
    const buckets = getOrderFlowResult()?.buckets || []
    const derived = getOrderFlowDerived ? getOrderFlowDerived() : null
    ind.orderFlowBuy = getChart().addSeries(
      HistogramSeries,
      { title: '买量', base: 0, priceLineVisible: false, lastValueVisible: false, priceFormat: { type: 'price', precision: 0, minMove: 1 } },
      paneIdx,
    )
    ind.orderFlowSell = getChart().addSeries(
      HistogramSeries,
      { title: '卖量', base: 0, priceLineVisible: false, lastValueVisible: false, priceFormat: { type: 'price', precision: 0, minMove: 1 } },
      paneIdx,
    )
    // 双向柱共享窗格默认价格刻度
    ind.orderFlowBuy.priceScale().applyOptions({ scaleMargins: { top: 0.05, bottom: 0.42 } })
    ind.orderFlowSell.priceScale().applyOptions({ scaleMargins: { top: 0.05, bottom: 0.42 } })
    ind.orderFlowCum = getChart().addSeries(
      LineSeries,
      {
        title: 'CumDelta',
        color: '#f59e0b',
        lineWidth: 2,
        priceLineVisible: false,
        lastValueVisible: false,
        priceFormat: { type: 'price', precision: 0, minMove: 1 },
        priceScaleId: 'cum',
      },
      paneIdx,
    )
    ind.orderFlowCum.priceScale().applyOptions({ scaleMargins: { top: 0.62, bottom: 0.28 } })
    // 买压线：滚动窗口主动买占比（0~100%），独立量纲叠加在窗格底部（开关可关）
    if (!derived || derived.bp) {
      ind.orderFlowBp = getChart().addSeries(
        LineSeries,
        {
          title: '买压',
          color: '#38bdf8',
          lineWidth: 1,
          priceLineVisible: false,
          lastValueVisible: false,
          priceFormat: { type: 'price', precision: 0, minMove: 1 },
          priceScaleId: 'bp',
        },
        paneIdx,
      )
      ind.orderFlowBp.priceScale().applyOptions({ scaleMargins: { top: 0.74, bottom: 0.02 } })
    }
    const buyData = []
    const sellData = []
    const cumData = []
    const bpData = []
    const markers = []
    for (const b of buckets) {
      if (b.time == null) continue
      // 全零 bar 跳过避免占位
      if (b.buyVol > 0) buyData.push({ time: b.time, value: b.buyVol, color: CLR_RISE })
      if (b.sellVol > 0) sellData.push({ time: b.time, value: -b.sellVol, color: CLR_FALL })
      cumData.push({ time: b.time, value: b.cumDelta })
      if (b.buyPressure != null && Number.isFinite(b.buyPressure)) bpData.push({ time: b.time, value: b.buyPressure })
      // 大单脉冲：圆点标记（红=大买单脉冲 零轴上方，绿=大卖单脉冲 零轴下方）
      if ((!derived || derived.burst) && b.burst === 1) markers.push({ time: b.time, position: 'aboveBar', shape: 'circle', color: CLR_RISE, text: '脉冲' })
      else if ((!derived || derived.burst) && b.burst === -1) markers.push({ time: b.time, position: 'belowBar', shape: 'circle', color: CLR_FALL, text: '脉冲' })
      // 吸收探测：箭头标记（琥珀↑=卖压被承接吸收（看涨），紫↓=买盘被抛压吸收（看跌）），文字带强度百分比
      if ((!derived || derived.absorption) && b.absorption === 1) markers.push({ time: b.time, position: 'belowBar', shape: 'arrowUp', color: '#f59e0b', text: `吸收${b.absorptionStrength != null ? b.absorptionStrength + '%' : ''}` })
      else if ((!derived || derived.absorption) && b.absorption === -1) markers.push({ time: b.time, position: 'aboveBar', shape: 'arrowDown', color: '#a855f7', text: `吸收${b.absorptionStrength != null ? b.absorptionStrength + '%' : ''}` })
      // 买卖失衡（对角3:1）：方块标记（红=买失衡，绿=卖失衡）
      if ((!derived || derived.imbalance) && b.imbalance === 1) markers.push({ time: b.time, position: 'aboveBar', shape: 'square', color: CLR_RISE, text: '失衡' })
      else if ((!derived || derived.imbalance) && b.imbalance === -1) markers.push({ time: b.time, position: 'belowBar', shape: 'square', color: CLR_FALL, text: '失衡' })
      // Delta 背离：粉↓=顶背离（价新高但窗口内净卖），青↑=底背离（价新低但窗口内净买）
      if ((!derived || derived.divergence) && b.divergence === -1) markers.push({ time: b.time, position: 'aboveBar', shape: 'arrowDown', color: '#ec4899', text: '顶背' })
      else if ((!derived || derived.divergence) && b.divergence === 1) markers.push({ time: b.time, position: 'belowBar', shape: 'arrowUp', color: '#22d3ee', text: '底背' })
    }
    ind.orderFlowBuy.setData(buyData)
    ind.orderFlowSell.setData(sellData)
    ind.orderFlowCum.setData(cumData)
    if (ind.orderFlowBp) ind.orderFlowBp.setData(bpData)
    if (markers.length) createSeriesMarkers(ind.orderFlowCum, markers)
  } else if (key === 'turnover') {
    const turn = turnoverValues(rows || getMergedRawRows())
    ind.turnoverLine = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#0ea5e9', lineWidth: 2, title: '换手%', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    ind.turnoverLine.setData(toLineData(times, turn))
  } else if (key === 'bollStats') {
    const { pctB, bandwidth } = bollingerStatsValues(closes, 20, 2)
    ind.bollPctB = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#f59e0b', title: '%B', priceScaleId: 'pctb', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    ind.bollBandwidth = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#6366f1', title: '带宽', priceScaleId: 'bw', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    ind.bollPctB.setData(toLineData(times, pctB))
    ind.bollBandwidth.setData(toLineData(times, bandwidth))
  } else if (key === 'natr') {
    const natr = natrValues(highs, lows, closes, 14)
    ind.natrLine = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#f97316', lineWidth: 2, title: 'NATR', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    ind.natrLine.setData(toLineData(times, natr))
  } else if (key === 'fisher') {
    const { fisher, trigger } = fisherValues(highs, lows, 10)
    ind.fisherLine = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#22c55e', lineWidth: 2, title: 'Fisher', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    ind.fisherTrigger = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#ef4444', title: 'Trigger', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    ind.fisherLine.setData(toLineData(times, fisher))
    ind.fisherTrigger.setData(toLineData(times, trigger))
  } else if (key === 'waveTrend') {
    const { wt1, wt2 } = waveTrendValues(highs, lows, closes, 10, 21, 4)
    ind.waveTrend1 = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#22c55e', lineWidth: 2, title: 'WT1', priceFormat: { type: 'price', precision: 1, minMove: 0.1 } },
      paneIdx,
    )
    ind.waveTrend2 = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#ef4444', title: 'WT2', priceFormat: { type: 'price', precision: 1, minMove: 0.1 } },
      paneIdx,
    )
    ind.waveTrend1.setData(toLineData(times, wt1))
    ind.waveTrend2.setData(toLineData(times, wt2))
    for (const lv of [
      { price: 60, title: 'OB2', color: '#ef4444' },
      { price: 53, title: 'OB1', color: '#f97316' },
      { price: -53, title: 'OS1', color: '#22c55e' },
      { price: -60, title: 'OS2', color: '#16a34a' },
    ]) {
      ind.waveTrend1.createPriceLine({
        price: lv.price,
        color: lv.color,
        lineWidth: 1,
        lineStyle: LineStyle.Dashed,
        axisLabelVisible: true,
        title: lv.title,
      })
    }
  } else if (key === 'vixFix') {
    const { wvf, upper, alert } = williamsVixFixValues(lows, closes)
    ind.vixFixHist = getChart().addSeries(
      HistogramSeries,
      { priceLineVisible: false, lastValueVisible: false, title: 'WVF', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    ind.vixFixUpper = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#f97316', title: 'WVF上轨', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
      paneIdx,
    )
    const hist = []
    for (let i = 0; i < times.length; i++) {
      if (wvf[i] == null || !Number.isFinite(wvf[i])) continue
      hist.push({
        time: times[i],
        value: wvf[i],
        color: alert[i] ? '#ef4444' : 'rgba(148,163,184,0.55)',
      })
    }
    ind.vixFixHist.setData(hist)
    ind.vixFixUpper.setData(toLineData(times, upper))
  } else if (key === 'qqe') {
    const { qqe, trail } = qqeValues(closes, 14, 5, 4.236)
    ind.qqeLine = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#22c55e', lineWidth: 2, title: 'QQE', priceFormat: { type: 'price', precision: 1, minMove: 0.1 } },
      paneIdx,
    )
    ind.qqeTrail = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#ef4444', title: 'QQE trail', priceFormat: { type: 'price', precision: 1, minMove: 0.1 } },
      paneIdx,
    )
    ind.qqeLine.setData(toLineData(times, qqe))
    ind.qqeTrail.setData(toLineData(times, trail))
    ind.qqeLine.createPriceLine({
      price: 50,
      color: '#94a3b8',
      lineWidth: 1,
      lineStyle: LineStyle.Dashed,
      axisLabelVisible: true,
      title: '50',
    })
  } else if (key === 'funding') {
    const series = alignStepSeries(times, fundingPoints?.value || [])
    ind.fundingLine = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#a855f7', lineWidth: 2, title: '费率%', priceFormat: { type: 'price', precision: 4, minMove: 0.0001 } },
      paneIdx,
    )
    ind.fundingLine.setData(toLineData(times, series))
  } else if (key === 'openInterest') {
    const series = alignStepSeries(times, oiPoints?.value || [])
    ind.openInterestLine = getChart().addSeries(
      LineSeries,
      { ...subLineOpts, color: '#14b8a6', lineWidth: 2, title: '持仓量', priceFormat: { type: 'price', precision: 0, minMove: 1 } },
      paneIdx,
    )
    ind.openInterestLine.setData(toLineData(times, series))
  }
  }
  return dispatchSubPaneB
}
