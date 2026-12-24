import { onUnmounted } from 'vue'

// 轮询封装：
// - 窗口隐藏（最小化/切走标签页/隐藏到托盘）时自动暂停，恢复可见后自动续跑并立即补采一次
// - Wails/WebView2 隐藏到托盘或最小化后恢复时，visibilitychange 可能漏发或 document.hidden
//   状态滞后，导致定时器永久停住（需切换页面重新挂载才刷新）；这里额外用 focus/pageshow/
//   首次交互兜底恢复轮询
// - 组件卸载时自动清理，无需手写 onUnmounted + clearInterval
// - start/stop 可重复调用，内部保证不叠加定时器
export function usePolling(fn, interval, { pauseOnHidden = true, immediate = false } = {}) {
  let timer = null
  let running = false
  let pausedByHidden = false
  let disposed = false

  function invoke() {
    try {
      const ret = fn()
      if (ret && typeof ret.catch === 'function') {
        ret.catch(err => console.error('usePolling callback error:', err))
      }
    } catch (err) {
      console.error('usePolling callback error:', err)
    }
  }

  function startTimer() {
    if (disposed || timer !== null) return
    timer = setInterval(invoke, interval)
  }

  function start() {
    if (disposed) return
    running = true
    pausedByHidden = false
    if (timer !== null) return
    if (immediate) invoke()
    startTimer()
  }

  function stop() {
    running = false
    pausedByHidden = false
    if (timer !== null) {
      clearInterval(timer)
      timer = null
    }
  }

  function pause() {
    if (!running || timer === null) return
    pausedByHidden = true
    clearInterval(timer)
    timer = null
  }

  function resume() {
    if (disposed || !running || !pausedByHidden || timer !== null) return
    pausedByHidden = false
    // 恢复可见后立即补采一次，避免还要等完整轮询周期（首页/市场行情最长 60 秒）
    invoke()
    startTimer()
  }

  function onVisibilityChange() {
    if (!pauseOnHidden) return
    if (document.hidden) {
      // 窗口仍持有焦点说明页面实际可见，避免 WebView2 状态抖动误暂停
      if (typeof document.hasFocus === 'function' && document.hasFocus()) return
      pause()
    } else {
      resume()
    }
  }

  // 兜底：窗口恢复焦点/页面重新显示/用户首次交互时，若轮询仍处于隐藏暂停态则恢复。
  // 即使 WebView2 的 document.hidden 状态未及时更新，用户能操作窗口就说明已可见。
  function onVisibleFallback() {
    if (!pauseOnHidden) return
    if (pausedByHidden) resume()
  }

  if (pauseOnHidden) {
    document.addEventListener('visibilitychange', onVisibilityChange)
    window.addEventListener('focus', onVisibleFallback)
    window.addEventListener('pageshow', onVisibleFallback)
    window.addEventListener('pointerdown', onVisibleFallback, true)
    window.addEventListener('keydown', onVisibleFallback, true)
  }

  onUnmounted(() => {
    disposed = true
    stop()
    if (pauseOnHidden) {
      document.removeEventListener('visibilitychange', onVisibilityChange)
      window.removeEventListener('focus', onVisibleFallback)
      window.removeEventListener('pageshow', onVisibleFallback)
      window.removeEventListener('pointerdown', onVisibleFallback, true)
      window.removeEventListener('keydown', onVisibleFallback, true)
    }
  })

  return { start, stop }
}
