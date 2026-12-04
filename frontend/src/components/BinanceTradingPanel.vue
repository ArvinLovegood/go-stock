<script setup lang="ts">
// 币安（USDT-M 合约）交易面板：改编自 OKX 交易面板的同款模式（双环境 + 页签激活轮询 + 持仓/委托/成交聚合统计）。
// - 左侧下单区：合约选择（可搜索）、买/卖方向、限价/市价、数量（基础币数量，按可用余额百分比换算）、
//   双向持仓账户可选仓位方向、可选止盈止损（随单传触发价，主单成交后由后端自动追加条件单）
// - 右侧：余额明细（总权益 + 币种明细）+ 已实现盈亏统计 + 当前持仓（市价平仓）/ 当前委托（撤单）/ 历史委托
// - 账户/交易接口走 Env 版绑定，显式传入 props.simulated 指定环境，不读取设置页「模拟盘」全局开关：
//   simulated=true 用币安测试网（testnet.binancefuture.com，密钥在测试网单独申请），
//   false 用实盘密钥（真实资金，页面红色警示）。
import { computed, h, nextTick, onBeforeUnmount, onMounted, reactive, ref, watch } from 'vue'
import { createChart, CandlestickSeries, HistogramSeries, LineSeries, ColorType } from 'lightweight-charts'
import { emaFinite } from './kline/calc'
import { priceDecimalsFor } from './kline/format'
import { NButton, NTag, useMessage } from 'naive-ui'
import {
  GetBinanceTradingOverviewEnv,
  GetBinanceCandleListEnv,
  GetBinanceLeverageMapEnv,
  GetBinanceWalletEnv,
  GetBinanceAccountConfigVMEnv,
  GetBinancePositionListEnv,
  GetBinanceOpenOrdersEnv,
  GetBinanceHistoryOrdersEnv,
  GetBinanceFillsHistoryEnv,
  SubmitBinanceOrderEnv,
  RevokeBinanceOrderEnv,
  CloseBinancePositionEnv,
  SetBinanceLeverageEnv,
} from '../../wailsjs/go/main/App'

const props = defineProps({
  darkTheme: { type: Boolean, default: false },
  /** 固定交易环境：true=币安模拟盘（testnet 密钥），false=币安实盘（实盘密钥、真实资金） */
  simulated: { type: Boolean, default: true },
  /** 页签是否激活：非激活时暂停轮询定时器，避免模拟盘/实盘两个面板实例同时轮询翻倍请求 */
  active: { type: Boolean, default: true },
})
const message = useMessage()

// ===== 行情与合约 =====
const specMap = ref<Record<string, any>>({})
const tickerMap = ref<Record<string, any>>({})
const symbolOptions = ref<any[]>([])
const selectedSymbol = ref('BTCUSDT')
const overviewLoading = ref(false)
const overviewLoaded = ref(false)

// 无单合约 ticker 接口：行情随总览轮询刷新，当前合约直接取自 tickerMap
const curTicker = computed(() => tickerMap.value[selectedSymbol.value] || null)

// ===== 账户 =====
const wallet = ref<any>(null)
const acctCfg = ref<any>(null)
const positions = ref<any[]>([])
const openOrders = ref<any[]>([])
const historyOrders = ref<any[]>([])

// ===== 下单表单 =====
const form = reactive({
  side: 'buy' as 'buy' | 'sell',
  ordType: 'limit' as 'limit' | 'market',
  px: '' as string,
  sz: '' as string,
  pct: 0,
  lever: '', // 杠杆：''=账户默认；选择后立即同步到交易所（范围 1~合约 maxLeverage）
  positionSide: 'LONG' as 'LONG' | 'SHORT', // 双向持仓账户的仓位方向（单向账户隐藏该项，后端自动 BOTH）
  useTpSl: false,
  tpPx: '' as string,
  slPx: '' as string,
})
const submitting = ref(false)

// 持仓模式来自账户配置：true=双向持仓（下单表单显示 LONG/SHORT 选择），false=单向持仓（隐藏，后端自动 BOTH）
const dualSide = computed(() => !!acctCfg.value?.dualSidePosition)

// 杠杆选项按当前合约 maxLeverage 动态生成（范围 1~maxLeverage），并按面板环境持久化
const LEVER_STEPS = [1, 2, 3, 5, 10, 20, 25, 50, 75, 100, 125]
const leverOptions = computed(() => {
  const maxLev = Number(curSpec.value?.maxLeverage) || 125
  const opts = [{ label: '账户默认', value: '' }]
  for (const v of LEVER_STEPS) {
    if (v <= maxLev) opts.push({ label: `${v}x`, value: String(v) })
  }
  return opts
})
const LEVER_KEY_PREFIX = 'binancePanelLever:'
const LEVER_ENV = props.simulated ? 'sim' : 'live'
try { form.lever = localStorage.getItem(LEVER_KEY_PREFIX + LEVER_ENV) || '' } catch {}

/** 把所选杠杆同步到交易所（当前合约）；失败抛错由调用方提示 */
async function applyLeverage(symbol: string, lever: string, silent = false) {
  if (!lever || !symbol) return
  try {
    await SetBinanceLeverageEnv(props.simulated, symbol, lever)
    if (!silent) message.success(`已设置 ${symbol} 杠杆 ${lever}x（${props.simulated ? '模拟盘' : '实盘'}）`)
  } catch (e: any) {
    if (silent) {
      message.warning(`杠杆同步失败（${symbol} → ${lever}x）：${e?.message || e}，将以账户当前杠杆下单`)
    } else {
      throw e
    }
  }
}

async function onLeverChange(v: string) {
  try {
    localStorage.setItem(LEVER_KEY_PREFIX + LEVER_ENV, v)
  } catch {}
  if (!v || !selectedSymbol.value) return
  try {
    await applyLeverage(selectedSymbol.value, v)
  } catch (e: any) {
    message.error(`杠杆设置失败：${e?.message || e}，已回退为账户默认`)
    form.lever = ''
  }
  onPctChange(form.pct) // 杠杆变化影响预估保证金
}

const curSpec = computed(() => specMap.value[selectedSymbol.value] || null)
const lastPrice = computed(() => {
  const v = Number(curTicker.value?.lastPrice)
  return Number.isFinite(v) && v > 0 ? v : 0
})
const availUSDT = computed(() => {
  const d = wallet.value?.details || []
  const usdt = d.find((x: any) => String(x.asset || '').toUpperCase() === 'USDT')
  const v = Number(usdt?.availableBalance || 0)
  return Number.isFinite(v) ? v : 0
})
const totalEq = computed(() => Number(wallet.value?.totalEq || 0))

// 24h 涨跌幅：币安直接返回百分数值（priceChangePercent）
const chg24h = computed(() => Number(curTicker.value?.priceChangePercent) || 0)

// 数量精度（≤8 位小数）与步进：基础币数量口径（如 0.01 BTC），不是 OKX 的「张」
const qtyPrecision = computed(() => {
  const d = Number(curSpec.value?.quantityPrecision)
  return Number.isFinite(d) && d >= 0 ? Math.min(d, 8) : 4
})
const stepSize = computed(() => {
  const s = Number(curSpec.value?.stepSize)
  return s > 0 ? s : Math.pow(10, -qtyPrecision.value)
})
const minQty = computed(() => Number(curSpec.value?.minQty) || 0)
const tickSize = computed(() => Number(curSpec.value?.tickSize) || 0.1)
const minNotional = computed(() => Number(curSpec.value?.minNotional) || 0)

const estValue = computed(() => {
  const sz = Number(form.sz)
  if (!Number.isFinite(sz) || sz <= 0 || !lastPrice.value) return 0
  return sz * lastPrice.value
})

const estMargin = computed(() => {
  // 按所选杠杆估算保证金（名义价值/杠杆）；未选杠杆时按常见默认 3x 近似，实际以下单校验为准
  const lever = Number(form.lever) || 3
  return estValue.value / lever
})

// 合约规格提示（stepSize 仅用于提示文案；minQty/minNotional 在提交时校验）
const specHint = computed(() => {
  const s = curSpec.value
  if (!s) return ''
  return `步进 ${trimNum(stepSize.value)} · 最小 ${trimNum(minQty.value)} ${s.baseAsset || ''} · 最小名义 ${trimNum(minNotional.value)} USDT`
})

function fmtNum(v: any, digits = 4) {
  const n = Number(v)
  if (!Number.isFinite(n)) return '--'
  return n.toLocaleString('en-US', { maximumFractionDigits: digits })
}

/** 价格列显示：<1 → 6 位小数（小价格合约），否则 4 位 */
function fmtPx(v: any) {
  const n = Number(v)
  if (!Number.isFinite(n)) return fmtNum(v)
  return fmtNum(v, Math.abs(n) < 1 ? 6 : 4)
}

function roundToStep(value: number, step: number) {
  if (!Number.isFinite(value) || value <= 0 || step <= 0) return 0
  return Math.floor(value / step) * step
}

function trimNum(v: number) {
  if (!v) return ''
  return String(Number(v.toFixed(8)))
}

/** 按合约数量精度显示数量（币安数量是基础币口径，小币种精度可达 8 位） */
function qtyDigits(symbol: string): number {
  const d = Number(specMap.value[symbol]?.quantityPrecision)
  return Number.isFinite(d) && d >= 0 ? Math.min(d, 8) : 4
}

/** 数量字符串：按合约数量精度截断小数并去掉尾零（币安要求数量满足 LOT_SIZE 精度） */
function fmtQtyStr(v: number) {
  return String(Number(v.toFixed(qtyPrecision.value)))
}

// 合约下拉：加密永续 + 美股/大宗商品永续（TradFi）分组，按 24h 成交额排序，展示最新价
function buildOptions() {
  const crypto: any[] = []
  const tradfi: any[] = []
  for (const [sym, spec] of Object.entries(specMap.value)) {
    const t = tickerMap.value[sym]
    const last = Number(t?.lastPrice) || 0
    const opt = {
      label: `${sym}  ${last > 0 ? last : '--'}`,
      value: sym,
      vol: Number(t?.quoteVolume) || 0,
      search: sym.toLowerCase(),
    }
    if (spec.isTradFi) tradfi.push(opt)
    else crypto.push(opt)
  }
  const sortDesc = (a: any, b: any) => b.vol - a.vol
  crypto.sort(sortDesc)
  tradfi.sort(sortDesc)
  // 全量下发（按成交额降序）：交易面板的品种下拉要支持搜索任意可交易品种
  const mk = (list: any[]) => list.map((o) => ({ label: o.label, value: o.value, search: o.search }))
  symbolOptions.value = []
  if (crypto.length) symbolOptions.value.push({ type: 'group', label: '加密永续', key: 'crypto', children: mk(crypto) })
  if (tradfi.length) symbolOptions.value.push({ type: 'group', label: '美股/商品永续', key: 'tradfi', children: mk(tradfi) })
}

function firstOptionValue(): string {
  for (const g of symbolOptions.value) {
    if (g.children?.length) return g.children[0].value
  }
  return ''
}

function filterOptions(pattern: string, option: any) {
  return option.search.includes((pattern || '').toLowerCase())
}

function onSymbolChange(sym: string) {
  selectedSymbol.value = sym
  form.px = ''
  form.sz = ''
  form.pct = 0
  // 杠杆按合约逐个生效：切换合约时把已选杠杆静默同步到新合约（失败仅提示，不回退选择）
  if (form.lever) applyLeverage(sym, form.lever, true)
  // K 线随品种切换重拉（缓存 key 变化自动走全量建仓）
  loadCandles()
}

function onOrdTypeChange(t: string) {
  form.ordType = t
  if (t === 'market') {
    form.px = ''
  } else if (!form.px && lastPrice.value) {
    form.px = trimNum(lastPrice.value)
  }
}

// 百分比滑块 → 市价按最新价、限价按委托价换算基础币数量（保守按无杠杆名义价值）
function onPctChange(v: number) {
  form.pct = v
  const refPx = form.ordType === 'limit' ? Number(form.px) : lastPrice.value
  if (!refPx || refPx <= 0 || !availUSDT.value) return
  const budget = (availUSDT.value * v) / 100
  let sz = roundToStep(budget / refPx, stepSize.value)
  sz = Number(sz.toFixed(qtyPrecision.value))
  if (sz < minQty.value) {
    form.sz = ''
    return
  }
  form.sz = trimNum(sz)
}

// 仓位快捷档位：1/4、1/3、1/2、全仓（按可用余额百分比换算数量）
const pctQuick = [
  { label: '1/4', v: 25 },
  { label: '1/3', v: 33 },
  { label: '1/2', v: 50 },
  { label: '全仓', v: 100 },
]

// ===== 数据加载 =====
let optionsKey = ''
async function loadOverview() {
  if (!overviewLoaded.value) overviewLoading.value = true
  try {
    // 按面板环境取各自环境的合约表：模拟盘=testnet 品种表，实盘=实盘品种表（两环境合约列表不同）
    const res = await GetBinanceTradingOverviewEnv(props.simulated)
    const smap: Record<string, any> = {}
    for (const it of res.symbols || []) smap[it.symbol] = it
    specMap.value = smap
    const tmap: Record<string, any> = {}
    for (const t of res.tickers || []) tmap[t.symbol] = t
    tickerMap.value = tmap
    // 无单合约 ticker 接口：行情轮询随总览刷新；合约集合未变化时不重建下拉，避免轮询打断展开的下拉
    const key = Object.keys(smap).sort().join(',')
    if (key !== optionsKey) {
      optionsKey = key
      buildOptions()
    }
    applyDefaultSymbol()
  } catch (e) {
    console.error('loadOverview error:', e)
  } finally {
    overviewLoading.value = false
    overviewLoaded.value = true
  }
}

async function loadWallet() {
  try {
    wallet.value = await GetBinanceWalletEnv(props.simulated)
  } catch (e) {
    console.error('loadWallet error:', e)
  }
}

async function loadAccount() {
  try {
    acctCfg.value = await GetBinanceAccountConfigVMEnv(props.simulated)
  } catch (e) {
    acctCfg.value = null
  }
}

async function loadPositions() {
  try {
    positions.value = await GetBinancePositionListEnv(props.simulated, '')
    applyDefaultSymbol()
  } catch (e) {
    console.error('loadPositions error:', e)
  }
}

/** 初始默认品种：有持仓默认选中第一笔持仓的品种，无持仓默认 BTCUSDT（不在可交易列表则取列表第一个）。
 * 只在面板初始化（品种与持仓首次加载）时应用一次，后续轮询与下单不会把用户手选的品种顶掉。 */
let defaultSymbolApplied = false
function applyDefaultSymbol() {
  if (defaultSymbolApplied) return
  if (!Object.keys(specMap.value).length) return
  defaultSymbolApplied = true
  const posSym = positions.value.find((p: any) => specMap.value[p.symbol])?.symbol
  if (posSym) {
    if (posSym !== selectedSymbol.value) onSymbolChange(posSym)
    return
  }
  if (specMap.value['BTCUSDT']) {
    if (selectedSymbol.value !== 'BTCUSDT') onSymbolChange('BTCUSDT')
  } else if (!specMap.value[selectedSymbol.value]) {
    const first = firstOptionValue()
    if (first) selectedSymbol.value = first
  }
}

async function loadOrders() {
  try {
    openOrders.value = await GetBinanceOpenOrdersEnv(props.simulated)
    historyOrders.value = await GetBinanceHistoryOrdersEnv(props.simulated)
  } catch (e) {
    console.error('loadOrders error:', e)
  }
}

// ===== 各合约当前杠杆倍数（symbol→倍数）：历史委托/成交明细不带成交时点杠杆，
// 以账户当前设置近似折算保证金口径收益率（收益率 = 净盈亏 / (名义价值/杠杆)） =====
const leverMap = ref<Record<string, number>>({})

async function loadLeverages() {
  try {
    leverMap.value = await GetBinanceLeverageMapEnv(props.simulated)
  } catch (e) {
    console.error('loadLeverages error:', e)
  }
}

/** 订单/持仓所在合约的杠杆倍数（查不到按 1 倍=名义口径处理） */
function orderLever(symbol: string): number {
  const v = Number(leverMap.value[symbol])
  return Number.isFinite(v) && v > 0 ? v : 1
}

// ===== 已实现盈亏统计（fills 的 realizedPnl 按订单聚合；手续费按 commissionAsset 单独合计） =====
const fills = ref<any[]>([])

async function loadFills() {
  try {
    fills.value = await GetBinanceFillsHistoryEnv(props.simulated, '', 300)
  } catch (e) {
    console.error('loadFills error:', e)
  }
}

/** 订单号 → 聚合结果：已实现盈亏（realizedPnl 求和）、成交数量求和、加权均价（名义价值）、USDT 手续费 */
const ordFillMap = computed(() => {
  const m = new Map<string, { pnl: number; qty: number; notional: number; fee: number }>()
  for (const f of fills.value) {
    const ordId = String(f.orderId || '')
    if (!ordId) continue
    const e = m.get(ordId) || { pnl: 0, qty: 0, notional: 0, fee: 0 }
    e.pnl += Number(f.realizedPnl) || 0
    e.qty += Number(f.qty) || 0
    e.notional += (Number(f.price) || 0) * (Number(f.qty) || 0)
    if (String(f.commissionAsset || '').toUpperCase() === 'USDT') e.fee += Number(f.commission) || 0
    m.set(ordId, e)
  }
  return m
})

/** 整体统计：只统计有盈亏明细的已成交订单（名义价值 > 0），与历史委托列表对齐；
 * 盈亏按扣减 USDT 手续费后的净额，收益率按保证金口径折算杠杆（净盈亏 / (名义/杠杆)） */
const tradeStats = computed(() => {
  let pnl = 0, margin = 0, wins = 0, losses = 0, rateSum = 0, n = 0
  for (const o of historyOrders.value) {
    const e = ordFillMap.value.get(String(o.orderId))
    if (!e || e.notional <= 0) continue
    const net = e.pnl - e.fee
    const m = e.notional / orderLever(o.symbol) // 名义价值折算保证金（杠杆放大收益率）
    n++
    pnl += net
    margin += m
    if (net > 0) wins++
    else if (net < 0) losses++
    rateSum += net / m
  }
  return {
    n, pnl, wins, losses,
    winRate: wins + losses > 0 ? wins / (wins + losses) : 0,
    totalRate: margin > 0 ? pnl / margin : 0,
    avgRate: n > 0 ? rateSum / n : 0,
  }
})

/** 手续费合计：USDT 口径（commissionAsset=USDT）求和；其它币种单独列出注明 */
const feeStats = computed(() => {
  let usdt = 0
  const other = new Map<string, number>()
  for (const f of fills.value) {
    const fee = Number(f.commission) || 0
    const asset = String(f.commissionAsset || '')
    if (!asset) continue
    if (asset.toUpperCase() === 'USDT') usdt += fee
    else other.set(asset, (other.get(asset) || 0) + fee)
  }
  return { usdt, other: [...other.entries()].map(([a, v]) => `${a} ${Number(v.toFixed(8))}`).join('、') }
})

/** 盈亏着色：涨红跌绿，与面板方向列一致 */
function pnlColor(v: number) {
  return v > 0 ? upColor.value : v < 0 ? downColor.value : 'inherit'
}

function refreshAll() {
  loadWallet()
  loadPositions()
  loadOrders()
  loadFills()
  loadLeverages()
}

// ===== 交易动作 =====
function validateForm(): string {
  if (!curSpec.value) return '请选择合约'
  if (form.ordType === 'limit' && !(Number(form.px) > 0)) return '请输入委托价格'
  const sz = Number(form.sz)
  if (!Number.isFinite(sz) || sz <= 0) return '请输入下单数量（基础币）'
  if (sz < minQty.value) return `低于最小下单量 ${minQty.value} ${curSpec.value?.baseAsset || ''}`
  const refPx = form.ordType === 'limit' ? Number(form.px) : lastPrice.value
  if (refPx > 0 && sz * refPx < minNotional.value) return `低于最小名义价值 ${minNotional.value} USDT`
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
      symbol: selectedSymbol.value,
      side: form.side,
      type: form.ordType,
      quantity: fmtQtyStr(Number(form.sz)),
    }
    if (form.ordType === 'limit') req.price = String(Number(form.px))
    // 单向持仓账户不传 positionSide（后端自动 BOTH）；双向持仓账户需显式 LONG/SHORT
    if (dualSide.value) req.positionSide = form.side === 'buy' ? 'LONG' : 'SHORT'
    // 止盈止损直接随单传触发价：后端主单成交后自动追加 TAKE_PROFIT_MARKET / STOP_MARKET 条件单
    if (form.useTpSl) {
      if (form.tpPx !== '') req.tpTriggerPx = String(Number(form.tpPx))
      if (form.slPx !== '') req.slTriggerPx = String(Number(form.slPx))
    }
    const res = await SubmitBinanceOrderEnv(props.simulated, req)
    if (res?.sCode === '0' && res?.orderId) {
      const extra: string[] = []
      if (res.tpOrderId) extra.push(`止盈单 ${res.tpOrderId}`)
      if (res.slOrderId) extra.push(`止损单 ${res.slOrderId}`)
      message.success(`下单成功 · 订单号 ${res.orderId}${extra.length ? `，已附带${extra.join('与')}` : ''}`)
      // 追加止盈止损失败的提示（主单不受影响）必须展示
      if (res.warning) message.warning(res.warning)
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
    // positionAmt 传原始数值字符串，方向由后端按 positionSide/正负号处理
    const res = await CloseBinancePositionEnv(props.simulated, row.symbol, row.positionSide, String(row.positionAmt))
    if (res?.sCode === '0' && res?.orderId) {
      message.success(`平仓单已提交 · ${row.symbol} 订单号 ${res.orderId}`)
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
    const res = await RevokeBinanceOrderEnv(props.simulated, row.symbol, row.orderId)
    if (res?.sCode === '0') {
      message.success(`已撤销 ${row.symbol} 委托 ${row.orderId}`)
    } else {
      message.error(`撤单失败：${res?.sMsg || '未知错误'}`)
    }
    loadOrders()
  } catch (e: any) {
    message.error(`撤单失败：${e?.message || e}`)
  }
}

// ===== 涨跌颜色习惯：红涨绿跌（A股，默认）/ 绿涨红跌（国际） =====
// 全局记忆（localStorage），模拟盘/实盘两个面板实例通过 window 事件同步切换。
const COLOR_STORAGE_KEY = 'binance-up-color'
const COLORChangeEvent = 'binance-up-color-change'
const upColorMode = ref(localStorage.getItem(COLOR_STORAGE_KEY) !== 'intl') // true=红涨绿跌（A股）
const upColor = computed(() => (upColorMode.value ? '#d03050' : '#18a058'))
const downColor = computed(() => (upColorMode.value ? '#18a058' : '#d03050'))

/** 颜色习惯切换后重绘着色元素：K 线蜡烛/成交量、持仓表行内色（render 函数里，重建引用触发重渲染） */
function applyColorMode() {
  applyChartColors()
  positions.value = [...positions.value]
  openOrders.value = [...openOrders.value]
  historyOrders.value = [...historyOrders.value]
}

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

// ===== K 线图（lightweight-charts，与 OKX 交易面板同款组件）：蜡烛 + 成交量 + EMA 叠加 =====
const narrow = ref(false)
function updateNarrowLayout() {
  narrow.value = window.innerWidth < 900
}

// K 线区与订单区高度分割：手柄拖动调节（25%~80%），按面板环境持久化
const rightAreaRef = ref<HTMLElement | null>(null)
const SPLIT_KEY_PREFIX = 'binancePanelSplitPct:'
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

const BAR_LEVELS = ['1m', '3m', '5m', '15m', '30m', '1H', '2H', '4H', '6H', '12H', '1D', '1W', '1M']
const klineBar = ref('15m')
const klineLoading = ref(false)
const chartRef = ref<HTMLElement | null>(null)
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
  const dark = props.darkTheme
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
    const list = await GetBinanceCandleListEnv(props.simulated, selectedSymbol.value, klineBar.value, limit)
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
        return
      }
    }
    candleSeries.setData(candleCache)
    volumeSeries.setData(volumeCache)
    applyIndicators()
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

// ===== 生命周期 =====
// ===== 轮询定时器：页签非激活时暂停，激活时恢复，避免模拟盘/实盘两个面板实例同时轮询翻倍请求 =====
/** 数据刷新基准间隔（秒）：行情=基准，账户/持仓/委托/成交=基准×3；默认 5s */
const REFRESH_BASE_OPTIONS = [3, 5, 10, 15, 30, 60].map((s) => ({ label: `${s}秒`, value: s }))
const refreshBase = ref(5)
try {
  const saved = Number(localStorage.getItem(`binance-panel-refresh-base-${props.simulated ? 'sim' : 'live'}`))
  if (REFRESH_BASE_OPTIONS.some((o) => o.value === saved)) refreshBase.value = saved
} catch { /* 脏数据忽略 */ }
function onRefreshBaseChange(v: number) {
  refreshBase.value = v
  try {
    localStorage.setItem(`binance-panel-refresh-base-${props.simulated ? 'sim' : 'live'}`, String(v))
  } catch { /* 存储失败忽略 */ }
  // 重启定时器让新间隔立即生效；页签非激活时本来就没有定时器在跑
  stopTimers()
  if (props.active) startTimers()
}

let tickerTimer: any = null
let dataTimer: any = null
let chartTimer: any = null

function startTimers() {
  if (tickerTimer || dataTimer || chartTimer) return // 已在运行，避免重复叠加
  const base = refreshBase.value * 1000
  tickerTimer = setInterval(loadOverview, base) // 行情+合约规格（无单合约 ticker 接口，随总览刷新）
  dataTimer = setInterval(refreshAll, base * 3) // 余额/持仓/委托/成交
  chartTimer = setInterval(loadCandles, base * 6) // K 线=基准×6（增量合并，请求体积小）
}

function stopTimers() {
  if (tickerTimer) { clearInterval(tickerTimer); tickerTimer = null }
  if (dataTimer) { clearInterval(dataTimer); dataTimer = null }
  if (chartTimer) { clearInterval(chartTimer); chartTimer = null }
}

watch(() => props.active, (v) => {
  if (v) {
    startTimers()
  } else {
    stopTimers()
  }
})

onMounted(() => {
  loadOverview()
  loadAccount()
  refreshAll()
  // 另一环境面板切换涨跌色习惯时同步本面板
  window.addEventListener(COLORChangeEvent, syncColorMode)
  if (props.active) startTimers()
  // K 线图在 DOM 就绪后初始化（图表容器需要真实尺寸）
  nextTick(() => {
    initChart()
    updateNarrowLayout()
    window.addEventListener('resize', updateNarrowLayout)
  })
})

onBeforeUnmount(() => {
  window.removeEventListener(COLORChangeEvent, syncColorMode)
  window.removeEventListener('resize', updateNarrowLayout)
  stopTimers()
  if (chart) {
    emaSeries = []
    chart.remove()
    chart = null
    candleSeries = null
    volumeSeries = null
  }
})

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

// ===== 表格列 =====
// 点击任意订单行（持仓/委托/历史）自动把左侧合约切换到该订单品种
function rowProps(r: any) {
  return {
    style: 'cursor: pointer;',
    title: '点击切换面板到该合约',
    onClick: () => {
      if (r.symbol && r.symbol !== selectedSymbol.value) onSymbolChange(r.symbol)
    },
  }
}

const posColumns = [
  { title: '合约', key: 'symbol', width: 130, render: (r: any) => r.symbol },
  {
    title: '方向', key: 'positionSide', width: 70,
    render: (r: any) => {
      // 双向持仓 positionSide 直接 LONG/SHORT；单向持仓（BOTH）按持仓量正负判多空
      const long = r.positionSide === 'LONG' || (r.positionSide !== 'SHORT' && Number(r.positionAmt) >= 0)
      return h(NTag, { size: 'tiny', bordered: false, type: long ? (upColorMode.value ? 'error' : 'success') : (upColorMode.value ? 'success' : 'error') },
        { default: () => (long ? '多' : '空') })
    },
  },
  { title: '数量(币)', key: 'positionAmt', width: 100, render: (r: any) => fmtNum(Math.abs(Number(r.positionAmt)), qtyDigits(r.symbol)) },
  { title: '开仓均价', key: 'entryPrice', width: 100, render: (r: any) => fmtPx(r.entryPrice) },
  { title: '标记价格', key: 'markPrice', width: 100, render: (r: any) => fmtPx(r.markPrice) },
  {
    title: '未实现盈亏', key: 'unRealizedProfit', width: 120,
    render: (r: any) => {
      const v = Number(r.unRealizedProfit)
      // 保证金口径收益率 = 未实现盈亏 / (名义成本/杠杆)；成本 = |持仓量|×开仓均价
      const cost = Math.abs(Number(r.positionAmt)) * Number(r.entryPrice)
      const lever = Number(r.leverage) || 1
      const ratio = cost > 0 ? (v * Math.max(lever, 1) / cost) * 100 : 0
      const color = v > 0 ? upColor.value : v < 0 ? downColor.value : undefined
      return h('span', { style: { color, fontSize: '12px' } }, `${v >= 0 ? '+' : ''}${fmtNum(v, 2)} (${ratio.toFixed(2)}%)`)
    },
  },
  { title: '杠杆', key: 'leverage', width: 60, render: (r: any) => `${Number(r.leverage) || '--'}x` },
  { title: '保证金模式', key: 'marginType', width: 80, render: (r: any) => (r.marginType === 'cross' ? '全仓' : r.marginType === 'isolated' ? '逐仓' : r.marginType || '--') },
  { title: '名义价值', key: 'notional', width: 90, render: (r: any) => fmtNum(r.notional, 2) },
  { title: '强平价', key: 'liquidationPrice', width: 100, render: (r: any) => (Number(r.liquidationPrice) > 0 ? fmtPx(r.liquidationPrice) : '--') },
  {
    title: '操作', key: 'op', width: 80,
    render: (r: any) => h(NButton, {
      size: 'tiny', type: 'warning', quaternary: true,
      onClick: () => closePosition(r),
    }, { default: () => '市价平仓' }),
  },
]

const ORDER_STATUS_TEXT: Record<string, string> = {
  NEW: '待成交',
  PARTIALLY_FILLED: '部分成交',
  FILLED: '已成交',
  CANCELED: '已撤销',
  REJECTED: '已拒绝',
  EXPIRED: '已过期',
}
const ORDER_TYPE_TEXT: Record<string, string> = {
  LIMIT: '限价',
  MARKET: '市价',
  STOP_MARKET: '止损市价',
  TAKE_PROFIT_MARKET: '止盈市价',
}

/** 订单时间 → MM-DD HH:mm:ss */
function fmtTime(ms: number) {
  const n = Number(ms)
  if (!n) return '--'
  const d = new Date(n)
  const p = (x: number) => String(x).padStart(2, '0')
  return `${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`
}

const orderColumns = (history: boolean) => [
  { title: '合约', key: 'symbol', width: 130, render: (r: any) => r.symbol },
  // 历史委托在合约后先展示每笔已实现盈亏（扣 USDT 手续费的净额）与收益率（fills 聚合，无明细时显示 --）
  ...(history
    ? [
        {
          title: '盈亏', key: 'pnl', width: 105,
          render: (r: any) => {
            const e = ordFillMap.value.get(String(r.orderId))
            if (!e || e.notional <= 0) return '--'
            const net = e.pnl - e.fee
            return h('span', { style: { color: pnlColor(net), fontWeight: 600 } },
              `${net >= 0 ? '+' : ''}${net.toFixed(4)}`)
          },
        },
        {
          title: '收益率', key: 'pnlRate', width: 90,
          render: (r: any) => {
            const e = ordFillMap.value.get(String(r.orderId))
            if (!e || e.notional <= 0) return '--'
            const net = e.pnl - e.fee
            // 保证金口径：净盈亏 / (名义价值/杠杆)，杠杆放大收益率
            const rate = (net * orderLever(r.symbol) / e.notional) * 100
            return h('span', { style: { color: pnlColor(rate) } },
              `${rate >= 0 ? '+' : ''}${rate.toFixed(2)}%`)
          },
        },
      ]
    : []),
  {
    title: '方向', key: 'side', width: 70,
    render: (r: any) => h(NTag, { size: 'tiny', bordered: false, type: String(r.side).toUpperCase() === 'BUY' ? 'error' : 'success' },
      { default: () => (String(r.side).toUpperCase() === 'BUY' ? '买入' : '卖出') }),
  },
  { title: '类型', key: 'type', width: 90, render: (r: any) => ORDER_TYPE_TEXT[String(r.type || '').toUpperCase()] || r.type },
  { title: '委托价', key: 'price', width: 90, render: (r: any) => (Number(r.price) > 0 ? fmtPx(r.price) : '市价') },
  { title: '触发价', key: 'stopPrice', width: 90, render: (r: any) => (Number(r.stopPrice) > 0 ? fmtPx(r.stopPrice) : '--') },
  { title: '数量(币)', key: 'origQty', width: 90, render: (r: any) => fmtNum(r.origQty, qtyDigits(r.symbol)) },
  { title: '已成交', key: 'executedQty', width: 90, render: (r: any) => fmtNum(r.executedQty, qtyDigits(r.symbol)) },
  { title: '成交均价', key: 'avgPrice', width: 90, render: (r: any) => (Number(r.avgPrice) > 0 ? fmtPx(r.avgPrice) : '--') },
  { title: '状态', key: 'status', width: 80, render: (r: any) => ORDER_STATUS_TEXT[String(r.status || '').toUpperCase()] || r.status },
  {
    title: '只减仓', key: 'reduceOnly', width: 70,
    render: (r: any) => (r.reduceOnly
      ? h(NTag, { size: 'tiny', bordered: false, type: 'warning' }, { default: () => '只减仓' })
      : '--'),
  },
  { title: '订单号', key: 'orderId', width: 110, ellipsis: true, render: (r: any) => String(r.orderId || '') },
  { title: '时间', key: 'updateTime', width: 110, render: (r: any) => fmtTime(r.updateTime) },
]

const openOrderColumns = [
  ...orderColumns(false),
  {
    title: '操作', key: 'op', width: 70,
    render: (r: any) => h(NButton, { size: 'tiny', quaternary: true, type: 'error', onClick: () => cancelOrder(r) },
      { default: () => '撤单' }),
  },
]
const historyOrderColumns = orderColumns(true)
</script>

<template>
  <div class="binance-trade-panel" :class="{ dark: props.darkTheme, 'color-intl': !upColorMode }">
    <n-spin :show="overviewLoading" :description="props.simulated ? '加载合约规格与行情…' : '加载实盘合约规格与行情…（国内网络首次较慢）'">
      <div class="panel-inner">
        <!-- 面板环境说明：模拟盘=币安测试网（密钥单独申请），实盘=真实资金 -->
        <div class="env-note" :class="props.simulated ? 'sim' : 'live'">
          {{ props.simulated
            ? '币安模拟环境（testnet.binancefuture.com）：测试网密钥单独申请，模拟资金交易，不涉及真实资金'
            : '币安实盘环境：下单/平仓将使用真实资金，请谨慎操作' }}
        </div>
        <div class="trade-layout">
          <!-- 左侧下单区 -->
          <div class="order-card">
            <div class="row">
              <n-select
                :value="selectedSymbol"
                :options="symbolOptions"
                filterable
                size="small"
                placeholder="搜索合约，如 BTC"
                :render-label="(option: any) => option.label"
                :filter="filterOptions"
                @update:value="onSymbolChange"
              />
            </div>

            <div class="ticker-line">
              <span class="last" :class="chg24h >= 0 ? 'up' : 'down'">{{ fmtPx(curTicker?.lastPrice) }}</span>
              <span class="chg" :class="chg24h >= 0 ? 'up' : 'down'">{{ chg24h >= 0 ? '+' : '' }}{{ chg24h.toFixed(2) }}%</span>
            </div>
            <div class="ticker-sub">
              <span>24h高 {{ fmtPx(curTicker?.highPrice) }}</span>
              <span>24h低 {{ fmtPx(curTicker?.lowPrice) }}</span>
              <span>成交额 {{ fmtNum(Number(curTicker?.quoteVolume || 0) / 1e6, 1) }}M</span>
            </div>

            <div class="avail-line">
              <span>可用</span>
              <b>{{ fmtNum(availUSDT, 2) }}</b>
              <span>USDT · 总权益 ${{ fmtNum(totalEq, 2) }}</span>
            </div>

            <div class="side-btns">
              <button class="side-btn buy" :class="{ active: form.side === 'buy' }" @click="form.side = 'buy'">买入(做多)</button>
              <button class="side-btn sell" :class="{ active: form.side === 'sell' }" @click="form.side = 'sell'">卖出(做空)</button>
            </div>

            <div class="type-tabs">
              <span :class="{ active: form.ordType === 'limit' }" @click="onOrdTypeChange('limit')">限价</span>
              <span :class="{ active: form.ordType === 'market' }" @click="onOrdTypeChange('market')">市价</span>
              <n-tag
                size="tiny" :bordered="false" style="margin-left: auto;"
                :title="'持仓模式来自账户配置：' + (dualSide ? '双向持仓，下单需带 LONG/SHORT 仓位方向' : '单向持仓，下单自动按 BOTH 处理')"
              >{{ dualSide ? '双向持仓' : '单向持仓' }}</n-tag>
            </div>

            <div class="field">
              <span class="label">价格 (USDT)</span>
              <n-input-number
                v-model:value="form.px"
                size="small"
                :disabled="form.ordType === 'market'"
                :placeholder="form.ordType === 'market' ? '以市价成交' : '委托价格'"
                :step="tickSize"
                :min="0"
                :button-placement="`both`"
                style="width: 100%;"
              >
                <template #suffix>
                  <n-button text size="tiny" @click="form.px = curTicker?.lastPrice || ''">最新</n-button>
                </template>
              </n-input-number>
            </div>

            <div class="field">
              <span class="label">杠杆</span>
              <n-select
                v-model:value="form.lever"
                size="small"
                :options="leverOptions"
                placeholder="账户默认"
                @update:value="onLeverChange"
              />
            </div>

            <!-- 双向持仓账户：显式选择仓位方向；单向持仓账户隐藏该项，后端自动按 BOTH 处理 -->
            <div v-if="dualSide" class="field">
              <span class="label">仓位方向</span>
              <div class="pos-side-btns">
                <button type="button" class="pct-btn" :class="{ active: form.positionSide === 'LONG' }" @click="form.positionSide = 'LONG'">多 (LONG)</button>
                <button type="button" class="pct-btn" :class="{ active: form.positionSide === 'SHORT' }" @click="form.positionSide = 'SHORT'">空 (SHORT)</button>
              </div>
            </div>

            <div class="field">
              <span class="label">数量 ({{ curSpec?.baseAsset || '币' }})</span>
              <n-input-number
                v-model:value="form.sz"
                size="small"
                :step="stepSize"
                :min="0"
                placeholder="下单数量（基础币）"
                style="width: 100%;"
              />
              <span v-if="specHint" class="spec-hint">{{ specHint }}</span>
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
              {{ submitting ? '提交中…' : form.side === 'buy' ? '买入(做多)' : '卖出(做空)' }}
            </button>
            <div v-if="!props.simulated" class="live-warn">实盘环境：下单/平仓将使用真实资金，请谨慎操作</div>
          </div>

          <!-- 右侧行情与持仓/委托（K线区+订单区高度可拖拽调节） -->
          <div class="right-area" ref="rightAreaRef">
            <div class="account-bar">
              <span>账户总权益 <b>${{ fmtNum(totalEq, 2) }}</b></span>
              <span>可用 USDT <b>{{ fmtNum(availUSDT, 2) }}</b></span>
              <n-tag v-if="!props.simulated" size="small" type="error" :bordered="false">实盘 · 真实资金</n-tag>
              <n-tag v-else size="small" type="info" :bordered="false">模拟盘</n-tag>
              <span class="refresh-ctrl" title="数据刷新基准间隔：行情=所选间隔，余额/持仓/委托/成交=3倍，K线=6倍；仅对本面板生效并独立记忆">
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
              <span title="手续费按成交明细 commissionAsset=USDT 求和">手续费 <b>{{ feeStats.usdt.toFixed(4) }}</b> USDT</span>
              <i v-if="feeStats.other" class="hint">其它币种手续费：{{ feeStats.other }}</i>
              <i class="hint">收益率按保证金口径折算杠杆：净盈亏 / (名义价值/杠杆)，杠杆取账户当前设置</i>
            </div>

            <!-- K线图（lightweight-charts，与 OKX 交易面板同款）：品种行情 + 周期切换 + EMA 叠加；高度与订单区可拖拽分割 -->
            <div class="kline-block" :style="narrow ? {} : { flexBasis: splitPct + '%' }">
              <div class="kline-toolbar">
                <div class="kline-symbol">
                  <span class="sym-name">{{ selectedSymbol }}</span>
                  <span v-if="lastPrice" class="sym-last" :style="{ color: chg24h >= 0 ? upColor : downColor }">{{ fmtPx(lastPrice) }}</span>
                  <span class="sym-chg" :style="{ color: chg24h >= 0 ? upColor : downColor }">{{ chg24h >= 0 ? '+' : '' }}{{ chg24h.toFixed(2) }}%</span>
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
                </div>
                <n-spin v-if="klineLoading" :size="14"/>
              </div>
              <div ref="chartRef" class="kline-chart"></div>
            </div>

            <div v-if="!narrow" class="split-handle" title="拖动调节K线与订单区高度" @mousedown="onSplitDown"><i class="grip"></i></div>

            <n-tabs type="line" size="small" animated default-value="positions" class="trade-tabs">
              <n-tab-pane name="positions" tab="当前持仓">
                <div class="orders-scroll">
                  <n-empty v-if="!positions.length" size="small" :description="overviewLoaded ? '暂无持仓' : '数据加载中…（首次较慢）'"/>
                  <n-data-table
                    v-else
                    :columns="posColumns"
                    :data="positions"
                    :row-key="(r: any) => r.symbol + r.positionSide"
                    :row-props="rowProps"
                    size="small"
                    :single-line="false"
                    :scroll-x="1030"
                  />
                </div>
              </n-tab-pane>
              <n-tab-pane name="orders" tab="当前委托">
                <div class="orders-scroll" @scroll="onOrdersScroll('open', $event)">
                  <n-empty v-if="!openShown.length" size="small" :description="overviewLoaded ? '暂无委托' : '数据加载中…（首次较慢）'"/>
                  <template v-else>
                    <n-data-table
                      :columns="openOrderColumns"
                      :data="openShown"
                      :row-key="(r: any) => r.orderId"
                      :row-props="rowProps"
                      size="small"
                      :single-line="false"
                      :scroll-x="1280"
                    />
                    <div class="load-hint">{{ shownHint('open') }}</div>
                  </template>
                </div>
              </n-tab-pane>
              <n-tab-pane name="history" tab="历史委托">
                <div class="orders-scroll" @scroll="onOrdersScroll('history', $event)">
                  <n-empty v-if="!histShown.length" size="small" :description="overviewLoaded ? '暂无历史委托' : '数据加载中…（首次较慢）'"/>
                  <template v-else>
                    <n-data-table
                      :columns="historyOrderColumns"
                      :data="histShown"
                      :row-key="(r: any) => r.orderId"
                      :row-props="rowProps"
                      size="small"
                      :single-line="false"
                      :scroll-x="1310"
                    />
                    <div class="load-hint">{{ shownHint('history') }}</div>
                  </template>
                </div>
              </n-tab-pane>
            </n-tabs>
          </div>
        </div>
      </div>
    </n-spin>
  </div>
</template>

<style scoped>
.binance-trade-panel {
  height: 100%;
  min-height: 0;
  box-sizing: border-box;
  overflow: hidden;
  padding: 4px 2px;
  /* 涨跌语义色：默认红涨绿跌（A股习惯）；.color-intl 反转为绿涨红跌（跟随账户栏颜色习惯开关） */
  --up-c: #d03050;
  --down-c: #18a058;
}

.binance-trade-panel.color-intl {
  --up-c: #18a058;
  --down-c: #d03050;
}

.panel-inner {
  height: 100%;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.binance-trade-panel :deep(.n-spin-container),
.binance-trade-panel :deep(.n-spin-content) {
  height: 100%;
  min-height: 0;
}

/* 面板顶部环境说明：模拟盘=测试网提示（蓝），实盘=真实资金警示（红） */
.env-note {
  flex-shrink: 0;
  margin: 0 2px 6px;
  padding: 4px 10px;
  border-radius: 4px;
  font-size: 11px;
  line-height: 1.5;
}

.env-note.sim {
  color: #2080f0;
  border: 1px dashed rgba(32, 128, 240, 0.4);
}

.env-note.live {
  color: #e05252;
  border: 1px dashed rgba(224, 82, 82, 0.5);
}

.trade-layout {
  flex: 1;
  min-height: 0;
  display: flex;
  gap: 12px;
  align-items: stretch;
}

.order-card {
  width: 300px;
  height: 100%;
  min-height: 0;
  flex-shrink: 0;
  display: flex;
  flex-direction: column;
  gap: 10px;
  overflow-x: hidden;
  overflow-y: auto;
  padding-right: 2px;
  box-sizing: border-box;
  scrollbar-width: none;
}
.order-card::-webkit-scrollbar {
  display: none;
}

.row {
  display: flex;
  gap: 8px;
}

.ticker-line {
  display: flex;
  align-items: baseline;
  gap: 8px;
}

.ticker-line .last {
  font-size: 20px;
  font-weight: 700;
}

.ticker-line .chg {
  font-size: 13px;
}

.up {
  color: var(--up-c);
}

.down {
  color: var(--down-c);
}

.ticker-sub {
  display: flex;
  gap: 10px;
  font-size: 11px;
  opacity: 0.75;
}

.avail-line {
  display: flex;
  gap: 6px;
  font-size: 12px;
  opacity: 0.9;
}

.side-btns {
  display: flex;
  gap: 8px;
}

.side-btn {
  flex: 1;
  padding: 8px 0;
  border-radius: 4px;
  border: 1px solid transparent;
  cursor: pointer;
  font-size: 13px;
  background: transparent;
  opacity: 0.55;
}

.side-btn.buy {
  border-color: var(--up-c);
  color: var(--up-c);
}

.side-btn.sell {
  border-color: var(--down-c);
  color: var(--down-c);
}

.side-btn.buy.active {
  background: var(--up-c);
  color: #fff;
  opacity: 1;
}

.side-btn.sell.active {
  background: var(--down-c);
  color: #fff;
  opacity: 1;
}

.type-tabs {
  display: flex;
  gap: 14px;
  font-size: 13px;
  align-items: center;
}

.type-tabs span {
  cursor: pointer;
  opacity: 0.6;
  padding-bottom: 2px;
}

.type-tabs span.active {
  opacity: 1;
  font-weight: 600;
  border-bottom: 2px solid #18a058;
}

.field {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.field .label {
  font-size: 12px;
  opacity: 0.7;
}

/* 合约规格提示（步进/最小下单量/最小名义价值） */
.spec-hint {
  font-size: 10px;
  opacity: 0.55;
  line-height: 1.4;
}

/* 双向持仓账户的仓位方向按钮 */
.pos-side-btns {
  display: flex;
  gap: 4px;
}

/* 仓位快捷档位/仓位方向按钮 */
.pct-quick {
  display: flex;
  gap: 4px;
  margin: 4px 0 2px;
}

.pct-btn {
  flex: 1;
  padding: 2px 0;
  font-size: 11px;
  border: 1px solid rgba(128, 128, 128, 0.35);
  border-radius: 4px;
  background: transparent;
  color: inherit;
  cursor: pointer;
  transition: all 0.15s;
}

.pct-btn:hover {
  border-color: #18a058;
  color: #18a058;
}

.pct-btn.active {
  background: #18a058;
  border-color: #18a058;
  color: #fff;
}

.est-line {
  display: flex;
  justify-content: space-between;
  font-size: 11px;
  opacity: 0.8;
}

.tpsl {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.tpsl-fields {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.submit-btn {
  padding: 10px 0;
  border: none;
  border-radius: 4px;
  color: #fff;
  font-size: 14px;
  cursor: pointer;
}

.submit-btn.buy {
  background: var(--up-c);
}

.submit-btn.sell {
  background: var(--down-c);
}

.submit-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

/* 实盘环境警示（真实资金） */
.live-warn {
  font-size: 11px;
  color: #e05252;
  line-height: 1.5;
  text-align: center;
}

.right-area {
  flex: 1;
  height: 100%;
  min-width: 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
  gap: 8px;
  overflow: hidden;
}

.account-bar {
  display: flex;
  gap: 16px;
  align-items: center;
  font-size: 13px;
  flex-shrink: 0;
}

.refresh-ctrl {
  display: inline-flex;
  gap: 6px;
  align-items: center;
  font-size: 12px;
  color: #888;
}

/* 已实现盈亏统计条 */
.trade-stats {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px 16px;
  font-size: 12px;
  padding: 5px 10px;
  border: 1px solid rgba(128, 128, 128, 0.25);
  border-radius: 6px;
  flex-shrink: 0;
}

.trade-stats b {
  font-weight: 600;
}

.trade-stats .wl {
  font-style: normal;
  opacity: 0.65;
  margin-left: 4px;
}

.trade-stats .hint {
  font-style: normal;
  opacity: 0.55;
  margin-left: auto;
  font-size: 11px;
}

.trade-stats .hint + .hint {
  margin-left: 0;
}

/* ===== K 线图区（与 OKX 交易面板同款样式） ===== */
.kline-symbol {
  display: inline-flex;
  gap: 8px;
  align-items: baseline;
  margin-right: 4px;
  min-width: 0;
}

.kline-symbol .sym-name {
  font-size: 12px;
  font-weight: 600;
  white-space: nowrap;
}

.kline-symbol .sym-last {
  font-size: 13px;
  font-weight: 700;
  font-variant-numeric: tabular-nums;
}

.kline-symbol .sym-chg {
  font-size: 11px;
  font-variant-numeric: tabular-nums;
}

.kline-block {
  display: flex;
  flex-direction: column;
  gap: 4px;
  flex: 0 0 70%;
  min-height: 240px;
}

.kline-toolbar {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap; /* 窄窗口下品种行情与周期按钮换行显示，避免挤压溢出 */
}

.bar-levels {
  display: flex;
  gap: 2px;
  flex-wrap: wrap;
}

.bar-btn {
  border: none;
  background: transparent;
  cursor: pointer;
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 3px;
  opacity: 0.65;
  color: inherit;
}

.bar-btn.active {
  background: #18a058;
  color: #fff;
  opacity: 1;
}

.ind-levels {
  display: flex;
  gap: 2px;
  margin-left: auto;
}

.ind-btn.ema.active {
  background: #f59e0b;
  color: #fff;
  opacity: 1;
}

.kline-chart {
  width: 100%;
  flex: 1;
  min-height: 0;
}

/* K 线区与订单区之间的拖拽分割手柄 */
.split-handle {
  flex: 0 0 8px;
  display: flex;
  align-items: center;
  justify-content: center;
  cursor: row-resize;
  margin: -2px 0;
}

.split-handle .grip {
  width: 42px;
  height: 3px;
  border-radius: 2px;
  background: rgba(128, 128, 128, 0.35);
  transition: background 0.15s;
}

.split-handle:hover .grip,
.split-handle:active .grip {
  background: #18a058;
}

.trade-tabs {
  flex: 1 1 0;
  min-height: 0;
  display: flex;
  flex-direction: column;
}

.trade-tabs :deep(.n-tabs-pane-wrapper) {
  flex: 1;
  min-height: 0;
}

.trade-tabs :deep(.n-tab-pane) {
  height: 100%;
  padding: 8px 0 4px;
}

.orders-scroll {
  height: 100%;
  overflow: auto;
}

.load-hint {
  text-align: center;
  font-size: 11px;
  opacity: 0.55;
  padding: 6px 0 2px;
}

.trade-tabs :deep(.n-data-table-th) {
  font-size: 12px;
}

.trade-tabs :deep(.n-data-table-td) {
  font-size: 12px;
}

@media (max-width: 900px) {
  .binance-trade-panel {
    overflow-y: auto;
  }

  .panel-inner {
    height: auto;
  }

  .trade-layout {
    flex-direction: column;
  }

  .order-card {
    width: 100%;
    height: auto;
    overflow: visible;
  }

  .right-area {
    height: auto;
  }

  .kline-block {
    flex: none;
  }

  .kline-chart {
    flex: none;
    height: 320px;
  }

  .trade-tabs {
    flex: none;
  }

  .orders-scroll {
    max-height: 420px;
  }
}
</style>
