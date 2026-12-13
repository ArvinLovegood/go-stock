import { onUnmounted } from 'vue'

// 轮询封装：
// - 窗口隐藏（最小化/切走标签页）时自动暂停，恢复可见后自动续跑，省 CPU 与接口配额
// - 组件卸载时自动清理，无需手写 onUnmounted + clearInterval
// - start/stop 可重复调用，内部保证不叠加定时器
export function usePolling(fn, interval, { pauseOnHidden = true, immediate = false } = {}) {
  let timer = null
  let pausedByHidden = false

  function start() {
    if (timer !== null) return
    if (immediate) fn()
    timer = setInterval(fn, interval)
  }

  function stop() {
    if (timer !== null) {
      clearInterval(timer)
      timer = null
    }
  }

  function onVisibilityChange() {
    if (!pauseOnHidden) return
    if (document.hidden) {
      if (timer !== null) {
        pausedByHidden = true
        stop()
      }
    } else if (pausedByHidden) {
      pausedByHidden = false
      start()
    }
  }

  if (pauseOnHidden) {
    document.addEventListener('visibilitychange', onVisibilityChange)
  }

  onUnmounted(() => {
    stop()
    if (pauseOnHidden) {
      document.removeEventListener('visibilitychange', onVisibilityChange)
    }
  })

  return { start, stop }
}
