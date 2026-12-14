// 弹幕 WebSocket 封装：断线自动重连（指数退避，重连成功后重置）
//
// 服务地址从设置页「提示词广场地址」（GetConfig().promptPlazaApiBase）推导：
//   取其 host + 端口（未写端口时默认 1918），直连弹幕服务 ws://{host}:{port}/ws
//   例：https://sparkmemory.top/api → ws://sparkmemory.top:1918/ws
// 注意：不走 wss（nginx 443 站点开启 http2，不支持 WebSocket 升级握手，会返回 400）；
//       明文 ws 直连 Go 服务与旧版行为一致，Wails 客户端允许。
import { GetConfig } from '../../wailsjs/go/main/SystemService'

const DANMU_DEFAULT_PORT = '1918'
const DEFAULT_DANMU_WS_URL = 'ws://go-stock.sparkmemory.top:1918/ws'
const PLAZA_TOKEN_KEY = 'promptPlazaToken'

async function resolveDanmuWsUrl() {
  try {
    const cfg = await GetConfig()
    const base = String(cfg?.promptPlazaApiBase || '').trim()
    if (!base) return withClientParams(DEFAULT_DANMU_WS_URL)
    const u = new URL(base)
    if (!u.hostname) return withClientParams(DEFAULT_DANMU_WS_URL)
    return withClientParams(`ws://${u.hostname}:${u.port || DANMU_DEFAULT_PORT}/ws`)
  } catch (_) {
    return withClientParams(DEFAULT_DANMU_WS_URL)
  }
}

// 附加客户端标识与登录 token（服务端升级前校验 JWT，未登录拒绝连接）。
// token 在每次 connect 时实时读取：登录成功后的下一次重连即可拿到新 token，
// token 过期导致被服务端拒绝时也会随指数退避重连，重新登录后自动恢复。
function withClientParams(url) {
  const token = String(localStorage.getItem(PLAZA_TOKEN_KEY) || '').trim()
  return `${url}?client=go-stock&token=${encodeURIComponent(token)}`
}

export function createDanmuSocket(onMessage, onError, onStatus) {
  let ws = null
  let closed = false
  let retry = 0
  const delays = [3000, 5000, 10000, 30000]

  async function connect() {
    if (closed) return
    const url = await resolveDanmuWsUrl()
    if (closed) return
    console.info('[danmu] connecting:', url)
    if (onStatus) onStatus('connecting')
    ws = new WebSocket(url)
    ws.onopen = () => {
      retry = 0
      console.info('[danmu] connected:', url)
      if (onStatus) onStatus('open')
    }
    ws.onmessage = (event) => onMessage(event)
    ws.onerror = (error) => {
      console.warn('[danmu] error:', url)
      if (onError) onError(error)
    }
    ws.onclose = () => {
      if (closed) {
        if (onStatus) onStatus('closed')
        return
      }
      const delay = delays[Math.min(retry, delays.length - 1)]
      retry++
      console.warn(`[danmu] closed, retry in ${delay}ms`)
      if (onStatus) onStatus('reconnecting')
      setTimeout(connect, delay)
    }
  }

  connect()

  return {
    /** 发送弹幕；socket 未就绪时返回 false（不静默丢弃，由调用方提示用户） */
    send(data) {
      if (ws && ws.readyState === WebSocket.OPEN) {
        ws.send(data)
        return true
      }
      return false
    },
    close() {
      closed = true
      if (ws) ws.close()
    }
  }
}
