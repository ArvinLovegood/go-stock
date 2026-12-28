<script setup>
// K 线主图 · 合约快捷交易栏
// 仅在当前标的是已开启交易功能的 OKX 永续 / 币安 USDT-M 合约时显示：
// - 开仓/止损/止盈取自 K 线手动价位线（输入、拖线、点选或「绘图 → 多仓/空仓图示」自动带入）
// - 支持市价 / 限价（按开仓线）快速开多、开空，自动附带已设置的止盈止损
// - 数量留空时按可用 USDT × 杠杆 ÷ 参考价自动计算最大可开数量
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { NButton, NInput, NSelect, NTag, NText, NTooltip, useMessage } from 'naive-ui'
import { GetConfig } from '../../../wailsjs/go/main/SystemService'
import {
  GetOKXTradingOverviewEnv, GetOKXWalletEnv, GetOKXAccountConfigVMEnv, GetOKXPositionListEnv,
  SubmitOKXOrderEnv, SetOKXLeverageEnv,
  GetBinanceTradingOverviewEnv, GetBinanceWalletEnv, GetBinanceAccountConfigVMEnv,
  GetBinanceLeverageMapEnv, SubmitBinanceOrderEnv, SetBinanceLeverageEnv,
} from '../../../wailsjs/go/main/TradeService'
import { okxInstIdFromCode } from './okxMarketWS'

const props = defineProps({
  code: { type: String, default: '' },
  darkTheme: { type: Boolean, default: false },
  entryPrice: { type: String, default: '' },
  stopPrice: { type: String, default: '' },
  takeProfitPrice: { type: String, default: '' },
  latestPrice: { type: Number, default: 0 },
})

const message = useMessage()

function toNum(v) {
  if (v == null || v === '') return NaN
  const n = Number(String(v).replace(/,/g, '').trim())
  return Number.isFinite(n) ? n : NaN
}

function decimalsFromStep(step) {
  const s = Number(step)
  if (!Number.isFinite(s) || s <= 0) return 0
  const text = String(s)
  if (text.includes('e-')) return Math.min(8, Number(text.split('e-')[1]) || 0)
  const i = text.indexOf('.')
  return i >= 0 ? Math.min(8, text.length - i - 1) : 0
}

function roundDownStep(v, step) {
  const s = Number(step)
  if (!Number.isFinite(s) || s <= 0) return v
  return Math.floor(v / s + 1e-9) * s
}

/** 价格转字符串：避免极小价格被 String() 转成科学计数法（交易所拒单） */
function pxStr(n) {
  const v = Number(n)
  if (!Number.isFinite(v) || v <= 0) return ''
  const s = String(v)
  if (!/e-/i.test(s)) return s
  return v.toFixed(12).replace(/0+$/, '').replace(/\.$/, '')
}

// ===== 配置与交易所识别 =====
const config = ref({})
const configLoaded = ref(false)

async function loadConfig() {
  try {
    config.value = (await GetConfig()) || {}
  } catch {
    config.value = {}
  } finally {
    configLoaded.value = true
  }
}

const codeRaw = computed(() => String(props.code || '').trim())
const okxInstId = computed(() => okxInstIdFromCode(codeRaw.value))
const okxSwap = computed(() => /^ok:/i.test(codeRaw.value) && okxInstId.value.endsWith('-SWAP'))
const binanceSymbol = computed(() => (/^bn:/i.test(codeRaw.value) ? codeRaw.value.slice(3).trim().toUpperCase() : ''))
const exchange = computed(() => (okxSwap.value ? 'okx' : binanceSymbol.value ? 'binance' : ''))
const tradeEnabled = computed(() => {
  if (!configLoaded.value) return false
  if (exchange.value === 'okx') return config.value?.okxEnableTrade === true
  if (exchange.value === 'binance') return config.value?.binanceEnableTrade === true
  return false
})
const visible = computed(() => !!exchange.value && tradeEnabled.value)

// ===== 环境与杠杆 =====
const simulated = ref(true)
const envKey = computed(() => `klineQuickEnv:${exchange.value || 'none'}`)
const lever = ref('')
const leverKey = computed(() => `klineQuickLever:${exchange.value || 'none'}:${simulated.value ? 'sim' : 'live'}`)

function initEnvPreference() {
  if (!exchange.value) return
  let saved = null
  try { saved = localStorage.getItem(envKey.value) } catch {}
  if (saved === '1' || saved === '0') {
    simulated.value = saved === '1'
  } else if (exchange.value === 'okx') {
    simulated.value = config.value?.okxSimulated !== false
  } else {
    simulated.value = true
  }
}

function initLeverPreference() {
  try {
    lever.value = localStorage.getItem(leverKey.value) || ''
  } catch {
    lever.value = ''
  }
}

function onSimulatedChange(next) {
  if (simulated.value === next) return
  simulated.value = next
  if (next === false) message.warning('已切换到实盘环境：下单将动用真实资金，请谨慎操作')
}

// ===== 市场参数 / 账户数据 =====
const instruments = ref({})
const specs = ref({})
const tickers = ref({})
const wallet = ref(null)
const acctCfg = ref(null)
const levMap = ref({})
const metaLoading = ref(false)
const metaError = ref('')
let metaSeq = 0
let lastMetaSig = ''
let walletTimer = null
const qtyStr = ref('')
const orderMode = ref('market')
const submitting = ref(false)

function metaSignature() {
  return `${exchange.value}|${simulated.value}|${okxInstId.value}|${binanceSymbol.value}`
}

async function loadMeta(force = false) {
  if (!visible.value) return
  const sig = metaSignature()
  if (!force && sig === lastMetaSig) return
  lastMetaSig = sig
  const seq = ++metaSeq
  metaLoading.value = true
  metaError.value = ''
  try {
    if (exchange.value === 'okx') {
      const [ov, w, ac, pos] = await Promise.all([
        GetOKXTradingOverviewEnv(simulated.value),
        GetOKXWalletEnv(simulated.value),
        GetOKXAccountConfigVMEnv(simulated.value).catch(() => null),
        GetOKXPositionListEnv(simulated.value, okxInstId.value).catch(() => []),
      ])
      if (seq !== metaSeq) return
      const im = {}
      for (const it of ov?.instruments || []) im[it.instId] = it
      instruments.value = im
      const tm = {}
      for (const t of ov?.tickers || []) tm[t.instId] = t
      tickers.value = tm
      wallet.value = w || null
      acctCfg.value = ac || null
      const lm = {}
      for (const p of pos || []) {
        const l = Number(p?.lever)
        if (p?.instId && Number.isFinite(l) && l > 0) lm[p.instId] = Math.max(lm[p.instId] || 0, l)
      }
      levMap.value = lm
    } else {
      const [ov, w, ac, lm] = await Promise.all([
        GetBinanceTradingOverviewEnv(simulated.value),
        GetBinanceWalletEnv(simulated.value),
        GetBinanceAccountConfigVMEnv(simulated.value).catch(() => null),
        GetBinanceLeverageMapEnv(simulated.value).catch(() => ({})),
      ])
      if (seq !== metaSeq) return
      const sm = {}
      for (const s of ov?.symbols || []) sm[s.symbol] = s
      specs.value = sm
      const tm = {}
      for (const t of ov?.tickers || []) tm[t.symbol] = t
      tickers.value = tm
      wallet.value = w || null
      acctCfg.value = ac || null
      levMap.value = lm || {}
    }
  } catch (e) {
    if (seq !== metaSeq) return
    metaError.value = e?.message || String(e)
    lastMetaSig = ''
  } finally {
    if (seq === metaSeq) metaLoading.value = false
  }
}

async function refreshWallet() {
  if (!visible.value) return
  try {
    if (exchange.value === 'okx') wallet.value = await GetOKXWalletEnv(simulated.value)
    else wallet.value = await GetBinanceWalletEnv(simulated.value)
  } catch {
    /* 静默：余额刷新失败不影响下一次重试 */
  }
}

function stopWalletTimer() {
  if (walletTimer != null) {
    clearInterval(walletTimer)
    walletTimer = null
  }
}

function startWalletTimer() {
  stopWalletTimer()
  walletTimer = setInterval(refreshWallet, 10000)
}

function resetMarket() {
  instruments.value = {}
  specs.value = {}
  tickers.value = {}
  wallet.value = null
  acctCfg.value = null
  levMap.value = {}
  metaError.value = ''
  metaLoading.value = false
  lastMetaSig = ''
  qtyStr.value = ''
}

// ===== 当前合约规格 / 余额 =====
const okxInst = computed(() => instruments.value[okxInstId.value] || null)
const bnSpec = computed(() => specs.value[binanceSymbol.value] || null)

const ctVal = computed(() => Math.max(Number(okxInst.value?.ctVal) || 1, 1e-12))
const lotStep = computed(() => Math.max(Number(okxInst.value?.lotSz) || 1, 1e-12))
const minSz = computed(() => Math.max(Number(okxInst.value?.minSz) || 1, 1e-12))
const bnMinQty = computed(() => Math.max(Number(bnSpec.value?.minQty) || 1e-8, 1e-12))
const bnStep = computed(() => Math.max(Number(bnSpec.value?.stepSize) || 1e-8, 1e-12))
const bnPrecision = computed(() => {
  const p = Number(bnSpec.value?.quantityPrecision)
  return Number.isFinite(p) ? Math.max(0, Math.min(8, p)) : 8
})
const bnMinNotional = computed(() => Number(bnSpec.value?.minNotional) || 0)

const szUnit = computed(() => (exchange.value === 'okx' ? '张' : (bnSpec.value?.baseAsset || '币')))

const availUSDT = computed(() => {
  const details = wallet.value?.details || []
  if (exchange.value === 'okx') {
    const u = details.find(x => String(x?.ccy || '').toUpperCase() === 'USDT')
    const v = Number(u?.availBal ?? u?.availEq ?? 0)
    return Number.isFinite(v) && v > 0 ? v : 0
  }
  const u = details.find(x => String(x?.asset || '').toUpperCase() === 'USDT')
  const v = Number(u?.availableBalance ?? 0)
  return Number.isFinite(v) && v > 0 ? v : 0
})

const maxLever = computed(() => {
  if (exchange.value === 'okx') return Math.max(Number(okxInst.value?.lever) || 125, 1)
  return Math.max(Number(bnSpec.value?.maxLeverage) || 125, 1)
})

const leverOptions = computed(() => {
  const opts = [{ label: '账户默认', value: '' }]
  for (const v of [1, 2, 3, 5, 10, 20, 25, 50, 75, 100, 125]) {
    if (v <= maxLever.value) opts.push({ label: `${v}x`, value: String(v) })
  }
  return opts
})

const accountLever = computed(() => {
  const key = exchange.value === 'okx' ? okxInstId.value : binanceSymbol.value
  const v = Number(levMap.value[key])
  return Number.isFinite(v) && v > 0 ? v : 0
})
const effectiveLever = computed(() => {
  const v = Number(lever.value)
  return Math.max(Number.isFinite(v) && v > 0 ? v : (accountLever.value || 3), 1)
})

// ===== 参考价与价位线 =====
const entryNum = computed(() => toNum(props.entryPrice))
const stopNum = computed(() => toNum(props.stopPrice))
const takeProfitNum = computed(() => toNum(props.takeProfitPrice))
const hasStop = computed(() => Number.isFinite(stopNum.value) && stopNum.value > 0)
const hasTakeProfit = computed(() => Number.isFinite(takeProfitNum.value) && takeProfitNum.value > 0)

const tickerLast = computed(() => {
  if (exchange.value === 'okx') return toNum(tickers.value[okxInstId.value]?.last)
  if (exchange.value === 'binance') return toNum(tickers.value[binanceSymbol.value]?.lastPrice)
  return NaN
})

const latestNum = computed(() => {
  const p = Number(props.latestPrice)
  if (Number.isFinite(p) && p > 0) return p
  const t = tickerLast.value
  return Number.isFinite(t) && t > 0 ? t : 0
})

const refPrice = computed(() => {
  if (orderMode.value === 'limit') return entryNum.value > 0 ? entryNum.value : 0
  return latestNum.value
})

const orderModeOptions = [
  { label: '市价', value: 'market' },
  { label: '限价@开仓线', value: 'limit' },
]

const maxQty = computed(() => {
  const px = refPrice.value
  const avail = availUSDT.value
  if (!(px > 0) || !(avail > 0)) return 0
  const lev = effectiveLever.value
  if (exchange.value === 'okx') {
    if (!okxInst.value) return 0
    const raw = (avail * lev) / (ctVal.value * px)
    const q = roundDownStep(raw, lotStep.value)
    return q >= minSz.value ? q : 0
  }
  if (!bnSpec.value) return 0
  const raw = (avail * lev) / px
  const q = roundDownStep(raw, bnStep.value)
  if (q < bnMinQty.value) return 0
  if (bnMinNotional.value > 0 && q * px < bnMinNotional.value) return 0
  return Number(q.toFixed(bnPrecision.value))
})

function formatQty(q) {
  if (!(q > 0)) return ''
  if (exchange.value === 'okx') return String(Number(Number(q).toFixed(Math.min(8, Math.max(0, decimalsFromStep(lotStep.value))))))
  return String(Number(Number(q).toFixed(bnPrecision.value)))
}

const qtyPlaceholder = computed(() => {
  if (maxQty.value > 0) return `最大 ${formatQty(maxQty.value)} ${szUnit.value}`
  if (metaLoading.value) return '加载参数…'
  return `数量（${szUnit.value}）`
})

const tpSlLabel = computed(() => (hasStop.value || hasTakeProfit.value ? '自动带止盈止损' : '未设止盈止损'))
const tpSlTooltip = computed(() => {
  const parts = []
  if (hasStop.value) parts.push(`止损 ${stopNum.value}`)
  if (hasTakeProfit.value) parts.push(`止盈 ${takeProfitNum.value}`)
  const levels = parts.length ? parts.join(' / ') : '当前未设置'
  return `开仓/止损/止盈取自 K 线手动价位线（输入、拖动线条、「设置价位线」点选或绘图→多仓/空仓图示自动带入）。\n当前：${levels}`
})

// ===== 生命周期 / 数据刷新 =====
function onLeverChange(v) {
  lever.value = v
  try { localStorage.setItem(leverKey.value, v || '') } catch {}
}

watch(
  () => props.code,
  () => {
    qtyStr.value = ''
    loadConfig()
  },
)

watch(
  [exchange, configLoaded, okxInstId, binanceSymbol],
  ([ex, loaded]) => {
    stopWalletTimer()
    resetMarket()
    if (!loaded || !ex) return
    initEnvPreference()
    initLeverPreference()
    if (visible.value) {
      loadMeta(true)
      startWalletTimer()
    }
  },
)

watch(simulated, (v) => {
  if (!exchange.value) return
  try { localStorage.setItem(envKey.value, v ? '1' : '0') } catch {}
  qtyStr.value = ''
  lastMetaSig = ''
  initLeverPreference()
  if (visible.value) {
    loadMeta(true)
    startWalletTimer()
  } else {
    stopWalletTimer()
  }
})

watch(visible, (v) => {
  if (!v) {
    stopWalletTimer()
    metaSeq++
    return
  }
  loadMeta(true)
  startWalletTimer()
})

onMounted(loadConfig)
onBeforeUnmount(() => {
  stopWalletTimer()
  metaSeq++
})

// ===== 下单 =====
function validateOrder(side) {
  const mode = orderMode.value
  const ref = refPrice.value
  if (!(ref > 0)) {
    return mode === 'limit'
      ? '限价模式需先用「多单→价位线」输入/点选开仓价，或用绘图→多仓/空仓图示画线'
      : '暂无最新价，无法市价下单'
  }
  if (hasStop.value) {
    if (side === 'buy' && !(stopNum.value < ref)) return `做多止损价需低于入场价（当前止损 ${stopNum.value} / 入场 ${ref}）`
    if (side === 'sell' && !(stopNum.value > ref)) return `做空止损价需高于入场价（当前止损 ${stopNum.value} / 入场 ${ref}）`
  }
  if (hasTakeProfit.value) {
    if (side === 'buy' && !(takeProfitNum.value > ref)) return `做多止盈价需高于入场价（当前止盈 ${takeProfitNum.value} / 入场 ${ref}）`
    if (side === 'sell' && !(takeProfitNum.value < ref)) return `做空止盈价需低于入场价（当前止盈 ${takeProfitNum.value} / 入场 ${ref}）`
  }
  return ''
}

function resolveQty(side) {
  const input = toNum(qtyStr.value)
  let qty = Number.isFinite(input) && input > 0 ? input : maxQty.value
  if (!(qty > 0)) return { err: '可用余额不足或低于最小下单量，请检查余额/杠杆或手动填写数量' }
  const ref = refPrice.value
  if (exchange.value === 'okx') {
    if (!okxInst.value) return { err: 'OKX 合约参数未加载或当前合约不可交易' }
    qty = roundDownStep(qty, lotStep.value)
    if (qty <= 0 || qty < minSz.value) return { err: `低于最小下单量 ${minSz.value} 张` }
    return { qtyStr: formatQty(qty) }
  }
  if (!bnSpec.value) return { err: '币安合约参数未加载或当前合约不可交易' }
  qty = roundDownStep(qty, bnStep.value)
  if (qty <= 0 || qty < bnMinQty.value) return { err: `低于最小下单量 ${bnMinQty.value} ${bnSpec.value?.baseAsset || ''}` }
  if (bnMinNotional.value > 0 && ref > 0 && qty * ref < bnMinNotional.value) {
    return { err: `低于最小名义价值 ${bnMinNotional.value} USDT` }
  }
  const qtyStrOut = String(Number(qty.toFixed(bnPrecision.value)))
  if (!(Number(qtyStrOut) > 0)) return { err: '下单数量无效' }
  return { qtyStr: qtyStrOut }
}

async function submitQuickOrder(side) {
  if (submitting.value || !visible.value) return
  if (metaLoading.value) {
    message.info('交易参数加载中，请稍候')
    return
  }
  const err = validateOrder(side)
  if (err) {
    message.warning(err)
    return
  }
  const qtyRes = resolveQty(side)
  if (qtyRes.err) {
    message.warning(qtyRes.err)
    return
  }
  const mode = orderMode.value
  const sideLabel = side === 'buy' ? '开多' : '开空'
  const envLabel = simulated.value ? '模拟盘' : '实盘'
  submitting.value = true
  try {
    if (exchange.value === 'okx') {
      if (lever.value && Number(lever.value) > 0) {
        try {
          await SetOKXLeverageEnv(simulated.value, okxInstId.value, String(lever.value))
        } catch (e) {
          message.warning(`杠杆同步失败：${e?.message || e}，将以账户当前杠杆下单`)
        }
      }
      const req = {
        instId: okxInstId.value,
        tdMode: 'cross',
        side,
        ordType: mode,
        sz: qtyRes.qtyStr,
      }
      if (mode === 'limit') req.px = pxStr(entryNum.value)
      if (String(acctCfg.value?.posMode || '') === 'long_short_mode') {
        req.posSide = side === 'buy' ? 'long' : 'short'
      }
      if (hasStop.value || hasTakeProfit.value) {
        const algo = { slOrdPx: '-1', tpOrdPx: '-1' }
        if (hasTakeProfit.value) algo.tpTriggerPx = pxStr(takeProfitNum.value)
        if (hasStop.value) algo.slTriggerPx = pxStr(stopNum.value)
        req.attachAlgoOrds = [algo]
      }
      const res = await SubmitOKXOrderEnv(simulated.value, req)
      if (res?.sCode === '0' && res?.ordId) {
        message.success(`${envLabel}${sideLabel}成功 · 订单号 ${res.ordId}`)
        qtyStr.value = ''
        refreshWallet()
      } else {
        message.error(`下单失败：${res?.sMsg || '未知错误'}`)
      }
    } else {
      if (lever.value && Number(lever.value) > 0) {
        try {
          await SetBinanceLeverageEnv(simulated.value, binanceSymbol.value, String(lever.value))
        } catch (e) {
          message.warning(`杠杆同步失败：${e?.message || e}，将以账户当前杠杆下单`)
        }
      }
      const req = {
        symbol: binanceSymbol.value,
        side,
        type: mode,
        quantity: qtyRes.qtyStr,
      }
      if (mode === 'limit') req.price = pxStr(entryNum.value)
      if (acctCfg.value?.dualSidePosition) req.positionSide = side === 'buy' ? 'LONG' : 'SHORT'
      if (hasTakeProfit.value) req.tpTriggerPx = pxStr(takeProfitNum.value)
      if (hasStop.value) req.slTriggerPx = pxStr(stopNum.value)
      const res = await SubmitBinanceOrderEnv(simulated.value, req)
      if (res?.sCode === '0' && res?.orderId) {
        message.success(`${envLabel}${sideLabel}成功 · 订单号 ${res.orderId}`)
        if (res?.warning) message.warning(res.warning)
        qtyStr.value = ''
        refreshWallet()
      } else {
        message.error(`下单失败：${res?.sMsg || '未知错误'}`)
      }
    }
  } catch (e) {
    message.error(`下单失败：${e?.message || e}`)
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div v-if="visible" class="kline-quick-trade" :class="{ 'kline-quick-trade--dark': darkTheme }">
    <NText depth="3" class="kline-quick-trade__title">合约快捷</NText>
    <NButton
      size="tiny"
      :type="simulated ? 'default' : 'error'"
      :secondary="true"
      :title="simulated ? '当前模拟盘：点击切换到实盘（真实资金）' : '当前实盘：点击切换到模拟盘'"
      @click="onSimulatedChange(!simulated)"
    >
      {{ simulated ? '模拟盘' : '实盘·真实' }}
    </NButton>
    <NSelect
      size="tiny"
      style="width: 84px"
      :value="lever"
      :options="leverOptions"
      :title="`杠杆倍数（决定可用保证金和自动计算数量），当前生效 ${effectiveLever}x`"
      @update:value="onLeverChange"
    />
    <NSelect
      size="tiny"
      style="width: 100px"
      :value="orderMode"
      :options="orderModeOptions"
      title="市价按最新价立即成交；限价@开仓线按手动画的开仓价挂单"
      @update:value="v => orderMode = v"
    />
    <NInput
      size="tiny"
      style="width: 104px"
      :value="qtyStr"
      :placeholder="qtyPlaceholder"
      :title="`数量单位：${szUnit}；留空将按可用 USDT ${availUSDT ? availUSDT.toFixed(2) : '--'} × ${effectiveLever}x ÷ 参考价自动计算最大可开数量`"
      clearable
      @update:value="v => qtyStr = v"
    />
    <NButton
      size="tiny"
      type="error"
      :secondary="true"
      :loading="submitting"
      :disabled="submitting"
      :title="`${orderMode === 'limit' ? '限价（开仓线）' : '市价'}开多，自动附带价位线止盈止损`"
      @click="submitQuickOrder('buy')"
    >
      开多
    </NButton>
    <NButton
      size="tiny"
      type="success"
      :secondary="true"
      :loading="submitting"
      :disabled="submitting"
      :title="`${orderMode === 'limit' ? '限价（开仓线）' : '市价'}开空，自动附带价位线止盈止损`"
      @click="submitQuickOrder('sell')"
    >
      开空
    </NButton>
    <NTooltip :disabled="!visible">
      <template #trigger>
        <NText depth="3" class="kline-quick-trade__levels">{{ tpSlLabel }}</NText>
      </template>
      <span style="white-space: pre-line">{{ tpSlTooltip }}</span>
    </NTooltip>
    <NText v-if="metaError" type="error" class="kline-quick-trade__error" :title="metaError" @click="loadMeta(true)">
      参数加载失败，点击重试
    </NText>
    <NTag v-else-if="metaLoading" size="tiny" :bordered="false" type="info">加载交易参数…</NTag>
    <NText v-if="!simulated" type="error" class="kline-quick-trade__live">实盘·真实资金</NText>
  </div>
</template>

<style scoped>
.kline-quick-trade {
  display: flex;
  flex-wrap: nowrap;
  align-items: center;
  gap: 5px;
  padding: 0;
  flex: 0 0 auto;
  min-width: 0;
}
.kline-quick-trade__title {
  font-size: 12px;
  font-weight: 600;
}
.kline-quick-trade__levels {
  font-size: 11px;
  cursor: help;
  white-space: nowrap;
}
.kline-quick-trade__live {
  font-size: 11px;
  font-weight: 600;
  white-space: nowrap;
}
.kline-quick-trade__error {
  font-size: 11px;
  cursor: pointer;
  text-decoration: underline;
  white-space: nowrap;
}
</style>
