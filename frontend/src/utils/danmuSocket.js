// 弹幕 WebSocket 封装：统一服务地址，断线自动重连（指数退避，重连成功后重置）
const DANMU_WS_URL = 'ws://8.134.249.145:16688/ws'

export function createDanmuSocket(onMessage, onError) {
  let ws = null
  let closed = false
  let retry = 0
  const delays = [3000, 5000, 10000, 30000]

  function connect() {
    if (closed) return
    ws = new WebSocket(DANMU_WS_URL)
    ws.onopen = () => {
      retry = 0
    }
    ws.onmessage = (event) => onMessage(event)
    ws.onerror = (error) => {
      if (onError) onError(error)
    }
    ws.onclose = () => {
      if (closed) return
      const delay = delays[Math.min(retry, delays.length - 1)]
      retry++
      setTimeout(connect, delay)
    }
  }

  connect()

  return {
    send(data) {
      if (ws && ws.readyState === WebSocket.OPEN) {
        ws.send(data)
      }
    },
    close() {
      closed = true
      if (ws) ws.close()
    }
  }
}
