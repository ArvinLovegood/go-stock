// 弹幕聊天室分享工具：供各业务组件（AI 解读弹窗、AI 助手消息等）把 Markdown 文本
// 分享到弹幕聊天室。DanmuChatDrawer 在 App.vue 全局挂载一次，通过 window CustomEvent
// 接收（项目已有 BinanceTradingPanel 等组件使用同款跨组件事件模式），无需引入全局状态库。
import { UploadImageToImageBed } from '../../wailsjs/go/main/AgentService'
import { GetConfig } from '../../wailsjs/go/main/SystemService'

export const DANMU_SHARE_EVENT = 'go-stock:danmu-share'

// 超过该长度的 Markdown 自动转图片分享：聊天室气泡内长文阅读体验差，图片更直观
const LONG_TEXT_IMAGE_THRESHOLD = 500

// 长文转图片（渲染+上传图床）进行中标记：防止重复点击并发分享
let shareInFlight = false

/** 是否有分享正在转换中（调用方可据此禁用/显示 loading） */
export function isShareInFlight() {
  return shareInFlight
}

/**
 * 分享 Markdown 文本到弹幕聊天室（异步）。
 * 超过阈值的长文本自动渲染为图片（html2canvas）并上传图床，以图片消息分享；
 * 短文本原样发送 Markdown。转换失败时回落为纯文本，不阻断分享。
 * 事件由 DanmuChatDrawer 消费：已启用且 WS 已连接则发送并打开抽屉，
 * 否则由抽屉侧给出失败提示。
 * @param {string} markdown Markdown 文本
 * @param {string} [title] 可选标题（如对应的用户提问），转图片时显示在顶部
 * @returns {Promise<boolean>} false=内容为空或已有分享在进行中；true=已派发分享事件
 */
export async function shareToDanmuChat(markdown, title) {
  const text = String(markdown || '').trim()
  if (!text || shareInFlight) return false
  if (text.length > LONG_TEXT_IMAGE_THRESHOLD) {
    shareInFlight = true
    try {
      const imageUrl = await convertMarkdownToImage(text, title)
      dispatchShare(imageUrl || text)
    } finally {
      shareInFlight = false
    }
    return true
  }
  dispatchShare(text)
  return true
}

function dispatchShare(text) {
  window.dispatchEvent(new CustomEvent(DANMU_SHARE_EVENT, { detail: { text } }))
}

/**
 * 将 Markdown 渲染为图片并上传图床，返回图片 URL（失败返回空字符串）。
 * 复用 AI 解读弹窗同款方案：离屏挂载 md-editor-v3 的 MdPreview（github 预览主题），
 * 叠加 newsList.vue .ai-news-md 同款紧凑排版样式，html2canvas 2 倍缩放截图，观感与解读导出一致。
 * 背景配色跟随当前应用主题（GetConfig().darkTheme）：暗色出深底浅字，亮色出白底深字。
 */
async function convertMarkdownToImage(markdown, title) {
  let host = null
  let app = null
  try {
    const [{ createApp, h, nextTick }, { MdPreview }, { default: html2canvas }] = await Promise.all([
      import('vue'),
      import('md-editor-v3'),
      import('html2canvas'),
    ])
    await Promise.all([
      import('md-editor-v3/lib/preview.css'),
      import('md-editor-v3/lib/style.css'),
    ])
    // 跟随当前应用主题：暗色背景取 #1e1e1e（与 AI 解读导出图片同款），失败按亮色处理
    let dark = false
    try {
      const cfg = await GetConfig()
      dark = !!(cfg && cfg.darkTheme)
    } catch (e) {
      console.warn('[danmuShare] 读取主题配置失败，按亮色渲染:', e)
    }
    const bg = dark ? '#1e1e1e' : '#ffffff'
    const textColor = dark ? '#d4d4d8' : '#1f2328'
    const titleColor = dark ? '#e8e8e8' : '#1f2328'
    const borderColor = dark ? '#3a3a3a' : '#e5e7eb'
    host = document.createElement('div')
    host.style.cssText = `position:fixed;left:-9999px;top:0;width:720px;background:${bg};`
    host.innerHTML = `
      <style>
        .danmu-share-title { display: ${title ? 'block' : 'none'}; font-size: 15px; font-weight: 600; color: ${titleColor};
          padding: 16px 20px 10px; border-bottom: 1px solid ${borderColor}; text-align: left; }
        .danmu-share-md .md-editor-preview-wrapper { padding: 12px 20px 16px; text-align: left; }
        .danmu-share-md .md-editor-preview { font-size: 13px; line-height: 1.6; text-align: left; color: ${textColor}; }
        .danmu-share-md .md-editor-preview h1, .danmu-share-md .md-editor-preview h2,
        .danmu-share-md .md-editor-preview h3, .danmu-share-md .md-editor-preview h4 {
          font-size: 13.5px; font-weight: 600; line-height: 1.5; margin: 10px 0 6px; padding: 0 0 4px;
          border-bottom: none; text-align: left; }
        .danmu-share-md .md-editor-preview p { margin: 4px 0; white-space: pre-wrap; word-break: break-word; }
        .danmu-share-md .md-editor-preview ul, .danmu-share-md .md-editor-preview ol { margin: 4px 0; padding-left: 20px; }
        .danmu-share-md .md-editor-preview li { margin: 2px 0; }
        .danmu-share-md .md-editor-preview hr { margin: 8px 0; }
        .danmu-share-md .md-editor-preview blockquote { margin: 6px 0; padding: 2px 10px; font-size: 12.5px; }
        .danmu-share-md .md-editor-preview table { font-size: 12.5px; }
        .danmu-share-md .md-editor-preview strong { font-weight: 600; }
      </style>
      <div class="danmu-share-title"></div>`
    document.body.appendChild(host)
    if (title) host.querySelector('.danmu-share-title').textContent = title
    const mountEl = document.createElement('div')
    mountEl.className = 'danmu-share-md'
    host.appendChild(mountEl)
    app = createApp({
      render: () => h(MdPreview, {
        modelValue: markdown,
        theme: dark ? 'dark' : 'light',
        previewTheme: 'github',
        codeFoldable: false,
        noIconfont: true,
      }),
    })
    app.mount(mountEl)
    await nextTick()
    // 等待 MdPreview 内部异步渲染（代码高亮等）完成再截图
    await new Promise((resolve) => setTimeout(resolve, 200))
    const canvas = await html2canvas(host, { scale: 2, backgroundColor: bg, useCORS: true, logging: false })
    const dataUrl = canvas.toDataURL('image/png')
    const url = await UploadImageToImageBed(dataUrl, `danmu-share-${Date.now()}.png`)
    return typeof url === 'string' && url.startsWith('http') ? url : ''
  } catch (e) {
    console.warn('[danmuShare] 长文本转图片失败，回落文本分享:', e)
    return ''
  } finally {
    if (app) app.unmount()
    host?.remove()
  }
}

