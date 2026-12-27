import { nextTick, ref } from 'vue'
import { ShareText, SaveImage } from '../../../wailsjs/go/main/SystemService'
import { SubmitAgentFeedback, ExportSessionMarkdown } from '../../../wailsjs/go/main/AgentService'
import { models } from '../../../wailsjs/go/models'
import { shareToDanmuChat, isShareInFlight } from '../../utils/danmuShare'

export function useAgentShareExport({
  message,
  messages,
  sessionId,
  sessionOrder,
  activeSessionId,
  inputValue,
  showHint,
  darkTheme,
  agentMode,
}) {
  const shareLoading = ref(false)
  const exportImageKey = ref('')
  const shareTipVisible = ref(false)
  const shareTipText = ref('')

async function copyAiContent(msg) {
  const text = (msg?.content ?? '').trim()
  if (!text) {
    message.warning('暂无可复制的 AI 正文内容')
    return
  }
  try {
    if (navigator && navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text)
      message.success('已复制 AI 回答内容')
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      document.execCommand('copy')
      document.body.removeChild(textarea)
      message.success('已复制 AI 回答内容')
    }
  } catch (e) {
    message.error('复制失败，请手动选择文本')
  }
}

// ---- 导出会话为 Markdown（参考 ChatGPT/Claude 数据导出）：拼接全部问答，由 Go 弹出系统保存对话框选择位置写入 ----
function exportSessionMarkdown() {
  const list = (messages.value || [])
  if (!list.some(m => m.role === 'user' && m.content)) {
    message.warning('当前会话暂无可导出的对话内容')
    return
  }
  const lines = ['# go-stock AI 助手 · 对话记录', '', `> 会话ID：${sessionId.value} ｜ 导出时间：${new Date().toLocaleString()}`, '']
  for (const m of list) {
    if (m.role === 'user') {
      const imgs = Array.isArray(m.images) && m.images.length ? `\n\n（附图 ${m.images.length} 张）` : ''
      lines.push(`## 🙋 提问`, '', (m.content || '') + imgs, '')
    } else if (m.content || m.jsonMarkdown) {
      const model = m.modelName ? `（${m.modelName}）` : ''
      lines.push(`## 🤖 回答${model}`, '', m.jsonMarkdown || m.content || '', '')
    }
    lines.push('---', '')
  }
  const item = sessionOrder.value.find(s => s.sessionId === activeSessionId.value)
  const safe = (item?.title || 'AI对话').replace(/[\\/:*?"<>|\r\n]/g, '_').slice(0, 40)
  ExportSessionMarkdown(safe, lines.join('\n'))
    .then(res => {
      if (res === 'cancelled') return // 用户取消保存，不提示
      if (res) {
        message.error(res)
        return
      }
      message.success('已导出当前会话为 Markdown 文件')
    })
    .catch(e => {
      message.error('导出失败：' + (e?.message ?? e))
    })
}

// ---- 导出单轮分析为 Markdown（对话卡片"导出MD"按钮）：本次问答另存为 .md，复用 Go 保存对话框 ----
function exportGroupMarkdown(group) {
  const q = group?.userMsg?.content || ''
  const a = group?.assistantMsg
  const body = a?.jsonMarkdown || a?.content || ''
  if (!q && !body) {
    message.warning('本轮暂无可导出的内容')
    return
  }
  const lines = ['# go-stock AI 助手 · 分析记录', '', `> 导出时间：${new Date().toLocaleString()}`, '']
  const imgs = Array.isArray(group.userMsg?.images) && group.userMsg.images.length ? `\n\n（附图 ${group.userMsg.images.length} 张）` : ''
  if (q) lines.push('## 🙋 提问', '', q + imgs, '')
  if (body) {
    const model = a?.modelName ? `（${a.modelName}）` : ''
    lines.push(`## 🤖 分析结果${model}`, '', body, '')
  }
  const digest = q.replace(/\s+/g, ' ').trim().slice(0, 30)
  const safe = (digest || 'AI分析').replace(/[\\/:*?"<>|\r\n]/g, '_') || 'AI分析'
  ExportSessionMarkdown(safe, lines.join('\n'))
    .then(res => {
      if (res === 'cancelled') return
      if (res) {
        message.error(res)
        return
      }
      message.success('已导出本次分析为 Markdown 文件')
    })
    .catch(e => {
      message.error('导出失败：' + (e?.message ?? e))
    })
}

// ---- 引用追问（参考 ChatGPT quote reply）：把某轮回答摘要注入输入框，针对该结论继续提问 ----
function quoteGroup(group) {
  const a = group?.assistantMsg
  const src = (a?.jsonMarkdown || a?.content || '').replace(/[#*`>|]/g, '').replace(/\s+/g, ' ').trim()
  if (!src) {
    message.warning('本轮暂无可引用的内容')
    return
  }
  const q = (group.userMsg?.content || '').replace(/[#*`>|]/g, '').replace(/\s+/g, ' ').trim().slice(0, 60)
  const digest = src.length > 120 ? src.slice(0, 120) + '…' : src
  const block = `> 引用「${q}」的回答：${digest}\n`
  inputValue.value = inputValue.value ? inputValue.value.replace(/\s*$/, '\n') + block : block
  showHint('已引用本轮回答，请继续输入你的问题')
  nextTick(() => document.querySelector('.chat-footer-input textarea')?.focus())
}

// 提交对某条回答的反馈（👍 直接提交；👎 先弹理由框，可跳过），group 含 userMsg(问题) 与 assistantMsg(回答)
function submitFeedback(group, rating, reason = '') {
  const question = group.userMsg?.content ?? ''
  const response = group.assistantMsg?.rawContent || group.assistantMsg?.content || ''
  const fb = models.AgentFeedback.createFrom({
    sessionId: sessionId.value,
    question: question,
    response: response,
    rating: rating,
    reason: reason,
    mode: agentMode.value === 'auto' ? '' : agentMode.value,
  })
  SubmitAgentFeedback(fb)
    .then(() => {
      if (group.assistantMsg) group.assistantMsg.feedback = rating
      message.success(rating === 1 ? '感谢反馈，我会继续优化' : '已收到，我会改进')
    })
    .catch((e) => {
      console.error('submit feedback error', e)
    })
}

// ---- 👎 理由弹窗 ----
const feedbackDialogShow = ref(false)
const feedbackReasonPreset = ref(null)
const feedbackReasonText = ref('')
const feedbackTargetGroup = ref(null)
// 预设理由选项：与 user-profile.vue 的 classifyFeedbackReason 分类对应，便于画像学习归类
const feedbackReasonOptions = [
  {label: '数据不准 / 过时', value: '数据不准'},
  {label: '逻辑推理有误', value: '逻辑有误'},
  {label: '太啰嗦 / 格式不佳', value: '太啰嗦'},
  {label: '风险提示不合我的风格', value: '风险偏好不符'},
  {label: '没结合我的持仓 / 关注', value: '没结合我的持仓'},
]

function openFeedbackDialog(group) {
  if (!group) return
  feedbackTargetGroup.value = group
  feedbackReasonPreset.value = null
  feedbackReasonText.value = ''
  feedbackDialogShow.value = true
}

// 拼接预设 + 自由文本
function buildFeedbackReason() {
  return [feedbackReasonPreset.value, feedbackReasonText.value.trim()]
    .filter(Boolean).join('；')
}

function confirmFeedbackSubmit() {
  const group = feedbackTargetGroup.value
  feedbackDialogShow.value = false
  if (group) submitFeedback(group, -1, buildFeedbackReason())
}

// 跳过：不填理由直接提交 👎
function submitFeedbackSkip() {
  const group = feedbackTargetGroup.value
  feedbackDialogShow.value = false
  if (group) submitFeedback(group, -1, '')
}

function shareTextToCommunity(text, title) {
  if (shareLoading.value) return
  shareLoading.value = true
  shareTipText.value = '正在分享到社区...'
  shareTipVisible.value = true
  // title 传用户提问；后端优先从正文提取标题，提取不到时用 title 兜底
  ShareText(text, title || '')
    .then((msg) => {
      shareTipText.value = msg
      shareTipVisible.value = true
    })
    .catch((err) => {
      shareTipText.value = '分享失败: ' + (err?.message ?? err)
      shareTipVisible.value = true
    })
    .finally(() => {
      shareLoading.value = false
    })
}

function findPrecedingUserQuestion(assistantMsg) {
  if (!assistantMsg) return ''
  const idx = messages.value.indexOf(assistantMsg)
  if (idx < 0) return ''
  for (let i = idx - 1; i >= 0; i--) {
    const m = messages.value[i]
    if (m?.role === 'user') {
      const q = (m?.content ?? '').trim()
      if (q) return q
    }
  }
  return ''
}

function shareAiContent(msg) {
  const text = (msg?.content ?? '').trim()
  if (!text) {
    shareTipText.value = '暂无可分享的 AI 正文内容'
    shareTipVisible.value = true
    return
  }
  // title 传该回复对应的用户提问，后端提取不到标题时用它兜底
  shareTextToCommunity(text, findPrecedingUserQuestion(msg))
}

// 分享目标下拉：community=社区网站（提示词广场），danmu=弹幕聊天室
const shareTargetOptions = [
  { label: '分享到社区网站', key: 'community' },
  { label: '分享到项目公告和通知', key: 'danmu' },
]

async function shareAiToDanmu(msg) {
  const text = (msg?.content ?? '').trim()
  if (!text) {
    shareTipText.value = '暂无可分享的 AI 回答内容'
    shareTipVisible.value = true
    return
  }
  if (isShareInFlight()) {
    shareTipText.value = '分享正在处理中，请稍候'
    shareTipVisible.value = true
    return
  }
  // 长文本需渲染图片并上传图床，耗时数秒，期间按钮 loading 防重复点击
  shareLoading.value = true
  try {
    await shareToDanmuChat(text, findPrecedingUserQuestion(msg))
  } finally {
    shareLoading.value = false
  }
}

/** MessageGroup 分享下拉选择：按 key 分发到社区或聊天室 */
function onShareTargetSelect(key, msg) {
  if (key === 'danmu') {
    shareAiToDanmu(msg)
  } else {
    shareAiContent(msg)
  }
}

/** 头部分享下拉：分享最近一条 AI 回复 */
async function onShareHeaderSelect(key) {
  if (key === 'danmu') {
    const text = getLastAssistantContent()
    if (!text) {
      shareTipText.value = '暂无可分享的 AI 回复内容'
      shareTipVisible.value = true
      return
    }
    if (isShareInFlight()) {
      shareTipText.value = '分享正在处理中，请稍候'
      shareTipVisible.value = true
      return
    }
    shareLoading.value = true
    try {
      await shareToDanmuChat(text, getLastUserQuestion())
    } finally {
      shareLoading.value = false
    }
  } else {
    shareAiToCommunity()
  }
}

function getLastAssistantContent() {
  for (let i = messages.value.length - 1; i >= 0; i--) {
    const m = messages.value[i]
    if (m?.role === 'assistant') {
      const text = (m?.content ?? '').trim()
      if (text) return text
    }
  }
  return ''
}

function getLastUserQuestion() {
  for (let i = messages.value.length - 1; i >= 0; i--) {
    const m = messages.value[i]
    if (m?.role === 'user') {
      const q = (m?.content ?? '').trim()
      if (q) return q
    }
  }
  return ''
}

function shareAiToCommunity() {
  const text = getLastAssistantContent()
  if (!text) {
    shareTipText.value = '暂无可分享的 AI 回复内容'
    shareTipVisible.value = true
    return
  }
  // title 传最近的用户提问，后端提取不到标题时用它兜底
  shareTextToCommunity(text, getLastUserQuestion())
}

async function exportAiReplyImage(assistantIndex, evt) {
  const msg = messages.value[assistantIndex]
  if (msg?.role !== 'assistant') return
  if (!(msg.content ?? '').trim()) {
    shareTipText.value = '暂无可导出的 AI 回答内容'
    shareTipVisible.value = true
    return
  }
  const editorId = 'agent-msg-' + assistantIndex
  const bubble = evt?.currentTarget?.closest?.('.msg-bubble')
  const key = String(assistantIndex)
  if (exportImageKey.value) return
  exportImageKey.value = key
  await nextTick()
  try {
    const target = document.getElementById(`${editorId}-preview-wrapper`) ||
      document.getElementById(`${editorId}-preview`) ||
      bubble?.querySelector('.md-editor-preview') ||
      null
    if (!target) {
      shareTipText.value = '未找到预览区域，请展开回答后重试'
      shareTipVisible.value = true
      return
    }
    const savedStyles = []
    const overflowParents = []
    let el = target.parentElement
    while (el && el !== document.body) {
      const style = getComputedStyle(el)
      if (style.overflow === 'hidden' || style.overflowY === 'hidden' || style.overflowY === 'auto' || style.overflowY === 'scroll') {
        savedStyles.push({ el, overflow: el.style.overflow, overflowY: el.style.overflowY, height: el.style.height, maxHeight: el.style.maxHeight })
        overflowParents.push(el)
        el.style.overflow = 'visible'
        el.style.overflowY = 'visible'
        el.style.height = 'auto'
        el.style.maxHeight = 'none'
      }
      el = el.parentElement
    }
    const savedTargetStyle = { height: target.style.height, maxHeight: target.style.maxHeight, overflow: target.style.overflow, overflowY: target.style.overflowY }
    target.style.height = 'auto'
    target.style.maxHeight = 'none'
    target.style.overflow = 'visible'
    target.style.overflowY = 'visible'
    await nextTick()
    const {default: html2canvas} = await import('html2canvas')
    const canvas = await html2canvas(target, {
      useCORS: true,
      scale: 2,
      allowTaint: true,
      logging: false,
      backgroundColor: darkTheme.value ? '#1e1e1e' : '#ffffff'
    })
    target.style.height = savedTargetStyle.height
    target.style.maxHeight = savedTargetStyle.maxHeight
    target.style.overflow = savedTargetStyle.overflow
    target.style.overflowY = savedTargetStyle.overflowY
    savedStyles.forEach(({ el, overflow, overflowY, height, maxHeight }) => {
      el.style.overflow = overflow
      el.style.overflowY = overflowY
      el.style.height = height
      el.style.maxHeight = maxHeight
    })
    const dataUrl = canvas.toDataURL('image/png')
    const base64 = dataUrl.replace(/^data:image\/png;base64,/, '')
    const safeTime = new Date().toISOString().slice(0, 19).replace(/[:.]/g, '-')
    const result = await SaveImage(`go-stock-agent-${safeTime}`, base64)
    if (result && !result.includes('异常') && !result.includes('无法')) {
      shareTipText.value = '已导出为 PNG 图片：' + result
    } else {
      shareTipText.value = result || '导出取消'
    }
    shareTipVisible.value = true
  } catch (e) {
    shareTipText.value = '导出图片失败: ' + (e?.message ?? e)
    shareTipVisible.value = true
  } finally {
    exportImageKey.value = ''
  }
}

// ---- 报告大窗阅读视图（参考 Claude Artifacts）：分析报告展开为宽屏弹窗，长报告阅读更舒适 ----
const reportModalShow = ref(false)
const reportModalTitle = ref('')
const reportModalContent = ref('')

function openReportModal(group) {
  const md = group?.assistantMsg?.jsonMarkdown
  if (!md) {
    shareTipText.value = '暂无分析报告内容'
    shareTipVisible.value = true
    return
  }
  reportModalTitle.value = (getLastUserQuestion() || '分析报告').slice(0, 60)
  reportModalContent.value = md
  reportModalShow.value = true
}

async function copyReportContent() {
  const text = (reportModalContent.value ?? '').trim()
  if (!text) return
  try {
    if (navigator && navigator.clipboard && navigator.clipboard.writeText) {
      await navigator.clipboard.writeText(text)
      message.success('已复制报告内容')
    } else {
      const textarea = document.createElement('textarea')
      textarea.value = text
      textarea.style.position = 'fixed'
      textarea.style.opacity = '0'
      document.body.appendChild(textarea)
      textarea.select()
      document.execCommand('copy')
      document.body.removeChild(textarea)
      message.success('已复制报告内容')
    }
  } catch (e) {
    message.error('复制失败，请手动选择文本')
  }
}

  return {
    shareLoading,
    exportImageKey,
    shareTipVisible,
    shareTipText,
    copyAiContent,
    exportSessionMarkdown,
    exportGroupMarkdown,
    quoteGroup,
    submitFeedback,
    feedbackDialogShow,
    feedbackReasonPreset,
    feedbackReasonText,
    feedbackReasonOptions,
    openFeedbackDialog,
    confirmFeedbackSubmit,
    submitFeedbackSkip,
    shareTargetOptions,
    onShareTargetSelect,
    onShareHeaderSelect,
    getLastAssistantContent,
    getLastUserQuestion,
    exportAiReplyImage,
    reportModalShow,
    reportModalTitle,
    reportModalContent,
    openReportModal,
    copyReportContent,
  }
}
