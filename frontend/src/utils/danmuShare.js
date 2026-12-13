// 弹幕聊天室分享工具：供各业务组件（AI 解读弹窗、AI 助手消息等）把 Markdown 文本
// 分享到弹幕聊天室。DanmuChatDrawer 在 App.vue 全局挂载一次，通过 window CustomEvent
// 接收（项目已有 BinanceTradingPanel 等组件使用同款跨组件事件模式），无需引入全局状态库。
export const DANMU_SHARE_EVENT = 'go-stock:danmu-share'

/**
 * 分享 Markdown 文本到弹幕聊天室。
 * 事件由 DanmuChatDrawer 消费：已启用且 WS 已连接则发送并打开抽屉，
 * 否则由抽屉侧给出失败提示。返回是否成功派发事件（组件无需处理后续逻辑）。
 * @param {string} markdown Markdown 文本
 * @returns {boolean}
 */
export function shareToDanmuChat(markdown) {
  const text = String(markdown || '').trim()
  if (!text) return false
  window.dispatchEvent(new CustomEvent(DANMU_SHARE_EVENT, { detail: { text } }))
  return true
}
