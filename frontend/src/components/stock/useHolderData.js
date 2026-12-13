import { ref } from 'vue'
import { GetStockHolderNumData } from '../../../wailsjs/go/main/StockService'

// 股东户数/筹码集中度：季度级低频数据，按自然月缓存到 localStorage（每月底报告期更新，跨月自动失效重拉）
export function useHolderData(stocks) {
  const holderInfoMap = ref({})
  const HOLDER_CACHE_PREFIX = 'holderInfo_'

  function holderCacheMonth() {
    const d = new Date()
    return `${d.getFullYear()}${String(d.getMonth() + 1).padStart(2, '0')}`
  }

  function readHolderCache(code) {
    try {
      const raw = localStorage.getItem(HOLDER_CACHE_PREFIX + holderCacheMonth() + '_' + code)
      return raw ? JSON.parse(raw) : null
    } catch (e) {
      return null
    }
  }

  function writeHolderCache(code, item) {
    try {
      localStorage.setItem(HOLDER_CACHE_PREFIX + holderCacheMonth() + '_' + code, JSON.stringify(item))
    } catch (e) { /* 缓存失败不影响展示 */ }
  }

  // 清理历史月份的缓存键，避免 localStorage 无限膨胀
  function pruneHolderCache() {
    const prefix = HOLDER_CACHE_PREFIX + holderCacheMonth() + '_'
    const stale = []
    for (let i = 0; i < localStorage.length; i++) {
      const key = localStorage.key(i)
      if (key && key.startsWith(HOLDER_CACHE_PREFIX) && !key.startsWith(prefix)) {
        stale.push(key)
      }
    }
    stale.forEach(key => localStorage.removeItem(key))
  }

  function isAShareCardCode(code) {
    const c = String(code || '').toLowerCase()
    return c.startsWith('sh') || c.startsWith('sz') || c.startsWith('bj')
  }

  function loadHolderData() {
    const pending = stocks.value.filter(code => isAShareCardCode(code) && !holderInfoMap.value[code])
    if (!pending.length) return
    // 命中月度缓存直接用，未命中的限流拉取（每批 8 个，避免瞬时打满数据源）
    let scheduled = false
    for (const code of pending) {
      const cached = readHolderCache(code)
      if (cached) {
        holderInfoMap.value[code] = cached
      } else if (!scheduled) {
        scheduled = true
        fetchHolderDataBatch(pending.filter(c => !readHolderCache(c)))
      }
    }
  }

  function fetchHolderDataBatch(codes) {
    const concurrency = 8
    let index = 0
    const worker = () => {
      if (index >= codes.length) return Promise.resolve()
      const code = codes[index++]
      return GetStockHolderNumData(code).then(res => {
        if (res) {
          holderInfoMap.value[code] = res
          writeHolderCache(code, res)
        }
      }).catch(() => {}).then(worker)
    }
    for (let i = 0; i < Math.min(concurrency, codes.length); i++) worker()
  }

  function holderNumText(item) {
    if (!item?.HOLDER_TOTAL_NUM) return '-'
    return Number(item.HOLDER_TOTAL_NUM).toLocaleString() + ' 户'
  }

  function holderDateText(item) {
    return String(item?.END_DATE || '').split(' ')[0]
  }

  // 股东人数环比：增加=趋于分散（红），减少=筹码趋于集中（绿）
  function holderRatioType(item) {
    const r = Number(item?.TOTAL_NUM_RATIO)
    if (!isFinite(r) || r === 0) return 'info'
    return r > 0 ? 'error' : 'success'
  }

  return {
    holderInfoMap,
    loadHolderData,
    holderNumText,
    holderDateText,
    holderRatioType,
    isAShareCardCode,
  }
}
