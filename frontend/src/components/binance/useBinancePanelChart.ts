import { computed, ref } from 'vue'
import { createChart, CandlestickSeries, HistogramSeries, LineSeries, ColorType } from 'lightweight-charts'
import { emaFinite } from '../kline/calc'
import { priceDecimalsFor } from '../kline/format'
import { createFvgZonePrimitive, computeLatestFVGZones } from '../kline/fvgZonePrimitive'
import { GetBinanceCandleListEnv } from '../../../wailsjs/go/main/TradeService'

export function useBinancePanelChart({
  chartRef,
  selectedSymbol,
  upColorMode,
  upColor,
  downColor,
  getSimulated,
  getDarkTheme,
}: {
  chartRef: { value: HTMLElement | null }
  selectedSymbol: { value: string }
  upColorMode: { value: boolean }
  upColor: { value: string }
  downColor: { value: string }
  getSimulated: () => boolean
  getDarkTheme: () => boolean
}) {
const BAR_LEVELS = ['1m', '3m', '5m', '15m', '30m', '1H', '2H', '4H', '6H', '12H', '1D', '1W', '1M']
const klineBar = ref('15m')
const klineLoading = ref(false)
let chart: any = null
let candleSeries: any = null
let volumeSeries: any = null
const showEMA = ref(true)
const EMA_LEVELS = [
  { p: 7, color: '#f59e0b' },
  { p: 25, color: '#3b82f6' },
  { p: 99, color: '#a855f7' },
]
let emaSeries: any[] = []
/** 主图最新 FVG（未回补失衡缺口）区域叠加层 */
let fvgPrimitive: any = null
let lastTimes: number[] = []
let lastCloses: number[] = []
// 本地 K 线缓存（升序）：轮询只拉最近一小段，与缓存合并后增量更新，不再每轮全量 setData
let candleCache: any[] = []
let volumeCache: any[] = []
let candleKey = ''
/** 增量更新路径单次最多回放的尾部根数上限（超过则退回全量 setData） */
const MAX_TAIL_UPDATE_BARS = 10
/** 主图价格刻度当前小数位：小价格合约（<1）动态升到 6 位，避免刻度被 2 位精度舍入 */
let chartPriceDecimals = 0
const upVolColor = computed(() => (upColorMode.value ? 'rgba(208,48,80,0.45)' : 'rgba(24,160,88,0.45)'))
const downVolColor = computed(() => (upColorMode.value ? 'rgba(24,160,88,0.45)' : 'rgba(208,48,80,0.45)'))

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

/** 按最新收盘价同步主图价格刻度精度（minMove 与 precision 一致） */
function syncChartPricePrecision(bars: any[]) {
  if (!candleSeries || !bars?.length) return
  const d = priceDecimalsFor(bars[bars.length - 1].close)
  if (d === chartPriceDecimals) return
  chartPriceDecimals = d
  candleSeries.applyOptions({
    priceFormat: { type: 'price', precision: d, minMove: Math.pow(10, -d) },
  })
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
    height: 300,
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

/** 涨跌色习惯切换后重绘图表着色（蜡烛框色在 series options，成交量颜色在数据点里） */
function applyChartColors() {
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

function applyIndicators() {
  if (!chart || !candleSeries || !lastCloses.length) return
  if (showEMA.value) {
    ensureEmaSeries()
    EMA_LEVELS.forEach((c, i) => {
      emaSeries[i]?.setData(toLine(lastTimes, emaFinite(lastCloses, c.p)))
    })
  }
}

function onToggleEMA() {
  showEMA.value = !showEMA.value
  if (!showEMA.value) removeEmaSeries()
  else applyIndicators()
}

async function loadCandles() {
  if (!selectedSymbol.value || !candleSeries) return
  // 品种/周期变化时重置缓存走全量；同品种同周期的轮询走增量
  const key = `${selectedSymbol.value}|${klineBar.value}`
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
    const list = await GetBinanceCandleListEnv(getSimulated(), selectedSymbol.value, klineBar.value, limit)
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
      syncChartPricePrecision(candleCache)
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
    syncChartPricePrecision(candleCache)
    if (res === 'tail') {
      // series.update() 只允许改末根或追加，回放必须从「合并前的最后一根」开始
      //（覆盖：进行中末根变动 + 其后新收线追加），不打断用户缩放/平移
      const fromIdx = Math.max(0, prevLen - 1)
      const count = candleCache.length - fromIdx
      if (count <= MAX_TAIL_UPDATE_BARS) {
        for (let i = fromIdx; i < candleCache.length; i++) {
          candleSeries.update(candleCache[i])
          volumeSeries.update(volumeCache[i])
        }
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

/** 把轮询取回的最近一段 K 线合并进本地缓存（缓存与新数据均按时间升序）。
 * 返回 'none'=无变化 / 'tail'=只动末根或追加（可增量） / 'full'=结构变化需全量重绘 */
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

function onBarChange(b: string) {
  if (klineBar.value === b) return
  klineBar.value = b
  loadCandles()
}

function destroyChart() {
  if (!chart) return
  emaSeries = []
  fvgPrimitive = null
  chart.remove()
  chart = null
  candleSeries = null
  volumeSeries = null
}

return {
  BAR_LEVELS,
  klineBar,
  klineLoading,
  showEMA,
  initChart,
  loadCandles,
  onBarChange,
  onToggleEMA,
  applyChartColors,
  destroyChart,
}
}
