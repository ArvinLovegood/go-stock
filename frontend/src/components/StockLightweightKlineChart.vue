<script setup>
import { GetStockEastMoneyKLine, GetStockEastMoneyKLinePage, GetStockKLineWithFallback, GetStockKLinePageWithFallback, Follow, UnFollow, GetFollowList, GetGroupList, AddStockGroup, AddGroup } from '../../wailsjs/go/main/App'
import { EventsEmit } from '../../wailsjs/runtime'
import {
  CandlestickSeries,
  createChart,
  createSeriesMarkers,
  HistogramSeries,
  LineSeries,
  LineStyle,
  MismatchDirection,
} from 'lightweight-charts'
import { NButton, NDropdown, NFlex, NInput, NModal, NText, NTooltip, useMessage } from 'naive-ui'
import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue'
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
  tdSequentialValues, bbiValues, limitPriceLines, weisWaveValues, divergenceValues, limitBandEvidence,
  buySellPointsValues, temaTurnPointsValues,
  biasValues, candlePatternsValues, rsValues,
} from './kline/calc'
import { makeToggle } from './kline/indicators/toggle'
import { reversalSignals } from './kline/reversal'
import { parseNumStr, formatPrice2, formatVolumeCn, formatAmountCn, formatPctField, formatSigned2, priceDecimalsFor } from './kline/format'
import { createMeasurePrimitive } from './kline/measurePrimitive'
import { createWavePrimitive } from './kline/wavePrimitive'
import { createVolumeProfilePrimitive, POC_COLOR, computeVolumeProfile } from './kline/volumeProfilePrimitive'
import { createTDSequentialPrimitive } from './kline/tdSequentialPrimitive'
import { createDivergencePrimitive } from './kline/divergencePrimitive'
import { createBuySellPrimitive } from './kline/buySellPrimitive'
import { createTemaTurnPrimitive } from './kline/temaTurnPrimitive'
import { createMassZonePrimitive, massAdaptiveThresholds } from './kline/massZonePrimitive'
import { createSmiZonePrimitive } from './kline/smiZonePrimitive'
import { createDrawingHost, DRAWING_TOOLS } from './kline/drawingManagerHost'
import { extractOHLCV } from './kline/bars'
import { resolveStockName } from './kline/stockName'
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
  ADJUST_OPTIONS, DEFAULT_ADJUST, BUY_SELL_SCORE_OPTIONS,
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

// ===== 关注功能（参考 stock.vue） =====
const message = useMessage()
/** 当前股票是否已关注 */
const isFollowed = ref(false)
/** 关注操作进行中 */
const followLoading = ref(false)
/** 分组列表 */
const followGroupList = ref([])
/** 新建分组弹窗 */
const addGroupShow = ref(false)
const addGroupName = ref('')
/** 新建分组后待关注的股票内部代码（null 表示非关注流程打开的弹窗） */
const pendingFollowCode = ref(null)
/** 关注下拉选项：默认（不分组）+ 各分组 + 新建分组 */
const followGroupOptions = computed(() => {
  const opts = [{ label: '默认（不分组）', key: 0 }]
  followGroupList.value.forEach(g => opts.push({ label: g.name, key: g.ID }))
  opts.push({ type: 'divider', key: 'divider' })
  opts.push({ label: '新建分组', key: 'new' })
  return opts
})

/** 东方财富格式代码转应用内部代码（如 000001.SZ → sh000001），与 stock.vue 一致 */
function fromEastMoneyCode(emCode) {
  if (!emCode) return ''
  const c = String(emCode).trim().toUpperCase()
  if (c.endsWith('.SH')) return 'sh' + c.slice(0, -3)
  if (c.endsWith('.SZ')) return 'sz' + c.slice(0, -3)
  if (c.endsWith('.BJ')) return 'bj' + c.slice(0, -3)
  if (c.endsWith('.HK')) return 'hk' + c.slice(0, -3).toLowerCase()
  if (c.endsWith('.US')) return 'us' + c.slice(0, -3).toLowerCase()
  return c.toLowerCase()
}

/** 应用内部代码转东方财富格式（如 sh000001 → 000001.SH、gb_aapl → AAPL.US），用于 props.code 为空时从自选列表取票 */
function toEastMoneyCode(internalCode) {
  if (!internalCode) return ''
  const c = String(internalCode).trim()
  if (c.startsWith('sh')) return c.slice(2) + '.SH'
  if (c.startsWith('sz')) return c.slice(2) + '.SZ'
  if (c.startsWith('bj')) return c.slice(2) + '.BJ'
  if (c.startsWith('hk')) return c.slice(2) + '.HK'
  if (c.startsWith('gb_')) return c.slice(3).toUpperCase() + '.US'
  if (c.startsWith('us')) return c.slice(2).toUpperCase() + '.US'
  if (c.startsWith('bn:')) return c.toUpperCase() // 币安合约代码原样
  return c
}

// ===== 快捷指数切换：一键切到常用大盘指数，再点一次回到原标的 =====
const QUICK_INDEXES = [
  { key: 'sh000001', code: '000001.SH', label: '上证指数' },
  { key: 'sz399006', code: '399006.SZ', label: '创业板指' },
  { key: 'sh000680', code: '000680.SH', label: '科创综指' },
  { key: 'sh000688', code: '000688.SH', label: '科创50' },
  { key: 'bj899050', code: '899050.BJ', label: '北证50' },
]
/** 切换/取消快捷指数：保持当前周期不变，重载数据并重启轮询 */
async function onQuickIndexSelect(item) {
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

/** 业务层代码：优先快捷指数覆盖，其次 props.code，其次自选列表 fallback 出的 internalCode；用于 guard/缓存 key/请求参数等一切"当前股票代码"场景 */
function effectiveCode() { return quickIndexCode.value || props.code || internalCode.value }
function effectiveName() { return quickIndexName.value || props.stockName || internalName.value }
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

/** 刷新当前股票的关注状态 */
async function refreshFollowStatus() {
  const code = effectiveCode()
  if (!code) {
    isFollowed.value = false
    return
  }
  const internalCode = fromEastMoneyCode(code)
  try {
    const [list, groups] = await Promise.all([GetFollowList(0), GetGroupList()])
    followGroupList.value = groups || []
    const followed = (list || []).some(item => {
      // followList 中 StockCode 为内部格式（如 sh000001、gb_aapl）
      if (item.StockCode === internalCode) return true
      // 美股 gb_ 前缀兼容：usAAPL → gb_aapl
      if (internalCode.startsWith('us') && item.StockCode === 'gb_' + internalCode.slice(2).toLowerCase()) return true
      return false
    })
    isFollowed.value = followed
  } catch (e) {
    // 静默失败，不阻断 K 线图渲染
    isFollowed.value = false
  }
}

/** 下拉选择分组后关注；key='new' 时打开新建分组弹窗 */
function handleFollowSelect(key) {
  if (key === 'new') {
    const code = effectiveCode()
    if (!code) {
      message.error('请输入有效股票代码')
      return
    }
    pendingFollowCode.value = fromEastMoneyCode(code)
    addGroupName.value = ''
    addGroupShow.value = true
    return
  }
  doFollowStock(Number(key))
}

/** 新建分组并关注当前股票 */
function saveAddGroup() {
  const name = addGroupName.value.trim()
  if (!name) {
    message.warning('请输入分组名称')
    return
  }
  AddGroup({ name, sort: 1 }).then(result => {
    message.info(result)
    addGroupShow.value = false
    GetGroupList().then(gList => {
      followGroupList.value = gList || []
      EventsEmit('groupListChanged')
      // 创建成功后执行关注+加分组
      if (pendingFollowCode.value) {
        const created = (gList || []).find(g => g.name === name)
        pendingFollowCode.value = null
        if (created) {
          doFollowStock(created.ID)
        }
      }
    })
  }).catch(err => message.error('新建分组失败: ' + (err?.message || err)))
}

/** 关注并加入分组（groupId=0 表示不分组） */
function doFollowStock(groupId) {
  const code = effectiveCode()
  if (!code) {
    message.error('请输入有效股票代码')
    return
  }
  if (followLoading.value) return
  followLoading.value = true
  const internalCode = fromEastMoneyCode(code)
  Follow(internalCode).then(result => {
    if (result === '关注成功') {
      isFollowed.value = true
      const groupName = followGroupList.value.find(g => g.ID === groupId)?.name || ''
      message.success(groupId > 0 ? `已关注，并加入分组「${groupName}」` : '关注成功')
      // 加入分组
      if (groupId > 0) {
        // Follow 后美股 code 被归一化为 gb_ 格式，AddStockGroup 需用同格式
        let groupCode = internalCode
        if (internalCode.startsWith('us')) {
          groupCode = 'gb_' + internalCode.slice(2).toLowerCase()
        }
        AddStockGroup(groupId, groupCode).then(() => {
          GetGroupList().then(gList => { followGroupList.value = gList || [] })
        }).catch(err => message.error('加入分组失败: ' + (err?.message || err)))
      }
    } else {
      message.error(result)
    }
  }).catch(err => message.error('关注失败: ' + (err?.message || err))).finally(() => {
    followLoading.value = false
  })
}

/** 取消关注 */
function unfollowStock() {
  const code = effectiveCode()
  if (!code || followLoading.value) return
  followLoading.value = true
  const internalCode = fromEastMoneyCode(code)
  UnFollow(internalCode).then(result => {
    message.success(result)
    isFollowed.value = false
  }).catch(err => message.error('取消关注失败: ' + (err?.message || err))).finally(() => {
    followLoading.value = false
  })
}
const showMA = ref(false)
const showBOLL = ref(false)
const showOBV = ref(false)
const showMACD = ref(false)
const showKDJ = ref(false)
const showRSI = ref(false)
const showATR = ref(false)
const showVWAP = ref(false)
const showMFI = ref(false)
const showKAMA = ref(false)
const showKeltner = ref(false)
const showSupertrend = ref(false)
const showEMA = ref(false)
const showIchimoku = ref(false)
const showCCI = ref(false)
const showTTMSqueeze = ref(false)
const showSAR = ref(false)
const showDonchian = ref(false)
const showADX = ref(false)
const showWilliamsR = ref(false)
const showStochRSI = ref(false)
const showCMF = ref(false)
const showAroon = ref(false)
const showCMO = ref(false)
const showForceIndex = ref(false)
const showPivot = ref(false)
const showDEMA = ref(false)
const showZigZag = ref(false)
const showSATS = ref(false)
const showAvgAmp = ref(false)
const showAlligator = ref(false)
const showAO = ref(false)
const showHullMA = ref(false)
const showAD = ref(false)
const showTRIX = ref(false)
const showTRIXSlope = ref(false)
const showROC = ref(false)
const showFractal = ref(false)
const showCHOP = ref(false)
const showElderRay = ref(false)
const showChaikinOsc = ref(false)
const showVWAPBands = ref(false)
const showMassIndex = ref(false)
const showUlcerIndex = ref(false)
const showCoppock = ref(false)
const showTEMA = ref(false)
const showTEMASlope = ref(false)
const showSMI = ref(false)
const showSignalRatio = ref(false)
const showSMC = ref(false)
/** BIAS 乖离率（副图 6/12/24 三线，A股本土经典） */
const showBias = ref(false)
/** K线形态识别（主图打点：吞没/锤头/启明星/红三兵等） */
const showCandlePatterns = ref(false)
const showFalseBreak = ref(false)
const showRsiSwing = ref(false)
const showExhaustion = ref(false)
const showDoubleReversal = ref(false)
/** RS 相对强度（个股/基准指数，副图双线） */
const showRS = ref(false)
/** 获利盘比例（筹码分布派生副图曲线） */
const showChipProfit = ref(false)
/** 多周期共振评分（日K→周线、周K→月线，副图柱） */
const showMtfScore = ref(false)
const showChip = ref(false)
const showVolumeProfile = ref(false)
/** 神奇九转 TD Sequential 数字标记（primitive） */
const showTDSequential = ref(false)
/** BBI 多空指标（主图叠加线） */
const showBBI = ref(false)
/** 涨跌停价位线（昨收锚定 price line） */
const showLimitLines = ref(false)
/** 自动背离（主图连线 primitive + 指标源选择） */
const showDivergence = ref(false)
/** 背离检测的指标源：'rsi' | 'macd' | 'kdj'（默认 RSI，经典 A 股教材口径） */
const divergenceSource = ref('rsi')
/** Weis Wave 威斯波浪（副图 histogram） */
const showWeisWave = ref(false)
/** 「买卖点预测」主图箭头标注（多指标共振） */
const showBuySell = ref(false)
/** 出现新的买卖点时播放提示音（默认开；仅「买卖点」开启时生效） */
const buySellAlertSound = ref(true)
/** 买卖点共振阈值：4=灵敏 6=标准 7=严格（等权计数制：命中的信号路数需 >= 该值，满分 15） */
const buySellMinScore = ref(6)
const buySellScoreLabel = computed(
  () => BUY_SELL_SCORE_OPTIONS.find(o => o.value === buySellMinScore.value)?.label || '标准',
)
/** 「TEMA 斜率转折」独立买卖点标注（预警/确认双阶段，与 14 路共振体系互不影响） */
const showTemaTurn = ref(false)
/** 出现新的「T确」（TEMA 温和确认）时播放提示音（默认开；仅 TEMA 转折 开启时生效） */
const temaTurnAlertSound = ref(true)

// ===== 技术指标设置持久化（保存上次选择，避免每次进入重新选） =====
const PERSIST_KEY = 'kline-indicator-settings'
const PERSISTED_INDICATOR_REFS = [
  showMA, showBOLL, showOBV, showMACD, showKDJ, showRSI, showATR, showVWAP,
  showMFI, showKAMA, showKeltner, showSupertrend, showEMA, showIchimoku,
  showCCI, showTTMSqueeze, showSAR, showDonchian, showADX, showWilliamsR,
  showStochRSI, showCMF, showAroon, showCMO, showForceIndex, showPivot,
  showDEMA, showZigZag, showSATS, showAvgAmp, showAlligator, showAO,
  showHullMA, showAD, showTRIX, showTRIXSlope, showROC, showFractal,
  showCHOP, showElderRay, showChaikinOsc, showVWAPBands, showMassIndex,
  showUlcerIndex, showCoppock, showTEMA, showTEMASlope, showSMI, showSignalRatio, showSMC,
  showBias, showCandlePatterns, showRS, showChipProfit, showMtfScore,
  showChip, showVolumeProfile, showTDSequential, showBBI, showLimitLines,
  showDivergence, showWeisWave, showBuySell, showTemaTurn, buySellAlertSound, temaTurnAlertSound,
  showFalseBreak, showRsiSwing, showExhaustion, showDoubleReversal,
]
const PERSISTED_INDICATOR_KEYS = [
  'showMA', 'showBOLL', 'showOBV', 'showMACD', 'showKDJ', 'showRSI', 'showATR', 'showVWAP',
  'showMFI', 'showKAMA', 'showKeltner', 'showSupertrend', 'showEMA', 'showIchimoku',
  'showCCI', 'showTTMSqueeze', 'showSAR', 'showDonchian', 'showADX', 'showWilliamsR',
  'showStochRSI', 'showCMF', 'showAroon', 'showCMO', 'showForceIndex', 'showPivot',
  'showDEMA', 'showZigZag', 'showSATS', 'showAvgAmp', 'showAlligator', 'showAO',
  'showHullMA', 'showAD', 'showTRIX', 'showTRIXSlope', 'showROC', 'showFractal',
  'showCHOP', 'showElderRay', 'showChaikinOsc', 'showVWAPBands', 'showMassIndex',
  'showUlcerIndex', 'showCoppock', 'showTEMA', 'showTEMASlope', 'showSMI', 'showSignalRatio', 'showSMC',
  'showBias', 'showCandlePatterns', 'showRS', 'showChipProfit', 'showMtfScore',
  'showChip', 'showVolumeProfile', 'showTDSequential', 'showBBI', 'showLimitLines',
  'showDivergence', 'showWeisWave', 'showBuySell', 'showTemaTurn', 'buySellAlertSound', 'temaTurnAlertSound',
  'showFalseBreak', 'showRsiSwing', 'showExhaustion', 'showDoubleReversal',
]
const PERSISTED_KLT_SET = new Set(INTERVALS.map(it => it.klt))

function loadIndicatorSettings() {
  try {
    const raw = localStorage.getItem(PERSIST_KEY)
    if (!raw) return
    const data = JSON.parse(raw) || {}
    PERSISTED_INDICATOR_KEYS.forEach((key, i) => {
      if (typeof data[key] === 'boolean') PERSISTED_INDICATOR_REFS[i].value = data[key]
    })
    // activeKlt 校验合法值，避免脏数据导致周期异常
    if (typeof data.activeKlt === 'string' && PERSISTED_KLT_SET.has(data.activeKlt)) {
      activeKlt.value = data.activeKlt
    }
    // 背离指标源（rsi/macd/kdj）
    if (typeof data.divergenceSource === 'string' && ['rsi', 'macd', 'kdj'].includes(data.divergenceSource)) {
      divergenceSource.value = data.divergenceSource
    }
    // 买卖点共振阈值（15 路等权制 4/6/7）；旧档值不在新档位时落默认「标准 6」——
    // 旧加权制 2/3/4 一次性 +1 迁移（2→3、3→4、4→5）；旧 9/10 路 3/5 落默认、4 语义由「标准」变「灵敏」
    if (BUY_SELL_SCORE_OPTIONS.some(o => o.value === data.buySellMinScore)) {
      buySellMinScore.value = data.buySellMinScore
    } else if (data.buySellEqw !== true && [2, 3, 4].includes(data.buySellMinScore)) {
      const migrated = data.buySellMinScore + 1
      if (BUY_SELL_SCORE_OPTIONS.some(o => o.value === migrated)) buySellMinScore.value = migrated
    }
  } catch {}
}

let persistTimer = null
function persistIndicatorSettings() {
  if (persistTimer) clearTimeout(persistTimer)
  persistTimer = setTimeout(() => {
    persistTimer = null
    try {
      const data = { activeKlt: activeKlt.value, divergenceSource: divergenceSource.value, buySellMinScore: buySellMinScore.value, buySellEqw: true }
      PERSISTED_INDICATOR_KEYS.forEach((key, i) => {
        data[key] = PERSISTED_INDICATOR_REFS[i].value
      })
      localStorage.setItem(PERSIST_KEY, JSON.stringify(data))
    } catch {}
  }, 200)
}

// setup 阶段加载上次设置（在 onMounted/loadData 之前，syncIndicators 会按这些值渲染）
loadIndicatorSettings()

// 任一指标开关或周期变化时防抖保存
watch(
  [...PERSISTED_INDICATOR_REFS, activeKlt, divergenceSource, buySellMinScore],
  () => persistIndicatorSettings(),
)

const chipBins = ref(80)
const chipCanvasRef = ref(null)
const chipItems = ref([])
const chipMeta = ref({ avgCost: 0, profitRatio: 0, current: 0, hoverDate: '', minPrice: 0, maxPrice: 0 })
/** TradingView 风格「多单」：开仓 / 止损 / 止盈 价位线 */
const showLongPosition = ref(false)
/** 「测量」画框模式：两点画矩形，显示涨跌幅/价差/K线数/成交量（支持多框） */
const showMeasure = ref(false)
/** 当前正在画的框起点 { time:number, price:number } | null */
const measureP1 = ref(null)
/** 已完成的测量框列表 [{p1, p2, stats}] */
const measureShapes = ref([])
/** 测量 primitive 实例（对象引用稳定，无需响应式） */
let measurePrimitive = null
/** ESC 键监听句柄 */
let measureKeydownHandler = null
/** 「波浪」绘图模式：两点选区，自动计算 5 浪 + 斐波那契回调 + 通道 + 浪号 */
const showWave = ref(false)
/** 当前正在画的波浪起点 { time:number, price:number } | null */
const waveP0 = ref(null)
/** 已完成的波浪列表 [{p0, p5}]（仅存端点） */
const waveShapes = ref([])
/** 波浪 primitive 实例（对象引用稳定，无需响应式） */
let wavePrimitive = null
/** 「成交量分布」primitive 实例（仿 TradingView VPVR，随可见区间自动重算） */
let volumeProfilePrimitive = null
/** VPVR 用的 OHLCV 缓存（按 mergedRawRowsVersion 失效，避免每帧重排序） */
const volumeProfileBarsCache = { version: -1, data: null }
/** POC 数值标签（挂在价格刻度上；横向虚线仍由 primitive 画，这里只取轴上的 tag） */
let pocPriceLineHandle = null
let pocTagRaf = 0
/** 「神奇九转」primitive 实例（数字标记叠加层） */
let tdSequentialPrimitive = null
/** 「Mass Index 反转窗口」primitive 实例（主图半透明竖带） */
let massZonePrimitive = null
/** Mass 反转窗口数据缓存（按 mergedRawRowsVersion 失效） */
const massZoneCache = { version: -1, data: null }
/** 「SMI 底部/顶部区域」primitive 实例（主图半透明竖带） */
let smiZonePrimitive = null
/** SMI 区域数据缓存（按 mergedRawRowsVersion 失效） */
const smiZoneCache = { version: -1, data: null }
/** 九转计数缓存（按 mergedRawRowsVersion 失效） */
const tdSequentialCache = { version: -1, counts: null }
/** 九转用的 OHLCV 缓存（复用 VPVR 缓存格式） */
const tdSequentialBarsCache = { version: -1, data: null }
/** BBI 主图叠加线 series 实例 */
let bbiSeries = null
/** 涨跌停价位线句柄（createPriceLine 返回，需 remove） */
let limitPriceLineHandles = []
/** 「自动背离」primitive 实例（主图连线+徽章） */
let divergencePrimitive = null
/** 背离检测结果缓存（按 mergedRawRowsVersion + source 失效） */
const divergenceCache = { version: -1, source: '', data: null }
/** 背离用的 OHLCV 缓存（含指标源所需字段） */
const divergenceBarsCache = { version: -1, data: null }
/** 「买卖点预测」primitive 实例（主图箭头标注） */
let buySellPrimitive = null
/** 买卖点检测结果缓存（按 mergedRawRowsVersion + 档位 + 周期失效） */
const buySellCache = { version: -1, score: -1, klt: '', data: null }
/** 买卖点用的 OHLCV 缓存 */
const buySellBarsCache = { version: -1, data: null }
/**
 * 买卖点提示音基线：记录已提示过的最新信号所在 K 线的时间（不是数组下标——向左加载更多
 * 历史会把所有下标整体推后，用下标比较会误判为「新信号」而误报），只在出现时间更晚的
 * 信号时响铃，避免每次轮询刷新/重绘都重复播报历史箭头。
 * ctx 记录 (股票|周期|档位) 上下文，上下文变化时只重置基线不响铃（换股/切周期不算新信号）。
 */
const buySellAlertState = { ready: false, ctx: '', buy: null, sell: null }
/** 「TEMA 斜率转折」primitive 实例（主图预警/确认标记，独立于买卖点体系） */
let temaTurnPrimitive = null
let reversalMarkers = null
/** TEMA 转折点检测结果缓存（按 mergedRawRowsVersion + 周期失效） */
const temaTurnCache = { version: -1, klt: '', data: null }
/**
 * 「T确」提示音基线：与买卖点提示音同理，以 K 线时间（非数组下标）记录最新确认点，
 * 只在出现时间更晚的确认信号时响铃，避免轮询刷新/加载更早历史导致重复或误报。
 */
const temaTurnAlertState = { ready: false, ctx: '', buy: null, sell: null }
/** 波浪 ESC 键监听句柄 */
let waveKeydownHandler = null
// 波浪点拖拽状态（复用 longDragWindowListeners 范式）
let waveDragActive = false              // 是否正在拖拽某个波浪点
let waveDragTarget = null               // {shapeIndex, pointIdx} 当前拖拽目标
let waveDragListenersOn = false         // window pointermove/up 监听是否已挂
let waveDragSuppressClick = false       // 拖拽结束时抑制尾随的 chart click
let wavePanePointerDownHandler = null   // pane pointerdown 监听句柄
let lastCrosshairPoint = null           // 缓存最近一次 crosshairMove 的 param.point，供 pointerdown hitTest 复用
/** 波浪绘制模式选项：impulse5=完整5浪，predict3=3浪预测（选p0+p3预测p4p5） */
const WAVE_MODE_OPTIONS = [
  { value: 'impulse5', label: '5浪' },
  { value: 'predict3', label: '3浪预测' },
]
/** 当前波浪绘制模式 */
const waveMode = ref('impulse5')
// 绘图插件（lightweight-charts-drawing）：与波浪/测量共存，manager 自带交互绘制
let drawingHost = null                  // drawingManagerHost 实例
const drawingActiveTool = ref(null)     // 当前激活工具 key（null=未激活）
const drawingTotalCount = ref(0)        // 已完成 drawing 数（清空按钮 disabled 用）
let drawingKeydownHandler = null        // 绘图 ESC/Ctrl+Z 监听句柄
const longEntryStr = ref('')
const longStopStr = ref('')
const longTakeProfitStr = ref('')
const longCostStr = ref('')
/** 在 K 线主区点击，按顺序写入开仓 → 止损 → 止盈（再点回到开仓） */
const longClickPickEnabled = ref(false)
const longClickNextField = ref('entry')
/** 点过开仓/止损/止盈输入框后，下一次主图点击写入对应价位（blur 延迟清除以兼容「先失焦后 click」） */
const longFocusedPriceField = ref(null)
/** 由 props 写入价位时抑制 emit，避免与 v-model 循环 */
const suppressLongPriceEmit = ref(false)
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
/** 永续合约（币安 bn: / Bitget bt: / OKX ok:）K 线轮询间隔：7×24 交易、波动快，固定 5 秒 */
const CONTRACT_POLL_INTERVAL_MS = 5000
/** 实际生效的轮询间隔：合约 5 秒，MAC 数据源 10 秒，其余沿用父组件传入值 */
const pollIntervalMs = computed(() => {
  if (isBinanceCode.value || isBitgetCode.value || isOKXCode.value) return CONTRACT_POLL_INTERVAL_MS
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
/** 已合并的后端原始 K 线（按时间升序） */
let mergedRawRows = []
/** 每次 mergedRawRows 变更后递增，供 computed 感知变化 */
const mergedRawRowsVersion = ref(0)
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
/** 多单标注：createPriceLine 返回的句柄，需在 dispose / 重绘前 remove */
let longPositionPriceLines = []
/** 各价位线句柄，用于命中与拖动时 applyOptions */
let longLineByKind = { entry: null, stop: null, takeProfit: null }
/** 正在拖动某条多单价位线时禁止 watch 里整表重建线条 */
let longPositionDragActive = false
let longDragKind = null
/** 命中线后抑制一次「图上点击设价」，避免拖/点冲突 */
let longSuppressChartClick = false
let longPaneDragEl = null
/** window 上拖动用监听器是否已挂（避免重复解绑 / 重复 up） */
let longDragWindowListenersOn = false
/** 拖动过程中最近一次指针 Y，用于松手后恢复「可拖」光标 */
let longLastPointerClientY = null
/** 垂直方向命中容差（px） */
const LONG_PRICE_LINE_HIT_PX = 12
/** 输入框 blur 后延迟清除「待图表取价」状态（ms），需大于 click 相对 blur 的间隔 */
const LONG_FOCUS_BLUR_CLEAR_MS = 600
let longFocusBlurTimer = null

/** 指标线系列（与主图生命周期同步） */
const ind = {
  ma5: null,
  ma10: null,
  ma20: null,
  ma60: null,
  ma250: null,
  bollU: null,
  bollM: null,
  bollL: null,
  obv: null,
  macdHist: null,
  macdDif: null,
  macdDea: null,
  kdjK: null,
  kdjD: null,
  kdjJ: null,
  rsi: null,
  atr: null,
  vwap: null,
  mfi: null,
  kama: null,
  keltnerU: null,
  keltnerM: null,
  keltnerL: null,
  supertrend: null,
  ema12: null,
  ema21: null,
  ichTenkan: null,
  ichKijun: null,
  ichSpanA: null,
  ichSpanB: null,
  ichChikou: null,
  cci: null,
  ttmHist: null,
  ttmDots: null,
  sar: null,
  donchianU: null,
  donchianM: null,
  donchianL: null,
  adx: null,
  adxDiP: null,
  adxDiM: null,
  williamsR: null,
  stochRsi: null,
  stochRsiD: null,
  cmf: null,
  aroonUp: null,
  aroonDown: null,
  cmo: null,
  forceIndex: null,
  pivotPP: null,
  pivotS1: null,
  pivotS2: null,
  pivotR1: null,
  pivotR2: null,
  dema: null,
  zigzag: null,
  satsLine: null,
  satsUpper: null,
  satsLower: null,
  avgAmp5: null,
  avgAmp10: null,
  avgAmp20: null,
  alligatorJaw: null,
  alligatorTeeth: null,
  alligatorLips: null,
  aoLine: null,
  aoHist: null,
  hullMA: null,
  adLine: null,
  trixLine: null,
  trixSignal: null,
  trixSlopeHist: null,
  rocLine: null,
  fractalHigh: null,
  fractalLow: null,
  chopLine: null,
  elderBull: null,
  elderBear: null,
  chaikinOscLine: null,
  vwapBandsU: null,
  vwapBandsM: null,
  vwapBandsL: null,
  massIndexLine: null,
  ulcerLine: null,
  coppockLine: null,
  temaLine: null,
  temaSlopeLine: null,
  smiLine: null,
  smiSignal: null,
  smcSwingHigh: null,
  smcSwingLow: null,
  smcIntHigh: null,
  smcIntLow: null,
  smcBos: null,
  smcChoch: null,
  smcSwBos: null,
  smcSwChoch: null,
  smcFvgTop: null,
  smcFvgBot: null,
  smcObTop: null,
  smcObBot: null,
}

import { indicatorTips } from './kline/indicators/tips'

function removeSeriesSafe(api) {
  if (!api || !chart) return null
  try {
    chart.removeSeries(api)
  } catch {
    /* ignore */
  }
  return null
}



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

function toLineData(times, values) {
  const arr = []
  for (let i = 0; i < times.length; i++) {
    const v = values[i]
    if (v != null && Number.isFinite(v)) arr.push({ time: times[i], value: v })
  }
  return arr
}

/** 单根 K 的近似「成本中枢」：优先日 VWAP（成交额/量），否则典型价，夹在 [L,H] */
import { chipBarCostCenter, addChipVolumeKernel, calcChipDistribution, profitRatioSeries } from './kline/chip'
import { mtfScoreBundle } from './kline/multiTimeframe'

function drawChipCanvas() {
  const canvas = chipCanvasRef.value
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  const dpr = window.devicePixelRatio || 1
  const rect = canvas.getBoundingClientRect()
  const w = rect.width
  const h = rect.height
  canvas.width = w * dpr
  canvas.height = h * dpr
  ctx.scale(dpr, dpr)
  ctx.clearRect(0, 0, w, h)
  const isDark = props.darkTheme
  ctx.fillStyle = isDark ? '#141414' : '#ffffff'
  ctx.fillRect(0, 0, w, h)
  const items = chipItems.value
  if (!items.length) return
  const maxRatio = Math.max(...items.map((it) => it.ratio || 0), 1e-9)
  const barMaxW = w - 4
  const barH = Math.max(1, h / items.length)
  const cur = chipMeta.value.current || 0
  for (let i = 0; i < items.length; i++) {
    const it = items[i]
    const y = i * barH
    const bw = Math.max(0, (it.ratio / maxRatio) * barMaxW)
    const isProfit = it.price <= cur
    if (isProfit) {
      ctx.fillStyle = isDark ? 'rgba(239, 83, 80, 0.7)' : 'rgba(239, 83, 80, 0.6)'
    } else {
      ctx.fillStyle = isDark ? 'rgba(38, 166, 154, 0.7)' : 'rgba(38, 166, 154, 0.6)'
    }
    ctx.fillRect(w - bw, y, bw, barH - 0.5)
  }
  if (cur > 0) {
    const minP = chipMeta.value.minPrice || 0
    const maxP = chipMeta.value.maxPrice || 0
    if (maxP > minP && cur >= minP && cur <= maxP) {
      const curY = ((cur - minP) / (maxP - minP)) * h
      ctx.strokeStyle = isDark ? '#fbbf24' : '#d97706'
      ctx.lineWidth = 1
      ctx.setLineDash([4, 3])
      ctx.beginPath()
      ctx.moveTo(0, curY)
      ctx.lineTo(w, curY)
      ctx.stroke()
      ctx.setLineDash([])
    }
  }
}

function tearDownAllSubPanes() {
  if (!chart) return
  ind.obv = removeSeriesSafe(ind.obv)
  ind.macdHist = removeSeriesSafe(ind.macdHist)
  ind.macdDif = removeSeriesSafe(ind.macdDif)
  ind.macdDea = removeSeriesSafe(ind.macdDea)
  ind.kdjK = removeSeriesSafe(ind.kdjK)
  ind.kdjD = removeSeriesSafe(ind.kdjD)
  ind.kdjJ = removeSeriesSafe(ind.kdjJ)
  ind.rsi = removeSeriesSafe(ind.rsi)
  ind.atr = removeSeriesSafe(ind.atr)
  ind.mfi = removeSeriesSafe(ind.mfi)
  ind.cci = removeSeriesSafe(ind.cci)
  ind.ttmHist = removeSeriesSafe(ind.ttmHist)
  ind.ttmDots = removeSeriesSafe(ind.ttmDots)
  ind.adx = removeSeriesSafe(ind.adx)
  ind.adxDiP = removeSeriesSafe(ind.adxDiP)
  ind.adxDiM = removeSeriesSafe(ind.adxDiM)
  ind.williamsR = removeSeriesSafe(ind.williamsR)
  ind.stochRsi = removeSeriesSafe(ind.stochRsi)
  ind.stochRsiD = removeSeriesSafe(ind.stochRsiD)
  ind.cmf = removeSeriesSafe(ind.cmf)
  ind.aroonUp = removeSeriesSafe(ind.aroonUp)
  ind.aroonDown = removeSeriesSafe(ind.aroonDown)
  ind.cmo = removeSeriesSafe(ind.cmo)
  ind.forceIndex = removeSeriesSafe(ind.forceIndex)
  ind.avgAmp5 = removeSeriesSafe(ind.avgAmp5)
  ind.avgAmp10 = removeSeriesSafe(ind.avgAmp10)
  ind.avgAmp20 = removeSeriesSafe(ind.avgAmp20)
  ind.aoHist = removeSeriesSafe(ind.aoHist)
  ind.aoLine = removeSeriesSafe(ind.aoLine)
  ind.adLine = removeSeriesSafe(ind.adLine)
  ind.trixLine = removeSeriesSafe(ind.trixLine)
  ind.trixSignal = removeSeriesSafe(ind.trixSignal)
  ind.trixSlopeHist = removeSeriesSafe(ind.trixSlopeHist)
  ind.temaSlopeLine = removeSeriesSafe(ind.temaSlopeLine)
  ind.temaSlopeHist = removeSeriesSafe(ind.temaSlopeHist)
  ind.rocLine = removeSeriesSafe(ind.rocLine)
  ind.chopLine = removeSeriesSafe(ind.chopLine)
  ind.elderBull = removeSeriesSafe(ind.elderBull)
  ind.elderBear = removeSeriesSafe(ind.elderBear)
  ind.chaikinOscLine = removeSeriesSafe(ind.chaikinOscLine)
  ind.massIndexLine = removeSeriesSafe(ind.massIndexLine)
  ind.ulcerLine = removeSeriesSafe(ind.ulcerLine)
  ind.coppockLine = removeSeriesSafe(ind.coppockLine)
  ind.smiLine = removeSeriesSafe(ind.smiLine)
  ind.smiSignal = removeSeriesSafe(ind.smiSignal)
  ind.signalRatioBullish = removeSeriesSafe(ind.signalRatioBullish)
  ind.signalRatioBearish = removeSeriesSafe(ind.signalRatioBearish)
  ind.signalRatioNet = removeSeriesSafe(ind.signalRatioNet)
  ind.weisWave = removeSeriesSafe(ind.weisWave)
  ind.bias6Line = removeSeriesSafe(ind.bias6Line)
  ind.bias12Line = removeSeriesSafe(ind.bias12Line)
  ind.bias24Line = removeSeriesSafe(ind.bias24Line)
  ind.rsLine = removeSeriesSafe(ind.rsLine)
  ind.rsEmaLine = removeSeriesSafe(ind.rsEmaLine)
  ind.chipProfitLine = removeSeriesSafe(ind.chipProfitLine)
  ind.mtfHist = removeSeriesSafe(ind.mtfHist)
  while (chart.panes().length > 1) {
    chart.removePane(chart.panes().length - 1)
  }
  chart.panes()[0]?.setStretchFactor(1)
}

const subLineOpts = {
  lineWidth: 1,
  lastValueVisible: false,
  priceLineVisible: false,
}

function syncSubPaneIndicators(times, closes, highs, lows, vols, days) {
  if (!chart) return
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

  chart.panes()[0]?.setStretchFactor(3)

  let paneIdx = 1
  for (const key of subs) {
    if (key === 'obv') {
      const obv = obvValues(closes, vols)
      ind.obv = chart.addSeries(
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
      ind.macdHist = chart.addSeries(
        HistogramSeries,
        {
          priceFormat: { type: 'price', precision: 4, minMove: 0.0001 },
          priceScaleId: 'macd',
        },
        paneIdx,
      )
      ind.macdDif = chart.addSeries(
        LineSeries,
        {
          ...subLineOpts,
          color: '#f59e0b',
          title: 'DIF',
          priceScaleId: 'macd',
        },
        paneIdx,
      )
      ind.macdDea = chart.addSeries(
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
      ind.kdjK = chart.addSeries(
        LineSeries,
        { ...subLineOpts, color: '#f59e0b', title: 'K' },
        paneIdx,
      )
      ind.kdjD = chart.addSeries(
        LineSeries,
        { ...subLineOpts, color: '#3b82f6', title: 'D' },
        paneIdx,
      )
      ind.kdjJ = chart.addSeries(
        LineSeries,
        { ...subLineOpts, color: '#a855f7', title: 'J' },
        paneIdx,
      )
      ind.kdjK.setData(toLineData(times, K))
      ind.kdjD.setData(toLineData(times, D))
      ind.kdjJ.setData(toLineData(times, J))
    } else if (key === 'rsi') {
      const rsi = rsiBundle(closes, 14)
      ind.rsi = chart.addSeries(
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
      ind.atr = chart.addSeries(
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
      ind.mfi = chart.addSeries(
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
      ind.cci = chart.addSeries(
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
      ind.ttmHist = chart.addSeries(
        HistogramSeries,
        {
          priceLineVisible: false,
          lastValueVisible: false,
          priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
        },
        paneIdx,
      )
      ind.ttmDots = chart.addSeries(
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
      ind.adxDiP = chart.addSeries(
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
      ind.adxDiM = chart.addSeries(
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
      ind.adx = chart.addSeries(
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
      ind.williamsR = chart.addSeries(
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
      ind.stochRsi = chart.addSeries(
        LineSeries,
        {
          ...subLineOpts,
          color: '#06b6d4',
          title: 'StochRSI K',
          priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
        },
        paneIdx,
      )
      ind.stochRsiD = chart.addSeries(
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
      ind.cmf = chart.addSeries(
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
      ind.aroonUp = chart.addSeries(
        LineSeries,
        {
          ...subLineOpts,
          color: '#22c55e',
          title: 'Aroon Up',
          priceFormat: { type: 'price', precision: 1, minMove: 0.1 },
        },
        paneIdx,
      )
      ind.aroonDown = chart.addSeries(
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
      ind.cmo = chart.addSeries(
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
      ind.forceIndex = chart.addSeries(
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
      const { amplitudes } = extractOHLCV(mergedRawRows)
      const aa5 = smaValues(amplitudes, 5)
      const aa10 = smaValues(amplitudes, 10)
      const aa20 = smaValues(amplitudes, 20)
      ind.avgAmp5 = chart.addSeries(
        LineSeries,
        {
          ...subLineOpts,
          color: '#f59e0b',
          title: '均幅5',
          priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
        },
        paneIdx,
      )
      ind.avgAmp10 = chart.addSeries(
        LineSeries,
        {
          ...subLineOpts,
          color: '#3b82f6',
          title: '均幅10',
          priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
        },
        paneIdx,
      )
      ind.avgAmp20 = chart.addSeries(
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
      ind.aoHist = chart.addSeries(
        HistogramSeries,
        {
          priceLineVisible: false,
          lastValueVisible: false,
          priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
        },
        paneIdx,
      )
      ind.aoLine = chart.addSeries(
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
      ind.adLine = chart.addSeries(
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
      ind.trixLine = chart.addSeries(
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
      ind.trixSignal = chart.addSeries(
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
      ind.trixSlopeHist = chart.addSeries(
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
      ind.temaSlopeHist = chart.addSeries(
        HistogramSeries,
        {
          priceFormat: { type: 'price', precision: 3, minMove: 0.001 },
          priceScaleId: 'temaSlope',
        },
        paneIdx,
      )
      ind.temaSlopeLine = chart.addSeries(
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
      ind.rocLine = chart.addSeries(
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
      ind.chopLine = chart.addSeries(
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
      ind.elderBull = chart.addSeries(
        HistogramSeries,
        {
          priceLineVisible: false,
          lastValueVisible: false,
          priceFormat: { type: 'price', precision: 2, minMove: 0.01 },
        },
        paneIdx,
      )
      ind.elderBear = chart.addSeries(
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
      ind.chaikinOscLine = chart.addSeries(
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
      ind.massIndexLine = chart.addSeries(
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
      ind.ulcerLine = chart.addSeries(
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
      ind.coppockLine = chart.addSeries(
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
      ind.smiLine = chart.addSeries(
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
      ind.smiSignal = chart.addSeries(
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
      ind.signalRatioBullish = chart.addSeries(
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
      ind.signalRatioBearish = chart.addSeries(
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
      ind.signalRatioNet = chart.addSeries(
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
      ind.weisWave = chart.addSeries(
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
      ind.bias6Line = chart.addSeries(
        LineSeries,
        { ...subLineOpts, color: '#ef4444', title: 'BIAS6', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
        paneIdx,
      )
      ind.bias12Line = chart.addSeries(
        LineSeries,
        { ...subLineOpts, color: '#3b82f6', title: 'BIAS12', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
        paneIdx,
      )
      ind.bias24Line = chart.addSeries(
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
      ind.rsLine = chart.addSeries(
        LineSeries,
        { ...subLineOpts, color: '#ef4444', lineWidth: 2, title: 'RS', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
        paneIdx,
      )
      ind.rsEmaLine = chart.addSeries(
        LineSeries,
        { ...subLineOpts, color: '#f59e0b', title: 'RS·EMA12', priceFormat: { type: 'price', precision: 2, minMove: 0.01 } },
        paneIdx,
      )
      ind.rsLine.setData(toLineData(times, rs))
      ind.rsEmaLine.setData(toLineData(times, rsEma))
    } else if (key === 'chipProfit') {
      // 获利盘比例：沿 K 线逐根推进筹码分布（换手衰减模型），当前价下方筹码占比 0~100%
      const pr = profitRatioSeries(mergedRawRows, 50)
      // profitRatioSeries 内部按 day 升序返回，建立 day→ratio 映射避免行序差异错位
      const sortedRows = mergedRawRows
        .map((r) => extractYmdDatePart(String(r.day || '').replace(/\//g, '-')))
        .filter((d) => d)
        .sort()
      const ratioByDay = new Map()
      for (let i = 0; i < sortedRows.length && i < pr.ratios.length; i++) {
        ratioByDay.set(sortedRows[i], pr.ratios[i])
      }
      ind.chipProfitLine = chart.addSeries(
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
      const mtf = mtfScoreBundle(mergedRawRows, activeKlt.value === '101' ? 'weekly' : 'monthly')
      // mtfScoreBundle 内部按 day 升序返回，建立 day→score 映射避免行序差异错位
      const sortedRows = mergedRawRows
        .map((r) => extractYmdDatePart(String(r.day || '').replace(/\//g, '-')))
        .filter((d) => d)
        .sort()
      const scoreByDay = new Map()
      for (let i = 0; i < sortedRows.length && i < mtf.scores.length; i++) {
        scoreByDay.set(sortedRows[i], mtf.scores[i])
      }
      ind.mtfHist = chart.addSeries(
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

  for (let i = 1; i < chart.panes().length; i++) {
    chart.panes()[i].setStretchFactor(1)
  }
}

function syncIndicators() {
  if (!chart || !candleSeries) return

  // 成交量分布为 primitive（非 series），不参与下方 series 重建，单独同步挂载状态
  syncVolumeProfilePrimitive()
  // 神奇九转为 primitive（数字标记），单独同步
  syncTDSequentialPrimitive()
  // Mass Index 反转窗口为 primitive（主图竖带），随 Mass 开关同步
  syncMassZonePrimitive()
  // SMI 底部/顶部区域为 primitive（主图竖带），随 SMI 开关同步
  syncSMIZonePrimitive()
  // 自动背离为 primitive（主图连线+徽章），单独同步
  syncDivergencePrimitive()
  // 买卖点预测为 primitive（主图箭头标注），单独同步
  syncBuySellPrimitive()
  // TEMA 斜率转折为 primitive（主图预警/确认标记），单独同步
  syncTemaTurnPrimitive()
  // BBI 主图叠加线、涨跌停价位线
  syncBBISeries()
  syncLimitPriceLines()

  const { times, opens, closes, highs, lows, vols, days } = extractOHLCV(mergedRawRows)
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
      ind.ma5 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#f59e0b', title: 'MA5' },
        0,
      )
    }
    if (!ind.ma10) {
      ind.ma10 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#3b82f6', title: 'MA10' },
        0,
      )
    }
    if (!ind.ma20) {
      ind.ma20 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#a855f7', title: 'MA20' },
        0,
      )
    }
    if (!ind.ma60) {
      ind.ma60 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#64748b', title: 'MA60' },
        0,
      )
    }
    if (!ind.ma250) {
      ind.ma250 = chart.addSeries(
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
      ind.bollU = chart.addSeries(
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
      ind.bollM = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#0ea5e9', title: 'BOLL中' },
        0,
      )
    }
    if (!ind.bollL) {
      ind.bollL = chart.addSeries(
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
      ind.vwap = chart.addSeries(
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
      ind.kama = chart.addSeries(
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
      ind.keltnerU = chart.addSeries(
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
      ind.keltnerM = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#8b5cf6', title: 'Kelt中' },
        0,
      )
    }
    if (!ind.keltnerL) {
      ind.keltnerL = chart.addSeries(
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
      ind.supertrend = chart.addSeries(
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
      ind.ema12 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#f59e0b', title: 'EMA12' },
        0,
      )
    }
    if (!ind.ema21) {
      ind.ema21 = chart.addSeries(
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
      ind.ichTenkan = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#ef4444', title: '转换' },
        0,
      )
    }
    if (!ind.ichKijun) {
      ind.ichKijun = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#3b82f6', title: '基准' },
        0,
      )
    }
    if (!ind.ichSpanA) {
      ind.ichSpanA = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#22c55e', lineStyle: LineStyle.Dashed, title: '先行A' },
        0,
      )
    }
    if (!ind.ichSpanB) {
      ind.ichSpanB = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#ef4444', lineStyle: LineStyle.Dashed, title: '先行B' },
        0,
      )
    }
    if (!ind.ichChikou) {
      ind.ichChikou = chart.addSeries(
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
      ind.sar = chart.addSeries(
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
      ind.donchianU = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#f97316', lineStyle: LineStyle.Dashed, title: 'DC上' },
        0,
      )
    }
    if (!ind.donchianM) {
      ind.donchianM = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#fb923c', lineStyle: LineStyle.Dotted, title: 'DC中' },
        0,
      )
    }
    if (!ind.donchianL) {
      ind.donchianL = chart.addSeries(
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
      ind.pivotPP = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#a3a3a3', lineStyle: LineStyle.Dotted, title: 'PP' },
        0,
      )
    }
    if (!ind.pivotS1) {
      ind.pivotS1 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#22c55e', lineStyle: LineStyle.Dashed, title: 'S1' },
        0,
      )
    }
    if (!ind.pivotS2) {
      ind.pivotS2 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#16a34a', lineStyle: LineStyle.Dashed, title: 'S2' },
        0,
      )
    }
    if (!ind.pivotR1) {
      ind.pivotR1 = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#ef4444', lineStyle: LineStyle.Dashed, title: 'R1' },
        0,
      )
    }
    if (!ind.pivotR2) {
      ind.pivotR2 = chart.addSeries(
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
      ind.dema = chart.addSeries(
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
      ind.zigzag = chart.addSeries(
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
      ind.satsLine = chart.addSeries(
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
      ind.satsUpper = chart.addSeries(
        LineSeries,
        { ...lineCommon, lineWidth: 1, lineStyle: LineStyle.Dashed, color: 'rgba(148,163,184,0.35)', title: 'SATS上' },
        0,
      )
    }
    if (!ind.satsLower) {
      ind.satsLower = chart.addSeries(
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
      ind.alligatorJaw = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#22c55e', lineWidth: 1, lineStyle: LineStyle.Dashed, title: '颚(13)' },
        0,
      )
    }
    if (!ind.alligatorTeeth) {
      ind.alligatorTeeth = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#ef4444', lineWidth: 1, lineStyle: LineStyle.Dashed, title: '齿(8)' },
        0,
      )
    }
    if (!ind.alligatorLips) {
      ind.alligatorLips = chart.addSeries(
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
      ind.hullMA = chart.addSeries(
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
      ind.fractalHigh = chart.addSeries(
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
      ind.fractalLow = chart.addSeries(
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
      ind.vwapBandsU = chart.addSeries(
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
      ind.vwapBandsM = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: '#8b5cf6', title: 'VWAP' },
        0,
      )
    }
    if (!ind.vwapBandsL) {
      ind.vwapBandsL = chart.addSeries(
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
      ind.temaLine = chart.addSeries(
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
      ind.smcSwingHigh = chart.addSeries(LineSeries, { ...lineCommon, color: '#ef4444', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 6, title: 'SwH', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcSwingLow = chart.addSeries(LineSeries, { ...lineCommon, color: '#22c55e', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 6, title: 'SwL', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcIntHigh = chart.addSeries(LineSeries, { ...lineCommon, color: '#f87171', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'iH', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcIntLow = chart.addSeries(LineSeries, { ...lineCommon, color: '#4ade80', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'iL', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcBos = chart.addSeries(LineSeries, { ...lineCommon, color: '#3b82f6', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 4, title: 'BOS', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcChoch = chart.addSeries(LineSeries, { ...lineCommon, color: '#f59e0b', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 4, title: 'CHoCH', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcSwBos = chart.addSeries(LineSeries, { ...lineCommon, color: '#6366f1', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 5, title: 'SwBOS', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcSwChoch = chart.addSeries(LineSeries, { ...lineCommon, color: '#eab308', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 5, title: 'SwCHoCH', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcFvgTop = chart.addSeries(LineSeries, { ...lineCommon, color: '#ef4444', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 2, title: 'FVG↑', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcFvgBot = chart.addSeries(LineSeries, { ...lineCommon, color: '#22c55e', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 2, title: 'FVG↓', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcObTop = chart.addSeries(LineSeries, { ...lineCommon, color: '#ef4444', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'OB↑', lastValueVisible: false, priceLineVisible: false }, 0)
      ind.smcObBot = chart.addSeries(LineSeries, { ...lineCommon, color: '#22c55e', lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 3, title: 'OB↓', lastValueVisible: false, priceLineVisible: false }, 0)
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
      ind.patBullLine = chart.addSeries(
        LineSeries,
        { ...lineCommon, color: CLR_RISE, lineWidth: 0, pointMarkersVisible: true, pointMarkersRadius: 5, title: '形↑', lastValueVisible: false, priceLineVisible: false },
        0,
      )
      ind.patBearLine = chart.addSeries(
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
  if (!reversalMarkers) reversalMarkers = createSeriesMarkers(candleSeries, markers)
  else reversalMarkers.setMarkers(markers)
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
  const amps = []
  for (let i = 0; i <= curIdx; i++) {
    const row = mergedRawRows[i]
    const rawAmp = parseNumStr(row.amplitude)
    const o = Number(row.open), h = Number(row.high), l = Number(row.low)
    if (Number.isFinite(rawAmp)) {
      amps.push(rawAmp)
    } else if (Number.isFinite(o) && o > 0 && Number.isFinite(h) && Number.isFinite(l)) {
      amps.push((h - l) / o * 100)
    } else {
      amps.push(NaN)
    }
  }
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
    amplitude: formatPctField(r.amplitude),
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

function evaluateIndicatorSignals(endIdx) {
  const rows = mergedRawRows
  if (!rows || rows.length < 2) return []

  // 截取到 endIdx（含），使指标计算基于该 K 线位置的数据
  const sliced = endIdx != null && endIdx >= 0 && endIdx < rows.length - 1
    ? rows.slice(0, endIdx + 1)
    : rows
  const { times, opens, closes, highs, lows, vols, days } = extractOHLCV(sliced)
  const n = times.length
  if (n < 2) return []

  const last = (arr) => {
    for (let i = arr.length - 1; i >= 0; i--) {
      if (arr[i] != null && Number.isFinite(arr[i])) return arr[i]
    }
    return null
  }
  const prev = (arr) => {
    let cnt = 0
    for (let i = arr.length - 1; i >= 0; i--) {
      if (arr[i] != null && Number.isFinite(arr[i])) {
        cnt++
        if (cnt === 2) return arr[i]
      }
    }
    return null
  }
  const signals = []

  // ── Trend indicators ──

  // MA
  {
    const m5 = smaValues(closes, 5)
    const m10 = smaValues(closes, 10)
    const m20 = smaValues(closes, 20)
    const m60 = smaValues(closes, 60)
    const v5 = last(m5), v10 = last(m10), v20 = last(m20), v60 = last(m60)
    if (v5 != null && v10 != null && v20 != null && v60 != null) {
      if (v5 > v10 && v10 > v20 && v20 > v60) signals.push({ name: 'MA', signal: 'bullish' })
      else if (v5 < v10 && v10 < v20 && v20 < v60) signals.push({ name: 'MA', signal: 'bearish' })
      else if ((v5 > v20 && v10 < v60) || (v5 < v20 && v10 > v60)) signals.push({ name: 'MA', signal: 'oscillating' })
      else signals.push({ name: 'MA', signal: 'neutral' })
    }
  }

  // EMA
  {
    const e12 = emaFinite(closes, 12)
    const e21 = emaFinite(closes, 21)
    const v12 = last(e12), v21 = last(e21)
    if (v12 != null && v21 != null) {
      if (v12 > v21) signals.push({ name: 'EMA', signal: 'bullish' })
      else if (v12 < v21) signals.push({ name: 'EMA', signal: 'bearish' })
      else signals.push({ name: 'EMA', signal: 'neutral' })
    }
  }

  // BOLL
  {
    const { upper, mid, lower } = bollingerBands(closes, 20, 2)
    const vU = last(upper), vM = last(mid), vL = last(lower), c = closes[n - 1]
    if (vU != null && vM != null && vL != null) {
      if (c > vU) signals.push({ name: 'BOLL', signal: 'bullish' })
      else if (c < vL) signals.push({ name: 'BOLL', signal: 'bearish' })
      else if (c > vM) signals.push({ name: 'BOLL', signal: 'oscillating' })
      else signals.push({ name: 'BOLL', signal: 'neutral' })
    }
  }

  // VWAP
  {
    const vw = vwapValues(highs, lows, closes, vols, 20)
    const v = last(vw), c = closes[n - 1]
    if (v != null) {
      if (c > v) signals.push({ name: 'VWAP', signal: 'bullish' })
      else if (c < v) signals.push({ name: 'VWAP', signal: 'bearish' })
      else signals.push({ name: 'VWAP', signal: 'neutral' })
    }
  }

  // DEMA
  {
    const d = demaValues(closes, 21)
    const v = last(d), c = closes[n - 1]
    if (v != null) {
      if (c > v) signals.push({ name: 'DEMA', signal: 'bullish' })
      else if (c < v) signals.push({ name: 'DEMA', signal: 'bearish' })
      else signals.push({ name: 'DEMA', signal: 'neutral' })
    }
  }

  // TEMA
  {
    const t = temaValues(closes, 21)
    const v = last(t), c = closes[n - 1]
    if (v != null) {
      if (c > v) signals.push({ name: 'TEMA', signal: 'bullish' })
      else if (c < v) signals.push({ name: 'TEMA', signal: 'bearish' })
      else signals.push({ name: 'TEMA', signal: 'neutral' })
    }
  }

  // TEMA 斜率（趋势反转点）
  {
    const slope = temaSlopeValues(closes, 21)
    const v = last(slope)
    if (v != null) {
      if (v > 0) signals.push({ name: 'TEMA斜率', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'TEMA斜率', signal: 'bearish' })
      else signals.push({ name: 'TEMA斜率', signal: 'neutral' })
    }
  }

  // KAMA
  {
    const k = kamaValues(closes, 10, 2, 30)
    const v = last(k), c = closes[n - 1], pv = prev(k)
    if (v != null && pv != null) {
      if (c > v && v > pv) signals.push({ name: 'KAMA', signal: 'bullish' })
      else if (c < v && v < pv) signals.push({ name: 'KAMA', signal: 'bearish' })
      else signals.push({ name: 'KAMA', signal: 'neutral' })
    }
  }

  // HullMA
  {
    const h = hullMaValues(closes, 9)
    const v = last(h), pv = prev(h)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'HullMA', signal: 'bullish' })
      else if (v < pv) signals.push({ name: 'HullMA', signal: 'bearish' })
      else signals.push({ name: 'HullMA', signal: 'neutral' })
    }
  }

  // Keltner
  {
    const { upper: kU, mid: kM, lower: kL } = keltnerChannelValues(highs, lows, closes, 20, 10, 1.5)
    const vU = last(kU), vM = last(kM), vL = last(kL), c = closes[n - 1]
    if (vU != null && vL != null) {
      if (c > vU) signals.push({ name: 'Keltner', signal: 'bullish' })
      else if (c < vL) signals.push({ name: 'Keltner', signal: 'bearish' })
      else signals.push({ name: 'Keltner', signal: 'oscillating' })
    }
  }

  // SuperTrend
  {
    const { supertrend: stVal, direction } = supertrendValues(highs, lows, closes, 10, 3)
    const d = last(direction)
    if (d != null) {
      if (d === 1) signals.push({ name: 'SuperTrend', signal: 'bullish' })
      else if (d === -1) signals.push({ name: 'SuperTrend', signal: 'bearish' })
      else signals.push({ name: 'SuperTrend', signal: 'neutral' })
    }
  }

  // Ichimoku
  {
    const { tenkan, kijun, spanA, senkouB } = ichimokuValues(highs, lows, closes)
    const vT = last(tenkan), vK = last(kijun), vSA = last(spanA), vSB = last(senkouB), c = closes[n - 1]
    if (vT != null && vK != null && vSA != null && vSB != null) {
      const cloudTop = Math.max(vSA, vSB)
      const cloudBot = Math.min(vSA, vSB)
      if (c > cloudTop && vT > vK) signals.push({ name: 'Ichimoku', signal: 'bullish' })
      else if (c < cloudBot && vT < vK) signals.push({ name: 'Ichimoku', signal: 'bearish' })
      else if (c >= cloudBot && c <= cloudTop) signals.push({ name: 'Ichimoku', signal: 'oscillating' })
      else signals.push({ name: 'Ichimoku', signal: 'neutral' })
    }
  }

  // SAR
  {
    const { sar, direction } = sarValues(highs, lows, closes, 0.02, 0.2)
    const d = last(direction)
    if (d != null) {
      if (d === 1) signals.push({ name: 'SAR', signal: 'bullish' })
      else if (d === -1) signals.push({ name: 'SAR', signal: 'bearish' })
      else signals.push({ name: 'SAR', signal: 'neutral' })
    }
  }

  // Donchian
  {
    const { upper, mid, lower } = donchianChannelValues(highs, lows, 20)
    const vU = last(upper), vL = last(lower), c = closes[n - 1]
    if (vU != null && vL != null) {
      if (c >= vU) signals.push({ name: 'Donchian', signal: 'bullish' })
      else if (c <= vL) signals.push({ name: 'Donchian', signal: 'bearish' })
      else signals.push({ name: 'Donchian', signal: 'oscillating' })
    }
  }

  // Alligator
  {
    const { jaw, teeth, lips } = alligatorValues(highs, lows, closes)
    const vJ = last(jaw), vT = last(teeth), vL = last(lips)
    if (vJ != null && vT != null && vL != null) {
      if (vL > vT && vT > vJ) signals.push({ name: 'Alligator', signal: 'bullish' })
      else if (vL < vT && vT < vJ) signals.push({ name: 'Alligator', signal: 'bearish' })
      else signals.push({ name: 'Alligator', signal: 'oscillating' })
    }
  }

  // ZigZag
  {
    const { directions } = zigzagValues(highs, lows, closes, 5)
    let zzDir = 0
    for (let i = directions.length - 1; i >= 0; i--) {
      if (directions[i] === 1 || directions[i] === -1) { zzDir = directions[i]; break }
    }
    if (zzDir === -1) signals.push({ name: 'ZigZag', signal: 'bullish' })
    else if (zzDir === 1) signals.push({ name: 'ZigZag', signal: 'bearish' })
    else signals.push({ name: 'ZigZag', signal: 'neutral' })
  }

  // SATS
  {
    const { direction } = satsValues(highs, lows, closes, vols)
    const d = last(direction)
    if (d != null) {
      if (d === 1) signals.push({ name: 'SATS', signal: 'bullish' })
      else if (d === -1) signals.push({ name: 'SATS', signal: 'bearish' })
      else signals.push({ name: 'SATS', signal: 'neutral' })
    }
  }

  // Pivot
  {
    const { pp, s1, r1 } = pivotPointsValues(highs, lows, closes)
    const vPP = last(pp), vS1 = last(s1), vR1 = last(r1), c = closes[n - 1]
    if (vPP != null && vR1 != null && vS1 != null) {
      if (c > vR1) signals.push({ name: 'Pivot', signal: 'bullish' })
      else if (c < vS1) signals.push({ name: 'Pivot', signal: 'bearish' })
      else if (c > vPP) signals.push({ name: 'Pivot', signal: 'oscillating' })
      else signals.push({ name: 'Pivot', signal: 'neutral' })
    }
  }

  // VWAPBands
  {
    const { vwap: vbM, upper: vbU, lower: vbL } = vwapBandsValues(highs, lows, closes, vols)
    const vU = last(vbU), vL = last(vbL), c = closes[n - 1]
    if (vU != null && vL != null) {
      if (c > vU) signals.push({ name: 'VWAPBands', signal: 'bullish' })
      else if (c < vL) signals.push({ name: 'VWAPBands', signal: 'bearish' })
      else signals.push({ name: 'VWAPBands', signal: 'oscillating' })
    }
  }

  // ── Momentum / oscillator indicators ──

  // MACD
  {
    const { dif, dea, hist } = macdBundle(closes)
    const vDif = last(dif), vDea = last(dea), vHist = last(hist), pHist = prev(hist)
    if (vDif != null && vDea != null && vHist != null) {
      if (vDif > vDea && vHist > 0) signals.push({ name: 'MACD', signal: 'bullish' })
      else if (vDif < vDea && vHist < 0) signals.push({ name: 'MACD', signal: 'bearish' })
      else if (vDif > 0 && vHist < 0) signals.push({ name: 'MACD', signal: 'oscillating' })
      else if (vDif < 0 && vHist > 0) signals.push({ name: 'MACD', signal: 'oscillating' })
      else signals.push({ name: 'MACD', signal: 'neutral' })
    }
  }

  // RSI
  {
    const rsi = rsiBundle(closes, 14)
    const v = last(rsi)
    if (v != null) {
      if (v > 70) signals.push({ name: 'RSI', signal: 'oscillating' })
      else if (v < 30) signals.push({ name: 'RSI', signal: 'oscillating' })
      else if (v > 50) signals.push({ name: 'RSI', signal: 'bullish' })
      else signals.push({ name: 'RSI', signal: 'bearish' })
    }
  }

  // KDJ
  {
    const { K, D, J } = kdjBundle(highs, lows, closes, 9)
    const vK = last(K), vD = last(D), vJ = last(J)
    if (vK != null && vD != null && vJ != null) {
      if (vJ > vK && vK > vD && vK < 80) signals.push({ name: 'KDJ', signal: 'bullish' })
      else if (vJ < vK && vK < vD && vK > 20) signals.push({ name: 'KDJ', signal: 'bearish' })
      else if (vK > 80) signals.push({ name: 'KDJ', signal: 'bearish' })
      else if (vK < 20) signals.push({ name: 'KDJ', signal: 'bullish' })
      else signals.push({ name: 'KDJ', signal: 'oscillating' })
    }
  }

  // CCI
  {
    const cci = cciValues(highs, lows, closes, 20)
    const v = last(cci)
    if (v != null) {
      if (v > 100) signals.push({ name: 'CCI', signal: 'bullish' })
      else if (v < -100) signals.push({ name: 'CCI', signal: 'bearish' })
      else signals.push({ name: 'CCI', signal: 'oscillating' })
    }
  }

  // Williams %R
  {
    const wr = williamsRValues(highs, lows, closes, 14)
    const v = last(wr)
    if (v != null) {
      if (v < -80) signals.push({ name: 'W%R', signal: 'bullish' })
      else if (v > -20) signals.push({ name: 'W%R', signal: 'bearish' })
      else signals.push({ name: 'W%R', signal: 'oscillating' })
    }
  }

  // StochRSI
  {
    const { k, d } = stochRsiValues(closes, 14, 14, 3, 3)
    const vK = last(k), vD = last(d)
    if (vK != null && vD != null) {
      if (vK < 20 && vD < 20 && vK > vD) signals.push({ name: 'StochRSI', signal: 'bullish' })
      else if (vK > 80 && vD > 80 && vK < vD) signals.push({ name: 'StochRSI', signal: 'bearish' })
      else signals.push({ name: 'StochRSI', signal: 'oscillating' })
    }
  }

  // ADX
  {
    const { adx, diP, diM } = adxValues(highs, lows, closes, 14)
    const vAdx = last(adx), vP = last(diP), vM = last(diM)
    if (vAdx != null && vP != null && vM != null) {
      if (vAdx > 25 && vP > vM) signals.push({ name: 'ADX', signal: 'bullish' })
      else if (vAdx > 25 && vP < vM) signals.push({ name: 'ADX', signal: 'bearish' })
      else signals.push({ name: 'ADX', signal: 'oscillating' })
    }
  }

  // Aroon
  {
    const { up, down } = aroonValues(highs, lows, 25)
    const vU = last(up), vD = last(down)
    if (vU != null && vD != null) {
      if (vU > 70 && vD < 30) signals.push({ name: 'Aroon', signal: 'bullish' })
      else if (vD > 70 && vU < 30) signals.push({ name: 'Aroon', signal: 'bearish' })
      else signals.push({ name: 'Aroon', signal: 'oscillating' })
    }
  }

  // CMO
  {
    const cmo = cmoValues(closes, 14)
    const v = last(cmo)
    if (v != null) {
      if (v > 50) signals.push({ name: 'CMO', signal: 'bullish' })
      else if (v < -50) signals.push({ name: 'CMO', signal: 'bearish' })
      else signals.push({ name: 'CMO', signal: 'oscillating' })
    }
  }

  // TRIX
  {
    const trix = trixValues(closes, 15)
    const signal = emaLeadingNull(trix, 9)
    const vT = last(trix), vS = last(signal)
    if (vT != null && vS != null) {
      if (vT > vS) signals.push({ name: 'TRIX', signal: 'bullish' })
      else if (vT < vS) signals.push({ name: 'TRIX', signal: 'bearish' })
      else signals.push({ name: 'TRIX', signal: 'neutral' })
    }
  }

  // ROC
  {
    const roc = rocValues(closes, 12)
    const v = last(roc)
    if (v != null) {
      if (v > 0) signals.push({ name: 'ROC', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'ROC', signal: 'bearish' })
      else signals.push({ name: 'ROC', signal: 'neutral' })
    }
  }

  // Coppock
  {
    const cp = coppockValues(closes)
    const v = last(cp), pv = prev(cp)
    if (v != null && pv != null) {
      if (v > 0 && pv <= 0) signals.push({ name: 'Coppock', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'Coppock', signal: 'bearish' })
      else signals.push({ name: 'Coppock', signal: 'neutral' })
    }
  }

  // SMI
  {
    const { smi: smiData, signal: smiSig } = smiValues(highs, lows, closes)
    const vSmi = last(smiData), vSig = last(smiSig)
    if (vSmi != null && vSig != null) {
      if (vSmi > vSig && vSmi > 0) signals.push({ name: 'SMI', signal: 'bullish' })
      else if (vSmi < vSig && vSmi < 0) signals.push({ name: 'SMI', signal: 'bearish' })
      else signals.push({ name: 'SMI', signal: 'oscillating' })
    }
  }

  // AO
  {
    const ao = aoValues(highs, lows)
    const v = last(ao), pv = prev(ao)
    if (v != null && pv != null) {
      if (v > 0 && v > pv) signals.push({ name: 'AO', signal: 'bullish' })
      else if (v < 0 && v < pv) signals.push({ name: 'AO', signal: 'bearish' })
      else if (v > 0 && v < pv) signals.push({ name: 'AO', signal: 'oscillating' })
      else signals.push({ name: 'AO', signal: 'neutral' })
    }
  }

  // ── Volume indicators ──

  // OBV
  {
    const obv = obvValues(closes, vols)
    const v = last(obv), pv = prev(obv)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'OBV', signal: 'bullish' })
      else if (v < pv) signals.push({ name: 'OBV', signal: 'bearish' })
      else signals.push({ name: 'OBV', signal: 'neutral' })
    }
  }

  // MFI
  {
    const mfi = mfiValues(highs, lows, closes, vols, 14)
    const v = last(mfi)
    if (v != null) {
      if (v > 80) signals.push({ name: 'MFI', signal: 'oscillating' })
      else if (v < 20) signals.push({ name: 'MFI', signal: 'oscillating' })
      else if (v > 50) signals.push({ name: 'MFI', signal: 'bullish' })
      else signals.push({ name: 'MFI', signal: 'bearish' })
    }
  }

  // CMF
  {
    const cmf = cmfValues(highs, lows, closes, vols, 20)
    const v = last(cmf)
    if (v != null) {
      if (v > 0.05) signals.push({ name: 'CMF', signal: 'bullish' })
      else if (v < -0.05) signals.push({ name: 'CMF', signal: 'bearish' })
      else signals.push({ name: 'CMF', signal: 'oscillating' })
    }
  }

  // A/D
  {
    const ad = adValues(highs, lows, closes, vols)
    const v = last(ad), pv = prev(ad)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'A/D', signal: 'bullish' })
      else if (v < pv) signals.push({ name: 'A/D', signal: 'bearish' })
      else signals.push({ name: 'A/D', signal: 'neutral' })
    }
  }

  // ForceIndex
  {
    const fi = forceIndexValues(closes, vols, 13)
    const v = last(fi)
    if (v != null) {
      if (v > 0) signals.push({ name: 'FI', signal: 'bullish' })
      else if (v < 0) signals.push({ name: 'FI', signal: 'bearish' })
      else signals.push({ name: 'FI', signal: 'neutral' })
    }
  }

  // ChaikinOsc
  {
    const co = chaikinOscValues(highs, lows, closes, vols, 3, 10)
    const v = last(co), pv = prev(co)
    if (v != null && pv != null) {
      if (v > 0 && v > pv) signals.push({ name: 'ChaikinOsc', signal: 'bullish' })
      else if (v < 0 && v < pv) signals.push({ name: 'ChaikinOsc', signal: 'bearish' })
      else signals.push({ name: 'ChaikinOsc', signal: 'oscillating' })
    }
  }

  // ── Volatility indicators ──

  // ATR
  {
    const atr = atrValues(highs, lows, closes, 14)
    const v = last(atr), pv = prev(atr)
    if (v != null && pv != null) {
      if (v > pv) signals.push({ name: 'ATR', signal: 'oscillating' })
      else signals.push({ name: 'ATR', signal: 'neutral' })
    }
  }

  // CHOP
  {
    const chop = chopValues(highs, lows, closes, 14)
    const v = last(chop)
    if (v != null) {
      if (v > 61.8) signals.push({ name: 'CHOP', signal: 'oscillating' })
      else signals.push({ name: 'CHOP', signal: 'neutral' })
    }
  }

  // MassIndex
  {
    const mi = massIndexValues(highs, lows)
    const th = massAdaptiveThresholds(mi)
    const v = last(mi), pv = prev(mi)
    if (v != null && pv != null) {
      // 自适应阈值：越过进入线后跌破离开线才算反转确认（与主图竖带同口径）
      if (pv >= th.enter && v < th.exit) signals.push({ name: 'MassIndex', signal: 'bullish' })
      else signals.push({ name: 'MassIndex', signal: 'neutral' })
    }
  }

  // UlcerIndex
  {
    const ui = ulcerIndexValues(closes)
    const v = last(ui)
    if (v != null) {
      if (v < 5) signals.push({ name: 'UlcerIndex', signal: 'bullish' })
      else if (v > 15) signals.push({ name: 'UlcerIndex', signal: 'bearish' })
      else signals.push({ name: 'UlcerIndex', signal: 'neutral' })
    }
  }

  // TTMSqueeze
  {
    const { squeeze, momentum } = ttmSqueezeValues(highs, lows, closes)
    const sq = last(squeeze), mo = last(momentum), pMo = prev(momentum)
    if (sq != null && mo != null) {
      if (!sq && mo > 0) signals.push({ name: 'TTM', signal: 'bullish' })
      else if (!sq && mo < 0) signals.push({ name: 'TTM', signal: 'bearish' })
      else if (sq) signals.push({ name: 'TTM', signal: 'oscillating' })
      else signals.push({ name: 'TTM', signal: 'neutral' })
    }
  }

  // ElderRay
  {
    const { bullPower, bearPower } = elderRayValues(highs, lows, closes, 13)
    const bP = last(bullPower), brP = last(bearPower)
    if (bP != null && brP != null) {
      if (bP > 0 && bP > brP) signals.push({ name: 'ElderRay', signal: 'bullish' })
      else if (brP < 0 && brP < bP) signals.push({ name: 'ElderRay', signal: 'bearish' })
      else signals.push({ name: 'ElderRay', signal: 'oscillating' })
    }
  }

  // ── BIAS 乖离率：BIAS6 极端值判超买超卖，BIAS24 判中期多空 ──
  {
    const b6 = biasValues(closes, 6)
    const b24 = biasValues(closes, 24)
    const v6 = last(b6), v24 = last(b24)
    if (v6 != null && v24 != null) {
      if (v6 > 8) signals.push({ name: 'BIAS', signal: 'bearish' })
      else if (v6 < -8) signals.push({ name: 'BIAS', signal: 'bullish' })
      else if (v24 > 0) signals.push({ name: 'BIAS', signal: 'bullish' })
      else if (v24 < 0) signals.push({ name: 'BIAS', signal: 'bearish' })
      else signals.push({ name: 'BIAS', signal: 'neutral' })
    }
  }

  // ── K线形态：最后一根 K 线命中形态才输出 ──
  {
    const pats = candlePatternsValues(opens, highs, lows, closes)
    const lastIdx = n - 1
    const bullHit = pats.bullish.find((p) => p.idx === lastIdx)
    const bearHit = pats.bearish.find((p) => p.idx === lastIdx)
    if (bullHit) signals.push({ name: bullHit.name, signal: 'bullish' })
    else if (bearHit) signals.push({ name: bearHit.name, signal: 'bearish' })
    else signals.push({ name: 'K线形态', signal: 'neutral' })
  }

  // ── 获利盘比例：筹码换手衰减模型，<10% 超跌 / >90% 抛压 ──
  {
    const pr = profitRatioSeries(sliced, 50)
    const v = pr.ratios.length ? pr.ratios[pr.ratios.length - 1] : null
    if (v != null && Number.isFinite(v)) {
      if (v <= 0.1) signals.push({ name: '获利盘', signal: 'bullish' })
      else if (v >= 0.9) signals.push({ name: '获利盘', signal: 'bearish' })
      else signals.push({ name: '获利盘', signal: 'neutral' })
    }
  }

  // ── RS 相对强度：个股/基准指数，RS 上行=跑赢基准 ──
  {
    const benchMap = rsBenchCloseMap()
    const benchCloses = days.map((d) => benchMap.get(d) ?? null)
    if (benchCloses.some((b) => b != null)) {
      const rs = rsValues(closes, benchCloses)
      const v = last(rs), pv = prev(rs)
      if (v != null && pv != null) {
        if (v > pv) signals.push({ name: 'RS', signal: 'bullish' })
        else if (v < pv) signals.push({ name: 'RS', signal: 'bearish' })
        else signals.push({ name: 'RS', signal: 'neutral' })
      }
    }
  }

  // ── 多周期共振评分：>=60 共振偏多，<=40 共振偏空（仅日K/周K） ──
  {
    if (activeKlt.value === '101' || activeKlt.value === '102') {
      const mtf = mtfScoreBundle(sliced, activeKlt.value === '101' ? 'weekly' : 'monthly')
      const v = last(mtf.scores)
      if (v != null) {
        if (v >= 60) signals.push({ name: '多周期共振', signal: 'bullish' })
        else if (v <= 40) signals.push({ name: '多周期共振', signal: 'bearish' })
        else signals.push({ name: '多周期共振', signal: 'neutral' })
      }
    }
  }

  return signals
}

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
  const sigs = evaluateIndicatorSignals(endIdx)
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

function clearLongPositionPriceLines() {
  longLineByKind = { entry: null, stop: null, takeProfit: null }
  if (!candleSeries) {
    longPositionPriceLines = []
    return
  }
  for (const pl of longPositionPriceLines) {
    try {
      candleSeries.removePriceLine(pl)
    } catch {
      /* ignore */
    }
  }
  longPositionPriceLines = []
}

function syncLongPositionPriceLines() {
  console.log('[DEBUG syncLongPositionPriceLines] called, showLongPosition:', showLongPosition.value, 'candleSeries:', !!candleSeries)
  clearLongPositionPriceLines()
  if (!showLongPosition.value || !candleSeries) {
    console.log('[DEBUG syncLongPositionPriceLines] early return, showLongPosition:', showLongPosition.value, 'candleSeries:', !!candleSeries)
    return
  }
  const entry = parseNumStr(longEntryStr.value)
  const stop = parseNumStr(longStopStr.value)
  const tp = parseNumStr(longTakeProfitStr.value)
  const cost = parseNumStr(longCostStr.value)
  console.log('[DEBUG syncLongPositionPriceLines] entry:', entry, 'stop:', stop, 'tp:', tp, 'cost:', cost)

  // 如果没有任何价格信息，直接返回
  if (!Number.isFinite(entry) && !Number.isFinite(cost)) {
    console.log('[DEBUG syncLongPositionPriceLines] no valid price, returning')
    return
  }

  const pushLine = (price, kind, partial) => {
    const pl = candleSeries.createPriceLine({
      price,
      lineWidth: 2,
      axisLabelVisible: true,
      ...partial,
    })
    longPositionPriceLines.push(pl)
    longLineByKind[kind] = pl
  }
  if (Number.isFinite(entry)) {
    pushLine(entry, 'entry', {
      color: '#3b82f6',
      lineStyle: LineStyle.Solid,
      title: '开仓',
    })
  }
  if (Number.isFinite(cost)) {
    pushLine(cost, 'cost', {
      color: '#f59e0b',
      lineStyle: LineStyle.Dashed,
      title: '成本',
    })
  }
  if (Number.isFinite(stop)) {
    pushLine(stop, 'stop', {
      color: CLR_FALL,
      lineStyle: LineStyle.Dashed,
      title: '止损',
    })
  }
  if (Number.isFinite(tp)) {
    pushLine(tp, 'takeProfit', {
      color: CLR_RISE,
      lineStyle: LineStyle.Dashed,
      title: '止盈',
    })
  }
  console.log('[DEBUG syncLongPositionPriceLines] done, created', longPositionPriceLines.length, 'lines')
}

function getLongDragPaneElement() {
  if (!chart) return chartContainerRef.value
  return chart.panes()[0]?.getHTMLElement() ?? chartContainerRef.value
}

function longPaneLocalYFromClient(clientY) {
  const el = getLongDragPaneElement()
  if (!el) return null
  const r = el.getBoundingClientRect()
  const y = clientY - r.top
  return Number.isFinite(y) ? y : null
}

function refreshLongPriceLineCursorFromCrosshair(param) {
  if (waveDragActive) return              // 波浪拖拽优先，不抢光标
  const paneEl = getLongDragPaneElement()
  if (!paneEl) return
  if (longPositionDragActive) {
    paneEl.style.cursor = 'grabbing'
    return
  }
  if (
    !showLongPosition.value ||
    !longLineByKind.entry ||
    param.point === undefined ||
    (param.paneIndex != null && param.paneIndex !== 0)
  ) {
    paneEl.style.cursor = ''
    return
  }
  const kind = hitTestLongPriceLineKind(param.point.y)
  paneEl.style.cursor = kind ? 'grab' : ''
}

function clearLongPriceLinePaneCursor() {
  if (longPositionDragActive) return
  if (waveDragActive) return
  const paneEl = getLongDragPaneElement()
  if (paneEl) paneEl.style.cursor = ''
}

/** @returns {'entry'|'stop'|'takeProfit'|null} */
function hitTestLongPriceLineKind(localY) {
  if (!candleSeries || !showLongPosition.value || localY == null) return null
  let best = null
  let bestDist = LONG_PRICE_LINE_HIT_PX + 1
  for (const kind of ['entry', 'stop', 'takeProfit']) {
    const line = longLineByKind[kind]
    if (!line) continue
    const p = Number(line.options().price)
    if (!Number.isFinite(p)) continue
    const ly = candleSeries.priceToCoordinate(p)
    if (ly == null) continue
    const cy = Number(ly)
    if (!Number.isFinite(cy)) continue
    const d = Math.abs(cy - localY)
    if (d <= LONG_PRICE_LINE_HIT_PX && d < bestDist) {
      bestDist = d
      best = kind
    }
  }
  return best
}

function detachLongDragWindowListeners() {
  if (!longDragWindowListenersOn) return
  longDragWindowListenersOn = false
  window.removeEventListener('pointermove', onLongDragWindowMove, true)
  window.removeEventListener('pointerup', onLongDragWindowUp, true)
  window.removeEventListener('pointercancel', onLongDragWindowUp, true)
}

function onLongDragWindowMove(e) {
  if (!longPositionDragActive || !longDragKind || !candleSeries) return
  longLastPointerClientY = e.clientY
  const y = longPaneLocalYFromClient(e.clientY)
  if (y == null) return
  const raw = candleSeries.coordinateToPrice(y)
  const price = raw == null ? NaN : Number(raw)
  if (!Number.isFinite(price)) return
  const s = price.toFixed(priceDecimalsFor(price))
  const line = longLineByKind[longDragKind]
  if (line) {
    try {
      line.applyOptions({ price })
    } catch {
      /* ignore */
    }
  }
  if (longDragKind === 'entry') longEntryStr.value = s
  else if (longDragKind === 'stop') longStopStr.value = s
  else longTakeProfitStr.value = s
}

function onLongDragWindowUp() {
  if (!longDragWindowListenersOn) return
  const was = longPositionDragActive
  detachLongDragWindowListeners()
  longPositionDragActive = false
  longDragKind = null
  if (was) syncLongPositionPriceLines()
  const paneEl = getLongDragPaneElement()
  if (paneEl) {
    if (
      longLastPointerClientY != null &&
      showLongPosition.value &&
      longLineByKind.entry
    ) {
      const ly = longPaneLocalYFromClient(longLastPointerClientY)
      const kind = ly != null ? hitTestLongPriceLineKind(ly) : null
      paneEl.style.cursor = kind ? 'grab' : ''
    } else {
      paneEl.style.cursor = ''
    }
  }
  longLastPointerClientY = null
  setTimeout(() => {
    longSuppressChartClick = false
  }, 0)
}

function onLongPriceLinePointerDownCapture(e) {
  if (!showLongPosition.value || !candleSeries) return
  if (e.pointerType === 'mouse' && e.button !== 0) return
  const y = longPaneLocalYFromClient(e.clientY)
  if (y == null) return
  const kind = hitTestLongPriceLineKind(y)
  if (!kind) return
  longLastPointerClientY = e.clientY
  longSuppressChartClick = true
  longPositionDragActive = true
  longDragKind = kind
  const paneElGrab = getLongDragPaneElement()
  if (paneElGrab) paneElGrab.style.cursor = 'grabbing'
  try {
    e.preventDefault()
  } catch {
    /* ignore */
  }
  e.stopPropagation()
  detachLongDragWindowListeners()
  longDragWindowListenersOn = true
  window.addEventListener('pointermove', onLongDragWindowMove, true)
  window.addEventListener('pointerup', onLongDragWindowUp, true)
  window.addEventListener('pointercancel', onLongDragWindowUp, true)
}

function attachLongPriceLineDragListeners() {
  detachLongPriceLinePaneListener()
  longPaneDragEl = getLongDragPaneElement()
  if (longPaneDragEl) {
    longPaneDragEl.addEventListener('pointerdown', onLongPriceLinePointerDownCapture, true)
  }
}

function detachLongPriceLinePaneListener() {
  if (longPaneDragEl) {
    longPaneDragEl.removeEventListener('pointerdown', onLongPriceLinePointerDownCapture, true)
    longPaneDragEl = null
  }
}

const longPositionStats = computed(() => {
  const entry = parseNumStr(longEntryStr.value)
  const stop = parseNumStr(longStopStr.value)
  const tp = parseNumStr(longTakeProfitStr.value)
  if (!Number.isFinite(entry)) return null
  const risk = Number.isFinite(stop) ? entry - stop : NaN
  const reward = Number.isFinite(tp) ? tp - entry : NaN
  const rr =
    Number.isFinite(risk) && risk > 0 && Number.isFinite(reward)
      ? reward / risk
      : NaN
  return {
    riskPts: risk,
    rewardPts: reward,
    riskRr: rr,
    riskPct: Number.isFinite(risk) && entry !== 0 ? (risk / entry) * 100 : NaN,
    rewardPct: Number.isFinite(reward) && entry !== 0 ? (reward / entry) * 100 : NaN,
  }
})

const longPositionHint = computed(() => {
  if (!showLongPosition.value) return ''
  if (!Number.isFinite(parseNumStr(longEntryStr.value))) {
    return '输入开仓价后显示线；止损低于开仓、止盈高于开仓为典型多单'
  }
  const s = longPositionStats.value
  if (!s) return ''
  const parts = []
  const d = priceDecimalsFor(entry)
  if (Number.isFinite(s.riskPts)) parts.push(`风险幅度 ${s.riskPts.toFixed(d)}`)
  if (Number.isFinite(s.rewardPts)) parts.push(`目标幅度 ${s.rewardPts.toFixed(d)}`)
  if (Number.isFinite(s.riskRr) && s.riskRr > 0) parts.push(`盈亏比 1 : ${s.riskRr.toFixed(2)}`)
  parts.push('单击线条可拖动改价')
  return parts.join(' · ')
})

function toggleLongPosition() {
  showLongPosition.value = !showLongPosition.value
  if (!showLongPosition.value) {
    longClickPickEnabled.value = false
    clearLongFocusedPriceField()
    clearLongPriceLinePaneCursor()
  }
  syncLongPositionPriceLines()
}

// ===== 「测量」画框：两点画矩形，显示涨跌幅% / 价差 / K线数 / 成交量（支持多框）=====

function toggleMeasure() {
  // 互斥：开启测量时关闭波浪（直接操作状态，避免递归调用 toggleWave）
  if (!showMeasure.value && showWave.value) {
    showWave.value = false
    clearAllWave()
    detachWaveKeydown()
  }
  showMeasure.value = !showMeasure.value
  if (!showMeasure.value) {
    clearAllMeasure()
    detachMeasureKeydown()
  } else {
    ensureMeasurePrimitive()
    attachMeasureKeydown()
  }
}

function ensureMeasurePrimitive() {
  if (measurePrimitive || !candleSeries) return
  measurePrimitive = createMeasurePrimitive(candleSeries)
  // chart 重建后恢复已完成框
  if (measureShapes.value.length > 0) {
    measurePrimitive.setShapes(measureShapes.value)
  }
}

/** VPVR 数据 getter：带版本缓存，primitive 每次 update 只做切片+分桶（避免每帧重排序） */
function getVolumeProfileBars() {
  if (volumeProfileBarsCache.version !== mergedRawRowsVersion.value) {
    volumeProfileBarsCache.data = extractOHLCV(mergedRawRows)
    volumeProfileBarsCache.version = mergedRawRowsVersion.value
  }
  return volumeProfileBarsCache.data
}

/** 移除价格刻度上的 POC 数值标签 */
function clearPocPriceLine() {
  if (pocTagRaf) {
    cancelAnimationFrame(pocTagRaf)
    pocTagRaf = 0
  }
  if (pocPriceLineHandle && candleSeries) {
    try { candleSeries.removePriceLine(pocPriceLineHandle) } catch { /* ignore */ }
  }
  pocPriceLineHandle = null
}

/** 把当前 POC 价格同步到价格刻度；price 为 null 表示当前无 POC（无数据或可见区间为空） */
function applyPocPriceLine(price) {
  if (!candleSeries) return
  if (price == null) {
    clearPocPriceLine()
    return
  }
  if (pocPriceLineHandle) {
    pocPriceLineHandle.applyOptions({ price })
    return
  }
  pocPriceLineHandle = candleSeries.createPriceLine({
    price,
    color: POC_COLOR,
    lineWidth: 1,
    lineStyle: LineStyle.Dashed,
    // 横向虚线由 volumeProfilePrimitive 绘制，这里只要刻度上那枚 POC 数值标签
    lineVisible: false,
    axisLabelVisible: true,
    title: 'POC',
  })
}

/** primitive 在图表绘制周期内回调，延到下一帧再动价格线，避免在绘制过程中改图 */
function onPocPriceChange(price) {
  if (pocTagRaf) cancelAnimationFrame(pocTagRaf)
  pocTagRaf = requestAnimationFrame(() => {
    pocTagRaf = 0
    applyPocPriceLine(price)
  })
}

function ensureVolumeProfilePrimitive() {
  if (volumeProfilePrimitive || !candleSeries) return
  volumeProfilePrimitive = createVolumeProfilePrimitive(candleSeries, getVolumeProfileBars, onPocPriceChange)
}

/** 按开关状态挂载/卸载成交量分布 primitive（开关点击与指标重建两条路径都走这里） */
function syncVolumeProfilePrimitive() {
  if (showVolumeProfile.value) {
    ensureVolumeProfilePrimitive()
    volumeProfilePrimitive?.requestRedraw()
  } else {
    if (volumeProfilePrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(volumeProfilePrimitive) } catch { /* ignore */ }
    }
    volumeProfilePrimitive = null
    clearPocPriceLine()
  }
}

// ===== 神奇九转 TD Sequential =====

/** 九转 OHLCV getter：带版本缓存 */
function getTDSequentialBars() {
  if (tdSequentialBarsCache.version !== mergedRawRowsVersion.value) {
    tdSequentialBarsCache.data = extractOHLCV(mergedRawRows)
    tdSequentialBarsCache.version = mergedRawRowsVersion.value
  }
  return tdSequentialBarsCache.data
}

/** 九转计数 getter：带版本缓存（算法在 calc.ts） */
function getTDSequentialCounts() {
  if (tdSequentialCache.version !== mergedRawRowsVersion.value) {
    const { closes } = extractOHLCV(mergedRawRows)
    tdSequentialCache.counts = tdSequentialValues(closes)
    tdSequentialCache.version = mergedRawRowsVersion.value
  }
  return tdSequentialCache.counts
}

function ensureTDSequentialPrimitive() {
  if (tdSequentialPrimitive || !candleSeries) return
  tdSequentialPrimitive = createTDSequentialPrimitive(candleSeries, getTDSequentialBars, getTDSequentialCounts)
}

/** 按开关状态挂载/卸载九转 primitive */
function syncTDSequentialPrimitive() {
  if (showTDSequential.value) {
    ensureTDSequentialPrimitive()
    tdSequentialPrimitive?.requestRedraw()
  } else if (tdSequentialPrimitive) {
    if (candleSeries) {
      try { candleSeries.detachPrimitive(tdSequentialPrimitive) } catch { /* ignore */ }
    }
    tdSequentialPrimitive = null
  }
}

// ===== Mass Index 反转窗口（主图叠加 primitive）=====

/** Mass 反转窗口数据 getter：带版本缓存（times + Mass 序列） */
function getMassZoneData() {
  if (massZoneCache.version !== mergedRawRowsVersion.value) {
    const { times, highs, lows } = extractOHLCV(mergedRawRows)
    massZoneCache.data = { times, mass: massIndexValues(highs, lows) }
    massZoneCache.version = mergedRawRowsVersion.value
  }
  return massZoneCache.data
}

function ensureMassZonePrimitive() {
  if (massZonePrimitive || !candleSeries) return
  massZonePrimitive = createMassZonePrimitive(candleSeries, getMassZoneData)
}

/** Mass 开启时在主图标注「凸起→回落」的反转窗口；关闭时卸载 */
function syncMassZonePrimitive() {
  if (showMassIndex.value) {
    ensureMassZonePrimitive()
    massZonePrimitive?.requestRedraw()
  } else if (massZonePrimitive) {
    if (candleSeries) {
      try { candleSeries.detachPrimitive(massZonePrimitive) } catch { /* ignore */ }
    }
    massZonePrimitive = null
  }
}

// ===== SMI 底部/顶部区域（主图叠加 primitive）=====

/** SMI 区域数据 getter：带版本缓存（times + SMI/Signal 序列 + 高低价），阈值/区间/买卖点由 primitive 内部按历史分布自适应 */
function getSMIZoneData() {
  if (smiZoneCache.version !== mergedRawRowsVersion.value) {
    const { times, highs, lows, closes } = extractOHLCV(mergedRawRows)
    const { smi, signal } = smiValues(highs, lows, closes)
    smiZoneCache.data = { times, smi, signal, highs, lows }
    smiZoneCache.version = mergedRawRowsVersion.value
  }
  return smiZoneCache.data
}

function ensureSMIZonePrimitive() {
  if (smiZonePrimitive || !candleSeries) return
  smiZonePrimitive = createSmiZonePrimitive(candleSeries, getSMIZoneData)
}

/** SMI 开启时在主图标注历史底部/顶部区域竖带；关闭时卸载 */
function syncSMIZonePrimitive() {
  if (showSMI.value) {
    ensureSMIZonePrimitive()
    smiZonePrimitive?.requestRedraw()
  } else if (smiZonePrimitive) {
    if (candleSeries) {
      try { candleSeries.detachPrimitive(smiZonePrimitive) } catch { /* ignore */ }
    }
    smiZonePrimitive = null
  }
}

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

// ===== 自动背离 Divergence =====

/** 背离 OHLCV getter：带版本缓存 */
function getDivergenceBars() {
  if (divergenceBarsCache.version !== mergedRawRowsVersion.value) {
    divergenceBarsCache.data = extractOHLCV(mergedRawRows)
    divergenceBarsCache.version = mergedRawRowsVersion.value
  }
  return divergenceBarsCache.data
}

/**
 * 背离检测 getter：带版本+指标源缓存
 * 指标源：rsi(14) / macd(DIF) / kdj(K) —— 都是 A 股教材经典背离口径
 */
function getDivergenceData() {
  const src = divergenceSource.value
  if (divergenceCache.version === mergedRawRowsVersion.value && divergenceCache.source === src) {
    return divergenceCache.data
  }
  const { closes, highs, lows } = extractOHLCV(mergedRawRows)
  let indicator = null
  // 注意 calc 返回结构：rsiBundle 直接返回数组；kdjBundle 返回 {K,D,J}（大写）；macdBundle 返回 {dif,dea,hist}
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

function ensureDivergencePrimitive() {
  if (divergencePrimitive || !candleSeries) return
  divergencePrimitive = createDivergencePrimitive(candleSeries, getDivergenceBars, getDivergenceData)
}

/** 按开关状态挂载/卸载背离 primitive */
function syncDivergencePrimitive() {
  if (showDivergence.value) {
    ensureDivergencePrimitive()
    divergencePrimitive?.requestRedraw()
  } else if (divergencePrimitive) {
    if (candleSeries) {
      try { candleSeries.detachPrimitive(divergencePrimitive) } catch { /* ignore */ }
    }
    divergencePrimitive = null
  }
}

// ===== Weis Wave（副图 histogram）走 syncSubPaneIndicators 的 subs 挂载体系，无需独立同步函数 =====

// ===== 买卖点预测（多指标共振，主图箭头标注） =====

/** 买卖点 OHLCV getter：带版本缓存 */
function getBuySellBars() {
  if (buySellBarsCache.version !== mergedRawRowsVersion.value) {
    buySellBarsCache.data = extractOHLCV(mergedRawRows)
    buySellBarsCache.version = mergedRawRowsVersion.value
  }
  return buySellBarsCache.data
}

/** 买卖点检测 getter：带版本+档位缓存（阈值或周期变化需重算） */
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

function ensureBuySellPrimitive() {
  if (buySellPrimitive || !candleSeries) return
  buySellPrimitive = createBuySellPrimitive(candleSeries, getBuySellBars, getBuySellData)
}

// ===== 买卖点提示音 =====
// 音频合成与 AudioContext 已抽到 kline/alertSound.ts，与后台信号监控引擎共享同一实例
// （引擎在 kline/signalMonitor.ts 中统一裁决，避免同一只票响两次）。

/**
 * 用户手势内预热音频上下文。
 * 必要：若「买卖点」是上次持久化开启的，本次进入页面没有点击手势，浏览器自动播放策略
 * 会让后续轮询触发的响铃静默失效。
 * 不「用后即注销」：系统休眠唤醒、音频设备切换后上下文可能重新变 suspended，
 * 保留监听才能在每次手势时自动恢复。
 */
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

/**
 * 检测是否出现「新的」买卖点并播报提示音。
 * 只在「买卖点」开启时评估；首次评估、换股/切周期/换档位只重置基线不响铃；
 * 同一批历史箭头不会因轮询刷新、重绘或向左加载更多历史而重复播报。
 */
function checkBuySellAlert(data) {
  if (!data || typeof data !== 'object') return
  const { times } = getBuySellBars()
  // 信号身份取所在 K 线的时间（Unix 秒，唯一且可比较，且不受加载更早历史导致的位移影响）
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
  // 仅当最新信号时间晚于上次基线才算新信号：信号回撤（最新箭头消失）或加载更早历史都不会触发
  const newerThan = (t, base) => t != null && (base == null || t > base)
  const hasNewBuy = newerThan(buyTime, buySellAlertState.buy)
  const hasNewSell = newerThan(sellTime, buySellAlertState.sell)
  if (hasNewBuy) buySellAlertState.buy = buyTime
  if (hasNewSell) buySellAlertState.sell = sellTime
  if (!hasNewBuy && !hasNewSell) return
  if (!buySellAlertSound.value) return
  // 后台监控若已抢先响过同一根 K 线的同向信号，这里就不再重复（先判开关再抢占，见 alertSound.ts）
  const claimedBuy = hasNewBuy && claimAlertToneOnce(`${ctx}|bs|buy|${buyTime}`)
  const claimedSell = hasNewSell && claimAlertToneOnce(`${ctx}|bs|sell|${sellTime}`)
  if (!claimedBuy && !claimedSell) return
  playBuySellAlertTone(claimedBuy && claimedSell ? 'both' : claimedBuy ? 'buy' : 'sell')
}

/** 按开关状态挂载/卸载买卖点 primitive */
function syncBuySellPrimitive() {
  if (showBuySell.value) {
    ensureBuySellPrimitive()
    buySellPrimitive?.requestRedraw()
    // 数据刷新（轮询/换股/切周期）后评估是否出现新信号；首次评估只记基线
    checkBuySellAlert(getBuySellData())
    return
  }
  if (buySellPrimitive) {
    if (candleSeries) {
      try { candleSeries.detachPrimitive(buySellPrimitive) } catch { /* ignore */ }
    }
    buySellPrimitive = null
  }
  // 关闭后重新开启时重新建立基线，不补播历史上已存在的箭头
  buySellAlertState.ready = false
}

// ===== TEMA 斜率转折（独立买卖点标注，与 14 路共振体系互不影响） =====

/** TEMA 转折点检测 getter：带版本+周期缓存（复用买卖点体系的 OHLCV 提取缓存） */
function getTemaTurnData() {
  const klt = activeKlt.value
  if (
    temaTurnCache.version === mergedRawRowsVersion.value
    && temaTurnCache.klt === klt
  ) {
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

function ensureTemaTurnPrimitive() {
  if (temaTurnPrimitive || !candleSeries) return
  temaTurnPrimitive = createTemaTurnPrimitive(candleSeries, getBuySellBars, getTemaTurnData)
}

/**
 * 检测是否出现新的「T确」（TEMA 温和确认）信号并播报提示音。
 * 只对 kind==='conf' 生效：T预(预警)、T强(急速买)、T急(急速卖) 不响铃；
 * 首次评估与换股/切周期只重置基线不响铃（历史标记不补播）。
 */
function checkTemaTurnAlert(data) {
  if (!data || typeof data !== 'object') return
  const { times } = getBuySellBars()
  // 从末尾取最新一个「确认」点的时间；kind==='impulse' 是升级后的确认点（标签为 T强/T急）不计入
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
  // 与买卖点同一套全局去重：后台监控已响过的「T确」不重复响
  const claimedBuy = hasNewBuy && claimAlertToneOnce(`${ctx}|tema|buy|${buyTime}`)
  const claimedSell = hasNewSell && claimAlertToneOnce(`${ctx}|tema|sell|${sellTime}`)
  if (!claimedBuy && !claimedSell) return
  playTemaConfirmAlertTone(claimedBuy ? 'buy' : 'sell')
}

/** 按开关状态挂载/卸载 TEMA 转折 primitive */
function syncTemaTurnPrimitive() {
  if (showTemaTurn.value) {
    ensureTemaTurnPrimitive()
    temaTurnPrimitive?.requestRedraw()
    // 数据刷新（轮询/换股/切周期）后评估是否出现新确认信号；首次评估只记基线
    checkTemaTurnAlert(getTemaTurnData())
    return
  }
  if (temaTurnPrimitive) {
    if (candleSeries) {
      try { candleSeries.detachPrimitive(temaTurnPrimitive) } catch { /* ignore */ }
    }
    temaTurnPrimitive = null
  }
  // 关闭后重新开启时重新建立基线，不补播历史上已存在的「T确」标记
  temaTurnAlertState.ready = false
}

/** 清除当前正在画的预览框（保留已完成框） */
function clearMeasure() {
  measureP1.value = null
  if (measurePrimitive) measurePrimitive.clearCurrent()
}

/** 清除所有测量框（切换股票/退出模式时调用） */
function clearAllMeasure() {
  measureP1.value = null
  measureShapes.value = []
  if (measurePrimitive) measurePrimitive.clearAll()
}

/** 撤销最后一个已完成框 */
function undoLastMeasureShape() {
  if (measureShapes.value.length === 0) return
  measureShapes.value.pop()
  if (measurePrimitive) measurePrimitive.removeLastShape()
}

/**
 * 状态机（多框）：!p1 → 记 p1；否则 → 固定 p2、入列、重置开始画下一个
 * ESC 清当前预览或撤销最后一个框；Ctrl+Z 撤销最后一个已完成框
 */
function handleMeasureClick(param) {
  if (!param.point) return
  if (param.paneIndex != null && param.paneIndex !== 0) return
  if (param.time === undefined) return // 点击在 K 线数据范围外
  // 取该 K 线收盘价（非鼠标精确价格），涨跌幅对应实际交易价
  const bar = param.seriesData?.get(candleSeries)
  const price = bar?.close == null ? NaN : Number(bar.close)
  if (!Number.isFinite(price)) return
  ensureMeasurePrimitive()
  if (!measurePrimitive) return

  if (!measureP1.value) {
    // 记第一点
    measureP1.value = { time: param.time, price }
    measurePrimitive.setP1({ time: param.time, price })
    measurePrimitive.setStats(null)
  } else {
    // 固定第二点：加入已完成列表，重置当前框开始画下一个
    const finalP2 = { time: param.time, price }
    const stats = computeMeasureStats(measureP1.value, finalP2)
    const shape = { p1: measureP1.value, p2: finalP2, stats }
    measureShapes.value.push(shape)
    measurePrimitive.addShape(shape)
    // 重置当前框，开始画下一个
    measureP1.value = null
    measurePrimitive.clearCurrent()
  }
}

/** 实时预览：p1 已确定且未固定时，跟随十字线显示预览框 */
function updateMeasurePreview(param) {
  if (!showMeasure.value || !measureP1.value) return
  if (!measurePrimitive) return
  if (!param || !param.point || param.time === undefined) {
    measurePrimitive.setP2(null)
    return
  }
  // 取该 K 线收盘价，与点击基准一致
  const bar = param.seriesData?.get(candleSeries)
  const price = bar?.close == null ? NaN : Number(bar.close)
  if (!Number.isFinite(price)) return
  const previewP2 = { time: param.time, price }
  measurePrimitive.setP2(previewP2)
  measurePrimitive.setStats(computeMeasureStats(measureP1.value, previewP2))
}

/** 测量框内 VPVR 直方图的价格档数（框高随缩放变化，固定档数即可） */
const MEASURE_PROFILE_ROWS = 24

/** 计算涨跌幅/价差/K线数/成交量（成交量从 mergedRawRows 累加），并注入框内 VPVR 分布 */
function computeMeasureStats(p1, p2) {
  if (!p1 || !p2) return null
  const price1 = Number(p1.price)
  const price2 = Number(p2.price)
  if (!Number.isFinite(price1) || !Number.isFinite(price2) || price1 === 0) return null
  const diff = price2 - price1
  const pct = (diff / price1) * 100
  // K 线 time 为 Unix 秒（number），直接数值比较
  const lo = Math.min(p1.time, p2.time)
  const hi = Math.max(p1.time, p2.time)
  let barCount = 0
  let volSum = 0
  for (const r of mergedRawRows) {
    const ct = toChartTime(r.day)
    if (ct == null) continue
    if (ct >= lo && ct <= hi) {
      barCount++
      const v = parseNumStr(r.volume)
      if (Number.isFinite(v)) volSum += v
    }
  }
  // 框内 VPVR：按框的时间区间 + 价格区间（两点收盘价）切片分桶，预览/已完成框共用
  let profile = null
  if (barCount > 0) {
    const bars = getVolumeProfileBars()
    if (bars && bars.times && bars.times.length > 0) {
      // times 升序，二分找时间区间对应的索引范围
      let i0 = 0
      let i1 = bars.times.length - 1
      let a = 0
      let b = bars.times.length - 1
      while (a <= b) {
        const mid = (a + b) >> 1
        if (bars.times[mid] < lo) a = mid + 1
        else { i0 = mid; b = mid - 1 }
      }
      a = i0
      b = bars.times.length - 1
      while (a <= b) {
        const mid = (a + b) >> 1
        if (bars.times[mid] > hi) b = mid - 1
        else { i1 = mid; a = mid + 1 }
      }
      if (i1 >= i0) {
        const prof = computeVolumeProfile(bars, i0, i1, MEASURE_PROFILE_ROWS, {
          lo: Math.min(price1, price2),
          hi: Math.max(price1, price2),
        })
        if (prof) {
          // Float64Array → 普通数组，避免存入响应式 ref 后代理访问异常
          profile = {
            minLow: prof.minLow,
            bucketH: prof.bucketH,
            rowCount: MEASURE_PROFILE_ROWS,
            total: Array.from(prof.total),
            buy: Array.from(prof.buy),
            maxVol: prof.maxVol,
            pocPrice: prof.minLow + (prof.pocIdx + 0.5) * prof.bucketH,
            vah: prof.vah,
            val: prof.val,
            vaLo: prof.vaLo,
            vaHi: prof.vaHi,
          }
        }
      }
    }
  }
  return { diff, pct, barCount, volSum, profile }
}

function attachMeasureKeydown() {
  if (measureKeydownHandler) return
  measureKeydownHandler = (e) => {
    if (!showMeasure.value) return
    if (e.key === 'Escape') {
      if (measureP1.value) {
        clearMeasure()                       // 有正在画的框：清当前预览
      } else if (measureShapes.value.length > 0) {
        undoLastMeasureShape()               // 无正在画的框：撤销最后一个已完成框
      } else {
        toggleMeasure()                      // 无任何框：退出测量模式
      }
    } else if ((e.ctrlKey || e.metaKey) && (e.key === 'z' || e.key === 'Z')) {
      e.preventDefault()
      undoLastMeasureShape()                 // Ctrl+Z 撤销最后一个已完成框
    }
  }
  window.addEventListener('keydown', measureKeydownHandler, true)
}

function detachMeasureKeydown() {
  if (measureKeydownHandler) {
    window.removeEventListener('keydown', measureKeydownHandler, true)
    measureKeydownHandler = null
  }
}

// ===== 「波浪理论」绘图：两点选区，自动计算 5 浪 + 斐波那契回调 + 通道 + 浪号 =====

function toggleWave() {
  // 互斥：开启波浪时关闭绘图工具/测量
  if (!showWave.value && drawingActiveTool.value) clearDrawingTool()
  if (!showWave.value && showMeasure.value) {
    showMeasure.value = false
    clearAllMeasure()
    detachMeasureKeydown()
  }
  showWave.value = !showWave.value
  if (!showWave.value) {
    clearAllWave()
    detachWaveKeydown()
  } else {
    ensureWavePrimitive()
    attachWaveKeydown()
  }
}

function ensureWavePrimitive() {
  if (wavePrimitive || !candleSeries) return
  wavePrimitive = createWavePrimitive(candleSeries)
  wavePrimitive.setMode(waveMode.value)
  // chart 重建后恢复已完成波浪
  if (waveShapes.value.length > 0) {
    wavePrimitive.setShapes(waveShapes.value)
  }
}

/** 清除当前正在画的预览波浪（保留已完成波浪） */
function clearWave() {
  waveP0.value = null
  if (wavePrimitive) wavePrimitive.clearCurrent()
}

/** 清除所有波浪（切换股票/退出模式时调用） */
function clearAllWave() {
  if (waveDragActive) cancelWaveDrag()
  waveP0.value = null
  waveShapes.value = []
  if (wavePrimitive) wavePrimitive.clearAll()
}

// ===== 绘图插件（lightweight-charts-drawing）：与波浪/测量共存，自实现 anchor 收集 =====

/** 懒初始化 drawingHost（首次激活工具时创建，避免无谓开销） */
function ensureDrawingHost() {
  if (drawingHost || !chart || !candleSeries || !chartContainerRef.value) return
  drawingHost = createDrawingHost(
    { chart, series: candleSeries, container: chartContainerRef.value },
    {
      // 收集锚点中途提示：还需点击几个点
      onProgress: ({ collected, required }) => {
        if (collected < required) {
          message.info(`已选 ${collected}/${required} 个锚点，还需点击 ${required - collected} 个`)
        }
      },
    },
  )
  // 监听 drawing 增删，同步计数（清空按钮显示用）
  drawingHost.on('drawing:added', () => { drawingTotalCount.value = drawingHost.getDrawingsCount() })
  drawingHost.on('drawing:removed', () => { drawingTotalCount.value = drawingHost.getDrawingsCount() })
  drawingHost.on('drawing:cleared', () => { drawingTotalCount.value = 0 })
}

/**
 * 激活某个绘图工具（互斥关闭测量/波浪）。
 * 同 key 再点一次 → 取消当前工具。
 */
function setActiveDrawingTool(toolKey) {
  // 互斥：关闭测量/波浪
  if (showMeasure.value) { showMeasure.value = false; clearAllMeasure(); detachMeasureKeydown() }
  if (showWave.value) { showWave.value = false; clearAllWave(); detachWaveKeydown() }
  if (drawingActiveTool.value === toolKey) {
    clearDrawingTool()                      // 同 key 再点 → 取消
    return
  }
  ensureDrawingHost()
  if (!drawingHost) return
  drawingHost.setActiveTool(toolKey)
  drawingActiveTool.value = toolKey
  attachDrawingKeydown()
  const paneEl = getLongDragPaneElement()
  if (paneEl) paneEl.style.cursor = 'crosshair'
}

/** 取消当前绘图工具（不删已完成 drawing） */
function clearDrawingTool() {
  if (drawingHost) drawingHost.cancelActive()
  drawingActiveTool.value = null
  detachDrawingKeydown()
  const paneEl = getLongDragPaneElement()
  if (paneEl) paneEl.style.cursor = ''
}

/** 撤销最后一个绘图 */
function undoLastDrawing() {
  if (drawingHost) drawingHost.undoLast()
}

/** 清空所有绘图 */
function clearAllDrawings() {
  if (drawingHost) drawingHost.clearAll()
  drawingTotalCount.value = 0
}

/** 挂接绘图 ESC/Ctrl+Z 监听 */
function attachDrawingKeydown() {
  if (drawingKeydownHandler) return
  drawingKeydownHandler = (e) => {
    if (!drawingActiveTool.value) return
    if (e.key === 'Escape') {
      e.preventDefault()
      if (drawingHost && drawingHost.getDrawingsCount() > 0) {
        // 有已完成绘图：ESC 先清空（参照 wave 范式）
        clearAllDrawings()
      } else {
        // 无绘图：ESC 退出工具
        clearDrawingTool()
      }
    } else if ((e.ctrlKey || e.metaKey) && (e.key === 'z' || e.key === 'Z')) {
      e.preventDefault()
      undoLastDrawing()
    }
  }
  window.addEventListener('keydown', drawingKeydownHandler, true)
}

/** 卸载绘图 ESC/Ctrl+Z 监听 */
function detachDrawingKeydown() {
  if (!drawingKeydownHandler) return
  window.removeEventListener('keydown', drawingKeydownHandler, true)
  drawingKeydownHandler = null
}

/** NDropdown 选项：按 group 分组成子菜单 */
const drawingToolOptions = computed(() => {
  const groups = []
  const groupMap = new Map()
  for (const t of DRAWING_TOOLS) {
    let g = groupMap.get(t.group)
    if (!g) {
      g = { label: t.group, key: `group-${t.group}`, children: [] }
      groupMap.set(t.group, g)
      groups.push(g)
    }
    g.children.push({ label: `${t.label}（${t.anchors}点）`, key: t.key })
  }
  return groups
})

/** 当前激活工具的显示文案（按钮上显示） */
const drawingActiveToolLabel = computed(() => {
  if (!drawingActiveTool.value) return '绘图'
  const t = DRAWING_TOOLS.find(d => d.key === drawingActiveTool.value)
  return t ? t.label : '绘图'
})

/** NDropdown select 回调 */
function onDrawingToolSelect(key) {
  if (key && key.startsWith('group-')) return   // 分组标题不响应
  setActiveDrawingTool(key)
}

/** 撤销最后一个已完成波浪 */
function undoLastWaveShape() {
  if (waveShapes.value.length === 0) return
  waveShapes.value.pop()
  if (wavePrimitive) wavePrimitive.removeLastShape()
}

/**
 * 状态机（多波浪）：!p0 → 记 p0；否则 → 固定 p5、入列、重置开始画下一个
 * ESC 清当前预览或撤销最后一个波浪；Ctrl+Z 撤销最后一个已完成波浪
 */
function handleWaveClick(param) {
  if (!param.point) return
  if (param.paneIndex != null && param.paneIndex !== 0) return
  if (param.time === undefined) return // 点击在 K 线数据范围外
  // 取该 K 线收盘价（非鼠标精确价格），与测量工具一致
  const bar = param.seriesData?.get(candleSeries)
  const price = bar?.close == null ? NaN : Number(bar.close)
  if (!Number.isFinite(price)) return
  ensureWavePrimitive()
  if (!wavePrimitive) return

  if (!waveP0.value) {
    // 记起点 p0
    waveP0.value = { time: param.time, price }
    wavePrimitive.setP0({ time: param.time, price })
  } else {
    // 固定终点 p5：加入已完成列表，重置当前波浪开始画下一个
    const finalP5 = { time: param.time, price }
    const shape = { p0: waveP0.value, p5: finalP5, mode: waveMode.value }
    waveShapes.value.push(shape)
    wavePrimitive.addShape(shape)
    // 重置当前波浪，开始画下一个
    waveP0.value = null
    wavePrimitive.clearCurrent()
  }
}

/** 实时预览：p0 已确定且未固定时，跟随十字线显示预览波浪 */
function updateWavePreview(param) {
  if (!showWave.value || !waveP0.value) return
  if (!wavePrimitive) return
  if (!param || !param.point || param.time === undefined) {
    wavePrimitive.setP5(null)
    return
  }
  // 取该 K 线收盘价，与点击基准一致
  const bar = param.seriesData?.get(candleSeries)
  const price = bar?.close == null ? NaN : Number(bar.close)
  if (!Number.isFinite(price)) return
  const previewP5 = { time: param.time, price }
  wavePrimitive.setP5(previewP5)
}

function attachWaveKeydown() {
  if (waveKeydownHandler) return
  waveKeydownHandler = (e) => {
    if (!showWave.value) return
    // 拖拽中 ESC/Ctrl+Z 改为取消拖拽（不撤销 shape）
    if (waveDragActive) { cancelWaveDrag(); e.preventDefault(); return }
    if (e.key === 'Escape') {
      if (waveP0.value) {
        clearWave()                            // 有正在画的波浪：清当前预览
      } else if (waveShapes.value.length > 0) {
        undoLastWaveShape()                    // 无正在画的波浪：撤销最后一个已完成波浪
      } else {
        toggleWave()                           // 无任何波浪：退出波浪模式
      }
    } else if ((e.ctrlKey || e.metaKey) && (e.key === 'z' || e.key === 'Z')) {
      e.preventDefault()
      undoLastWaveShape()                      // Ctrl+Z 撤销最后一个已完成波浪
    }
  }
  window.addEventListener('keydown', waveKeydownHandler, true)
}

function detachWaveKeydown() {
  if (waveKeydownHandler) {
    window.removeEventListener('keydown', waveKeydownHandler, true)
    waveKeydownHandler = null
  }
}

// ===== 波浪点拖拽（复用 longDragWindowListeners 范式：pane pointerdown 命中 → window pointermove/up）=====

/** 把拖拽中的端点/中间点变更同步到 waveShapes.value（数据源）+ wavePrimitive（镜像） */
function updateWaveShapePoint(shapeIndex, pointIdx, pt) {
  const shape = waveShapes.value[shapeIndex]
  if (!shape) return
  const mode = shape.mode || 'impulse5'
  const anchorIdx = mode === 'predict3' ? 3 : 5
  if (pointIdx === 0) {
    shape.p0 = pt
    shape.overrides = undefined            // 拖端点 → 清中间点覆盖，重算斐波那契
  } else if (pointIdx === anchorIdx) {
    shape.p5 = pt
    shape.overrides = undefined            // predict3 拖 P3 同样清 overrides[4/5]
  } else {
    shape.overrides ||= {}
    shape.overrides[pointIdx] = pt
  }
  if (wavePrimitive) wavePrimitive.updatePoint(shapeIndex, pointIdx, pt)
}

function onWavePanePointerDown(e) {
  if (drawingActiveTool.value) return       // 绘图工具激活时禁用波浪拖拽
  if (!showWave.value || !wavePrimitive) return
  // 仅左键/触摸（参照 long 范式）
  if (e.pointerType === 'mouse' && e.button !== 0) return
  // 正在画新波浪的第二点时禁拖（waveP0 已设，避免与 handleWaveClick 冲突）
  if (waveP0.value) return
  // 优先用缓存的 crosshair 点（坐标系已对齐），无缓存则用 rect 计算本地坐标
  let mx, my
  if (lastCrosshairPoint) {
    mx = lastCrosshairPoint.x
    my = lastCrosshairPoint.y
  } else {
    const paneEl = getLongDragPaneElement()
    if (!paneEl) return
    const r = paneEl.getBoundingClientRect()
    mx = e.clientX - r.left
    my = e.clientY - r.top
  }
  const hit = wavePrimitive.hitTest(mx, my)
  if (!hit) return
  waveDragActive = true
  waveDragTarget = hit
  waveDragSuppressClick = true
  attachWaveDragWindowListeners()
  const paneEl = getLongDragPaneElement()
  if (paneEl) paneEl.style.cursor = 'grabbing'
  e.preventDefault()
}

function onWaveDragWindowMove(e) {
  if (!waveDragActive || !waveDragTarget || !chart || !candleSeries) return
  const paneEl = getLongDragPaneElement()
  if (!paneEl) return
  const r = paneEl.getBoundingClientRect()
  const localX = e.clientX - r.left
  // snap 到最近 K 线：coordinateToLogical 两根之间返回浮点（不返回 null），越界返回 null
  // 不用 coordinateToTime+findRawRowByChartTime（两根之间返回 null + O(n) 扫描）
  const logical = chart.timeScale().coordinateToLogical(localX)
  if (logical == null) return
  const idx = Math.max(0, Math.round(logical))
  // 越界时 NearestLeft 兜底到最后一根；idx<0 已被 Math.max(0,...) 挡住
  const bar = candleSeries.dataByIndex(idx, MismatchDirection.NearestLeft)
  if (!bar) return
  const price = Number(bar.close)
  if (!Number.isFinite(price)) return
  const pt = { time: bar.time, price }
  updateWaveShapePoint(waveDragTarget.shapeIndex, waveDragTarget.pointIdx, pt)
}

function onWaveDragWindowUp() {
  waveDragActive = false
  waveDragTarget = null
  detachWaveDragWindowListeners()
  // pointerup → click → setTimeout(0) 顺序，抑制尾随 click（参照 long 范式）
  setTimeout(() => { waveDragSuppressClick = false }, 0)
  // 复位光标，让下一次 crosshairMove 重新决定
  const paneEl = getLongDragPaneElement()
  if (paneEl) paneEl.style.cursor = ''
}

function attachWaveDragWindowListeners() {
  if (waveDragListenersOn) return
  waveDragListenersOn = true
  window.addEventListener('pointermove', onWaveDragWindowMove, true)
  window.addEventListener('pointerup', onWaveDragWindowUp, true)
  window.addEventListener('pointercancel', onWaveDragWindowUp, true)
}

function detachWaveDragWindowListeners() {
  if (!waveDragListenersOn) return
  waveDragListenersOn = false
  window.removeEventListener('pointermove', onWaveDragWindowMove, true)
  window.removeEventListener('pointerup', onWaveDragWindowUp, true)
  window.removeEventListener('pointercancel', onWaveDragWindowUp, true)
}

/** 取消正在进行的拖拽（不回滚已改的 shape；ESC/切换股票/清理时调用） */
function cancelWaveDrag() {
  if (!waveDragActive) return
  waveDragActive = false
  waveDragTarget = null
  detachWaveDragWindowListeners()
  waveDragSuppressClick = false
  const paneEl = getLongDragPaneElement()
  if (paneEl) paneEl.style.cursor = ''
}

function attachWavePanePointerDown() {
  const paneEl = getLongDragPaneElement()
  if (!paneEl || wavePanePointerDownHandler) return
  wavePanePointerDownHandler = onWavePanePointerDown
  paneEl.addEventListener('pointerdown', wavePanePointerDownHandler)
}

function detachWavePanePointerDown() {
  if (!wavePanePointerDownHandler) return
  const paneEl = getLongDragPaneElement()
  if (paneEl) paneEl.removeEventListener('pointerdown', wavePanePointerDownHandler)
  wavePanePointerDownHandler = null
}

/** 波浪点 hover 光标反馈（crosshairMoveHandler 里 refreshLongPriceLineCursorFromCrosshair 之后调用） */
function refreshWavePointCursor(param) {
  if (waveDragActive) return              // 拖拽中光标由 onWavePanePointerDown/Up 管理
  if (longPositionDragActive) return      // long 拖拽优先，让 long 处理
  const paneEl = getLongDragPaneElement()
  if (!paneEl) return
  if (!showWave.value || !wavePrimitive || !param || param.point === undefined) return
  if (param.paneIndex != null && param.paneIndex !== 0) return
  const hit = wavePrimitive.hitTest(param.point.x, param.point.y)
  if (hit) paneEl.style.cursor = 'grab'
}

function fillLongEntryFromLatestClose() {
  const r = defaultLatestRawRow.value
  if (!r) return
  const c = parseNumStr(r.close)
  if (!Number.isFinite(c)) return
  longEntryStr.value = c.toFixed(priceDecimalsFor(c))
  showLongPosition.value = true
  syncLongPositionPriceLines()
}

const longClickNextLabel = computed(() => {
  const m = { entry: '开仓价', stop: '止损价', takeProfit: '止盈价' }
  return m[longClickNextField.value] || '开仓价'
})

const longFocusChartHint = computed(() => {
  const k = longFocusedPriceField.value
  if (!k) return ''
  const m = { entry: '开仓', stop: '止损', takeProfit: '止盈' }
  return `已选「${m[k] || ''}」：请在 K 线主图（非成交量）点击纵轴位置写入价格`
})

function cancelLongFocusBlurTimer() {
  if (longFocusBlurTimer != null) {
    clearTimeout(longFocusBlurTimer)
    longFocusBlurTimer = null
  }
}

function onLongPriceInputFocus(kind) {
  cancelLongFocusBlurTimer()
  longFocusedPriceField.value = kind
}

function onLongPriceInputBlur() {
  cancelLongFocusBlurTimer()
  longFocusBlurTimer = setTimeout(() => {
    longFocusBlurTimer = null
    longFocusedPriceField.value = null
  }, LONG_FOCUS_BLUR_CLEAR_MS)
}

function clearLongFocusedPriceField() {
  cancelLongFocusBlurTimer()
  longFocusedPriceField.value = null
}

function applyLongPriceFromChartByField(kind, price) {
  if (!Number.isFinite(price)) return
  const s = price.toFixed(priceDecimalsFor(price))
  showLongPosition.value = true
  if (kind === 'entry') longEntryStr.value = s
  else if (kind === 'stop') longStopStr.value = s
  else if (kind === 'takeProfit') longTakeProfitStr.value = s
  clearLongFocusedPriceField()
  syncLongPositionPriceLines()
}

function toggleLongClickPick() {
  longClickPickEnabled.value = !longClickPickEnabled.value
  if (longClickPickEnabled.value) {
    showLongPosition.value = true
    longClickNextField.value = 'entry'
  }
  syncLongPositionPriceLines()
}

function resetLongClickSequence() {
  longClickNextField.value = 'entry'
}

function applyLongClickPrice(price) {
  if (!Number.isFinite(price)) return
  const s = price.toFixed(priceDecimalsFor(price))
  const step = longClickNextField.value
  if (step === 'entry') {
    longEntryStr.value = s
    longClickNextField.value = 'stop'
  } else if (step === 'stop') {
    longStopStr.value = s
    longClickNextField.value = 'takeProfit'
  } else {
    longTakeProfitStr.value = s
    longClickNextField.value = 'entry'
  }
  syncLongPositionPriceLines()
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
    const o = Number(r.open)
    const h = Number(r.high)
    const l = Number(r.low)
    const c = Number(r.close)
    const v = Number(r.volume)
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
  detachLongDragWindowListeners()
  detachMeasureKeydown()
  detachWaveKeydown()
  detachWavePanePointerDown()
  detachWaveDragWindowListeners()
  waveDragActive = false
  waveDragTarget = null
  waveDragSuppressClick = false
  detachLongPriceLinePaneListener()
  cancelLongFocusBlurTimer()
  longFocusedPriceField.value = null
  longPositionDragActive = false
  longDragKind = null
  longSuppressChartClick = false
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
    clearLongPositionPriceLines()
    if (measurePrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(measurePrimitive) } catch { /* ignore */ }
    }
    measurePrimitive = null
    if (wavePrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(wavePrimitive) } catch { /* ignore */ }
    }
    wavePrimitive = null
    if (volumeProfilePrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(volumeProfilePrimitive) } catch { /* ignore */ }
    }
    volumeProfilePrimitive = null
    clearPocPriceLine()
    if (tdSequentialPrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(tdSequentialPrimitive) } catch { /* ignore */ }
    }
    tdSequentialPrimitive = null
    if (massZonePrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(massZonePrimitive) } catch { /* ignore */ }
    }
    massZonePrimitive = null
    if (smiZonePrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(smiZonePrimitive) } catch { /* ignore */ }
    }
    smiZonePrimitive = null
    if (divergencePrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(divergencePrimitive) } catch { /* ignore */ }
    }
    divergencePrimitive = null
    if (buySellPrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(buySellPrimitive) } catch { /* ignore */ }
    }
    buySellPrimitive = null
    if (temaTurnPrimitive && candleSeries) {
      try { candleSeries.detachPrimitive(temaTurnPrimitive) } catch { /* ignore */ }
    }
    temaTurnPrimitive = null
    if (reversalMarkers) reversalMarkers.detach()
    reversalMarkers = null
    if (bbiSeries) {
      try { chart.removeSeries(bbiSeries) } catch { /* ignore */ }
    }
    bbiSeries = null
    if (limitPriceLineHandles.length > 0 && candleSeries) {
      for (const pl of limitPriceLineHandles) {
        try { candleSeries.removePriceLine(pl) } catch { /* ignore */ }
      }
    }
    limitPriceLineHandles = []
    chart.remove()
    chart = null
    candleSeries = null
    volSeries = null
  }
  ind.ma5 = ind.ma10 = ind.ma20 = ind.ma60 = ind.ma250 = null
  ind.bollU = ind.bollM = ind.bollL = null
  ind.obv = null
  ind.macdHist = ind.macdDif = ind.macdDea = null
  ind.kdjK = ind.kdjD = ind.kdjJ = null
  ind.rsi = null
  ind.atr = null
  ind.vwap = null
  ind.mfi = null
  ind.kama = null
  ind.keltnerU = ind.keltnerM = ind.keltnerL = null
  ind.supertrend = null
  ind.ema12 = ind.ema21 = null
  ind.ichTenkan = ind.ichKijun = ind.ichSpanA = ind.ichSpanB = ind.ichChikou = null
  ind.cci = null
  ind.ttmHist = ind.ttmDots = null
  ind.sar = null
  ind.donchianU = ind.donchianM = ind.donchianL = null
  ind.adx = ind.adxDiP = ind.adxDiM = null
  ind.williamsR = null
  ind.stochRsi = null
  ind.stochRsiD = null
  ind.cmf = null
  ind.aroonUp = ind.aroonDown = null
  ind.cmo = null
  ind.forceIndex = null
  ind.avgAmp5 = null
  ind.avgAmp10 = null
  ind.avgAmp20 = null
  ind.pivotPP = ind.pivotS1 = ind.pivotS2 = ind.pivotR1 = ind.pivotR2 = null
  ind.dema = null
  ind.zigzag = null
  ind.satsLine = null
  ind.satsUpper = null
  ind.satsLower = null
  ind.smcSwingHigh = null
  ind.smcSwingLow = null
  ind.smcIntHigh = null
  ind.smcIntLow = null
  ind.smcBos = null
  ind.smcChoch = null
  ind.smcSwBos = null
  ind.smcSwChoch = null
  ind.smcFvgTop = null
  ind.smcFvgBot = null
  ind.smcObTop = null
  ind.smcObBot = null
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
}

/** 分钟线等：部分 WebView 下逻辑区间回调稀疏，时间区间在拖动时更可靠 */
function onVisibleTimeRangeChanged() {
  if (programmaticRangeDepth > 0 || !candleSeries) return
  tryScheduleLoadOlderFromVisibleRange(null)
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
    const result = await GetStockKLineWithFallback(
      codeSnap,
      effectiveName() || '',
      meta.klt,
      meta.limit,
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
    updateMeasurePreview(param)
    updateWavePreview(param)
    if (param.point === undefined) {
      hoverRawRow.value = null
      clearLongPriceLinePaneCursor()
      if (showChip.value) updateChipFromHover()
      return
    }
    refreshLongPriceLineCursorFromCrosshair(param)
    refreshWavePointCursor(param)
    if (param.time === undefined) {
      hoverRawRow.value = null
      if (showChip.value) updateChipFromHover()
      return
    }
    const bar = param.seriesData.get(candleSeries)
    if (!bar) {
      hoverRawRow.value = null
      if (showChip.value) updateChipFromHover()
      return
    }
    hoverRawRow.value = findRawRowByChartTime(param.time)
    if (showChip.value) updateChipFromHover()
  }
  chart.subscribeCrosshairMove(crosshairMoveHandler)
  chartClickHandler = (param) => {
    if (waveDragSuppressClick) {
      waveDragSuppressClick = false
      return
    }
    if (showMeasure.value) {
      handleMeasureClick(param)
      return
    }
    if (showWave.value) {
      handleWaveClick(param)
      return
    }
    if (longSuppressChartClick) return
    if (!candleSeries || !param.point) return
    if (param.paneIndex != null && param.paneIndex !== 0) return
    if (param.hoveredSeries && param.hoveredSeries !== candleSeries) return
    const y = param.point.y
    const raw = candleSeries.coordinateToPrice(y)
    const price = raw == null ? NaN : Number(raw)
    if (!Number.isFinite(price)) return
    const focusKind = longFocusedPriceField.value
    if (focusKind === 'entry' || focusKind === 'stop' || focusKind === 'takeProfit') {
      applyLongPriceFromChartByField(focusKind, price)
      return
    }
    if (!longClickPickEnabled.value || !showLongPosition.value) return
    applyLongClickPrice(price)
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
const toggleBias = makeToggle(showBias, syncIndicators)
const toggleCandlePatterns = makeToggle(showCandlePatterns, syncIndicators)
const toggleFalseBreak = makeToggle(showFalseBreak, syncIndicators)
const toggleRsiSwing = makeToggle(showRsiSwing, syncIndicators)
const toggleExhaustion = makeToggle(showExhaustion, syncIndicators)
const toggleDoubleReversal = makeToggle(showDoubleReversal, syncIndicators)
const toggleRS = makeToggle(showRS, syncIndicators)
const toggleChipProfit = makeToggle(showChipProfit, syncIndicators)
const toggleMtfScore = makeToggle(showMtfScore, syncIndicators)

// ===== RS 相对强度：基准指数 K 线拉取（按板块自动匹配基准） =====
const rsBenchRows = ref([])
const rsBenchKey = ref('')
const rsBenchLoading = ref(false)
/**
 * A股个股 → 基准指数代码：沪市主板→上证指数、科创板→科创50、深市主板/中小板→深证成指、
 * 创业板→创业板指、北交所→北证50；港美股/加密/指数本身不适用，返回 null。
 */
function rsBenchmarkCodeFor(code) {
  const m = String(code || '').trim().toUpperCase().match(/^(\d{6})\.(SH|SZ|BJ)$/)
  if (!m) return null
  const num = m[1]
  const prefix2 = num.slice(0, 2)
  if (m[2] === 'SH') return prefix2 === '68' ? '000688.SH' : '000001.SH'
  if (m[2] === 'SZ') return prefix2 === '30' ? '399006.SZ' : '399001.SZ'
  if (m[2] === 'BJ') return '899050.BJ'
  return null
}
/** RS 基准行情按 day 键映射（同周期、同复权口径拉取，与主图 K 线逐日对齐） */
function rsBenchCloseMap() {
  const map = new Map()
  for (const r of rsBenchRows.value) {
    const c = Number(r.close)
    const d = extractYmdDatePart(String(r.day || '').replace(/\//g, '-'))
    if (d && Number.isFinite(c) && c > 0) map.set(d, c)
  }
  return map
}
async function ensureRsBenchmark() {
  if (!showRS.value || rsBenchLoading.value) return
  const code = quickIndexCode.value || props.code || internalCode.value
  const bench = rsBenchmarkCodeFor(code)
  if (!bench) return
  const meta = INTERVALS.find((x) => x.klt === activeKlt.value) || INTERVALS[0]
  const key = `${bench}|${meta.klt}|${adjustFlagForRequest.value}`
  if (rsBenchKey.value === key) return
  rsBenchLoading.value = true
  try {
    const result = await GetStockKLineWithFallback(bench, '', meta.klt, meta.limit, adjustFlagForRequest.value)
    const list = Array.isArray(result?.data) ? result.data : []
    rsBenchRows.value = list
    rsBenchKey.value = list.length ? key : ''
    // 基准数据到位后重画，让 RS 曲线从空到有平滑补齐
    if (showRS.value && list.length) syncIndicators()
  } catch {
    rsBenchRows.value = []
    rsBenchKey.value = ''
  } finally {
    rsBenchLoading.value = false
  }
}
watch(
  () => [showRS.value, activeKlt.value, quickIndexCode.value, props.code, internalCode.value, adjustFlagForRequest.value],
  () => { ensureRsBenchmark() },
  { immediate: true },
)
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
/** 循环切换买卖点共振阈值：灵敏(2) → 标准(3) → 严格(4) */
function cycleBuySellScore() {
  const i = BUY_SELL_SCORE_OPTIONS.findIndex(o => o.value === buySellMinScore.value)
  buySellMinScore.value = BUY_SELL_SCORE_OPTIONS[(i + 1) % BUY_SELL_SCORE_OPTIONS.length].value
  syncBuySellPrimitive()
}
const toggleWeisWave = makeToggle(showWeisWave, syncIndicators)
/** 切换背离指标源（RSI/MACD/KDJ），重新检测+重绘 */
function setDivergenceSource(src) {
  if (divergenceSource.value === src) return
  divergenceSource.value = src
  syncDivergencePrimitive()
}
let chipUpdateTimer = null

function toggleChip() {
  showChip.value = !showChip.value
  if (showChip.value) {
    updateChipFromHover()
  }
}

function updateChipFromHover() {
  if (!showChip.value || !mergedRawRows.length) {
    chipItems.value = []
    return
  }
  if (chipUpdateTimer) return
  chipUpdateTimer = setTimeout(() => {
    chipUpdateTimer = null
    doUpdateChip()
  }, 30)
}

function doUpdateChip() {
  if (!showChip.value || !mergedRawRows.length) {
    chipItems.value = []
    return
  }
  const r = hoverRawRow.value ?? defaultLatestRawRow.value
  let rows = mergedRawRows
  if (r) {
    const sk = sortKey(r.day)
    let hi = mergedRawRows.length
    for (let i = 0; i < mergedRawRows.length; i++) {
      if (sortKey(mergedRawRows[i].day) > sk) { hi = i; break }
    }
    rows = hi > 0 ? mergedRawRows.slice(0, hi) : mergedRawRows
  }
  if (!rows.length) {
    chipItems.value = []
    return
  }
  const result = calcChipDistribution(rows, chipBins.value)
  chipItems.value = result.items
  chipMeta.value = {
    avgCost: result.avgCost,
    profitRatio: result.profitRatio,
    current: result.current,
    hoverDate: r ? extractYmdDatePart(String(r.day || '').replace(/\//g, '-')) : '',
    minPrice: result.minPrice || 0,
    maxPrice: result.maxPrice || 0,
  }
  nextTick(() => drawChipCanvas())
}

function pricePropToInputStr(v) {
  if (v == null) return ''
  return String(v).trim()
}

watch(
  () => [props.longEntryPrice, props.longStopLossPrice, props.longTakeProfitPrice, props.costPrice],
  ([e, s, t, c]) => {
    console.log('[DEBUG props watch] triggered, e:', e, 's:', s, 't:', t, 'c:', c, 'candleSeries:', !!candleSeries)
    let needReleaseSuppress = false
    if (e !== undefined) {
      const se = pricePropToInputStr(e)
      console.log('[DEBUG props watch] entry: propVal=', e, 'converted=', se, 'current longEntryStr=', longEntryStr.value)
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
    console.log('[DEBUG props watch] hasPrice:', hasPrice, 'showLongPosition:', showLongPosition.value)
    if (hasPrice) {
      showLongPosition.value = true
      nextTick(() => {
        console.log('[DEBUG props watch] nextTick: calling syncLongPositionPriceLines, candleSeries:', !!candleSeries)
        syncLongPositionPriceLines()
      })
    }
  },
  { immediate: true },
)

watch(longEntryStr, (v) => {
  console.log('[DEBUG longEntryStr watch] v:', v, 'suppress:', suppressLongPriceEmit.value, 'props.longEntryPrice:', props.longEntryPrice)
  if (suppressLongPriceEmit.value) return
  emit('update:longEntryPrice', v)
})
watch(longStopStr, (v) => {
  console.log('[DEBUG longStopStr watch] v:', v, 'suppress:', suppressLongPriceEmit.value, 'props.longStopLossPrice:', props.longStopLossPrice)
  if (suppressLongPriceEmit.value) return
  emit('update:longStopLossPrice', v)
})
watch(longTakeProfitStr, (v) => {
  console.log('[DEBUG longTakeProfitStr watch] v:', v, 'suppress:', suppressLongPriceEmit.value, 'props.longTakeProfitPrice:', props.longTakeProfitPrice)
  if (suppressLongPriceEmit.value) return
  emit('update:longTakeProfitPrice', v)
})
watch(longCostStr, (v) => {
  console.log('[DEBUG longCostStr watch] v:', v, 'suppress:', suppressLongPriceEmit.value, 'props.costPrice:', props.costPrice)
  if (suppressLongPriceEmit.value) return
  emit('update:costPrice', v)
})

onMounted(() => {
  try {
    sidebarCollapsed.value = localStorage.getItem(SIDEBAR_COLLAPSED_KEY) === '1'
  } catch {}
  // 任意交互即预热音频上下文（自动播放策略要求手势后才能出声），并持续在手势中恢复
  window.addEventListener('pointerdown', primeAlertAudioOnGesture)
  window.addEventListener('keydown', primeAlertAudioOnGesture)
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
  disposeChart()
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

// 切换波浪绘制模式：清空已画波浪（不同模式 shape 语义不同，避免混用）+ 同步 primitive
watch(waveMode, (v) => {
  clearAllWave()
  if (wavePrimitive) wavePrimitive.setMode(v)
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
    if (showChip.value) nextTick(() => drawChipCanvas())
  },
)

watch(
  () => props.chartHeight,
  () => {
    nextTick(() => {
      const container = chartContainerRef.value
      if (chart && container) {
        chart.resize(container.clientWidth, container.clientHeight)
      }
      if (showChip.value) drawChipCanvas()
    })
  },
)

watch(
  () => props.realtimeIntervalMs,
  () => setupPoll(),
)

// 数据源变化会改变实际轮询间隔（通达信MAC→10秒），需重建定时器
watch(activeDataSource, () => setupPoll())

watch(
  [showLongPosition, longEntryStr, longStopStr, longTakeProfitStr],
  () => {
    console.log('[DEBUG priceLines watch] triggered, showLongPosition:', showLongPosition.value, 'longEntryStr:', longEntryStr.value)
    if (longPositionDragActive) return
    syncLongPositionPriceLines()
  },
)

watch(showLongPosition, (newVal) => {
  console.log('[DEBUG showLongPosition watch] changed to:', newVal)
  if (newVal && candleSeries) {
    nextTick(() => syncLongPositionPriceLines())
  }
})

</script>

<template>
  <div
    class="lw-kline-root"
    :class="{ 'lw-kline--dark': darkTheme }"
    :style="{ height: typeof chartHeight === 'string' ? chartHeight : chartHeight + 'px' }"
  >
    <div class="lw-kline-body">
      <div class="lw-kline-sidebar" :class="{ 'lw-kline-sidebar--collapsed': sidebarCollapsed }">
        <div v-show="!sidebarCollapsed" class="lw-kline-sidebar__inner">
          <NFlex vertical :size="6">
            <div class="lw-kline-sidebar__section">
              <NText depth="3" style="font-size: 13px; font-weight: 700; display: block; margin-bottom: 4px; padding: 2px 6px; background: rgba(239,68,68,0.08); border-radius: 4px; border-left: 3px solid #ef4444; color: #ef4444">📈趋势</NText>
              <div class="lw-kline-sidebar__group">
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showMA ? 'primary' : 'default'" :secondary="!showMA" @click="toggleMA">MA</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.ma }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showEMA ? 'primary' : 'default'" :secondary="!showEMA" @click="toggleEMA">EMA</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.ema }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showBBI ? 'primary' : 'default'" :secondary="!showBBI" @click="toggleBBI">BBI</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.bbi }}</span>
                </NTooltip>
                <NTooltip v-if="!isBinanceCode && !isBitgetCode && !isOKXCode" :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showLimitLines ? 'primary' : 'default'" :secondary="!showLimitLines" @click="toggleLimitLines">涨跌停</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.limitLines }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showKAMA ? 'primary' : 'default'" :secondary="!showKAMA" @click="toggleKAMA">KAMA</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.kama }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showSupertrend ? 'primary' : 'default'" :secondary="!showSupertrend" @click="toggleSupertrend">STrend</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.supertrend }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showIchimoku ? 'primary' : 'default'" :secondary="!showIchimoku" @click="toggleIchimoku">Ichi</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.ichimoku }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showAroon ? 'primary' : 'default'" :secondary="!showAroon" @click="toggleAroon">Aroon</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.aroon }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showDEMA ? 'primary' : 'default'" :secondary="!showDEMA" @click="toggleDEMA">DEMA</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.dema }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showSATS ? 'primary' : 'default'" :secondary="!showSATS" @click="toggleSATS">SATS</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.sats }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showAlligator ? 'primary' : 'default'" :secondary="!showAlligator" @click="toggleAlligator">Gator</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.alligator }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showHullMA ? 'primary' : 'default'" :secondary="!showHullMA" @click="toggleHullMA">Hull</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.hullMA }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showTEMA ? 'primary' : 'default'" :secondary="!showTEMA" @click="toggleTEMA">TEMA</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.tema }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showTEMASlope ? 'primary' : 'default'" :secondary="!showTEMASlope" @click="toggleTEMASlope">TEMA斜率</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.temaSlope }}</span>
                </NTooltip>
              </div>
            </div>
            <div class="lw-kline-sidebar__section">
              <NText depth="3" style="font-size: 13px; font-weight: 700; display: block; margin-bottom: 4px; padding: 2px 6px; background: rgba(245,158,11,0.08); border-radius: 4px; border-left: 3px solid #f59e0b; color: #d97706">🎢波动</NText>
              <div class="lw-kline-sidebar__group">
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showBOLL ? 'primary' : 'default'" :secondary="!showBOLL" @click="toggleBOLL">BOLL</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.boll }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showKeltner ? 'primary' : 'default'" :secondary="!showKeltner" @click="toggleKeltner">Kelt</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.keltner }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showDonchian ? 'primary' : 'default'" :secondary="!showDonchian" @click="toggleDonchian">Donch</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.donchian }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showATR ? 'primary' : 'default'" :secondary="!showATR" @click="toggleATR">ATR</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.atr }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showAvgAmp ? 'primary' : 'default'" :secondary="!showAvgAmp" @click="toggleAvgAmp">均幅</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.avgAmp }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showTTMSqueeze ? 'primary' : 'default'" :secondary="!showTTMSqueeze" @click="toggleTTMSqueeze">TTM</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.ttmSqueeze }}</span>
                </NTooltip>
              </div>
            </div>
            <div class="lw-kline-sidebar__section">
              <NText depth="3" style="font-size: 13px; font-weight: 700; display: block; margin-bottom: 4px; padding: 2px 6px; background: rgba(234,88,12,0.08); border-radius: 4px; border-left: 3px solid #ea580c; color: #c2410c">🔄反转</NText>
              <div class="lw-kline-sidebar__group">
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showFalseBreak ? 'primary' : 'default'" :secondary="!showFalseBreak" @click="toggleFalseBreak">假突破</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.falseBreak }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showRsiSwing ? 'primary' : 'default'" :secondary="!showRsiSwing" @click="toggleRsiSwing">RSI摆动</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.rsiSwing }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showExhaustion ? 'primary' : 'default'" :secondary="!showExhaustion" @click="toggleExhaustion">衰竭量</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.exhaustion }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showDoubleReversal ? 'primary' : 'default'" :secondary="!showDoubleReversal" @click="toggleDoubleReversal">双底顶</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.doubleReversal }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showTDSequential ? 'primary' : 'default'" :secondary="!showTDSequential" @click="toggleTDSequential">九转</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.tdSequential }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NFlex :size="2" :wrap="false">
                      <NButton size="tiny" :type="showDivergence ? 'primary' : 'default'" :secondary="!showDivergence" @click="toggleDivergence">背离</NButton>
                      <NButton v-if="showDivergence" size="tiny" quaternary style="padding: 0 4px; font-size: 11px" @click="setDivergenceSource(divergenceSource === 'rsi' ? 'macd' : divergenceSource === 'macd' ? 'kdj' : 'rsi')">
                        {{ divergenceSource === 'rsi' ? 'RSI' : divergenceSource === 'macd' ? 'MACD' : 'KDJ' }}
                      </NButton>
                    </NFlex>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.divergence }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showMassIndex ? 'primary' : 'default'" :secondary="!showMassIndex" @click="toggleMassIndex">Mass</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.massIndex }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showCoppock ? 'primary' : 'default'" :secondary="!showCoppock" @click="toggleCoppock">Coppck</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.coppock }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NFlex :size="2" :wrap="false">
                      <NButton size="tiny" :type="showTemaTurn ? 'primary' : 'default'" :secondary="!showTemaTurn" @click="toggleTemaTurn">TEMA转折</NButton>
                      <NButton v-if="showTemaTurn" size="tiny" quaternary style="padding: 0 4px; font-size: 11px" @click="toggleTemaTurnAlertSound">
                        {{ temaTurnAlertSound ? '音开' : '音关' }}
                      </NButton>
                    </NFlex>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.temaTurn }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showSMC ? 'primary' : 'default'" :secondary="!showSMC" @click="toggleSMC">SMC</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.smc }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showFractal ? 'primary' : 'default'" :secondary="!showFractal" @click="toggleFractal">Fractal</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.fractal }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showZigZag ? 'primary' : 'default'" :secondary="!showZigZag" @click="toggleZigZag">ZigZag</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.zigzag }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showSAR ? 'primary' : 'default'" :secondary="!showSAR" @click="toggleSAR">SAR</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.sar }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showBias ? 'primary' : 'default'" :secondary="!showBias" @click="toggleBias">BIAS</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.bias }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showCandlePatterns ? 'primary' : 'default'" :secondary="!showCandlePatterns" @click="toggleCandlePatterns">形态</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.candlePatterns }}</span>
                </NTooltip>
              </div>
            </div>
            <div class="lw-kline-sidebar__section">
              <NText depth="3" style="font-size: 13px; font-weight: 700; display: block; margin-bottom: 4px; padding: 2px 6px; background: rgba(59,130,246,0.08); border-radius: 4px; border-left: 3px solid #3b82f6; color: #2563eb">💫动量</NText>
              <div class="lw-kline-sidebar__group">
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showMACD ? 'primary' : 'default'" :secondary="!showMACD" @click="toggleMACD">MACD</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.macd }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showKDJ ? 'primary' : 'default'" :secondary="!showKDJ" @click="toggleKDJ">KDJ</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.kdj }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showRSI ? 'primary' : 'default'" :secondary="!showRSI" @click="toggleRSI">RSI</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.rsi }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showCCI ? 'primary' : 'default'" :secondary="!showCCI" @click="toggleCCI">CCI</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.cci }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showWilliamsR ? 'primary' : 'default'" :secondary="!showWilliamsR" @click="toggleWilliamsR">W%R</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.williamsR }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showStochRSI ? 'primary' : 'default'" :secondary="!showStochRSI" @click="toggleStochRSI">SRSI</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.stochRsi }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showCMO ? 'primary' : 'default'" :secondary="!showCMO" @click="toggleCMO">CMO</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.cmo }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showAO ? 'primary' : 'default'" :secondary="!showAO" @click="toggleAO">AO</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.ao }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showTRIX ? 'primary' : 'default'" :secondary="!showTRIX" @click="toggleTRIX">TRIX</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.trix }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showTRIXSlope ? 'primary' : 'default'" :secondary="!showTRIXSlope" @click="toggleTRIXSlope">TRIX斜率</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.trixSlope }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showROC ? 'primary' : 'default'" :secondary="!showROC" @click="toggleROC">ROC</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.roc }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showSMI ? 'primary' : 'default'" :secondary="!showSMI" @click="toggleSMI">SMI</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.smi }}</span>
                </NTooltip>
              </div>
            </div>
            <div class="lw-kline-sidebar__section">
              <NText depth="3" style="font-size: 13px; font-weight: 700; display: block; margin-bottom: 4px; padding: 2px 6px; background: rgba(16,185,129,0.08); border-radius: 4px; border-left: 3px solid #10b981; color: #059669">📊量价</NText>
              <div class="lw-kline-sidebar__group">
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showOBV ? 'primary' : 'default'" :secondary="!showOBV" @click="toggleOBV">OBV</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.obv }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showVWAP ? 'primary' : 'default'" :secondary="!showVWAP" @click="toggleVWAP">VWAP</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.vwap }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showMFI ? 'primary' : 'default'" :secondary="!showMFI" @click="toggleMFI">MFI</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.mfi }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showCMF ? 'primary' : 'default'" :secondary="!showCMF" @click="toggleCMF">CMF</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.cmf }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showForceIndex ? 'primary' : 'default'" :secondary="!showForceIndex" @click="toggleForceIndex">FI</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.forceIndex }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showAD ? 'primary' : 'default'" :secondary="!showAD" @click="toggleAD">A/D</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.ad }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showChaikinOsc ? 'primary' : 'default'" :secondary="!showChaikinOsc" @click="toggleChaikinOsc">ChkOsc</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.chaikinOsc }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showVWAPBands ? 'primary' : 'default'" :secondary="!showVWAPBands" @click="toggleVWAPBands">VWBnd</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.vwapBands }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showVolumeProfile ? 'primary' : 'default'" :secondary="!showVolumeProfile" @click="toggleVolumeProfile">VPVR</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.volumeProfile }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NFlex :size="2" :wrap="false">
                      <NButton size="tiny" :type="showBuySell ? 'primary' : 'default'" :secondary="!showBuySell" @click="toggleBuySell">买卖点</NButton>
                      <NButton v-if="showBuySell" size="tiny" quaternary style="padding: 0 4px; font-size: 11px" @click="cycleBuySellScore">
                        {{ buySellScoreLabel }}
                      </NButton>
                      <NButton v-if="showBuySell" size="tiny" quaternary style="padding: 0 4px; font-size: 11px" @click="toggleBuySellAlertSound">
                        {{ buySellAlertSound ? '音开' : '音关' }}
                      </NButton>
                    </NFlex>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.buySell }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showWeisWave ? 'primary' : 'default'" :secondary="!showWeisWave" @click="toggleWeisWave">WWave</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.weisWave }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showChipProfit ? 'primary' : 'default'" :secondary="!showChipProfit" @click="toggleChipProfit">获利盘</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.chipProfit }}</span>
                </NTooltip>
              </div>
            </div>
            <div class="lw-kline-sidebar__section">
              <NText depth="3" style="font-size: 13px; font-weight: 700; display: block; margin-bottom: 4px; padding: 2px 6px; background: rgba(139,92,246,0.08); border-radius: 4px; border-left: 3px solid #8b5cf6; color: #7c3aed">📏强度</NText>
              <div class="lw-kline-sidebar__group">
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showADX ? 'primary' : 'default'" :secondary="!showADX" @click="toggleADX">ADX</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.adx }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showPivot ? 'primary' : 'default'" :secondary="!showPivot" @click="togglePivot">Pivot</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.pivot }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showCHOP ? 'primary' : 'default'" :secondary="!showCHOP" @click="toggleCHOP">CHOP</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.chop }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showElderRay ? 'primary' : 'default'" :secondary="!showElderRay" @click="toggleElderRay">Elder</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.elderRay }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showUlcerIndex ? 'primary' : 'default'" :secondary="!showUlcerIndex" @click="toggleUlcerIndex">Ulcer</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.ulcerIndex }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showSignalRatio ? 'primary' : 'default'" :secondary="!showSignalRatio" @click="toggleSignalRatio">信号比</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.signalRatio }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showRS ? 'primary' : 'default'" :secondary="!showRS" @click="toggleRS">RS</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.rs }}</span>
                </NTooltip>
                <NTooltip :delay="500" placement="right-start">
                  <template #trigger>
                    <NButton size="tiny" :type="showMtfScore ? 'primary' : 'default'" :secondary="!showMtfScore" @click="toggleMtfScore">共振</NButton>
                  </template>
                  <span style="display: block; white-space: pre-line; text-align: left">{{ indicatorTips.mtfScore }}</span>
                </NTooltip>
                <NButton
                  v-if="SHOW_CHIP_TOOLBAR_BUTTON"
                  size="tiny"
                  :type="showChip ? 'primary' : 'default'"
                  :secondary="!showChip"
                  @click="toggleChip"
                >
                  筹码
                </NButton>
              </div>
            </div>
          </NFlex>
        </div>
        <button
          type="button"
          class="lw-kline-sidebar__toggle"
          :title="sidebarCollapsed ? '展开指标栏' : '收起指标栏'"
          @click="toggleSidebar"
        >{{ sidebarCollapsed ? '›' : '‹' }}</button>
      </div>
      <div class="lw-kline-main">
        <NFlex :size="6" wrap style="row-gap: 4px; align-items: center">
          <div v-if="displayCode || displayName" class="lw-kline-title">
            <span class="lw-kline-toolbar-name">{{ displayName || displayCode }}</span>
            <span v-if="displayName && displayCode" class="lw-kline-toolbar-code">{{ displayCode }}</span>
          </div>
          <template v-if="displayCode">
            <NDropdown
              v-if="!isFollowed"
              trigger="click"
              :options="followGroupOptions"
              :menu-props="() => ({ style: 'max-height:300px; overflow-y:auto;' })"
              :disabled="followLoading"
              @select="handleFollowSelect"
              placement="bottom-start"
            >
              <NButton size="tiny" type="primary" :loading="followLoading" secondary>
                + 关注
              </NButton>
            </NDropdown>
            <NTooltip :delay="500">
              <template #trigger>
                <NButton
                  v-if="isFollowed"
                  size="tiny"
                  type="success"
                  :loading="followLoading"
                  secondary
                  @click="unfollowStock"
                >
                  ✓ 已关注
                </NButton>
              </template>
              <span>点击取消关注</span>
            </NTooltip>
          </template>
          <span style="width: 12px" />
          <NText depth="3" style="font-size: 12px; margin-right: 2px">指数</NText>
          <NButton
            v-for="qi in QUICK_INDEXES"
            :key="qi.key"
            size="tiny"
            :type="quickIndexKey === qi.key ? 'primary' : 'default'"
            :secondary="quickIndexKey !== qi.key"
            :title="quickIndexKey === qi.key ? '点击返回当前标的' : ('切换查看 ' + qi.label)"
            @click="onQuickIndexSelect(qi)"
          >
            {{ qi.label }}
          </NButton>
          <span style="width: 12px" />
          <NText depth="3" style="font-size: 12px; margin-right: 2px">周期</NText>
          <NButton
            v-for="it in INTERVALS"
            :key="it.klt"
            size="tiny"
            :type="activeKlt === it.klt ? 'primary' : 'default'"
            :secondary="activeKlt !== it.klt"
            @click="onSelectKlt(it.klt)"
          >
            {{ it.label }}
          </NButton>
          <span style="width: 12px" />
          <template v-if="DAILY_LIKE_KLT.has(activeKlt) && !isEtfCode.value && !isBinanceCode && !isBitgetCode && !isOKXCode">
            <NText depth="3" style="font-size: 12px; margin-right: 2px">复权</NText>
            <NButton
              v-for="opt in ADJUST_OPTIONS"
              :key="opt.value"
              size="tiny"
              :type="activeAdjust === opt.value ? 'primary' : 'default'"
              :secondary="activeAdjust !== opt.value"
              @click="activeAdjust = opt.value"
            >
              {{ opt.label }}
            </NButton>
            <span style="width: 12px" />
          </template>
          <NText depth="3" style="font-size: 12px; margin-right: 2px">多单</NText>
          <NButton
            size="tiny"
            :type="showLongPosition ? 'primary' : 'default'"
            :secondary="!showLongPosition"
            @click="toggleLongPosition"
          >
            价位线
          </NButton>
          <NButton
            size="tiny"
            :type="showMeasure ? 'primary' : 'default'"
            :secondary="!showMeasure"
            @click="toggleMeasure"
            title="画框测量涨跌幅（ESC 清除）"
          >
            测量
          </NButton>
          <NButton
            size="tiny"
            :type="showWave ? 'primary' : 'default'"
            :secondary="!showWave"
            @click="toggleWave"
            title="波浪理论绘图（5浪 / 3浪预测，ESC 清除，Ctrl+Z 撤销）"
          >
            波浪
          </NButton>
          <template v-if="showWave">
            <NButton
              v-for="opt in WAVE_MODE_OPTIONS"
              :key="opt.value"
              size="tiny"
              :type="waveMode === opt.value ? 'primary' : 'default'"
              :secondary="waveMode !== opt.value"
              @click="waveMode = opt.value"
            >
              {{ opt.label }}
            </NButton>
          </template>
          <NDropdown
            trigger="click"
            :options="drawingToolOptions"
            placement="bottom-start"
            @select="onDrawingToolSelect"
          >
            <NButton
              size="tiny"
              :type="drawingActiveTool ? 'primary' : 'default'"
              :secondary="!drawingActiveTool"
              title="绘图工具（趋势线/斐波那契/仓位预测，ESC 清除，Ctrl+Z 撤销）"
            >
              {{ drawingActiveToolLabel }} ▾
            </NButton>
          </NDropdown>
          <NButton
            v-if="drawingTotalCount > 0"
            size="tiny"
            secondary
            @click="clearAllDrawings"
            title="清空所有绘图"
          >
            清空({{ drawingTotalCount }})
          </NButton>
          <NInput
            v-model:value="longEntryStr"
            size="tiny"
            placeholder="开仓"
            style="width: 80px"
            clearable
            @focus="onLongPriceInputFocus('entry')"
            @blur="onLongPriceInputBlur"
          />
          <NInput
            v-model:value="longStopStr"
            size="tiny"
            placeholder="止损"
            style="width: 80px"
            clearable
            @focus="onLongPriceInputFocus('stop')"
            @blur="onLongPriceInputBlur"
          />
          <NInput
            v-model:value="longTakeProfitStr"
            size="tiny"
            placeholder="止盈"
            style="width: 80px"
            clearable
            @focus="onLongPriceInputFocus('takeProfit')"
            @blur="onLongPriceInputBlur"
          />
          <NButton size="tiny" secondary @click="fillLongEntryFromLatestClose">
            最新收盘
          </NButton>
          <NButton
            size="tiny"
            :type="longClickPickEnabled ? 'primary' : 'default'"
            :secondary="!longClickPickEnabled"
            @click="toggleLongClickPick"
          >
            设置价位线
          </NButton>
          <NButton
            v-if="longClickPickEnabled"
            size="tiny"
            quaternary
            @click="resetLongClickSequence"
          >
            重置
          </NButton>
          <NText
            v-if="longFocusChartHint"
            depth="3"
            class="lw-kline-longpos-focus-hint"
          >
            {{ longFocusChartHint }}
          </NText>
          <NText
            v-if="longClickPickEnabled && showLongPosition"
            depth="3"
            class="lw-kline-longpos-click-hint"
          >
            点击K线设置{{ longClickNextLabel }}
          </NText>
          <NText v-if="longPositionHint" depth="3" class="lw-kline-longpos-hint">
            {{ longPositionHint }}
          </NText>
        </NFlex>
        <div
          class="lw-kline-crosshair-strip"
          :class="{ 'lw-kline-crosshair-strip--dark': darkTheme }"
        >
          <template v-if="crosshairPanel">
            <div class="lw-kline-crosshair-strip__head">
              <span class="lw-kline-crosshair-strip__date">{{ crosshairPanel.title }}</span>
              <template v-if="titleQuote">
                <span class="lw-kline-crosshair-strip__quote" :style="{ color: titleQuote.color }">{{ titleQuote.price }}</span>
                <span class="lw-kline-crosshair-strip__quote-pct" :style="{ color: titleQuote.color }">{{ titleQuote.pct }}</span>
              </template>
            </div>
            <div class="lw-kline-crosshair-strip__grid">
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">开盘</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cOpenClose }">{{
                  crosshairPanel.open
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">收盘</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cOpenClose }">{{
                  crosshairPanel.close
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">最高</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cHigh }">{{
                  crosshairPanel.high
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">最低</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cLow }">{{
                  crosshairPanel.low
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">涨跌幅</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cChg }">{{
                  crosshairPanel.changePercent
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">涨跌额</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cChg }">{{
                  crosshairPanel.changeValue
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">成交量</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cNeu }">{{
                  crosshairPanel.volume
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">成交额</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cNeu }">{{
                  crosshairPanel.amount
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">振幅</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cNeu }">{{
                  crosshairPanel.amplitude
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">均幅5</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cNeu }">{{
                  crosshairPanel.avgAmp5
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">均幅10</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cNeu }">{{
                  crosshairPanel.avgAmp10
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">均幅20</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cNeu }">{{
                  crosshairPanel.avgAmp20
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">换手率</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cNeu }">{{
                  crosshairPanel.turnoverRate
                }}</span>
              </span>
              <span class="lw-kline-kv">
                <span class="lw-kline-crosshair-strip__k">量比</span>
                <span class="lw-kline-crosshair-strip__v" :style="{ color: crosshairPanel.cChg }">{{
                  crosshairPanel.volumeRatio
                }}</span>
              </span>
            </div>
          </template>
          <NText v-else depth="3" style="font-size: 11px; line-height: 1.5">
            {{ loading ? '加载中…' : '暂无 K 线数据' }}
          </NText>
        </div>
        <div
          v-if="indicatorSignalSummary"
          class="lw-kline-signal-summary"
          :class="{ 'lw-kline-signal-summary--dark': darkTheme }"
        >
          <div class="lw-kline-signal-summary__head">
            <span class="lw-kline-signal-summary__title">指标信号汇总</span>
            <span class="lw-kline-signal-summary__total">共 {{ indicatorSignalSummary.total }} 项</span>
          </div>
          <div class="lw-kline-signal-summary__bar">
            <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--bullish" :style="{ width: indicatorSignalSummary.bullishPct + '%' }"></div>
            <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--bearish" :style="{ width: indicatorSignalSummary.bearishPct + '%' }"></div>
            <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--oscillating" :style="{ width: indicatorSignalSummary.oscillatingPct + '%' }"></div>
            <div class="lw-kline-signal-summary__bar-seg lw-kline-signal-summary__bar-seg--neutral" :style="{ width: indicatorSignalSummary.neutralPct + '%' }"></div>
          </div>
          <div class="lw-kline-signal-summary__legend">
            <span class="lw-kline-signal-summary__legend-item">
              <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--bullish"></span>
              看多 {{ indicatorSignalSummary.bullish }} ({{ indicatorSignalSummary.bullishPct }}%)
            </span>
            <span class="lw-kline-signal-summary__legend-item">
              <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--bearish"></span>
              看空 {{ indicatorSignalSummary.bearish }} ({{ indicatorSignalSummary.bearishPct }}%)
            </span>
            <span class="lw-kline-signal-summary__legend-item">
              <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--oscillating"></span>
              震荡 {{ indicatorSignalSummary.oscillating }} ({{ indicatorSignalSummary.oscillatingPct }}%)
            </span>
            <span class="lw-kline-signal-summary__legend-item">
              <span class="lw-kline-signal-summary__dot lw-kline-signal-summary__dot--neutral"></span>
              中性 {{ indicatorSignalSummary.neutral }} ({{ indicatorSignalSummary.neutralPct }}%)
            </span>
          </div>
          <div class="lw-kline-signal-summary__tags">
            <span
              v-for="s in indicatorSignalSummary.signals"
              :key="s.name"
              class="lw-kline-signal-summary__tag"
              :class="'lw-kline-signal-summary__tag--' + s.signal"
            >{{ s.name }}</span>
          </div>
        </div>
        <NText v-if="errorText" type="error" style="font-size: 12px">{{ errorText }}</NText>
        <div class="lw-kline-chart-wrap">
          <div
            ref="chartContainerRef"
            class="lw-kline-chart"
          />
          <div
            v-if="showChip"
            class="lw-chip"
            :class="{ 'lw-chip--dark': darkTheme }"
          >
            <div class="lw-chip__head">
              <span class="lw-chip__title">筹码分布</span>
              <span v-if="chipMeta.hoverDate" class="lw-chip__meta">
                {{ chipMeta.hoverDate }}
              </span>
              <span v-if="chipItems.length" class="lw-chip__meta">
                均成本 {{ chipMeta.avgCost.toFixed(priceDecimalsFor(chipMeta.avgCost)) }} · 获利
                {{ (chipMeta.profitRatio * 100).toFixed(1) }}%
              </span>
            </div>
            <div v-if="!chipItems.length" class="lw-chip__empty">
              {{ mergedRawRows.length ? '移动鼠标到K线查看' : '暂无K线数据' }}
            </div>
            <canvas
              v-show="chipItems.length"
              ref="chipCanvasRef"
              class="lw-chip__canvas"
            />
          </div>
        </div>
      </div>
    </div>
  </div>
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
.lw-kline-sidebar {
  flex: 0 0 auto;
  position: relative;
  display: flex;
  flex-direction: column;
  /* 一行放 4 个指标按钮所需的宽度；窄屏时按视口收缩 */
  width: clamp(260px, 20vw, 340px);
  min-width: 240px;
  /* 靠 .lw-kline-body 的 stretch 与右侧 K 线区等高铺满 */
  overflow: hidden;
  transition: width 0.15s ease;
}
/* 收起后只留一条窄边，宽度让给 K 线 */
.lw-kline-sidebar--collapsed {
  width: 18px;
  min-width: 18px;
}
.lw-kline--dark .lw-kline-sidebar {
  border-color: #3f3f46;
}
.lw-kline-sidebar__inner {
  position: absolute;
  inset: 0;
  min-width: 0;
  min-height: 0;
  /* 指标放不下时自身滚动，不撑高页面 */
  overflow-y: auto;
  overflow-x: hidden;
  scrollbar-width: none;
  padding-right: 2px;
}
.lw-kline-sidebar__inner::-webkit-scrollbar {
  display: none;
}
/* 收起/展开按钮：钉在指标栏右上角，不随指标列表滚动 */
.lw-kline-sidebar__toggle {
  position: absolute;
  top: 2px;
  right: 2px;
  z-index: 5;
  width: 16px;
  height: 16px;
  padding: 0;
  line-height: 1;
  font-size: 12px;
  cursor: pointer;
  border: 1px solid #e2e8f0;
  border-radius: 3px;
  background: #ffffff;
  color: #64748b;
}
.lw-kline-sidebar__toggle:hover {
  color: #0ea5e9;
  border-color: #0ea5e9;
}
.lw-kline--dark .lw-kline-sidebar__toggle {
  background: #18181b;
  border-color: #3f3f46;
  color: #94a3b8;
}
.lw-kline--dark .lw-kline-sidebar__toggle:hover {
  color: #38bdf8;
  border-color: #38bdf8;
}
.lw-kline-sidebar__section {
  margin-bottom: 6px;
}
/* 指标按钮一行 4 个，行数减半便于整屏显示 */
.lw-kline-sidebar .lw-kline-sidebar__group {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 4px;
}
.lw-kline-sidebar .lw-kline-sidebar__group > .n-button {
  width: 100%;
  min-width: 0;
}
/* 带附加开关的复合项（背离/买卖点/TEMA转折）占两列，否则会挤出格子 */
.lw-kline-sidebar .lw-kline-sidebar__group > .n-flex {
  grid-column: span 2;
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
.lw-kline-toolbar-name {
  font-size: 14px;
  font-weight: 700;
  white-space: nowrap;
}
.lw-kline-toolbar-code {
  font-size: 12px;
  font-weight: 400;
  color: #94a3b8;
  margin-left: 2px;
}
.lw-kline--dark .lw-kline-toolbar-code {
  color: #64748b;
}
.lw-kline-title {
  display: inline-flex;
  align-items: baseline;
  gap: 6px;
  margin-right: 4px;
}
.lw-kline-longpos-hint {
  font-size: 11px;
  line-height: 1.4;
  min-width: 0;
  flex: 1 1 200px;
  overflow-wrap: anywhere;
}
.lw-kline-longpos-click-hint {
  font-size: 11px;
  line-height: 1.4;
  min-width: 0;
  flex: 1 1 220px;
  color: #0ea5e9;
  overflow-wrap: anywhere;
}
.lw-kline--dark .lw-kline-longpos-click-hint {
  color: #38bdf8;
}
.lw-kline-longpos-focus-hint {
  font-size: 11px;
  line-height: 1.4;
  min-width: 0;
  flex: 1 1 220px;
  color: #d97706;
  overflow-wrap: anywhere;
}
.lw-kline--dark .lw-kline-longpos-focus-hint {
  color: #fbbf24;
}
.lw-kline-crosshair-strip {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: 6px 8px;
  border-radius: 6px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
  overflow-x: auto;
  overflow-y: hidden;
}
.lw-kline-crosshair-strip--dark {
  border-color: #3f3f46;
  background: #18181b;
}
.lw-kline-crosshair-strip__head {
  display: flex;
  align-items: baseline;
  justify-content: center;
  gap: 8px;
  margin-bottom: 4px;
}
.lw-kline-crosshair-strip__quote {
  font-weight: 700;
  font-size: 13px;
  white-space: nowrap;
}
.lw-kline-crosshair-strip__quote-pct {
  font-weight: 600;
  font-size: 12px;
  white-space: nowrap;
}
.lw-kline-crosshair-strip__date {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-kline-crosshair-strip--dark .lw-kline-crosshair-strip__date {
  color: #f1f5f9;
}
.lw-kline-kv {
  display: inline-flex;
  align-items: baseline;
  gap: 4px;
  white-space: nowrap;
  flex-shrink: 0;
}
.lw-kline-crosshair-strip__grid {
  display: flex;
  flex-wrap: wrap;
  align-items: baseline;
  column-gap: 14px;
  row-gap: 4px;
  font-size: 11px;
  min-width: 0;
}
.lw-kline-crosshair-strip__k {
  color: #64748b;
  white-space: nowrap;
}
.lw-kline-crosshair-strip--dark .lw-kline-crosshair-strip__k {
  color: #94a3b8;
}
.lw-kline-crosshair-strip__v {
  font-variant-numeric: tabular-nums;
  min-width: 0;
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

.lw-chip {
  width: 160px;
  flex: 0 0 160px;
  min-height: 0;
  height: 100%;
  border-radius: 4px;
  border: 1px solid #e2e8f0;
  background: #ffffff;
  box-sizing: border-box;
  padding: 8px;
  overflow: hidden;
  display: flex;
  flex-direction: column;
}
.lw-chip--dark {
  border-color: #27272a;
  background: #141414;
}
.lw-chip__head {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
  margin-bottom: 6px;
  flex-wrap: wrap;
}
.lw-chip__title {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-chip--dark .lw-chip__title {
  color: #f1f5f9;
}
.lw-chip__meta {
  font-size: 11px;
  color: #64748b;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.lw-chip--dark .lw-chip__meta {
  color: #94a3b8;
}
.lw-chip__empty {
  font-size: 11px;
  color: #64748b;
}
.lw-chip--dark .lw-chip__empty {
  color: #94a3b8;
}
.lw-chip__canvas {
  flex: 1 1 auto;
  width: 100%;
  min-height: 0;
  display: block;
}
.lw-kline-signal-summary {
  width: 100%;
  max-width: 100%;
  min-width: 0;
  box-sizing: border-box;
  padding: 6px 8px;
  border-radius: 6px;
  border: 1px solid #e2e8f0;
  background: #f8fafc;
}
.lw-kline-signal-summary--dark {
  border-color: #3f3f46;
  background: #18181b;
}
.lw-kline-signal-summary__head {
  display: flex;
  align-items: center;
  gap: 8px;
  margin-bottom: 6px;
}
.lw-kline-signal-summary__title {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__title {
  color: #f1f5f9;
}
.lw-kline-signal-summary__total {
  font-size: 11px;
  color: #64748b;
  white-space: nowrap;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__total {
  color: #94a3b8;
}
.lw-kline-signal-summary__bar {
  display: flex;
  height: 8px;
  border-radius: 4px;
  overflow: hidden;
  background: #e2e8f0;
  margin-bottom: 6px;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__bar {
  background: #3f3f46;
}
.lw-kline-signal-summary__bar-seg {
  height: 100%;
  min-width: 0;
  transition: width 0.3s ease;
}
.lw-kline-signal-summary__bar-seg--bullish { background: #ef4444; }
.lw-kline-signal-summary__bar-seg--bearish { background: #22c55e; }
.lw-kline-signal-summary__bar-seg--oscillating { background: #f59e0b; }
.lw-kline-signal-summary__bar-seg--neutral { background: #94a3b8; }
.lw-kline-signal-summary__legend {
  display: flex;
  flex-wrap: wrap;
  gap: 8px 14px;
  margin-bottom: 6px;
  font-size: 11px;
  color: #334155;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__legend {
  color: #cbd5e1;
}
.lw-kline-signal-summary__legend-item {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  white-space: nowrap;
}
.lw-kline-signal-summary__dot {
  display: inline-block;
  width: 8px;
  height: 8px;
  border-radius: 50%;
  flex-shrink: 0;
}
.lw-kline-signal-summary__dot--bullish { background: #ef4444; }
.lw-kline-signal-summary__dot--bearish { background: #22c55e; }
.lw-kline-signal-summary__dot--oscillating { background: #f59e0b; }
.lw-kline-signal-summary__dot--neutral { background: #94a3b8; }
.lw-kline-signal-summary__tags {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}
.lw-kline-signal-summary__tag {
  display: inline-block;
  font-size: 10px;
  line-height: 1;
  padding: 3px 6px;
  border-radius: 3px;
  white-space: nowrap;
}
.lw-kline-signal-summary__tag--bullish {
  background: #fef2f2;
  color: #dc2626;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--bullish {
  background: #450a0a;
  color: #fca5a5;
}
.lw-kline-signal-summary__tag--bearish {
  background: #f0fdf4;
  color: #16a34a;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--bearish {
  background: #052e16;
  color: #86efac;
}
.lw-kline-signal-summary__tag--oscillating {
  background: #fffbeb;
  color: #d97706;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--oscillating {
  background: #451a03;
  color: #fcd34d;
}
.lw-kline-signal-summary__tag--neutral {
  background: #f1f5f9;
  color: #475569;
}
.lw-kline-signal-summary--dark .lw-kline-signal-summary__tag--neutral {
  background: #1e293b;
  color: #94a3b8;
}
</style>
