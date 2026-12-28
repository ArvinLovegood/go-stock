<script setup lang="ts">
// OKX 风格交易面板：合约行情 → 模拟盘/实盘 页签（同一面板两个实例，按 simulated 固定环境）
// - 左侧下单区：合约选择、买/卖方向、限价/市价、数量（按可用余额百分比换算张数）、可选止盈止损
// - 右侧：合约最新行情 + 当前持仓（市价平仓）/ 当前委托（撤单）/ 历史委托
// - 账户/交易接口走 Env 版绑定，显式传入 props.simulated 指定环境，不读取设置页「模拟盘」全局开关：
//   simulated=true 用模拟盘密钥（模拟账户），false 用实盘密钥（真实资金，页面红色警示）。
import { computed, onBeforeUnmount, onMounted, reactive, ref, nextTick, watch } from 'vue'
import { NSelect, NSwitch, NTag, useMessage } from 'naive-ui'
import { GetConfig } from '../../wailsjs/go/main/SystemService'
import { GetOKXTradingOverviewEnv, GetOKXInstTicker, GetOKXWalletEnv, GetOKXAccountConfigVMEnv, GetOKXPositionListEnv, GetOKXPositionTPSLEnv, GetOKXOpenOrdersEnv, GetOKXFillsHistoryEnv, GetOKXHistoryOrdersEnv, SubmitOKXOrderEnv, RevokeOKXOrderEnv, CloseOKXPositionEnv, SetOKXLeverageEnv } from '../../wailsjs/go/main/TradeService'
import { onOKXMarketPush, subscribeOKXMarket, unsubscribeOKXMarket, onOKXPrivatePush, subscribeOKXPrivate, unsubscribeOKXPrivate } from './kline/okxMarketWS'
import { BUY_SELL_SCORE_OPTIONS } from './kline/constants'
import { AUTO_TREND_INTERVAL_OPTIONS, canUseSignalMonitor, okxMonitor, okxLiveMonitor, SIGNAL_INTERVAL_OPTIONS, SIGNAL_POOL_LIMIT } from './kline/signalMonitor'
import { fmtNum, fmtPx, roundToStep, pnlColor as pnlColorBy } from './okx/okxPanelFormat'
import { createOkxPosColumns, createOkxOpenOrderColumns, createOkxHistoryOrderColumns } from './okx/okxPanelColumns'
import { useOkxPanelChart } from './okx/useOkxPanelChart'
import OkxTrendScanModal from './okx/OkxTrendScanModal.vue'

const props = defineProps({
  darkTheme: { type: Boolean, default: false },
  /** 固定交易环境：true=OKX 模拟盘（模拟盘密钥），false=OKX 实盘（实盘密钥、真实资金） */
  simulated: { type: Boolean, default: true },
  /** 页签是否激活：非激活时暂停轮询定时器，避免模拟盘/实盘两个面板实例同时轮询翻倍请求 */
  active: { type: Boolean, default: true },
})
const message = useMessage()

// ===== 行情与合约 =====
const instMap = ref<Record<string, any>>({})
const tickerMap = ref<Record<string, any>>({})
const instOptions = ref<any[]>([])
const selectedInst = ref('BTC-USDT-SWAP')
const overviewLoading = ref(false)

const curTicker = ref<any>(null)
let tickerTimer: any = null
let dataTimer: any = null
let chartTimer: any = null

// ===== 账户 =====
const wallet = ref<any>(null)
const acctCfg = ref<any>(null)
const positions = ref<any[]>([])
// 持仓止盈止损线视图（instId|posSide → view），随持仓一起轮询
const posTpslMap = ref<Map<string, any>>(new Map())
const openOrders = ref<any[]>([])
const historyOrders = ref<any[]>([])

// ===== 下单表单 =====
const form = reactive({
  side: 'buy' as 'buy' | 'sell',
  ordType: 'limit' as 'limit' | 'market',
  px: null as number | null,
  sz: null as number | null,
  pct: 0,
  lever: '', // 杠杆：''=账户默认；选择后立即同步到交易所（cross 全仓，仅 SWAP）
  useTpSl: false,
  tpPx: '' as string,
  slPx: '' as string,
})
const submitting = ref(false)

// 杠杆选项与持久化（按面板环境记忆）
const leverOptions = [
  { label: '账户默认', value: '' },
  { label: '1x', value: '1' },
  { label: '2x', value: '2' },
  { label: '3x', value: '3' },
  { label: '5x', value: '5' },
  { label: '10x', value: '10' },
  { label: '20x', value: '20' },
  { label: '25x', value: '25' },
  { label: '50x', value: '50' },
  { label: '75x', value: '75' },
  { label: '100x', value: '100' },
  { label: '125x', value: '125' },
]
const LEVER_KEY_PREFIX = 'okxPanelLever:'
const LEVER_ENV = props.simulated ? 'sim' : 'live'
try { form.lever = localStorage.getItem(LEVER_KEY_PREFIX + LEVER_ENV) || '' } catch {}

/** 把所选杠杆同步到交易所（当前合约）；失败抛错由调用方提示 */
async function applyLeverage(instId: string, lever: string, silent = false) {
  if (!lever || !instId || !instId.endsWith('-SWAP')) return
  try {
    await SetOKXLeverageEnv(props.simulated, instId, lever)
    if (!silent) message.success(`已设置 ${instId} 杠杆 ${lever}x（${props.simulated ? '模拟盘' : '实盘'} · 全仓）`)
  } catch (e: any) {
    if (silent) {
      message.warning(`杠杆同步失败（${instId} → ${lever}x）：${e?.message || e}，将以账户当前杠杆下单`)
    } else {
      throw e
    }
  }
}

async function onLeverChange(v: string) {
  try {
    localStorage.setItem(LEVER_KEY_PREFIX + LEVER_ENV, v)
  } catch {}
  if (!v || !selectedInst.value) return
  try {
    await applyLeverage(selectedInst.value, v)
  } catch (e: any) {
    message.error(`杠杆设置失败：${e?.message || e}，已回退为账户默认`)
    form.lever = ''
  }
  onPctChange(form.pct) // 杠杆变化影响预估保证金
}

const curInst = computed(() => instMap.value[selectedInst.value] || null)
const isSpot = computed(() => curInst.value?.instType === 'SPOT')
const baseCcy = computed(() => {
  if (!isSpot.value) return ''
  return String(curInst.value?.baseCcy || selectedInst.value.split('-')[0] || '')
})
const lastPrice = computed(() => {
  const v = Number(curTicker.value?.last)
  return Number.isFinite(v) && v > 0 ? v : 0
})
const availUSDT = computed(() => {
  const d = wallet.value?.details || []
  const usdt = d.find((x: any) => x.ccy === 'USDT')
  const v = Number(usdt?.availBal || usdt?.availEq || 0)
  return Number.isFinite(v) ? v : 0
})
/** 现货卖出可用基础币余额（如 BTC）；永续为 0 */
const availBase = computed(() => {
  if (!isSpot.value || !baseCcy.value) return 0
  const d = wallet.value?.details || []
  const c = d.find((x: any) => String(x.ccy || '').toUpperCase() === baseCcy.value.toUpperCase())
  const v = Number(c?.availBal || c?.availEq || 0)
  return Number.isFinite(v) ? v : 0
})
/** 下单数量单位：永续「张」/ 现货基础币种 */
const szUnit = computed(() => (isSpot.value ? (baseCcy.value || '币') : '张'))
const totalEq = computed(() => Number(wallet.value?.totalEq || 0))

const chg24h = computed(() => {
  const t = curTicker.value
  if (!t?.last || !t?.open24h) return 0
  const last = Number(t.last), open = Number(t.open24h)
  if (!open) return 0
  return ((last - open) / open) * 100
})

const lotStep = computed(() => Math.max(Number(curInst.value?.lotSz) || 1, 0.00000001))
const minSz = computed(() => Number(curInst.value?.minSz) || 1)
const ctVal = computed(() => Number(curInst.value?.ctVal) || 1)
const tickSz = computed(() => Number(curInst.value?.tickSz) || 0.1)

/** 生效杠杆：现货 1x；永续优先所选杠杆，其次当前持仓杠杆，最后按 3x 保守估算 */
function effectiveLever(): number {
  if (isSpot.value) return 1
  return Math.max(Number(form.lever) || leverMap.value[selectedInst.value] || 3, 1)
}

const estValue = computed(() => {
  const sz = Number(form.sz)
  const refPx = form.ordType === 'limit' && Number(form.px) > 0 ? Number(form.px) : lastPrice.value
  if (!Number.isFinite(sz) || sz <= 0 || !refPx) return 0
  return sz * ctVal.value * refPx
})

const estMargin = computed(() => {
  // 现货全额占用；永续按生效杠杆估算保证金（名义价值/杠杆）
  return estValue.value / effectiveLever()
})

// 合约下拉：USDT 永续 + 币币现货 分组，按 24h 成交额排序，展示最新价
function buildOptions() {
  const swap: any[] = []
  const spot: any[] = []
  for (const [id, ins] of Object.entries(instMap.value)) {
    const t = tickerMap.value[id]
    const last = t?.last ? Number(t.last) : 0
    const opt = {
      label: `${id}  ${last > 0 ? last : '--'}`,
      value: id,
      vol: Number(t?.volCcy24h) || 0,
      search: id.toLowerCase(),
    }
    if ((ins as any).instType === 'SPOT') spot.push(opt)
    else swap.push(opt)
  }
  const sortDesc = (a: any, b: any) => b.vol - a.vol
  swap.sort(sortDesc)
  spot.sort(sortDesc)
  // 全量下发（按成交额降序）：交易面板的品种下拉要支持搜索任意可交易品种，
  // 此前只取每类成交额前 150 导致大量小币种（如 BAT/SKDD）搜不到
  const mk = (list: any[]) => list.map((o) => ({ label: o.label, value: o.value, search: o.search }))
  instOptions.value = []
  if (swap.length) instOptions.value.push({ type: 'group', label: 'USDT 永续', key: 'swap', children: mk(swap) })
  if (spot.length) instOptions.value.push({ type: 'group', label: '币币现货', key: 'spot', children: mk(spot) })
}

function firstOptionValue(): string {
  for (const g of instOptions.value) {
    if (g.children?.length) return g.children[0].value
  }
  return ''
}

function filterOptions(pattern: string, option: any) {
  return option.search.includes((pattern || '').toLowerCase())
}

function onInstChange(id: string) {
  selectedInst.value = id
  form.px = null
  form.sz = null
  form.pct = 0
  refreshTicker()
  loadCandles()
  // 杠杆按合约逐个生效：切换合约时把已选杠杆静默同步到新合约（失败仅提示，不回退选择）
  if (form.lever) applyLeverage(id, form.lever, true)
}

const trendScanShow = ref(false)
let okxChartApi: ReturnType<typeof useOkxPanelChart> | null = null

function onTrendPick(payload: { instId?: string; bar?: string }) {
  if (!payload?.instId) return
  trendScanShow.value = false
  if (payload.bar && okxChartApi && okxChartApi.klineBar.value !== payload.bar) okxChartApi.onBarChange(payload.bar)
  onInstChange(payload.instId)
}

// ===== 自动交易监控池（直接绑定与本面板环境一致的实例：模拟盘面板→模拟盘池 okxMonitor，
// 实盘面板→实盘池 okxLiveMonitor；与信号监控面板对应页签共享同一实例与持久化） =====

/** 设置页「模拟盘自动下单」「实盘自动下单」双环境开关：只做展示提示，不在本面板改它 */
const autoTradeOn = ref(false)
const autoTradeLiveOn = ref(false)
/** 设置页「自动调池·模拟盘/实盘」总闸：趋势跟随的双重确认之一，面板开启前先查它 */
const autoPoolOn = ref(false)
const autoPoolLiveOn = ref(false)

/** 面板环境对应的监控池实例：由 props.simulated 固定决定，面板内不再切换 */
const mon = computed(() => (props.simulated ? okxMonitor : okxLiveMonitor))

/** 信号监控默认周期的可选值（与监控面板同一来源） */
const monKltOptions = SIGNAL_INTERVAL_OPTIONS.map((it) => ({ label: it.label, value: it.klt }))
/** 灵敏度可选值（与监控面板同一来源：灵敏/标准/严格 → 最低信号路数） */
const monScoreOptions = BUY_SELL_SCORE_OPTIONS.map((o) => ({ label: o.label, value: o.value }))

async function loadAutoTradeMeta() {
  try {
    const cfg = await GetConfig()
    autoTradeOn.value = !!cfg?.okxSignalTradeEnable
    autoTradeLiveOn.value = !!cfg?.okxSignalTradeLive
    autoPoolOn.value = !!cfg?.okxAutoPoolEnable
    autoPoolLiveOn.value = !!cfg?.okxAutoPoolLive
  } catch {
    autoTradeOn.value = false
    autoTradeLiveOn.value = false
    autoPoolOn.value = false
    autoPoolLiveOn.value = false
  }
}

/** 监控总开关：开启前校验 VIP 门槛（与信号监控面板同一套提示） */
async function onToggleMonitor(v: boolean) {
  if (v && !(await canUseSignalMonitor())) {
    message.warning('信号监控仅对 VIP2 及以上赞助用户开放，请前往关于页面查看赞助方式。')
    return
  }
  mon.value.setMonitorEnabled(v)
}

/** 把合约加入本面板环境的自动交易监控池（ok: 前缀代码，池上限与信号监控页签一致）；VIP 门槛与信号监控面板一致，供左侧「+ 监控池」与趋势扫描结果行共用 */
async function addInstToPool(instId: string) {
  if (!instId) return
  if (!(await canUseSignalMonitor())) {
    message.warning('信号监控仅对 VIP2 及以上赞助用户开放，请前往关于页面查看赞助方式。')
    return
  }
  const r = mon.value.addPoolEntry(`ok:${instId}`, instId)
  if (!r.ok) {
    message.warning(r.msg)
    return
  }
  message.success(`已加入${props.simulated ? '模拟盘池' : '实盘池（真实资金监控，请谨慎）'}：${instId}`)
}

/** 把左侧当前所选合约加入监控池 */
function addCurrentInstToPool() {
  addInstToPool(selectedInst.value)
}

// ===== 趋势跟随（引擎 runTrendFollowTick 定时驱动：命中入池；失趋势时无持仓移除、有持仓暂留待自动交易平仓；这里只做配置与状态展示） =====

const TREND_SCAN_BAR_OPTIONS = ['1D', '4H', '1H', '15m']
const autoTrendBarOptions = TREND_SCAN_BAR_OPTIONS.map((b: string) => ({ label: b, value: b }))
const autoTrendIntervalOptions = AUTO_TREND_INTERVAL_OPTIONS.map((o: any) => ({ label: o.label, value: o.value }))
/** 入池门槛选项：>=N/5 路趋势证据 */
const autoTrendInOptions = [5, 4, 3].map((v) => ({ label: `≥${v} 路`, value: v }))
/** 出池门槛选项：跌破 N 路移除（setAutoTrend 强制其 < 入池门槛形成滞回） */
const autoTrendExitOptions = [4, 3, 2, 1].map((v) => ({ label: `<${v} 路`, value: v }))

/** 趋势跟随总开关：双重确认——设置页「自动调池」总闸 + 本面板开关都开才生效；开启前另校验 VIP */
async function onToggleAutoTrend(v: boolean) {
  if (!v) {
    mon.value.setAutoTrend({ enabled: false })
    return
  }
  if (!(await canUseSignalMonitor())) {
    message.warning('信号监控仅对 VIP2 及以上赞助用户开放，请前往关于页面查看赞助方式。')
    return
  }
  await loadAutoTradeMeta()
  if (!(props.simulated ? autoPoolOn.value : autoPoolLiveOn.value)) {
    message.warning(`请先在设置页开启「自动调池·${props.simulated ? '模拟盘' : '实盘'}」总闸，再启用趋势跟随。`)
    return
  }
  mon.value.setAutoTrend({ enabled: true })
  const t = mon.value.state.autoTrend
  message.success(`趋势跟随已开启：每 ${t.intervalMin} 分钟扫描 ${t.bar}，≥${t.minScore}/5 路入池、<${t.exitScore} 路进入移除流程`)
  if (!props.simulated) {
    message.warning('实盘池趋势跟随不会主动平仓：失趋势且有持仓的品种会暂留池中，由买卖点自动交易平仓后再移除。')
  }
}

/** 趋势跟随上次运行时间 → MM-DD HH:mm */
function autoTrendTime(ms: number) {
  if (!ms) return ''
  const d = new Date(ms)
  const p = (x: number) => String(x).padStart(2, '0')
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}`
}

/** 池条目代码 → 合约 instId（ok:XXX → XXX），供点击行切换 K 线 */
function poolInstId(code: string) {
  return String(code || '').replace(/^ok:/i, '')
}

function onPoolRowClick(e: any) {
  const inst = poolInstId(e.code)
  if (inst && inst !== selectedInst.value) onInstChange(inst)
}

/**
 * 按可用余额百分比自动计算数量（张/基础币）：
 * - 永续：可用 USDT × 百分比 × 杠杆 ÷ (合约面值 × 参考价)，向下取整到 lotSz
 * - 现货卖出：按可用基础币余额 × 百分比
 * - 现货买入：可用 USDT × 百分比 ÷ 参考价
 */
function calcPctSz(v: number): number {
  const pct = Math.max(0, Math.min(100, Number(v) || 0))
  if (pct <= 0) return 0
  if (isSpot.value && form.side === 'sell') {
    if (!availBase.value) return 0
    const szBase = roundToStep((availBase.value * pct) / 100, lotStep.value)
    return szBase >= minSz.value ? szBase : 0
  }
  const refPx = form.ordType === 'limit' ? Number(form.px) : lastPrice.value
  if (!refPx || refPx <= 0 || !availUSDT.value) return 0
  const budget = (availUSDT.value * pct) / 100 * effectiveLever()
  const sz = roundToStep(budget / (ctVal.value * refPx), lotStep.value)
  return sz >= minSz.value ? sz : 0
}

/** 自动计算的最大可下单数量（100% 可用余额） */
const maxSz = computed(() => calcPctSz(100))

/** 数量输入框占位：自动展示当前参数下的最大可下单数量/张数 */
const szPlaceholder = computed(() => {
  if (maxSz.value > 0) {
    return `最大可${form.side === 'buy' ? '买' : '卖'} ${Number(maxSz.value.toFixed(8))} ${szUnit.value}`
  }
  return isSpot.value ? `下单数量（${szUnit.value}）` : '下单张数'
})

function onPctChange(v: number) {
  form.pct = v
  const sz = calcPctSz(v)
  form.sz = sz > 0 ? Number(sz.toFixed(8)) : null
}

/** 用户手动改动数量时取消百分比联动，避免自动计算覆盖手填值 */
function onSzManualInput() {
  form.pct = 0
}

// 交易参数变化时自动重算数量（仅当用户已选择比例档位时；手填数量会把 pct 复位为 0）
watch(
  () => [form.side, form.lever, form.ordType, form.px, availUSDT.value, availBase.value, selectedInst.value],
  () => {
    if (form.pct > 0) onPctChange(form.pct)
  },
)

// 仓位快捷档位：1/4、1/3、1/2、全仓（按可用余额百分比换算张数）
const pctQuick = [
  { label: '1/4', v: 25 },
  { label: '1/3', v: 33 },
  { label: '1/2', v: 50 },
  { label: '全仓', v: 100 },
]

function onOrdTypeChange(t: string) {
  form.ordType = t
  if (t === 'market') {
    form.px = null
  } else if (!form.px && lastPrice.value) {
    form.px = lastPrice.value
  }
}

// 点击最新价弹出的快捷操作（ticker 大号价 / K线工具栏价各自独立显隐）
const quickMenuShow = ref(false)
const quickMenuKlineShow = ref(false)

function closeQuickMenus() {
  quickMenuShow.value = false
  quickMenuKlineShow.value = false
}

/** 最新价填入价格框（NInputNumber 仅接受 number|null，传字符串会显示为空） */
function fillLatestPrice() {
  closeQuickMenus()
  if (!lastPrice.value) return
  form.ordType = 'limit'
  form.px = lastPrice.value
}

/** 最新价快捷市价下单：已填数量则沿用；未填时自动按可用余额/杠杆/最新价计算最大数量 */
async function quickMarketOrder(side: 'buy' | 'sell') {
  closeQuickMenus()
  const prevType = form.ordType
  form.ordType = 'market'
  form.side = side
  if (!(Number(form.sz) > 0)) {
    const auto = calcPctSz(100)
    if (!(auto > 0)) {
      form.ordType = prevType
      message.warning('可用余额不足或低于最小下单量，无法自动计算数量')
      return
    }
    form.pct = 100
    form.sz = Number(auto.toFixed(8))
  }
  try {
    await submitOrder()
  } finally {
    form.ordType = prevType
  }
}

// ===== 数据加载 =====
async function loadOverview() {
  overviewLoading.value = true
  try {
    // 按面板环境取各自账户的品种表：模拟盘=demo 品种表（仅主流币），实盘=实盘全量品种表
    const res = await GetOKXTradingOverviewEnv(props.simulated)
    const map: Record<string, any> = {}
    for (const it of res.instruments || []) map[it.instId] = it
    instMap.value = map
    const tmap: Record<string, any> = {}
    for (const t of res.tickers || []) tmap[t.instId] = t
    tickerMap.value = tmap
    buildOptions()
    applyDefaultInst()
    refreshTicker()
    loadCandles()
  } catch (e) {
    console.error('loadOverview error:', e)
  } finally {
    overviewLoading.value = false
  }
}

async function refreshTicker() {
  if (!selectedInst.value) return
  try {
    curTicker.value = await GetOKXInstTicker(selectedInst.value)
  } catch (e) {
    console.error('refreshTicker error:', e)
  }
}

async function loadWallet() {
  try {
    wallet.value = await GetOKXWalletEnv(props.simulated)
  } catch (e) {
    console.error('loadWallet error:', e)
  }
}

async function loadAccount() {
  try {
    acctCfg.value = await GetOKXAccountConfigVMEnv(props.simulated)
  } catch (e) {
    acctCfg.value = null
  }
}

async function loadPositions() {
  try {
    positions.value = await GetOKXPositionListEnv(props.simulated, '')
    applyDefaultInst()
  } catch (e) {
    console.error('loadPositions error:', e)
  }
  // 止盈止损线视图与持仓同轮刷新：监控口径在后台计算（fixed=保证金收益率、vol=振幅×杠杆），
  // 未开启止盈止损时后端返回空数组，持仓行显示「未开启」。
  try {
    const views = await GetOKXPositionTPSLEnv(props.simulated)
    posTpslMap.value = new Map(views.map((v: any) => [`${v.instId}|${v.posSide}`, v]))
    // 表格行渲染依赖 posTpslMap：map 更新后重建 positions 引用触发 data-table 重渲染，避免行内容滞留上一轮
    positions.value = [...positions.value]
  } catch (e) {
    console.error('loadPositionTPSL error:', e)
  }
}

/** 初始默认品种：有持仓默认选中第一笔持仓的品种，无持仓默认 BTC-USDT-SWAP（不在可交易列表则取列表第一个）。
 * 只在面板初始化（品种与持仓首次加载）时应用一次，后续轮询与下单不会把用户手选的品种顶掉。 */
let defaultInstApplied = false
function applyDefaultInst() {
  if (defaultInstApplied) return
  if (!Object.keys(instMap.value).length) return
  defaultInstApplied = true
  const posInst = positions.value.find((p: any) => instMap.value[p.instId])?.instId
  if (posInst) {
    if (posInst !== selectedInst.value) onInstChange(posInst)
    return
  }
  if (instMap.value['BTC-USDT-SWAP']) {
    if (selectedInst.value !== 'BTC-USDT-SWAP') onInstChange('BTC-USDT-SWAP')
  } else if (!instMap.value[selectedInst.value]) {
    const first = firstOptionValue()
    if (first) selectedInst.value = first.value
  }
}

async function loadOrders() {
  try {
    openOrders.value = await GetOKXOpenOrdersEnv(props.simulated)
    historyOrders.value = await GetOKXHistoryOrdersEnv(props.simulated)
  } catch (e) {
    console.error('loadOrders error:', e)
  }
}

// ===== 已实现盈亏统计（fills-history 的 fillPnl 按订单聚合；只统计合约，现货无已实现盈亏） =====
const fills = ref<any[]>([])

async function loadFills() {
  try {
    fills.value = await GetOKXFillsHistoryEnv(props.simulated, 'SWAP', '', 300)
  } catch (e) {
    console.error('loadFills error:', e)
  }
}

/** 订单号 → 聚合结果：净盈亏（fillPnl + fillFee，费用为负）、成仓名义价值 */
const ordPnlMap = computed(() => {
  const m = new Map<string, { pnl: number; notional: number }>()
  for (const f of fills.value) {
    const ordId = String(f.ordId || '')
    if (!ordId) continue
    const e = m.get(ordId) || { pnl: 0, notional: 0 }
    const px = Number(f.fillPx) || 0
    const sz = Number(f.fillSz) || 0
    const inst = instMap.value[String(f.instId || '')]
    const mult = inst?.instType === 'SWAP' ? (Number(inst.ctVal) || 1) : 1
    e.pnl += (Number(f.fillPnl) || 0) + (Number(f.fillFee) || 0)
    e.notional += px * sz * mult
    m.set(ordId, e)
  }
  return m
})

/** 订单维度已实现盈亏：优先用 fills-history 聚合（含逐笔手续费）；超出其条数上限时
 * 回退订单历史自带的 pnl + fee（orders-history 的 pnl 仅平仓订单有值，开仓订单为 0） */
function orderPnlOf(o: any): { pnl: number; notional: number } | null {
  const e = ordPnlMap.value.get(String(o.ordId))
  if (e && e.notional > 0) return e
  const pnl = Number(o.pnl) || 0
  if (pnl === 0) return null
  const px = Number(o.avgPx) || 0
  const sz = Number(o.accFillSz) || Number(o.sz) || 0
  const inst = instMap.value[String(o.instId || '')]
  const mult = inst?.instType === 'SWAP' ? (Number(inst.ctVal) || 1) : 1
  const notional = px * sz * mult
  if (notional <= 0) return null
  return { pnl: pnl + (Number(o.fee) || 0), notional }
}

/** 各合约当前杠杆倍数（来自持仓表 lever 字段）：仅作订单历史缺 lever 时的回退 */
const leverMap = computed(() => {
  const m: Record<string, number> = {}
  for (const p of positions.value) {
    const lever = Number(p.lever)
    if (p.instId && Number.isFinite(lever) && lever > 0) {
      m[p.instId] = Math.max(m[p.instId] || 0, lever)
    }
  }
  return m
})

/** 订单实际杠杆：优先订单历史返回的 lever（下单时点杠杆），缺失时回退当前持仓设置，再回退 1 倍 */
function orderLever(o: any): number {
  const l = Number(o.lever)
  if (Number.isFinite(l) && l > 0) return l
  return leverMap.value[o.instId] || 1
}

/** 整体统计：只统计有盈亏明细的已成交订单（名义价值 > 0），与历史委托列表对齐；
 * 盈亏含手续费，收益率按保证金口径折算杠杆（净盈亏 / (名义/杠杆)） */
const tradeStats = computed(() => {
  let pnl = 0, margin = 0, wins = 0, losses = 0, rateSum = 0, n = 0
  for (const o of historyOrders.value) {
    const e = orderPnlOf(o)
    if (!e) continue
    const m = e.notional / orderLever(o) // 名义价值折算保证金（杠杆放大收益率）
    n++
    pnl += e.pnl
    margin += m
    if (e.pnl > 0) wins++
    else if (e.pnl < 0) losses++
    rateSum += e.pnl / m
  }
  return {
    n, pnl, wins, losses,
    winRate: wins + losses > 0 ? wins / (wins + losses) : 0,
    totalRate: margin > 0 ? pnl / margin : 0,
    avgRate: n > 0 ? rateSum / n : 0,
  }
})

/** 盈亏着色：涨红跌绿，与面板方向列一致 */
function pnlColor(v: number) {
  return pnlColorBy(v, upColor.value, downColor.value)
}

function refreshAll() {
  loadWallet()
  loadPositions()
  loadOrders()
  loadFills()
}

// ===== 交易动作 =====
function validateForm(): string {
  if (!curInst.value) return '请选择合约'
  if (form.ordType === 'limit' && !(Number(form.px) > 0)) return '请输入委托价格'
  const sz = Number(form.sz)
  if (!Number.isFinite(sz) || sz <= 0) return '请输入下单数量（张）'
  if (sz < minSz.value) return `低于最小下单量 ${minSz.value} 张`
  if (form.useTpSl && form.tpPx === '' && form.slPx === '') return '已勾选止盈止损，请至少填写一项'
  return ''
}

async function submitOrder() {
  const err = validateForm()
  if (err) {
    message.warning(err)
    return
  }
  submitting.value = true
  try {
    const req: any = {
      instId: selectedInst.value,
      tdMode: curInst.value?.instType === 'SPOT' ? 'cash' : 'cross',
      side: form.side,
      ordType: form.ordType,
      sz: String(Number(form.sz)),
    }
    if (form.ordType === 'limit') req.px = String(Number(form.px))
    // 双向持仓合约账户需显式 posSide；单向持仓与现货不传
    if (acctCfg.value?.posMode === 'long_short_mode' && curInst.value?.instType !== 'SPOT') {
      req.posSide = form.side === 'buy' ? 'long' : 'short'
    }
    if (form.useTpSl) {
      const algo: any = { slOrdPx: '-1', tpOrdPx: '-1' }
      if (form.tpPx !== '') algo.tpTriggerPx = String(Number(form.tpPx))
      if (form.slPx !== '') algo.slTriggerPx = String(Number(form.slPx))
      req.attachAlgoOrds = [algo]
    }
    const res = await SubmitOKXOrderEnv(props.simulated, req)
    if (res?.sCode === '0' && res?.ordId) {
      message.success(`下单成功 · 订单号 ${res.ordId}`)
      form.pct = 0
      refreshAll()
    } else {
      message.error(`下单失败：${res?.sMsg || '未知错误'}`)
    }
  } catch (e: any) {
    message.error(`下单失败：${e?.message || e}`)
  } finally {
    submitting.value = false
  }
}

async function closePosition(row: any) {
  try {
    const res = await CloseOKXPositionEnv(props.simulated, row.instId, row.posSide, row.pos)
    if (res?.sCode === '0' && res?.ordId) {
      message.success(`平仓单已提交 · ${row.instId} 订单号 ${res.ordId}`)
    } else {
      message.error(`平仓失败：${res?.sMsg || '未知错误'}`)
    }
    refreshAll()
  } catch (e: any) {
    message.error(`平仓失败：${e?.message || e}`)
  }
}

async function cancelOrder(row: any) {
  try {
    const res = await RevokeOKXOrderEnv(props.simulated, row.instId, row.ordId)
    if (res?.sCode === '0') {
      message.success(`已撤销 ${row.instId} 委托 ${row.ordId}`)
    } else {
      message.error(`撤单失败：${res?.sMsg || '未知错误'}`)
    }
    loadOrders()
  } catch (e: any) {
    message.error(`撤单失败：${e?.message || e}`)
  }
}

const narrow = ref(false)
function updateNarrowLayout() {
  narrow.value = window.innerWidth < 900
}

// ===== K 线区与订单区高度分割：手柄拖动调节（25%~80%），按面板环境持久化 =====
const rightAreaRef = ref<HTMLElement | null>(null)
const SPLIT_KEY_PREFIX = 'okxPanelSplitPct:'
const splitEnv = computed(() => (props.simulated ? 'sim' : 'live'))
const splitPct = ref(clampSplitPct(Number(localStorage.getItem(SPLIT_KEY_PREFIX + splitEnv.value)) || 70))
let splitDragging = false

function clampSplitPct(v: number): number {
  if (!Number.isFinite(v)) return 70
  return Math.min(80, Math.max(25, v))
}

function onSplitDown(e: MouseEvent) {
  const area = rightAreaRef.value
  if (!area) return
  splitDragging = true
  document.body.style.userSelect = 'none'
  const rect = area.getBoundingClientRect() // 拖动期间右区总高不变，捕获一次即可
  const move = (ev: MouseEvent) => {
    if (!splitDragging) return
    const pct = ((ev.clientY - rect.top) / rect.height) * 100
    splitPct.value = clampSplitPct(Math.round(pct * 10) / 10)
  }
  const up = () => {
    splitDragging = false
    document.body.style.userSelect = ''
    try { localStorage.setItem(SPLIT_KEY_PREFIX + splitEnv.value, String(splitPct.value)) } catch {}
    window.removeEventListener('mousemove', move)
    window.removeEventListener('mouseup', up)
  }
  window.addEventListener('mousemove', move)
  window.addEventListener('mouseup', up)
  e.preventDefault()
}

// ===== 订单列表分页：默认 10 条，滚动到底部加载更多 =====
const ORDER_PAGE_SIZE = 10
const openVisible = ref(ORDER_PAGE_SIZE)
const histVisible = ref(ORDER_PAGE_SIZE)
const openShown = computed(() => openOrders.value.slice(0, openVisible.value))
const histShown = computed(() => historyOrders.value.slice(0, histVisible.value))

function onOrdersScroll(which: 'open' | 'history', e: Event) {
  const el = e.target as HTMLElement
  if (!el) return
  if (el.scrollTop + el.clientHeight < el.scrollHeight - 8) return
  const total = which === 'open' ? openOrders.value.length : historyOrders.value.length
  const cur = which === 'open' ? openVisible.value : histVisible.value
  if (cur < total) {
    if (which === 'open') openVisible.value = Math.min(cur + ORDER_PAGE_SIZE, total)
    else histVisible.value = Math.min(cur + ORDER_PAGE_SIZE, total)
  }
}

function shownHint(which: 'open' | 'history'): string {
  const total = which === 'open' ? openOrders.value.length : historyOrders.value.length
  const cur = which === 'open' ? openShown.value.length : histShown.value.length
  if (!total) return ''
  return cur < total ? `已显示 ${cur}/${total} 条 · 下拉到底加载更多` : `已全部加载 ${total} 条`
}

function rowProps(r: any) {
  return {
    style: 'cursor: pointer;',
    title: '点击切换 K 线到该合约',
    onClick: () => {
      if (r.instId && r.instId !== selectedInst.value) onInstChange(r.instId)
    },
  }
}

// ===== 涨跌颜色习惯：红涨绿跌（A股，默认）/ 绿涨红跌（国际） =====
// 全局记忆（localStorage），模拟盘/实盘两个面板实例通过 window 事件同步切换。
const COLOR_STORAGE_KEY = 'okx-up-color'
const COLORChangeEvent = 'okx-up-color-change'
const upColorMode = ref(localStorage.getItem(COLOR_STORAGE_KEY) !== 'intl') // true=红涨绿跌（A股）
const upColor = computed(() => (upColorMode.value ? '#d03050' : '#18a058'))
const downColor = computed(() => (upColorMode.value ? '#18a058' : '#d03050'))
const upVolColor = computed(() => (upColorMode.value ? 'rgba(208,48,80,0.45)' : 'rgba(24,160,88,0.45)'))
const downVolColor = computed(() => (upColorMode.value ? 'rgba(24,160,88,0.45)' : 'rgba(208,48,80,0.45)'))

/** 颜色习惯切换后重绘所有着色元素：K 线蜡烛/成交量、买卖点标注、止盈止损线、持仓表 */
function toggleColorMode() {
  upColorMode.value = !upColorMode.value
  localStorage.setItem(COLOR_STORAGE_KEY, upColorMode.value ? 'cn' : 'intl')
  applyColorMode()
  window.dispatchEvent(new CustomEvent(COLORChangeEvent))
}

function syncColorMode() {
  const v = localStorage.getItem(COLOR_STORAGE_KEY) !== 'intl'
  if (v !== upColorMode.value) {
    upColorMode.value = v
    applyColorMode()
  }
}

const chartRef = ref<HTMLElement | null>(null)
okxChartApi = useOkxPanelChart({
  chartRef,
  selectedInst,
  tickSz,
  lastPrice,
  posTpslMap,
  upColor,
  downColor,
  upVolColor,
  downVolColor,
  getDarkTheme: () => props.darkTheme,
  getMonKlt: () => mon.value.state.klt,
})
const {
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
  destroyChart,
} = okxChartApi
const applyChartColorMode = okxChartApi.applyColorMode


const posColumns = createOkxPosColumns({
  upColorMode,
  upColor,
  downColor,
  posTpslMap,
  closePosition,
})
const openOrderColumns = createOkxOpenOrderColumns({
  upColor,
  downColor,
  orderPnlOf,
  orderLever,
  cancelOrder,
})
const historyOrderColumns = createOkxHistoryOrderColumns({
  upColor,
  downColor,
  orderPnlOf,
  orderLever,
})

function applyColorMode() {
  applyChartColorMode()
  positions.value = [...positions.value]
}

// ===== OKX WebSocket 实时行情（tickers + 当前周期 candle）与私有交易频道（账户/持仓/订单） =====
// 仅页签激活时订阅，REST 轮询继续兜底对账
let offOKXMarketPush: (() => void) | null = null
let offOKXPrivatePush: (() => void) | null = null
let wsTickerKey = ''
let wsCandleKey = ''
let wsPrivateOn = false
let privateRefreshTimer: any = null

function syncOKXWS() {
  // 私有交易频道：账户/持仓/订单变动即时通知（只有激活页签订阅，模拟盘/实盘各自独立连接）
  const wantPrivate = !!props.active
  if (wantPrivate !== wsPrivateOn) {
    wsPrivateOn = wantPrivate
    if (wantPrivate) subscribeOKXPrivate(!!props.simulated)
    else unsubscribeOKXPrivate(!!props.simulated)
  }
  const active = props.active && !!selectedInst.value
  const tickerKey = active ? `tickers|${selectedInst.value}` : ''
  if (tickerKey !== wsTickerKey) {
    if (wsTickerKey) {
      const [ch, id] = wsTickerKey.split('|')
      unsubscribeOKXMarket(ch, id)
    }
    wsTickerKey = tickerKey
    if (tickerKey) {
      const [ch, id] = tickerKey.split('|')
      subscribeOKXMarket(ch, id)
    }
  }
  // OKX 无 8H 频道（8H 由 4H 聚合）：不订阅 candle8H，8H 周期靠面板轮询刷新
  const candleKey = active && klineBar.value && klineBar.value !== '8H' ? `candle${klineBar.value}|${selectedInst.value}` : ''
  if (candleKey !== wsCandleKey) {
    if (wsCandleKey) {
      const [ch, id] = wsCandleKey.split('|')
      unsubscribeOKXMarket(ch, id)
    }
    wsCandleKey = candleKey
    if (candleKey) {
      const [ch, id] = candleKey.split('|')
      subscribeOKXMarket(ch, id)
    }
  }
}

function stopOKXWS() {
  if (privateRefreshTimer) {
    clearTimeout(privateRefreshTimer)
    privateRefreshTimer = null
  }
  if (wsPrivateOn) {
    wsPrivateOn = false
    unsubscribeOKXPrivate(!!props.simulated)
  }
  if (wsTickerKey) {
    const [ch, id] = wsTickerKey.split('|')
    wsTickerKey = ''
    unsubscribeOKXMarket(ch, id)
  }
  if (wsCandleKey) {
    const [ch, id] = wsCandleKey.split('|')
    wsCandleKey = ''
    unsubscribeOKXMarket(ch, id)
  }
}

function handleOKXMarketPush(msg: any) {
  if (!msg || !props.active) return
  if (msg.ticker && msg.channel === 'tickers') {
    if (msg.instId !== selectedInst.value) return
    curTicker.value = msg.ticker
    return
  }
  if (msg.candle && msg.channel === `candle${klineBar.value}`) {
    if (msg.instId !== selectedInst.value) return
    applyOKXCandlePush(msg.candle)
  }
}

/** 私有频道（account/positions/orders）变动：250ms 防抖后刷新账户/持仓/委托，替代等 15 秒轮询 */
function handleOKXPrivatePush(msg: any) {
  if (!msg || !props.active) return
  const env = props.simulated ? 'sim' : 'live'
  if (msg.env !== env) return
  if (privateRefreshTimer) clearTimeout(privateRefreshTimer)
  privateRefreshTimer = setTimeout(() => {
    privateRefreshTimer = null
    if (props.active) refreshAll()
  }, 250)
}

// 页签激活/品种/周期变化时同步订阅（未激活页签不占连接）
watch(() => [props.active, selectedInst.value, klineBar.value], syncOKXWS, { immediate: true })

// 生命周期
// ===== 轮询定时器：页签非激活时暂停，激活时恢复，避免模拟盘/实盘两个面板实例同时轮询翻倍请求 =====
/** 数据刷新基准间隔（秒）：行情=基准，账户/持仓/委托=基准×3，K线=基准×6；默认 5s 对应原固定 5/15/30s */
const REFRESH_BASE_OPTIONS = [1, 3, 5, 10, 15, 30, 60].map((s) => ({ label: `${s}秒`, value: s }))
const refreshBase = ref(5)
try {
  const saved = Number(localStorage.getItem(`okx-panel-refresh-base-${props.simulated ? 'sim' : 'live'}`))
  if (REFRESH_BASE_OPTIONS.some((o) => o.value === saved)) refreshBase.value = saved
} catch { /* 脏数据忽略 */ }
function onRefreshBaseChange(v: number) {
  refreshBase.value = v
  try {
    localStorage.setItem(`okx-panel-refresh-base-${props.simulated ? 'sim' : 'live'}`, String(v))
  } catch { /* 存储失败忽略 */ }
  // 重启定时器让新间隔立即生效；页签非激活时本来就没有定时器在跑
  stopTimers()
  if (props.active) startTimers()
}

function startTimers() {
  if (tickerTimer || dataTimer || chartTimer) return // 已在运行，避免重复叠加
  const base = refreshBase.value * 1000
  tickerTimer = setInterval(refreshTicker, base)
  dataTimer = setInterval(refreshAll, base * 3)
  chartTimer = setInterval(loadCandles, base * 6)
}

function stopTimers() {
  if (tickerTimer) { clearInterval(tickerTimer); tickerTimer = null }
  if (dataTimer) { clearInterval(dataTimer); dataTimer = null }
  if (chartTimer) { clearInterval(chartTimer); chartTimer = null }
}

watch(() => props.active, (v) => {
  if (v) {
    startTimers()
    // 每次切回本面板都重拉设置页开关：用户可能刚在设置页开了「自动调池」总闸，
    // 不刷新会让「总闸未开」红字残留、趋势跟随开启被误拒
    loadAutoTradeMeta()
  } else {
    stopTimers()
  }
})

onMounted(() => {
  loadOverview()
  loadAccount()
  refreshAll()
  loadAutoTradeMeta()
  // 另一环境面板切换涨跌色习惯时同步本面板
  window.addEventListener(COLORChangeEvent, syncColorMode)
  // OKX WebSocket 行情推送监听（tickers + K线）
  offOKXMarketPush = onOKXMarketPush(handleOKXMarketPush)
  // OKX 私有交易频道推送监听（账户/持仓/订单变动）
  offOKXPrivatePush = onOKXPrivatePush(handleOKXPrivatePush)
  if (props.active) startTimers()
  nextTick(() => {
    initChart()
    updateNarrowLayout()
    window.addEventListener('resize', updateNarrowLayout)
  })
})

onBeforeUnmount(() => {
  window.removeEventListener(COLORChangeEvent, syncColorMode)
  if (offOKXMarketPush) {
    offOKXMarketPush()
    offOKXMarketPush = null
  }
  if (offOKXPrivatePush) {
    offOKXPrivatePush()
    offOKXPrivatePush = null
  }
  stopOKXWS()
  if (tickerTimer) clearInterval(tickerTimer)
  if (dataTimer) clearInterval(dataTimer)
  if (chartTimer) clearInterval(chartTimer)
  window.removeEventListener('resize', updateNarrowLayout)
  destroyChart()
})
</script>

<template>
  <div class="okx-trade-panel" :class="{ dark: props.darkTheme, 'color-intl': !upColorMode }">
    <n-spin :show="overviewLoading">
      <div class="trade-layout">
        <!-- 左侧下单区 -->
        <div class="order-card">
          <div class="row">
            <n-select
              :value="selectedInst"
              :options="instOptions"
              filterable
              size="small"
              placeholder="搜索合约，如 BTC"
              :render-label="(option: any) => option.label"
              :filter="filterOptions"
              @update:value="onInstChange"
            />
          </div>

          <div class="ticker-line">
            <n-popover v-model:show="quickMenuShow" trigger="click" placement="bottom-start" :show-arrow="false">
              <template #trigger>
                <span class="last last-clickable" :class="chg24h >= 0 ? 'up' : 'down'" title="点击：市价买入 / 市价卖出 / 填入最新价">{{ fmtPx(curTicker?.last) }}</span>
              </template>
              <div class="quick-trade">
                <button type="button" class="qt-btn" :style="{ color: upColor, borderColor: upColor }" @click="quickMarketOrder('buy')">市价买入</button>
                <button type="button" class="qt-btn" :style="{ color: downColor, borderColor: downColor }" @click="quickMarketOrder('sell')">市价卖出</button>
                <button type="button" class="qt-btn" @click="fillLatestPrice">填入限价</button>
              </div>
            </n-popover>
            <span class="chg" :class="chg24h >= 0 ? 'up' : 'down'">{{ chg24h >= 0 ? '+' : '' }}{{ chg24h.toFixed(2) }}%</span>
          </div>
          <div class="ticker-sub">
            <span>24h高 {{ fmtPx(curTicker?.high24h) }}</span>
            <span>24h低 {{ fmtPx(curTicker?.low24h) }}</span>
            <span>成交额 {{ fmtNum(Number(curTicker?.volCcy24h || 0) / 1e6, 1) }}M</span>
          </div>

          <div class="avail-line">
            <!-- 现货额外展示基础币可用余额（卖出用） -->
            <span>可用</span>
            <b>{{ fmtNum(availUSDT, 2) }}</b>
            <span>USDT</span>
            <template v-if="isSpot">
              <span>· {{ baseCcy }} <b>{{ fmtNum(availBase, 8) }}</b></span>
            </template>
            <span>· 总权益 ${{ fmtNum(totalEq, 2) }}</span>
          </div>

          <div class="side-btns">
            <button class="side-btn buy" :class="{ active: form.side === 'buy' }" @click="form.side = 'buy'">{{ isSpot ? '买入' : '买入(做多)' }}</button>
            <button class="side-btn sell" :class="{ active: form.side === 'sell' }" @click="form.side = 'sell'">{{ isSpot ? '卖出' : '卖出(做空)' }}</button>
          </div>

          <div class="type-tabs">
            <span :class="{ active: form.ordType === 'limit' }" @click="onOrdTypeChange('limit')">限价</span>
            <span :class="{ active: form.ordType === 'market' }" @click="onOrdTypeChange('market')">市价</span>
            <n-tag size="tiny" :bordered="false" style="margin-left: auto;">{{ isSpot ? '现货' : '全仓' }}</n-tag>
          </div>

          <div class="field">
            <span class="label">价格 (USDT)</span>
            <n-input-number
              v-model:value="form.px"
              size="small"
              :disabled="form.ordType === 'market'"
              :placeholder="form.ordType === 'market' ? '以市价成交' : '委托价格'"
              :step="tickSz"
              :min="0"
              :button-placement="`both`"
              style="width: 100%;"
            >
              <template #suffix>
                <n-button text size="tiny" @click.stop="fillLatestPrice" @mousedown.stop>最新</n-button>
              </template>
            </n-input-number>
          </div>

          <div v-if="!isSpot" class="field">
            <span class="label">杠杆</span>
            <n-select
              v-model:value="form.lever"
              size="small"
              :options="leverOptions"
              placeholder="账户默认"
              @update:value="onLeverChange"
            />
          </div>

          <div class="field">
            <span class="label">数量 ({{ szUnit }})</span>
            <n-input-number
              v-model:value="form.sz"
              size="small"
              :step="lotStep"
              :min="0"
              :placeholder="szPlaceholder"
              style="width: 100%;"
              @update:value="onSzManualInput"
            />
          </div>

          <div class="pct-quick">
            <button v-for="q in pctQuick" :key="q.v" class="pct-btn" :class="{ active: form.pct === q.v }"
                    type="button" @click="onPctChange(q.v)">{{ q.label }}</button>
          </div>
          <n-slider v-model:value="form.pct" :step="1" :format-tooltip="(v: number) => `${v}%`" :marks="{ 0: '0%', 25: '25%', 50: '50%', 75: '75%', 100: '100%' }" @update:value="onPctChange"/>

          <div class="est-line">
            <span>预估价值 <b>{{ fmtNum(estValue, 2) }}</b> USDT</span>
            <span>约保证金 <b>{{ fmtNum(estMargin, 2) }}</b> USDT</span>
          </div>

          <div class="tpsl">
            <n-checkbox v-model:checked="form.useTpSl" size="small">止盈止损</n-checkbox>
            <div v-if="form.useTpSl" class="tpsl-fields">
              <n-input-number v-model:value="form.tpPx" size="tiny" :min="0" placeholder="止盈触发价" style="width: 100%;"/>
              <n-input-number v-model:value="form.slPx" size="tiny" :min="0" placeholder="止损触发价" style="width: 100%;"/>
            </div>
          </div>

          <button class="submit-btn" :class="form.side" :disabled="submitting" @click="submitOrder">
            {{ submitting ? '提交中…' : isSpot ? (form.side === 'buy' ? '买入' : '卖出') : (form.side === 'buy' ? '买入(做多)' : '卖出(做空)') }}
          </button>
          <div v-if="!props.simulated" class="live-warn">实盘环境：下单/平仓将使用真实资金，请谨慎操作</div>

          <!-- 自动交易监控池：直接绑定与本面板环境一致的实例（模拟盘面板→模拟盘池，实盘面板→实盘池） -->
          <div class="auto-mon">
            <div class="auto-mon-head">
              <span class="label">自动交易监控池</span>
              <n-tag size="tiny" :bordered="false" :type="props.simulated ? 'info' : 'error'">
                {{ props.simulated ? '模拟盘池' : '实盘池' }}
              </n-tag>
              <n-switch
                size="small"
                :value="mon.state.enabled"
                @update:value="onToggleMonitor"
              />
            </div>
            <div class="auto-mon-sub">
              <span>{{ mon.state.pool.length }}/{{ SIGNAL_POOL_LIMIT }} 只</span>
              <n-tag v-if="props.simulated" size="tiny" :bordered="false" :type="autoTradeOn ? 'success' : 'default'">
                模拟盘自动下单 {{ autoTradeOn ? '启用' : '暂停' }}
              </n-tag>
              <n-tag v-else size="tiny" :bordered="false" :type="autoTradeLiveOn ? 'error' : 'default'">
                实盘自动下单 {{ autoTradeLiveOn ? '启用' : '暂停' }}
              </n-tag>
              <n-button
                v-if="mon.state.pool.length"
                size="tiny"
                quaternary
                :title="props.simulated ? '清空模拟盘监控池（不动真实资金）' : '清空实盘监控池（仅停止实盘信号监控）'"
                @click="mon.clearPool()"
              >清空</n-button>
            </div>
            <n-button size="tiny" dashed block :disabled="!selectedInst" @click="addCurrentInstToPool">
              + 添加当前合约{{ selectedInst ? `（${selectedInst}）` : '' }}
            </n-button>
            <!-- 趋势跟随：引擎定时全市场扫描，≥门槛路入池；跌破出池线时无持仓移除、有持仓暂留池中（由买卖点自动交易平仓后再移除）；与上方手动「趋势扫描」同判定同数据源 -->
            <div class="auto-trend">
              <div class="auto-trend-head">
                <span class="label">趋势跟随</span>
                <span v-if="mon.state.autoTrend.enabled && !(props.simulated ? autoPoolOn : autoPoolLiveOn)" class="at-gate">总闸未开（设置页）</span>
                <span v-if="mon.state.autoTrend.running" class="at-running">扫描中…</span>
                <n-switch size="small" :value="mon.state.autoTrend.enabled" @update:value="onToggleAutoTrend"/>
              </div>
              <template v-if="mon.state.autoTrend.enabled">
                <div class="at-opts">
                  <label>周期<n-select size="tiny" style="width: 70px" :value="mon.state.autoTrend.bar" :options="autoTrendBarOptions" @update:value="(v: string) => mon.setAutoTrend({ bar: v })"/></label>
                  <label>入池<n-select size="tiny" style="width: 76px" :value="mon.state.autoTrend.minScore" :options="autoTrendInOptions" @update:value="(v: number) => mon.setAutoTrend({ minScore: v })"/></label>
                  <label>出池<n-select size="tiny" style="width: 76px" :value="mon.state.autoTrend.exitScore" :options="autoTrendExitOptions" @update:value="(v: number) => mon.setAutoTrend({ exitScore: v })"/></label>
                  <label>间隔<n-select size="tiny" style="width: 84px" :value="mon.state.autoTrend.intervalMin" :options="autoTrendIntervalOptions" @update:value="(v: number) => mon.setAutoTrend({ intervalMin: v })"/></label>
                </div>
                <div class="at-status">
                  {{ mon.state.autoTrend.lastRunAt
                    ? `上次 ${autoTrendTime(mon.state.autoTrend.lastRunAt)} · ${mon.state.autoTrend.lastMsg}`
                    : '开启后等待下轮节拍扫描（池空也会自动入池）' }}
                </div>
              </template>
            </div>
            <div v-if="mon.state.pool.length" class="auto-mon-list">
              <div
                v-for="e in mon.state.pool"
                :key="e.code"
                class="auto-mon-row"
                :title="`${e.code} · 点击切换 K 线`"
                @click="onPoolRowClick(e)"
              >
                <span class="name">{{ e.name || poolInstId(e.code) }}</span>
                <n-button
                  size="tiny"
                  quaternary
                  circle
                  class="rm"
                  title="移出监控池"
                  @click.stop="mon.removePoolEntry(e.code)"
                >✕</n-button>
              </div>
            </div>
            <div v-else class="auto-mon-empty">
              {{ props.simulated
                ? '模拟盘池为空：池内合约的买卖点信号只在模拟盘自动下单，不动真实资金'
                : '实盘池为空：池内合约的买卖点信号将用真实资金在实盘自动下单，请谨慎' }}
            </div>
            <div class="auto-mon-foot">
              <span>监控周期</span>
              <n-select
                v-model:value="mon.state.klt"
                :options="monKltOptions"
                size="tiny"
                style="flex: 1;"
                @update:value="mon.persist()"
              />
            </div>
            <div class="auto-mon-foot">
              <span>灵敏度</span>
              <n-select
                v-model:value="mon.state.minScore"
                :options="monScoreOptions"
                size="tiny"
                style="flex: 1;"
                @update:value="mon.persist()"
              />
            </div>
            <div class="auto-mon-hint">
              {{ props.simulated
                ? (autoTradeOn
                    ? '模拟盘池已启用：池内合约的买卖点信号在模拟盘自动市价下单，不动真实资金'
                    : '当前为模拟盘池，但设置页「模拟盘自动下单」未开启，信号不会实际下单')
                : (autoTradeLiveOn
                    ? '实盘池已启用：池内合约的买卖点信号将用真实资金自动市价下单，请谨慎！'
                    : '当前为实盘池，但设置页「实盘自动下单」未开启，信号不会实际下单') }}
            </div>
          </div>
        </div>

        <!-- 右侧行情与持仓 -->
        <div class="right-area" ref="rightAreaRef">
          <div class="account-bar">
            <span>账户总权益 <b>${{ fmtNum(totalEq, 2) }}</b></span>
            <span>可用 USDT <b>{{ fmtNum(availUSDT, 2) }}</b></span>
            <n-tag v-if="!props.simulated" size="small" type="error" :bordered="false">实盘 · 真实资金</n-tag>
            <n-tag v-else size="small" type="info" :bordered="false">模拟盘</n-tag>
            <span class="refresh-ctrl" title="数据刷新基准间隔：行情=所选间隔，账户/持仓/委托=3倍，K线=6倍；仅对本面板生效并独立记忆">
              刷新
              <n-select
                v-model:value="refreshBase"
                :options="REFRESH_BASE_OPTIONS"
                size="tiny"
                style="width: 74px;"
                @update:value="onRefreshBaseChange"
              />
            </span>
            <n-button
              size="tiny"
              quaternary
              :title="upColorMode ? '当前：红涨绿跌（A股习惯），点击切换为绿涨红跌（国际习惯）；模拟盘/实盘面板共用，重启后保留' : '当前：绿涨红跌（国际习惯），点击切换为红涨绿跌（A股习惯）；模拟盘/实盘面板共用，重启后保留'"
              @click="toggleColorMode"
            >{{ upColorMode ? '红涨绿跌' : '绿涨红跌' }}</n-button>
            <n-button size="tiny" quaternary @click="refreshAll">刷新</n-button>
          </div>

          <!-- 已实现盈亏统计（合约成交，按订单聚合） -->
          <div class="trade-stats">
            <span>已实现盈亏
              <b :style="{ color: pnlColor(tradeStats.pnl) }">
                {{ tradeStats.pnl >= 0 ? '+' : '' }}{{ tradeStats.pnl.toFixed(4) }} USDT
              </b>
            </span>
            <span>总收益率
              <b :style="{ color: pnlColor(tradeStats.totalRate * 100) }">
                {{ tradeStats.totalRate >= 0 ? '+' : '' }}{{ (tradeStats.totalRate * 100).toFixed(2) }}%
              </b>
            </span>
            <span>平均收益率
              <b :style="{ color: pnlColor(tradeStats.avgRate * 100) }">
                {{ tradeStats.avgRate >= 0 ? '+' : '' }}{{ (tradeStats.avgRate * 100).toFixed(2) }}%
              </b>
            </span>
            <span>胜率
              <b>{{ (tradeStats.winRate * 100).toFixed(1) }}%</b>
              <i class="wl">{{ tradeStats.wins }}胜 / {{ tradeStats.losses }}负</i>
            </span>
            <span>成交 <b>{{ tradeStats.n }}</b> 笔</span>
            <i class="hint">收益率按保证金口径折算杠杆：净盈亏 / (名义价值/杠杆)，杠杆取订单历史实际杠杆（缺失时回退当前持仓设置）</i>
          </div>

          <div class="kline-block" :style="narrow ? {} : { flexBasis: splitPct + '%' }">
            <div class="kline-toolbar">
              <!-- 当前品种 + 最新价 + 24h 涨跌幅（随行情轮询刷新） -->
              <div class="kline-symbol">
                <span class="sym-name">{{ curInst?.instId || selectedInst }}</span>
                <n-popover v-if="lastPrice" v-model:show="quickMenuKlineShow" trigger="click" placement="bottom-start" :show-arrow="false">
                  <template #trigger>
                    <span class="sym-last sym-last-clickable" :style="{ color: chg24h >= 0 ? upColor : downColor }" title="点击：市价买入 / 市价卖出 / 填入最新价">
                      {{ fmtNum(lastPrice, tickSz ? Math.max(0, Math.min(6, Math.round(-Math.log10(tickSz)))) : 4) }}
                    </span>
                  </template>
                  <div class="quick-trade">
                    <button type="button" class="qt-btn" :style="{ color: upColor, borderColor: upColor }" @click="quickMarketOrder('buy')">市价买入</button>
                    <button type="button" class="qt-btn" :style="{ color: downColor, borderColor: downColor }" @click="quickMarketOrder('sell')">市价卖出</button>
                    <button type="button" class="qt-btn" @click="fillLatestPrice">填入限价</button>
                  </div>
                </n-popover>
                <span v-if="curTicker?.last" class="sym-chg" :style="{ color: chg24h >= 0 ? upColor : downColor }">
                  {{ chg24h >= 0 ? '+' : '' }}{{ chg24h.toFixed(2) }}%
                </span>
              </div>
              <div class="bar-levels">
                <button
                  v-for="b in BAR_LEVELS"
                  :key="b"
                  class="bar-btn"
                  :class="{ active: klineBar === b }"
                  @click="onBarChange(b)"
                >{{ b }}</button>
              </div>
              <div class="ind-levels">
                <button class="bar-btn ind-btn ema" :class="{ active: showEMA }" @click="onToggleEMA">EMA</button>
                <button class="bar-btn ind-btn trix" :class="{ active: showTRIX }" @click="onToggleTRIX">TRIX</button>
                <button class="bar-btn ind-btn" @click="trendScanShow = true">趋势扫描</button>
              </div>
              <n-spin v-if="klineLoading" :size="14"/>
            </div>
            <div ref="chartRef" class="kline-chart"></div>
          </div>

          <div v-if="!narrow" class="split-handle" title="拖动调节K线与订单区高度" @mousedown="onSplitDown"><i class="grip"></i></div>

          <n-tabs type="line" size="small" animated default-value="positions" class="trade-tabs">
            <n-tab-pane name="positions" tab="当前持仓">
              <div class="orders-scroll">
                <n-empty v-if="!positions.length" size="small" description="暂无持仓"/>
                <n-data-table
                  v-else
                  :columns="posColumns"
                  :data="positions"
                  :row-key="(r: any) => r.instId + r.posSide"
                  :row-props="rowProps"
                  size="small"
                  :single-line="false"
                  :scroll-x="950"
                />
              </div>
            </n-tab-pane>
            <n-tab-pane name="orders" tab="当前委托">
              <div class="orders-scroll" @scroll="onOrdersScroll('open', $event)">
                <n-empty v-if="!openShown.length" size="small" description="暂无委托"/>
                <template v-else>
                  <n-data-table
                    :columns="openOrderColumns"
                    :data="openShown"
                    :row-key="(r: any) => r.ordId"
                    :row-props="rowProps"
                    size="small"
                    :single-line="false"
                    :scroll-x="820"
                  />
                  <div class="load-hint">{{ shownHint('open') }}</div>
                </template>
              </div>
            </n-tab-pane>
            <n-tab-pane name="history" tab="历史委托">
              <div class="orders-scroll" @scroll="onOrdersScroll('history', $event)">
                <n-empty v-if="!histShown.length" size="small" description="暂无历史委托"/>
                <template v-else>
                  <n-data-table
                    :columns="historyOrderColumns"
                    :data="histShown"
                    :row-key="(r: any) => r.ordId"
                    :row-props="rowProps"
                    size="small"
                    :single-line="false"
                    :scroll-x="1010"
                  />
                  <div class="load-hint">{{ shownHint('history') }}</div>
                </template>
              </div>
            </n-tab-pane>
          </n-tabs>
        </div>
      </div>
    </n-spin>

    <OkxTrendScanModal
      v-model:show="trendScanShow"
      :up-color="upColor"
      :down-color="downColor"
      :pool="mon.state.pool"
      @pick="onTrendPick"
      @add-pool="addInstToPool"
    />
  </div>
</template>

<style scoped src="./okx/okx-trading-panel.css"></style>
<style src="./okx/okx-trend-scan.css"></style>
