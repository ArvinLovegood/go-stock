import { ref, watch } from 'vue'
import { GetStockKLineWithFallback } from '../../../wailsjs/go/main/StockService'
import { INTERVALS } from './constants'
import { extractYmdDatePart } from './time'

/**
 * A股个股 → 基准指数代码：沪市主板→上证指数、科创板→科创50、深市主板/中小板→深证成指、
 * 创业板→创业板指、北交所→北证50；港美股/加密/指数本身不适用，返回 null。
 */
export function rsBenchmarkCodeFor(code) {
  const m = String(code || '').trim().toUpperCase().match(/^(\d{6})\.(SH|SZ|BJ)$/)
  if (!m) return null
  const num = m[1]
  const prefix2 = num.slice(0, 2)
  if (m[2] === 'SH') return prefix2 === '68' ? '000688.SH' : '000001.SH'
  if (m[2] === 'SZ') return prefix2 === '30' ? '399006.SZ' : '399001.SZ'
  if (m[2] === 'BJ') return '899050.BJ'
  return null
}

/** RS 相对强度：按板块自动匹配基准指数，并按 day 键对齐主图 K 线 */
export function useKlineRsBenchmark({
  showRS,
  activeKlt,
  getCode,
  adjustFlagForRequest,
  syncIndicators,
}) {
  const rsBenchRows = ref([])
  const rsBenchKey = ref('')
  const rsBenchLoading = ref(false)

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
    const bench = rsBenchmarkCodeFor(getCode())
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
      if (showRS.value && list.length) syncIndicators()
    } catch {
      rsBenchRows.value = []
      rsBenchKey.value = ''
    } finally {
      rsBenchLoading.value = false
    }
  }

  watch(
    () => [showRS.value, activeKlt.value, getCode(), adjustFlagForRequest.value],
    () => { ensureRsBenchmark() },
    { immediate: true },
  )

  return { rsBenchCloseMap, ensureRsBenchmark }
}
