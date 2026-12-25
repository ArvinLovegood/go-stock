<script setup>
import { GetStockEastMoneyKLine, GetStockEastMoneyKLinePage, GetStockKLineWithFallback, GetStockKLinePageWithFallback, GetStockOrderFlow, GetStockOrderFlowPriceDist, Follow, UnFollow, GetFollowList, GetGroupList, AddStockGroup, AddGroup } from '../../wailsjs/go/main/StockService'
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
import { NAlert, NButton, NDropdown, NDrawer, NDrawerContent, NFlex, NInput, NModal, NSelect, NSpin, NTag, NText, NTooltip, useMessage } from 'naive-ui'
import { computed, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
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
import KlineIndicatorSidebar from './kline/KlineIndicatorSidebar.vue'
import { useKlinePrimitives } from './kline/useKlinePrimitives'
import { useKlineDrawing } from './kline/useKlineDrawing'
import { useLongPositionDrag } from './kline/useLongPositionDrag'
import { useKlineIndicators } from './kline/useKlineIndicators'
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
// ===== 板块/概念 tag（通达信 MAC 所属板块接口：名称与涨跌幅一体，仅 A 股） =====
import { GetTdxSymbolBelongBoard } from '../../wailsjs/go/main/StockService'
import { GetAiConfigs } from '../../wailsjs/go/main/AgentService'
import { SaveImage, SaveNewsAIMarkdown, ShareText } from '../../wailsjs/go/main/SystemService'
import { shareToDanmuChat, isShareInFlight } from '../utils/danmuShare'
import { klineAiStore, startKlineAiTask, abortKlineAiTask, ensureKlineAiStreamListener, getActiveKlineAiTask, createFollowUpBlock, persistKlineAiPrefs } from './kline/aiAnalysisStore'
import { AsyncMdPreview } from '../utils/mdEditorAsync'
const boardQuotesRef = ref([])
/** 仅 A 股请求所属板块（000721.SZ / sh000001 / 600519 等格式） */
const isAshareCode = (code) => /^(SH|SZ|BJ)?\d{6}(\.(SH|SZ|BJ))?$/.test(String(code || '').toUpperCase())
// MAC 返回的 BoardType 为数字代码文本，实测口径：12=行业、4=概念、5=风格、3=地区
const boardIndustries = computed(() => boardQuotesRef.value.filter((it) => it.boardType === '12' || /HY|行业/i.test(String(it.boardType || ''))))
const boardConcepts = computed(() => boardQuotesRef.value.filter((it) => it.boardType === '4' || /GN|概念/i.test(String(it.boardType || ''))))
const displayIndustry = computed(() => boardIndustries.value[0]?.boardName || '')
const displayConcepts = computed(() => boardConcepts.value.slice(0, 4).map((it) => it.boardName))
const extraConceptCount = computed(() => Math.max(0, boardConcepts.value.length - 4))
const allConceptsText = computed(() => boardConcepts.value.map((it) => it.boardName).join('、'))
function pctFor(name) {
  const it = boardQuotesRef.value.find((x) => x.boardName === name)
  if (!it || !it.preClose) return undefined
  return (it.price - it.preClose) / it.preClose * 100
}
const pctTextFor = (name) => {
  const p = pctFor(name)
  return p === undefined ? '' : ` ${p > 0 ? '+' : ''}${p.toFixed(2)}%`
}
const tagTypeFor = (name) => {
  const p = pctFor(name)
  if (p === undefined) return 'default'
  return p > 0 ? 'error' : p < 0 ? 'success' : 'default'
}
async function loadBoardQuotes() {
  // 板块K线视图下保留个股的板块 tag（可继续切换其它板块或点关闭返回）
  if (boardViewCode.value) return
  const code = displayCode.value
  if (!code || !isAshareCode(code)) {
    boardQuotesRef.value = []
    return
  }
  try {
    const list = await GetTdxSymbolBelongBoard(code)
    boardQuotesRef.value = Array.isArray(list) ? list : []
  } catch { /* 涨幅获取失败静默，tag 只显示名称 */ boardQuotesRef.value = [] }
}
watch(displayCode, (code) => { if (code) loadBoardQuotes() })
// ===== 板块K线视图：点击板块/概念 tag 切换查看该板块指数 K 线（通达信 880/881 板块代码，走 MAC 数据源） =====
/** 点击板块/概念 tag：切入该板块 K 线；再次点击当前板块 tag 返回个股 */
function onBoardTagClick(boardName) {
  const item = boardQuotesRef.value.find((x) => x.boardName === boardName)
  if (!item?.boardCode) return
  const code = `${item.boardCode}.SH` // 通达信 880/881 板块指数挂在沪市
  if (boardViewCode.value === code) {
    exitBoardView()
    return
  }
  boardViewCode.value = code
  boardViewName.value = boardName
  loadData()
  setupPoll()
}
/** 退出板块K线视图，回到个股 */
function exitBoardView() {
  if (!boardViewCode.value) return
  boardViewCode.value = ''
  boardViewName.value = ''
  loadData()
  setupPoll()
}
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

// ===== AI 分析：把当前标的的行情/K线/板块快照交给 AI，判断位置与操作建议 =====
// 状态存放在模块级 klineAiStore（见 ./kline/aiAnalysisStore.js）：
// 多任务并行——每个分析任务独立存放在 store.tasks，关闭抽屉/切换页面/切换标的不影响后台任务；
// 面板通过 store.activeTaskId 在任务间切换查看。这里用 computed 桥接成本组件模板使用的名字。
const aiState = klineAiStore
const aiPanelShow = computed({
  get: () => aiState.show,
  set: v => { aiState.show = v },
})
/** 面板正在查看的任务 */
const aiActiveTask = computed(() => getActiveKlineAiTask())
/** 面板查看的任务与当前标的是否不同 */
const aiTaskMismatch = computed(() => {
  const t = aiActiveTask.value
  return !!(t && t.code && t.code !== effectiveCode())
})
/** 面板是否有可展示的任务 */
const aiPanelActive = computed(() => !!aiActiveTask.value)
/** 面板绑定当前任务的状态/输出 */
const aiLoading = computed(() => !!aiActiveTask.value?.loading)
const aiResult = computed(() => aiActiveTask.value?.result || '')
const aiStatus = computed(() => aiActiveTask.value?.status || '')
/** 任务切换下拉选项 */
const aiTaskOptions = computed(() => aiState.tasks.map(t => ({
  label: `${t.name || t.code}${t.loading ? '（分析中）' : t.status === '已中止' ? '（已中止）' : ''}`,
  value: t.id,
})))
const aiActiveTaskId = computed({
  get: () => aiState.activeTaskId,
  set: v => { aiState.activeTaskId = v },
})
const aiConfigs = computed(() => aiState.configs)
const aiConfigId = computed({
  get: () => aiState.configId,
  set: v => { aiState.configId = v },
})
const aiConfigOptions = computed(() => aiConfigs.value.map(c => ({ label: c.name, value: c.ID })))
const aiMode = computed({
  get: () => aiState.mode,
  set: v => { aiState.mode = v },
})
// 记住用户上次选择的模型/模式：变更即持久化，下次打开面板自动恢复
// 注意：必须在 aiConfigId/aiMode 声明之后——watch 的 sources 数组注册时立即求值，声明在前会触发 TDZ ReferenceError
watch([aiConfigId, aiMode], () => persistKlineAiPrefs())
const aiModeOptions = [
  // 图标与 AI 助手模式选择保持同款风格（⚡快速 🔬DeepAgents）
  { label: '⚡ 快速总结（不查数据）', value: 'summary' },
  { label: '🔧 带工具（可查实时数据）', value: 'tools' },
  { label: '💡 带工具+深度思考', value: 'deep' },
  { label: '🔬 DeepAgent（深度智能体）', value: 'deepagent' },
]
/** 抽屉宽度与 AI 助手抽屉一致：78vw，最大 1100px */
const aiDrawerWidth = computed(() => Math.round(Math.min(window.innerWidth * 0.78, 1100)))

const AI_ANALYSIS_PROMPT = `请基于我提供的数据快照，以资深A股操盘手的视角分析该标的，重点回答：
1. **位置研判**：当前价格处于什么位置（阶段高位/中继/低位），前期涨幅是否已充分调整、是否调整到位？结合均线系统、支撑压力位、量价关系和筹码结构说明依据。
2. **买入判断**：当前位置是否适合买入？给出明确结论（可买/观望/不可买）与理由，如果可买，给出理想的介入价格区间和触发条件。
3. **操作建议**：具体的操作计划——建议仓位比例、止损价位与止损逻辑、止盈目标区间、加仓/减仓的触发条件。
4. **风险提示**：主要风险点与证伪信号。

要求：
- 结论必须明确、可执行，不要模棱两可；数据不足的部分如实说明，不要编造。
- 直接输出 Markdown；最后一行注明「以上分析由 AI 生成，仅供参考，不构成投资建议」。`

/** 打开分析面板：不自动发起分析，先加载模型配置供选择 */
function openAiPanel() {
  aiPanelShow.value = true
  ensureKlineAiStreamListener()
  forceAiDrawerOnTop()
  if (!aiConfigs.value.length) {
    GetAiConfigs().then(list => {
      aiState.configs = list || []
      // 恢复上次选择的模型（localStorage）；已选模型不在列表中（配置被删）时回退到第一个
      const ids = aiState.configs.map(c => c.ID)
      if (!aiConfigId.value || !ids.includes(aiConfigId.value)) {
        aiConfigId.value = aiState.configs[0]?.ID || 0
      }
    }).catch(() => {})
  }
}

/**
 * 兜底强制置顶：本组件可能嵌在 AI 助手的 K线弹窗（NModal z-index=10010）内，
 * 实测此时抽屉容器仍可能被压在弹窗之下（naive-ui 容器分层在嵌套 teleport 场景不可靠）。
 * 打开抽屉后直接在 DOM 上找到本抽屉容器强制 z-index=10060（以模式选择器的标记类定位），
 * 多次重试覆盖 LazyTeleport 挂载与过渡动画的时序；无论容器落在 body 还是弹窗内都有效。
 */
/** 全量层级快照：body 下所有浮层容器的 z-index，用于定位盖住抽屉/菜单的元素 */
function logBodyLayers(tag) {
  const snapshot = Array.from(document.body.children)
    .map(el => {
      const cls = String(el.className || '').split(' ')[0] || el.tagName
      return `${cls}:${el.style.zIndex || getComputedStyle(el).zIndex}`
    })
    .join(' | ')
  console.warn(`[kline-ai] body layers (${tag}):`, snapshot)
}

function forceAiDrawerOnTop() {
  const apply = () => {
    document.querySelectorAll('.n-drawer-container').forEach(el => {
      if (!el.querySelector('.lw-ai-mode-select')) return
      const current = el.style.zIndex || getComputedStyle(el).zIndex
      if (current !== '10060') {
        console.warn('[kline-ai] force drawer container z-index:', current, '-> 10060, parent=', el.parentElement?.className || el.parentElement?.tagName)
        el.style.zIndex = '10060'
      }
      logBodyLayers('drawer open')
    })
  }
  nextTick(apply)
  setTimeout(apply, 100)
  setTimeout(apply, 400)
}

// 抽屉显隐日志：区分"抽屉被关闭"与"抽屉被遮挡"两种现象
watch(aiPanelShow, v => console.warn('[kline-ai] drawer show =', v))
// 下拉菜单开合日志：抓菜单打开瞬间的 body 层级快照，确认菜单是否被 teleport 出抽屉
function onAiMenuToggle(show) {
  if (!show) return
  console.warn('[kline-ai] select menu opened')
  nextTick(() => {
    logBodyLayers('menu open')
    // 精确诊断：抽屉容器/抽屉本体的几何与视觉状态（定位是否被 transform 移出屏幕、是否被隐藏）
    const dumpEl = el => {
      if (!el) return null
      const cs = getComputedStyle(el)
      const r = el.getBoundingClientRect()
      return { rect: [Math.round(r.x), Math.round(r.y), Math.round(r.width), Math.round(r.height)], display: cs.display, vis: cs.visibility, op: cs.opacity, transform: cs.transform, z: el.style.zIndex || cs.zIndex }
    }
    document.querySelectorAll('.n-drawer-container').forEach(el => {
      if (!el.querySelector('.lw-ai-mode-select')) return
      console.warn('[kline-ai] drawer container state:', dumpEl(el), 'drawer body:', dumpEl(el.querySelector('.n-drawer')))
    })
    // 命中检测：抽屉内容区中心点最上层是什么元素（直接回答"谁盖住了抽屉"）
    const drawers = Array.from(document.querySelectorAll('.n-drawer')).filter(el => el.querySelector('.lw-ai-mode-select'))
    if (drawers.length) {
      const r = drawers[0].getBoundingClientRect()
      const px = Math.round(r.x + r.width / 2), py = Math.round(r.y + Math.min(120, r.height / 2))
      console.warn('[kline-ai] hit-test at', [px, py], ':', document.elementsFromPoint(px, py).slice(0, 8).map(e => String(e.className && e.className.toString ? e.className.toString() : e.tagName).split(' ')[0]))
    }
    document.querySelectorAll('.n-base-select-menu').forEach(menu => {
      const follower = menu.closest('.v-binder-follower-container')
      const inDrawer = !!menu.closest('.n-drawer-container')
      console.warn('[kline-ai] select menu:', { inDrawer, followerParent: follower?.parentElement?.className || 'none', followerZ: follower?.style.zIndex || '?' })
    })
    console.warn('[kline-ai] menu count:', document.querySelectorAll('.n-base-select-menu').length)
  })
}

/** 组装数据快照：基本信息 + 近30根K线 + 板块概念涨幅 + 持仓参数 */
function buildAiPrompt() {
  const code = displayCode.value || effectiveCode()
  const name = displayName.value || internalName.value || ''
  const kltLabel = (INTERVALS.find(it => it.klt === activeKlt.value) || {}).label || activeKlt.value
  const lines = []
  lines.push(`# 标的：${name}（${code}）`)
  lines.push(`- 分析周期：${kltLabel}${adjustFlagForRequest.value ? `（复权：${{ qfq: '前复权', hfq: '后复权', none: '不复权' }[adjustFlagForRequest.value] || adjustFlagForRequest.value}）` : ''}`)
  // 最新一根 K 线作为当前快照
  const rows = mergedRawRows
  if (rows.length) {
    const last = rows[rows.length - 1]
    lines.push(`- 最新K线：${last.day} 开盘 ${last.open} 最高 ${last.high} 最低 ${last.low} 收盘 ${last.close} 涨跌幅 ${last.changePercent}% 成交量 ${last.volume}`)
  }
  // 近30根K线明细（时间升序）
  if (rows.length) {
    lines.push('')
    lines.push('## 近30根K线（时间 开 高 低 收 涨跌幅% 成交量）')
    rows.slice(-30).forEach(r => {
      lines.push(`${r.day} ${r.open} ${r.high} ${r.low} ${r.close} ${r.changePercent} ${r.volume}`)
    })
  }
  // 板块/概念归属与当日涨幅（通达信 MAC 数据）
  const boardParts = []
  if (displayIndustry.value) boardParts.push(`${displayIndustry.value}${pctTextFor(displayIndustry.value).trim() || '（涨幅未知）'}`)
  displayConcepts.value.forEach(c => boardParts.push(`${c}${pctTextFor(c).trim() || '（涨幅未知）'}`))
  if (boardParts.length) {
    lines.push('')
    lines.push('## 所属板块/概念（含当日涨跌幅）')
    lines.push(boardParts.join('、'))
  }
  // 持仓参数（用户填了才带上）
  const num = v => (v === undefined || v === null || v === '' ? null : Number(v))
  const cost = num(props.costPrice)
  const entry = num(props.longEntryPrice)
  const stop = num(props.longStopLossPrice)
  const tp = num(props.longTakeProfitPrice)
  if (cost != null || entry != null || stop != null || tp != null) {
    lines.push('')
    lines.push('## 我的持仓参考')
    if (entry != null) lines.push(`- 开仓价：${entry}`)
    if (cost != null) lines.push(`- 成本价：${cost}`)
    if (stop != null) lines.push(`- 当前止损价：${stop}`)
    if (tp != null) lines.push(`- 当前止盈价：${tp}`)
  }
  lines.push('')
  lines.push('## 分析请求')
  lines.push(AI_ANALYSIS_PROMPT)
  return lines.join('\n')
}

/** 开始分析：对当前标的发起新任务（多任务并行，不影响已有任务） */
async function startAiAnalysis() {
  const code = effectiveCode()
  if (!code) return
  // 模型配置：优先用已选中的，未选则取列表第一个
  if (!aiConfigId.value && aiConfigs.value.length) {
    aiConfigId.value = aiConfigs.value[0].ID
  }
  if (!aiConfigId.value) {
    message.error('请先选择AI模型配置（可在设置中添加）')
    return
  }
  const cfgId = aiConfigId.value
  aiPanelShow.value = true
  ensureKlineAiStreamListener()
  const name = displayName.value || internalName.value || ''
  const prompt = buildAiPrompt()
  startKlineAiTask({ code, name, prompt, historyJson: '', cfgId })
}

/** 中止面板当前查看的分析任务（可取消底层请求） */
function abortAiAnalysis() {
  abortKlineAiTask()
}

// ==================== 导出与分享（参考资讯AI解读） ====================
const aiContentRef = ref(null)
/** 分享到聊天室的进行中状态：长文本转图片上传耗时，按钮 loading 防重复点击 */
const shareDanmuLoading = ref(false)

/** 构建导出/分享用的完整 Markdown 文本（主分析 + 全部追问），针对面板当前任务 */
function buildExportMarkdown() {
  const task = aiActiveTask.value
  const name = task?.name || displayName.value || ''
  const code = task?.code || effectiveCode()
  let s = `# AI分析 · ${name}（${code}）\n\n`
  s += (task?.result || '') + '\n\n'
  ;(task?.followUps || []).forEach(b => {
    s += `**追问：** ${b.q}\n\n${b.a}\n\n`
  })
  s += '---\n\n以上内容由 go-stock AI 分析生成，仅供参考，不构成投资建议。\n\n'
  s += '[go-stock - AI赋能股票分析](https://github.com/ArvinLovegood/go-stock)\n'
  return s
}

/** 面板当前任务的导出文件名后缀 */
function aiExportNameSuffix() {
  const task = aiActiveTask.value
  return `AI分析-${task?.name || task?.code || displayName.value || effectiveCode()}`
}

/** 导出 Markdown 文件（系统保存对话框） */
function saveAiMarkdown() {
  SaveNewsAIMarkdown(aiExportNameSuffix(), buildExportMarkdown()).then(result => {
    if (result && result.includes('已保存至')) {
      message.success(result)
    } else {
      message.info(result || '已取消保存')
    }
  }).catch(err => {
    message.error('导出Markdown失败: ' + (err?.message ?? err))
  })
}

/** 导出图片：对分析内容区整体截图（含追问），展开父级滚动限制后恢复 */
function saveAiImage() {
  const element = aiContentRef.value
  if (!element) {
    message.error('无法找到分析内容')
    return
  }
  const savedStyles = []
  let el = element
  while (el && el !== document.body) {
    const style = getComputedStyle(el)
    if (style.overflow === 'hidden' || style.overflowY === 'hidden' || style.overflowY === 'auto' || style.overflowY === 'scroll') {
      savedStyles.push({el, overflow: el.style.overflow, overflowY: el.style.overflowY, height: el.style.height, maxHeight: el.style.maxHeight, scrollTop: el.scrollTop})
      el.style.overflow = 'visible'
      el.style.overflowY = 'visible'
      el.style.height = 'auto'
      el.style.maxHeight = 'none'
      el.scrollTop = 0
    }
    el = el.parentElement
  }
  const restore = () => {
    savedStyles.forEach(({el, overflow, overflowY, height, maxHeight, scrollTop}) => {
      el.style.overflow = overflow
      el.style.overflowY = overflowY
      el.style.height = height
      el.style.maxHeight = maxHeight
      el.scrollTop = scrollTop
    })
  }
  nextTick(async () => {
    try {
      // 明暗主题检测：文字亮度高说明是暗色主题（浅色文字），背景应铺深色，否则浅色文字会隐形
      const previewEl = element.querySelector('.md-editor-preview') || element
      const rgb = (getComputedStyle(previewEl).color.match(/\d+/g) || []).map(Number)
      const luminance = rgb.length >= 3 ? 0.299 * rgb[0] + 0.587 * rgb[1] + 0.114 * rgb[2] : 0
      const isDark = props.darkTheme || luminance > 140
      const bg = isDark ? '#1e1e1e' : '#ffffff'
      const savedBg = element.style.background
      element.style.background = bg
      const {default: html2canvas} = await import('html2canvas')
      const canvas = await html2canvas(element, {
        useCORS: true,
        scale: 2,
        allowTaint: true,
        logging: false,
        backgroundColor: bg
      })
      element.style.background = savedBg
      restore()
      const base64 = canvas.toDataURL('image/png')
      const result = await SaveImage(aiExportNameSuffix(), base64)
      if (result) {
        message.success(result)
      }
    } catch (err) {
      restore()
      message.error('导出图片失败: ' + (err?.message ?? err))
    }
  })
}

/** 分享到弹幕聊天室：发送完整分析 Markdown（含追问） */
async function shareAiToDanmu() {
  if (isShareInFlight()) {
    message.warning('分享正在处理中，请稍候')
    return
  }
  shareDanmuLoading.value = true
  try {
    await shareToDanmuChat(buildExportMarkdown())
  } finally {
    shareDanmuLoading.value = false
  }
}

/** 分享到社区网站 */
function shareAiToCommunity() {
  ShareText(buildExportMarkdown(), aiExportNameSuffix()).then(result => {
    message.info(result || '分享失败')
  }).catch(err => {
    message.error('分享失败: ' + (err?.message ?? err))
  })
}

const aiShareTargetOptions = [
  { label: '分享到社区网站', key: 'community' },
  { label: '分享到项目公告和通知', key: 'danmu' },
]

function onAiShareTargetSelect(key) {
  if (key === 'danmu') {
    shareAiToDanmu()
  } else {
    shareAiToCommunity()
  }
}

// ==================== 追问（多轮上下文） ====================
/** 追问输入内容 */
const followUpInput = ref('')

// ===== 自动滚动：流式输出时内容区跟随最新内容 =====
const aiScrollRef = ref(null)
watch(
  () => {
    const t = aiActiveTask.value
    return [t?.result || '', (t?.followUps || []).map(b => b.a).join('\n'), aiActiveTaskId.value]
  },
  () => {
    // 仅在面板打开且流式输出中自动滚动，用户翻阅历史时不打扰
    if (!aiPanelShow.value || !aiLoading.value) return
    nextTick(() => {
      const el = aiScrollRef.value
      if (el) el.scrollTop = el.scrollHeight
    })
  },
)

// ===== 思考过程：默认折叠，展开后小区域自动滚动 =====
const aiThinkingExpanded = ref(false)
const aiThinkRef = ref(null)
// 切换任务时恢复折叠
watch(aiActiveTaskId, () => { aiThinkingExpanded.value = false })
/** 折叠条实时预览：思考内容最新一行（随流式增量实时刷新） */
const aiLatestThinkingLine = computed(() => {
  const s = (aiActiveTask.value?.thinking || '').trimEnd()
  if (!s) return ''
  const idx = s.lastIndexOf('\n')
  const line = (idx >= 0 ? s.slice(idx + 1) : s).trim()
  return line.length > 80 ? line.slice(0, 80) + '…' : line
})
watch(
  () => aiActiveTask.value?.thinking || '',
  () => {
    if (!aiPanelShow.value || !aiLoading.value || !aiThinkingExpanded.value) return
    nextTick(() => {
      const el = aiThinkRef.value
      if (el) el.scrollTop = el.scrollHeight
    })
  },
)

/** 构建追问用的多轮上下文（首轮快照提示词 + 主分析 + 历次追问） */
function buildFollowUpHistory(task) {
  const history = [{role: 'user', content: task.lastPrompt}]
  history.push({role: 'assistant', content: task.result})
  task.followUps.forEach(b => {
    history.push({role: 'user', content: "请基于以上分析与对话，回答我的追问：\n" + b.q})
    history.push({role: 'assistant', content: b.a})
  })
  return history
}

/** 追问思考块：最新一行预览（截断 80 字符） */
function fuThinkingPreview(s) {
  const str = (s || '').trimEnd()
  if (!str) return ''
  const idx = str.lastIndexOf('\n')
  const line = (idx >= 0 ? str.slice(idx + 1) : str).trim()
  return line.length > 80 ? line.slice(0, 80) + '…' : line
}

/** 追问思考是否输出中：该块是最后一轮且任务仍在追问流式输出 */
function fuThinkingActive(task, i) {
  return !!task && task.loading && task.followUpStreaming && i === task.followUps.length - 1
}

// 追问思考自动滚动：思考增量到达时，把最后一个展开的追问思考块滚到底部
watch(() => {
  const t = aiActiveTask.value
  const last = t?.followUps?.[t.followUps.length - 1]
  return last?.thinking || ''
}, () => {
  if (!aiPanelShow.value || !aiLoading.value) return
  nextTick(() => {
    const root = aiContentRef.value
    if (!root) return
    const bodies = root.querySelectorAll('.lw-ai-think__body--inner')
    const el = bodies[bodies.length - 1]
    // 仅对可见（已展开）的块滚动
    if (el && el.offsetParent !== null) el.scrollTop = el.scrollHeight
  })
})

/** 发送追问（Enter 触发）：针对面板当前查看的任务继续追问 */
function sendFollowUp() {  const task = aiActiveTask.value
  const q = followUpInput.value.trim()
  if (!task || !q || aiLoading.value) return
  if (!aiConfigId.value) {
    message.error('请先选择AI模型配置')
    return
  }
  followUpInput.value = ''
  ensureKlineAiStreamListener()
  task.followUps.push(createFollowUpBlock(q))
  task.followUpStreaming = true
  // 追问始终针对该任务自己的标的，多轮历史由该任务自身的对话构成
  startKlineAiTask({
    code: task.code,
    name: task.name,
    prompt: q,
    historyJson: JSON.stringify(buildFollowUpHistory(task)),
    cfgId: aiConfigId.value,
    task,
  })
}

/** 重新分析：重做面板当前查看的任务（替换旧任务条目） */
function restartActiveAiTask() {
  const task = aiActiveTask.value
  if (!task || task.loading) return
  if (!aiConfigId.value) {
    message.error('请先选择AI模型配置')
    return
  }
  startKlineAiTask({
    code: task.code,
    name: task.name,
    prompt: task.lastPrompt,
    historyJson: '',
    cfgId: aiConfigId.value,
    replaceTaskId: task.id,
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
/** 筹码分布（分笔口径，随主图时间范围）：数据聚合与拉取见 getChipData / loadChipDist；开关状态持久化 */
const showChipDist = ref(false)
try { showChipDist.value = localStorage.getItem('kline-chipdist-show') === '1' } catch {}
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
let lastCrosshairPoint = null
const WAVE_MODE_OPTIONS = [
  { value: 'impulse5', label: '5浪' },
  { value: 'predict3', label: '3浪预测' },
]
let bbiSeries = null
let limitPriceLineHandles = []
const suppressLongPriceEmit = ref(false)

/** 已合并的后端原始 K 线（按时间升序） */
let mergedRawRows = []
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
  syncAllPrimitives,
  detachAllPrimitives,
  getVolumeProfileBars,
  getBuySellData,
  getTemaTurnData,
} = useKlinePrimitives({
  getCandleSeries: () => candleSeries,
  getMergedRawRows: () => mergedRawRows,
  mergedRawRowsVersion,
  effectiveCode,
  activeKlt,
  showVolumeProfile,
  showChipDist,
  getChipData,
  getVpvrHoverIndex: () => vpvrHoverIndex.value,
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
  message,
})
isWaveDragActiveFn = isWaveDragActive

// 订单流开关必须先于 useKlineIndicators 声明（flags 直接传 ref，声明在后会触发 TDZ ReferenceError）
const showOrderFlow = ref(false)
// 订单流开关持久化：重启后默认恢复上次状态（数据由 mergedRawRowsVersion watcher 自动加载）
try { showOrderFlow.value = localStorage.getItem('kline-orderflow-show') === '1' } catch {}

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
  getOrderFlowResult: () => orderFlowResult.value,
  getOrderFlowDerived: () => orderFlowDerived,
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
  },
})

const indicatorStates = computed(() => ({
  ma: showMA.value, ema: showEMA.value, bbi: showBBI.value, limitLines: showLimitLines.value,
  kama: showKAMA.value, supertrend: showSupertrend.value, ichimoku: showIchimoku.value,
  aroon: showAroon.value, dema: showDEMA.value, sats: showSATS.value,
  alligator: showAlligator.value, hullMA: showHullMA.value, tema: showTEMA.value,
  temaSlope: showTEMASlope.value,
  boll: showBOLL.value, keltner: showKeltner.value, donchian: showDonchian.value,
  atr: showATR.value, avgAmp: showAvgAmp.value, ttmSqueeze: showTTMSqueeze.value,
  falseBreak: showFalseBreak.value, rsiSwing: showRsiSwing.value, exhaustion: showExhaustion.value,
  doubleReversal: showDoubleReversal.value, tdSequential: showTDSequential.value,
  divergence: showDivergence.value, massIndex: showMassIndex.value, coppock: showCoppock.value,
  temaTurn: showTemaTurn.value, smc: showSMC.value, fractal: showFractal.value,
  zigzag: showZigZag.value, sar: showSAR.value, bias: showBias.value,
  candlePatterns: showCandlePatterns.value,
  macd: showMACD.value, kdj: showKDJ.value, rsi: showRSI.value, cci: showCCI.value,
  williamsR: showWilliamsR.value, stochRsi: showStochRSI.value, cmo: showCMO.value,
  ao: showAO.value, trix: showTRIX.value, trixSlope: showTRIXSlope.value,
  roc: showROC.value, smi: showSMI.value,
  obv: showOBV.value, vwap: showVWAP.value, mfi: showMFI.value, cmf: showCMF.value,
  forceIndex: showForceIndex.value, ad: showAD.value, chaikinOsc: showChaikinOsc.value,
  vwapBands: showVWAPBands.value, volumeProfile: showVolumeProfile.value, chipDist: showChipDist.value,
  buySell: showBuySell.value, weisWave: showWeisWave.value, chipProfit: showChipProfit.value,
  adx: showADX.value, pivot: showPivot.value, chop: showCHOP.value,
  elderRay: showElderRay.value, ulcerIndex: showUlcerIndex.value,
  signalRatio: showSignalRatio.value, rs: showRS.value, mtfScore: showMtfScore.value,
  chip: showChip.value,
  orderFlow: showOrderFlow.value,
}))

function onToggleIndicator(key) {
  const map = {
    ma: toggleMA, ema: toggleEMA, bbi: toggleBBI, limitLines: toggleLimitLines,
    kama: toggleKAMA, supertrend: toggleSupertrend, ichimoku: toggleIchimoku,
    aroon: toggleAroon, dema: toggleDEMA, sats: toggleSATS,
    alligator: toggleAlligator, hullMA: toggleHullMA, tema: toggleTEMA,
    temaSlope: toggleTEMASlope,
    boll: toggleBOLL, keltner: toggleKeltner, donchian: toggleDonchian,
    atr: toggleATR, avgAmp: toggleAvgAmp, ttmSqueeze: toggleTTMSqueeze,
    falseBreak: toggleFalseBreak, rsiSwing: toggleRsiSwing, exhaustion: toggleExhaustion,
    doubleReversal: toggleDoubleReversal, tdSequential: toggleTDSequential,
    divergence: toggleDivergence, massIndex: toggleMassIndex, coppock: toggleCoppock,
    temaTurn: toggleTemaTurn, smc: toggleSMC, fractal: toggleFractal,
    zigzag: toggleZigZag, sar: toggleSAR, bias: toggleBias,
    candlePatterns: toggleCandlePatterns,
    macd: toggleMACD, kdj: toggleKDJ, rsi: toggleRSI, cci: toggleCCI,
    williamsR: toggleWilliamsR, stochRsi: toggleStochRSI, cmo: toggleCMO,
    ao: toggleAO, trix: toggleTRIX, trixSlope: toggleTRIXSlope,
    roc: toggleROC, smi: toggleSMI,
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
  }
  map[key]?.()
}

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

function evaluateIndicatorSignals(endIdx) {
  const rows = mergedRawRows
  if (!rows || rows.length < 2) return []

  // 截取到 endIdx（含），使指标计算基于该 K 线位置的数据
  const sliced = endIdx != null && endIdx >= 0 && endIdx < rows.length - 1
    ? rows.slice(0, endIdx + 1)
    : rows
  const { times, opens, closes, highs, lows, vols, days, rows: acceptedRows } = extractOHLCV(sliced)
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
    // direction=0 表示 ATR 预热不足、方向尚未形成，不能当成中性信号
    if (d === 1) signals.push({ name: 'SuperTrend', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SuperTrend', signal: 'bearish' })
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
    if (d === 1) signals.push({ name: 'SAR', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SAR', signal: 'bearish' })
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
    if (d === 1) signals.push({ name: 'SATS', signal: 'bullish' })
    else if (d === -1) signals.push({ name: 'SATS', signal: 'bearish' })
  }

  // Pivot
  {
    const { pp, s1, r1 } = pivotPointsValues(highs, lows, closes, days)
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
      // 柱 = 2×(DIF−DEA)，若先判 DIF 与 DEA 大小则后面两类永远不可达；先判零轴上下与柱体反向（零轴上死叉/零轴下金叉）
      if ((vDif > 0 && vHist < 0) || (vDif < 0 && vHist > 0)) signals.push({ name: 'MACD', signal: 'oscillating' })
      else if (vDif > vDea) signals.push({ name: 'MACD', signal: 'bullish' })
      else if (vDif < vDea) signals.push({ name: 'MACD', signal: 'bearish' })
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
    // squeeze 是布尔序列（last 只认有限数值，会把 false/true 全部过滤成 null），直接取末根
    const sq = squeeze.length ? squeeze[squeeze.length - 1] : null
    const mo = last(momentum)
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
    const pr = profitRatioSeries(acceptedRows, 50)
    const v = pr.ratios.length ? pr.ratios[n - 1] : null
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
      const mtf = mtfScoreBundle(acceptedRows, activeKlt.value === '101' ? 'weekly' : 'monthly')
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

// ===== 订单流窗格（分钟 Delta 柱状 + CumDelta 折线，仅 A 股；作为主图子窗格共用 X 轴） =====
// showOrderFlow 已在 useKlineIndicators 之前声明
const orderFlowLoading = ref(false)
const orderFlowError = ref('')
const orderFlowResult = ref(null)
let orderFlowReqSeq = 0
let orderFlowLastSig = ''
let orderFlowLastFetchAt = 0
/** 按日缓存（历史日期逐笔不可变）：轮询/重开时只拉缺失日期，当日数据始终实时拉取 */
const orderFlowDayCache = new Map()
let orderFlowCacheCode = ''
/** 主图当前可见逻辑区间（跟随拖动/缩放更新），用于头部统计按可见范围计算 */
const orderFlowVisibleRange = ref(null)
/** 十字光标悬停 K 柱对应的订单流桶（离开/空白时为 null，回退显示可见范围统计） */
const orderFlowHoverBucket = ref(null)
/** 订单流衍生指标开关（买压线/脉冲/吸收/失衡/背离，持久化到 localStorage） */
const ORDER_FLOW_DERIVED_KEY = 'orderflow-derived-toggles'
const orderFlowDerived = reactive({ bp: true, burst: true, absorption: true, imbalance: true, divergence: true })
try {
  const savedDerived = JSON.parse(localStorage.getItem(ORDER_FLOW_DERIVED_KEY) || '{}')
  for (const k of Object.keys(orderFlowDerived)) if (typeof savedDerived[k] === 'boolean') orderFlowDerived[k] = savedDerived[k]
} catch {}
function setOrderFlowDerived(key, v) {
  orderFlowDerived[key] = v
  try { localStorage.setItem(ORDER_FLOW_DERIVED_KEY, JSON.stringify({ ...orderFlowDerived })) } catch {}
  // 重建订单流窗格以应用开关
  syncIndicators()
}
/** 订单流新信号提示音（开关持久化） */
const ORDER_FLOW_ALERT_KEY = 'orderflow-alert-sound'
const orderFlowAlertSound = ref(false)
try { orderFlowAlertSound.value = localStorage.getItem(ORDER_FLOW_ALERT_KEY) === '1' } catch {}
function toggleOrderFlowAlertSound(v) {
  orderFlowAlertSound.value = v
  try { localStorage.setItem(ORDER_FLOW_ALERT_KEY, v ? '1' : '0') } catch {}
}
/** 已提醒过的信号去重（code|日期|时段|信号组合） */
const orderFlowAlerted = new Set()
/** 订单流新信号（最新柱脉冲/吸收/背离）提示音+轻提示；仅在开启「音开」时生效 */
function checkOrderFlowAlert(code, buckets) {
  if (!orderFlowAlertSound.value || !buckets.length) return
  const last = buckets[buckets.length - 1]
  if (!last || last.time == null) return
  const signals = []
  if (last.burst === 1) signals.push('大买脉冲')
  else if (last.burst === -1) signals.push('大卖脉冲')
  if (last.absorption === 1) signals.push(`看涨吸收${last.absorptionStrength != null ? last.absorptionStrength + '%' : ''}`)
  else if (last.absorption === -1) signals.push(`看跌吸收${last.absorptionStrength != null ? last.absorptionStrength + '%' : ''}`)
  if (last.divergence === 1) signals.push('底背离')
  else if (last.divergence === -1) signals.push('顶背离')
  if (!signals.length) return
  const dedupKey = `${code}|${last.datePart}|${last.timePart || ''}|${signals.join(',')}`
  if (orderFlowAlerted.has(dedupKey)) return
  orderFlowAlerted.add(dedupKey)
  const bullish = last.burst === 1 || last.absorption === 1 || last.divergence === 1
  try { playTemaConfirmAlertTone(bullish ? 'buy' : 'sell') } catch {}
  message.warning(`[订单流] ${last.datePart} ${last.timePart || ''} ${signals.join(' / ')}`)
}
/** 当日分钟订单流（实时拉取不进缓存，供热力图合并展示） */
const orderFlowTodayMinutes = ref(null)
// ===== 时段热力图（近N交易日 × 30分钟时段 的净 Delta 矩阵） =====
const showOrderFlowHeatmap = ref(false)
const orderFlowHeatmapData = ref(null)
// 时段桶起始时间；表头显示为区间（如 10:00-10:30）；首列=开盘集合竞价（09:25 一次性撮合），末列=收盘集合竞价
const OF_HEAT_SLOTS = ['09:30', '10:00', '10:30', '11:00', '11:30', '13:00', '13:30', '14:00', '14:30', '15:00']
const OF_HEAT_SLOT_LABELS = ['09:25开盘', '09:30-10:00', '10:00-10:30', '10:30-11:00', '11:00-11:30', '11:30-12:00', '13:00-13:30', '13:30-14:00', '14:00-14:30', '14:30-15:00', '15:00收盘']
// 桶索引：0=09:25开盘竞价，1~10 与 OF_HEAT_SLOTS 一一对应
const OF_HEAT_AUCTION_OPEN_IDX = 0
function orderFlowHeatSlotIdx(timeStr) {
  const m = String(timeStr || '').match(/^(\d{1,2}):(\d{2})/)
  if (!m) return -1
  // 注意：正则捕获组是字符串，必须显式转数字——`m[1]*60 + m[2]` 会因 + 触发字符串拼接（540+"31"="54031"）
  const mins = Number(m[1]) * 60 + Number(m[2])
  if (mins >= 565 && mins < 570) return OF_HEAT_AUCTION_OPEN_IDX   // 09:25 开盘集合竞价（一次性撮合大单）
  if (mins < 570) return -1                       // 其余盘前（09:15~09:24 委托不含成交、更早）
  if (mins < 690) return 1 + Math.min(3, Math.floor((mins - 570) / 30))  // 09:30~11:25 → 桶1~4
  if (mins < 720) return 5                        // 11:30
  if (mins < 780) return -1                       // 午休
  if (mins < 900) return Math.min(9, 6 + Math.floor((mins - 780) / 30)) // 13:00~14:59 → 桶6~9
  return 10                                       // 15:00 收盘集合竞价
}
function openOrderFlowHeatmap() {
  const dates = []
  for (const key of orderFlowDayCache.keys()) {
    const d = key.slice(key.indexOf('|') + 1)
    if (d && !dates.includes(d)) dates.push(d)
  }
  dates.sort()
  const today = formatYmdCompactShanghai(Date.now())
  const todayRows = orderFlowTodayMinutes.value && orderFlowTodayMinutes.value.length ? orderFlowTodayMinutes.value : null
  if (todayRows && !dates.includes(today)) dates.push(today)
  const rows = []
  let maxAbs = 0
  let maxAuction = 0
  for (const d of dates) {
    const cells = new Array(OF_HEAT_SLOT_LABELS.length).fill(0)
    const slotAmounts = new Array(OF_HEAT_SLOT_LABELS.length).fill(0)
    const slotVols = new Array(OF_HEAT_SLOT_LABELS.length).fill(0)
    let dayAmount = 0
    let dayVol = 0
    const src = d === today ? todayRows : orderFlowDayCache.get(`${orderFlowCacheCode}|${d}`)
    for (const m of src || []) {
      const idx = orderFlowHeatSlotIdx(m.time)
      if (idx >= 0) {
        cells[idx] += m.delta || 0
        slotAmounts[idx] += m.amount || 0
        slotVols[idx] += (m.buyVol || 0) + (m.sellVol || 0)
        dayAmount += m.amount || 0
        dayVol += (m.buyVol || 0) + (m.sellVol || 0)
      }
    }
    // 时段均价（VWAP，供悬停估算成交额）；日均价同理
    const avgPrices = slotVols.map((v, i) => (v > 0 ? slotAmounts[i] / v : 0))
    const dayAvgPrice = dayVol > 0 ? dayAmount / dayVol : 0
    // 当日净量 = 全时段净 Delta 合计
    let total = 0
    for (const v of cells) total += v
    for (const v of cells) if (Math.abs(v) > maxAbs) maxAbs = Math.abs(v)
    if (Math.abs(total) > maxAbs) maxAbs = Math.abs(total)
    // 竞价两列（开盘/收盘）成交额标尺：撮合成交无主动方向，净 Delta 恒为 0，改显示成交额
    for (const idx of [OF_HEAT_AUCTION_OPEN_IDX, OF_HEAT_SLOT_LABELS.length - 1]) {
      if (slotAmounts[idx] > maxAuction) maxAuction = slotAmounts[idx]
    }
    rows.push({ date: d, cells, total, avgPrices, dayAvgPrice, slotAmounts })
  }
  // 倒序：最新交易日排最上面，便于优先看近期主力行为
  rows.reverse()
  if (!rows.length || !maxAbs) {
    message.info('暂无订单流历史数据（请先在盘中展开订单流加载）')
    return
  }
  orderFlowHeatmapData.value = { slots: OF_HEAT_SLOT_LABELS, rows, maxAbs, maxAuction }
  showOrderFlowHeatmap.value = true
}
/** 是否竞价列（开盘 09:25 / 收盘 15:00）：显示成交额而非净 Delta */
function orderFlowIsAuctionSlot(idx) {
  return idx === OF_HEAT_AUCTION_OPEN_IDX || idx === OF_HEAT_SLOT_LABELS.length - 1
}
function orderFlowHeatAuctionStyle(amount, max) {
  if (!amount || !max) return {}
  const alpha = Math.min(0.7, 0.1 + (amount / max) * 0.6)
  return { background: `rgba(148, 163, 184, ${alpha.toFixed(2)})` }
}
function orderFlowHeatCellStyle(v, maxAbs) {
  if (!v || !maxAbs) return {}
  const alpha = Math.min(0.85, 0.12 + (Math.abs(v) / maxAbs) * 0.73)
  return { background: v > 0 ? `rgba(239, 68, 68, ${alpha.toFixed(2)})` : `rgba(34, 197, 94, ${alpha.toFixed(2)})` }
}

// ===== 筹码分布（分笔口径）：按日价位档缓存 + 随主图可见范围聚合 =====
// 数据源：GetStockOrderFlowPriceDist（逐笔按成交价聚合，历史落库缓存）；无分笔数据的日期用K线OHLC近似补齐
const chipDistDayCache = new Map() // `${code}|${date}` → undefined=未拉取 / null=无数据（负缓存） / [{price,buyVol,sellVol}]
let chipDistCacheCode = ''
let chipDistLastSig = ''
let chipDistLastFetchAt = 0
let chipDistReqSeq = 0
let chipDistInFlight = false // 防重入：进行中不再触发，避免 seq 竞态反复作废在飞批次
const chipDistVersion = ref(0) // 每批数据到达后递增，触发聚合缓存失效
const chipDistAggCache = { key: '', data: null }
/** 十字光标悬停的K柱索引（null=未悬停，筹码统计到可见范围末尾）；悬停时统计到该柱为止 */
const chipHoverIndex = ref(null)
/** VPVR 悬停K柱索引（悬停时成交量分布统计截止到该柱） */
const vpvrHoverIndex = ref(null)

/** chart time → bar 索引（二分查找，未命中返回 null） */
function chipDistIndexForTime(t) {
  const bars = getVolumeProfileBars()
  if (!bars || !bars.times || !bars.times.length || t == null) return null
  const times = bars.times
  let lo = 0
  let hi = times.length - 1
  while (lo <= hi) {
    const mid = (lo + hi) >> 1
    if (times[mid] === t) return mid
    if (times[mid] < t) lo = mid + 1
    else hi = mid - 1
  }
  return null
}

/** 悬停K柱变化 → 更新筹码统计截止索引并重绘 */
function updateChipDistHover(t) {
  if (!showChipDist.value) return
  const idx = t == null ? null : chipDistIndexForTime(t)
  if ((chipHoverIndex.value ?? null) === (idx ?? null)) return
  chipHoverIndex.value = idx
  chipDistAggCache.key = '' // 截止索引变了，聚合缓存失效
  requestChipDistRedraw()
}

/** 悬停K柱变化 → 更新 VPVR 统计截止索引并重绘（与筹码分布一致：悬停时统计到该柱为止） */
function updateVpvrHover(t) {
  if (!showVolumeProfile.value) return
  const idx = t == null ? null : chipDistIndexForTime(t)
  if ((vpvrHoverIndex.value ?? null) === (idx ?? null)) return
  vpvrHoverIndex.value = idx
  requestVolumeProfileRedraw()
}

/** 主图可见bar区间 [i0,i1] → 价位档聚合（分笔精确 + K线近似混合）；供 chipDistPrimitive 每帧调用 */
function getChipData(i0, i1) {
  if (!showChipDist.value || !orderFlowAvailable.value) return null
  const bars = getVolumeProfileBars()
  if (!bars || !bars.times || !bars.days) return null
  const code = String(effectiveCode() || '').trim()
  if (!code) return null
  const len = bars.times.length
  if (i1 > len - 1) i1 = len - 1
  if (i1 < i0 || i0 < 0) return null
  // 悬停K柱时筹码统计到该柱为止（经典筹码分布行为）；未悬停用可见范围末尾
  const hoverIdx = chipHoverIndex.value
  const effI1 = hoverIdx != null && hoverIdx >= i0 && hoverIdx <= i1 ? hoverIdx : i1
  const cacheKey = `${mergedRawRowsVersion.value}|${code}|${i0}|${effI1}|${chipDistVersion.value}`
  if (chipDistAggCache.key === cacheKey) return chipDistAggCache.data

  const levels = new Map()
  const exactDates = new Set()
  const approxDates = new Set()
  const pendingFetch = []
  // 分笔数据按交易日去重：分钟K多根bar同属一日，同日价位档只累加一次
  for (let i = i0; i <= effI1; i++) {
    const d = bars.days[i] || ''
    if (!d) continue
    if (exactDates.has(d)) continue
    const lv = chipDistDayCache.get(`${code}|${d}`)
    if (lv === undefined) {
      // 尚未拉取：先近似展示，同时登记待拉取
      pendingFetch.push(d)
    }
    if (lv && lv.length) {
      exactDates.add(d)
      for (const e of lv) {
        const cur = levels.get(e.price)
        if (cur) { cur.buy += e.buyVol; cur.sell += e.sellVol }
        else levels.set(e.price, { buy: e.buyVol, sell: e.sellVol })
      }
      continue
    }
    // 无分笔数据（未拉取或负缓存）→ 该日所有bar用OHLC近似
    const lo = bars.lows[i]
    const hi = bars.highs[i]
    const v = bars.vols[i]
    if (!Number.isFinite(lo) || !Number.isFinite(hi) || !(v > 0)) continue
    approxDates.add(d)
    const isBuy = bars.closes[i] >= bars.opens[i]
    // 档数随bar振幅自适应（上限16档，避免周/月K产生过多档位）
    let steps = Math.round((hi - lo) / 0.01)
    if (!Number.isFinite(steps) || steps < 1) steps = 1
    if (steps > 16) steps = 16
    const stepV = v / steps
    const stepP = (hi - lo) / steps
    for (let s = 0; s < steps; s++) {
      const price = Math.round((lo + stepP * (s + 0.5)) * 100) / 100
      const cur = levels.get(price)
      if (cur) {
        if (isBuy) cur.buy += stepV; else cur.sell += stepV
      } else {
        levels.set(price, isBuy ? { buy: stepV, sell: 0 } : { buy: 0, sell: stepV })
      }
    }
  }
  // 缺失日期异步补拉（fire-and-forget，批次到达后 version++ 触发重算）
  if (pendingFetch.length) loadChipDist()
  const data = { levels, exactDays: exactDates.size, approxDays: approxDates.size, loading: pendingFetch.length > 0 }
  chipDistAggCache.key = cacheKey
  chipDistAggCache.data = data
  return data
}

/** 批量拉取主图日期范围内缺失的价位档分布（分批8个并发，历史走后端缓存） */
async function loadChipDist() {
  if (!showChipDist.value || !orderFlowAvailable.value) return
  const code = String(effectiveCode() || '').trim()
  if (!code) return
  if (code !== chipDistCacheCode) {
    chipDistDayCache.clear()
    chipDistCacheCode = code
    chipDistAggCache.key = ''
  }
  const dateList = orderFlowBuildDateList()
  if (!dateList.length) return
  const sig = `${code}|${dateList.join(',')}`
  if (sig === chipDistLastSig && Date.now() - chipDistLastFetchAt < 60000) return
  if (chipDistInFlight) return
  chipDistInFlight = true
  const seq = ++chipDistReqSeq
  const today = formatYmdCompactShanghai(Date.now())
  // 缺失日期倒序（最新交易日优先）：近端价位分布先缓存先渲染（每批到达 version++ 触发重算）
  const missing = dateList.filter(d => d >= today || chipDistDayCache.get(`${code}|${d}`) === undefined).reverse()
  if (!missing.length) {
    chipDistLastSig = sig
    chipDistLastFetchAt = Date.now()
    chipDistInFlight = false
    return
  }
  const BATCH = 8
  try {
    for (let i = 0; i < missing.length; i += BATCH) {
      const chunk = missing.slice(i, i + BATCH)
      const replies = await Promise.all(chunk.map(d => GetStockOrderFlowPriceDist(code, d).catch(() => null)))
      if (seq !== chipDistReqSeq || !showChipDist.value) return
      for (let j = 0; j < chunk.length; j++) {
        const res = replies[j]
        const arr = res && Array.isArray(res.levels) && res.levels.length
          ? res.levels.map(e => ({ price: e.price, buyVol: e.buyVol, sellVol: e.sellVol }))
          : null
        chipDistDayCache.set(`${code}|${chunk[j]}`, arr)
      }
      chipDistVersion.value++
      chipDistLastSig = sig
      chipDistLastFetchAt = Date.now()
    }
  } finally {
    chipDistInFlight = false
  }
}

function toggleChipDist() {
  showChipDist.value = !showChipDist.value
  try { localStorage.setItem('kline-chipdist-show', showChipDist.value ? '1' : '0') } catch {}
  if (showChipDist.value) {
    chipDistLastSig = ''
    chipDistLastFetchAt = 0
    loadChipDist()
  } else {
    chipDistAggCache.key = ''
    chipDistAggCache.data = null
  }
  syncChipDistPrimitive()
}

/** 仅 A 股显示入口：gb_/hk_/us_ 前缀、.HK/.US 后缀、加密货币前缀一律隐藏 */
const orderFlowAvailable = computed(() => {
  const c = String(effectiveCode() || '').trim().toUpperCase()
  if (!c) return false
  if (c.startsWith('GB_') || c.startsWith('HK') || c.startsWith('US') || c.startsWith('BN:') || c.startsWith('BT:') || c.startsWith('OK:')) return false
  const bare = c.replace(/\.(SH|SS|SZ|BJ)$/, '')
  return /^\d{6}$/.test(bare)
})

/** 摘要行：主动买/卖占比（按量）+ 大单净额，按主图当前可见范围的桶聚合（拖动/缩放实时跟随）；
 *  尚无可见区间信息时回退为整个窗口的合计 */
const orderFlowSummary = computed(() => {
  const buckets = orderFlowResult.value?.buckets || []
  if (!buckets.length) return null
  const lr = orderFlowVisibleRange.value
  let from = 0
  let to = buckets.length - 1
  if (lr) {
    // 桶与主图 bar 一一对应，直接按逻辑索引截取可见区间
    from = Math.min(Math.max(0, Math.floor(lr.from)), buckets.length - 1)
    to = Math.min(Math.max(0, Math.ceil(lr.to)), buckets.length - 1)
    if (from > to) [from, to] = [to, from]
  }
  let buy = 0, sell = 0, bigBuy = 0, bigSell = 0, bigBuyAmt = 0, bigSellAmt = 0
  for (let i = from; i <= to; i++) {
    const b = buckets[i]
    buy += b.buyVol || 0
    sell += b.sellVol || 0
    bigBuy += b.bigBuyCount || 0
    bigSell += b.bigSellCount || 0
    bigBuyAmt += b.bigBuyAmount || 0
    bigSellAmt += b.bigSellAmount || 0
  }
  const total = buy + sell
  const buyPct = total > 0 ? (buy / total) * 100 : 0
  const bigCount = bigBuy + bigSell
  // 可见范围平均多空评分
  let scoreSum = 0
  let scoreN = 0
  for (let i = from; i <= to; i++) {
    const v = buckets[i].score
    if (v != null) { scoreSum += v; scoreN++ }
  }
  return {
    buyPct,
    sellPct: 100 - buyPct,
    netBig: bigBuyAmt - bigSellAmt,
    bigBuy,
    bigSell,
    // 大单平均单笔规模（主力指纹）：金额/笔数
    avgBigTrade: bigCount > 0 ? (bigBuyAmt + bigSellAmt) / bigCount : null,
    avgScore: scoreN > 0 ? scoreSum / scoreN : null,
  }
})

function toggleOrderFlow() {
  showOrderFlow.value = !showOrderFlow.value
  try { localStorage.setItem('kline-orderflow-show', showOrderFlow.value ? '1' : '0') } catch {}
  if (showOrderFlow.value) {
    // 强制重新拉取（收起时已清空结果；历史日期走缓存，代价很小）
    orderFlowLastSig = ''
    orderFlowLastFetchAt = 0
    loadOrderFlow()
  } else {
    orderFlowResult.value = null
    orderFlowError.value = ''
    orderFlowVisibleRange.value = null
    orderFlowHoverBucket.value = null
    // 重建副图窗格：订单流 series 随 teardown 移除，对应窗格消失
    syncIndicators()
  }
}

/** 十字光标悬停 K 柱 → 对应订单流桶（按 datePart+timePart 匹配，与周期聚合口径一致） */
function orderFlowBucketForRawRow(row) {
  if (!row) return null
  const day = String(row.day || '').replace(/\//g, '-')
  const datePart = extractYmdDatePart(day)
  if (!/^\d{4}-\d{2}-\d{2}$/.test(datePart)) return null
  const timePart = day.length > 10 ? day.slice(11, 16) : ''
  const buckets = orderFlowResult.value?.buckets || []
  for (const b of buckets) {
    if (b.time == null || b.datePart !== datePart) continue
    if (timePart && b.timePart && b.timePart !== timePart) continue
    return b
  }
  return null
}

/** 当前K线周期下的可用交易日列表（mergedRawRows 逐根日期去重，升序）；周期/标的切换后随新数据重建 */
function orderFlowBuildDateList() {
  const list = []
  for (const r of mergedRawRows) {
    const ymd = extractYmdDatePart(String(r.day || '').replace(/\//g, '-'))
    if (/^\d{4}-\d{2}-\d{2}$/.test(ymd) && list[list.length - 1] !== ymd) list.push(ymd)
  }
  return list
}

/** 当前K线周期每根bar覆盖的分钟数；0=日K及以上（按日期/区间聚合） */
function orderFlowPeriodMinutes() {
  const klt = String(activeKlt.value)
  if (klt === '1') return 1
  if (klt === '5') return 5
  if (klt === '15') return 15
  if (klt === '30') return 30
  if (klt === '60') return 60
  return 0
}

/** 日期所属周的周一（周K聚合桶键）；按 UTC 解析日历日期，避免 +08:00 零点解析后 UTC 星期前移一天（周一被算成上周一） */
function orderFlowWeekKey(ymd) {
  const [y, m, d] = ymd.split('-').map(Number)
  const dt = new Date(Date.UTC(y, m - 1, d))
  const wd = dt.getUTCDay() || 7 // 周一=1 … 周日=7
  dt.setUTCDate(dt.getUTCDate() - (wd - 1))
  return dt.toISOString().slice(0, 10)
}

/** 分钟订单流按日期归属的周期聚合桶键：日K按交易日，周/月/季/年按所属区间 */
function orderFlowBucketKeyOfDate(ymd) {
  const klt = String(activeKlt.value)
  if (klt === '102') return orderFlowWeekKey(ymd)
  if (klt === '103') return ymd.slice(0, 7)
  if (klt === '104') return `${ymd.slice(0, 4)}-Q${Math.floor((Number(ymd.slice(5, 7)) - 1) / 3) + 1}`
  if (klt === '106') return ymd.slice(0, 4)
  return ymd
}

/** "HH:MM" 差值（分钟，a-b，同日） */
function orderFlowMinuteDiff(a, b) {
  const [ah, am] = String(a).split(':').map(Number)
  const [bh, bm] = String(b).split(':').map(Number)
  return (ah || 0) * 60 + (am || 0) - ((bh || 0) * 60 + (bm || 0))
}

/**
 * 把分钟级订单流聚合到当前K线周期的 bar 桶（x 轴与主图对齐）：
 * 分钟K → 每根bar（端点时间标注，分钟m 落入同日最早 end>=m 的bar，集合竞价归首bar）；
 * 日K → 每交易日一桶；周/月/季/年 → 按所属区间合并；桶时间取对应bar的图时间。
 */
function orderFlowAggregateByPeriod(minuteRows) {
  const periodMin = orderFlowPeriodMinutes()
  const buckets = []
  const bucketByKey = new Map()
  for (const r of mergedRawRows) {
    const day = String(r.day || '').replace(/\//g, '-')
    const datePart = extractYmdDatePart(day)
    if (!/^\d{4}-\d{2}-\d{2}$/.test(datePart)) continue
    const timePart = day.length > 10 ? day.slice(11, 16) : ''
    const key = periodMin > 0 ? (timePart ? datePart + ' ' + timePart : '') : orderFlowBucketKeyOfDate(datePart)
    if (!key || bucketByKey.has(key)) continue
    const b = {
      // 桶时间必须与主图K线 bar 时间完全一致（同一 toChartTime 转换）：
      // 日K等纯日期 bar 落在北京 12:00（见 eastMoneyKlineFieldToUnixSeconds 的 T12:00 约定），
      // 若用 00:00 会与 bar 相隔 12h，时间轴每根K线多出一个时间点，逻辑索引整体偏移，
      // 导致 VPVR/筹码等按「逻辑索引==bars下标」取可见区间的 primitive 全部取空（直方图消失）
      key, time: toChartTime(r.day),
      datePart, timePart,
      close: Number(r.close) || 0,
      buyVol: 0, sellVol: 0, bigBuyCount: 0, bigSellCount: 0, bigBuyAmount: 0, bigSellAmount: 0, amount: 0,
    }
    bucketByKey.set(key, b)
    buckets.push(b)
  }
  if (!buckets.length) return []
  const minuteBucketsByDate = new Map()
  if (periodMin > 0) {
    for (const b of buckets) {
      if (!minuteBucketsByDate.has(b.datePart)) minuteBucketsByDate.set(b.datePart, [])
      minuteBucketsByDate.get(b.datePart).push(b)
    }
    for (const arr of minuteBucketsByDate.values()) arr.sort((x, y) => orderFlowMinuteDiff(x.timePart, y.timePart))
  }
  for (const row of minuteRows) {
    let b = null
    if (periodMin > 0) {
      const cands = minuteBucketsByDate.get(row.date)
      if (cands) for (const c of cands) { if (orderFlowMinuteDiff(c.timePart, row.time) >= 0) { b = c; break } }
    } else {
      b = bucketByKey.get(orderFlowBucketKeyOfDate(row.date))
    }
    if (!b) continue
    // 后端分钟行已是聚合结果：buyVol/sellVol 分开给出（大单口径后端已按单笔≥50万筛过），直接累加
    b.amount += row.amount || 0
    b.buyVol += row.buyVol || 0
    b.sellVol += row.sellVol || 0
    b.bigBuyCount += row.bigBuyCount || 0
    b.bigSellCount += row.bigSellCount || 0
    b.bigBuyAmount += row.bigBuyAmount || 0
    b.bigSellAmount += row.bigSellAmount || 0
  }
  buckets.sort((x, y) => (x.time || 0) - (y.time || 0))
  let cum = 0
  for (const b of buckets) {
    b.delta = b.buyVol - b.sellVol
    cum += b.delta
    b.cumDelta = cum
  }
  // ---- 衍生指标：买压 / 大单脉冲 / 吸收探测 ----
  const BP_WINDOW = 10            // 买压滚动窗口（桶数）
  const BURST_WINDOW = 30         // 大单脉冲对照窗口
  const BURST_MIN_COUNT = 5       // 脉冲绝对笔数下限（避免清淡标的误报）
  const BURST_MIN_SAMPLES = 10    // 对照窗口最少样本数
  const ABS_WINDOW = 5            // 吸收探测滚动窗口
  const DIV_N = 20                // Delta 背离回看窗口
  let bpBuy = 0
  let bpSell = 0
  for (let i = 0; i < buckets.length; i++) {
    const b = buckets[i]
    // 1) 买压：滚动窗口内主动买占比（0~100），null=窗口内无成交
    bpBuy += b.buyVol
    bpSell += b.sellVol
    if (i >= BP_WINDOW) {
      const old = buckets[i - BP_WINDOW]
      bpBuy -= old.buyVol
      bpSell -= old.sellVol
    }
    const bpTotal = bpBuy + bpSell
    b.buyPressure = bpTotal > 0 ? (bpBuy / bpTotal) * 100 : null
    // 2) 大单脉冲：bigBuy/BigSell 笔数超过前窗口均值+2σ 且满足绝对笔数下限
    b.burst = 0
    const from = Math.max(0, i - BURST_WINDOW)
    if (i - from >= BURST_MIN_SAMPLES) {
      let meanBuy = 0
      let meanSell = 0
      for (let j = from; j < i; j++) { meanBuy += buckets[j].bigBuyCount; meanSell += buckets[j].bigSellCount }
      meanBuy /= (i - from)
      meanSell /= (i - from)
      let varBuy = 0
      let varSell = 0
      for (let j = from; j < i; j++) {
        varBuy += (buckets[j].bigBuyCount - meanBuy) ** 2
        varSell += (buckets[j].bigSellCount - meanSell) ** 2
      }
      const sdBuy = Math.sqrt(varBuy / (i - from))
      const sdSell = Math.sqrt(varSell / (i - from))
      if (b.bigBuyCount >= BURST_MIN_COUNT && b.bigBuyCount > meanBuy + 2 * sdBuy && b.bigBuyCount > meanSell) b.burst = 1
      else if (b.bigSellCount >= BURST_MIN_COUNT && b.bigSellCount > meanSell + 2 * sdSell && b.bigSellCount > meanBuy) b.burst = -1
    }
    // 3) 吸收探测：滚动窗口净 Delta 与价格变化背离（±0.1% 视为“没涨/没跌”）；强度=窗口净量占比
    b.absorption = 0
    b.absorptionStrength = null
    if (i >= ABS_WINDOW) {
      let sumDelta = 0
      let sumVol = 0
      for (let j = i - ABS_WINDOW + 1; j <= i; j++) {
        sumDelta += buckets[j].delta
        sumVol += buckets[j].buyVol + buckets[j].sellVol
      }
      const prevClose = buckets[i - ABS_WINDOW].close
      if (prevClose > 0 && b.close > 0) {
        const chgPct = ((b.close - prevClose) / prevClose) * 100
        if (sumDelta > 0 && chgPct <= 0.1) b.absorption = -1       // 主动买持续但价格不涨：买盘被上方抛压吸收（看跌）
        else if (sumDelta < 0 && chgPct >= -0.1) b.absorption = 1  // 主动卖持续但价格不跌：卖压被下方承接吸收（看涨）
        if (b.absorption !== 0) b.absorptionStrength = sumVol > 0 ? Math.round((Math.abs(sumDelta) / sumVol) * 100) : null
      }
    }
    // 4) 买卖失衡（对角 3:1，TradingView Imbalance 画法）：本桶主动买 vs 上桶主动卖
    b.imbalance = 0
    if (i > 0) {
      const prev = buckets[i - 1]
      if (b.buyVol > 0 && b.buyVol >= 3 * Math.max(prev.sellVol, 1)) b.imbalance = 1
      else if (b.sellVol > 0 && b.sellVol >= 3 * Math.max(prev.buyVol, 1)) b.imbalance = -1
    }
    // 5) Delta 背离：价格创 N 桶新高/新低而窗口内净 Delta 反向
    b.divergence = 0
    if (i >= DIV_N) {
      let minClose = Infinity
      let maxClose = -Infinity
      for (let j = i - DIV_N; j < i; j++) {
        const c = buckets[j].close
        if (c > 0) {
          if (c < minClose) minClose = c
          if (c > maxClose) maxClose = c
        }
      }
      const netDeltaN = b.cumDelta - buckets[i - DIV_N].cumDelta
      if (maxClose > 0 && b.close > maxClose && netDeltaN < 0) b.divergence = -1  // 价创新高但净卖：顶背离
      else if (minClose > 0 && b.close < minClose && netDeltaN > 0) b.divergence = 1  // 价创新低但净买：底背离
    }
    // 6) 大单平均单笔规模（主力指纹）：金额/笔数，变大≈机构进场、变小≈散户化
    const bigTotalCount = b.bigBuyCount + b.bigSellCount
    b.avgBigTrade = bigTotalCount > 0 ? (b.bigBuyAmount + b.bigSellAmount) / bigTotalCount : null
    // 7) 订单流多空评分：五路信号合成（买压/脉冲/吸收/失衡/背离各±10，50中性，0~100）
    let sc = 50
    if (b.buyPressure != null) sc += b.buyPressure >= 60 ? 10 : (b.buyPressure <= 40 ? -10 : 0)
    if (b.burst === 1) sc += 10
    else if (b.burst === -1) sc -= 10
    if (b.absorption === 1) sc += 10
    else if (b.absorption === -1) sc -= 10
    if (b.imbalance === 1) sc += 10
    else if (b.imbalance === -1) sc -= 10
    if (b.divergence === 1) sc += 10
    else if (b.divergence === -1) sc -= 10
    b.score = Math.max(0, Math.min(100, sc))
  }
  return buckets
}

/** 按需加载：展开时才请求；K线数据/周期变化后自动按新周期聚合 */
async function loadOrderFlow() {
  if (!showOrderFlow.value || !orderFlowAvailable.value) return
  const code = String(effectiveCode() || '').trim()
  if (!code) return
  if (code !== orderFlowCacheCode) {
    orderFlowDayCache.clear()
    orderFlowCacheCode = code
  }
  // 聚合窗口：与主图K线日期范围完全同步（当前周期全部bar日期）——
  // 通达信历史逐笔保留范围有限，更早的日期后端返回空会被自动跳过并负缓存，不重复请求
  const dateList = orderFlowBuildDateList()
  const windowDates = dateList.slice()
  const lastRow = defaultLatestRawRow.value
  const fallbackDate = lastRow ? extractYmdDatePart(String(lastRow.day || '').replace(/\//g, '-')) : ''
  if (!windowDates.length && fallbackDate) windowDates.push(fallbackDate)
  const sig = `${code}|${activeKlt.value}|${windowDates.join(',')}`
  // 轮询会频繁 bump mergedRawRowsVersion：窗口未变时 60s 内不重复拉取（盘中当日数据超过60s仍会刷新）
  if (sig === orderFlowLastSig && Date.now() - orderFlowLastFetchAt < 60000) return
  const seq = ++orderFlowReqSeq
  orderFlowLoading.value = true
  orderFlowError.value = ''
  try {
    // 历史日期逐笔不可变走前端内存缓存+后端数据库缓存，只拉缺失日期；当日数据始终实时拉取保证盘中刷新。
    // 首次覆盖全量日期时可能上百个请求，分批并发（每批8个）避免请求风暴打爆通达信连接。
    // 缺失日期倒序（最新交易日优先）：近端数据先缓存先渲染，用户最关心的近期行为最先可见
    const today = formatYmdCompactShanghai(Date.now())
    const missing = windowDates.filter(d => d >= today || !orderFlowDayCache.has(`${code}|${d}`)).reverse()
    const fetched = new Map()
    const BATCH = 8
    let todayMinutes = null
    // 渐进渲染：从内存缓存+已到达批次收集分钟行聚合，最新数据先到先画
    const renderPartial = () => {
      const minuteRows = []
      for (const d of windowDates) {
        const minutes = d < today ? orderFlowDayCache.get(`${code}|${d}`) : fetched.get(d)
        if (!minutes || !minutes.length) continue
        for (const m of minutes) minuteRows.push({ date: d, ...m })
      }
      if (!minuteRows.length) return false
      minuteRows.sort((x, y) => `${x.date} ${x.time}`.localeCompare(`${y.date} ${y.time}`))
      const buckets = orderFlowAggregateByPeriod(minuteRows)
      orderFlowResult.value = { code, buckets }
      checkOrderFlowAlert(code, buckets)
      syncIndicators()
      return true
    }
    for (let i = 0; i < missing.length; i += BATCH) {
      const chunk = missing.slice(i, i + BATCH)
      const replies = await Promise.all(chunk.map(d => GetStockOrderFlow(code, d).catch(() => null)))
      if (seq !== orderFlowReqSeq || !showOrderFlow.value) return
      for (let j = 0; j < chunk.length; j++) {
        const d = chunk[j]
        const minutes = replies[j] && Array.isArray(replies[j].minutes) ? replies[j].minutes : null
        fetched.set(d, minutes)
        if (minutes && minutes.length && d < today) orderFlowDayCache.set(`${code}|${d}`, minutes)
        else if (minutes && minutes.length) todayMinutes = minutes
      }
      orderFlowTodayMinutes.value = todayMinutes
      renderPartial()
    }
    if (seq !== orderFlowReqSeq || !showOrderFlow.value) return
    orderFlowLastSig = sig
    orderFlowLastFetchAt = Date.now()
    if (!renderPartial()) {
      orderFlowResult.value = null
      orderFlowError.value = '暂无订单流数据（非交易日、超出逐笔历史保留范围或该代码无逐笔成交）'
      return
    }
  } catch (e) {
    if (seq !== orderFlowReqSeq) return
    orderFlowResult.value = null
    orderFlowError.value = String(e?.message || e)
  } finally {
    if (seq === orderFlowReqSeq) orderFlowLoading.value = false
  }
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
    if (showChip.value) nextTick(() => drawChipCanvas())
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
        :buy-sell-score-label="buySellScoreLabel"
        :buy-sell-alert-sound="buySellAlertSound"
        @toggle-sidebar="toggleSidebar"
        @toggle-indicator="onToggleIndicator"
        @cycle-divergence-source="setDivergenceSource(divergenceSource === 'rsi' ? 'macd' : divergenceSource === 'macd' ? 'kdj' : 'rsi')"
        @toggle-tema-sound="toggleTemaTurnAlertSound"
        @cycle-buysell-score="cycleBuySellScore"
        @toggle-buysell-sound="toggleBuySellAlertSound"
      />
      <div class="lw-kline-main">
        <NFlex :size="6" wrap style="row-gap: 4px; align-items: center">
          <div v-if="displayCode || displayName" class="lw-kline-title">
            <span class="lw-kline-toolbar-name">{{ displayName || displayCode }}</span>
            <span v-if="displayName && displayCode" class="lw-kline-toolbar-code">{{ displayCode }}</span>
          </div>
          <NTag
            v-if="boardViewCode"
            size="small"
            type="warning"
            :bordered="false"
            round
            closable
            style="font-size: 11px;"
            @close="exitBoardView"
          >
            板块K线：{{ boardViewName }}
          </NTag>
          <template v-if="displayIndustry || displayConcepts.length">
            <NTooltip v-if="displayIndustry" :delay="300">
              <template #trigger>
                <NTag size="small" :type="pctFor(displayIndustry) === undefined ? 'info' : tagTypeFor(displayIndustry)" :bordered="false" round style="font-size: 11px; cursor: pointer;" @click="onBoardTagClick(displayIndustry)">
                  {{ displayIndustry }}{{ pctTextFor(displayIndustry) }}
                </NTag>
              </template>
              点击查看板块K线：{{ displayIndustry }}
            </NTooltip>
            <NTooltip v-for="c in displayConcepts" :key="c" :delay="300">
              <template #trigger>
                <NTag size="small" :type="tagTypeFor(c)" :bordered="false" round style="font-size: 11px; cursor: pointer;" @click="onBoardTagClick(c)">{{ c }}{{ pctTextFor(c) }}</NTag>
              </template>
              点击查看板块K线：{{ c }}
            </NTooltip>
            <NTooltip v-if="extraConceptCount > 0" :delay="300">
              <template #trigger>
                <NTag size="small" :bordered="false" round style="font-size: 11px;">+{{ extraConceptCount }}</NTag>
              </template>
              {{ allConceptsText }}
            </NTooltip>
          </template>
          <template v-if="displayCode && !boardViewCode">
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
            <NTooltip v-if="isFollowed" :delay="500">
              <template #trigger>
                <NButton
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
            <NTooltip :delay="300">
              <template #trigger>
                <NButton size="tiny" type="info" secondary @click="openAiPanel">
                  AI分析
                </NButton>
              </template>
              <span>选择模型与分析模式后，把当前行情/K线/板块数据交给AI分析：位置研判、能否买入、操作建议</span>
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
          <template v-if="DAILY_LIKE_KLT.has(activeKlt) && !isEtfCode && !isBinanceCode && !isBitgetCode && !isOKXCode">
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
        <div
          v-if="showOrderFlow"
          class="lw-orderflow"
          :class="{ 'lw-orderflow--dark': darkTheme }"
        >
          <div class="lw-orderflow__head">
            <span class="lw-orderflow__title">订单流</span>
            <span class="lw-orderflow__toggles">
              <NTag size="small" checkable :checked="orderFlowDerived.bp" @update:checked="v => setOrderFlowDerived('bp', v)">买压</NTag>
              <NTag size="small" checkable :checked="orderFlowDerived.burst" @update:checked="v => setOrderFlowDerived('burst', v)">脉冲</NTag>
              <NTag size="small" checkable :checked="orderFlowDerived.absorption" @update:checked="v => setOrderFlowDerived('absorption', v)">吸收</NTag>
              <NTag size="small" checkable :checked="orderFlowDerived.imbalance" @update:checked="v => setOrderFlowDerived('imbalance', v)">失衡</NTag>
              <NTag size="small" checkable :checked="orderFlowDerived.divergence" @update:checked="v => setOrderFlowDerived('divergence', v)">背离</NTag>
            </span>
            <template v-if="orderFlowHoverBucket">
              <span class="lw-orderflow__meta">
                <b>{{ orderFlowHoverBucket.datePart }}{{ orderFlowHoverBucket.timePart ? ' ' + orderFlowHoverBucket.timePart : '' }}</b>
                买 <b :style="{ color: CLR_RISE }">{{ formatVolumeCn(orderFlowHoverBucket.buyVol) }}</b>
                / 卖 <b :style="{ color: CLR_FALL }">{{ formatVolumeCn(orderFlowHoverBucket.sellVol) }}</b>
                · Delta
                <b :style="{ color: orderFlowHoverBucket.buyVol - orderFlowHoverBucket.sellVol >= 0 ? CLR_RISE : CLR_FALL }">
                  {{ formatVolumeCn(orderFlowHoverBucket.buyVol - orderFlowHoverBucket.sellVol) }}
                </b>
                <template v-if="orderFlowHoverBucket.score != null">
                  · 评分
                  <b :style="{ color: orderFlowHoverBucket.score >= 60 ? CLR_RISE : orderFlowHoverBucket.score <= 40 ? CLR_FALL : '#94a3b8' }">
                    {{ orderFlowHoverBucket.score }}
                  </b>
                </template>
              </span>
              <span class="lw-orderflow__meta">
                累计 {{ formatVolumeCn(orderFlowHoverBucket.cumDelta) }} · 大单 {{ orderFlowHoverBucket.bigBuyCount }}买/{{ orderFlowHoverBucket.bigSellCount }}卖
                <template v-if="orderFlowHoverBucket.avgBigTrade != null"> · 均笔 {{ formatAmountCn(orderFlowHoverBucket.avgBigTrade) }}</template>
                · 净额
                <b :style="{ color: orderFlowHoverBucket.bigBuyAmount - orderFlowHoverBucket.bigSellAmount >= 0 ? CLR_RISE : CLR_FALL }">
                  {{ formatAmountCn(orderFlowHoverBucket.bigBuyAmount - orderFlowHoverBucket.bigSellAmount) }}
                </b>
              </span>
            </template>
            <template v-else-if="orderFlowSummary">
              <span v-if="orderFlowSummary.avgScore != null" class="lw-orderflow__meta">
                评分
                <b :style="{ color: orderFlowSummary.avgScore >= 60 ? CLR_RISE : orderFlowSummary.avgScore <= 40 ? CLR_FALL : '#94a3b8' }">
                  {{ Math.round(orderFlowSummary.avgScore) }}
                </b>
              </span>
              <span class="lw-orderflow__meta">
                主动买 <b :style="{ color: CLR_RISE }">{{ orderFlowSummary.buyPct.toFixed(1) }}%</b>
                / 主动卖 <b :style="{ color: CLR_FALL }">{{ orderFlowSummary.sellPct.toFixed(1) }}%</b>
              </span>
              <span class="lw-orderflow__meta">
                大单(≥50万) {{ orderFlowSummary.bigBuy }}买/{{ orderFlowSummary.bigSell }}卖<template v-if="orderFlowSummary.avgBigTrade != null"> · 均笔 {{ formatAmountCn(orderFlowSummary.avgBigTrade) }}</template> · 净额
                <b :style="{ color: orderFlowSummary.netBig >= 0 ? CLR_RISE : CLR_FALL }">{{ formatAmountCn(orderFlowSummary.netBig) }}</b>
              </span>
            </template>
            <span v-if="orderFlowLoading" class="lw-orderflow__meta">加载中…</span>
            <span class="lw-orderflow__spacer" />
            <NTag size="small" checkable :checked="orderFlowAlertSound" @update:checked="v => toggleOrderFlowAlertSound(v)">
              {{ orderFlowAlertSound ? '音开' : '音关' }}
            </NTag>
            <NButton size="tiny" quaternary @click="openOrderFlowHeatmap">热力</NButton>
            <NButton size="tiny" quaternary @click="toggleOrderFlow">收起</NButton>
          </div>
          <div v-if="orderFlowError" class="lw-orderflow__empty">{{ orderFlowError }}</div>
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
  <!-- 订单流时段热力图：近N交易日 × 30分钟时段 净 Delta 矩阵（红=净买，绿=净卖） -->
  <NModal v-model:show="showOrderFlowHeatmap" title="订单流时段热力图（净 Delta）" style="width: 1080px" preset="card">
    <div v-if="orderFlowHeatmapData" class="of-heatmap">
      <div
        class="of-heatmap__grid"
        :style="{ gridTemplateColumns: `72px repeat(${orderFlowHeatmapData.slots.length + 1}, 1fr)` }"
      >
        <span class="of-heatmap__cell of-heatmap__cell--head">日期</span>
        <span v-for="s in orderFlowHeatmapData.slots" :key="s" class="of-heatmap__cell of-heatmap__cell--head">{{ s }}</span>
        <span class="of-heatmap__cell of-heatmap__cell--head">净量</span>
        <template v-for="row in orderFlowHeatmapData.rows" :key="row.date">
          <span class="of-heatmap__cell of-heatmap__cell--date">{{ row.date }}</span>
          <span
            v-for="(v, idx) in row.cells"
            :key="idx"
            class="of-heatmap__cell"
            :style="orderFlowIsAuctionSlot(idx)
              ? orderFlowHeatAuctionStyle(row.slotAmounts[idx], orderFlowHeatmapData.maxAuction)
              : orderFlowHeatCellStyle(v, orderFlowHeatmapData.maxAbs)"
            :title="orderFlowIsAuctionSlot(idx)
              ? `${row.date} ${orderFlowHeatmapData.slots[idx]} 竞价成交额 ${formatVolumeCn(row.slotAmounts[idx])}元（撮合成交无主动方向）`
              : `${row.date} ${orderFlowHeatmapData.slots[idx]} 净Delta ${formatVolumeCn(v)}股 ≈ ${formatVolumeCn(row.avgPrices[idx] * Math.abs(v))}元`"
          >{{ orderFlowIsAuctionSlot(idx)
            ? (row.slotAmounts[idx] > 0 ? formatVolumeCn(row.slotAmounts[idx]) : '')
            : (v !== 0 ? formatVolumeCn(v / 100) + '手' : '') }}</span>
          <span
            class="of-heatmap__cell of-heatmap__cell--total"
            :style="orderFlowHeatCellStyle(row.total, orderFlowHeatmapData.maxAbs)"
            :title="`${row.date} 当日净量 ${formatVolumeCn(row.total)}股 ≈ ${formatVolumeCn(row.dayAvgPrice * Math.abs(row.total))}元`"
          >{{ row.total !== 0 ? formatVolumeCn(row.total / 100) + '手' : '' }}</span>
        </template>
      </div>
      <div class="of-heatmap__legend">
        🔴红=该时段净主动买 · 🟢绿=净主动卖 · 灰=竞价成交额（撮合无主动方向）· 数值单位=手（净Delta，1手=100股）· 当日实时参与统计 · 悬停可看估算成交额
      </div>
    </div>
    <div v-else class="of-heatmap__legend">暂无数据</div>
  </NModal>
  <!-- AI 分析抽屉：宽度与 AI 助手抽屉一致（78vw，最大 1100px）；多任务并行；先选模型/模式再手动发起 -->
  <!-- 显式 to="body"：组件嵌在 AI 助手弹窗内时必须保证抽屉容器 teleport 到 body（body 直接子元素才是 position:fixed + 独立层叠），否则会被困在弹窗容器内 -->
  <NDrawer v-model:show="aiPanelShow" :width="aiDrawerWidth" placement="right" :z-index="10030" to="body">
    <!-- body-content-style 关闭抽屉 body 的整体滚动，改为内部弹性布局：
         正式输出/思考区内部滚动，追问输入与导出/分享按钮始终固定在抽屉底部可见 -->
    <NDrawerContent
      :title="aiActiveTask ? `AI分析 · ${aiActiveTask.name || aiActiveTask.code}` : 'AI分析'"
      closable
      body-content-style="height: 100%; padding-bottom: 12px; overflow: hidden;"
    >
      <template #header-extra>
        <NFlex v-if="aiPanelActive" :size="6">
          <NButton v-if="aiLoading" size="tiny" type="error" secondary @click="abortAiAnalysis">停止</NButton>
          <NButton v-else size="tiny" secondary @click="restartActiveAiTask">重新分析</NButton>
        </NFlex>
      </template>
      <NFlex vertical :size="10" style="height: 100%; overflow: hidden">
        <!-- 控制行：任务切换（多任务） + 模型选择 + 分析模式 + 开始/停止分析 -->
        <NFlex :size="8" align="center" :wrap="false">
          <template v-if="aiState.tasks.length">
            <NText depth="3" style="font-size: 12px; white-space: nowrap">任务</NText>
            <!-- :to="false" 菜单原地渲染：抽屉嵌在 AI 助手 K线弹窗（独立层叠上下文）内时，
                 teleport 菜单会被传进弹窗 body 而压在抽屉下一层，原地渲染跟随抽屉自身层级 -->
            <NSelect
              v-model:value="aiActiveTaskId"
              :options="aiTaskOptions"
              :to="false"
              size="small"
              style="width: 150px"
              placeholder="选择任务"
              @update:show="onAiMenuToggle"
            />
          </template>
          <NText depth="3" style="font-size: 12px; white-space: nowrap">模型</NText>
          <NSelect
            v-model:value="aiConfigId"
            :options="aiConfigOptions"
            :to="false"
            size="small"
            style="flex: 1; min-width: 0"
            placeholder="选择AI模型"
            @update:show="onAiMenuToggle"
          />
          <NText depth="3" style="font-size: 12px; white-space: nowrap">模式</NText>
          <NSelect
            v-model:value="aiMode"
            :options="aiModeOptions"
            :to="false"
            class="lw-ai-mode-select"
            size="small"
            style="flex: 1; min-width: 0"
            @update:show="onAiMenuToggle"
          />
          <NButton size="small" type="primary" :disabled="!aiConfigId || aiLoading" @click="startAiAnalysis">
            开始分析
          </NButton>
          <!-- 中断当前任务：输出中常显 -->
          <NButton v-if="aiLoading" size="small" type="error" secondary @click="abortAiAnalysis">
            ■ 停止分析
          </NButton>
        </NFlex>
        <NFlex v-if="aiPanelActive" vertical :size="4">
          <NFlex :size="6" align="center">
            <!-- 思考状态图标：流式输出中转圈提示 -->
            <NSpin v-if="aiLoading" :size="12" />
            <NText :type="aiStatus === '分析完成' ? 'success' : aiStatus === '已中止' ? 'warning' : 'info'" style="font-size: 12px">
              {{ aiStatus }}
            </NText>
          </NFlex>
          <!-- 任务与当前标的不一致：醒目警示条，避免误把其他标的的分析当成当前标的 -->
          <NAlert v-if="aiTaskMismatch" type="warning" :show-icon="true" style="font-size: 12px; padding: 6px 10px; border-radius: 6px">
            当前查看的是「{{ aiActiveTask.name || aiActiveTask.code }}」的任务，与当前标的{{ internalName || stockName || code }}不同；可直接对当前标的一点「开始分析」并行新任务。
          </NAlert>
        </NFlex>
        <!-- 思考过程：与正式输出分离；默认折叠成一条，展开后小区域自动滚动（不参与导出/分享） -->
        <div
          v-if="aiPanelActive && aiActiveTask?.thinking"
          class="lw-ai-think"
          :class="{ 'lw-ai-think--dark': darkTheme }"
        >
          <div class="lw-ai-think__head" @click="aiThinkingExpanded = !aiThinkingExpanded">
            <NFlex :size="6" align="center" :wrap="false" style="flex: 1; min-width: 0">
              <NSpin v-if="aiLoading" :size="11" />
              <span style="white-space: nowrap">💭 思考过程{{ aiLoading ? '（输出中）' : '' }}</span>
              <!-- 折叠时实时预览思考内容的最新一行 -->
              <span v-if="aiLatestThinkingLine" class="lw-ai-think__preview">{{ aiLatestThinkingLine }}</span>
            </NFlex>
            <span class="lw-ai-think__toggle">{{ aiThinkingExpanded ? '收起 ▲' : '展开 ▼' }}</span>
          </div>
          <div v-show="aiThinkingExpanded" ref="aiThinkRef" class="lw-ai-think__body">{{ aiActiveTask.thinking }}</div>
        </div>
        <!-- 内容区：主分析 + 追问问答块（跟随面板选中的任务） -->
        <div v-if="aiPanelActive" ref="aiScrollRef" class="lw-ai-result" :class="{ 'lw-ai-result--dark': darkTheme }" style="flex: 1; min-height: 0">
          <div ref="aiContentRef">
            <AsyncMdPreview v-if="aiResult" :modelValue="aiResult" :theme="darkTheme ? 'dark' : 'light'" />
            <NText v-else-if="!aiLoading" depth="3">暂无分析结果，点击「开始分析」发起AI分析</NText>
            <div v-for="(b, i) in (aiActiveTask?.followUps || [])" :key="i" style="margin-top: 12px">
              <NAlert v-if="b.q" type="info" :bordered="false" style="padding: 6px 10px; font-size: 12.5px">
                <b>追问：</b>{{ b.q }}
              </NAlert>
              <!-- 追问思考：折叠在对应问题块内部，默认收起、标题实时预览最新一行 -->
              <div v-if="b.thinking" class="lw-ai-think lw-ai-think--inner" :class="{ 'lw-ai-think--dark': darkTheme }">
                <div class="lw-ai-think__head" @click="b.thinkOpen = !b.thinkOpen">
                  <NFlex :size="6" align="center" :wrap="false" style="flex: 1; min-width: 0">
                    <NSpin v-if="fuThinkingActive(aiActiveTask, i)" :size="11" />
                    <span style="white-space: nowrap">💭 追问思考{{ fuThinkingActive(aiActiveTask, i) ? '（输出中）' : '' }}</span>
                    <span v-if="fuThinkingPreview(b.thinking)" class="lw-ai-think__preview">{{ fuThinkingPreview(b.thinking) }}</span>
                  </NFlex>
                  <span class="lw-ai-think__toggle">{{ b.thinkOpen ? '收起 ▲' : '展开 ▼' }}</span>
                </div>
                <div v-show="b.thinkOpen" class="lw-ai-think__body lw-ai-think__body--inner">{{ b.thinking }}</div>
              </div>
              <AsyncMdPreview v-if="b.a" :modelValue="b.a" :theme="darkTheme ? 'dark' : 'light'" style="background: transparent" />
            </div>
          </div>
        </div>
        <div v-else class="lw-ai-result" :class="{ 'lw-ai-result--dark': darkTheme }" style="flex: 1; min-height: 0">
          <NText depth="3">暂无分析任务，点击「开始分析」对当前标（{{ displayName || displayCode }}）发起AI分析。</NText>
        </div>
        <!-- 追问输入：仅在展示分析内容、已有回答且未在流式输出中时显示 -->
        <div v-if="aiPanelActive && aiResult && !aiLoading" style="display: flex; align-items: stretch; gap: 8px">
          <NInput
            v-model:value="followUpInput"
            type="textarea"
            size="small"
            round
            placeholder="针对本次分析追问，如：跌破哪个价位必须止损？（Enter 发送，Shift+Enter 换行）"
            maxlength="500"
            :autosize="{ minRows: 2, maxRows: 6 }"
            style="flex: 1"
            @keydown.enter.prevent="sendFollowUp"
          />
          <NButton size="small" type="primary" style="height: auto" @click="sendFollowUp">追问</NButton>
        </div>
        <!-- 底部：导出/分享（左） + 免责声明（右）；仅展示分析内容时可用 -->
        <NFlex v-if="aiPanelActive" justify="space-between" align="center" :wrap="false">
          <NFlex :size="6" align="center" :wrap="false">
            <NButton size="tiny" type="info" :disabled="!aiResult || aiLoading" @click="saveAiImage">导出图片</NButton>
            <NButton size="tiny" type="info" :disabled="!aiResult || aiLoading" @click="saveAiMarkdown">Markdown</NButton>
            <NDropdown trigger="click" :options="aiShareTargetOptions" :to="false" @select="onAiShareTargetSelect">
              <NButton size="tiny" type="info" :loading="shareDanmuLoading" :disabled="!aiResult || aiLoading">分享</NButton>
            </NDropdown>
          </NFlex>
          <NText depth="3" style="font-size: 11px; white-space: nowrap">仅供参考，不构成投资建议</NText>
        </NFlex>
      </NFlex>
    </NDrawerContent>
  </NDrawer>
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

/* AI 分析结果抽屉 */
.lw-ai-result {
  min-height: 200px;
  overflow-y: auto;
  /* 结果左对齐（参考资讯AI解读排版） */
  text-align: left;
}
.lw-ai-result--dark {
  background: #141414;
}
.lw-ai-result :deep(.md-editor-preview-wrapper) {
  padding: 0 4px;
  text-align: left;
}
.lw-ai-result :deep(.md-editor-preview) {
  font-size: 13px;
  line-height: 1.6;
  text-align: left;
}
/* 思考过程折叠区：默认一条，展开后小区域滚动；不参与导出/分享 */
.lw-ai-think {
  border: 1px solid #e2e8f0;
  border-radius: 6px;
  overflow: hidden;
  flex: 0 0 auto;
}
.lw-ai-think--dark {
  border-color: #27272a;
  background: #141414;
}
.lw-ai-think__head {
  display: flex;
  justify-content: space-between;
  align-items: center;
  padding: 5px 10px;
  font-size: 12px;
  cursor: pointer;
  user-select: none;
  background: rgba(148, 163, 184, 0.08);
  color: #64748b;
}
.lw-ai-think--dark .lw-ai-think__head {
  color: #94a3b8;
}
.lw-ai-think__toggle {
  font-size: 11px;
  opacity: 0.8;
  white-space: nowrap;
  margin-left: 8px;
}
.lw-ai-think__preview {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
  font-size: 11.5px;
  opacity: 0.85;
}
.lw-ai-think__body {
  max-height: 150px;
  overflow-y: auto;
  padding: 6px 10px;
  font-size: 12px;
  line-height: 1.5;
  color: #64748b;
  white-space: pre-wrap;
  word-break: break-word;
  text-align: left;
}
.lw-ai-think--dark .lw-ai-think__body {
  color: #94a3b8;
}
/* 追问块内部的思考折叠条：更紧凑 */
.lw-ai-think--inner {
  margin: 6px 0;
}
.lw-ai-think--inner .lw-ai-think__body {
  max-height: 120px;
}

/* 订单流头部统计条：订单流图形已迁入主图子窗格（共用 X 轴），此处仅显示统计信息 */
.lw-orderflow {
  flex: 0 0 auto;
  width: 100%;
  min-width: 0;
  box-sizing: border-box;
  border: 1px solid #e2e8f0;
  border-radius: 4px;
  background: #ffffff;
  overflow: hidden;
}
.lw-orderflow--dark {
  border-color: #27272a;
  background: #141414;
}
.lw-orderflow__head {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 4px 8px;
  flex-wrap: wrap;
}
.lw-orderflow__title {
  font-weight: 700;
  font-size: 12px;
  color: #0f172a;
  white-space: nowrap;
}
.lw-orderflow__toggles {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}
/* 订单流时段热力图 */
.of-heatmap {
  /* 固定最大高度为窗口 70%，内部滚动；表头行吸附在顶部 */
  max-height: 70vh;
  overflow-y: auto;
}
.of-heatmap__grid {
  display: grid;
  gap: 1px;
  font-size: 12px;
}
.of-heatmap__cell {
  padding: 3px 5px;
  border-radius: 2px;
  text-align: right;
  white-space: nowrap;
  overflow: hidden;
  min-height: 22px;
}
.of-heatmap__cell--head {
  font-weight: 600;
  text-align: center;
  color: #64748b;
  background: #1e2430;
  /* 表头吸附：滚动时时段标签固定在顶部 */
  position: sticky;
  top: 0;
  z-index: 1;
}
.of-heatmap__cell--date {
  font-weight: 600;
  color: #64748b;
  background: rgba(148, 163, 184, 0.08);
}
.of-heatmap__cell--total {
  font-weight: 600;
}
.of-heatmap__legend {
  margin-top: 10px;
  font-size: 12px;
  color: #64748b;
}
.lw-orderflow--dark .lw-orderflow__title {
  color: #f1f5f9;
}
.lw-orderflow__meta {
  font-size: 11px;
  color: #64748b;
  white-space: nowrap;
}
.lw-orderflow--dark .lw-orderflow__meta {
  color: #94a3b8;
}
.lw-orderflow__meta b {
  font-weight: 600;
}
.lw-orderflow__spacer {
  flex: 1 1 auto;
}
.lw-orderflow__empty {
  display: block;
  font-size: 12px;
  color: #64748b;
  padding: 2px 12px 6px;
  text-align: center;
}
.lw-orderflow--dark .lw-orderflow__empty {
  color: #94a3b8;
}
</style>

