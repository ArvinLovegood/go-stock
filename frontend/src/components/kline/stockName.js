import { GetStockList } from '../../../wailsjs/go/main/StockService'

/**
 * 股票名称补全：只传代码没传名称时（如 AI 消息里点击代码打开 K 线），
 * 从本地股票库（GetStockList）反查名称，带内存缓存，查不到返回空串。
 */
const nameCache = new Map()

/** 去掉市场前后缀，得到用于匹配的基础代码（000333.SZ / sh000333 / gb_aapl / AAPL.US → 000333 / aapl） */
function normalizeCode(code) {
  return String(code || '')
    .toLowerCase()
    .replace(/^(gb_|sh|sz|bj|hk|us)/, '')
    .replace(/\.(sh|sz|bj|hk|us)$/i, '')
    .trim()
}

/** 按代码补全股票名称；支持东财格式（000333.SZ）、内部格式（sh000333、gb_aapl）等 */
export async function resolveStockName(code) {
  const base = normalizeCode(code)
  if (!base) return ''
  if (nameCache.has(base)) return nameCache.get(base)
  try {
    const list = (await GetStockList(base)) || []
    let name = ''
    for (const item of list) {
      if (normalizeCode(item.ts_code) === base && item.name) {
        name = item.name
        break
      }
    }
    nameCache.set(base, name)
    return name
  } catch (_) {
    // 静默失败：查不到名称不阻断 K 线图打开
    return ''
  }
}

// 全量股票 名称→代码 映射缓存（进程内只加载一次）：本地股票库包含
// A股/指数/港股/美股全量，用于 AI 输出中识别任意已知股票名称并注入 K 线点击
let allStockNameMapPromise = null

/**
 * 加载全量股票名称映射（名称 → ts_code，如 紫光股份 → 000938.SZ）。
 * 进程内缓存单次加载，失败时允许下次重试；失败返回空 Map，不阻断调用方。
 */
export function loadAllStockNameMap() {
  if (!allStockNameMapPromise) {
    allStockNameMapPromise = GetStockList('')
      .then(list => {
        const map = new Map()
        for (const item of list || []) {
          const name = String(item.name || '').trim()
          const code = String(item.ts_code || '').trim()
          if (name && code && name.length >= 2 && !map.has(name)) {
            map.set(name, code)
          }
        }
        return map
      })
      .catch(() => {
        allStockNameMapPromise = null
        return new Map()
      })
  }
  return allStockNameMapPromise
}
