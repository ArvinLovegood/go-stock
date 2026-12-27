import { ref, watch } from 'vue'
import { createChart, CandlestickSeries, HistogramSeries, LineSeries, ColorType, createSeriesMarkers, LineStyle } from 'lightweight-charts'
import { emaFinite, trixValues, emaLeadingNull } from '../kline/calc'
import { priceDecimalsFor } from '../kline/format'
import { createFvgZonePrimitive, computeLatestFVGZones } from '../kline/fvgZonePrimitive'
import { GetOKXCandleList } from '../../../wailsjs/go/main/TradeService'
import { GetSignalRecordPage } from '../../../wailsjs/go/main/MonitorService'

export const BAR_LEVELS = ['1m', '3m', '5m', '15m', '30m', '1H', '2H', '4H', '6H', '12H', '1D', '1W', '1M']
const MON_KLT_TO_BAR = { '1': '1m', '5': '5m', '15': '15m', '30': '30m', '60': '1H', '101': '1D', '102': '1W' }
export function monKltToBar(klt) {
  return MON_KLT_TO_BAR[String(klt || '')] || '15m'
}

export function useOkxPanelChart({
  chartRef,
  selectedInst,
  tickSz,
  lastPrice,
  posTpslMap,
  upColor,
  downColor,
  upVolColor,
  downVolColor,
  getDarkTheme,
  getMonKlt,
}) {
// ===== K 线图（lightweight-charts，全部周期级别） =====
/** K 线周期默认跟随本环境监控周期；用户手动切换后以手动为准（不再被监控周期变化顶掉） */
let klineBarManual = false
const klineBar = ref(monKltToBar(getMonKlt()))
watch(() => getMonKlt(), (k) => {
  if (klineBarManual) return
  const b = monKltToBar(k)
  if (klineBar.value !== b) {
    klineBar.value = b
    loadCandles()
  }
})
const klineLoading = ref(false)
let chart: any = null
let candleSeries: any = null
let volumeSeries: any = null
/** 主图价格刻度当前小数位：小价格合约（<1）动态升到 6 位，避免刻度被 2 位精度舍入 */
let okxPriceDecimals = 0

/** 按最新收盘价同步主图价格刻度精度（minMove 与 precision 一致） */
function syncOkxPricePrecision(bars: any[]) {
  if (!candleSeries || !bars?.length) return
  const d = priceDecimalsFor(bars[bars.length - 1].close)
  if (d === okxPriceDecimals) return
  okxPriceDecimals = d
  candleSeries.applyOptions({
    priceFormat: { type: 'price', precision: d, minMove: Math.pow(10, -d) },
  })
}
let resizeObserver: any = null
let chartTimer: any = null

// ===== 主图 EMA 叠加 + TRIX(15) 子图 =====
const showEMA = ref(true)
const showTRIX = ref(true)
const EMA_LEVELS = [
  { p: 7, color: '#f59e0b' },
  { p: 25, color: '#3b82f6' },
  { p: 99, color: '#a855f7' },
]
let emaSeries: any[] = []
let trixLine: any = null
let trixSignal: any = null
/** 主图最新 FVG（未回补失衡缺口）区域叠加层 */
let fvgPrimitive: any = null

/** 重算未回补的最新 FVG 区域并刷新叠加层（看涨/看跌各取最新 1 个） */
function refreshFvgZones() {
  if (!fvgPrimitive) return
  const zones = computeLatestFVGZones(candleCache, 1).map((z: any) => ({
    ...z,
    color: z.bull ? upColor.value : downColor.value,
  }))
  fvgPrimitive.setData({
    zones,
    lastTime: candleCache.length ? candleCache[candleCache.length - 1].time : 0,
  })
  fvgPrimitive.requestRedraw()
}
let lastTimes: number[] = []
let lastCloses: number[] = []
// 本地 K 线缓存（升序）：轮询只拉最近一小段，与缓存合并后增量更新，不再每 30s 全量 setData+fitContent
let candleCache: any[] = []
let volumeCache: any[] = []
let candleKey = ''
/** 增量更新路径单次最多回放的尾部根数上限（超过则退回全量 setData） */
const MAX_TAIL_UPDATE_BARS = 10

// ===== K 线上的买卖点标注（信号流水，来源=加密监控池） =====
/** OKX K 线周期 → 监控周期（东财 klt 码）；信号按周期生成，标注只取与当前 K 线同周期的买卖点 */
const BAR_TO_KLT: Record<string, string> = { '1m': '1', '5m': '5', '15m': '15', '30m': '30', '1H': '60', '1D': '101', '1W': '102' }
/** 历史买卖点标注句柄（createSeriesMarkers 绑定在 candleSeries 上，图表随组件存活） */
let signalMarkersApi: any = null
/** 最新买卖点水平价线句柄 */
let lastSignalLine: any = null
/** 最新买卖点（水平线标题里的收益率随最新价刷新） */
const lastSignal = ref<{ price: number; kind: string } | null>(null)

/** 价格显示小数位：按合约 tickSz 自适应（与标题行最新价一致） */
function priceDigits(): number {
  const t = Number(tickSz.value) || 0
  if (t > 0 && t < 1) return Math.max(0, Math.min(6, Math.round(-Math.log10(t))))
  return 2
}

/** 最新买卖点水平线标题：方向 + 信号价 + 按最新价计算的方向收益率（买=开多涨赚 / 卖=开空跌赚，与收益统计口径一致） */
function signalLineTitle(): string {
  const s = lastSignal.value
  if (!s) return ''
  const last = lastPrice.value
  const p = s.price
  let rate = 0
  if (last > 0 && p > 0) rate = s.kind === 'buy' ? (last - p) / p : (p - last) / p
  return `${s.kind === 'buy' ? '买' : '卖'} ${p.toFixed(priceDigits())} ${rate >= 0 ? '+' : ''}${(rate * 100).toFixed(2)}%`
}

/**
 * 加载当前品种的买卖点：历史信号打 K 线标注（买=红上箭头 / 卖=绿下箭头，只渲染落在已加载 K 线内的），
 * 最新一条画水平虚线价线，标题随行情轮询刷新收益率；随 loadCandles（品种/周期切换 + 定时轮询）重查。
 */
async function loadSignalMarks() {
  if (!candleSeries || !selectedInst.value) return
  const klt = BAR_TO_KLT[klineBar.value]
  try {
    const res = await GetSignalRecordPage({
      keyword: selectedInst.value, startTime: 0, endTime: 0,
      page: 1, pageSize: 200, source: 'crypto',
    })
    const list: any[] = res && Array.isArray(res.list) ? res.list : []
    if (!candleSeries) return // 卸载竞态：等待期间图表已销毁
    // 同一信号两池都命中只存一条（唯一索引），无需去重；API 按 bar_time 倒序，hits[0] 即最新
    const hits = list.filter((r) => r.family === 'buysell' && r.price && String(r.klt) === klt)
    const markers = hits.slice(0, 100).reverse().map((r) => ({
      time: Number(r.time),
      position: r.kind === 'buy' ? 'belowBar' : 'aboveBar',
      color: r.kind === 'buy' ? upColor.value : downColor.value,
      shape: r.kind === 'buy' ? 'arrowUp' : 'arrowDown',
      text: r.kind === 'buy' ? '买' : '卖',
    }))
    if (!signalMarkersApi) signalMarkersApi = createSeriesMarkers(candleSeries, markers)
    else signalMarkersApi.setMarkers(markers)
    const latest = hits[0]
    if (lastSignalLine) {
      candleSeries.removePriceLine(lastSignalLine)
      lastSignalLine = null
    }
    lastSignal.value = latest && Number(latest.price) > 0 ? { price: Number(latest.price), kind: latest.kind } : null
    if (lastSignal.value) {
      lastSignalLine = candleSeries.createPriceLine({
        price: lastSignal.value.price,
        color: lastSignal.value.kind === 'buy' ? upColor.value : downColor.value,
        lineWidth: 1,
        lineStyle: LineStyle.Dashed,
        axisLabelVisible: true,
        title: signalLineTitle(),
      })
    }
  } catch (e) {
    console.error('loadSignalMarks error:', e)
  }
}

// 最新价变动 → 刷新水平线标题里的收益率
watch(() => lastPrice.value, () => {
  if (lastSignalLine && lastSignal.value) lastSignalLine.applyOptions({ title: signalLineTitle() })
})

// ===== K 线上的止盈止损线（监控口径，与持仓表同数据源 posTpslMap，随持仓轮询刷新） =====
let tpslLines: any[] = []

/** 画当前品种持仓的止盈/止损/移动止盈虚线（估算触发价），无持仓或未开启时清空 */
function drawTpslLines() {
  if (!candleSeries) return
  tpslLines.forEach((l) => { try { candleSeries.removePriceLine(l) } catch (e) { /* 图表已销毁 */ } })
  tpslLines = []
  const views = [...posTpslMap.value.values()].filter((v: any) => v.instId === selectedInst.value)
  for (const v of views) {
    // 同合约双向持仓时各画各的，标题带方向区分
    const side = v.posSide === 'long' ? '(多)' : v.posSide === 'short' ? '(空)' : ''
    if (v.hasTp && Number(v.tpPx) > 0) {
      tpslLines.push(candleSeries.createPriceLine({
        price: Number(v.tpPx), color: upColor.value, lineWidth: 1, lineStyle: LineStyle.Dashed,
        axisLabelVisible: true, title: `止盈${side} ${v.tpLine >= 0 ? '+' : ''}${Number(v.tpLine).toFixed(1)}%`,
      }))
    }
    if (v.hasSl && Number(v.slPx) > 0) {
      tpslLines.push(candleSeries.createPriceLine({
        price: Number(v.slPx), color: downColor.value, lineWidth: 1, lineStyle: LineStyle.Dashed,
        axisLabelVisible: true, title: `止损${side} ${Number(v.slLine).toFixed(1)}%`,
      }))
    }
    if (v.trailArmed && Number(v.trailPx) > 0) {
      tpslLines.push(candleSeries.createPriceLine({
        price: Number(v.trailPx), color: '#f59e0b', lineWidth: 1, lineStyle: LineStyle.Dashed,
        axisLabelVisible: true, title: `移动止盈${side} +${Number(v.trailLine).toFixed(1)}%`,
      }))
    }
  }
}

// 持仓 TPSL 视图刷新（每轮 loadPositions）→ 重画线；品种切换时由 loadCandles 兜底重画
watch(posTpslMap, drawTpslLines)

function applyColorMode() {
  if (candleSeries) {
    candleSeries.applyOptions({ upColor: upColor.value, downColor: downColor.value, wickUpColor: upColor.value, wickDownColor: downColor.value })
    if (volumeSeries && volumeCache.length && volumeCache.length === candleCache.length) {
      volumeCache = volumeCache.map((v: any, i: number) => ({
        ...v,
        color: candleCache[i] && candleCache[i].close >= candleCache[i].open ? upVolColor.value : downVolColor.value,
      }))
      volumeSeries.setData(volumeCache)
    }
  }
  refreshFvgZones()
  loadSignalMarks()
  drawTpslLines()
}

function toLine(times: number[], vals: any[]): any[] {
  const out: any[] = []
  for (let i = 0; i < vals.length && i < times.length; i++) {
    const v = vals[i]
    if (v == null || !Number.isFinite(Number(v))) continue
    out.push({ time: times[i], value: Number(v) })
  }
  return out
}

function ensureEmaSeries() {
  if (!chart || emaSeries.length) return
  emaSeries = EMA_LEVELS.map((c) =>
    chart.addSeries(LineSeries, {
      color: c.color,
      lineWidth: 1,
      title: `EMA${c.p}`,
      lastValueVisible: false,
      priceLineVisible: false,
      crosshairMarkerVisible: false,
    }, 0),
  )
}

function removeEmaSeries() {
  if (!chart) return
  emaSeries.forEach((s) => chart.removeSeries(s))
  emaSeries = []
}

function ensureTrixSeries() {
  if (!chart || trixLine) return
  chart.panes()[0]?.setStretchFactor(3)
  const pf = { type: 'price', precision: 2, minMove: 0.01 }
  trixLine = chart.addSeries(LineSeries, {
    color: '#3b82f6', lineWidth: 2, title: 'TRIX',
    lastValueVisible: false, priceLineVisible: false, priceFormat: pf,
  }, 1)
  trixSignal = chart.addSeries(LineSeries, {
    color: '#ef4444', lineWidth: 1, title: 'Signal',
    lastValueVisible: false, priceLineVisible: false, priceFormat: pf,
  }, 1)
  chart.panes()[1]?.setStretchFactor(1)
}

function removeTrixSeries() {
  if (!chart) return
  if (trixLine) { chart.removeSeries(trixLine); trixLine = null }
  if (trixSignal) { chart.removeSeries(trixSignal); trixSignal = null }
  while (chart.panes().length > 1) chart.removePane(chart.panes().length - 1)
  chart.panes()[0]?.setStretchFactor(1)
}

function applyIndicators() {
  if (!chart || !candleSeries || !lastCloses.length) return
  if (showEMA.value) {
    ensureEmaSeries()
    EMA_LEVELS.forEach((c, i) => {
      emaSeries[i]?.setData(toLine(lastTimes, emaFinite(lastCloses, c.p)))
    })
  }
  if (showTRIX.value) {
    ensureTrixSeries()
    const trix = trixValues(lastCloses, 15)
    trixLine?.setData(toLine(lastTimes, trix))
    trixSignal?.setData(toLine(lastTimes, emaLeadingNull(trix, 9)))
  }
}

function onToggleEMA() {
  showEMA.value = !showEMA.value
  if (!showEMA.value) removeEmaSeries()
  else applyIndicators()
}

function onToggleTRIX() {
  showTRIX.value = !showTRIX.value
  if (!showTRIX.value) removeTrixSeries()
  else applyIndicators()
}

function chartColors() {
  const dark = getDarkTheme()
  return {
    text: dark ? '#9ca3af' : '#666666',
    grid: dark ? 'rgba(255,255,255,0.06)' : 'rgba(0,0,0,0.06)',
    bg: dark ? '#101014' : '#ffffff',
  }
}

function initChart() {
  if (!chartRef.value || chart) return
  const c = chartColors()
  chart = createChart(chartRef.value, {
    height: 320,
    autoSize: true,
    layout: { background: { type: ColorType.Solid, color: c.bg }, textColor: c.text, fontSize: 11 },
    grid: { vertLines: { color: c.grid }, horzLines: { color: c.grid } },
    rightPriceScale: { borderColor: c.grid },
    timeScale: { borderColor: c.grid, timeVisible: true, secondsVisible: false, rightOffset: 8 },
    crosshair: { mode: 0 },
  })
  candleSeries = chart.addSeries(CandlestickSeries, {
    upColor: upColor.value,
    downColor: downColor.value,
    borderVisible: false,
    wickUpColor: upColor.value,
    wickDownColor: downColor.value,
  })
  volumeSeries = chart.addSeries(HistogramSeries, {
    priceFormat: { type: 'volume' },
    priceScaleId: 'vol',
    lastValueVisible: false,
    priceLineVisible: false,
  })
  chart.priceScale('vol').applyOptions({ scaleMargins: { top: 0.82, bottom: 0 } })
  fvgPrimitive = createFvgZonePrimitive(candleSeries)
  loadCandles()
}

async function loadCandles() {
  if (!selectedInst.value || !candleSeries) return
  // 买卖点标注/最新水平线与 K 线同源刷新（品种/周期切换 + 定时轮询），不阻塞 K 线加载
  loadSignalMarks()
  // 止盈止损线随品种切换重画（旧品种的线必须清掉），数据更新由 posTpslMap watch 驱动
  drawTpslLines()
  // 品种/周期变化时重置缓存走全量；同品种同周期的轮询走增量
  const key = `${selectedInst.value}|${klineBar.value}`
  const fullLoad = key !== candleKey
  if (fullLoad) {
    candleKey = key
    candleCache = []
    volumeCache = []
  }
  klineLoading.value = fullLoad || !candleCache.length
  try {
    // 首次/切换品种拉 200 根建仓；轮询只拉最近 30 根（最后一根在变动 + 可能新收线），请求体积约为原来的 15%
    const limit = candleCache.length ? 30 : 200
    const list = await GetOKXCandleList(selectedInst.value, klineBar.value, limit)
    const bars = []
    const vols = []
    for (const c of list || []) {
      if (!c.ts || c.ts <= 0) continue
      const time = Math.floor(c.ts / 1000)
      bars.push({ time, open: c.open, high: c.high, low: c.low, close: c.close })
      vols.push({
        time,
        value: c.volCcy > 0 ? c.volCcy : c.vol,
        color: c.close >= c.open ? upVolColor.value : downVolColor.value,
      })
    }
    bars.sort((a: any, b: any) => a.time - b.time)
    if (!bars.length) return
    if (!candleCache.length) {
      candleCache = bars
      volumeCache = vols
      syncOkxPricePrecision(candleCache)
      candleSeries.setData(bars)
      volumeSeries.setData(vols)
      // 默认视图：展示最近 ~120 根，右侧留 8 根空白不贴边（EMA99 预热线也在窗口内）；用户可自由缩放平移
      chart?.timeScale().setVisibleLogicalRange({ from: Math.max(0, bars.length - 120), to: bars.length - 1 + 8 })
      lastTimes = bars.map((b: any) => b.time)
      lastCloses = bars.map((b: any) => b.close)
      applyIndicators()
      refreshFvgZones()
      return
    }
    // 合并进缓存，返回值：'none'=无变化跳过重绘；'tail'=只更新/追加了尾部（可增量）；'full'=结构变化需全量
    const prevLen = candleCache.length
    const res = mergeCandles(bars, vols)
    if (res === 'none') return
    lastTimes = candleCache.map((b) => b.time)
    lastCloses = candleCache.map((b) => b.close)
    syncOkxPricePrecision(candleCache)
    if (res === 'tail') {
      // series.update() 只允许改末根或追加，回放必须从「合并前的最后一根」开始
      //（覆盖：进行中末根变动 + 其后新收线追加），不打断用户缩放/平移，也不触发 fitContent
      const fromIdx = Math.max(0, prevLen - 1)
      const count = candleCache.length - fromIdx
      if (count <= MAX_TAIL_UPDATE_BARS) {
        for (let i = fromIdx; i < candleCache.length; i++) {
          candleSeries.update(candleCache[i])
          volumeSeries.update(volumeCache[i])
        }
        updateIndicatorTails(fromIdx)
        refreshFvgZones()
        return
      }
    }
    candleSeries.setData(candleCache)
    volumeSeries.setData(volumeCache)
    applyIndicators()
    refreshFvgZones()
  } catch (e) {
    console.error('loadCandles error:', e)
  } finally {
    klineLoading.value = false
  }
}

/**
 * 把轮询取回的最近一段 K 线合并进本地缓存（缓存与新数据均按时间升序）。
 * 返回：
 * - 'none'：新数据与缓存尾部完全一致（盘面无变化），无需重绘；
 * - 'tail'：只更新了已存在的最后一根（进行中的 bar）或在其后追加了新收线 bar，可安全走 series.update()；
 * - 'full'：出现中间历史被改写/时间交叉等结构变化，需整体 setData。
 */
function mergeCandles(bars: any[], vols: any[]): 'none' | 'tail' | 'full' {
  const lastT = candleCache[candleCache.length - 1].time
  const firstT = bars[0].time
  if (firstT > lastT) {
    // 无重叠（如应用长时间挂起后恢复，轮询窗口整体前移）：追加进缓存后走全量重绘，避免缓存冻结
    candleCache.push(...bars)
    volumeCache.push(...vols)
    return 'full'
  }
  let changed = false
  let tailOnly = true
  let j = 0
  // 对齐：跳过缓存中新窗口之前的部分，从重叠区开始逐根比对
  let i = 0
  while (i < candleCache.length && candleCache[i].time < firstT) i++
  while (j < bars.length) {
    const nb = bars[j]
    const nv = vols[j]
    if (i >= candleCache.length) {
      candleCache.push(nb)
      volumeCache.push(nv)
      changed = true
      i++
      j++
      continue
    }
    const ob = candleCache[i]
    if (ob.time === nb.time) {
      const changedVol = volumeCache[i].value !== nv.value
      if (ob.open !== nb.open || ob.high !== nb.high || ob.low !== nb.low || ob.close !== nb.close || changedVol) {
        candleCache[i] = nb
        volumeCache[i] = nv
        changed = true
        // 改写的是历史中间根（非末根）时不能走增量 update()（lightweight-charts 只允许动末根/追加）
        if (i < candleCache.length - 1) tailOnly = false
      }
      i++
      j++
      continue
    }
    // 时间交叉（缓存该位置的时间与新数据不一致）→ 数据结构异常，保守全量
    return 'full'
  }
  if (!changed) return 'none'
  return tailOnly ? 'tail' : 'full'
}

/** 增量更新 EMA/TRIX 折线：只回放 fromIdx 起的点位（指标全量重算，但只 update 变动尾部） */
function updateIndicatorTails(fromIdx: number) {
  if (!chart) return
  if (showEMA.value) {
    ensureEmaSeries()
    EMA_LEVELS.forEach((c, i) => {
      const vals = emaFinite(lastCloses, c.p)
      for (let j = fromIdx; j < vals.length && j < lastTimes.length; j++) {
        const v = vals[j]
        if (v == null || !Number.isFinite(Number(v))) continue
        emaSeries[i]?.update({ time: lastTimes[j], value: Number(v) })
      }
    })
  }
  if (showTRIX.value) {
    ensureTrixSeries()
    const trix = trixValues(lastCloses, 15)
    const sig = emaLeadingNull(trix, 9)
    for (let j = fromIdx; j < trix.length && j < lastTimes.length; j++) {
      if (Number.isFinite(Number(trix[j]))) trixLine?.update({ time: lastTimes[j], value: Number(trix[j]) })
      if (Number.isFinite(Number(sig[j]))) trixSignal?.update({ time: lastTimes[j], value: Number(sig[j]) })
    }
  }
}

/** 把 WS 推送的进行中/新收线 K 线合并进本地缓存并增量更新图表 */
function applyOKXCandlePush(c: any) {
  if (!candleSeries || !c || !(c.ts > 0) || !candleCache.length) return
  const time = Math.floor(c.ts / 1000)
  const lastT = candleCache[candleCache.length - 1].time
  if (time < lastT) return
  const bar = { time, open: c.open, high: c.high, low: c.low, close: c.close }
  const vol = {
    time,
    value: c.volCcy > 0 ? c.volCcy : c.vol,
    color: c.close >= c.open ? upVolColor.value : downVolColor.value,
  }
  const prevLen = candleCache.length
  const res = mergeCandles([bar], [vol])
  if (res === 'none') return
  lastTimes = candleCache.map((b: any) => b.time)
  lastCloses = candleCache.map((b: any) => b.close)
  syncOkxPricePrecision(candleCache)
  if (res === 'tail') {
    const fromIdx = Math.max(0, prevLen - 1)
    const count = candleCache.length - fromIdx
    if (count <= MAX_TAIL_UPDATE_BARS) {
      for (let i = fromIdx; i < candleCache.length; i++) {
        candleSeries.update(candleCache[i])
        volumeSeries.update(volumeCache[i])
      }
      updateIndicatorTails(fromIdx)
      refreshFvgZones()
      return
    }
  }
  candleSeries.setData(candleCache)
  volumeSeries.setData(volumeCache)
  applyIndicators()
  refreshFvgZones()
}

function onBarChange(b: string) {
  if (klineBar.value === b) return
  klineBarManual = true // 手动选择后不再跟随监控周期
  klineBar.value = b
  loadCandles()
}


  function destroyChart() {
    if (resizeObserver) {
      resizeObserver.disconnect()
      resizeObserver = null
    }
    if (chart) {
      emaSeries = []
      trixLine = null
      trixSignal = null
      signalMarkersApi = null
      lastSignalLine = null
      lastSignal.value = null
      tpslLines = []
      fvgPrimitive = null
      chart.remove()
      chart = null
      candleSeries = null
      volumeSeries = null
    }
  }

  return {
    BAR_LEVELS,
    klineBar,
    klineLoading,
    showEMA,
    showTRIX,
    initChart,
    loadCandles,
    applyOKXCandlePush,
    onBarChange,
    onToggleEMA,
    onToggleTRIX,
    applyColorMode,
    destroyChart,
  }
}
