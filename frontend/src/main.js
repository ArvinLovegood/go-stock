import {createApp} from 'vue'
import naive from 'naive-ui'
import App from './App.vue'
import router from './router/router'
// 引入组件库的少量全局样式变量
import 'tdesign-vue-next/es/style/index.css';
import {BrowserOpenURL} from '../wailsjs/runtime'

// 全局外链点击委托：应用内所有 http(s) 外链（含 AI 对话里渲染的 markdown 链接、linkify 自动链接）
// 统一在系统默认浏览器新窗口打开，避免 WebView2 内跳转打断当前页面
document.addEventListener('click', (event) => {
  const target = event.target
  const anchor = target && typeof target.closest === 'function' ? target.closest('a[href]') : null
  if (!anchor) return
  const href = anchor.getAttribute('href') || ''
  if (!/^https?:\/\//i.test(href)) return
  event.preventDefault()
  try {
    BrowserOpenURL(href)
  } catch {
    window.open(href, '_blank', 'noopener,noreferrer')
  }
})

const app = createApp(App)

app.config.errorHandler = (err) => {
  if (err.message && err.message.includes('ResizeObserver')) {
    return
  }
  console.error(err)
}

window.addEventListener('error', (event) => {
  if (event.message && event.message.includes('ResizeObserver')) {
    event.preventDefault()
    return true
  }
})

window.addEventListener('unhandledrejection', (event) => {
  if (event.reason && event.reason.message && event.reason.message.includes('ResizeObserver')) {
    event.preventDefault()
    return true
  }
})

app.use(router)
app.use(naive)
app.mount('#app')