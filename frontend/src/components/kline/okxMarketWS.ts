// OKX 公共 WebSocket 行情桥（Wails 事件 okxMarketPush）。
// 后端 okx_ws.go 维持单一 WS 连接并按 channel|instId 引用计数订阅；
// 前端这里再做一层本地引用计数 + 单例监听分发，避免多个组件（K 线图 / 交易面板）
// 反复注册/注销 Wails 事件互相影响。
import { EventsOff, EventsOn } from '../../../wailsjs/runtime'
import { SubscribeOKXMarket, UnsubscribeOKXMarket, SubscribeOKXPrivate, UnsubscribeOKXPrivate } from '../../../wailsjs/go/main/TradeService'

export interface OKXWSCandle {
  ts: number
  open: number
  high: number
  low: number
  close: number
  vol: number
  volCcy: number
  confirm: boolean
}

export interface OKXWSTicker {
  instId: string
  last: string
  askPx: string
  bidPx: string
  open24h: string
  high24h: string
  low24h: string
  vol24h: string
  volCcy24h: string
  ts: string
}

export interface OKXMarketPush {
  channel: string
  instId: string
  candle?: OKXWSCandle
  ticker?: OKXWSTicker
}

type PushHandler = (msg: OKXMarketPush) => void

const handlers = new Set<PushHandler>()
let offRuntime: (() => void) | null = null

/** 注册推送监听（内部单例监听 Wails 事件）；返回注销函数 */
export function onOKXMarketPush(cb: PushHandler): () => void {
  handlers.add(cb)
  if (!offRuntime) {
    const off = EventsOn('okxMarketPush', (payload: any) => {
      if (!payload) return
      const msg = payload as OKXMarketPush
      for (const h of Array.from(handlers)) {
        try {
          h(msg)
        } catch (e) {
          console.warn('[okxMarketWS] handler error:', e)
        }
      }
    })
    offRuntime = typeof off === 'function'
      ? off
      : () => { try { EventsOff('okxMarketPush') } catch { /* ignore */ } }
  }
  return () => {
    handlers.delete(cb)
    if (!handlers.size && offRuntime) {
      try { offRuntime() } catch { /* ignore */ }
      offRuntime = null
    }
  }
}

// 本地订阅引用计数：同一 channel|instId 只在 0→1 时通知后端，1→0 时退订
const subCounts = new Map<string, number>()

export function subscribeOKXMarket(channel: string, instId: string) {
  const ch = String(channel || '').trim()
  const id = String(instId || '').trim().toUpperCase()
  if (!ch || !id) return
  const key = `${ch}|${id}`
  const n = subCounts.get(key) || 0
  subCounts.set(key, n + 1)
  if (n > 0) return
  try {
    Promise.resolve(SubscribeOKXMarket(ch, id)).catch(() => { /* 后端/桥接失败静默，REST 轮询兜底 */ })
  } catch { /* ignore */ }
}

export function unsubscribeOKXMarket(channel: string, instId: string) {
  const ch = String(channel || '').trim()
  const id = String(instId || '').trim().toUpperCase()
  if (!ch || !id) return
  const key = `${ch}|${id}`
  const n = subCounts.get(key) || 0
  if (n <= 0) return
  if (n > 1) {
    subCounts.set(key, n - 1)
    return
  }
  subCounts.delete(key)
  try {
    Promise.resolve(UnsubscribeOKXMarket(ch, id)).catch(() => { /* ignore */ })
  } catch { /* ignore */ }
}

/** 东财 klt → OKX bar（OKX 不支持的周期返回空串） */
export const OKX_KLT_TO_BAR: Record<string, string> = {
  '1': '1m',
  '3': '3m',
  '5': '5m',
  '15': '15m',
  '30': '30m',
  '60': '1H',
  '120': '2H',
  '240': '4H',
  '360': '6H',
  '720': '12H',
  '101': '1D',
  '102': '1W',
  '103': '1M',
}

/** klt → K 线 WS 频道名（candle1m 等；不支持返回空串） */
export function okxKltCandleChannel(klt: string): string {
  const bar = OKX_KLT_TO_BAR[String(klt || '')] || ''
  return bar ? `candle${bar}` : ''
}

/** 图表代码 ok:BTC-USDT-SWAP → OKX instId */
export function okxInstIdFromCode(code: string): string {
  const raw = String(code || '').trim()
  if (!/^ok:/i.test(raw)) return ''
  return raw.slice(3).toUpperCase()
}

// ===== OKX 私有交易频道（account / positions / orders）即时变动通知 =====

export interface OKXPrivatePush {
  env: 'sim' | 'live'
  channel: string // account / positions / orders
  instId?: string
}

type PrivateHandler = (msg: OKXPrivatePush) => void
const privateHandlers = new Set<PrivateHandler>()
let offPrivateRuntime: (() => void) | null = null

/** 注册私有频道变动通知监听；返回注销函数 */
export function onOKXPrivatePush(cb: PrivateHandler): () => void {
  privateHandlers.add(cb)
  if (!offPrivateRuntime) {
    const off = EventsOn('okxPrivatePush', (payload: any) => {
      if (!payload) return
      const msg = payload as OKXPrivatePush
      for (const h of Array.from(privateHandlers)) {
        try {
          h(msg)
        } catch (e) {
          console.warn('[okxMarketWS] private handler error:', e)
        }
      }
    })
    offPrivateRuntime = typeof off === 'function'
      ? off
      : () => { try { EventsOff('okxPrivatePush') } catch { /* ignore */ } }
  }
  return () => {
    privateHandlers.delete(cb)
    if (!privateHandlers.size && offPrivateRuntime) {
      try { offPrivateRuntime() } catch { /* ignore */ }
      offPrivateRuntime = null
    }
  }
}

const privateCounts = new Map<string, number>()

/** 订阅私有交易频道（模拟盘/实盘各自独立，引用计数去重） */
export function subscribeOKXPrivate(simulated: boolean) {
  const key = simulated ? 'sim' : 'live'
  const n = privateCounts.get(key) || 0
  privateCounts.set(key, n + 1)
  if (n > 0) return
  try {
    Promise.resolve(SubscribeOKXPrivate(!!simulated)).catch(() => { /* 失败静默，REST 轮询兜底 */ })
  } catch { /* ignore */ }
}

export function unsubscribeOKXPrivate(simulated: boolean) {
  const key = simulated ? 'sim' : 'live'
  const n = privateCounts.get(key) || 0
  if (n <= 0) return
  if (n > 1) {
    privateCounts.set(key, n - 1)
    return
  }
  privateCounts.delete(key)
  try {
    Promise.resolve(UnsubscribeOKXPrivate(!!simulated)).catch(() => { /* ignore */ })
  } catch { /* ignore */ }
}
