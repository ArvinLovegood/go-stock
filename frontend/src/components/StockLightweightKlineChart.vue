<script setup>
import { GetStockEastMoneyKLine, GetStockEastMoneyKLinePage, GetStockKLineWithFallback, GetStockKLinePageWithFallback, GetFollowList } from '../../wailsjs/go/main/StockService'
import {
  CandlestickSeries,
  createChart,
  createSeriesMarkers,
  HistogramSeries,
  LineSeries,
  LineStyle,
  MismatchDirection,
} from 'lightweight-charts'
import { NButton, NFlex, NInput, NInputNumber, NModal, NText, useMessage } from 'naive-ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { bbiValues, limitPriceLines, limitBandEvidence, smcValues } from './kline/calc'
import { makeToggle } from './kline/indicators/toggle'
import KlineIndicatorSidebar from './kline/KlineIndicatorSidebar.vue'
import KlineSignalSummary from './kline/KlineSignalSummary.vue'
import KlineOrderFlowBar from './kline/KlineOrderFlowBar.vue'
import KlineOrderFlowHeatmap from './kline/KlineOrderFlowHeatmap.vue'
import KlineAiDrawer from './kline/KlineAiDrawer.vue'
import KlineToolbar from './kline/KlineToolbar.vue'
import KlineQuickTradeBar from './kline/KlineQuickTradeBar.vue'
import KlineCrosshairStrip from './kline/KlineCrosshairStrip.vue'
import KlineChipPanel from './kline/KlineChipPanel.vue'
import { useKlineFollow } from './kline/useKlineFollow'
import { useKlineOrderFlow } from './kline/useKlineOrderFlow'
import { useKlineBoards } from './kline/useKlineBoards'
import { useKlineIndicatorSettings } from './kline/useKlineIndicatorSettings'
import { useKlineChipPanel } from './kline/useKlineChipPanel'
import { useKlineRsBenchmark } from './kline/useKlineRsBenchmark'
import { buildKlineAiPrompt } from './kline/klineAiPrompt'
import { toEastMoneyCode } from './kline/codeConvert'
import { evaluateIndicatorSignals } from './kline/indicatorSignals'
import { isBarForming } from './kline/closedBars'
import { useKlinePrimitives } from './kline/useKlinePrimitives'
import { useKlineDrawing } from './kline/useKlineDrawing'
import { useLongPositionDrag } from './kline/useLongPositionDrag'
import { useKlineIndicators } from './kline/useKlineIndicators'
import { useKlineCryptoDerivatives } from './kline/useKlineCryptoDerivatives'
import { parseNumStr, formatPrice2, formatVolumeCn, formatAmountCn, formatPctField, formatSigned2, priceDecimalsFor } from './kline/format'
import { createMeasurePrimitive } from './kline/measurePrimitive'
import { createWavePrimitive } from './kline/wavePrimitive'
import { createVolumeProfilePrimitive, POC_COLOR, computeVolumeProfile } from './kline/volumeProfilePrimitive'
import { createTDSequentialPrimitive } from './kline/tdSequentialPrimitive'
import { createDivergencePrimitive } from './kline/divergencePrimitive'
import { createBuySellPrimitive } from './kline/buySellPrimitive'
import { createTemaTurnPrimitive } from './kline/temaTurnPrimitive'
import { createMassZonePrimitive } from './kline/massZonePrimitive'
import { createSmiZonePrimitive } from './kline/smiZonePrimitive'
import { createDrawingHost } from './kline/drawingManagerHost'
import { extractOHLCV } from './kline/bars'
import { resolveStockName } from './kline/stockName'
import {
  onOKXMarketPush, subscribeOKXMarket, unsubscribeOKXMarket,
  okxInstIdFromCode, okxKltCandleChannel, OKX_KLT_TO_BAR,
} from './kline/okxMarketWS'
import {
  alertAudioState, primeAlertAudio, playBuySellAlertTone, playTemaConfirmAlertTone, claimAlertToneOnce,
} from './kline/alertSound'
import {
  eastMoneyDayToUnixSeconds, eastMoneyKlineFieldToUnixSeconds, chartTimeToUtcMs,
  formatTickTime, sortKey, toChartTime, mergeKlineRows, mergeRefreshWithLatest,
  extractYmdDatePart, barSecondsForMinuteKlt,
  formatYmdCompactShanghai, formatYmdHmsCompactShanghai,
} from './kline/time'

import {
  CLR_RISE, CLR_FALL, DAILY_LIKE_KLT, CN_TZ,
  HISTORY_PAGE_SIZE, BARS_BEFORE_LOAD_MORE, DEFAULT_VISIBLE_BARS,
  DEFAULT_RIGHT_LOGICAL_GAP, SHOW_CHIP_TOOLBAR_BUTTON, INTERVALS,
  DEFAULT_ADJUST, BUY_SELL_SCORE_OPTIONS,
} from './kline/constants'

const props = defineProps({
  code: { type: String, default: '' },
  stockName: { type: String, default: '' },
  darkTheme: { type: Boolean, default: false },
  chartHeight: { type: [Number, String], default: 400 },
  /** 定时拉取当前周期最新 K 线，毫秒；0 关闭；默认 60 秒 */
  realtimeIntervalMs: { type: Number, default: 1000*60 },
  /** 多单开仓价；传入则与内部输入同步，未传入（undefined）时不向父组件 emit */
  longEntryPrice: { type: [String, Number], default: undefined },
  /** 多单止损价 */
  longStopLossPrice: { type: [String, Number], default: undefined },
  /** 多单止盈价 */
  longTakeProfitPrice: { type: [String, Number], default: undefined },
  /** 成本价 */
  costPrice: { type: [String, Number], default: undefined },
  /** 嵌入可滚动页签（如市场行情-重大指数）时设为 true：
   *  禁用图表的滚轮缩放/滚动拦截，让鼠标滚轮交给页面滚动，避免「页面无法下拉」 */
  wheelPanPage: { type: Boolean, default: false },
})

const emit = defineEmits([
  'update:longEntryPrice',
  'update:longStopLossPrice',
  'update:longTakeProfitPrice',
  'update:costPrice',
  /** 快捷指数切换：payload 为 { code, name }，取消切换时为 null；供宿主页面同步标题 */
  'quick-index-change',
])
const chartContainerRef = ref(null)
/** 十字线当前 K 对应的原始行（东财字段） */
const hoverRawRow = ref(null)
/** 无十字线时展示：当前数据中时间最新的一根 K 线 */
const defaultLatestRawRow = ref(null)
const activeKlt = ref('101')
// ===== 标的代码状态（供下方 effectiveCode 使用）=====
// 注意：必须声明在 isEtfCode 等 computed 之前——下方 activeAdjust 初始化时会立即求值这些 computed，
// 而 computed 内部的 effectiveCode() 会读取这里的 ref，声明在后会触发 TDZ ReferenceError 导致组件空白
/** props.code 为空时 fallback 到自选列表第一个：resolve 成功后续 loadData 用 internalCode 继续；解析失败则报错 */
const internalCode = ref('')
const internalName = ref('')
let resolvingDefault = false
// 快捷指数覆盖态：'' 表示未覆盖（跟随 props.code / 自选 fallback）
const quickIndexKey = ref('')
const quickIndexCode = ref('')
const quickIndexName = ref('')
// 板块K线视图态：点击板块/概念 tag 时覆盖 effectiveCode（通达信 880/881 板块代码）
const boardViewCode = ref('')
const boardViewName = ref('')
// 场内 ETF 识别：沪市前缀 50/51/52/53/56/58，深市前缀 15/16；ETF 默认不复权且隐藏复权切换
const isEtfCode = computed(() => {
  const digits = String(effectiveCode() || '').replace(/[^\d]/g, '')
  if (digits.length < 6) return false
  const prefix = digits.substring(0, 2)
  return ['15', '16', '50', '51', '52', '53', '56', '58'].includes(prefix)
})
// 港股识别：.HK 后缀或 HK 前缀；港股默认不复权（与项目约定一致），保留复权切换按钮
const isHkCode = computed(() => {
  const c = String(effectiveCode() || '').toUpperCase()
  return c.endsWith('.HK') || c.startsWith('HK')
})
// 中证指数识别：.CSI 后缀（如 930599.CSI 中证高端装备制造）；走通达信扩展行情 ExKLine2 + category=62，
// 协议不支持复权参数；默认不复权（与港股一致），保留复权切换按钮（东财降级源支持复权参数）
const isCsiIndexCode = computed(() => {
  const c = String(effectiveCode() || '').toUpperCase()
  return c.endsWith('.CSI')
})
// 海外指数识别：100. 前缀（如 100.DJIA 道琼斯/100.SPX 标普500/100.NDX 纳斯达克/100.HSI 恒生）；
// 走东方财富（secid=100.XXX），指数无复权概念，默认不复权
const isGlobalIndexCode = computed(() => {
  const c = String(effectiveCode() || '').toUpperCase()
  if (!c.startsWith('100.')) return false
  const suffix = c.slice(4)
  if (!suffix) return false
  // 海外指数代码为字母（DJIA/SPX/NDX/HSI），排除纯数字后缀
  return !/[0-9]/.test(suffix)
})
// 币安 USDT-M 永续合约识别：bn: 前缀（如 bn:BTCUSDT，后端统一小写 bn:btcusdt）；
// 属加密合约独立行情体系，无 A 股复权/涨跌停概念
const isBinanceCode = computed(() => String(effectiveCode() || '').toUpperCase().startsWith('BN:'))
// Bitget 美股永续合约识别：bt: 前缀（如 bt:AAPLUSDT，后端统一小写 bt:aaplusdt）；
// 同属合约独立行情体系，无 A 股复权/涨跌停概念
const isBitgetCode = computed(() => String(effectiveCode() || '').toUpperCase().startsWith('BT:'))
// OKX 合约/现货识别：ok: 前缀（如 ok:BTC-USDT-SWAP，后端 ResolveOKXInstId 归一）；
// 同属加密独立行情体系，无 A 股复权/涨跌停概念
const isOKXCode = computed(() => String(effectiveCode() || '').toUpperCase().startsWith('OK:'))
// 复权类型：qfq=前复权(默认)、hfq=后复权、none=不复权；仅日K及更长周期有效；场内 ETF/港股/中证指数/海外指数/币安合约/美股永续/OKX 默认 none
const activeAdjust = ref((isEtfCode.value || isHkCode.value || isCsiIndexCode.value || isGlobalIndexCode.value || isBinanceCode.value || isBitgetCode.value || isOKXCode.value) ? 'none' : DEFAULT_ADJUST)
// 实际传给后端的复权标识：分时周期传空串（走各数据源默认行为），日K类周期传 activeAdjust；币安合约/美股永续/OKX 恒为 none
const adjustFlagForRequest = computed(() => {
  if (isBinanceCode.value || isBitgetCode.value || isOKXCode.value) return 'none'
  return DAILY_LIKE_KLT.has(activeKlt.value) ? activeAdjust.value : ''
})

const message = useMessage()
const {
  isFollowed,
  followLoading,
  followGroupOptions,
  addGroupShow,
  addGroupName,
  refreshFollowStatus,
  handleFollowSelect,
  saveAddGroup,
  unfollowStock,
} = useKlineFollow({ getCode: () => effectiveCode(), message })

// ===== 快捷指数切换：一键切到常用大盘指数，再点一次回到原标的 =====
/** 切换/取消快捷指数：保持当前周期不变，重载数据并重启轮询 */
async function onQuickIndexSelect(item) {
  if (boardViewCode.value) {
    // 快捷指数优先于板块视图，直接退出板块视图（不重复触发加载）
    boardViewCode.value = ''
    boardViewName.value = ''
  }
  if (quickIndexKey.value === item.key) {
    quickIndexKey.value = ''
    quickIndexCode.value = ''
    quickIndexName.value = ''
    emit('quick-index-change', null)
  } else {
    quickIndexKey.value = item.key
    quickIndexCode.value = item.code
    quickIndexName.value = item.label
    emit('quick-index-change', { code: quickIndexCode.value, name: quickIndexName.value })
  }
  hoverRawRow.value = null
  clearAllMeasure()
  clearAllWave()
  await loadData()
  setupPoll()
  refreshFollowStatus()
}

/** 业务层代码：优先板块K线视图覆盖，其次快捷指数覆盖，其次 props.code，其次自选列表 fallback 出的 internalCode；用于 guard/缓存 key/请求参数等一切"当前股票代码"场景 */
function effectiveCode() { return boardViewCode.value || quickIndexCode.value || props.code || internalCode.value }
function effectiveName() { return boardViewName.value || quickIndexName.value || props.stockName || internalName.value }
/** 只传了代码没传名称时，从本地股票库反查名称补全（工具栏展示用） */
async function maybeResolveStockName() {
  if (quickIndexName.value || props.stockName || internalName.value) return
  const code = effectiveCode()
  if (!code) return
  const name = await resolveStockName(code)
  if (name && !quickIndexName.value && !props.stockName && !internalName.value) {
    internalName.value = name
  }
}
/** 工具栏展示名/代码：跟随当前生效标的（快捷指数覆盖时显示指数名） */
const displayCode = computed(() => effectiveCode())
const displayName = computed(() => effectiveName())
function enterBoardView(code, name) {
  boardViewCode.value = code
  boardViewName.value = name
  loadData()
  setupPoll()
}
function exitBoardView() {
  if (!boardViewCode.value) return
  boardViewCode.value = ''
  boardViewName.value = ''
  loadData()
  setupPoll()
}
const {
  displayIndustry,
  displayConcepts,
  extraConceptCount,
  allConceptsText,
  pctFor,
  pctTextFor,
  tagTypeFor,
  loadBoardQuotes,
  onBoardTagClick,
} = useKlineBoards({
  getDisplayCode: () => displayCode.value,
  getBoardViewCode: () => boardViewCode.value,
  enterBoardView,
  exitBoardView,
})
async function resolveFirstFollowedStock() {
  if (resolvingDefault) return true
  resolvingDefault = true
  try {
    const list = await GetFollowList(0)
    if (!Array.isArray(list) || !list.length) {
      errorText.value = '未设置股票代码，且自选列表为空'
      return false
    }
    const first = list[0]
    const em = toEastMoneyCode(first.StockCode)
    if (!em) {
      errorText.value = '自选列表第一条代码无法识别：' + first.StockCode
      return false
    }
    internalCode.value = em
    internalName.value = first.Name || ''
    return true
  } catch (e) {
    errorText.value = '加载自选列表失败：' + (e?.message || String(e))
    return false
  } finally {
    resolvingDefault = false
  }
}

const aiDrawerRef = ref(null)

function buildAiPrompt() {
  return buildKlineAiPrompt({
    code: displayCode.value || effectiveCode(),
    name: displayName.value || internalName.value || '',
    activeKlt: activeKlt.value,
    adjustFlag: adjustFlagForRequest.value,
    rows: mergedRawRows,
    industry: displayIndustry.value,
    concepts: displayConcepts.value,
    pctTextFor,
    costPrice: props.costPrice,
    longEntryPrice: props.longEntryPrice,
    longStopLossPrice: props.longStopLossPrice,
    longTakeProfitPrice: props.longTakeProfitPrice,
  })
}

const {
  showMA, showBOLL, showOBV, showMACD, showKDJ, showRSI, showATR, showVWAP,
  showMFI, showKAMA, showKeltner, showSupertrend, showEMA, showIchimoku,
  showCCI, showTTMSqueeze, showSAR, showDonchian, showADX, showWilliamsR,
  showStochRSI, showCMF, showAroon, showCMO, showForceIndex, showPivot,
  showDEMA, showZigZag, showSATS, showAvgAmp, showAlligator, showAO,
  showHullMA, showAD, showTRIX, showTRIXSlope, showROC, showFractal,
  showCHOP, showElderRay, showChaikinOsc, showVWAPBands, showMassIndex,
  showUlcerIndex, showCoppock, showTEMA, showTEMASlope, showSMI, showSignalRatio, showSMC, smcParams,
  showFVG,
  showBias, showCandlePatterns, showFalseBreak, showRsiSwing, showExhaustion, showDoubleReversal,
  showRS, showChipProfit, showMtfScore, showChip, showVolumeProfile,
  showTDSequential, showBBI, showLimitLines, showDivergence, divergenceSource,
  showWeisWave, showBuySell, buySellAlertSound, buySellMinScore, buySellScoreLabel,
  showTemaTurn, temaTurnAlertSound,
  showHullTurn, hullTurnAlertSound,
  showSessionVwap, showAnchoredVwap, showVolMa, showTurnover, showOpenRange, showAutoFib,
  showBollStats, showNatr, showGaps, showFisher, showWaveTrend, showChandelier,
  showSSL, showVixFix, showQQE, showSrChannel, showLiquidity, showFunding, showOpenInterest,
} = useKlineIndicatorSettings({ activeKlt })

/** 筹码分布（分笔口径，随主图时间范围）：数据聚合与拉取见 getChipData / loadChipDist；开关状态持久化 */
const showChipDist = ref(false)
try { showChipDist.value = localStorage.getItem('kline-chipdist-show') === '1' } catch {}

const {
  chipItems,
  chipMeta,
  toggleChip,
  updateChipFromHover,
} = useKlineChipPanel({
  showChip,
  getMergedRawRows: () => mergedRawRows,
  getHoverRawRow: () => hoverRawRow.value,
  getDefaultLatestRawRow: () => defaultLatestRawRow.value,
})
/** SMC 信号提示音开关（持久化在 smcParams.alertSound） */
const smcAlertSound = computed(() => smcParams.alertSound !== false)
/** 高周期 SMC 共振信息（由下方 watch 拉取，经 getHtfSmc 注入画图与信号引擎） */
const htfSmc = ref(null)
let lastCrosshairPoint = null
let bbiSeries = null
let limitPriceLineHandles = []
const suppressLongPriceEmit = ref(false)

/** 已合并的后端原始 K 线（按时间升序） */
let mergedRawRows = []
let klineOrderFlowApi = null
/** 每次 mergedRawRows 变更后递增，供 computed 感知变化 */
const mergedRawRowsVersion = ref(0)

const {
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
  getVolumeProfileBars,
  getBuySellData,
  getTemaTurnData,
  getSmcData,
  getSmcLatestSignal,
} = useKlinePrimitives({
  getCandleSeries: () => candleSeries,
  getMergedRawRows: () => mergedRawRows,
  mergedRawRowsVersion,
  effectiveCode,
  activeKlt,
  showVolumeProfile,
  showChipDist,
  getChipData: (i0, i1) => klineOrderFlowApi.getChipData(i0, i1),
  getVpvrHoverIndex: () => klineOrderFlowApi.vpvrHoverIndex.value,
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
  getHtfSmc: () => htfSmc.value,
})

let isWaveDragActiveFn = () => false
const {
  showLongPosition,
  longEntryStr,
  longStopStr,
  longTakeProfitStr,
  longCostStr,
  longClickPickEnabled,
  longClickNextField,
  longFocusedPriceField,
  longPositionStats,
  longPositionHint,
  longClickNextLabel,
  longFocusChartHint,
  isLongPositionDragActive,
  syncLongPositionPriceLines,
  clearLongPositionPriceLines,
  refreshLongPriceLineCursorFromCrosshair,
  clearLongPriceLinePaneCursor,
  attachLongPriceLineDragListeners,
  toggleLongPosition,
  toggleLongClickPick,
  resetLongClickSequence,
  fillLongEntryFromLatestClose,
  onLongPriceInputFocus,
  onLongPriceInputBlur,
  handleLongChartClick,
  cleanupLongPositionOnDestroy,
} = useLongPositionDrag({
  getChart: () => chart,
  getCandleSeries: () => candleSeries,
  getContainerEl: () => chartContainerRef.value,
  getLatestRawRow: () => defaultLatestRawRow.value,
  isWaveDragActive: () => isWaveDragActiveFn(),
})

const {
  showMeasure,
  measureP1,
  measureShapes,
  ensureMeasurePrimitive,
  toggleMeasure,
  clearMeasure,
  clearAllMeasure,
  undoLastMeasureShape,
  showWave,
  waveP0,
  waveShapes,
  waveMode,
  setWaveMode,
  ensureWavePrimitive,
  toggleWave,
  clearWave,
  clearAllWave,
  undoLastWaveShape,
  attachWavePanePointerDown,
  refreshWavePointCursor,
  drawingActiveTool,
  drawingTotalCount,
  drawingToolOptions,
  drawingActiveToolLabel,
  onDrawingToolSelect,
  clearDrawingTool,
  undoLastDrawing,
  clearAllDrawings,
  handleChartCrosshairMove,
  handleChartClick,
  isWaveDragActive,
  cleanupOnChartDestroy: cleanupDrawingOnDestroy,
} = useKlineDrawing({
  getChart: () => chart,
  getCandleSeries: () => candleSeries,
  getContainerEl: () => chartContainerRef.value,
  getMergedRawRows: () => mergedRawRows,
  getVolumeProfileBars: () => getVolumeProfileBars(),
  getPaneElement: () => (chart ? (chart.panes()[0]?.getHTMLElement() ?? chartContainerRef.value) : chartContainerRef.value),
  getLastCrosshairPoint: () => lastCrosshairPoint,
  isLongPositionDragActive,
  onPositionDrawing: applyPositionDrawingToPriceLines,
  message,
})
isWaveDragActiveFn = isWaveDragActive

/** 绘图工具「多仓图示 / 空仓图示」完成后：把 3 个锚点（开仓/止损/止盈）同步到手动价位线 */
function applyPositionDrawingToPriceLines(info) {
  const anchors = Array.isArray(info?.anchors) ? info.anchors : []
  if (anchors.length < 3) return
  const prices = anchors.slice(0, 3).map(a => Number(a?.price))
  if (!prices.every(p => Number.isFinite(p) && p > 0)) return
  const fmt = p => p.toFixed(priceDecimalsFor(p))
  showLongPosition.value = true
  longEntryStr.value = fmt(prices[0])
  longStopStr.value = fmt(prices[1])
  longTakeProfitStr.value = fmt(prices[2])
}

/** 主图最新 K 线收盘价：供合约快捷交易计算参考价与自动数量 */
const quickTradeLatestPrice = computed(() => {
  const close = parseNumStr(defaultLatestRawRow.value?.close)
  return Number.isFinite(close) && close > 0 ? close : 0
})

// 订单流开关必须先于 useKlineIndicators 声明（flags 直接传 ref，声明在后会触发 TDZ ReferenceError）
const showOrderFlow = ref(false)
// 订单流开关持久化：重启后默认恢复上次状态（数据由 mergedRawRowsVersion watcher 自动加载）
try { showOrderFlow.value = localStorage.getItem('kline-orderflow-show') === '1' } catch {}

const { fundingPoints, oiPoints } = useKlineCryptoDerivatives({
  showFunding,
  showOpenInterest,
  activeKlt,
  getCode: () => effectiveCode(),
  syncIndicators: () => syncIndicators(),
})

klineOrderFlowApi = useKlineOrderFlow({
  getCode: () => effectiveCode(),
  getMergedRawRows: () => mergedRawRows,
  mergedRawRowsVersion,
  activeKlt,
  showOrderFlow,
  showChipDist,
  showVolumeProfile,
  getDefaultLatestRawRow: () => defaultLatestRawRow.value,
  message,
  syncIndicators: () => syncIndicators(),
  getVolumeProfileBars: () => getVolumeProfileBars(),
  requestChipDistRedraw: () => requestChipDistRedraw(),
  requestVolumeProfileRedraw: () => requestVolumeProfileRedraw(),
  syncChipDistPrimitive: () => syncChipDistPrimitive(),
})
const {
  orderFlowLoading,
  orderFlowError,
  orderFlowResult,
  orderFlowVisibleRange,
  orderFlowHoverBucket,
  orderFlowDerived,
  setOrderFlowDerived,
  orderFlowAlertSound,
  toggleOrderFlowAlertSound,
  showOrderFlowHeatmap,
  orderFlowHeatmapData,
  openOrderFlowHeatmap,
  updateChipDistHover,
  updateVpvrHover,
  toggleChipDist,
  orderFlowAvailable,
  orderFlowSummary,
  toggleOrderFlow,
  orderFlowBucketForRawRow,
  loadOrderFlow,
} = klineOrderFlowApi

const {
  ind,
  tearDownAllSubPanes,
  syncSubPaneIndicators,
  syncIndicators,
  syncReversalMarkers,
  resetAllIndicatorSeries,
} = useKlineIndicators({
  getChart: () => chart,
  getCandleSeries: () => candleSeries,
  getMergedRawRows: () => mergedRawRows,
  activeKlt,
  syncAllPrimitives,
  syncBBISeries: () => syncBBISeries(),
  syncLimitPriceLines: () => syncLimitPriceLines(),
  rsBenchCloseMap: () => rsBenchCloseMap(),
  getOrderFlowResult: () => klineOrderFlowApi.orderFlowResult.value,
  getOrderFlowDerived: () => klineOrderFlowApi.orderFlowDerived,
  fundingPoints,
  oiPoints,
  isCryptoCode: () => isBinanceCode.value || isBitgetCode.value || isOKXCode.value,
  flags: {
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
  },
})

const indicatorStates = computed(() => ({
  ma: showMA.value, ema: showEMA.value, bbi: showBBI.value, limitLines: showLimitLines.value,
  kama: showKAMA.value, supertrend: showSupertrend.value, chandelier: showChandelier.value, ssl: showSSL.value, ichimoku: showIchimoku.value,
  aroon: showAroon.value, dema: showDEMA.value, sats: showSATS.value,
  alligator: showAlligator.value, hullMA: showHullMA.value, tema: showTEMA.value,
  temaSlope: showTEMASlope.value,
  boll: showBOLL.value, keltner: showKeltner.value, donchian: showDonchian.value,
  atr: showATR.value, avgAmp: showAvgAmp.value, ttmSqueeze: showTTMSqueeze.value,
  falseBreak: showFalseBreak.value, rsiSwing: showRsiSwing.value, exhaustion: showExhaustion.value,
  doubleReversal: showDoubleReversal.value, tdSequential: showTDSequential.value,
  divergence: showDivergence.value, massIndex: showMassIndex.value, coppock: showCoppock.value,
  temaTurn: showTemaTurn.value, hullTurn: showHullTurn.value, smc: showSMC.value, fvg: showFVG.value,
  srChannel: showSrChannel.value, liquidity: showLiquidity.value, vixFix: showVixFix.value, fractal: showFractal.value,
  zigzag: showZigZag.value, sar: showSAR.value, bias: showBias.value,
  candlePatterns: showCandlePatterns.value,
  macd: showMACD.value, kdj: showKDJ.value, rsi: showRSI.value, cci: showCCI.value,
  williamsR: showWilliamsR.value, stochRsi: showStochRSI.value, cmo: showCMO.value,
  ao: showAO.value, trix: showTRIX.value, trixSlope: showTRIXSlope.value,
  roc: showROC.value, smi: showSMI.value, qqe: showQQE.value,
  obv: showOBV.value, vwap: showVWAP.value, mfi: showMFI.value, cmf: showCMF.value,
  forceIndex: showForceIndex.value, ad: showAD.value, chaikinOsc: showChaikinOsc.value,
  vwapBands: showVWAPBands.value, volumeProfile: showVolumeProfile.value, chipDist: showChipDist.value,
  buySell: showBuySell.value, weisWave: showWeisWave.value, chipProfit: showChipProfit.value,
  adx: showADX.value, pivot: showPivot.value, chop: showCHOP.value,
  elderRay: showElderRay.value, ulcerIndex: showUlcerIndex.value,
  signalRatio: showSignalRatio.value, rs: showRS.value, mtfScore: showMtfScore.value,
  chip: showChip.value,
  orderFlow: showOrderFlow.value,
  sessionVwap: showSessionVwap.value, anchoredVwap: showAnchoredVwap.value, volMa: showVolMa.value,
  turnover: showTurnover.value, openRange: showOpenRange.value, autoFib: showAutoFib.value,
  bollStats: showBollStats.value, natr: showNatr.value, gaps: showGaps.value, fisher: showFisher.value,
  waveTrend: showWaveTrend.value,
  funding: showFunding.value, openInterest: showOpenInterest.value,
}))

function onToggleIndicator(key) {
  const map = {
    ma: toggleMA, ema: toggleEMA, bbi: toggleBBI, limitLines: toggleLimitLines,
    kama: toggleKAMA, supertrend: toggleSupertrend, chandelier: toggleChandelier, ssl: toggleSSL, ichimoku: toggleIchimoku,
    aroon: toggleAroon, dema: toggleDEMA, sats: toggleSATS,
    alligator: toggleAlligator, hullMA: toggleHullMA, tema: toggleTEMA,
    temaSlope: toggleTEMASlope,
    boll: toggleBOLL, keltner: toggleKeltner, donchian: toggleDonchian,
    atr: toggleATR, avgAmp: toggleAvgAmp, ttmSqueeze: toggleTTMSqueeze,
    falseBreak: toggleFalseBreak, rsiSwing: toggleRsiSwing, exhaustion: toggleExhaustion,
    doubleReversal: toggleDoubleReversal, tdSequential: toggleTDSequential,
    divergence: toggleDivergence, massIndex: toggleMassIndex, coppock: toggleCoppock,
    temaTurn: toggleTemaTurn, hullTurn: toggleHullTurn, smc: toggleSMC, fvg: toggleFVG,
    srChannel: toggleSrChannel, liquidity: toggleLiquidity, vixFix: toggleVixFix, fractal: toggleFractal,
    zigzag: toggleZigZag, sar: toggleSAR, bias: toggleBias,
    candlePatterns: toggleCandlePatterns,
    macd: toggleMACD, kdj: toggleKDJ, rsi: toggleRSI, cci: toggleCCI,
    williamsR: toggleWilliamsR, stochRsi: toggleStochRSI, cmo: toggleCMO,
    ao: toggleAO, trix: toggleTRIX, trixSlope: toggleTRIXSlope,
    roc: toggleROC, smi: toggleSMI, qqe: toggleQQE,
    obv: toggleOBV, vwap: toggleVWAP, mfi: toggleMFI, cmf: toggleCMF,
    forceIndex: toggleForceIndex, ad: toggleAD, chaikinOsc: toggleChaikinOsc,
    vwapBands: toggleVWAPBands, volumeProfile: toggleVolumeProfile, chipDist: toggleChipDist,
    buySell: toggleBuySell, weisWave: toggleWeisWave, chipProfit: toggleChipProfit,
    adx: toggleADX, pivot: togglePivot, chop: toggleCHOP,
    elderRay: toggleElderRay, ulcerIndex: toggleUlcerIndex,
    signalRatio: toggleSignalRatio, rs: toggleRS, mtfScore: toggleMtfScore,
    chip: toggleChip,
    // 订单流：主图子窗格开关（toggleOrderFlow 在下方订单流区块定义）
    orderFlow: toggleOrderFlow,
    sessionVwap: toggleSessionVwap, anchoredVwap: toggleAnchoredVwap, volMa: toggleVolMa,
    turnover: toggleTurnover, openRange: toggleOpenRange, autoFib: toggleAutoFib,
    bollStats: toggleBollStats, natr: toggleNatr, gaps: toggleGaps, fisher: toggleFisher,
    waveTrend: toggleWaveTrend,
    funding: toggleFunding, openInterest: toggleOpenInterest,
  }
  map[key]?.()
}

// ===== SMC：参数面板 / 高周期共振 / 评分卡片与提示音 =====
const smcParamShow = ref(false)
const smcLatestInfo = ref(null)
/** 主图周期 → 高周期（用于 SMC 多周期共振过滤与关键位） */
const HTF_KLT_MAP = {
  '1': '5', '3': '15', '5': '15', '15': '60', '30': '60', '60': '101',
  '120': '101', '240': '101', '360': '101', '480': '101', '720': '101',
  '101': '102', '102': '103', '103': '104', '104': '106', '106': '106',
}
let htfLoadToken = 0
let htfLoadTimer = null

async function loadSmcHtf() {
  const token = ++htfLoadToken
  if (!showSMC.value || !smcParams.htf) {
    htfSmc.value = null
    return
  }
  const code = displayCode.value
  const htfKlt = HTF_KLT_MAP[activeKlt.value]
  if (!code || !htfKlt) {
    htfSmc.value = null
    return
  }
  try {
    const dailyLike = DAILY_LIKE_KLT.has(htfKlt)
    const htfAdj = dailyLike
      ? (isEtfCode.value || isHkCode.value || isCsiIndexCode.value || isGlobalIndexCode.value || isBinanceCode.value || isBitgetCode.value || isOKXCode.value ? 'none' : activeAdjust.value)
      : ''
    const res = await GetStockKLineWithFallback(code, effectiveName() || '', htfKlt, 320, htfAdj)
    if (token !== htfLoadToken) return
    const list = Array.isArray(res?.data) ? res.data : []
    if (list.length < 20) {
      htfSmc.value = null
      return
    }
    const { highs, lows, closes, opens } = extractOHLCV(list)
    const hsmc = smcValues(highs, lows, closes, opens, Number(smcParams.internalLen) || 5, Number(smcParams.swingLen) || 50, {
      eqAtrMult: Number.isFinite(Number(smcParams.eqAtrMult)) ? Number(smcParams.eqAtrMult) : 0.15,
    })
    const range = hsmc.dealingRange
    if (!range) {
      htfSmc.value = null
      return
    }
    const label = INTERVALS.find((it) => it.klt === htfKlt)?.label || htfKlt
    htfSmc.value = {
      label,
      klt: htfKlt,
      trend: hsmc.swingTrend || hsmc.internalTrend || 0,
      high: range.high,
      low: range.low,
      eq: range.eq,
    }
  } catch {
    if (token === htfLoadToken) htfSmc.value = null
  }
}

function scheduleLoadSmcHtf() {
  if (htfLoadTimer) clearTimeout(htfLoadTimer)
  htfLoadTimer = setTimeout(() => {
    htfLoadTimer = null
    loadSmcHtf()
  }, 200)
}

/** 重绘 SMC 图层并刷新评分卡片 */
function refreshSmcVisuals() {
  if (!showSMC.value) {
    smcLatestInfo.value = null
    return
  }
  try {
    syncAllPrimitives()
    smcLatestInfo.value = getSmcLatestSignal()
  } catch {
    smcLatestInfo.value = null
  }
}

function toggleSmcAlertSound() {
  smcParams.alertSound = !(smcParams.alertSound !== false)
  try { primeAlertAudio() } catch {}
  if (smcParams.alertSound) {
    try { playBuySellAlertTone('buy') } catch {}
  }
}

/** 鼠标悬停 K 线在 mergedRawRows 中的索引（SMC 共振卡片实时计算到当前 K 柱） */
const smcHoverIndex = computed(() => {
  void mergedRawRowsVersion.value
  const h = hoverRawRow.value
  if (!h) return null
  const day = String(h.day || '').replace(/\//g, '-')
  if (!day) return null
  const idx = mergedRawRows.findIndex((x) => String(x.day || '').replace(/\//g, '-') === day)
  return idx >= 0 ? idx : null
})
/** 卡片展示数据：悬停时实时计算当前 K 柱，无悬停时显示最近已收盘 K 线评分 */
const smcDisplayInfo = computed(() => {
  void mergedRawRowsVersion.value
  void htfSmc.value
  if (!showSMC.value) return null
  const hi = smcHoverIndex.value
  if (hi != null) {
    const info = getSmcLatestSignal(hi)
    if (info) return { ...info, hoverDay: String(hoverRawRow.value?.day || '').replace(/\//g, '-') }
  }
  return smcLatestInfo.value
})

function applySmcLevelsToPriceLines() {
  const l = smcDisplayInfo.value
  if (!l || !(l.entry > 0)) return
  const fmt = (p) => p.toFixed(priceDecimalsFor(p))
  showLongPosition.value = true
  longEntryStr.value = fmt(l.entry)
  if (l.stop > 0) longStopStr.value = fmt(l.stop)
  if (l.tp1 > 0) longTakeProfitStr.value = fmt(l.tp1)
  message.success('已将 SMC 建议入场 / 止损 / 止盈填入价位线')
}

watch([showSMC, smcParams], () => {
  scheduleLoadSmcHtf()
  refreshSmcVisuals()
}, { deep: true })
watch(htfSmc, () => refreshSmcVisuals())
watch(mergedRawRowsVersion, () => {
  if (showSMC.value) refreshSmcVisuals()
})
watch([displayCode, activeKlt], () => scheduleLoadSmcHtf())
onMounted(() => {
  if (showSMC.value) {
    scheduleLoadSmcHtf()
    refreshSmcVisuals()
  }
})

const loading = ref(false)
const loadingHistory = ref(false)
const errorText = ref('')
const activeDataSource = ref('')

// 左侧指标栏收起状态（记忆上次选择，避免每次进来重新收）
const SIDEBAR_COLLAPSED_KEY = 'kline-sidebar-collapsed'
const sidebarCollapsed = ref(false)

/** 收起/展开左侧指标栏，把宽度让给 K 线 */
function toggleSidebar() {
  sidebarCollapsed.value = !sidebarCollapsed.value
  try {
    localStorage.setItem(SIDEBAR_COLLAPSED_KEY, sidebarCollapsed.value ? '1' : '0')
  } catch {}
}

/** 通达信MAC 数据源（本地行情服务器）的实时轮询间隔：比默认 60 秒更密，用于短线盯盘 */
const MAC_POLL_INTERVAL_MS = 10000
/** 永续合约（币安 bn: / Bitget bt:）K 线轮询间隔：7×24 交易、波动快，固定 5 秒 */
const CONTRACT_POLL_INTERVAL_MS = 5000
/** OKX 合约 K 线由 WebSocket 实时推送（candle 频道，最快 1 秒/次）主导；
 *  REST 轮询 5 秒仅作兜底对账（WS 断线/漏推时补漏） */
const OKX_POLL_INTERVAL_MS = 5000
/** OKX 兜底轮询只拉最近一段做增量合并，避免拉全量 K 线 */
const OKX_POLL_LIMIT = 30
/** 实际生效的轮询间隔：合约 5 秒（OKX 另有 WS 实时推送），MAC 数据源 10 秒，其余沿用父组件传入值 */
const pollIntervalMs = computed(() => {
  if (isOKXCode.value) return OKX_POLL_INTERVAL_MS
  if (isBinanceCode.value || isBitgetCode.value) return CONTRACT_POLL_INTERVAL_MS
  return activeDataSource.value === 'tdx-mac' ? MAC_POLL_INTERVAL_MS : props.realtimeIntervalMs
})

let chart = null
let candleSeries = null
let volSeries = null
/** 主图 K 线序列当前价格小数位（小价格合约动态升到 6 位，避免刻度标签被舍入成 0.02） */
let candlePriceDecimals = 0
let pollTimer = null
/** 轮询请求在途标记，避免高频轮询叠加请求 */
let pollInFlight = false
const hasMoreOlder = ref(true)
let loadOlderDebounceTimer = null
/** Wails/WebView 下可见区回调偶发不触发，用轻量轮询兜底 */
let historyVisiblePollTimer = null
let logicalRangeHandler = null
let visibleTimeRangeHandler = null
let crosshairMoveHandler = null
let chartClickHandler = null
/** 上一次请求更早 K 线使用的 end，用于识别「重叠返回」避免误判无更多数据 */
let lastOlderHistoryEndTried = ''
/** >0 时表示由代码在改时间轴（fitContent / setData / setVisibleLogicalRange），不触发分页加载 */
let programmaticRangeDepth = 0

/** 指标线系列（与主图生命周期同步） */
import { indicatorTips } from './kline/indicators/tips'



function avgAmplitude(amplitudes, period) {
  if (!amplitudes || amplitudes.length < period) return NaN
  let s = 0, cnt = 0
  for (let i = amplitudes.length - period; i < amplitudes.length; i++) {
    const v = amplitudes[i]
    if (Number.isFinite(v)) { s += v; cnt++ }
  }
  return cnt === period ? s / cnt : NaN
}

function formatVolumeRatio(v) {
  if (v == null || v === '' || v === '--') return '--'
  const n = Number(v)
  return Number.isFinite(n) ? n.toFixed(2) : '--'
}

function formatCrosshairTime(time) {
  const ms = chartTimeToUtcMs(time)
  if (!Number.isFinite(ms)) return ''
  const d = new Date(ms)
  const loc = 'zh-CN'
  const minuteLike = !DAILY_LIKE_KLT.has(activeKlt.value)
  if (minuteLike) {
    return new Intl.DateTimeFormat(loc, {
      timeZone: CN_TZ,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false,
    }).format(d)
  }
  return new Intl.DateTimeFormat(loc, {
    timeZone: CN_TZ,
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(d)
}

function findRawRowByChartTime(t) {
  if (t === undefined || t === null) return null
  const targetMs = chartTimeToUtcMs(t)
  if (Number.isFinite(targetMs)) {
    for (const r of mergedRawRows) {
      const ct = toChartTime(r.day)
      const ms = chartTimeToUtcMs(ct)
      if (Number.isFinite(ms) && ms === targetMs) return r
    }
  }
  for (const r of mergedRawRows) {
    const ct = toChartTime(r.day)
    if (ct === t) return r
  }
  return null
}

/** mergedRawRows 按时间升序，取最后一根作为面板默认展示 */
function syncDefaultLatestPanelRow() {
  const rows = mergedRawRows
  if (!rows.length) {
    defaultLatestRawRow.value = null
    return
  }
  defaultLatestRawRow.value = rows[rows.length - 1]
}

function formatPanelTitleDay(r) {
  const dailyLike = DAILY_LIKE_KLT.has(activeKlt.value)
  if (dailyLike) {
    const ymd = extractYmdDatePart(String(r.day || '').replace(/\//g, '-'))
    if (/^\d{4}-\d{2}-\d{2}$/.test(ymd)) return ymd
  }
  const t = toChartTime(r.day)
  if (t == null) return String(r.day || '').trim() || '--'
  return formatCrosshairTime(t)
}

/** 标题行价格/涨跌幅：跟随十字线（悬停历史 K 线时显示该 K 线收盘价与涨跌幅），未悬停时取最新一根，
 *  实时刷新后自动更新；涨跌幅沿用 K 线自带口径（日线=当日相对昨收，周/月K=相对上一周期） */
const titleQuote = computed(() => {
  const r = hoverRawRow.value ?? defaultLatestRawRow.value
  if (!r) return null
  const close = parseNumStr(r.close)
  const pct = parseNumStr(r.changePercent)
  const neu = props.darkTheme ? '#94a3b8' : '#64748b'
  const color = pct > 0 ? CLR_RISE : pct < 0 ? CLR_FALL : neu
  return {
    price: Number.isFinite(close) ? close.toFixed(priceDecimalsFor(close)) : '--',
    pct: Number.isFinite(pct) ? `${pct > 0 ? '+' : ''}${pct.toFixed(2)}%` : '--',
    color,
  }
})

const crosshairPanel = computed(() => {
  const r = hoverRawRow.value ?? defaultLatestRawRow.value
  if (!r) return null
  const chgPct = parseNumStr(r.changePercent)
  const sign = chgPct > 0 ? 1 : chgPct < 0 ? -1 : 0
  const neu = props.darkTheme ? '#94a3b8' : '#64748b'
  const ohlcC = sign > 0 ? CLR_RISE : sign < 0 ? CLR_FALL : neu
  const chgC = sign > 0 ? CLR_RISE : sign < 0 ? CLR_FALL : neu
  const showLatestTag = !hoverRawRow.value && defaultLatestRawRow.value
  const titleDay = formatPanelTitleDay(r)
  const curDay = String(r.day || '').replace(/\//g, '-')
  const curIdx = mergedRawRows.findIndex(x => String(x.day || '').replace(/\//g, '-') === curDay)
  // 均幅统一走 extractOHLCV 的振幅口径（缺省按昨收计算），与副图「均幅5/10/20」保持同一来源
  const prefixBars = curIdx >= 0 ? extractOHLCV(mergedRawRows.slice(0, curIdx + 1)) : null
  const amps = prefixBars ? prefixBars.amplitudes : []
  // 振幅取本根：extractOHLCV 会丢弃非法价行，索引需按已采纳序列取末位（并校验确为本行）
  const lastAccepted = prefixBars && prefixBars.rows.length ? prefixBars.rows[prefixBars.rows.length - 1] : null
  const curAmp = lastAccepted && String(lastAccepted.day || '') === String(r.day || '')
    ? prefixBars.amplitudes[prefixBars.amplitudes.length - 1] : NaN
  let amp5 = '--', amp10 = '--', amp20 = '--'
  if (curIdx >= 0) {
    const a5 = avgAmplitude(amps, 5)
    const a10 = avgAmplitude(amps, 10)
    const a20 = avgAmplitude(amps, 20)
    if (Number.isFinite(a5)) amp5 = a5.toFixed(2) + '%'
    if (Number.isFinite(a10)) amp10 = a10.toFixed(2) + '%'
    if (Number.isFinite(a20)) amp20 = a20.toFixed(2) + '%'
  }
  // 标题带上周期标签：周K/月K的涨跌幅是"上周期收盘"口径，不带标签极易误读成日K涨跌幅
  const kltLabel = INTERVALS.find((it) => it.klt === activeKlt.value)?.label || ''
  return {
    title: [titleDay, kltLabel, showLatestTag ? '最新' : ''].filter(Boolean).join(' · '),
    open: formatPrice2(r.open),
    close: formatPrice2(r.close),
    high: formatPrice2(r.high),
    low: formatPrice2(r.low),
    changePercent: formatPctField(r.changePercent),
    changeValue: formatSigned2(r.changeValue),
    volume: formatVolumeCn(r.volume),
    amount: formatAmountCn(r.amount),
    amplitude: Number.isFinite(curAmp) ? curAmp.toFixed(2) + '%' : formatPctField(r.amplitude),
    avgAmp5: amp5,
    avgAmp10: amp10,
    avgAmp20: amp20,
    turnoverRate: formatPctField(r.turnoverRate),
    volumeRatio: formatVolumeRatio(r.volumeRatio),
    cOpenClose: ohlcC,
    cHigh: CLR_RISE,
    cLow: CLR_FALL,
    cChg: chgC,
    cNeu: neu,
  }
})

const indicatorSignalSummary = computed(() => {
  // 依赖 mergedRawRowsVersion 以感知 mergedRawRows 变更
  void mergedRawRowsVersion.value
  // 根据 hoverRawRow 计算当前光标对应的 K 线索引
  const hoveredRow = hoverRawRow.value
  let endIdx = null
  if (hoveredRow) {
    const curDay = String(hoveredRow.day || '').replace(/\//g, '-')
    const idx = mergedRawRows.findIndex(x => String(x.day || '').replace(/\//g, '-') === curDay)
    if (idx >= 0) endIdx = idx
  }
  // 未悬停时按已收盘 K 线汇总，避免形成中的最后一根把提醒口径带偏
  if (endIdx == null && mergedRawRows.length) {
    const last = mergedRawRows[mergedRawRows.length - 1]
    if (last && isBarForming(last.day, activeKlt.value, effectiveCode())) endIdx = mergedRawRows.length - 2
  }
  const sigs = evaluateIndicatorSignals(mergedRawRows, endIdx, { activeKlt: activeKlt.value, benchCloseMap: rsBenchCloseMap(), smcParams })
  if (!sigs.length) return null
  const counts = { bullish: 0, bearish: 0, neutral: 0, oscillating: 0 }
  for (const s of sigs) {
    if (counts[s.signal] !== undefined) counts[s.signal]++
  }
  const total = sigs.length
  return {
    total,
    bullish: counts.bullish,
    bearish: counts.bearish,
    neutral: counts.neutral,
    oscillating: counts.oscillating,
    bullishPct: total > 0 ? Math.round((counts.bullish / total) * 100) : 0,
    bearishPct: total > 0 ? Math.round((counts.bearish / total) * 100) : 0,
    neutralPct: total > 0 ? Math.round((counts.neutral / total) * 100) : 0,
    oscillatingPct: total > 0 ? Math.round((counts.oscillating / total) * 100) : 0,
    signals: sigs,
  }
})

// ===== BBI 多空指标（主图叠加线）=====

function clearBBISeries() {
  if (bbiSeries) {
    try { chart?.removeSeries(bbiSeries) } catch { /* ignore */ }
    bbiSeries = null
  }
}

function syncBBISeries() {
  clearBBISeries()
  if (!showBBI.value || !chart || !candleSeries) return
  const { times, closes } = extractOHLCV(mergedRawRows)
  const bbi = bbiValues(closes)
  bbiSeries = chart.addSeries(LineSeries, {
    color: '#f0b90b',
    lineWidth: 2,
    priceLineVisible: false,
    lastValueVisible: false,
    title: 'BBI',
    // 叠加主图：与 K 线同 pane、同价格刻度
    pane: 0,
    overlay: true,
  })
  const data = []
  for (let i = 0; i < times.length; i++) {
    if (bbi[i] != null) data.push({ time: times[i], value: bbi[i] })
  }
  bbiSeries.setData(data)
}

// ===== 涨跌停价位线 =====

/**
 * 按股票代码/名称/历史行情推断 A 股涨跌幅档位；非 A 股个股（港美股/指数等）返回 null 不画线。
 * 多信号判定（代码档位为基础，ST 5% 档三信号互补）：
 * 1. 代码段：创业板/科创板 20%、北交所 30%（ST 同档，无 5% 之说）
 * 2. 名称含 ST（宽松匹配：忽略空格/*号/大小写，兼容 "ST"、"*ST"、"S*ST" 及带空格变体）
 * 3. 行情实证 limitBandEvidence.recentRegime（只认最近 10 个交易日的档位指示日）：
 *    - 'notSt'：近10日出现 >5.6% 极值或精确触及 10% 帽 → 当前绝非 ST（纠正摘帽后名称滞后）；
 *      注意不能用全历史极值反证——ST 股戴帽前的旧 10% 波动日永远留在 K 线窗口里，
 *      曾因此把名称明明是 ST 的股误判成 +10%（用户实测踩坑）
 *    - 'st'：近10日精确触及 5% 帽（ST 涨停/跌停价）→ ST 铁证
 *    - 无名称时的兜底：全窗（除权日已剔除）从未超 ±5.6% 且反复贴 5% 帽 → ST 签名
 */
function inferLimitPct(evidence) {
  // 注意 prop 名是 code（非 stockCode）；组件收到的代码为后缀格式（600519.SH / 000001.SZ / 00700.HK）或前缀格式（sh600519）
  const code = String(effectiveCode() || '').toUpperCase()
  if (!code) return null
  // 港股 / 中证指数 / 海外指数 / 美股 / 币安合约 / 美股永续 / OKX：无 A 股涨跌停概念
  if (isHkCode.value || isCsiIndexCode.value || isGlobalIndexCode.value || isBinanceCode.value || isBitgetCode.value || isOKXCode.value) return null
  if (code.endsWith('.US') || code.startsWith('US')) return null
  // 提取数字部分（兼容 600519.SH / sh600519 / 600519 等）
  const digits = code.replace(/[^\d]/g, '')
  if (digits.length < 6) return null
  const pure = digits.slice(-6)
  // 指数不画线：沪市 000 段是指数（000001.SH 上证指数，注意与深市个股 000001.SZ 平安银行区分）；深市 399 段全为指数；北交所 899 段是指数（899050 北证50）
  const isSH = code.endsWith('.SH') || code.startsWith('SH')
  const isBJ = code.endsWith('.BJ') || code.startsWith('BJ')
  if ((isSH && pure.startsWith('000')) || pure.startsWith('399') || (isBJ && pure.startsWith('899'))) return null
  // 创业板(30x)/科创板(68x) ±20%（ST 同样 20%）；北交所(8x/4x/920) ±30%
  if (/^(30|68)/.test(pure)) return 0.20
  if (/^(8|4|92)/.test(pure)) return 0.30
  // ===== 沪深主板：10% vs ST 5% =====
  const rawName = String(props.stockName || '')
  const hasName = rawName.trim() !== ''
  // 宽松 ST 匹配：去掉所有空格和 * 号后，前缀为 ST 或 SST（覆盖 ST / *ST / S*ST / * ST / S ST 等变体）
  const nameSt = /^S?ST/i.test(rawName.replace(/[\s*]/g, ''))
  const ev = evidence || { days: 0, maxExt: 0, stCaps: 0, recentRegime: null }
  if (nameSt) {
    // 仅当最近 10 个交易日内出现 >5.6% 极值/触及 10% 帽才反证（ST 任何一天都不可能超 5.6%，
    // 越近的大波动日才能证明「当前」非 ST；戴帽前的旧 10% 波动日不作数）
    if (ev.recentRegime === 'notSt') return 0.10
    return 0.05
  }
  // 名称缺失时的数据正证：近10日精确触及 5% 帽，或全窗从未超 ±5.6% 且反复贴 5% 帽（排除长期停牌：maxExt≥2%）
  if (!hasName) {
    if (ev.recentRegime === 'st') return 0.05
    if (ev.days >= 20 && ev.maxExt >= 0.02 && ev.maxExt <= 0.056 && ev.stCaps >= 2) return 0.05
  }
  return 0.10 // 沪深主板
}

function clearLimitPriceLines() {
  if (limitPriceLineHandles.length === 0) return
  if (candleSeries) {
    for (const pl of limitPriceLineHandles) {
      try { candleSeries.removePriceLine(pl) } catch { /* ignore */ }
    }
  }
  limitPriceLineHandles = []
}

function syncLimitPriceLines() {
  clearLimitPriceLines()
  if (!showLimitLines.value || !candleSeries) return
  // 涨跌停是「日级」概念：仅分时与日K绘制；周/月/季/年K的"前一根收盘"是上周期末价，算出来的是上周期首日的涨跌停，无意义
  if (DAILY_LIKE_KLT.has(activeKlt.value) && activeKlt.value !== '101') return
  const { times, opens, closes, highs, lows } = extractOHLCV(mergedRawRows)
  // 行情实证（ST 档位的数据信号，与名称信号互补；opens 用于剔除除权日）
  const evidence = limitBandEvidence(times, highs, lows, closes, opens)
  const pct = inferLimitPct(evidence)
  if (pct == null) return
  const { limitUp, limitDown, prevClose } = limitPriceLines(closes, times, pct)
  if (limitUp == null || limitDown == null) return
  const pctLabel = Math.round(pct * 100)
  const lines = [
    { price: limitUp, color: '#ef4444', title: `涨停 ${formatPrice2(limitUp)}（昨收 ${formatPrice2(prevClose)} · ${pctLabel}%）`, style: LineStyle.Dashed, w: 1 },
    { price: limitDown, color: '#22c55e', title: `跌停 ${formatPrice2(limitDown)}（昨收 ${formatPrice2(prevClose)} · ${pctLabel}%）`, style: LineStyle.Dashed, w: 1 },
  ]
  for (const l of lines) {
    const pl = candleSeries.createPriceLine({
      price: l.price,
      color: l.color,
      lineWidth: l.w,
      lineStyle: l.style,
      axisLabelVisible: true,
      title: l.title,
    })
    limitPriceLineHandles.push(pl)
  }
}

function primeAlertAudioOnGesture() {
  primeAlertAudio()
}

/**
 * 试听后的就绪自检：稍等音频上下文状态落定，若仍不是 running 就提示一句。
 * 自动播放策略在无手势时会把上下文挂起，这种「静音失败」必须让用户看见，
 * 否则只会以为提示音坏了。300ms 是等 resume() 的 Promise 落定，避免误报。
 */
function warnIfAudioNotReady(name) {
  setTimeout(() => {
    const st = alertAudioState()
    if (st === 'running') return
    message.warning(
      `${name}试听无声：音频未就绪（${st}）。请先点击窗口内任意位置再试听；`
      + '若仍无声，请检查系统音量与「音量合成器」中本应用的音量。',
    )
  }, 300)
}


function chartThemeOptions(isDark) {
  const minuteLike = !DAILY_LIKE_KLT.has(activeKlt.value)
  return {
    layout: {
      background: { type: 'solid', color: isDark ? '#141414' : '#ffffff' },
      textColor: isDark ? '#cbd5e1' : '#334155',
    },
    grid: {
      vertLines: { color: isDark ? '#27272a' : '#f1f5f9' },
      horzLines: { color: isDark ? '#27272a' : '#f1f5f9' },
    },
    crosshair: { mode: 1 },
    rightPriceScale: { borderColor: isDark ? '#3f3f46' : '#e2e8f0' },
    localization: {
      locale: 'zh-CN',
      dateFormat: 'yyyy-MM-dd',
      timeFormatter: (t) => formatCrosshairTime(t),
    },
    timeScale: {
      borderColor: isDark ? '#3f3f46' : '#e2e8f0',
      timeVisible: minuteLike,
      secondsVisible: false,
      tickMarkFormatter: (t, tickMarkType) => formatTickTime(t, tickMarkType),
    },
  }
}

/** 根据当前最旧一根 K 线的 day 字段生成东财 end 参数 */
function formatEastMoneyEndFromOldest(oldestDayField, klt) {
  const s = String(oldestDayField || '').trim()
  const dailyOnly = DAILY_LIKE_KLT.has(klt)
  if (dailyOnly) {
    const dateStr = extractYmdDatePart(s.replace(/\//g, '-'))
    if (!/^\d{4}-\d{2}-\d{2}$/.test(dateStr)) return ''
    const noon = Date.parse(`${dateStr}T12:00:00+08:00`)
    if (!Number.isFinite(noon)) return ''
    return formatYmdCompactShanghai(noon - 86400000)
  }
  const sec = eastMoneyKlineFieldToUnixSeconds(s)
  if (sec == null) return ''
  const back = barSecondsForMinuteKlt(klt)
  return formatYmdHmsCompactShanghai((sec - back) * 1000)
}

/** 按最新收盘价动态调整主图价格刻度精度：小价格合约（如 0.03）升到 6 位小数，
 *  避免 K 线右侧刻度/最新价标签被默认 2 位精度舍入丢失有效数字 */
function updateCandleSeriesPriceFormat(lastClose) {
  if (!candleSeries) return
  const d = priceDecimalsFor(lastClose)
  if (d === candlePriceDecimals) return
  candlePriceDecimals = d
  candleSeries.applyOptions({
    priceFormat: { type: 'price', precision: d, minMove: Math.pow(10, -d) },
  })
}

function applySeriesFromRaw() {
  if (!candleSeries || !volSeries) return
  const { candles, volumes } = toSeriesData(mergedRawRows)
  candleSeries.setData(candles)
  volSeries.setData(volumes)
  updateCandleSeriesPriceFormat(candles.length ? candles[candles.length - 1].close : NaN)
  syncIndicators()
  syncLongPositionPriceLines()
}

function withProgrammaticTimeRange(fn) {
  programmaticRangeDepth++
  try {
    return fn()
  } finally {
    programmaticRangeDepth--
  }
}

/** 默认只展开最近若干根，避免 fitContent 全量挤在一起；仍可向左拖看更早 */
function applyDefaultVisibleRange() {
  if (!chart || !mergedRawRows.length) return
  const n = mergedRawRows.length
  const vis = Math.min(DEFAULT_VISIBLE_BARS, n)
  const from = Math.max(0, n - vis)
  const to = n - 1 + DEFAULT_RIGHT_LOGICAL_GAP
  chart.timeScale().setVisibleLogicalRange({ from, to })
}

function toSeriesData(rows) {
  const candles = []
  const volumes = []
  if (!rows?.length) return { candles, volumes }
  const sorted = [...rows].sort((a, b) => sortKey(a.day) - sortKey(b.day))
  for (const r of sorted) {
    const t = toChartTime(r.day)
    if (t === null) continue
    // 与 extractOHLCV 同一取数口径（parseNumStr）：空串/null 视为缺失并丢弃，避免 K 线比指标序列多出一根 0 价柱导致错位
    const o = parseNumStr(r.open)
    const h = parseNumStr(r.high)
    const l = parseNumStr(r.low)
    const c = parseNumStr(r.close)
    const v = parseNumStr(r.volume)
    if (![o, h, l, c].every(Number.isFinite)) continue
    candles.push({ time: t, open: o, high: h, low: l, close: c })
    const up = c >= o
    volumes.push({
      time: t,
      value: Number.isFinite(v) ? v : 0,
      color: up ? 'rgba(239, 83, 80, 0.45)' : 'rgba(38, 166, 154, 0.45)',
    })
  }
  return { candles, volumes }
}

function clearPoll() {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

function setupPoll() {
  clearPoll()
  const ms = pollIntervalMs.value
  if (ms > 0 && effectiveCode()) {
    pollTimer = setInterval(refreshLatestPoll, ms)
  }
}

function disposeChart() {
  clearPoll()
  if (loadOlderDebounceTimer) {
    clearTimeout(loadOlderDebounceTimer)
    loadOlderDebounceTimer = null
  }
  stopHistoryVisiblePoll()
  cleanupDrawingOnDestroy()
  cleanupLongPositionOnDestroy()
  if (chart && logicalRangeHandler) {
    chart.timeScale().unsubscribeVisibleLogicalRangeChange(logicalRangeHandler)
    logicalRangeHandler = null
  }
  if (chart && visibleTimeRangeHandler) {
    chart.timeScale().unsubscribeVisibleTimeRangeChange(visibleTimeRangeHandler)
    visibleTimeRangeHandler = null
  }
  if (chart && crosshairMoveHandler) {
    chart.unsubscribeCrosshairMove(crosshairMoveHandler)
    crosshairMoveHandler = null
  }
  if (chart && chartClickHandler) {
    chart.unsubscribeClick(chartClickHandler)
    chartClickHandler = null
  }
  hoverRawRow.value = null
  defaultLatestRawRow.value = null
  if (chart) {
    try {
      const pe = chart.panes()[0]?.getHTMLElement()
      if (pe?.style) pe.style.cursor = ''
    } catch {
      /* ignore */
    }
    detachAllPrimitives()
    resetAllIndicatorSeries()
    clearBBISeries()
    clearLimitPriceLines()
    chart.remove()
    chart = null
    candleSeries = null
    volSeries = null
  }
  resetAllIndicatorSeries()
}

function scheduleLoadOlderDebounced() {
  if (loadOlderDebounceTimer) clearTimeout(loadOlderDebounceTimer)
  loadOlderDebounceTimer = setTimeout(() => {
    loadOlderDebounceTimer = null
    loadOlderHistory()
  }, 280)
}

/** 左侧还差多少根才到数据起点。
 *  barsInLogicalRange 在「可见区间完全不与数据相交」时返回 null（拖到最左且整屏都越过首根时就会这样），
 *  此时用逻辑索引兜底：序列数据恒从逻辑索引 0 开始，range.from 即左侧缺失的柱数。 */
function barsBeforeVisibleRange(lr) {
  if (!candleSeries || !lr) return null
  const info = candleSeries.barsInLogicalRange(lr)
  if (info && typeof info.barsBefore === 'number') return info.barsBefore
  return Math.floor(lr.from)
}

/** 根据当前可见逻辑区间判断是否需要加载更早 K 线（与 subscribe 共用 + 轮询兜底）。
 *  immediate=true 时跳过防抖直接加载：轮询调用必须立即执行，
 *  否则拖动惯性期间 subscribe 每帧回调会不断重置 280ms 防抖，导致加载永远不触发。 */
function tryScheduleLoadOlderFromVisibleRange(range, immediate = false) {
  if (!chart || !candleSeries) return
  if (programmaticRangeDepth > 0 || loadingHistory.value || !hasMoreOlder.value) return
  const lr = range ?? chart.timeScale().getVisibleLogicalRange()
  if (!lr) return
  const barsBefore = barsBeforeVisibleRange(lr)
  if (!Number.isFinite(barsBefore)) return
  if (barsBefore < BARS_BEFORE_LOAD_MORE) {
    if (immediate) loadOlderHistory()
    else scheduleLoadOlderDebounced()
  }
}

function onVisibleLogicalRangeChanged(range) {
  if (!range || !candleSeries) return
  if (programmaticRangeDepth > 0) return
  tryScheduleLoadOlderFromVisibleRange(range)
  // 订单流头部统计跟随可见范围
  if (showOrderFlow.value) {
    orderFlowVisibleRange.value = range
  }
}

/** 分钟线等：部分 WebView 下逻辑区间回调稀疏，时间区间在拖动时更可靠 */
function onVisibleTimeRangeChanged() {
  if (programmaticRangeDepth > 0 || !candleSeries) return
  tryScheduleLoadOlderFromVisibleRange(null)
  if (showOrderFlow.value && chart) {
    const lr = chart.timeScale().getVisibleLogicalRange()
    if (lr) orderFlowVisibleRange.value = lr
  }
}

function startHistoryVisiblePoll() {
  stopHistoryVisiblePoll()
  historyVisiblePollTimer = setInterval(() => {
    tryScheduleLoadOlderFromVisibleRange(null, true)
  }, 400)
}

function stopHistoryVisiblePoll() {
  if (historyVisiblePollTimer) {
    clearInterval(historyVisiblePollTimer)
    historyVisiblePollTimer = null
  }
}

async function loadOlderHistory() {
  if (
    loadingHistory.value ||
    !hasMoreOlder.value ||
    !mergedRawRows.length ||
    !effectiveCode() ||
    !chart ||
    !candleSeries
  ) {
    return
  }
  const kltSnap = activeKlt.value
  const codeSnap = effectiveCode()
  const adjustSnap = adjustFlagForRequest.value
  const oldest = mergedRawRows[0]
  const end = formatEastMoneyEndFromOldest(oldest.day, kltSnap)
  if (!end) {
    hasMoreOlder.value = false
    return
  }
  loadingHistory.value = true
  const logical = chart.timeScale().getVisibleLogicalRange()
  const beforeCount = mergedRawRows.length
  try {
    const result = await GetStockKLinePageWithFallback(
      codeSnap,
      effectiveName() || '',
      kltSnap,
      HISTORY_PAGE_SIZE,
      end,
      adjustSnap,
    )
    if (kltSnap !== activeKlt.value || codeSnap !== effectiveCode() || adjustSnap !== adjustFlagForRequest.value) return
    const src = result?.source || ''
    if (src) activeDataSource.value = src
    const raw = result?.data
    const inc = Array.isArray(raw) ? raw : []
    if (!inc.length) {
      hasMoreOlder.value = false
      lastOlderHistoryEndTried = ''
      return
    }
    const merged = mergeKlineRows(mergedRawRows, inc)
    const added = merged.length - beforeCount
    if (added <= 0) {
      if (end === lastOlderHistoryEndTried) {
        hasMoreOlder.value = false
      } else {
        lastOlderHistoryEndTried = end
      }
      return
    }
    lastOlderHistoryEndTried = ''
    mergedRawRows = merged
    mergedRawRowsVersion.value++
    syncDefaultLatestPanelRow()
    withProgrammaticTimeRange(() => {
      applySeriesFromRaw()
      if (logical) {
        chart.timeScale().setVisibleLogicalRange({
          from: logical.from + added,
          to: logical.to + added,
        })
      }
    })
  } catch (e) {
    console.warn('[loadOlder] 请求异常', e, { code: codeSnap, klt: kltSnap, end })
    /* 网络/桥接异常：保留 hasMoreOlder，用户可继续拖动重试 */
  } finally {
    loadingHistory.value = false
  }
}

// ===== OKX WebSocket 实时行情（candle 频道推送，最快 1 秒/次） =====
/** 当前应订阅的 OKX K 线频道：channel|instId；非 OKX 或 OKX 不支持的周期为空串 */
const okxWSDesired = computed(() => {
  if (!isOKXCode.value) return ''
  const instId = okxInstIdFromCode(effectiveCode())
  const channel = okxKltCandleChannel(activeKlt.value)
  return instId && channel ? `${channel}|${instId}` : ''
})
let okxWSKey = ''
let offOKXMarketPush = null

/** 品种/周期变化时切换订阅（引用计数交给 okxMarketWS 统一管理） */
function syncOKXWS() {
  const next = okxWSDesired.value
  if (next === okxWSKey) return
  if (okxWSKey) {
    const [ch, id] = okxWSKey.split('|')
    unsubscribeOKXMarket(ch, id)
  }
  okxWSKey = next
  if (next) {
    const [ch, id] = next.split('|')
    subscribeOKXMarket(ch, id)
  }
}
watch(okxWSDesired, syncOKXWS, { immediate: true })

/** 毫秒时间戳 → CST 的 K 线 day 串（与后端 fetchFromOKX 的 Day 口径一致） */
function formatOKXPushDay(tsMs, intraday) {
  const d = new Date(tsMs + 8 * 3600 * 1000)
  const p = (n) => String(n).padStart(2, '0')
  const ymd = `${d.getUTCFullYear()}-${p(d.getUTCMonth() + 1)}-${p(d.getUTCDate())}`
  if (!intraday) return ymd
  return `${ymd} ${p(d.getUTCHours())}:${p(d.getUTCMinutes())}`
}

/** 收到 OKX WS 推送：仅处理当前品种+周期的进行中 K 线，直接合并到本地行集并重绘 */
function handleOKXMarketPush(msg) {
  if (!msg || !msg.candle || !isOKXCode.value) return
  const want = okxWSDesired.value
  if (!want) return
  const [wantChannel, wantInstId] = want.split('|')
  if (msg.channel !== wantChannel || msg.instId !== wantInstId) return
  if (!mergedRawRows.length || !candleSeries) return
  const c = msg.candle
  if (!(c.ts > 0)) return
  const bar = OKX_KLT_TO_BAR[String(activeKlt.value)] || ''
  const intraday = /(m|H)$/.test(bar)
  const day = formatOKXPushDay(c.ts, intraday)
  const pushedKey = sortKey(day)
  const lastRow = mergedRawRows[mergedRawRows.length - 1]
  const lastKey = lastRow ? sortKey(lastRow.day) : 0
  if (pushedKey < lastKey) return // 过期/乱序推送
  // 与上一根收盘对比算涨跌幅/振幅（与后端 fetchFromOKX 口径一致）
  const prevRow = pushedKey === lastKey ? mergedRawRows[mergedRawRows.length - 2] : lastRow
  const baseClose = prevRow ? Number(prevRow.close) : 0
  const changeValue = baseClose > 0 ? c.close - baseClose : 0
  const row = {
    day,
    open: String(c.open),
    high: String(c.high),
    low: String(c.low),
    close: String(c.close),
    volume: String(c.vol),
    amount: String(c.volCcy),
    changePercent: baseClose > 0 ? ((changeValue / baseClose) * 100).toFixed(2) : '',
    changeValue: baseClose > 0 ? String(changeValue) : '',
    amplitude: baseClose > 0 ? (((c.high - c.low) / baseClose) * 100).toFixed(2) : '',
  }
  if (pushedKey === lastKey) {
    mergedRawRows = [...mergedRawRows.slice(0, -1), row]
  } else {
    mergedRawRows = [...mergedRawRows, row]
  }
  mergedRawRowsVersion.value++
  syncDefaultLatestPanelRow()
  withProgrammaticTimeRange(() => applySeriesFromRaw())
}

async function refreshLatestPoll() {
  if (!effectiveCode() || !candleSeries) return
  // 10 秒节奏下，MAC 单次请求最长等 5 秒并可能继续走降级链，需防止两次轮询叠加
  if (pollInFlight) return
  pollInFlight = true
  const kltSnap = activeKlt.value
  const codeSnap = effectiveCode()
  const adjustSnap = adjustFlagForRequest.value
  try {
    const meta = INTERVALS.find((x) => x.klt === kltSnap) || INTERVALS[0]
    // OKX 兜底轮询只取最近一段，merging 时替换尾部即可
    const limit = isOKXCode.value ? OKX_POLL_LIMIT : meta.limit
    const result = await GetStockKLineWithFallback(
      codeSnap,
      effectiveName() || '',
      meta.klt,
      limit,
      adjustSnap,
    )
    if (codeSnap !== effectiveCode() || activeKlt.value !== kltSnap || adjustSnap !== adjustFlagForRequest.value) return
    const src = result?.source || ''
    if (src) activeDataSource.value = src
    const raw = result?.data
    const list = Array.isArray(raw) ? raw : []
    if (!list.length) return
    mergedRawRows = mergeRefreshWithLatest(mergedRawRows, list)
    mergedRawRowsVersion.value++
    syncDefaultLatestPanelRow()
    withProgrammaticTimeRange(() => applySeriesFromRaw())
  } catch {
    /* 静默，避免打断看盘 */
  } finally {
    pollInFlight = false
  }
}

function ensureChart() {
  if (!chartContainerRef.value || chart) return
  chart = createChart(chartContainerRef.value, {
    autoSize: true,
    height: props.chartHeight,
    // 嵌入滚动页签时把滚轮让给页面滚动（缩放改用拖拽/坐标轴）
    ...(props.wheelPanPage ? {
      handleScroll: { mouseWheel: false, pressedMouseMove: true, horzTouchDrag: true, vertTouchDrag: false },
      handleScale: { mouseWheel: false, pinch: true, axisPressedMouseMove: true, axisDoubleClickReset: true },
    } : {}),
    ...chartThemeOptions(props.darkTheme),
  })
  candleSeries = chart.addSeries(CandlestickSeries, {
    upColor: '#ef5350',
    downColor: '#26a69a',
    borderVisible: false,
    wickUpColor: '#ef5350',
    wickDownColor: '#26a69a',
  })
  volSeries = chart.addSeries(
    HistogramSeries,
    {
      priceFormat: { type: 'volume' },
      priceScaleId: 'vol',
      color: 'rgba(38, 166, 154, 0.35)',
    },
    0,
  )
  chart.priceScale('vol').applyOptions({
    scaleMargins: { top: 0.82, bottom: 0 },
  })
  candleSeries.priceScale().applyOptions({
    scaleMargins: { top: 0.06, bottom: 0.22 },
  })
  logicalRangeHandler = onVisibleLogicalRangeChanged
  chart.timeScale().subscribeVisibleLogicalRangeChange(logicalRangeHandler)
  visibleTimeRangeHandler = onVisibleTimeRangeChanged
  chart.timeScale().subscribeVisibleTimeRangeChange(visibleTimeRangeHandler)
  startHistoryVisiblePoll()
  crosshairMoveHandler = (param) => {
    lastCrosshairPoint = param && param.point != null ? param.point : null
    handleChartCrosshairMove(param)
    if (param.point === undefined) {
      hoverRawRow.value = null
      clearLongPriceLinePaneCursor()
      if (showChip.value) updateChipFromHover()
      updateChipDistHover(null)
      updateVpvrHover(null)
      orderFlowHoverBucket.value = null
      return
    }
    refreshLongPriceLineCursorFromCrosshair(param)
    refreshWavePointCursor(param)
    if (param.time === undefined) {
      hoverRawRow.value = null
      if (showChip.value) updateChipFromHover()
      updateChipDistHover(null)
      updateVpvrHover(null)
      orderFlowHoverBucket.value = null
      return
    }
    const bar = param.seriesData.get(candleSeries)
    if (!bar) {
      hoverRawRow.value = null
      if (showChip.value) updateChipFromHover()
      updateChipDistHover(null)
      updateVpvrHover(null)
      orderFlowHoverBucket.value = null
      return
    }
    hoverRawRow.value = findRawRowByChartTime(param.time)
    if (showChip.value) updateChipFromHover()
    updateChipDistHover(param.time)
    updateVpvrHover(param.time)
    // 悬停 K 柱的订单流明细（头部统计条切换显示）
    if (showOrderFlow.value) orderFlowHoverBucket.value = orderFlowBucketForRawRow(hoverRawRow.value)
  }
  chart.subscribeCrosshairMove(crosshairMoveHandler)
  chartClickHandler = (param) => {
    if (handleChartClick(param)) return
    handleLongChartClick(param)
  }
  chart.subscribeClick(chartClickHandler)
  if (showMeasure.value) ensureMeasurePrimitive()
  if (showWave.value) ensureWavePrimitive()
  syncLongPositionPriceLines()
  nextTick(() => {
    attachLongPriceLineDragListeners()
    attachWavePanePointerDown()
  })
}

async function loadData() {
  // 取数优先级：快捷指数覆盖 > props.code > internalCode（自选列表 fallback）；都空时 resolve 自选列表
  const emCode = quickIndexCode.value || props.code || internalCode.value
  const emName = quickIndexName.value || props.stockName || internalName.value
  if (!emCode) {
    // props 和 internal 都空，resolve 自选列表
    const ok = await resolveFirstFollowedStock()
    if (!ok) {
      mergedRawRows = []
      mergedRawRowsVersion.value++
      syncDefaultLatestPanelRow()
      hasMoreOlder.value = true
      lastOlderHistoryEndTried = ''
      candleSeries?.setData([])
      volSeries?.setData([])
      syncLongPositionPriceLines()
      chipItems.value = []
      chipMeta.value = { avgCost: 0, profitRatio: 0, current: 0, hoverDate: '', minPrice: 0, maxPrice: 0 }
      return
    }
    // resolve 成功，用新赋值的 internalCode/internalName 继续
    return loadDataWithCode(internalCode.value, internalName.value)
  }
  return loadDataWithCode(emCode, emName)
}

/** 真正的加载流程：参数 code 必为东财格式（如 000001.SZ），name 可为空 */
async function loadDataWithCode(code, name) {
  loading.value = true
  errorText.value = ''
  mergedRawRows = []
  mergedRawRowsVersion.value++
  syncDefaultLatestPanelRow()
  hasMoreOlder.value = true
  lastOlderHistoryEndTried = ''
  try {
    const meta = INTERVALS.find((x) => x.klt === activeKlt.value) || INTERVALS[0]
    const result = await GetStockKLineWithFallback(
      code,
      name || '',
      meta.klt,
      meta.limit,
      adjustFlagForRequest.value,
    )
    const src = result?.source || ''
    activeDataSource.value = src
    const raw = result?.data
    const list = Array.isArray(raw) ? raw : []
    ensureChart()
    mergedRawRows = mergeKlineRows([], list)
    mergedRawRowsVersion.value++
    syncDefaultLatestPanelRow()
    const { candles } = toSeriesData(mergedRawRows)
    if (!candles.length) {
      errorText.value = isBinanceCode.value
        ? (src === 'binance-futures-invalid-symbol'
            ? '币安合约代码无效（示例：bn:BTCUSDT）'
            : '币安合约数据不可达：请在「设置 → 币安合约代理」中配置专用代理后重试')
        : isBitgetCode.value
          ? (src === 'bitget-futures-invalid-symbol'
              ? '美股永续合约代码无效（示例：bt:AAPLUSDT）'
              : '美股永续合约数据不可达：请在「设置 → Bitget合约代理」中配置专用代理后重试')
          : isOKXCode.value
            ? 'OKX 行情数据不可达：请在「设置 → 币安合约代理」中配置代理后重试（OKX 与币安共用该代理）'
            : '暂无 K 线数据（如 600519.SH、000001.SZ、00700.HK、AAPL.US）'
      candleSeries?.setData([])
      volSeries?.setData([])
      syncIndicators()
      syncLongPositionPriceLines()
      return
    }
    withProgrammaticTimeRange(() => {
      applySeriesFromRaw()
      applyDefaultVisibleRange()
    })

    if (showChip.value) {
      updateChipFromHover()
    } else {
      chipItems.value = []
    }
  } catch (e) {
    errorText.value = String(e?.message || e)
  } finally {
    loading.value = false
  }
}

function onSelectKlt(klt) {
  activeKlt.value = klt
}

const toggleMA = makeToggle(showMA, syncIndicators)
const toggleBOLL = makeToggle(showBOLL, syncIndicators)
const toggleOBV = makeToggle(showOBV, syncIndicators)
const toggleMACD = makeToggle(showMACD, syncIndicators)
const toggleKDJ = makeToggle(showKDJ, syncIndicators)
const toggleRSI = makeToggle(showRSI, syncIndicators)
const toggleATR = makeToggle(showATR, syncIndicators)
const toggleVWAP = makeToggle(showVWAP, syncIndicators)
const toggleMFI = makeToggle(showMFI, syncIndicators)
const toggleKAMA = makeToggle(showKAMA, syncIndicators)
const toggleKeltner = makeToggle(showKeltner, syncIndicators)
const toggleSupertrend = makeToggle(showSupertrend, syncIndicators)
const toggleChandelier = makeToggle(showChandelier, syncIndicators)
const toggleSSL = makeToggle(showSSL, syncIndicators)
const toggleEMA = makeToggle(showEMA, syncIndicators)
const toggleIchimoku = makeToggle(showIchimoku, syncIndicators)
const toggleCCI = makeToggle(showCCI, syncIndicators)
const toggleTTMSqueeze = makeToggle(showTTMSqueeze, syncIndicators)
const toggleSAR = makeToggle(showSAR, syncIndicators)
const toggleDonchian = makeToggle(showDonchian, syncIndicators)
const toggleADX = makeToggle(showADX, syncIndicators)
const toggleWilliamsR = makeToggle(showWilliamsR, syncIndicators)
const toggleStochRSI = makeToggle(showStochRSI, syncIndicators)
const toggleCMF = makeToggle(showCMF, syncIndicators)
const toggleAroon = makeToggle(showAroon, syncIndicators)
const toggleCMO = makeToggle(showCMO, syncIndicators)
const toggleForceIndex = makeToggle(showForceIndex, syncIndicators)
const togglePivot = makeToggle(showPivot, syncIndicators)
const toggleDEMA = makeToggle(showDEMA, syncIndicators)
const toggleZigZag = makeToggle(showZigZag, syncIndicators)
const toggleSATS = makeToggle(showSATS, syncIndicators)
const toggleAvgAmp = makeToggle(showAvgAmp, syncIndicators)
const toggleAlligator = makeToggle(showAlligator, syncIndicators)
const toggleAO = makeToggle(showAO, syncIndicators)
const toggleHullMA = makeToggle(showHullMA, syncIndicators)
const toggleAD = makeToggle(showAD, syncIndicators)
const toggleTRIX = makeToggle(showTRIX, syncIndicators)
const toggleTRIXSlope = makeToggle(showTRIXSlope, syncIndicators)
const toggleROC = makeToggle(showROC, syncIndicators)
const toggleFractal = makeToggle(showFractal, syncIndicators)
const toggleCHOP = makeToggle(showCHOP, syncIndicators)
const toggleElderRay = makeToggle(showElderRay, syncIndicators)
const toggleChaikinOsc = makeToggle(showChaikinOsc, syncIndicators)
const toggleVWAPBands = makeToggle(showVWAPBands, syncIndicators)
const toggleMassIndex = makeToggle(showMassIndex, syncIndicators)
const toggleUlcerIndex = makeToggle(showUlcerIndex, syncIndicators)
const toggleCoppock = makeToggle(showCoppock, syncIndicators)
const toggleTEMA = makeToggle(showTEMA, syncIndicators)
const toggleTEMASlope = makeToggle(showTEMASlope, syncIndicators)
const toggleSMI = makeToggle(showSMI, syncIndicators)
const toggleSignalRatio = makeToggle(showSignalRatio, syncIndicators)
const toggleSMC = makeToggle(showSMC, syncIndicators)
const toggleFVG = makeToggle(showFVG, syncFvgPrimitive)
const toggleSrChannel = makeToggle(showSrChannel, syncIndicators)
const toggleLiquidity = makeToggle(showLiquidity, syncIndicators)
const toggleVixFix = makeToggle(showVixFix, syncIndicators)
const toggleBias = makeToggle(showBias, syncIndicators)
const toggleCandlePatterns = makeToggle(showCandlePatterns, syncIndicators)
const toggleFalseBreak = makeToggle(showFalseBreak, syncIndicators)
const toggleRsiSwing = makeToggle(showRsiSwing, syncIndicators)
const toggleExhaustion = makeToggle(showExhaustion, syncIndicators)
const toggleDoubleReversal = makeToggle(showDoubleReversal, syncIndicators)
const toggleRS = makeToggle(showRS, syncIndicators)
const toggleChipProfit = makeToggle(showChipProfit, syncIndicators)
const toggleMtfScore = makeToggle(showMtfScore, syncIndicators)

const { rsBenchCloseMap } = useKlineRsBenchmark({
  showRS,
  activeKlt,
  getCode: () => quickIndexCode.value || props.code || internalCode.value,
  adjustFlagForRequest,
  syncIndicators: () => syncIndicators(),
})
const toggleVolumeProfile = makeToggle(showVolumeProfile, syncVolumeProfilePrimitive)
const toggleTDSequential = makeToggle(showTDSequential, syncTDSequentialPrimitive)
const toggleBBI = makeToggle(showBBI, syncBBISeries)
const toggleLimitLines = makeToggle(showLimitLines, syncLimitPriceLines)
const toggleDivergence = makeToggle(showDivergence, syncDivergencePrimitive)
const toggleBuySell = makeToggle(showBuySell, () => {
  // 在点击手势内预热音频上下文，规避浏览器自动播放策略对后续轮询响铃的拦截
  primeAlertAudio()
  syncBuySellPrimitive()
})
/** 切换买卖点提示音；开启时试听一声以便确认音量/设备正常 */
function toggleBuySellAlertSound() {
  buySellAlertSound.value = !buySellAlertSound.value
  if (buySellAlertSound.value) {
    primeAlertAudio()
    playBuySellAlertTone('buy')
    warnIfAudioNotReady('买卖点提示音')
  }
}
const toggleTemaTurn = makeToggle(showTemaTurn, () => {
  // 同买卖点：在点击手势内预热音频上下文，保证后续轮询触发的响铃能出声
  primeAlertAudio()
  syncTemaTurnPrimitive()
})
/** 切换「T确」提示音；开启时试听一声以便确认音量/设备正常 */
function toggleTemaTurnAlertSound() {
  temaTurnAlertSound.value = !temaTurnAlertSound.value
  if (temaTurnAlertSound.value) {
    primeAlertAudio()
    playTemaConfirmAlertTone('buy')
    warnIfAudioNotReady('T确提示音')
  }
}
const toggleHullTurn = makeToggle(showHullTurn, () => {
  primeAlertAudio()
  syncHullTurnPrimitive()
})
function toggleHullTurnAlertSound() {
  hullTurnAlertSound.value = !hullTurnAlertSound.value
  if (hullTurnAlertSound.value) {
    primeAlertAudio()
    playTemaConfirmAlertTone('buy')
    warnIfAudioNotReady('H确提示音')
  }
}
function onMonitorSettingsChanged() {
  syncBuySellPrimitive()
}
const chartBuySellScoreLabel = computed(() => buySellScoreLabel.value)
/** 循环切换买卖点共振阈值：灵敏 → 标准 → 严格。只改图表自己的档位，监控池灵敏度不受影响。 */
function cycleBuySellScore() {
  const i = BUY_SELL_SCORE_OPTIONS.findIndex(o => o.value === buySellMinScore.value)
  buySellMinScore.value = BUY_SELL_SCORE_OPTIONS[(i + 1) % BUY_SELL_SCORE_OPTIONS.length].value
  syncBuySellPrimitive()
}
const toggleWeisWave = makeToggle(showWeisWave, syncIndicators)
const toggleSessionVwap = makeToggle(showSessionVwap, syncIndicators)
const toggleAnchoredVwap = makeToggle(showAnchoredVwap, syncIndicators)
const toggleVolMa = makeToggle(showVolMa, syncIndicators)
const toggleTurnover = makeToggle(showTurnover, syncIndicators)
const toggleOpenRange = makeToggle(showOpenRange, syncIndicators)
const toggleAutoFib = makeToggle(showAutoFib, syncIndicators)
const toggleBollStats = makeToggle(showBollStats, syncIndicators)
const toggleNatr = makeToggle(showNatr, syncIndicators)
const toggleGaps = makeToggle(showGaps, syncIndicators)
const toggleFisher = makeToggle(showFisher, syncIndicators)
const toggleWaveTrend = makeToggle(showWaveTrend, syncIndicators)
const toggleQQE = makeToggle(showQQE, syncIndicators)
const toggleFunding = makeToggle(showFunding, syncIndicators)
const toggleOpenInterest = makeToggle(showOpenInterest, syncIndicators)
/** 切换背离指标源（RSI/MACD/KDJ），重新检测+重绘 */
function setDivergenceSource(src) {
  if (divergenceSource.value === src) return
  divergenceSource.value = src
  syncDivergencePrimitive()
}
function pricePropToInputStr(v) {
  if (v == null) return ''
  return String(v).trim()
}

watch(
  () => [props.longEntryPrice, props.longStopLossPrice, props.longTakeProfitPrice, props.costPrice],
  ([e, s, t, c]) => {
    let needReleaseSuppress = false
    if (e !== undefined) {
      const se = pricePropToInputStr(e)
      if (se !== longEntryStr.value) {
        suppressLongPriceEmit.value = true
        needReleaseSuppress = true
        longEntryStr.value = se
      }
    }
    if (s !== undefined) {
      const ss = pricePropToInputStr(s)
      if (ss !== longStopStr.value) {
        suppressLongPriceEmit.value = true
        needReleaseSuppress = true
        longStopStr.value = ss
      }
    }
    if (t !== undefined) {
      const st = pricePropToInputStr(t)
      if (st !== longTakeProfitStr.value) {
        suppressLongPriceEmit.value = true
        needReleaseSuppress = true
        longTakeProfitStr.value = st
      }
    }
    if (c !== undefined) {
      const sc = pricePropToInputStr(c)
      if (sc !== longCostStr.value) {
        suppressLongPriceEmit.value = true
        needReleaseSuppress = true
        longCostStr.value = sc
      }
    }
    if (needReleaseSuppress) {
      nextTick(() => {
        suppressLongPriceEmit.value = false
      })
    }
    const hasPrice = Number.isFinite(parseNumStr(longEntryStr.value)) || Number.isFinite(parseNumStr(longStopStr.value)) || Number.isFinite(parseNumStr(longTakeProfitStr.value)) || Number.isFinite(parseNumStr(longCostStr.value))
    if (hasPrice) {
      showLongPosition.value = true
      nextTick(() => {
        syncLongPositionPriceLines()
      })
    }
  },
  { immediate: true },
)

watch(longEntryStr, (v) => {
  if (suppressLongPriceEmit.value) return
  emit('update:longEntryPrice', v)
})
watch(longStopStr, (v) => {
  if (suppressLongPriceEmit.value) return
  emit('update:longStopLossPrice', v)
})
watch(longTakeProfitStr, (v) => {
  if (suppressLongPriceEmit.value) return
  emit('update:longTakeProfitPrice', v)
})
watch(longCostStr, (v) => {
  if (suppressLongPriceEmit.value) return
  emit('update:costPrice', v)
})

onMounted(() => {
  // 挂载时即拉取所属板块/概念（通达信 MAC），切换标的时由 watch(displayCode) 触发
  loadBoardQuotes()
  try {
    sidebarCollapsed.value = localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === '1'
  } catch {}
  // 任意交互即预热音频上下文（自动播放策略要求手势后才能出声），并持续在手势中恢复
  window.addEventListener('pointerdown', primeAlertAudioOnGesture)
  window.addEventListener('keydown', primeAlertAudioOnGesture)
  window.addEventListener('signal-monitor-settings', onMonitorSettingsChanged)
  // OKX 行情 WebSocket 推送监听（单例分发，组件销毁时注销）
  offOKXMarketPush = onOKXMarketPush(handleOKXMarketPush)
  nextTick(() => {
    ensureChart()
    loadData()
    setupPoll()
    refreshFollowStatus()
    maybeResolveStockName()
  })
})

onBeforeUnmount(() => {
  window.removeEventListener('pointerdown', primeAlertAudioOnGesture)
  window.removeEventListener('keydown', primeAlertAudioOnGesture)
  window.removeEventListener('signal-monitor-settings', onMonitorSettingsChanged)
  if (offOKXMarketPush) {
    offOKXMarketPush()
    offOKXMarketPush = null
  }
  if (okxWSKey) {
    const [ch, id] = okxWSKey.split('|')
    unsubscribeOKXMarket(ch, id)
    okxWSKey = ''
  }
  disposeChart()
  // 注意：AI 分析流监听在模块级单例（aiAnalysisStore），组件销毁不注销——
  // 后台分析继续进行，重新打开面板自动恢复状态与输出
})

watch(
  () => props.code,
  () => {
    // 外部切换标的时清除快捷指数覆盖，避免旧覆盖压住新 code；props.code 一旦有新值就覆盖 internal fallback
    if (quickIndexKey.value) {
      quickIndexKey.value = ''
      quickIndexCode.value = ''
      quickIndexName.value = ''
    }
    if (props.code) {
      internalCode.value = ''
      internalName.value = ''
    }
    hoverRawRow.value = null
    clearAllMeasure()
    clearAllWave()
    loadData()
    setupPoll()
    refreshFollowStatus()
    maybeResolveStockName()
  },
)

// 4H / 8H 为合约专属周期：切到非合约标的（A股/港股/美股等）时回落日K，避免请求不支持的周期
watch(
  displayCode,
  (code) => {
    if (/^(ok:|bn:|bt:)/i.test(String(code || '').trim())) return
    const meta = INTERVALS.find((it) => it.klt === activeKlt.value)
    if (meta?.contractsOnly) activeKlt.value = '101'
  },
  { immediate: true, flush: 'sync' },
)

watch(activeKlt, () => {
  hoverRawRow.value = null
  clearAllMeasure()
  clearAllWave()
  clearDrawingTool()
  clearAllDrawings()
  chart?.applyOptions(chartThemeOptions(props.darkTheme))
  loadData()
  setupPoll()
})


// 切换复权类型时重新加载（仅日K类周期有效，分时周期 adjustFlag 为空串不影响数据）
watch(activeAdjust, () => {
  if (!DAILY_LIKE_KLT.has(activeKlt.value)) return
  hoverRawRow.value = null
  loadData()
})

// 代码切换时（调用方未用 :key 重建组件的防御性处理）按 ETF/港股/中证指数/海外指数/币安合约/美股永续/OKX 规则重置复权默认值
watch(() => props.code, () => {
  const next = (isEtfCode.value || isHkCode.value || isCsiIndexCode.value || isGlobalIndexCode.value || isBinanceCode.value || isBitgetCode.value || isOKXCode.value) ? 'none' : DEFAULT_ADJUST
  if (activeAdjust.value !== next) {
    activeAdjust.value = next
  }
})

watch(
  () => props.darkTheme,
  (d) => {
    chart?.applyOptions(chartThemeOptions(d))
  },
)

// K线数据到达（loadData/轮询 bump mergedRawRowsVersion）后，订单流窗格展开时按当前周期重聚合；
// loadOrderFlow 内部有窗口签名去重（60s 内相同窗口不重复拉取），轮询高频 bump 不会造成请求风暴
watch(mergedRawRowsVersion, () => {
  if (showOrderFlow.value) loadOrderFlow()
})

watch(
  () => props.chartHeight,
  () => {
    nextTick(() => {
      const container = chartContainerRef.value
      if (chart && container) {
        chart.resize(container.clientWidth, container.clientHeight)
      }
    })
  },
)

watch(
  () => props.realtimeIntervalMs,
  () => setupPoll(),
)

// 数据源变化会改变实际轮询间隔（通达信MAC→10秒），需重建定时器
watch(activeDataSource, () => setupPoll())


</script>

<template>
  <div
    class="lw-kline-root"
    :class="{ 'lw-kline--dark': darkTheme }"
    :style="{ height: typeof chartHeight === 'string' ? chartHeight : chartHeight + 'px' }"
  >
    <div class="lw-kline-body">
      <KlineIndicatorSidebar
        :collapsed="sidebarCollapsed"
        :dark-theme="darkTheme"
        :is-crypto="isBinanceCode || isBitgetCode || isOKXCode"
        :show-chip-button="SHOW_CHIP_TOOLBAR_BUTTON"
        :show-order-flow-button="orderFlowAvailable"
        :show-chip-dist-button="orderFlowAvailable"
        :indicator-tips="indicatorTips"
        :states="indicatorStates"
        :divergence-source="divergenceSource"
        :tema-turn-alert-sound="temaTurnAlertSound"
        :hull-turn-alert-sound="hullTurnAlertSound"
        :buy-sell-score-label="chartBuySellScoreLabel"
        :buy-sell-alert-sound="buySellAlertSound"
        :smc-alert-sound="smcParams.alertSound !== false"
        @toggle-sidebar="toggleSidebar"
        @toggle-indicator="onToggleIndicator"
        @cycle-divergence-source="setDivergenceSource(divergenceSource === 'rsi' ? 'macd' : divergenceSource === 'macd' ? 'kdj' : 'rsi')"
        @toggle-tema-sound="toggleTemaTurnAlertSound"
        @toggle-hull-sound="toggleHullTurnAlertSound"
        @cycle-buysell-score="cycleBuySellScore"
        @toggle-buysell-sound="toggleBuySellAlertSound"
        @open-smc-settings="smcParamShow = true"
        @toggle-smc-sound="toggleSmcAlertSound"
      />
      <div class="lw-kline-main">
        <KlineToolbar
          :dark-theme="darkTheme"
          :display-code="displayCode"
          :display-name="displayName"
          :board-view-code="boardViewCode"
          :board-view-name="boardViewName"
          :display-industry="displayIndustry"
          :display-concepts="displayConcepts"
          :extra-concept-count="extraConceptCount"
          :all-concepts-text="allConceptsText"
          :pct-for="pctFor"
          :pct-text-for="pctTextFor"
          :tag-type-for="tagTypeFor"
          :is-followed="isFollowed"
          :follow-loading="followLoading"
          :follow-group-options="followGroupOptions"
          :quick-index-key="quickIndexKey"
          :active-klt="activeKlt"
          :active-adjust="activeAdjust"
          :show-adjust="DAILY_LIKE_KLT.has(activeKlt) && !isEtfCode && !isBinanceCode && !isBitgetCode && !isOKXCode"
          :show-long-position="showLongPosition"
          :show-measure="showMeasure"
          :show-wave="showWave"
          :wave-mode="waveMode"
          :drawing-tool-options="drawingToolOptions"
          :drawing-active-tool="drawingActiveTool"
          :drawing-active-tool-label="drawingActiveToolLabel"
          :drawing-total-count="drawingTotalCount"
          :long-entry-str="longEntryStr"
          :long-stop-str="longStopStr"
          :long-take-profit-str="longTakeProfitStr"
          :long-click-pick-enabled="longClickPickEnabled"
          :long-focus-chart-hint="longFocusChartHint"
          :long-click-next-label="longClickNextLabel"
          :long-position-hint="longPositionHint"
          @exit-board-view="exitBoardView"
          @board-tag-click="onBoardTagClick"
          @follow-select="handleFollowSelect"
          @unfollow="unfollowStock"
          @open-ai="aiDrawerRef?.open()"
          @quick-index-select="onQuickIndexSelect"
          @select-klt="onSelectKlt"
          @update:active-adjust="v => activeAdjust = v"
          @toggle-long-position="toggleLongPosition"
          @toggle-measure="toggleMeasure"
          @toggle-wave="toggleWave"
          @update:wave-mode="setWaveMode"
          @drawing-tool-select="onDrawingToolSelect"
          @clear-drawings="clearAllDrawings"
          @update:long-entry-str="v => longEntryStr = v"
          @update:long-stop-str="v => longStopStr = v"
          @update:long-take-profit-str="v => longTakeProfitStr = v"
          @long-price-focus="onLongPriceInputFocus"
          @long-price-blur="onLongPriceInputBlur"
          @fill-long-entry="fillLongEntryFromLatestClose"
          @toggle-long-click-pick="toggleLongClickPick"
          @reset-long-click="resetLongClickSequence"
        >
          <template #quick-trade>
            <KlineQuickTradeBar
              :code="displayCode"
              :dark-theme="darkTheme"
              :entry-price="longEntryStr"
              :stop-price="longStopStr"
              :take-profit-price="longTakeProfitStr"
              :latest-price="quickTradeLatestPrice"
            />
          </template>
        </KlineToolbar>
        <KlineCrosshairStrip
          :panel="crosshairPanel"
          :title-quote="titleQuote"
          :loading="loading"
          :dark-theme="darkTheme"
        />
        <div
          v-if="showSMC && smcDisplayInfo"
          class="lw-kline-smc-card"
        >
          <span class="lw-kline-smc-card__title">SMC 共振</span>
          <span v-if="smcDisplayInfo.hoverDay" class="lw-kline-smc-card__time">{{ smcDisplayInfo.hoverDay }}</span>
          <span
            class="lw-kline-smc-card__bias"
            :class="smcDisplayInfo.side === 'buy' ? 'is-buy' : smcDisplayInfo.side === 'sell' ? 'is-sell' : 'is-neutral'"
          >{{ smcDisplayInfo.side === 'buy' ? `偏多 ${smcDisplayInfo.bullScore}` : smcDisplayInfo.side === 'sell' ? `偏空 ${smcDisplayInfo.bearScore}` : `中性 多${smcDisplayInfo.bullScore}/空${smcDisplayInfo.bearScore}` }}</span>
          <template v-if="smcDisplayInfo.entry">
            <span class="lw-kline-smc-card__levels">
              入场 {{ smcDisplayInfo.entry.toFixed(priceDecimalsFor(smcDisplayInfo.entry)) }}
              · 止损 {{ smcDisplayInfo.stop.toFixed(priceDecimalsFor(smcDisplayInfo.stop)) }}
              · 止盈 {{ smcDisplayInfo.tp1.toFixed(priceDecimalsFor(smcDisplayInfo.tp1)) }}
            </span>
            <NButton size="tiny" secondary @click="applySmcLevelsToPriceLines">填入价位线</NButton>
          </template>
          <span v-if="smcDisplayInfo.reasons?.length" class="lw-kline-smc-card__reasons">{{ smcDisplayInfo.reasons.join(' · ') }}</span>
          <span v-if="htfSmc" class="lw-kline-smc-card__htf">高周期 {{ htfSmc.label }} {{ htfSmc.trend > 0 ? '偏多' : htfSmc.trend < 0 ? '偏空' : '中性' }}</span>
        </div>
        <KlineSignalSummary
          v-if="indicatorSignalSummary"
          :summary="indicatorSignalSummary"
          :dark-theme="darkTheme"
        />
        <NText v-if="errorText" type="error" style="font-size: 12px">{{ errorText }}</NText>
        <div class="lw-kline-chart-wrap">
          <div
            ref="chartContainerRef"
            class="lw-kline-chart"
          />
          <KlineChipPanel
            v-if="showChip"
            :dark-theme="darkTheme"
            :items="chipItems"
            :meta="chipMeta"
            :has-rows="mergedRawRows.length > 0"
          />
        </div>
        <KlineOrderFlowBar
          v-if="showOrderFlow"
          :dark-theme="darkTheme"
          :derived="orderFlowDerived"
          :hover-bucket="orderFlowHoverBucket"
          :summary="orderFlowSummary"
          :loading="orderFlowLoading"
          :error="orderFlowError"
          :alert-sound="orderFlowAlertSound"
          @set-derived="setOrderFlowDerived"
          @toggle-alert-sound="toggleOrderFlowAlertSound"
          @open-heatmap="openOrderFlowHeatmap"
          @collapse="toggleOrderFlow"
        />
      </div>
    </div>
  </div>
  <NModal v-model:show="smcParamShow" preset="card" title="SMC 参数设置" style="width: 460px; text-align: left">
    <div class="lw-kline-smc-form">
      <div class="lw-kline-smc-form__row">
        <span>内部结构长度</span>
        <NInputNumber v-model:value="smcParams.internalLen" :min="2" :max="30" :step="1" size="small" style="width: 120px" />
      </div>
      <div class="lw-kline-smc-form__row">
        <span>摆动结构长度</span>
        <NInputNumber v-model:value="smcParams.swingLen" :min="5" :max="120" :step="1" size="small" style="width: 120px" />
      </div>
      <div class="lw-kline-smc-form__row">
        <span>EQ 容差（ATR 倍数）</span>
        <NInputNumber v-model:value="smcParams.eqAtrMult" :min="0.03" :max="0.6" :step="0.03" size="small" style="width: 120px" />
      </div>
      <div class="lw-kline-smc-form__row">
        <span>信号评分门槛</span>
        <NInputNumber v-model:value="smcParams.minScore" :min="40" :max="90" :step="5" size="small" style="width: 120px" />
      </div>
      <div class="lw-kline-smc-form__row">
        <span>显示内部结构</span>
        <NButton size="tiny" :type="smcParams.showInternal !== false ? 'primary' : 'default'" @click="smcParams.showInternal = smcParams.showInternal === false">{{ smcParams.showInternal !== false ? '开' : '关' }}</NButton>
      </div>
      <div class="lw-kline-smc-form__row">
        <span>显示 B/S 信号</span>
        <NButton size="tiny" :type="smcParams.showSignals !== false ? 'primary' : 'default'" @click="smcParams.showSignals = smcParams.showSignals === false">{{ smcParams.showSignals !== false ? '开' : '关' }}</NButton>
      </div>
      <div class="lw-kline-smc-form__row">
        <span>高周期共振</span>
        <NButton size="tiny" :type="smcParams.htf !== false ? 'primary' : 'default'" @click="smcParams.htf = smcParams.htf === false">{{ smcParams.htf !== false ? '开' : '关' }}</NButton>
      </div>
      <div class="lw-kline-smc-form__row">
        <span>信号提示音</span>
        <NButton size="tiny" :type="smcParams.alertSound !== false ? 'primary' : 'default'" @click="toggleSmcAlertSound">{{ smcParams.alertSound !== false ? '开' : '关' }}</NButton>
      </div>
    </div>
    <template #footer>
      <NFlex justify="end">
        <NButton size="small" type="primary" @click="smcParamShow = false">完成</NButton>
      </NFlex>
    </template>
  </NModal>
  <NModal v-model:show="addGroupShow" title="新建分组" style="width: 360px; text-align: left" preset="card">
    <NInput
      v-model:value="addGroupName"
      placeholder="请输入分组名称"
      @keyup.enter="saveAddGroup"
    />
    <template #footer>
      <NFlex justify="end" :size="8">
        <NButton size="small" type="primary" @click="saveAddGroup">保存</NButton>
        <NButton size="small" @click="addGroupShow = false">取消</NButton>
      </NFlex>
    </template>
  </NModal>
  <KlineOrderFlowHeatmap
    :show="showOrderFlowHeatmap"
    :data="orderFlowHeatmapData"
    @update:show="v => showOrderFlowHeatmap = v"
  />
  <KlineAiDrawer
    ref="aiDrawerRef"
    :dark-theme="darkTheme"
    :current-code="displayCode"
    :current-name="displayName || internalName || ''"
    :mismatch-name="internalName || stockName || code"
    :empty-label="displayName || displayCode"
    :build-prompt="buildAiPrompt"
  />
</template>

<style scoped>
.lw-kline-root {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  overflow: hidden;
  box-sizing: border-box;
  --wails-draggable: no-drag;
}
.lw-kline-body {
  display: flex;
  width: 100%;
  height: 100%;
  min-height: 0;
  gap: 8px;
  align-items: stretch;
}
/* 过长的英文指标名省略显示，悬停有完整说明 */
.lw-kline-sidebar .lw-kline-sidebar__group :deep(.n-button__content) {
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lw-kline-main {
  flex: 1 1 0;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 6px;
  overflow: hidden;
}
.lw-kline-chart {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  min-height: 0;
  height: 100%;
  position: relative;
  touch-action: none;
  box-sizing: border-box;
}

.lw-kline-chart-wrap {
  width: 100%;
  flex: 1 1 0;
  display: flex;
  gap: 10px;
  align-items: stretch;
  min-width: 0;
  min-height: 0;
  overflow: hidden;
}
.lw-kline--dark .lw-kline-chart {
  border-radius: 4px;
  border: 1px solid #27272a;
}
.lw-kline-root:not(.lw-kline--dark) .lw-kline-chart {
  border-radius: 4px;
  border: 1px solid #e2e8f0;
}

/* SMC 共振评分卡片 */
.lw-kline-smc-card {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 4px 10px;
  padding: 4px 8px;
  border-radius: 4px;
  font-size: 12px;
  line-height: 1.4;
  background: rgba(148, 163, 184, 0.1);
  border: 1px solid rgba(148, 163, 184, 0.25);
}
.lw-kline-smc-card__title {
  font-weight: 600;
}
.lw-kline-smc-card__bias {
  font-weight: 600;
  padding: 0 6px;
  border-radius: 3px;
}
.lw-kline-smc-card__bias.is-buy {
  color: #ef5350;
  background: rgba(239, 83, 80, 0.14);
}
.lw-kline-smc-card__bias.is-sell {
  color: #26a69a;
  background: rgba(38, 166, 154, 0.14);
}
.lw-kline-smc-card__bias.is-neutral {
  color: #94a3b8;
  background: rgba(148, 163, 184, 0.16);
}
.lw-kline-smc-card__scores,
.lw-kline-smc-card__levels,
.lw-kline-smc-card__reasons,
.lw-kline-smc-card__htf {
  opacity: 0.9;
}
.lw-kline-smc-card__time {
  padding: 0 6px;
  border-radius: 3px;
  color: #38bdf8;
  background: rgba(56, 189, 248, 0.14);
  font-variant-numeric: tabular-nums;
}
.lw-kline-smc-form {
  display: flex;
  flex-direction: column;
  gap: 10px;
}
.lw-kline-smc-form__row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  font-size: 13px;
}
</style>

