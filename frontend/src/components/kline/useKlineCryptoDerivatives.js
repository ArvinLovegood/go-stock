import { ref, watch } from 'vue'
import {
  GetBinanceFuturesDerivatives,
  GetBitgetFuturesDerivatives,
  GetOKXDerivatives,
} from '../../../wailsjs/go/main/MarketService'

function histPeriod(klt) {
  switch (String(klt)) {
    case '1':
    case '5':
      return { binance: '5m', okx: '5m' }
    case '15':
      return { binance: '15m', okx: '15m' }
    case '30':
      return { binance: '30m', okx: '30m' }
    case '60':
      return { binance: '1h', okx: '1H' }
    case '120':
      return { binance: '2h', okx: '2H' }
    case '240':
    case '480':
      // 8H 无对应衍生品口径，资金费率/持仓量按 4H 粒度对齐
      return { binance: '4h', okx: '4H' }
    case '360':
      return { binance: '6h', okx: '6H' }
    case '720':
      return { binance: '12h', okx: '12H' }
    default:
      return { binance: '1d', okx: '1D' }
  }
}

function toSec(ts) {
  const n = Number(ts)
  if (!Number.isFinite(n) || n <= 0) return null
  return n > 1e12 ? Math.floor(n / 1000) : Math.floor(n)
}

function pointsFrom(list, timeKey, valueKey, scale = 1) {
  const out = []
  for (const row of list || []) {
    const timeSec = toSec(row?.[timeKey])
    const value = Number(row?.[valueKey]) * scale
    if (timeSec == null || !Number.isFinite(value)) continue
    out.push({ timeSec, value })
  }
  out.sort((a, b) => a.timeSec - b.timeSec)
  return out
}

/** 加密合约资金费率与持仓量：按当前代码拉取，供 K 线副图对齐 */
export function useKlineCryptoDerivatives({ showFunding, showOpenInterest, activeKlt, getCode, syncIndicators }) {
  const fundingPoints = ref([])
  const oiPoints = ref([])
  const derivKey = ref('')
  let loading = false

  async function ensureCryptoDerivatives() {
    if ((!showFunding.value && !showOpenInterest.value) || loading) return
    const code = String(getCode() || '')
    const upper = code.toUpperCase()
    const period = histPeriod(activeKlt.value)
    const key = `${upper}|${activeKlt.value}`
    if (derivKey.value === key) return
    loading = true
    try {
      let funding = []
      let oi = []
      if (upper.startsWith('BN:')) {
        const bundle = await GetBinanceFuturesDerivatives(code, period.binance, 500)
        funding = pointsFrom(bundle?.fundingRateHistory, 'fundingTime', 'fundingRate', 100)
        oi = pointsFrom(bundle?.openInterestHistory, 'timestamp', 'value')
      } else if (upper.startsWith('BT:')) {
        const bundle = await GetBitgetFuturesDerivatives(code)
        funding = pointsFrom(bundle?.fundingRateHistory, 'fundingTime', 'fundingRate', 100)
        const oiNow = Number(bundle?.openInterest)
        if (Number.isFinite(oiNow)) oi = [{ timeSec: 0, value: oiNow }]
      } else if (upper.startsWith('OK:')) {
        const bundle = await GetOKXDerivatives(code, period.okx, 100)
        funding = pointsFrom(bundle?.fundingRateHistory, 'time', 'value', 100)
        oi = pointsFrom(bundle?.openInterestHistory, 'time', 'value')
      }
      const latest = `${String(getCode() || '').toUpperCase()}|${activeKlt.value}`
      if (latest !== key) {
        derivKey.value = ''
        return
      }
      fundingPoints.value = funding
      oiPoints.value = oi
      derivKey.value = key
      if (showFunding.value || showOpenInterest.value) syncIndicators()
    } catch {
      fundingPoints.value = []
      oiPoints.value = []
      derivKey.value = ''
    } finally {
      loading = false
      const latest = `${String(getCode() || '').toUpperCase()}|${activeKlt.value}`
      if (derivKey.value !== latest && (showFunding.value || showOpenInterest.value)) ensureCryptoDerivatives()
    }
  }

  watch(
    () => [showFunding.value, showOpenInterest.value, activeKlt.value, getCode()],
    () => {
      derivKey.value = ''
      ensureCryptoDerivatives()
    },
    { immediate: true },
  )

  return { fundingPoints, oiPoints, ensureCryptoDerivatives }
}
