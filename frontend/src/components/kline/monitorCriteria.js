/**
 * 图表买卖点与监控池的路由口径。
 * 标的在某个监控池里时，图上箭头使用该池的路由、组合模式和加密 MA144 过滤。
 * 灵敏度由图表自己的按钮决定，不跟监控池共用。
 * 不在任何池里时，保持图表自己的默认 15 路共振。
 */
const POOLS = [
  { key: 'okx-live-signal-monitor-settings', trendFilter: true },
  { key: 'bn-live-signal-monitor-settings', trendFilter: true },
  { key: 'okx-signal-monitor-settings', trendFilter: true },
  { key: 'bn-signal-monitor-settings', trendFilter: true },
  { key: 'signal-monitor-settings', trendFilter: false },
]

/** 把 sh600519、600519.SH、bn:btcusdt 收成同一套比对键 */
export function canonicalMonitorCode(code) {
  const raw = String(code || '').trim()
  if (!raw) return ''
  const lower = raw.toLowerCase()
  if (lower.startsWith('ok:') || lower.startsWith('bn:') || lower.startsWith('bt:')) {
    return `${lower.slice(0, 3)}${raw.slice(3).toUpperCase()}`
  }
  if (/\.(SH|SZ|BJ|HK|US|SS|CSI)$/i.test(raw)) return raw.toUpperCase()
  if (lower.startsWith('sh')) return `${lower.slice(2).toUpperCase()}.SH`
  if (lower.startsWith('sz')) return `${lower.slice(2).toUpperCase()}.SZ`
  if (lower.startsWith('bj')) return `${lower.slice(2).toUpperCase()}.BJ`
  if (lower.startsWith('hk')) return `${lower.slice(2).toUpperCase()}.HK`
  if (lower.startsWith('gb_')) return `${lower.slice(3).toUpperCase()}.US`
  if (lower.startsWith('us')) return `${lower.slice(2).toUpperCase()}.US`
  if (/^\d{6}$/.test(raw)) {
    if (raw[0] === '6') return `${raw}.SH`
    if (raw[0] === '4' || raw[0] === '8' || raw[0] === '9') return `${raw}.BJ`
    return `${raw}.SZ`
  }
  return raw.toUpperCase()
}

function readPool(key) {
  try {
    const raw = localStorage.getItem(key)
    if (!raw) return null
    return JSON.parse(raw) || null
  } catch {
    return null
  }
}

function poolHasCode(pool, code) {
  const want = canonicalMonitorCode(code)
  if (!want || !Array.isArray(pool)) return false
  return pool.some((e) => canonicalMonitorCode(e?.code) === want)
}

/**
 * @returns {null | { minScore: number, routes: string[]|null, mode: string, trendFilter: boolean, enabled: boolean }}
 */
export function pooledBuySellCriteria(code) {
  let fallback = null
  for (const spec of POOLS) {
    const d = readPool(spec.key)
    if (!d || !poolHasCode(d.pool, code)) continue
    const routes = Array.isArray(d.buySellRoutes) && d.buySellRoutes.length ? d.buySellRoutes : null
    const mode = ['score', 'any', 'all'].includes(d.buySellCombMode) ? d.buySellCombMode : 'score'
    const minScore = [4, 6, 7].includes(Number(d.minScore)) ? Number(d.minScore) : 6
    const hit = {
      minScore,
      routes,
      mode,
      trendFilter: spec.trendFilter,
      enabled: d.enabled === true,
    }
    if (hit.enabled) return hit
    if (!fallback) fallback = hit
  }
  return fallback
}
